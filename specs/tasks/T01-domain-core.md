# T01 Domain core

**Depends on**: T00. **Read first**: `docs/domain.md` (all), `docs/data-and-events.md` §2–3,
`specs/events/common.schema.json`.

## Goal
Pure Go types and functions for money, ledger transactions, wallets, bets, markets and withdrawals. No I/O.

## Scope
- `Money` (int64 minor units + currency), exact decimal odds, `Payout(stake, odds)` with floor.
- `Txn` builder for every fact in `domain.md` (deposit, bet placed/won/lost/void, reversal, withdrawal
  reserved/confirmed/refunded, debt write-off, manual adjustment, migration in/out). It returns entries,
  `owner`, the next `seq` and `balance_after` for a wallet owner.
- `PlaceBet(wallet, bucketOpen, odds, request) → Decision` (accept with new wallet state, or a typed
  rejection: odds moved, suspended, funds, blocked, limits). `SettleBet(bet, result) → Decision`, including
  correction (reversal + new outcome as one net wallet delta and two ledger transactions).
- State machines: bet, market result (higher replaces; same with different content = conflict; lower = stale),
  withdrawal (including orphaned `Sending` → `Unknown`, `domain.md`).
- Holds: per-minute buckets, ceil rounding, expiry ignored at read time (ADR 0006).
- Validators: result snapshot covers every market selection exactly once; manual adjustment has two distinct
  approvers.
- Bounds: stake within limits (`contracts/items-and-config.md`); all money arithmetic checked for overflow
  (sums, products with odds); an overflow is a typed error, never a wrapped value.

## Acceptance criteria
- **AC1** (property) Every transaction built for any fact sums to zero per currency and has ≥ 2 entries.
- **AC2** (property) For any stake and odds, payout = floor and the remainder stays with the house.
- **AC3** A correction from won to lost produces one wallet delta equal to −(payout) and two transactions
  (reversal, new outcome) referencing the result version.
- **AC4** Two results with the same version and different selections → `Conflict`; lower version → `Stale`.
- **AC5** A snapshot missing a selection, or listing one twice, is rejected.
- **AC6** A manual adjustment approved by its requester is rejected.
- **AC8** Payout of the maximum stake at the maximum odds does not overflow; a crafted overflow is rejected.
- **AC7** A withdrawal in `Sending` older than the orphan timeout becomes `Unknown`; `Unknown` can move to
  `Failed` (refund) only with provider evidence; never on timeout.

## Verify
`go test ./internal/domain/... -count=1` (no network, no Docker).

## Done when
AC1–AC7 pass, coverage of `internal/domain` ≥ 90%, and the package has no imports outside the standard library.
