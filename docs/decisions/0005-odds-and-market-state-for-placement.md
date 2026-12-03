# 0005 Odds and market state for placement

Status: **Accepted** (2026-12-02)

## Context
Placement validates up to 12k bets/s against current odds and market status inside a 400 ms p99. A
suspended market always rejects. The odds tolerance is per user, 0–5%, default 0% (C2, to validate with
business). We do not know whether the odds service pushes a feed or only answers requests **[A]**;
we assume ≈ 5k odds updates/s across ≈ 1,000 live markets **[A]**.

## Options considered (ElastiCache prices checked 2026-12-02, us-east-1)
| | Synchronous call per bet | Local cache per task via compacted Kafka topic | **Shared Redis (ElastiCache Valkey)** |
|---|---|---|---|
| Latency | Provider's, inside our p99 | < 0.1 ms | ~0.5–1 ms [V] |
| Cost/month | Provider limits unknown | ≈ $0.4k of MSK egress, growing with every task [A] | ≈ $256 (primary + replica, r7g.large at $0.1752/h) |
| Risk | Provider outage stops placement | Competes with business events for 400 MB/s of egress | On the critical path; failover takes seconds; async replication can lose writes |

## Decision
**An odds-ingest service** is the anti-corruption layer for the provider. It writes normalised odds and
market status to **shared Redis (node-based, Multi-AZ)**, and status changes to the DynamoDB market item
for settlement.
- **Freshness means the provider pipeline is healthy, not just that our service is alive.** Ingest writes a
  `feed_heartbeat` only after successfully applying provider messages. The heartbeat carries the
  provider's last message timestamp or sequence (or its keepalive) and our apply time. Placement trusts
  the cache only if `now − provider_ts ≤ X` and `apply_lag ≤ Y` (e.g. 1 s / 500 ms **[A]**). Redis replicates
  in order: if the heartbeat survived a failover, everything written before it survived too, including suspensions.
- **No trust during recovery.** After a Redis failover or an ingest restart, the cache is marked
  `synced = false` (or the key is missing). Ingest reloads a full snapshot from the provider, then sets
  `synced = true` with a new epoch. Placement only uses the cache when it is synced and fresh.
- **Bounded synchronous fallback.** When the cache is not trusted, placement queries the provider
  through a global rate limiter (budget agreed with the provider **[A]**). Concurrent requests for one market
  share a single call (single-flight, short TTL). A circuit breaker opens on provider errors. With no budget
  or an open circuit, placement rejects with a retryable error. We never accept on unverified odds.
- **Metrics from day one**: rejection and reconfirmation rate per tolerance level, cache trust ratio, fallback
  rate, heartbeat lag.

## What we give up
Redis on the placement path. Rejected bets while the cache is untrusted and the fallback budget is used up.
The feed-lag window before a suspension is seen (past-posting, G11, out of scope).

## What would make us change our mind
A provider that sustains 12k req/s with low p99 (then call it directly). A measured reconfirmation load at 0%
tolerance large enough to change the placement capacity numbers.
