//go:build awsconflict

// Spike T02b: on REAL DynamoDB, measure how often concurrent placements that check the same bucket item
// cancel each other (TransactionConflict), and the transaction latency. Run only through
// scripts/aws-conflict-test.sh in a test account. Not part of CI. Results from DynamoDB Local are meaningless
// for this test.
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"draftea-wallet/internal/domain"
	"draftea-wallet/internal/store"
)

func TestBucketCheckConflictRate(t *testing.T) {
	ctx := context.Background()
	if os.Getenv("DYNAMODB_ENDPOINT") != "aws" {
		t.Skip("real DynamoDB only (scripts/aws-conflict-test.sh)")
	}
	s := newStore(t) // creates on-demand tables with a unique prefix and deletes them at the end
	const buckets = 8
	seconds := atoiEnv("SECONDS_PER_RATE", 60)
	if err := s.CreateMarket(ctx, "spike", buckets); err != nil {
		t.Fatal(err)
	}
	for _, perBucket := range []int{12, 50, 150} { // bets/s per bucket: ≈ 1.5k, 6.4k and 19.2k on a 128-bucket market
		phase(t, s, buckets, perBucket, seconds, false)
	}
	phase(t, s, buckets, 150, seconds, true) // same load, closing the buckets halfway
}

func phase(t *testing.T, s *store.Store, buckets, perBucket, seconds int, closeMidway bool) {
	ctx := context.Background()
	var committed, conflicts, conditions, other atomic.Int64
	var mu sync.Mutex
	var lat []time.Duration
	users := buckets * perBucket // one wallet per in-flight bet: conflicts measured are on the bucket item
	for u := 0; u < users; u++ {
		if err := s.Deposit(ctx, fmt.Sprintf("p%d-u%d", perBucket, u), "MXN", fmt.Sprintf("d-%d-%d-%v", perBucket, u, closeMidway), 1_000_000_000, fmt.Sprintf("T-d-%d-%d-%v", perBucket, u, closeMidway)); err != nil && !errors.Is(err, store.ErrAlreadyApplied) {
			t.Fatal(err)
		}
	}
	interval := time.Second / time.Duration(perBucket)
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	var closeStart, closeEnd time.Time
	var wg sync.WaitGroup
	if closeMidway {
		wg.Add(1)
		go func() {
			defer wg.Done()
			time.Sleep(time.Duration(seconds) * time.Second / 2)
			closeStart = time.Now()
			if err := (&Coordinator{Store: s}).Apply(ctx, "spike", 1); err != nil {
				t.Errorf("closing the buckets under load failed: %v", err)
			}
			closeEnd = time.Now()
		}()
	}
	var n atomic.Int64
	for b := 0; b < buckets; b++ {
		wg.Add(1)
		go func(b int) {
			defer wg.Done()
			tick := time.NewTicker(interval)
			defer tick.Stop()
			for ; time.Now().Before(deadline); <-tick.C {
				i := n.Add(1)
				wg.Add(1)
				go func() {
					defer wg.Done()
					u := fmt.Sprintf("p%d-u%d", perBucket, i%int64(users))
					_, w, err := s.ReadForPlacement(ctx, u, "MXN", "x")
					if err != nil {
						other.Add(1)
						return
					}
					req := domain.PlaceRequest{BetID: fmt.Sprintf("spike-%d-%d-%d-%v", b, perBucket, i, closeMidway), UserID: u, MarketID: "spike",
						SelectionID: "home", Currency: "MXN", Bucket: b, Stake: 100, Odds: 20_000}
					d, err := domain.DecidePlacement(w, req, domain.DefaultLimits, "T-"+req.BetID)
					if err != nil {
						other.Add(1)
						return
					}
					start := time.Now()
					err = s.PlaceBet(ctx, w, d, req.BetID, "h")
					mu.Lock()
					lat = append(lat, time.Since(start))
					mu.Unlock()
					switch {
					case err == nil:
						committed.Add(1)
					case errors.Is(err, store.ErrConflict):
						conflicts.Add(1)
					case errors.Is(err, store.ErrBucketClosed), errors.Is(err, store.ErrWalletChanged):
						conditions.Add(1)
					default:
						other.Add(1)
					}
				}()
			}
		}(b)
	}
	wg.Wait()
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	total := committed.Load() + conflicts.Load() + conditions.Load() + other.Load()
	pct := func(q float64) time.Duration {
		if len(lat) == 0 {
			return 0
		}
		return lat[int(q*float64(len(lat)-1))]
	}
	t.Logf("rate %d/s per bucket, close midway %v: attempted %d, committed %d, TransactionConflict %d (%.2f%%), conditions %d, other %d, p50 %v, p99 %v",
		perBucket, closeMidway, total, committed.Load(), conflicts.Load(), 100*float64(conflicts.Load())/float64(max(total, 1)), conditions.Load(), other.Load(), pct(0.5), pct(0.99))
	if closeMidway {
		t.Logf("close of %d buckets under load took %v", buckets, closeEnd.Sub(closeStart))
	}
}

func atoiEnv(k string, d int) int {
	if v, err := strconv.Atoi(os.Getenv(k)); err == nil {
		return v
	}
	return d
}
