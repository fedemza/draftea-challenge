//go:build integration

package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"draftea-wallet/internal/domain"
	"draftea-wallet/internal/store"
)

var errCrash = errors.New("simulated crash")

func sweepAll(t *testing.T, w *Worker, market string, v int64, buckets int, outcomes map[string]domain.Outcome) {
	t.Helper()
	for b := 0; b < buckets; b++ {
		if err := w.Sweep(context.Background(), market, v, b, outcomes); err != nil {
			t.Fatalf("sweep bucket %d: %v", b, err)
		}
	}
}

// Placements racing the close of their buckets: every bet either committed before its bucket closed, and the
// sweep settles it, or was rejected. None is accepted and missed.
func TestPlacementRacesBucketClose(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	const buckets, users = 8, 40
	p := placement(s, buckets)
	p.MaxAttempts = 50
	if err := s.CreateMarket(ctx, "m1", buckets); err != nil {
		t.Fatal(err)
	}
	for u := 0; u < users; u++ {
		fund(t, s, fmt.Sprintf("u%02d", u), 1_000_000)
	}
	var accepted, closed atomic.Int64
	var placed atomic.Bool // set when every placement returned: the coordinator must not wait forever
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { // the coordinator closes the market midway, while bets keep arriving
		defer wg.Done()
		for accepted.Load() < 60 && !placed.Load() {
			time.Sleep(time.Millisecond)
		}
		if err := (&Coordinator{Store: s}).Apply(ctx, "m1", 1); err != nil {
			t.Errorf("apply: %v", err)
		}
	}()
	race(users*5, func(i int) {
		r, err := p.Place(ctx, fmt.Sprintf("u%02d", i%users), fmt.Sprintf("k%03d", i), bet)
		switch {
		case err != nil:
			t.Errorf("place %d: %v", i, err)
		case r.Status == 201:
			accepted.Add(1)
		case r.Code == "market_closed":
			closed.Add(1)
		}
	})
	placed.Store(true)
	wg.Wait()
	n, _ := s.CountBets(ctx, "m1")
	if int64(n) != accepted.Load() {
		t.Fatalf("%d bets stored but %d accepted", n, accepted.Load())
	}
	if r, err := p.Place(ctx, "u00", "after-close", bet); err != nil || r.Code != "market_closed" {
		t.Fatalf("a bet after the barrier must be rejected, got %+v %v", r, err)
	}
	sweepAll(t, &Worker{Store: s, PageSize: 25}, "m1", 1, buckets, map[string]domain.Outcome{"home": domain.Won})
	if err := s.CheckInvariants(ctx, "m1", 1); err != nil {
		t.Fatal(err)
	}
	t.Logf("accepted %d, rejected after close %d (DynamoDB Local does not model real transaction conflicts)", accepted.Load(), closed.Load())
}

// Q3: the worker dies after paying part of a page, before its cursor and before the message is deleted.
// The redelivery pays the rest and nothing twice.
func TestWorkerCrashMidPageNoDoublePay(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := placement(s, 1)
	_ = s.CreateMarket(ctx, "m1", 1)
	const bets = 100
	for i := 0; i < bets; i++ {
		u := fmt.Sprintf("u%03d", i)
		fund(t, s, u, 1_000)
		if r, err := p.Place(ctx, u, "k"+u, bet); err != nil || r.Status != 201 {
			t.Fatalf("seed bet %d: %+v %v", i, r, err)
		}
	}
	if err := (&Coordinator{Store: s}).Apply(ctx, "m1", 1); err != nil {
		t.Fatal(err)
	}
	var commits atomic.Int64
	crashed := &Worker{Store: s, PageSize: bets, Fault: func(point string) error {
		switch {
		case point == "after_bet_commit" && commits.Add(1) >= 37:
			return errCrash
		case point == "before_bet_commit" && commits.Load() >= 37:
			return errCrash // the process is gone: nothing else commits
		}
		return nil
	}}
	if err := crashed.Sweep(ctx, "m1", 1, 0, map[string]domain.Outcome{"home": domain.Won}); !errors.Is(err, errCrash) {
		t.Fatalf("want the simulated crash, got %v", err)
	}
	if cur, _, _ := s.Cursor(ctx, "m1", 1, 0); cur != "" {
		t.Fatalf("cursor advanced past a crashed page: %q", cur)
	}
	sweepAll(t, &Worker{Store: s, PageSize: bets}, "m1", 1, 1, map[string]domain.Outcome{"home": domain.Won})
	for i := 0; i < bets; i++ {
		w, _ := s.GetWallet(ctx, fmt.Sprintf("u%03d", i), "MXN")
		if w.Balance != 2_500 { // 1,000 − 1,000 stake + 2,500 payout
			t.Fatalf("u%03d balance %d; want 2500 (paid exactly once)", i, w.Balance)
		}
	}
	if err := s.CheckInvariants(ctx, "m1", 1); err != nil {
		t.Fatal(err)
	}
}

// The coordinator dies after closing 3 of 8 buckets. No sweep can start, and the replay of the same version
// closes the rest before setting the barrier.
func TestCoordinatorCrashBeforeAllBucketsClosed(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	_ = s.CreateMarket(ctx, "m1", 8)
	crash := &Coordinator{Store: s, Fault: func(point string) error {
		if point == "close:3" {
			return errCrash
		}
		return nil
	}}
	if err := crash.Apply(ctx, "m1", 1); !errors.Is(err, errCrash) {
		t.Fatalf("want crash, got %v", err)
	}
	w := &Worker{Store: s, PageSize: 10}
	if err := w.Sweep(ctx, "m1", 1, 0, nil); !errors.Is(err, store.ErrBarrier) {
		t.Fatalf("a closed bucket must not be swept before the barrier, got %v", err)
	}
	p := placement(s, 8)
	fund(t, s, "u1", 10_000)
	if _, err := p.Place(ctx, "u1", "k7", bet); err != nil { // accepted if its bucket is still open
		t.Fatal(err)
	}
	if err := (&Coordinator{Store: s}).Apply(ctx, "m1", 1); err != nil {
		t.Fatalf("replay: %v", err)
	}
	if m, _ := s.GetMarket(ctx, "m1"); m.ClosedV != 1 {
		t.Fatalf("barrier not set after replay: %+v", m)
	}
	sweepAll(t, w, "m1", 1, 8, map[string]domain.Outcome{"home": domain.Lost})
	if err := s.CheckInvariants(ctx, "m1", 1); err != nil {
		t.Fatal(err)
	}
	if err := (&Coordinator{Store: s}).Apply(ctx, "m1", 0); !errors.Is(err, store.ErrStale) {
		t.Fatalf("an older version must be stale, got %v", err)
	}
}

// A status change after the read is enforced inside the placement transaction.
func TestBlockedStatusIsCheckedInsideTheTransaction(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	_ = s.CreateMarket(ctx, "m1", 2)
	fund(t, s, "u1", 10_000)
	prior, wallet, _ := s.ReadForPlacement(ctx, "u1", "MXN", "k1")
	if prior != nil {
		t.Fatal("unexpected outcome")
	}
	d, err := domain.DecidePlacement(wallet, domain.PlaceRequest{BetID: "m1-0-k1", UserID: "u1", MarketID: "m1", SelectionID: "home",
		Currency: "MXN", Bucket: 0, Stake: 1_000, Odds: 25_000}, domain.DefaultLimits, "T-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetStatus(ctx, "u1", "MXN", "self_excluded"); err != nil { // field-level: seq and balance untouched
		t.Fatal(err)
	}
	if err := s.PlaceBet(ctx, wallet, d, "k1", "h"); !errors.Is(err, store.ErrWalletChanged) {
		t.Fatalf("want the wallet condition to fail on status, got %v", err)
	}
	if w, _ := s.GetWallet(ctx, "u1", "MXN"); w.Balance != 10_000 || w.Seq != 1 {
		t.Fatalf("status write changed money: %+v", w)
	}
}

// A bucket larger than a page is swept page by page to its end, including when its size is an exact multiple
// of the page: the end is DynamoDB reporting no more items, not a short page.
func TestSweepCoversEveryPage(t *testing.T) {
	for _, n := range []int{250, 200} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			ctx := context.Background()
			s := newStore(t)
			p := placement(s, 1)
			_ = s.CreateMarket(ctx, "m1", 1)
			for i := 0; i < n; i++ {
				u := fmt.Sprintf("u%03d", i)
				fund(t, s, u, 1_000)
				if r, err := p.Place(ctx, u, "k"+u, bet); err != nil || r.Status != 201 {
					t.Fatalf("seed bet %d: %+v %v", i, r, err)
				}
			}
			if err := (&Coordinator{Store: s}).Apply(ctx, "m1", 1); err != nil {
				t.Fatal(err)
			}
			if err := (&Worker{Store: s, PageSize: 100}).Sweep(ctx, "m1", 1, 0, map[string]domain.Outcome{"home": domain.Lost}); err != nil {
				t.Fatal(err)
			}
			if _, done, _ := s.Cursor(ctx, "m1", 1, 0); !done {
				t.Fatal("bucket not marked done")
			}
			if err := s.CheckInvariants(ctx, "m1", 1); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// A redelivered message, or a worker that lost its lease, sweeps the same bucket concurrently with another:
// each bet is still paid exactly once. Losing the cursor race is expected and harmless.
func TestConcurrentWorkersOnOneBucketPayOnce(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := placement(s, 1)
	_ = s.CreateMarket(ctx, "m1", 1)
	const bets = 60
	for i := 0; i < bets; i++ {
		u := fmt.Sprintf("u%03d", i)
		fund(t, s, u, 1_000)
		if r, err := p.Place(ctx, u, "k"+u, bet); err != nil || r.Status != 201 {
			t.Fatalf("seed bet %d: %+v %v", i, r, err)
		}
	}
	if err := (&Coordinator{Store: s}).Apply(ctx, "m1", 1); err != nil {
		t.Fatal(err)
	}
	race(4, func(int) {
		err := (&Worker{Store: s, PageSize: 20}).Sweep(ctx, "m1", 1, 0, map[string]domain.Outcome{"home": domain.Won})
		if err != nil && !errors.Is(err, store.ErrConflict) && !errors.Is(err, ErrContention) {
			t.Errorf("sweep: %v", err)
		}
	})
	sweepAll(t, &Worker{Store: s, PageSize: 20}, "m1", 1, 1, map[string]domain.Outcome{"home": domain.Won})
	for i := 0; i < bets; i++ {
		if w, _ := s.GetWallet(ctx, fmt.Sprintf("u%03d", i), "MXN"); w.Balance != 2_500 {
			t.Fatalf("u%03d balance %d; want 2500 (paid exactly once)", i, w.Balance)
		}
	}
	if err := s.CheckInvariants(ctx, "m1", 1); err != nil {
		t.Fatal(err)
	}
}
