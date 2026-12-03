# 0006 Balance reads and withdrawal holds

Status: **Accepted** (2026-12-02). Amended in stage 5: see the revision history.

**Context.**  
Users read their balance ≈ 20 times per bet: 80k reads/s at peak, 240k in a burst, and must see their own
writes on every device (C3). Settlement credits are held from withdrawal for 10 minutes (C1). The wallet item
is written transactionally on every movement and billed per KB.

**Options considered.**  
**Reads**: DynamoDB directly; plus a Redis cache; DAX. Caches add a component and a staleness window to save
a few hundred dollars. **Consistency**: eventual plus a client `min_seq` (one device only), or strong always,
≈ +$0.7k/month at 200/s. **Holds**: one entry per credit in the wallet (grows: 100 holds turn 2 WRU into 16);
one item per hold (+2 WRU per credit and a query); **per-minute buckets in the wallet**.

**Decision.**  
- **Strongly consistent reads, always.** If one fails, an eventual read answers with `stale_possible: true`,
  shown by the frontend. A displayed balance never decides anything.
- **Holds as `{expiry_minute: amount}` on the wallet**, rounded up to the next minute (window to window + 1
  min), pruned on the next write and ignored at read time once expired. A correction inside the window
  removes the reversed credit's amount. Individual holds are derivable from the ledger.
- **Wallet item under 1 KB**: balance, `seq`, holds, currency, debt, status and its versions.

**What we give up.**  
Double read cost; holds up to a minute longer; no per-credit detail in the wallet.

**What would make us change our mind.**  
Read cost far above the estimate (then `min_seq`); a regulator requiring exact hold expiry.
