# Data and events

Stores, keys, consistency, the proof of a balance (question 5) and the event contract (question 6).
Choices are argued in ADRs 0001, 0002, 0006 and 0008. Tags: **[A]** assumption, **[C]** calculated,
**[V]** to verify.

## 1. Stores

| Store | Holds | Why |
|---|---|---|
| DynamoDB, 4 tables | Source of truth | Transactions across tables, no hot key, on-demand bursts (ADR 0001) |
| ElastiCache (Valkey) | Odds, market status, heartbeat | Sub-ms reads; never decides money (ADR 0005) |
| SQS | Results intake, bucket pages | Durable intake, redelivery (ADR 0003) |
| MSK Serverless | Events, 30 days | Order per key, replay (ADR 0008) |
| S3, Object Lock (compliance) | Event history (raw gzip JSON), archive, exports, manifests | Evidence nobody can rewrite, root included |

| Table | Items | Streams | TTL | PITR |
|---|---|---|---|---|
| `ledger` | wallets (mutable), ledger transactions (immutable), withdrawals, archive checkpoints | no | no | yes |
| `betting` | bets, bucket states, markets, settlement progress | no | progress | yes |
| `events` | outbox events | **only reader: publisher** | set when the S3 copy is confirmed | yes |
| `control` | idempotency, deposit ids, publisher cursors | no | per item | yes |

## 2. Keys and access patterns

| Item | PK · SK | Main attributes | Write rule |
|---|---|---|---|
| Wallet | `W#{user}#{cur}` · `STATE` | `balance`, `seq`, `holds`, `debt`, `status`, `status_version`, `status_seq` | `UpdateItem` on named attributes |
| Ledger txn | `L#{owner}` · `TX#{seq}` | `txn_id`, type, currency, entries (sum 0), reason, `reverses_txn_id`, `balance_after` | `Put` if absent; never updated |
| Withdrawal | `WD#{id}` · `STATE` | state, wallet, amount, `version`, `pending_shard` while not final | if `version` unchanged |
| Bucket state | `B#{market}#{bucket}` · `STATE` | `open` / `closed` | placement checks it; coordinator closes it |
| Bet | `B#{market}#{bucket}` · `BET#{id}` | stake, odds, state, `placed_at`, `bet_version`, `settled_result_version`, payout, `last_txn_id` | settle if `settled_result_version < v` |
| Market | `M#{market}` · `STATE` | status, buckets, `applied_result_version`, result, `seq` | if `applied_result_version < v` |
| Progress | `P#{market}#{v}` · `BUCKET#{b}` | cursor, state | if cursor unchanged |
| Event | `E#{type}#{id}` · `SEQ#{seq}` | envelope, payload, `expires_at` | with the fact; TTL by the S3 confirmer |
| Idempotency / deposit | `I#{user}#{key}` / `D#{provider_id}` | payload hash, outcome / `txn_id` | `Put` if absent |
| Cursor / checkpoint | `C#{type}#{id}` / `K#W#{user}#{cur}` | `last_seq` / archived seq, count, sum | if unchanged |

`owner` is `W#…` when the user's balance moves, otherwise `B#{bet}` or `WD#{withdrawal}` (a lost bet, a
confirmed withdrawal). IAM allows `UpdateItem`/`DeleteItem` only on mutable prefixes, never on `L#`.
`seq` keys are zero-padded to 20 digits; `bet_id` embeds market and bucket, so a bet is read by key;
`GSI1 = U#{user}, placed_at` (keys only) serves history; sparse `GSI2 = pending_shard` lists open withdrawals. A correction that moves the wallet twice writes **one** wallet update (net delta, `seq = n+2`) and two
ledger items, since a transaction cannot touch one item twice.

**Access patterns**, all strong reads unless noted: placement does one batch get (`I#…`, `W#…`, unprocessed
keys retried) and one 7-item transaction; balance is a get of `W#…` (flagged eventual fallback, ADR 0006);
settlement queries `B#{market}#{b}` after the cursor; `payments` polls `GSI2` every 5–10 s; the publisher
queries `E#…` after `last_seq`; a wallet is explained by `L#W#…` by `seq`; history uses `GSI1` (eventual).

## 3. Consistency model
- **Money is decided only by conditional writes on the source**: wallet `seq`, `balance ≥ stake`,
  `status = active`; bet and market result versions; "if absent" on every idempotency key. Never by a
  cache, an index or an event.
- **Strong reads** wherever a read feeds a decision. **Eventual**: history (GSI), fallback balance, odds
  (freshness guard), system projections, events.
- **Two versions**: the provider's (may skip numbers; conditions only) and each aggregate's contiguous `seq` (event order).

## 4. Source of truth and proof of a balance (question 5)
**Source of truth: the ledger transactions.** `wallet.balance` and holds are a projection written in the
same transaction; system-account balances are an asynchronous projection of the events.
1. **At write**: each transaction carries `seq` and `balance_after`; the `seq` condition keeps the chain linear.
2. **Continuously** (`stream-jobs`): per owner, `seq` without gaps, entries sum to zero, previous
   `balance_after` + delta = `balance_after`. Alarm within minutes.
3. **Daily**: incremental export of `ledger` and `betting` to a locked bucket, checked with Athena.
   - For every wallet changed that day, the last `balance_after` equals `wallet.balance` when their `seq` match.
     Exports are not transactionally consistent (verified), so a torn pair is rechecked on the next run.
   - The ledger matches the event history field by field (`txn_id`, owner, `seq`, type, entries, `balance_after`);
     `stakes_in_play` equals open stakes; all accounts sum to zero per currency.
   - **Deadlines**: a torn pair clears on the next run; open after 48 h it is an incident; amounts page at once.
4. **Immutability evidence**: exports, event history and archive under S3 Object Lock (compliance, 5 years),
   with a locked daily manifest of version ids and checksums. A rewritten ledger item no longer matches two
   copies nobody can change. A per-owner hash chain is the alternative if proof must be cryptographic (C4).
5. **Payment provider**: daily, the provider's statement is matched to `payments_clearing` by reference
   and amount; an uncredited deposit is credited through `D#…`, any other difference pages.
6. **Rebuild**: a wallet is its last `balance_after`, provable as archive checkpoint + sum of hot entries;
   holds are recomputed from credits in the window. A lost table is restored with PITR (35 days [V]).

## 5. Events for other teams (question 6)
**Guarantees.** At least once; per aggregate (`aggregate_type`, `aggregate_id`) the first delivery of each `seq`
is in order and gapless, and later duplicates are ignored with `last_seq`. A consumer
joining after the 30-day retention that needs only new facts starts at its first `seq`; a projection needing history (balances) rebuilds from the S3 history. Every topic is
complete and ordered by its key on its own: a fact touching a wallet and a bet emits one event on each
(ADR 0008). No order across keys or topics.

**Schemas** in [`specs/events/`](../specs/events/) (draft-07): `common.schema.json` holds the envelope and the
transaction block, then one file per topic. Events of a fact that posts a ledger transaction carry the **full block** (`txn_id`, owner, `seq`, currency, entries, `balance_after`), system-only ones included.
**`event_id` identifies a delivery; `txn_id` a money movement**: a consumer of several topics counts money by `txn_id`.

| Topic (key, partitions [A]) | Events |
|---|---|
| `wallet-events` (wallet, 48) | `WalletTransactionPosted` with `reason`: `BetPlaced`, `BetWon`, `BetVoided`, `BetSettlementReversed`, `DepositCredited`, `WithdrawalReserved`, `WithdrawalRefunded`, `DebtWrittenOff`, `ManualAdjustment`, `MigrationIn/Out`; flag `debt: started / cleared`. `WalletStatusChanged` (own `status_seq`) |
| `bet-events` (bet, 48) | `BetPlaced`, `BetWon`, `BetLost`, `BetVoided`, `BetSettlementReversed` |
| `withdrawal-events` (withdrawal, 6) | `WithdrawalReserved`, `WithdrawalSent`, `WithdrawalConfirmed`, `WithdrawalFailed`, `WithdrawalUnknown` |
| `market-events` (market, 12) | `MarketResultApplied` (provider version), `MarketResultStale`, `MarketSettlementCompleted` (counts, duration) |
| `placement-events` (user, 6) | `PlacementRejected` (odds, funds, status, limits) |

**The last copy is kept until the evidence exists.** An event's TTL is set only by the **S3 confirmer**, a
Lambda of the `publisher` unit triggered when Firehose writes an object: it reads the object and sets
`expires_at` (now + 7 days) on each event found. An event that never reaches S3 never expires; an hourly
check alarms on events older than 1 h without `expires_at`. **Publisher down > 24 h**: a parallel Scan of
`events` (≈ 420 GB, ≈ $13 [C, V]) finds what is past each cursor and publishes it in `seq` order.
**Validation**: JSON Schema checks structure; domain invariants (entries sum to zero, `reason` = `txn.type`) and
replay fixtures run in CI.

About 120 of the 2,400 partitions allowed; the S3 peak (≈ 71 MB/s raw) needs ≥ 15 [C]. Counts are set high from day one:
changing them remaps keys and breaks order.

**Schema evolution.**
1. Schemas live in `specs/events/`; the Glue table for the derived Parquet is generated from it,
   and CI fails if they differ. The evidence copy is the original JSON, so a schema slip cannot lose fields.
2. Within a major version fields are only added, never removed, renamed, retyped or redefined; consumers
   ignore unknown fields and enum values.
3. A breaking change is a new major on a new topic (`….v2`), rendered by the publisher from the same item;
   v1 stops only when no group has read it for N days [A] **and** every owner confirms (30 days minimum).
4. Consumers and the Glue table change before producers (contract tests in `specs/`).

## 6. Retention and archive

| Data | Hot (DynamoDB) | Archive (S3, Object Lock) |
|---|---|---|
| Ledger transactions, bets, withdrawals | until eligible (rule 1) | 5 years |
| Wallets / markets, bucket states | while the account exists / 5 years | — |
| Events | TTL 7 days, set only once the S3 copy is confirmed | raw JSON, 5 years |
| Idempotency keys / deposit ids / cursors | 7 days (G13) / 5 years / while hot | — / — / with the aggregate |

**Archive rules.**
1. **Eligibility by state**: settled, market past the provider's correction window, older than 90 days.
   Open bets and unresolved withdrawals never leave the hot store.
2. **Copy, verify, then delete, idempotent at every step.** Items go in large daily objects (≈ 100 MB of gzip
   JSON lines, never one per owner) with a locked index of owner, market, `txn_id`, `seq` range and offset. Only wallets
   need a checkpoint (`K#W#…`: last archived `seq`, count, sum); a market's bets and their `L#B#…`
   transactions move together. Steps: write, verify count/sum/checksum, advance the checkpoint if unchanged,
   delete. A crash restarts from the checkpoint. Balance = checkpoint sum + hot entries after it.
3. **Late correction on an archived market**: the market item stays hot and decides order; its bets are
   **rehydrated** from the index (each carries outcome, payout, versions, `last_txn_id`) and settled by the
   normal flow, so every bet gets its state and version. Slow and alerted (Deep Archive ≈ 12 h [V]). Manual
   adjustments serve support and regulator cases only. No personal data is archived (C4).
