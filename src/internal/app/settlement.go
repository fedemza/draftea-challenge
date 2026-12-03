package app

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"draftea-wallet/internal/domain"
	"draftea-wallet/internal/store"
)

// Fault lets tests stop a process at a named point, as a crash would. Production passes nil.
type Fault func(point string) error

func (f Fault) at(point string) error {
	if f == nil {
		return nil
	}
	return f(point)
}

// Coordinator applies a result version and closes the market (ADR 0003).
type Coordinator struct {
	Store *store.Store
	Fault Fault
}

// Apply stores v if newer, then, on every path (replays included), closes all N buckets and sets the close
// barrier. Only after the barrier may any bucket be swept.
func (c *Coordinator) Apply(ctx context.Context, market string, v int64) error {
	switch err := c.Store.ApplyResultVersion(ctx, market, v); {
	case err == nil, errors.Is(err, store.ErrAlreadyApplied):
	case errors.Is(err, store.ErrStale):
		return err // recorded and ignored by the caller
	default:
		return err
	}
	m, err := c.Store.GetMarket(ctx, market)
	if err != nil {
		return err
	}
	for b := 0; b < m.Buckets; b++ {
		if err := c.Fault.at(fmt.Sprintf("close:%d", b)); err != nil {
			return err
		}
		if err := c.Store.CloseBucket(ctx, market, b, v); err != nil {
			return err
		}
	}
	return c.Store.SetCloseBarrier(ctx, market, v)
}

// Worker settles the bets of one bucket, page by page (architecture §4–5).
type Worker struct {
	Store    *store.Store
	PageSize int32
	Fault    Fault
}

// Sweep settles every open bet of a bucket at version v with the given outcomes per selection. It refuses to
// start before the close barrier, and advances the cursor only when every bet of the page is applied.
func (w *Worker) Sweep(ctx context.Context, market string, v int64, bucket int, outcomes map[string]domain.Outcome) error {
	m, err := w.Store.GetMarket(ctx, market)
	if err != nil {
		return err
	}
	if m.ClosedV < v {
		return store.ErrBarrier
	}
	cursor, done, err := w.Store.Cursor(ctx, market, v, bucket)
	if err != nil || done {
		return err
	}
	for {
		bets, last, err := w.Store.Page(ctx, market, bucket, cursor, w.PageSize)
		if err != nil {
			return err
		}
		if err := w.settlePage(ctx, bets, v, outcomes); err != nil {
			return err // the cursor stays: a redelivery resumes this page
		}
		if err := w.Fault.at("after_page_before_cursor"); err != nil {
			return err
		}
		end := len(bets) < int(w.PageSize)
		next := last
		if next == "" {
			next = cursor
		}
		if err := w.Store.AdvanceCursor(ctx, market, v, bucket, cursor, next, end); err != nil {
			return err
		}
		if end {
			return nil
		}
		cursor = next
	}
}

func (w *Worker) settlePage(ctx context.Context, bets []domain.Bet, v int64, outcomes map[string]domain.Outcome) error {
	var wg sync.WaitGroup
	errs := make([]error, len(bets))
	for i, b := range bets {
		wg.Add(1)
		go func(i int, b domain.Bet) {
			defer wg.Done()
			errs[i] = w.settleOne(ctx, b, v, outcomes[b.SelectionID])
		}(i, b)
	}
	wg.Wait()
	return errors.Join(errs...)
}

func (w *Worker) settleOne(ctx context.Context, b domain.Bet, v int64, o domain.Outcome) error {
	if b.SettledResultVersion >= v {
		return nil // already settled at v (a redelivered page)
	}
	if o == "" {
		return fmt.Errorf("bet %s: no outcome for selection %s", b.BetID, b.SelectionID)
	}
	for attempt := 0; attempt < 10; attempt++ {
		wallet, err := w.Store.GetWallet(ctx, b.UserID, b.Currency)
		if err != nil {
			return err
		}
		d, err := domain.SettleOpenBet(b, wallet, o, v, fmt.Sprintf("S-%s-v%d", b.BetID, v))
		if err != nil {
			return err
		}
		if err := w.Fault.at("before_bet_commit"); err != nil {
			return err
		}
		switch err := w.Store.SettleBet(ctx, &wallet, d); {
		case err == nil:
			return w.Fault.at("after_bet_commit")
		case errors.Is(err, store.ErrAlreadyApplied):
			return nil // settled by an earlier attempt: no money moved now
		case errors.Is(err, store.ErrWalletChanged), errors.Is(err, store.ErrConflict):
			continue
		default:
			return err
		}
	}
	return ErrContention
}
