# 0001 Transactional store for wallets, ledger and bets

Status: **Accepted** (2026-12-02). Amended 2026-12-02 (stage 5): see the revision history.

## Context
The store is the source of truth for money. It must atomically write the balance check, ledger
entries, the bet and the event record, with unique idempotency keys. It must sustain the stage 3
scenarios without relaxing the SLOs: S1 12k, S2 ≈ 20k and S3 ≈ 28k–44k money operations/s, with a
path to 10×. A team of 6 runs it on-call. No operation touches two user wallets.

## Options considered (checked against AWS docs on 2026-12-02; prices us-east-1)
| | DynamoDB on-demand | Aurora PostgreSQL, one writer | Aurora Limitless / own shards |
|---|---|---|---|
| Write ceiling | 1,000 WCU per partition; table quota 40k, adjustable; transactions cost 2× | No published number; needs a benchmark | "Millions of writes/s" (vendor claim) |
| Bursts | Instant up to 2× previous peak; beyond that, pre-warm (paid, irreversible) | Fixed capacity: no warm-up, hard ceiling | Fixed per shard |
| Atomicity | TransactWriteItems: 100 items, 4 MB; conflicts cancel | Full ACID | No SERIALIZABLE, no RDS Proxy, no replication source |
| Failover / SLA | No failover; 99.99% | < 60 s, often < 30 s; 99.99% | As Aurora |
| Cost/month, 100/200/300 bets/s | ≈ $4.1k / $8.2k / $12.3k incl. events (volume-driven) | ≈ $6–16k sized for peak; −45% reserved (1 yr). Prices from a third-party aggregator | ACU price not published |

MongoDB (Atlas or DocumentDB) was discarded in stage 0–4 discussion: no advantage over DynamoDB for
this access pattern, and either a third-party vendor or partial compatibility.

## Decision
**DynamoDB, on-demand, single region, multi-AZ.**
- Wallets partitioned by user; bets partitioned by `market#bucket` (buckets configured per market,
  fixed at market creation from expected volume, 80 for a 500k market, stage 7), with a user-history GSI. No hot key above 1,000 WCU; no GSI keyed by market.
- Every state change and its **event item** (transactional outbox, one event per business fact) are
  written in one `TransactWriteItems`. Streams publishes them; event items live 7 days (TTL) for replay;
  longer windows come from PITR incremental export.
- Late bets: settlement marks the market with a strongly consistent write before sweeping buckets; a
  consumer of `BetPlaced` events on the bus (ADR 0008) settles any bet whose market already has a result. Settlement is a
  conditional update, idempotent per (bet, result version).

## What we give up
Ad-hoc SQL for audit and reconciliation (exports to S3 + Athena instead); a strict key design;
transactions limited to 100 items and cancelled on conflict; 24 h Streams retention (covered by event
items); **mandatory rollout steps**: raise each table's quota (≈ 550k WRU/s across the four tables for S3 with 2M bets, stage 7) and pre-warm before the
first big match, or the first burst is throttled.

## What would make us change our mind
A benchmark showing one Aurora writer sustains S3 with comfortable p99; a regulator requirement for
online relational queries; DynamoDB transaction conflict rates under burst that break the p99.

## To verify
PITR incremental export window limits; whether concurrent `ConditionCheck`s on one item conflict;
prices in the Mexico region.
