# 0007 AWS region

Status: **Accepted** (2026-12-02)

## Context
Users are in Mexico today, and a second country is planned within 12 months. Data residency requirements
are unknown (C5). The design runs in one region, multi-AZ (C5). Every service chosen in ADRs 0001–0006
must exist in that region, and the cost estimates so far used us-east-1 prices.

## Options considered (AWS announcements and the AWS Price List, checked 2026-12-02)
| | us-east-1 (N. Virginia) | **mx-central-1 (Mexico Central)** | Hybrid: data in Mexico, bus in us-east-1 |
|---|---|---|---|
| Services | All | DynamoDB + Streams; MSK Serverless (Apr 2026); Firehose with MSK source (Feb 2025); ElastiCache, ECS/Fargate, Lambda, SQS, S3, Glacier Deep Archive priced | All |
| Residency (C5) | At risk if data must stay in Mexico | Met | Not met: events carry money data |
| Latency to users | +~50–60 ms RTT [V], outside the 400 ms server p99 (G9) | Lowest | As Mexico for the API |
| Cost/month at 100/200/300 bets/s (computed so far) | $6.2k / $11.3k / $16.5k | $6.5k / $11.9k / $17.3k (≈ +5%) | Plus cross-region transfer |

## Decision
**mx-central-1, single region, multi-AZ.** We accept ≈ +5% (≈ +$0.56k/month at 200/s) to remove the
regulatory risk, cut user latency and avoid a later region migration. No earlier ADR changes. All cost
figures from now on use Mexico prices. ElastiCache, Fargate and S3 prices are assumed at +5% **[A]**.

**To verify before rollout in mx-central-1**: ElastiCache Valkey (fallback: Redis OSS, about 20% more per
node); DynamoDB export to S3 (incremental) and warm throughput; at least 3 Availability Zones; Glacier
Deep Archive storage class.

**Deferred to stage 7 (operations)**: behaviour during a full regional outage, DR region choice, and RPO/RTO.

## What we give up
≈ 5% higher cost. A younger region, where features may land later than in us-east-1. Every new
dependency must be checked for availability in Mexico.

## What would make us change our mind
A feature critical to ADRs 0001–0006 missing in mx-central-1. Draftea confirming that there is no
residency requirement and that latency does not matter.
