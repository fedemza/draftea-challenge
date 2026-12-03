package store

import (
	"context"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"draftea-wallet/internal/domain"
)

// Outcome is what an idempotency key resolved to. It is stored once and returned on every retry.
type Outcome struct {
	RequestHash string
	Status      int    // HTTP status: 201 accepted, 422 or 403 rejected
	BetID       string // set when accepted
	Code        string // rejection code when rejected
}

// ReadForPlacement does one strongly consistent batch read of the idempotency record and the wallet.
// Unprocessed keys are retried; they are never taken as absent.
func (s *Store) ReadForPlacement(ctx context.Context, user, cur, idemKey string) (*Outcome, domain.Wallet, error) {
	req := map[string]types.KeysAndAttributes{
		s.Control: {Keys: []map[string]types.AttributeValue{key(idemPK(user, idemKey), "REQ")}, ConsistentRead: aws.Bool(true)},
		s.Ledger:  {Keys: []map[string]types.AttributeValue{key(walletPK(user, cur), "STATE")}, ConsistentRead: aws.Bool(true)},
	}
	var idem, wallet map[string]types.AttributeValue
	for attempt := 0; len(req) > 0; attempt++ {
		if attempt > 10 {
			return nil, domain.Wallet{}, ErrConflict
		}
		out, err := s.db.BatchGetItem(ctx, &dynamodb.BatchGetItemInput{RequestItems: req})
		if err != nil {
			return nil, domain.Wallet{}, err
		}
		for _, it := range out.Responses[s.Control] {
			idem = it
		}
		for _, it := range out.Responses[s.Ledger] {
			wallet = it
		}
		req = out.UnprocessedKeys
		if len(req) > 0 {
			time.Sleep(time.Duration(attempt+1) * 10 * time.Millisecond)
		}
	}
	var o *Outcome
	if idem != nil {
		o = &Outcome{RequestHash: getS(idem, "request_hash"), Status: int(getN(idem, "status")), BetID: getS(idem, "bet_id"), Code: getS(idem, "code")}
	}
	return o, walletFrom(user, cur, wallet), nil
}

// GetOutcome reads a stored outcome strongly.
func (s *Store) GetOutcome(ctx context.Context, user, idemKey string) (*Outcome, error) {
	out, err := s.db.GetItem(ctx, &dynamodb.GetItemInput{TableName: aws.String(s.Control), Key: key(idemPK(user, idemKey), "REQ"), ConsistentRead: aws.Bool(true)})
	if err != nil || out.Item == nil {
		return nil, err
	}
	return &Outcome{RequestHash: getS(out.Item, "request_hash"), Status: int(getN(out.Item, "status")), BetID: getS(out.Item, "bet_id"), Code: getS(out.Item, "code")}, nil
}

func (s *Store) idemPut(user, idemKey string, o Outcome) types.TransactWriteItem {
	return types.TransactWriteItem{Put: &types.Put{TableName: aws.String(s.Control), Item: map[string]types.AttributeValue{
		"pk": str(idemPK(user, idemKey)), "sk": str("REQ"), "request_hash": str(o.RequestHash), "status": num(int64(o.Status)),
		"bet_id": str(o.BetID), "code": str(o.Code)},
		ConditionExpression: aws.String("attribute_not_exists(pk)")}}
}

// PlaceBet commits the 7-item placement transaction of docs/architecture.md §3: wallet debit conditioned on
// seq, funds and status; the bucket check; ledger entry; bet; idempotency record; two events.
func (s *Store) PlaceBet(ctx context.Context, before domain.Wallet, d domain.PlaceDecision, idemKey, requestHash string) error {
	b := d.Bet
	bet := map[string]types.AttributeValue{"pk": str(bucketPK(b.MarketID, b.Bucket)), "sk": str("BET#" + b.BetID), "bet_id": str(b.BetID),
		"user": str(b.UserID), "market_id": str(b.MarketID), "selection_id": str(b.SelectionID), "stake": num(b.Stake),
		"currency": str(b.Currency), "odds": num(int64(b.Odds)), "state": str("open"), "bet_version": num(1),
		"settled_result_version": num(0), "payout": num(0)}
	items := []types.TransactWriteItem{
		s.walletUpdate(before, d.Wallet, b.Stake),
		{ConditionCheck: &types.ConditionCheck{TableName: aws.String(s.Betting), Key: key(bucketPK(b.MarketID, b.Bucket), "STATE"),
			ConditionExpression:       aws.String("#state = :open"),
			ExpressionAttributeNames:  map[string]string{"#state": "state"},
			ExpressionAttributeValues: map[string]types.AttributeValue{":open": str("open")}}},
		s.ledgerPut(d.Txn),
		{Put: &types.Put{TableName: aws.String(s.Betting), Item: bet, ConditionExpression: aws.String("attribute_not_exists(pk)")}},
		s.idemPut(b.UserID, idemKey, Outcome{RequestHash: requestHash, Status: 201, BetID: b.BetID}),
		s.eventPut("wallet", d.Wallet.Owner(), d.Txn.Seq, "WalletTransactionPosted", d.Txn, d.Txn.ID),
		s.eventPut("bet", b.BetID, 1, "BetPlaced", b, d.Txn.ID),
	}
	_, err := s.db.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{TransactItems: items})
	return placementError(err)
}

// placementError maps a cancelled placement to a typed error by the index of the failing item.
func placementError(err error) error {
	codes := cancellation(err)
	switch {
	case err == nil:
		return nil
	case len(codes) < 7:
		return err
	case codes[4] == "ConditionalCheckFailed":
		return ErrKeyExists
	case codes[1] == "ConditionalCheckFailed":
		return ErrBucketClosed
	case codes[0] == "ConditionalCheckFailed":
		return ErrWalletChanged // funds, status or seq: the caller re-reads to tell them apart
	case anyCode(codes, "TransactionConflict"):
		return ErrConflict
	default:
		return err
	}
}

// StoreRejection records a final rejection under its key (and emits PlacementRejected). ErrKeyExists means a
// concurrent request with the same key already stored an outcome.
func (s *Store) StoreRejection(ctx context.Context, user, idemKey string, o Outcome) error {
	_, err := s.db.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{TransactItems: []types.TransactWriteItem{
		s.idemPut(user, idemKey, o),
		s.eventPut("placement", idemPK(user, idemKey), 1, "PlacementRejected", o, idemKey),
	}})
	if codes := cancellation(err); codes != nil && codes[0] == "ConditionalCheckFailed" {
		return ErrKeyExists
	}
	return err
}
