# T03 Place a bet (`wallet-api`)

**Depends on**: T02 (T05's odds port may be a fake). **Read first**: `docs/architecture.md` §2–3,
`docs/data-and-events.md` §2, ADR 0002, ADR 0005, `docs/assumptions.md` C2, G12, G13.
**Review gate**: money transaction.

## Goal
`POST /bets` with an `Idempotency-Key`, accepted or rejected exactly once (questions 1 and 2).

## Scope
- Verify the signed token; `user_id` from `sub` only. Reject ULID keys older than 7 days or > 1 h in the future.
- One strong batch read of the idempotency record and the wallet. Stored outcome → return it (same payload
  hash) or 409 (different hash), without re-validating odds.
- Odds port: market open, feed fresh, payout within the user's tolerance, stake limits.
- 7-item transaction (`docs/architecture.md` §3). Wallet condition failure: funds or status → final 422/403
  stored under the key; only `seq` moved → retry from the batch read, at most 3, then 503 not stored.
- Rejections are stored under the key and emit `PlacementRejected`.
- Placement shedding valve (C6, ADR 0003): a global limiter the settlement watchdog can lower; shed requests get
  `503 shedding`, retryable and not stored. Contract: `specs/contracts/http-api.yaml`.

## Acceptance criteria
- **AC1** (Q1) 50 concurrent bets on one wallet whose stakes exceed the balance: accepted stakes ≤ balance,
  balance never negative, `seq` contiguous, every request gets exactly one outcome.
- **AC2** (Q2) The same request retried 20 times, concurrently and after the first commit: one bet, one
  debit, every response identical. Same key with a different stake: 409, no new effect.
- **AC3** A retry after the odds moved returns the original acceptance, not a rejection.
- **AC4** Contention exhausting 3 attempts returns 503 and a later retry with the same key can succeed.
- **AC5** Placement racing the close of its bucket: either the bet commits and the later sweep sees it, or
  it is rejected; never accepted and missed (with T06's close; a test double before T06).
- **AC6** A suspended or blocked wallet (`status`) is rejected inside the transaction even if the status
  changed after the read.
- **AC7** Every accepted bet emits `WalletTransactionPosted` (reason `BetPlaced`) and `BetPlaced`, valid against
  the schemas, sharing `txn_id` and `correlation_id`.
- **AC9** With the valve lowered to 30%, ≈ 70% of placements get `503 shedding` and none is stored under its key.
- **AC8** Server-side p99 of the handler under 1k req/s on DynamoDB Local is reported (not asserted).

## Verify
`go test -tags=integration ./internal/app/placement/... ./cmd/wallet-api/...`

## Done when
AC1–AC7 pass with the invariant checkers, and the PR reports AC8.
