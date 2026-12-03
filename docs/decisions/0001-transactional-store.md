# 0001 Transactional store for wallets, ledger and bets

Status: **Accepted** (2026-12-02). Amended in stages 5–7R: see the revision history.

**Context.**  
Balance check, ledger entries, bet, events and idempotency keys must commit atomically, at S1 12k to S3
≈ 44k money operations/s, with a path to 10×, run by 6 people. No operation touches two user wallets.

**Options considered (AWS docs, 2026-12-02).**  
- **DynamoDB on-demand**: 1,000 WCU per partition, quotas adjustable; 100-item transactions that cancel on
  conflict; ≈ $14k/month for data at 200 bets/s.
- **Aurora PostgreSQL, one writer**: full ACID; write ceiling unpublished (needs a benchmark); ≈ $6–16k [V].
- **Aurora Limitless**: no SERIALIZABLE; price unpublished. **MongoDB**: no gain, third-party or partial.

Cost does not decide: the gap is within both estimates' error.

**Decision.**  
**DynamoDB, on-demand, four tables, one Region, multi-AZ.** Wallets keyed by user, bets by market bucket; every
state change writes its events in the same transaction (ADR 0008). Placement checks its bucket is open in that
transaction, so no bet escapes the sweep. **Conditional**: DynamoDB cancels transactions that share an item;
if checks on one bucket item conflict, a burst (≈ 150 bets/s per bucket) cancels most placements. T02b
measures it first on real DynamoDB; above 1% we switch to late-bet detection from `betting` Streams plus a re-sweep.

**What we give up.**  
Ad-hoc SQL (exports and Athena); a strict key design; mandatory quotas and pre-warm (≈ 574k WRU/s).

**What would make us change our mind.**  
T02b above 1%; an Aurora writer benchmarked at S3; a regulator needing online relational queries.
