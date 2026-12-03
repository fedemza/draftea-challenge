# Operations

**[B]** brief · **[C]** calculated · **[A]** assumption · **[V]** to verify in the load test. Prices: AWS Price List,
mx-central-1 (2026-11), +5% over us-east-1. Model inputs [A]: 45% of bets won or void, 10% rejected, items ≤ 1 KB.

## 1. Capacity
An accepted placement costs **17 WRU** (6-item transaction, GSI1, publisher cursor and TTL) and 6 RRU plus
20 balance reads; an average settlement **10.7 WRU** and 3.5 RRU [C].

| Per second [B, A] | Placements + settlements | WRU | RRU | Events |
|---|---|---|---|---|
| Peak / burst (S1) | 4k / 12k | 70k / 211k | 106k / 317k | 8k / 25k |
| S2: + 500k market | 12k + 7.9k | 296k | 344k | 37k |
| S3: 2M at match end | 12k + 31.7k | **550k** | 426k | 71k |

- **Pre-warm** to S3 + 20%: ledger 168k W / 321k R, events 256k W, control 117k W, betting 105k W, GSI1 15k W;
  one-time ≈ **$0.5k** (one provisioned-unit hour per unit raised [V]). Settlement floor 6.7k/s (ADR 0003).
- **Buckets** fixed at market creation: N ≥ (placement peak + settlement rate) × 2 WRU ÷ 500 → **80** for 500k.
- **Kafka** 71 MB/s raw at S3; 5× fan-out nears one cluster's 400 MB/s egress: producer compression (≈ 3× [A]).
- **Hot store** 1.6 / 3.2 / 4.8 TB at 100 / 200 / 300 bets/s; one user bets every 3–17 s in a burst.

| Tasks (Fargate ARM, 1 vCPU / 2 GB) [A] | Per task /s | Off-live | Live avg | Big match |
|---|---|---|---|---|
| `wallet-api` | 1k reads or 300 bets | 6 | 14 | **420** |
| `settlement` / `stream-jobs` | 1k bets / 5k events | 2 / 4 | 2 / 4 | 40 / 16 |

Ingest and payments: 2 tasks each. Hours fit the monthly average [A]: 510 h at half rate, 220 live h (≈ 430
bets/s at 200/s), 8 big matches × 3 h. A burst needs 280 `wallet-api` tasks; 300 would leave 200 after an AZ
loss, so big matches run **420** (N+1 AZ, ≈ +$0.16k/month). Settlement keeps 27 of 40: within the 5-min floor.

## 2. SLOs

| SLO | Objective | Measured by |
|---|---|---|
| Availability | **99.95% in live windows** (calendar ∪ feed in-play) [B] | Good ÷ valid requests; 5xx, 503 and timeouts are bad |
| Latency | p99 < 400 ms server side, per 5 min [B] | ALB target time + `wallet-api` histogram by outcome |
| Settlement | 95% ≤ 60 s, all ≤ 5 min from `received_at` [B] | Watchdog projection; alerts at 45 s and 3 min |
| Money, events | Amount mismatch pages at once; lag p99 < 5 s [A] | Chain checks, reconciliation, oldest unpublished |

Burn-rate alerts (1 h at 14.4×, 6 h at 6×); over 50% of the budget freezes risky changes. No deploys from 2 h
before a big match until it ends, except rollbacks and approved fixes.

## 3. Failure modes (all money-safe)
| Failure | Response |
|---|---|
| AZ lost | Tasks in the other two AZs; managed stores are multi-AZ |
| DynamoDB throttling | AIMD down to the settlement floor; placement shedding last (C6) |
| Redis failover or stale feed | Bounded provider fallback, then retryable rejections (ADR 0005) |
| Publisher or MSK down | Events wait in DynamoDB (TTL only after publishing); Scan catch-up after 24 h |
| Worker crash / poison message | Redelivery, conditions skip paid bets / DLQ after 5 attempts with alarm |
| Provider down | Closed markets without result trigger pull or audited load; deposits wait for retries |
| Bad deploy | Canary on errors, p99, invariants and publisher lag; automatic rollback |

## 4. Losing the Region
Recovery is abroad (us-east-2 [A]; residency C5): daily AWS Backup copies, event evidence replicated with
S3 RTC (an AWS target, not a bound on our RPO), infrastructure as code. RPO ≈ 1–2 min typical, not guaranteed;
RTO hours. Global
tables rejected: MREC does not replicate transactions as a unit; MRSC lacks transactions, TTL and Mexico;
a standby adds ≈ $11–13k/month. At 4 h the recovery **starts**; nothing reopens until the old Region is
fenced (IAM deny, provider credentials, edge routing) and checks pass. Edge logs and payment-provider records
are complementary evidence only: they miss operations whose response was lost and internal ones such as
settlements. If completeness cannot be shown, reopening is Draftea's decision. Withdrawals reopen last.
RPO 0 needs another architecture.

## 5. What breaks first at 10× (question 7)
10× = 120k placements/s, 3.2M reads/s, 20M bets settling: 5.5M WRU/s, 712k events/s. (1) **MSK Serverless
and the publisher** (throughput, ≈ 2,100 Streams shards, Lambda concurrency, 3,000 connections) → MSK Express,
long-lived producers. (2) **Market buckets** → N = 796. (3) **Quotas** (DynamoDB, Fargate) and Redis cluster mode.
Cheap fixes now; migrate when MSK egress, Lambda concurrency or connections pass 50% of their limit.

## 6. Rollout
Shadow mode, then cohorts 1% → 100% (G14); a wallet moves at a quiescent point with its full state. Before
the first big match: quotas, pre-warm, LCU reservation, load test at S3 (≈ $1.5k/h [C]) to measure every [V].
Per match: buckets fixed at creation, T−2 h freeze, T−30 min scale-out, T−15 min readiness check; scale down
only after settlement. Deploys: changed digests, canary with automatic rollback, consumers before producers.

## 7. Cost per month (USD)

| Service | 100/s | 200/s | 300/s |
|---|---|---|---|
| DynamoDB requests (writes + reads) | 5,904 | 11,803 | 17,707 |
| DynamoDB storage, PITR, daily export | 842 | 1,684 | 2,526 |
| MSK Serverless, Firehose, Lambda publisher | 1,000 | 1,270 | 1,538 |
| S3 archive (year 5) + regional recovery | 429 | 858 | 1,287 |
| Fargate + ALB (LCU reservation) | 1,314 | 1,464 | 1,607 |
| ElastiCache Valkey (2 × r7g.large) | 269 | 269 | 269 |
| CloudWatch, network, SQS, Athena | 904 | 1,154 | 1,404 |
| **Total** | **≈ 10.7k** | **≈ 18.5k** | **≈ 26.3k** |

Writes (9.7k at 200/s) are 52% of the bill, 58% of them on `events` and `control` (ADR 0008 and publishing
guarantees). Levers after measuring: one cursor write per batch, events under 1 KB, provisioned baseline [V].
