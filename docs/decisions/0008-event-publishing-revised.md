# 0008 Event publishing, revised: one event per affected aggregate, raw JSON evidence

Status: **Accepted** (2026-12-02). Supersedes 0004.

## Context
ADR 0004 chose MSK Serverless, a resequencing publisher and one event per business fact, on the
aggregate that owns it, with Firehose writing Parquet to S3. Stage 6 found two problems:
- A bet's lifecycle was split over two topics. A won bet was a wallet event; a lost bet was a bet
  event. A correction could emit its reversal on one topic and its new outcome on the other, so
  five consuming teams would have to reorder across topics, the cost 0004 rejected for its option 1.
- Firehose converts to Parquet only from JSON, using a Glue table, and silently drops fields the table
  does not have (verified). The S3 history is a locked evidence copy for reconciliation (stage 6, T2),
  so a schema slip would lose financial fields.

## Options considered
**Events**: (A) one event per fact, with `bet_id` and `bet_version` so consumers reorder;
(B) one event per aggregate the fact touches, each with that aggregate's contiguous `seq`;
(C) every bet-related fact on the bet aggregate, so the balance history is split instead.
**History**: Parquet written by Firehose; or the original JSON, compressed, with Parquet derived later.

## Decision
Unchanged from 0004: MSK Serverless with 30-day retention; the resequencing publisher (only Streams
reader); delivery guarantee per aggregate (first delivery in order and without gaps, later duplicates
ignored with `last_seq`); JSON events.
- **B: one event per affected aggregate.** A fact that moves a wallet and a bet writes two event items
  in the same transaction, one per aggregate. Each topic is complete and ordered by its key on its own.
  Topics: `wallet-events`, `bet-events`, `withdrawal-events`, `market-events`, `placement-events`.
- **Every event of a fact that posts a ledger transaction carries the full transaction block** (`txn_id`,
  owner, `seq`, currency, entries, `balance_after` when the wallet moves), including system-only
  facts such as `BetLost` and `WithdrawalConfirmed`.
- **`event_id` identifies one delivery unit; `txn_id` identifies one money movement.** The events of
  one fact share `txn_id` and `correlation_id`. A consumer reading several topics counts money by `txn_id`,
  never by `event_id`.
- **History: Firehose writes the original JSON, gzip-compressed**, to a bucket with S3 Object Lock in
  compliance mode, kept 5 years (Standard 90 days, then Glacier Deep Archive). Parquet is derived by a
  scheduled job when analytics needs it; its schema can never drop evidence.

## What we give up
About one more item per transaction (placement goes from 5 to 6) and ≈ +$0.6k / $1.4k / $2.0k per month
at 100/200/300 bets/s for the extra events, their cursor writes and MSK traffic **[C, V]**, on top of
0004's ≈ $1.07k / $1.37k / $1.67k for the bus and history. Analytics queries need the derived Parquet.

## What would make us change our mind
Consumers that only ever read one topic (then A is enough). A regulator that requires a different
evidence format.
