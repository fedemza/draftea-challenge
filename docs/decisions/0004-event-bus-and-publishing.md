# 0004 Event bus and ordered publishing

Status: **Superseded by [0008](0008-event-publishing-revised.md)** (2026-12-02)

## Context
Notifications, bonuses, risk, analytics and regulatory reporting consume our events (brief question 6).
They need order per aggregate, at-least-once delivery, and the ability to reprocess. Volume: ~400
events/s on average (≈ 1 TB/month), ≈ 44k/s (≈ 44 MB/s) at S3. Events are items written in the same
transaction as the state change (ADR 0001). DynamoDB Streams orders records only per item, and every
event is its own item, so Streams alone gives no order per aggregate.

## Options considered (checked against AWS docs, 2026-12-02)
| | MSK Serverless | Kinesis on-demand | SNS FIFO + SQS FIFO | EventBridge Classic |
|---|---|---|---|---|
| Peak | 200 MB/s in, 400 out per cluster | Starts at 4 MB/s; throttles past 2× peak within 15 min | 30k msg/s per account; 3k/s per topic | 10k PutEvents TPS |
| Consumers, replay | 500 groups; unlimited retention | 20 enhanced fan-out consumers (paid); ≤ 365 days | One queue per team; 365-day archive | Archive and replay |
| Order | Per partition | Per shard [V] | Per group (300 msg/s) | Not guaranteed |

**Ordering**: (1) consumers reorder by `seq`; (2) embed the event in the aggregate item; (3) resequence in
the publisher. (1) pushes the work to five teams. (2) enlarges every write and does not fit facts that
do not touch the wallet (a lost bet, a rejection).

## Decision
- **MSK Serverless**, 30-day retention. **Firehose → S3 (Parquet)** as the event history: Standard for
  90 days, then Glacier Deep Archive, kept 5 years. The regulatory record is the ledger archive, not this.
- **Every fact advances one aggregate version**: wallet `seq` if money moves (ADR 0002), otherwise the
  version of the bet, market or withdrawal. Rejections are version 1 of their idempotency record.
  Versions are contiguous, because n+1 is written only after reading n.
- **Publisher resequences**. A Streams record is only a notification that aggregate X has news.
  The publisher queries X's event items with `seq > cursor` (consistent read), produces them in `seq`
  order (key = aggregate, idempotent producer, `acks=all`), then advances X's cursor conditionally.
  The cursor lives in its own item, so it never conflicts with wallet transactions.
- **Delivery guarantee to consumers**: per aggregate, the **first** delivery of each `seq` arrives in
  order, with no gaps. **Duplicates of already-delivered `seq` can appear later** (e.g. 11, 12, 11, 12),
  after a publisher retry or two publishers racing on one cursor. Consumers keep `last_seq` per
  aggregate: apply `seq = last + 1`, ignore `seq ≤ last`, alarm on `seq > last + 1` (never expected).
  Every event carries `event_id`, `aggregate_type`, `aggregate_id`, `seq`.

## What we give up
A stateful publisher and ≈ $0.4k / $0.8k / $1.2k per month for cursor reads and writes. Bus and history
cost ≈ $1.07k / $1.37k / $1.67k per month (100/200/300 bets/s). Kafka client expertise. 10× (≈ 440 MB/s)
exceeds one Serverless cluster: we move to MSK Express brokers on the same API.

## What would make us change our mind
Duplicate rates that hurt consumers (then add a per-aggregate publisher lease), or Draftea's teams
standardising on another bus.
