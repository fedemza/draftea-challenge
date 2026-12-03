package store

import (
	"context"
	"encoding/json"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"draftea-wallet/internal/domain"
)

// GetWallet reads a wallet with a strongly consistent read. A missing wallet is an empty active one.
func (s *Store) GetWallet(ctx context.Context, user, cur string) (domain.Wallet, error) {
	out, err := s.db.GetItem(ctx, &dynamodb.GetItemInput{TableName: aws.String(s.Ledger), Key: key(walletPK(user, cur), "STATE"),
		ConsistentRead: aws.Bool(true)})
	if err != nil {
		return domain.Wallet{}, err
	}
	return walletFrom(user, cur, out.Item), nil
}

func walletFrom(user, cur string, item map[string]types.AttributeValue) domain.Wallet {
	w := domain.Wallet{UserID: user, Currency: cur, Status: "active"}
	if item != nil {
		w.Balance, w.Seq = getN(item, "balance"), getN(item, "seq")
		if st := getS(item, "status"); st != "" {
			w.Status = st
		}
	}
	return w
}

// SetStatus changes only the status attributes (field-level write, never touches balance or seq).
func (s *Store) SetStatus(ctx context.Context, user, cur, status string) error {
	return retryTxnConflict(ctx, func() error {
		_, err := s.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{TableName: aws.String(s.Ledger), Key: key(walletPK(user, cur), "STATE"),
			UpdateExpression:         aws.String("SET #st = :st"),
			ExpressionAttributeNames: map[string]string{"#st": "status"}, ExpressionAttributeValues: map[string]types.AttributeValue{":st": str(status)}})
		return err
	})
}

// walletUpdate is the conditional wallet write shared by every money transaction.
func (s *Store) walletUpdate(before, after domain.Wallet, debit int64) types.TransactWriteItem {
	cond := "#seq = :seq"
	vals := map[string]types.AttributeValue{":seq": num(before.Seq), ":nb": num(after.Balance), ":ns": num(after.Seq),
		":cur": str(after.Currency), ":active": str("active")}
	if before.Seq == 0 { // no wallet yet, or one created by a status write (no seq)
		cond = "attribute_not_exists(#seq) OR #seq = :seq"
	}
	if debit > 0 {
		cond = "#seq = :seq AND balance >= :debit AND #st = :active"
		vals[":debit"] = num(debit)
	}
	return types.TransactWriteItem{Update: &types.Update{TableName: aws.String(s.Ledger), Key: key(walletPK(after.UserID, after.Currency), "STATE"),
		UpdateExpression:          aws.String("SET balance = :nb, #seq = :ns, currency = :cur, #st = if_not_exists(#st, :active)"),
		ConditionExpression:       aws.String(cond),
		ExpressionAttributeNames:  map[string]string{"#seq": "seq", "#st": "status"},
		ExpressionAttributeValues: vals}}
}

// ledgerPut writes an immutable ledger transaction (Put if absent, never updated).
func (s *Store) ledgerPut(t domain.Txn) types.TransactWriteItem {
	entries, _ := json.Marshal(t.Entries)
	item := map[string]types.AttributeValue{"pk": str("L#" + t.Owner), "sk": str(seqKey("TX", t.Seq)), "txn_id": str(t.ID),
		"type": str(t.Type), "currency": str(t.Currency), "entries": str(string(entries)), "reason": str(t.Reason)}
	if t.BalanceAfter != nil {
		item["balance_after"] = num(*t.BalanceAfter)
	}
	return types.TransactWriteItem{Put: &types.Put{TableName: aws.String(s.Ledger), Item: item,
		ConditionExpression: aws.String("attribute_not_exists(pk)")}}
}

// eventPut writes an outbox event item for one aggregate.
func (s *Store) eventPut(aggType, aggID string, seq int64, typ string, payload any, correlation string) types.TransactWriteItem {
	b, _ := json.Marshal(payload)
	return types.TransactWriteItem{Put: &types.Put{TableName: aws.String(s.Events), Item: map[string]types.AttributeValue{
		"pk": str("E#" + aggType + "#" + aggID), "sk": str(seqKey("SEQ", seq)), "type": str(typ),
		"correlation_id": str(correlation), "payload": str(string(b))},
		ConditionExpression: aws.String("attribute_not_exists(pk)")}}
}

// Deposit credits a provider deposit once per provider transaction id.
func (s *Store) Deposit(ctx context.Context, user, cur, providerTxID string, amount int64, txnID string) error {
	for attempt := 0; attempt < 5; attempt++ {
		w, err := s.GetWallet(ctx, user, cur)
		if err != nil {
			return err
		}
		t, next, err := domain.Deposit(w, txnID, providerTxID, amount)
		if err != nil {
			return err
		}
		_, err = s.db.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{TransactItems: []types.TransactWriteItem{
			s.walletUpdate(w, next, 0),
			s.ledgerPut(t),
			{Put: &types.Put{TableName: aws.String(s.Control), Item: map[string]types.AttributeValue{"pk": str("D#" + providerTxID), "sk": str("REQ"), "txn_id": str(t.ID)},
				ConditionExpression: aws.String("attribute_not_exists(pk)")}},
			s.eventPut("wallet", w.Owner(), t.Seq, "WalletTransactionPosted", t, txnID),
		}})
		codes := cancellation(err)
		switch {
		case err == nil:
			return nil
		case len(codes) > 2 && codes[2] == "ConditionalCheckFailed":
			return ErrAlreadyApplied // this provider id was already credited
		case codes != nil:
			continue // the wallet moved or a conflict: re-read and retry
		default:
			return err
		}
	}
	return ErrConflict
}
