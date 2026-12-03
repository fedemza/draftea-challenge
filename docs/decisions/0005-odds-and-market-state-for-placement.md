# 0005 Odds and market state for placement

Status: **Accepted** (2026-12-02)

**Context.**  
Placement validates up to 12k bets/s against current odds and market status within a 400 ms p99, with a
per-user tolerance of 0–5% (C2). We do not know whether the odds service pushes or only answers requests,
and assume ≈ 5k updates/s across ≈ 1,000 live markets **[A]**.

**Options considered.**  
- **Call the provider per bet**: Latency: The provider's, inside our p99; Cost/month: Provider limits unknown; Risk: Provider outage stops placement.
- **Local cache per task from Kafka**: Latency: < 0.1 ms; Cost/month: ≈ $0.4k of MSK egress, grows per task; Risk: Competes with business events.
- **Shared Redis (Valkey)**: Latency: ≈ 0.5–1 ms [V]; Cost/month: ≈ $0.27k (2 × r7g.large, Mexico); Risk: On the critical path; failover takes seconds.

**Decision.**  
`odds-ingest` writes odds and status to shared Redis, and status changes to the market item.
**Freshness is the provider pipeline's health**: a heartbeat with the provider's timestamp and our apply lag,
trusted only within bounds (e.g. 1 s / 500 ms **[A]**), cached 100 ms per task. After a failover the cache is
`synced = false` until a snapshot reloads it. An untrusted cache means a **bounded fallback** to the provider
(rate limit, single-flight, circuit breaker), then retryable rejections: never accept on unverified odds.

**What we give up.**  
Redis on the placement path; rejections while the cache is untrusted; the feed-lag window before a suspension
is seen (G11). The bucket close bounds what settlement admits (`domain.md` rule 6).

**What would make us change our mind.**  
A provider sustaining 12k req/s at low p99; a reconfirmation load at 0% tolerance that changes capacity.
