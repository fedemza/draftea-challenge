# Data and events

Working draft. Filled in stage 6.

## Archive integrity [A] (moved from capacity, stage 3)
The ledger is append-only, so archiving copies immutable rows and never changes state:
1. **Eligibility is by state, not age alone**: a bet is archived only when settled, its market is past
   the provider's correction window, and it is older than 90 days. Unresolved withdrawals and
   open bets never leave the hot store.
2. **Late correction on an archived bet**: the correction reads the prior settlement from the
   archive (slow path) and appends compensating entries in the hot store. Market records and
   their applied result version always stay hot (small), so ordering and duplicates are still
   decided there.
3. **Deduplication keys stay hot** for as long as the source can resend: deposit provider ids
   are kept for 5 years (small: < 50/s **[A]**); placement idempotency keys only for the client
   retry window.
4. **Copy, verify, then delete**: per wallet, archived entry count, sum and hash chain are
   checked before hot rows are removed; a balance checkpoint records the archived sum, so
   balance = checkpoint + hot entries, and the full history can be recomputed from the archive.
5. **Open for stage 6**: keep, per archived bet, the last applied result version (or settlement
   reference) in the hot store, so a late correction is still deduplicated and ordered without a
   slow archive read on the decision path.
