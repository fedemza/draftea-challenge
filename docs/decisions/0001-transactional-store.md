# 0001 Transactional store for wallets, ledger and bets

Status: **Accepted** (2026-12-02). Amended in stages 5–7R: see the revision history.

**Context.**  
Balance check, ledger entries, bet, events and idempotency keys must commit atomically, at S1 12k to S3
≈ 44k money operations/s, with a path to 10×, run by 6 people. No operation touches two user wallets.

**Options considered (AWS docs, 2026-12-02).**  
| | **DynamoDB on-demand** | Aurora PostgreSQL, one writer | Aurora Limitless / own shards |
|---|---|---|---|
| Write ceiling | 1,000 WCU per partition; quotas adjustable | Unpublished: needs a benchmark | Vendor claim only |
| Atomicity | 100 items, 4 MB; conflicts cancel | Full ACID | No SERIALIZABLE |
| Cost at 200 bets/s | ≈ $14k/month for data (stage 7) | ≈ $6–16k sized for peak [V] | ACU price unpublished |

Cost does not decide: the gap is within both estimates' error. MongoDB: no gain, third-party or partial.

**Decision.**  
**DynamoDB, on-demand, four tables, single Region, multi-AZ.** Wallets keyed by user; bets by market and a
bucket count fixed at market creation; no hot key above 1,000 WCU. Every state change writes its event items
(one per affected aggregate, ADR 0008) in the same `TransactWriteItems`. Placement checks its bucket is open
inside that transaction, so a closed market admits nothing and no bet escapes the sweep.

**What we give up.**  
Ad-hoc SQL (exports and Athena instead); a strict key design; 100-item transactions; mandatory quota raises
and pre-warm to ≈ 574k WRU/s across the tables before the first flagged match.

**What would make us change our mind.**  
A benchmark of one Aurora writer sustaining S3 with a good p99; a regulator needing online relational
queries; DynamoDB conflict rates under burst that break the p99.
