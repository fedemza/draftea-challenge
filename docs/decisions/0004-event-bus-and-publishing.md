# 0004 Event bus and ordered publishing

Status: **Superseded by [0008](0008-event-publishing-revised.md)** (2026-12-02)

**Context.**  
Five teams consume our events and need order per aggregate, at-least-once delivery and replay
(question 6). Events are items written with each state change (ADR 0001). DynamoDB Streams orders records
only per item, so Streams alone gives no order per aggregate.

**Options considered (AWS docs, 2026-12-02).**  
| | **MSK Serverless** | Kinesis on-demand | SNS FIFO + SQS FIFO | EventBridge |
|---|---|---|---|---|
| Peak | 200 MB/s in, 400 out | 4 MB/s at start, 2× growth | 3k msg/s per topic | 10k TPS |
| Replay | Retention unlimited | ≤ 365 days | Archive | Archive |
| Order | Per partition | Per shard [V] | Per group | None |

Ordering: consumers reorder by `seq`; or the event sits in the aggregate item; or the publisher resequences.

**Decision (kept by 0008 unless stated there).**  
MSK Serverless, 30-day retention. A resequencing publisher reads each aggregate's events with `seq > cursor`
and produces them in order. Guarantee: the first delivery of each `seq` is in order without gaps; later
duplicates are ignored by `last_seq`. *Replaced by 0008*: one event per business fact, and a Parquet history.

**What we give up.**  
A stateful publisher; Kafka client expertise; one Serverless cluster is not enough at 10×.

**What would make us change our mind.**  
Duplicate rates that hurt consumers; Draftea's teams standardising on another bus.
