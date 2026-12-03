# Operations

**[B]** brief · **[C]** calculated · **[A]** assumption · **[V]** to verify in the load test. Model and prices:
`scripts/capacity_cost_model.py` (AWS Price List, mx-central-1, 2026-11). Inputs [A]: 45% of bets won or void,
10% rejected, items ≤ 1 KB, volume and peaks as in G15.

## 1. Capacity
An accepted placement costs **19 WRU** (7-item transaction with the bucket check, GSI1, cursor, TTL) and 6 RRU
plus 20 balance reads; a settlement **10.7 WRU** and 3.5 RRU [C]. Hot store 1.6 / 3.2 / 4.8 TB at 100 / 200 / 300/s.

| Per second [B, A] | Placements + settlements | WRU | RRU | Events |
|---|---|---|---|---|
| Peak / burst (S1) | 4k / 12k | 78k / 235k | 106k / 317k | 8k / 25k |
| S2: + 500k market | 12k + 7.9k | 320k | 344k | 37k |
| S3: 2M at match end | 12k + 31.7k | **574k** | 426k | 71k |

- **Pre-warm** to S3 + 20% (W / R): ledger 168k / 321k, betting 133k, events 256k / 85k, control 117k / 101k,
  GSI1 15k; one-time ≈ **$0.5k** (one provisioned-unit hour per unit raised [V]). Settlement floor **8k/s**.
- **Buckets** fixed at market creation: N ≥ (placement peak + settlement rate) × 2 WRU ÷ 500 → **80** for 500k.
- **Publisher at 1×**: `events` at 256k WCU has ≈ 256 partitions, so ≈ 256 Streams shards and Lambdas [C, V].
  With a 100 ms batching window, provisioned concurrency in live windows (no cold reconnect storms) and one
  producer per environment: ≈ 1.5k Kafka connections of 3,000 and ≈ 8k requests/s of 15,000 [C, V]. Kafka
  carries 71 MB/s raw at S3; with 5× fan-out, producer compression (≈ 3× [A]) is mandatory.

| Tasks (Fargate ARM, 1 vCPU / 2 GB) [A] | Per task /s | Off-live | Live window | Flagged match |
|---|---|---|---|---|
| `wallet-api` | 1k reads or 300 bets | 6 | **141** | **420** |
| `settlement` / `stream-jobs` | 1k bets / 5k events | 2 / 4 | 2 / 4 | 40 / 16 |

Live windows hold the 4k/s sustained peak (94 tasks) with N+1 AZ: 141. Fargate cannot react within a 60 s burst,
so 12k bursts are assumed only in flagged matches (G15), pre-scaled to 420 (280 survive an AZ loss).

## 2. SLOs

| SLO | Objective | Measured by |
|---|---|---|
| Availability | **99.95% of valid requests in live windows** (calendar ∪ feed in-play) [B]: ≈ 6.6 min/month | 5xx, 503 and timeouts are bad |
| Latency | p99 < 400 ms server side, per 5 min [B] | ALB target time + `wallet-api` histogram by outcome |
| Settlement | 95% ≤ 60 s, all ≤ 5 min from `received_at` [B] | Watchdog projection; alerts at 45 s and 3 min |

Money: any amount mismatch pages at once; publisher lag p99 < 5 s [A]. Four dependencies at 99.99% give ≈ 99.96%
on paper, before our own deploys. Burn-rate alerts (1 h at 14.4×, 6 h at 6×); over 50% spent freezes risky
changes; no deploys around flagged matches except rollbacks and approved fixes.

## 3. Failure modes (all money-safe)
| Failure | Response |
|---|---|
| AZ lost | Tasks in the other two AZs; managed stores are multi-AZ |
| DynamoDB throttling | AIMD down to the settlement floor; placement shedding last (C6) |
| Redis failover or stale feed | Bounded provider fallback, then retryable rejections (ADR 0005) |
| Publisher, MSK or Firehose down | Events stay in DynamoDB until their S3 copy is confirmed; Scan catch-up after 24 h |
| Worker crash / poison message | Redelivery, conditions skip paid bets / DLQ after 5 attempts with alarm |
| A provider silent | Withdrawal stays `Unknown` with funds reserved; a closed market without result is pulled or loaded |
| Bad deploy | Canary on errors, p99, invariants and publisher lag; automatic rollback |

## 4. Losing the Region
Recovery abroad (us-east-2 [A], C5): daily AWS Backup copies, evidence replicated with S3 RTC, infrastructure as
code. RPO is the measured replication lag, not guaranteed; RTO hours. Global tables rejected (MREC does not
replicate transactions as a unit; MRSC lacks transactions, TTL and Mexico). At 4 h recovery **starts**; nothing
reopens until the old Region is fenced (IAM deny, provider credentials, edge routing). A wallet reopens only if
**provably complete**: its money inputs arrive through Draftea's edge, whose logs outside our Region list them
even if the response was lost; settlements are recomputed; withdrawals matched to the provider. Wallets with
inputs after the last replicated event stay frozen; without complete edge logs (C5) none reopens. RPO 0 needs
another architecture.

## 5. What breaks first at 10× (question 7)
10× = 120k placements/s, 2.4M balance reads/s, 20M bets settling: 5.7M WRU/s, 4.3M RRU/s, 712k events/s.
(1) **MSK Serverless and the publisher**: throughput, ≈ 2,100 shards, connections → MSK Express and long-lived
producers. (2) **Market buckets** → N = 796, so progress items are created in idempotent batches (> 100 items).
(3) **Quotas** (DynamoDB, Fargate) and Redis cluster mode. Migrate when MSK egress, Lambda concurrency,
connections or requests pass 50% of their limit.

## 6. Rollout
Shadow mode, then cohorts 1% → 100% (G14): a wallet, its callbacks and its settlements move together at a
quiescent point. Before the first flagged match: quotas, pre-warm, LCU reservation, load test at S3 (≈ $1.5k/h
[C]) measuring every [V]. Per flagged match: T−2 h freeze, T−30 min scale-out, T−15 min readiness check;
scale down only after settlement. Deploys: changed digests, canary with automatic rollback, consumers first.

## 7. Cost per month (USD, ±25% [A])

| Service | 100/s | 200/s | 300/s |
|---|---|---|---|
| DynamoDB requests | 6,247 | 12,494 | 18,742 |
| DynamoDB storage, PITR, daily export | 860 | 1,720 | 2,580 |
| MSK, Firehose, Lambda (publisher, S3 confirmer) | 1,474 | 1,809 | 2,145 |
| S3 archive (year 5, batched objects) + regional recovery | 435 | 871 | 1,306 |
| Fargate (live-window floor) + ALB | 2,404 | 2,497 | 2,590 |
| ElastiCache, CloudWatch, network, SQS, Athena | 1,173 | 1,423 | 1,673 |
| Staging and load environment (10% [A]) | 1,259 | 2,081 | 2,904 |
| AWS Business Support (tiered [V]) | 1,270 | 1,903 | 2,536 |
| **Total** | **≈ 15.1k** | **≈ 24.8k** | **≈ 34.5k** |

Writes are ≈ 42% of the bill, mostly `events` and `control`; an item growing to 2 KB adds ≈ $0.7k at 200/s.
Levers after measuring: one cursor write per batch, smaller events, provisioned baseline [V].
