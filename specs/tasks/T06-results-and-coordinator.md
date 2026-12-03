# T06 Results intake and settlement coordinator

**Depends on**: T02. **Read first**: `docs/architecture.md` §4, ADR 0003, `docs/domain.md` (market result,
admission boundary), `docs/assumptions.md` G2. **Review gate**: settlement conditions.

## Goal
Every result is durably taken in, versioned, and fanned out to a sweep of all N closed buckets.

## Scope
- Market creation (admin command): market item with its bucket count N and selections, and N bucket state items
  `open`, written idempotently before the market accepts bets. Placement on a market without them is rejected.
- `results-ingest`: validate the snapshot, enqueue (M, v, `received_at`), ack the provider only after SQS
  accepted it.
- Coordinator: newer version → one transaction (result, `applied_result_version = v`, N progress items);
  same version → resume; lower → `MarketResultStale`; same version, different content → alarm, no effect.
  **On every path**: close all N buckets (idempotent) and verify them before enqueueing one message per bucket
  not yet swept; set the market's close barrier `closed_v = v` once all N are verified closed; delete the result
  message only after all are accepted. `TransactWriteItems` takes 100 actions in total: when N + 2 exceeds it,
  the version is stored first and progress items are created in idempotent batches.
- Watchdog: re-enqueue stalled buckets; alert at 45 s and 3 min projections; alarm on closed markets without
  a result after N minutes and pull from the provider.

## Acceptance criteria
- **AC1** Crash after closing 30 of 128 buckets: the replay closes the other 98 before any sweep message exists.
- **AC2** Crash after enqueueing half the bucket messages: the replay enqueues only buckets not yet swept;
  duplicates have no effect.
- **AC3** v2 arriving before v1: v1 is recorded stale and nothing is settled at v1.
- **AC4** Same version with a different snapshot raises the conflict alarm and changes nothing.
- **AC5** A market with 1,280 buckets is fanned out correctly (batched progress items), including a crash after the
  version is stored and before every progress item exists: the replay creates the missing ones.
- **AC8** Placement on a market whose bucket items were never created is rejected.
- **AC6** The market is reported complete only when all N buckets are swept to their end.
- **AC7** `received_at` → all buckets closed is emitted as a metric (target ≈ 1 s [A]).

## Verify
`go test -tags=integration ./internal/app/settlement/coordinator/... ./cmd/results-ingest/...`

## Done when
AC1–AC7 pass with the invariant checkers.
