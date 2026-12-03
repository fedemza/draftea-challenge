package store

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"draftea-wallet/internal/domain"
)

func (s *Store) scan(ctx context.Context, table string) ([]map[string]types.AttributeValue, error) {
	var all []map[string]types.AttributeValue
	var start map[string]types.AttributeValue
	for {
		out, err := s.db.Scan(ctx, &dynamodb.ScanInput{TableName: aws.String(table), ExclusiveStartKey: start, ConsistentRead: aws.Bool(true)})
		if err != nil {
			return nil, err
		}
		all = append(all, out.Items...)
		if start = out.LastEvaluatedKey; start == nil {
			return all, nil
		}
	}
}

// CheckInvariants scans the ledger and verifies, for the whole test dataset: every transaction sums to zero;
// every wallet's seq is contiguous from 1; its balance equals the sum of its entries and the last
// balance_after; and every bet of the given market is settled exactly once at version v (when v > 0).
func (s *Store) CheckInvariants(ctx context.Context, market string, v int64) error {
	items, err := s.scan(ctx, s.Ledger)
	if err != nil {
		return err
	}
	wallets := map[string]map[string]types.AttributeValue{}
	txns := map[string][]map[string]types.AttributeValue{}
	sums := map[string]int64{}
	for _, it := range items {
		pk := getS(it, "pk")
		if strings.HasPrefix(pk, "W#") {
			wallets[pk] = it
			continue
		}
		var entries []domain.Entry
		if err := json.Unmarshal([]byte(getS(it, "entries")), &entries); err != nil {
			return err
		}
		if err := (domain.Txn{Entries: entries}).Validate(); err != nil {
			return fmt.Errorf("%s %s: %w", pk, getS(it, "sk"), err)
		}
		for _, e := range entries {
			sums[e.Account] += e.Amount
		}
		txns[strings.TrimPrefix(pk, "L#")] = append(txns[strings.TrimPrefix(pk, "L#")], it)
	}
	for pk, w := range wallets {
		list := txns[pk]
		sort.Slice(list, func(i, j int) bool { return getS(list[i], "sk") < getS(list[j], "sk") })
		for i, t := range list {
			if want := seqKey("TX", int64(i+1)); getS(t, "sk") != want {
				return fmt.Errorf("%s: seq gap at %s", pk, getS(t, "sk"))
			}
		}
		balance, seq := getN(w, "balance"), getN(w, "seq")
		if int64(len(list)) != seq {
			return fmt.Errorf("%s: seq %d but %d transactions", pk, seq, len(list))
		}
		if len(list) > 0 && getN(list[len(list)-1], "balance_after") != balance {
			return fmt.Errorf("%s: balance %d differs from last balance_after", pk, balance)
		}
		user := strings.Split(pk, "#")[1]
		if sums[domain.WalletAccount(user)] != balance {
			return fmt.Errorf("%s: balance %d but entries sum %d", pk, balance, sums[domain.WalletAccount(user)])
		}
		if balance < 0 {
			return fmt.Errorf("%s: negative balance %d", pk, balance)
		}
	}
	if v == 0 {
		return nil
	}
	bets, err := s.scan(ctx, s.Betting)
	if err != nil {
		return err
	}
	for _, it := range bets {
		if strings.HasPrefix(getS(it, "sk"), "BET#") && getS(it, "market_id") == market {
			if getN(it, "settled_result_version") != v || getN(it, "bet_version") != 2 {
				return fmt.Errorf("bet %s: settled at v%d, version %d", getS(it, "bet_id"), getN(it, "settled_result_version"), getN(it, "bet_version"))
			}
		}
	}
	return nil
}

// CountBets returns how many bets the market has (test helper).
func (s *Store) CountBets(ctx context.Context, market string) (int, error) {
	items, err := s.scan(ctx, s.Betting)
	n := 0
	for _, it := range items {
		if strings.HasPrefix(getS(it, "sk"), "BET#") && getS(it, "market_id") == market {
			n++
		}
	}
	return n, err
}
