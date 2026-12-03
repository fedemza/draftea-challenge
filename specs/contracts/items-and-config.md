# Item attributes, Redis keys and configuration defaults

Keys are in `docs/data-and-events.md` §2. Types: `N` number, `S` string, `M` map, `BOOL`. Money is `N` integer
minor units; odds are `S` decimals; times are `S` RFC 3339 UTC; `seq` sort keys are 20-digit zero-padded `S`.

| Item | Attributes (type) |
|---|---|
| Wallet | `balance` N, `seq` N, `currency` S, `holds` M (minute → N), `debt` BOOL, `status` S, `status_version` N, `status_seq` N |
| Ledger txn | `txn_id` S, `type` S, `currency` S, `entries` L of M (`account` S, `amount` N), `reason` M, `reverses_txn_id` S, `balance_after` N, `occurred_at` S |
| Bet | `bet_id` S, `user` S, `market_id` S, `selection_id` S, `stake` N, `currency` S, `requested_odds` S, `accepted_odds` S, `tolerance_bps` N, `state` S, `placed_at` S, `bet_version` N, `settled_result_version` N, `payout` N, `last_txn_id` S |
| Bucket state | `state` S (`open`, `closed`), `closed_v` N |
| Market | `status` S, `buckets` N, `selections` L, `applied_result_version` N, `result` M, `closed_v` N, `seq` N |
| Progress | `cursor` S, `state` S (`pending`, `done`) |
| Idempotency | `request_hash` S, `outcome` M (HTTP status and body), `created_at` S, `expires_at` N |
| Withdrawal | `state` S, `wallet` S, `amount` N, `version` N, `claimed_at` S, `provider_ref` S, `pending_shard` N |

Redis (T05): `odds:{market}` hash (selection → odds S, `ts` provider time), `status:{market}` S
(`open`/`suspended`/`closed`), `feed:heartbeat` hash (`provider_ts`, `applied_at`, `epoch`, `synced`).

| Setting | Default [A] | Where |
|---|---|---|
| Odds freshness: provider age / apply lag | 1 s / 500 ms; local cache 100 ms | T05 |
| User odds tolerance | 0 bps (max 500) | T03 |
| Stake limits | 100 to 5,000,000 minor units | T03 |
| Placement wallet retries | 3 | T03 |
| Idempotency key retention / future skew | 7 days / 1 h | T03, T09 |
| Withdrawal claim orphan timeout | 2 min | T09 |
| SQS visibility / heartbeat / DLQ | 15 s / 5 s / 5 receives | T06, T07 |
| Watchdog period / alerts | 30 s / 45 s and 3 min | T06 |
| Hold window | 10 min, rounded up to the minute | T01 |
| Event TTL after S3 confirmation | 7 days | T08 |
