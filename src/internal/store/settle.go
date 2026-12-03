package store

import (
	"context"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"draftea-wallet/internal/domain"
)

func betFrom(it map[string]types.AttributeValue) domain.Bet {
	bucket := 0
	if pk := getS(it, "pk"); strings.Count(pk, "#") >= 2 {
		bucket, _ = strconv.Atoi(pk[strings.LastIndex(pk, "#")+1:])
	}
	return domain.Bet{PlaceRequest: domain.PlaceRequest{BetID: getS(it, "bet_id"), UserID: getS(it, "user"), MarketID: getS(it, "market_id"),
		SelectionID: getS(it, "selection_id"), Currency: getS(it, "currency"), Bucket: bucket, Stake: getN(it, "stake"),
		Odds: domain.Odds(getN(it, "odds"))}, State: getS(it, "state"), Version: getN(it, "bet_version"),
		SettledResultVersion: getN(it, "settled_result_version"), Payout: getN(it, "payout")}
}

// Page is one strongly consistent page of a bucket's bets, starting after the cursor. more is false only when
// DynamoDB reports no further items: a short page is not the end, since a query also stops at 1 MB.
func (s *Store) Page(ctx context.Context, market string, bucket int, cursor string, limit int32) (bets []domain.Bet, last string, more bool, err error) {
	in := &dynamodb.QueryInput{TableName: aws.String(s.Betting), ConsistentRead: aws.Bool(true), Limit: aws.Int32(limit),
		KeyConditionExpression:    aws.String("pk = :pk AND begins_with(sk, :bet)"),
		ExpressionAttributeValues: map[string]types.AttributeValue{":pk": str(bucketPK(market, bucket)), ":bet": str("BET#")}}
	if cursor != "" {
		in.ExclusiveStartKey = key(bucketPK(market, bucket), cursor)
	}
	out, err := s.db.Query(ctx, in)
	if err != nil {
		return nil, "", false, err
	}
	bets = make([]domain.Bet, 0, len(out.Items))
	for _, it := range out.Items {
		bets = append(bets, betFrom(it))
		last = getS(it, "sk")
	}
	return bets, last, out.LastEvaluatedKey != nil, nil
}

// Cursor reads a bucket's progress (last settled sort key and whether the bucket is done).
func (s *Store) Cursor(ctx context.Context, market string, v int64, bucket int) (string, bool, error) {
	out, err := s.db.GetItem(ctx, &dynamodb.GetItemInput{TableName: aws.String(s.Betting), ConsistentRead: aws.Bool(true),
		Key: key("P#"+market+"#"+strconv.FormatInt(v, 10), "BUCKET#"+strconv.Itoa(bucket))})
	if err != nil {
		return "", false, err
	}
	return getS(out.Item, "cursor"), getS(out.Item, "state") == "done", nil
}

// AdvanceCursor moves a bucket's cursor only if it is still where the caller found it.
func (s *Store) AdvanceCursor(ctx context.Context, market string, v int64, bucket int, from, to string, done bool) error {
	state := "pending"
	if done {
		state = "done"
	}
	cond := "attribute_not_exists(pk) OR #cursor = :from"
	_, err := s.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{TableName: aws.String(s.Betting),
		Key:                       key("P#"+market+"#"+strconv.FormatInt(v, 10), "BUCKET#"+strconv.Itoa(bucket)),
		UpdateExpression:          aws.String("SET #cursor = :to, #state = :st"),
		ConditionExpression:       aws.String(cond),
		ExpressionAttributeNames:  map[string]string{"#cursor": "cursor", "#state": "state"},
		ExpressionAttributeValues: map[string]types.AttributeValue{":from": str(from), ":to": str(to), ":st": str(state)}})
	if isConditionFailed(err) {
		return ErrConflict // another worker moved it: this one stops
	}
	return err
}

// SettleBet commits one bet's settlement: bet state conditioned on settled_result_version < v, its ledger
// transaction, its events and, for won or void, the wallet credit conditioned on seq.
func (s *Store) SettleBet(ctx context.Context, before *domain.Wallet, d domain.SettleDecision) error {
	b := d.Bet
	items := []types.TransactWriteItem{
		{Update: &types.Update{TableName: aws.String(s.Betting), Key: key(bucketPK(b.MarketID, b.Bucket), "BET#"+b.BetID),
			UpdateExpression:          aws.String("SET #state = :st, settled_result_version = :v, bet_version = :bv, payout = :p"),
			ConditionExpression:       aws.String("settled_result_version < :v"),
			ExpressionAttributeNames:  map[string]string{"#state": "state"},
			ExpressionAttributeValues: map[string]types.AttributeValue{":st": str(b.State), ":v": num(b.SettledResultVersion), ":bv": num(b.Version), ":p": num(b.Payout)}}},
		s.ledgerPut(d.Txn),
		s.eventPut("bet", b.BetID, b.Version, eventType(b.State), d.Txn, d.Txn.ID),
	}
	if d.Wallet != nil {
		items = append(items, s.walletUpdate(*before, *d.Wallet, 0),
			s.eventPut("wallet", d.Wallet.Owner(), d.Txn.Seq, "WalletTransactionPosted", d.Txn, d.Txn.ID))
	}
	_, err := s.db.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{TransactItems: items})
	codes := cancellation(err)
	switch {
	case err == nil:
		return nil
	case len(codes) != len(items):
		return err
	case codes[0] == "ConditionalCheckFailed":
		return ErrAlreadyApplied // settled at v or later by someone else: no money moved
	case len(codes) > 3 && codes[3] == "ConditionalCheckFailed":
		return ErrWalletChanged // a placement moved the wallet: re-read and retry
	default:
		return ErrConflict
	}
}

func eventType(state string) string {
	return map[string]string{"won": "BetWon", "lost": "BetLost", "void": "BetVoided"}[state]
}
