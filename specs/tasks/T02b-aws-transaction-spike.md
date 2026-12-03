# T02b Spike on real DynamoDB: bucket-check conflicts (run before T03 goes to production)

**Depends on**: T02. **Read first**: ADR 0001 (conditional decision),
`docs/architecture.md` §3–4. **Needs**: a human-provisioned test AWS account (`guardrails.md` rule 17).

## Why first
The admission boundary relies on every placement checking its bucket item inside the transaction. DynamoDB
cancels a transaction that touches an item another transaction holds. If concurrent `ConditionCheck`s on one
item conflict, a burst (≈ 150 bets/s per bucket) would cancel most placements. DynamoDB Local does not model
transaction conflicts, so only a real table can answer. Nothing else is built for production until it does.

## Scope
Build `cmd/spike-bucket-conflicts` on the T02 adapter and its placement transaction (7 items, bucket check
included). A human runs it in the test account: on-demand tables in mx-central-1 with a unique prefix, one
market with N buckets, one funded wallet per in-flight bet (so conflicts measured are on the bucket item),
concurrent placements at 12.5, 50 and 150 bets/s per bucket for 60 s each, then the same load closing the
buckets midway; tables deleted after, also on failure. It refuses to start without
`CONFIRM_TEST_ACCOUNT=yes`, and a failed bucket close fails the run (it is never ignored).

## Acceptance criteria
- **AC1** Reports, per rate: placements attempted, committed, cancelled by `TransactionConflict`, cancelled by
  conditions, and p50/p99 of the transaction.
- **AC2** Reports the time from "close requested" to "all buckets closed" under load.
- **AC3** Invariant checkers pass: no overdraft, every committed bet found by the sweep, none settled twice.
- **AC4** Decision recorded in `ai/log.md` and ADR 0001's revision history: conflicts ≤ 1% at 150/s per bucket
  keep the design; above that, switch to the fallback (late-bet detection from `betting` Streams, which is the
  second allowed reader, plus a re-sweep at T+N s) or to K admission items per bucket.

## Done when
AC1–AC4 are recorded. Cost: on-demand requests only (≈ $5 per full run [C]); no infrastructure stays up.
