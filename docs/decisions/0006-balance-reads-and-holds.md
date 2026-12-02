# 0006 Balance reads and withdrawal holds

Status: **Accepted** (2026-12-02). Amended 2026-12-02 (stage 5): see the revision history.

## Context
Users read their balance about 20 times per bet: 80k reads/s at peak and 240k/s in a burst (stage 3).
Users must see their own writes (C3) on every device. `withdrawable = max(0, balance − active_holds)`,
and every settlement credit holds funds for a configurable window, 10 min initially (C1). The wallet item
is written transactionally on every money movement, and DynamoDB bills that write per KB (ADR 0001).

## Options considered
**Read path**: (A) read DynamoDB directly; (B) DynamoDB plus a Redis cache invalidated from the stream;
(C) DAX. B and C add a component and an extra window of inconsistency to save a few hundred dollars
a month.
**Consistency**: eventual reads plus a client `min_seq`, upgraded to a strong read when behind; or strong
reads always. Cost per month at 100/200/300 bets/s: $328 / $657 / $986 eventual against
$657 / $1,314 / $1,971 strong. Burst: 120k against 240k RRU/s. `min_seq` gives read-your-writes only on the
device that wrote.
**Holds**: (A) one entry per credit in the wallet item, which grows with activity; ~100 holds ≈ 8 KB turns
2 WRU per transactional write into 16. (B) one item per hold with TTL: +2 WRU per credit and a query per
`withdrawable`; TTL deletion is lazy, so expiry must be filtered anyway. (C) holds aggregated by
expiry minute inside the wallet.

## Decision
- **Strongly consistent reads of the wallet item, always.** We accept ≈ +$0.66k/month at 200/s to drop
  the client contract and to cover multiple devices. Read quota and pre-warming are sized for 240k RRU/s.
- **Fallback.** If a strong read fails (e.g. a partition leader is unavailable), the API answers with an
  eventual read and sets `stale_possible: true`. The frontend must show that the balance may be out of date.
  The displayed balance never decides anything: every write validates against the source (ADR 0002).
- **Holds as per-minute buckets**: `holds = {expiry_minute: amount}` on the wallet.
  - **Rounding:** a credit at time t is held until `ceil_to_minute(t + window)`, so a hold lasts between the
    window and the window + 1 min. It always rounds in the safe direction.
  - **Pruning:** expired buckets are removed on the next write. `withdrawable` ignores buckets with
    `expiry_minute ≤ now`, so lazy pruning never releases funds early or late.
  - **Corrections:** a correction inside the window subtracts the reversed credit's amount from that
    credit's bucket.
  - **Audit:** individual holds are derivable from the ledger; the buckets are a projection.
  - **Size:** the bucket count is window ÷ granularity (11 for 10 min). Longer windows switch to coarser
    buckets (hourly for 24 h).
- **Wallet item size rule**: balance, `seq`, hold buckets, currency, debt flag, and user `status` with its version (stage 5) only; kept **under 1 KB**.

## What we give up
Double read cost. Holds of up to one extra minute. A wallet schema that cannot hold per-credit detail.

## What would make us change our mind
Read cost far above the estimate (e.g. confirmed polling on every screen): go back to `min_seq`.
A regulatory requirement for exact hold expiry.
