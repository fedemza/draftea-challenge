# T05 Odds ingest and freshness guard

**Depends on**: T02 (it writes the market item); T03 consumes its port. **Read first**: ADR 0005, `docs/assumptions.md` C2, G11.

## Goal
`odds-ingest` keeps Redis current and placement trusts it only when the provider pipeline is healthy.

## Scope
Provider adapter behind a port (the provider's protocol is unknown [A]: implement a fake feed plus the port).
Writes odds, market status and a heartbeat (provider timestamp, apply lag) after applying messages;
status changes also go to the market item. `synced = false` after a restart or failover until a snapshot
reload. Placement side: freshness check with a 100 ms local cache, bounded synchronous fallback (rate limit,
single-flight, circuit breaker).

## Acceptance criteria
- **AC1** Heartbeat older than the bound, or apply lag above it, makes placement use the bounded fallback; with no
  fallback budget or an open circuit it rejects with a retryable error. A verified fallback answer is accepted.
- **AC2** After a simulated failover, nothing is accepted until the snapshot sets `synced = true`.
- **AC3** 1,000 concurrent placements on one market with the cache untrusted cause ≤ the configured number of
  provider calls (single-flight and rate limit).
- **AC4** A suspension applied before a heartbeat is visible to placement whenever that heartbeat is.

## Verify
`go test -tags=integration ./internal/app/odds/... ./internal/adapters/redis/...`

## Done when
AC1–AC4 pass. Open question kept in G11: per-selection freshness and the validate-then-commit race.
