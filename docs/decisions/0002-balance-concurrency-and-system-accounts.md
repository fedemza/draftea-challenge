# 0002 Balance concurrency control and system accounts

Status: **Accepted** (2026-12-02). Amended in stage 6: see the revision history.

**Context.**  
Two bets of one user can arrive together and exceed the balance (question 1). Every placement and settlement
also posts to a system account (`stakes_in_play`, `house`) at 12k–44k/s: a stored balance there is one hot item.

**Options considered.**  
**Wallet**: (A) read-free conditional update (`balance ≥ stake`): cannot assign the per-wallet sequence;
**(B) optimistic**: strong read, then a transaction conditioned on `seq = read_seq` and `balance ≥ stake`;
(C) serialise each user through a queue: latency and a dependency for contention we do not have.
**System accounts**: **(1) no stored balance**, an asynchronous projection; (2) 48+ sharded sub-accounts,
+2 WRU per transaction; (3) a batching aggregator.

**Decision.**  
**B and 1.** Of two bets reading `seq = n`, one commits `n+1`; the other gets a cancelled condition, re-reads
and is accepted or rejected for funds. Contention after 3 attempts is a retryable 503, never stored under the
key. Neither can overdraw. Each transaction lives under the aggregate that causes it: the wallet when its
balance moves, otherwise the bet or the withdrawal. Proofs: entries sum to zero; Σ wallets + Σ projections = 0.

**What we give up.**  
One read per write; system balances are seconds behind; retries under a user's own races.

**What would make us change our mind.**  
Measured conflict rates that break the p99 (then C for heavy users); a regulator requiring synchronous
system balances (then 2).
