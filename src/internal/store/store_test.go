package store

import (
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

func cancelled(codes ...string) error {
	r := make([]types.CancellationReason, len(codes))
	for i, c := range codes {
		r[i] = types.CancellationReason{Code: aws.String(c)}
	}
	return &types.TransactionCanceledException{CancellationReasons: r}
}

func TestSeqKeysSortNumerically(t *testing.T) {
	if seqKey("TX", 2) >= seqKey("TX", 10) {
		t.Fatalf("%s must sort before %s", seqKey("TX", 2), seqKey("TX", 10))
	}
	if got := seqKey("TX", 7); got != "TX#00000000000000000007" {
		t.Fatalf("got %s", got)
	}
}

// The placement transaction is: 0 wallet, 1 bucket check, 2 ledger, 3 bet, 4 idempotency, 5–6 events.
func TestPlacementErrorMapsByItemIndex(t *testing.T) {
	n := "None"
	cases := []struct {
		err  error
		want error
	}{
		{cancelled(n, n, n, n, "ConditionalCheckFailed", n, n), ErrKeyExists},
		{cancelled(n, "ConditionalCheckFailed", n, n, n, n, n), ErrBucketClosed},
		{cancelled("ConditionalCheckFailed", n, n, n, n, n, n), ErrWalletChanged},
		{cancelled(n, "TransactionConflict", n, n, n, n, n), ErrConflict},
	}
	for _, c := range cases {
		if got := placementError(c.err); !errors.Is(got, c.want) {
			t.Errorf("placementError = %v; want %v", got, c.want)
		}
	}
	if placementError(nil) != nil {
		t.Error("nil must stay nil")
	}
}
