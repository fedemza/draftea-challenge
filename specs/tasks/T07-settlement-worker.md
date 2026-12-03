# T07 Settlement worker

**Depends on**: T06. **Read first**: `docs/architecture.md` §4–5, ADR 0003, ADR 0006 (holds),
`docs/domain.md` (settlement, corrections, debt). **Review gate**: money transaction.

## Goal
Settle every bet of a closed bucket exactly once per result version, surviving crashes (question 3).

## Scope
Receive (M, v, b); proceed only if the market's close barrier `closed_v ≥ v` (strong read), else return the
message; page through bets after the cursor with a
strong query (a bucket ends when the query returns no `LastEvaluatedKey`, never on a short page: a query also
stops at 1 MB); settle bets of a page in parallel, one transaction each, conditioned on
`settled_result_version < v`: bet state, wallet credit and hold (won or void), ledger transaction(s), events.
Lost bets write under `L#B#…`. Corrections reverse and re-settle with one net wallet update. Advance the
cursor only when every bet of the page is applied; heartbeat the message; drop it if the market moved past v.
AIMD on throttling with the 8k/s floor; at most 2 buckets per market per worker.

## Acceptance criteria
- **AC1** (Q3) Crash after 37 of 100 bets of a page committed, before the cursor: the redelivered page pays
  the other 63 and none twice (checkers: each bet settled once, wallets balanced).
- **AC2** Crash after the cursor, before the SQS delete: no effect on redelivery.
- **AC3** One bet of a page fails by throttling: the cursor does not advance until it is applied.
- **AC4** A stale worker holding v1 cannot settle a bet already at v2; a bet settled at v1 is reversed and
  re-settled at v2 with correct holds and, if the balance is short, debt.
- **AC5** A worker (or the watchdog) never sweeps before the market's close barrier, even if its own bucket is closed.
- **AC6** 500k bets across 128 buckets: rate per task and per market reported; the result feeds the T12 sizing.
- **AC7** Placement on a wallet racing the settlement credit of that wallet: both succeed, `seq` contiguous.
- **AC8** Several workers sweep one bucket at once (redelivery, lost lease): each bet is paid once; buckets of
  2.5 pages and of exactly 2 pages are swept to their end.

## Verify
`go test -tags=integration ./internal/app/settlement/worker/...`

## Done when
AC1–AC5, AC7 and AC8 pass; AC6 reported in the PR.
