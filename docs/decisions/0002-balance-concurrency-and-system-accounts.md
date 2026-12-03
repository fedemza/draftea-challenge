# 0002 Balance concurrency control and system accounts

Status: **Accepted** (2026-12-02). Amended 2026-12-02 (stage 5): see the revision history.

## Context
Two bets for the same user can arrive at the same instant and together exceed the balance
(brief question 1). The balance must never go negative except through a correction, and every
wallet needs a total order of entries for the regulator (invariant 6). Every placement and settlement
also posts an entry to a system account (`stakes_in_play`, `house`): 12k–44k writes/s on one key if
those accounts hold a stored balance, against a 1,000 WCU per-partition limit (ADR 0001).

## Options considered
**Wallet balance**
- A. Conditional update without a prior read (`balance ≥ stake`). One call, but it cannot assign the
  next per-wallet sequence number, so there is no total order per wallet, and it cannot express hold rules.
- **B. Optimistic concurrency**: consistent read of the wallet, then `TransactWriteItems` conditioned on
  `seq = read_seq` and `balance ≥ stake`; the ledger item key is `seq + 1`. Costs one extra read.
- C. Serialise each user's commands through a queue partitioned by user. No conflicts, but it adds queue
  latency, a dependency on the placement path, and complexity for a contention we do not have
  (worst case ≈ one bet every 3 s per active user, stage 3).

**System accounts**
- **1. No stored balance.** Each transaction's entries, which sum to zero, live in one ledger
  item owned by the aggregate that causes it: the user's wallet when its balance moves, otherwise the bet
  or withdrawal (stage 6). System balances are an asynchronous projection built from the money events on the bus (ADR 0008).
- 2. N sharded sub-accounts (≥ 48 at the burst): synchronous balances, +2 WRU per transaction
  (≈ +$1.1k/month), still hot at 10×.
- 3. Batched application by a single aggregator: option 1 plus one more process.

## Decision
**B for every wallet mutation, and 1 for system accounts.** Two simultaneous bets: both read
`seq = n`. One commits `n+1`; the other's condition fails, it re-reads (up to 3 attempts) and is
accepted or rejected for insufficient funds. Neither can overdraw. Withdrawals use the same
path and also check holds. Proofs: Σ user wallets + Σ system projections = 0;
`stakes_in_play` = Σ stakes of open bets.

## What we give up
One consistent read per mutation (≈ 0.5–1 RRU, a few ms). Retries under same-user races. System
balances lag by seconds; no synchronous rule can depend on them.

## What would make us change our mind
A synchronous exposure limit per market or for the house (risk management, out of scope: ask
Draftea), or measured same-user conflict rates that break p99.
