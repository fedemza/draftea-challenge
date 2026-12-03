//go:build integration

// Integration tests against the DynamoDB API. By default they use DynamoDB Local (make integration).
// They prove conditions, atomicity, idempotency and crash recovery. They do NOT prove the absence of
// transaction conflicts or any latency: DynamoDB Local does not model either (specs/testing.md).
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"draftea-wallet/internal/domain"
	"draftea-wallet/internal/store"
)

func newStore(t *testing.T) *store.Store {
	t.Helper()
	ctx := context.Background()
	endpoint := os.Getenv("DYNAMODB_ENDPOINT")
	if endpoint == "" {
		endpoint = "http://localhost:8000"
	}
	if endpoint == "aws" {
		endpoint = "" // real AWS: only through scripts/aws-conflict-test.sh
	}
	region := os.Getenv("AWS_REGION")
	if region == "" {
		region = "mx-central-1"
	}
	prefix := fmt.Sprintf("%s-%d", envOr("TABLE_PREFIX", "slice"), time.Now().UnixNano())
	s, err := store.New(ctx, store.Config{Endpoint: endpoint, Region: region, Prefix: prefix})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateTables(ctx); err != nil {
		t.Fatalf("create tables (is DynamoDB Local running? make integration): %v", err)
	}
	t.Cleanup(func() { s.DeleteTables(context.Background()) })
	return s
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func placement(s *store.Store, buckets int) *Placement {
	return &Placement{Store: s, Limits: domain.DefaultLimits, MaxAttempts: 3, Buckets: func(string) int { return buckets }}
}

func fund(t *testing.T, s *store.Store, user string, amount int64) {
	t.Helper()
	if err := s.Deposit(context.Background(), user, "MXN", "dep-"+user, amount, "T-dep-"+user); err != nil {
		t.Fatal(err)
	}
}

func race(n int, f func(i int)) {
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) { defer wg.Done(); <-start; f(i) }(i)
	}
	close(start)
	wg.Wait()
}

var bet = BetRequest{MarketID: "m1", SelectionID: "home", Currency: "MXN", Stake: 1_000, Odds: 25_000}

// Q1: concurrent bets that together exceed the balance never overdraw it.
func TestConcurrentBetsNeverOverdraw(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := placement(s, 4)
	p.MaxAttempts = 50 // contention retries are not the subject here
	if err := s.CreateMarket(ctx, "m1", 4); err != nil {
		t.Fatal(err)
	}
	fund(t, s, "u1", 10_000) // room for exactly 10 bets of 1,000
	var accepted, rejected atomic.Int64
	race(50, func(i int) {
		r, err := p.Place(ctx, "u1", fmt.Sprintf("k%02d", i), bet)
		switch {
		case err == nil && r.Status == 201:
			accepted.Add(1)
		case err == nil && r.Code == "insufficient_funds":
			rejected.Add(1)
		default:
			t.Errorf("request %d: %+v %v", i, r, err)
		}
	})
	w, _ := s.GetWallet(ctx, "u1", "MXN")
	if accepted.Load() != 10 || rejected.Load() != 40 || w.Balance != 0 {
		t.Fatalf("accepted %d, rejected %d, balance %d; want 10, 40, 0", accepted.Load(), rejected.Load(), w.Balance)
	}
	if err := s.CheckInvariants(ctx, "", 0); err != nil {
		t.Fatal(err)
	}
}

// Q2: the same request retried concurrently commits once and every response is identical.
func TestRetrySameKeyIsIdempotent(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := placement(s, 4)
	_ = s.CreateMarket(ctx, "m1", 4)
	fund(t, s, "u1", 50_000)
	results := make([]Result, 20)
	race(20, func(i int) {
		r, err := p.Place(ctx, "u1", "same-key", bet)
		if err != nil {
			t.Errorf("retry %d: %v", i, err)
		}
		results[i] = r
	})
	for _, r := range results {
		if r != results[0] || r.Status != 201 {
			t.Fatalf("responses differ: %+v vs %+v", r, results[0])
		}
	}
	other := bet
	other.Stake = 2_000
	if _, err := p.Place(ctx, "u1", "same-key", other); !errors.Is(err, ErrKeyConflict) {
		t.Fatalf("same key, different payload: want ErrKeyConflict, got %v", err)
	}
	w, _ := s.GetWallet(ctx, "u1", "MXN")
	if n, _ := s.CountBets(ctx, "m1"); n != 1 || w.Balance != 49_000 || w.Seq != 2 {
		t.Fatalf("bets %d, balance %d, seq %d; want 1, 49000, 2", n, w.Balance, w.Seq)
	}
	if err := s.CheckInvariants(ctx, "", 0); err != nil {
		t.Fatal(err)
	}
}

// A rejection is stored too: a retry after a deposit still gets the original rejection.
func TestRejectionIsStoredUnderTheKey(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := placement(s, 2)
	_ = s.CreateMarket(ctx, "m1", 2)
	fund(t, s, "u1", 500)
	r1, err := p.Place(ctx, "u1", "k1", bet)
	if err != nil || r1.Code != "insufficient_funds" {
		t.Fatalf("want insufficient_funds, got %+v %v", r1, err)
	}
	_ = s.Deposit(ctx, "u1", "MXN", "dep-2", 10_000, "T-dep-2")
	r2, _ := p.Place(ctx, "u1", "k1", bet)
	if r2 != r1 {
		t.Fatalf("retry after deposit changed the outcome: %+v vs %+v", r2, r1)
	}
}

// Contention is retryable and never stored: the same key succeeds later.
func TestContentionIsNotStored(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := placement(s, 4)
	p.MaxAttempts = 1
	_ = s.CreateMarket(ctx, "m1", 4)
	fund(t, s, "u1", 1_000_000)
	var contended []string
	var mu sync.Mutex
	race(30, func(i int) {
		k := fmt.Sprintf("c%02d", i)
		if _, err := p.Place(ctx, "u1", k, bet); errors.Is(err, ErrContention) {
			mu.Lock()
			contended = append(contended, k)
			mu.Unlock()
		}
	})
	if len(contended) == 0 {
		t.Skip("no contention produced in this run; the property is still checked by the next assertions when it occurs")
	}
	p.MaxAttempts = 50
	for _, k := range contended {
		if r, err := p.Place(ctx, "u1", k, bet); err != nil || r.Status != 201 {
			t.Fatalf("retry of contended key %s: %+v %v", k, r, err)
		}
	}
	if err := s.CheckInvariants(ctx, "", 0); err != nil {
		t.Fatal(err)
	}
}

// Deposits are credited once per provider transaction id, even when delivered concurrently.
func TestDepositIsIdempotent(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	race(10, func(int) { _ = s.Deposit(ctx, "u1", "MXN", "provider-tx-1", 700, "T-provider-tx-1") })
	w, _ := s.GetWallet(ctx, "u1", "MXN")
	if w.Balance != 700 || w.Seq != 1 {
		t.Fatalf("balance %d seq %d; want 700, 1", w.Balance, w.Seq)
	}
}

// Keys are scoped by user: two users sending the same key place two independent bets.
func TestSameKeyFromTwoUsersPlacesTwoBets(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := placement(s, 4)
	_ = s.CreateMarket(ctx, "m1", 4)
	fund(t, s, "u1", 5_000)
	fund(t, s, "u2", 5_000)
	r1, err1 := p.Place(ctx, "u1", "shared-key", bet)
	r2, err2 := p.Place(ctx, "u2", "shared-key", bet)
	if err1 != nil || err2 != nil || r1.Status != 201 || r2.Status != 201 || r1.BetID == r2.BetID {
		t.Fatalf("u1 %+v %v; u2 %+v %v; want two accepted bets with distinct ids", r1, err1, r2, err2)
	}
	if n, _ := s.CountBets(ctx, "m1"); n != 2 {
		t.Fatalf("bets %d; want 2", n)
	}
	if err := s.CheckInvariants(ctx, "", 0); err != nil {
		t.Fatal(err)
	}
}

// A status change can arrive before the wallet's first money movement. The deposit still credits once and
// keeps the status.
func TestStatusBeforeFirstDeposit(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	if err := s.SetStatus(ctx, "u1", "MXN", "suspended"); err != nil {
		t.Fatal(err)
	}
	fund(t, s, "u1", 5_000)
	w, _ := s.GetWallet(ctx, "u1", "MXN")
	if w.Balance != 5_000 || w.Seq != 1 || w.Status != "suspended" {
		t.Fatalf("wallet %+v; want balance 5000, seq 1, suspended", w)
	}
	if err := s.CheckInvariants(ctx, "", 0); err != nil {
		t.Fatal(err)
	}
}

// An outcome is written once: a rejection racing an accepted bet under the same key cannot overwrite it.
func TestOutcomeIsNeverOverwritten(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := placement(s, 4)
	_ = s.CreateMarket(ctx, "m1", 4)
	fund(t, s, "u1", 5_000)
	if r, err := p.Place(ctx, "u1", "k1", bet); err != nil || r.Status != 201 {
		t.Fatalf("place: %+v %v", r, err)
	}
	late := store.Outcome{RequestHash: "other", Status: 422, Code: "insufficient_funds"}
	if err := s.StoreRejection(ctx, "u1", "k1", late); !errors.Is(err, store.ErrKeyExists) {
		t.Fatalf("a second outcome for the key: want ErrKeyExists, got %v", err)
	}
	if o, _ := s.GetOutcome(ctx, "u1", "k1"); o == nil || o.Status != 201 {
		t.Fatalf("stored outcome %+v; want the original 201", o)
	}
}
