# Operations

## 1. Capacity

Every number is tagged by origin: **[B]** given in the brief · **[C]** calculated from tagged
inputs · **[A]** our assumption (question for Draftea) · **[V]** a claim to verify before relying on it.

### Inputs
| Input | Value | Tag |
|---|---|---|
| Placements: quiet / peak / burst after a goal | 200 / 4,000 / 12,000 per s (burst ≈ 60 s) | B |
| Balance reads | 20 per bet placed | B |
| Open bets on one popular market | up to 500,000 | B |
| Settlement | 95% of a market in 60 s, 100% in 5 min | B |
| Placement p99 / availability | < 400 ms server side / 99.95% | B |
| Concurrent users at peak | 400,000 | B |
| Yearly average placement rate | 200/s base; 100/s and 300/s kept as cost scenarios | A |
| Bets resolving together at a big match's end (all markets) | 0.5M–2M | A |
| Share of concurrent users actively betting in a burst | 10–50% | A |
| Deposits and withdrawals | < 50/s | A |

### Load
| Flow | Quiet | Peak | Burst | Tag |
|---|---|---|---|---|
| Placements | 200/s | 4,000/s | 12,000/s (720k in one minute) | B |
| Balance reads | 4k/s | 80k/s | 240k/s | C |
| Settlement for 95% of N bets in 60 s | 0.95·N/60: 7.9k/s for 500k, 15.8k/s for 1M, 31.7k/s for 2M | | | C |

Balance reads at 240k/s need their own read capacity, with read-your-writes for the user's own
actions (C3). Resolved in ADR 0006: strong reads on DynamoDB, sized and pre-warmed for 240k RRU/s. One placement ≈ 5–6 row writes plus a
balance update and an outbox record in one atomic unit **[A]** (from the stage 2 model).

### Concurrency scenarios (how the system responds, not all sized for)
| Scenario | Money transactions/s demanded | Tag |
|---|---|---|
| S1 Burst alone, or one 500k market settling at peak (7.9k + 4k) | 12k | C |
| S2 Burst during one 500k market settlement | 12k + 7.9k ≈ 20k | C |
| S3 Burst during a match end resolving 1M / 2M bets | 12k + 15.8k ≈ 28k / 12k + 31.7k ≈ 44k | C, A |

Response rule **[A]**: placement has priority (it carries the latency and availability SLOs),
but settlement keeps a **reserved minimum share** of write capacity so it is never starved during
long high-traffic periods; above that floor it uses whatever placement leaves. The floor must at
least cover the 5-minute bound for the largest simultaneous resolution (2M bets / 300 s ≈ 6.7k/s **[C]**).
Simulated with a hypothetical capacity of 18k/s and no floor **[V]** (one-second steps, burst then peak):

| Scenario | 95% settled at | 100% settled at | 60 s target | 5 min bound |
|---|---|---|---|---|
| S2 (500k) | 69 s | 70 s | missed by ~9 s | met |
| S3 (1M) | 103 s | 106 s | missed | met |
| S3 (2M) | 170 s | 178 s | missed | met |

Finding **[C]**: at 18k/s the hard 5-minute bound holds in every scenario, but the 60 s target
is missed whenever settlement overlaps a burst. **The SLOs are not relaxed [decision]**: stage 4
evaluates which architecture meets them in S2–S3 (≈ 20k–44k/s), at what cost, and the alternatives.
The target is per market, so many simultaneous markets is the dominant case, not one large market.

**Placement and settlement do not cost the same [A, V]**. A placement is one synchronous commit
(idempotency record, bet, transaction, 2 entries, wallet balance, outbox ≈ 7 rows). A settlement
writes ≈ 7 rows for a winner and ≈ 5 for a loser (no user wallet change), but it can batch many bets
per commit. "Transactions/s" above is therefore a first approximation. Capacity is re-expressed in
commits/s and row writes/s once the store is chosen, and the relative cost is measured.

### Per-user contention
720k bets in a burst minute over the active share of 400k concurrent users **[C, A]**:
10% active → 18 bets/user/min (one per 3.3 s); 25% → 7.2 (8.3 s); 50% → 3.6 (17 s). Even at 10%
the average gap is two orders of magnitude above a single write (tens of ms **[V]**), so per-wallet
serialisation is not a throughput risk on average. The risk is the tail: power users and bots
firing parallel requests. That is the correctness case of question 1, plus rate limiting.
The bet distribution per user is a question for Draftea.

### Hot spots
1. **System accounts** `stakes_in_play` and `house` take a write on every placement and settlement
   (12k–44k/s). A stored running balance there serialises everything. Alternatives: stage 4.
2. **Popular market**: status and odds read at up to 12k/s per market; 500k bets read by market at settlement.
3. **Balance reads**: 240k/s, see above.
4. **One user's wallet**: only for that user's own races.

### Latency budget (400 ms p99) [V]
The split is a target, not a measurement: edge, auth and validation; market status and odds
check; atomic write; retries and failover. Its two largest unknowns: **(a)** how the odds
service delivers prices. Push (stream) allows a local in-memory check; request/response puts
the provider's latency inside our p99 at 12k/s. **(b)** the atomic write's p99 under burst
contention. Both are measured before claiming any headroom (stage 4, and the code slice if built).

### Settlement throughput [V]
Workers needed = demanded rate ÷ measured per-worker rate. Work is split into idempotent chunks
per (bet, result version), so a crashed chunk is reprocessed safely. Per-worker throughput is
unknown; the database write rate is expected to bind first.

### Storage
Bytes per bet **[A]**: bet 300 · placement transaction 500 (header 200 + 2 entries × 150) ·
settlement transaction 650 (header + 3 entries, the winner case) · idempotency record 150.
Raw 1,600 B; ×2 for indexes in the transactional store = 3,200 B.

| Yearly avg | Bets/day | Hot store, 90 days | Archive, 5 years (raw, no indexes, no idempotency) | Tag |
|---|---|---|---|---|
| 100/s | 8.6M | 2.5 TB | 23 TB | C |
| **200/s** | **17.3M** | **5.0 TB** | **46 TB** | C |
| 300/s | 25.9M | 7.5 TB | 69 TB | C |

The earlier "100 TB" was 5 years **in transactional format** (with indexes and idempotency records),
which is not what is archived. Not included: corrections, deposits and withdrawals (low volume),
outbox rows (deleted after publishing), event-log retention, backups and replicas, analytics
copies. Columnar compression in the archive would shrink it further **[V]**. Archive integrity rules
(late corrections, old duplicates): `data-and-events.md`.

### Availability
99.95% ≈ 22 min of placement downtime per month **[C]**. Failover duration of the chosen store **[V]**.

### 10× (question 7)
120k placements/s and 2.4M balance reads/s **[C]**. A single write primary and any shared-account
hot row break first. A placement touches one user's wallet and no other user's data, so wallets
can be partitioned by user id (stage 4).

## Rollout (stage 7 draft)
**Delivery** (decision 5.1). CI builds every binary reproducibly (`-trimpath -buildvcs=false` [V]) and deploys
only units whose image digest changed. Mixed versions run at once, so items, messages and events stay
compatible for one release: add fields first, remove later, deploy consumers before producers. All ECS
units share one service template; alarms are grouped by symptom (placement, settlement, money movement).
