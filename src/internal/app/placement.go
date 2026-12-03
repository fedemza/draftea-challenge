// Package app holds the use cases of the slice: placing a bet, closing a market and settling its buckets.
package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/fnv"

	"draftea-wallet/internal/domain"
	"draftea-wallet/internal/store"
)

// Errors returned to the caller (mapped to HTTP codes in contracts/http-api.yaml).
var (
	ErrKeyConflict = errors.New("idempotency key reused with a different request") // 409
	ErrContention  = errors.New("wallet contention, retry")                        // 503, not stored
)

// Placement places bets exactly once per idempotency key (questions 1 and 2).
type Placement struct {
	Store       *store.Store
	Limits      domain.Limits
	MaxAttempts int
	Buckets     func(market string) int // from the market configuration (cached with the odds in production)
}

// BetRequest is a placement request; the user comes from the verified token, never from the body.
type BetRequest struct {
	MarketID, SelectionID, Currency string
	Stake                           int64
	Odds                            domain.Odds
}

// Result is the stored outcome of a key.
type Result = store.Outcome

func requestHash(user string, r BetRequest) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%s|%d|%d", user, r.MarketID, r.SelectionID, r.Currency, r.Stake, r.Odds)))
	return hex.EncodeToString(h[:])
}

func bucketOf(key string, n int) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return int(h.Sum32() % uint32(n))
}

// Place implements docs/architecture.md §3. Every outcome is final and stored under the key, except
// contention, which is retryable and not stored.
func (p *Placement) Place(ctx context.Context, user, idemKey string, r BetRequest) (Result, error) {
	hash := requestHash(user, r)
	id := sha256.Sum256([]byte(user + "|" + idemKey)) // keys are scoped by user: two users may send the same key
	bucket := bucketOf(string(id[:]), p.Buckets(r.MarketID))
	req := domain.PlaceRequest{BetID: fmt.Sprintf("%s-%d-%s", r.MarketID, bucket, hex.EncodeToString(id[:12])), UserID: user, MarketID: r.MarketID,
		SelectionID: r.SelectionID, Currency: r.Currency, Bucket: bucket, Stake: r.Stake, Odds: r.Odds}
	for attempt := 0; attempt < p.MaxAttempts; attempt++ {
		prior, wallet, err := p.Store.ReadForPlacement(ctx, user, r.Currency, idemKey)
		if err != nil {
			return Result{}, err
		}
		if prior != nil { // a retry: return the stored outcome, never re-validate
			return p.replay(prior, hash)
		}
		d, err := domain.DecidePlacement(wallet, req, p.Limits, "T-"+req.BetID)
		if err != nil {
			return p.reject(ctx, user, idemKey, hash, err)
		}
		switch err := p.Store.PlaceBet(ctx, wallet, d, idemKey, hash); {
		case err == nil:
			return Result{RequestHash: hash, Status: 201, BetID: req.BetID}, nil
		case errors.Is(err, store.ErrKeyExists): // a concurrent retry stored an outcome first
			o, gerr := p.Store.GetOutcome(ctx, user, idemKey)
			if gerr != nil || o == nil {
				return Result{}, fmt.Errorf("outcome vanished: %w", gerr)
			}
			return p.replay(o, hash)
		case errors.Is(err, store.ErrBucketClosed):
			return p.reject(ctx, user, idemKey, hash, errMarketClosed)
		case errors.Is(err, store.ErrWalletChanged), errors.Is(err, store.ErrConflict):
			continue // re-read: the next decision tells funds, status and a moved seq apart
		default:
			return Result{}, err
		}
	}
	return Result{}, ErrContention
}

var errMarketClosed = errors.New("market closed")

func (p *Placement) replay(o *store.Outcome, hash string) (Result, error) {
	if o.RequestHash != hash {
		return Result{}, ErrKeyConflict
	}
	return *o, nil
}

// reject stores a final rejection under the key so every retry gets the same answer.
func (p *Placement) reject(ctx context.Context, user, idemKey, hash string, cause error) (Result, error) {
	code, status := "invalid", 422
	switch {
	case errors.Is(cause, domain.ErrInsufficientFunds):
		code = "insufficient_funds"
	case errors.Is(cause, domain.ErrAccountBlocked):
		code, status = "account_blocked", 403
	case errors.Is(cause, domain.ErrStakeLimits):
		code = "stake_limits"
	case errors.Is(cause, errMarketClosed):
		code = "market_closed"
	}
	o := store.Outcome{RequestHash: hash, Status: status, Code: code}
	switch err := p.Store.StoreRejection(ctx, user, idemKey, o); {
	case err == nil:
		return o, nil
	case errors.Is(err, store.ErrKeyExists):
		prior, gerr := p.Store.GetOutcome(ctx, user, idemKey)
		if gerr != nil || prior == nil {
			return Result{}, fmt.Errorf("outcome vanished: %w", gerr)
		}
		return p.replay(prior, hash)
	default:
		return Result{}, err
	}
}
