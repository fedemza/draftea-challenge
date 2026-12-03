# Decision records

Format per record (1 page max): Context · Options considered · Decision · What we give up ·
What would make us change our mind. Status: `Proposed` → `Accepted` → (`Superseded by NNNN`).

## Index
| # | Title | Status |
|---|---|---|
| [0001](0001-transactional-store.md) | Transactional store: DynamoDB | Accepted |
| [0002](0002-balance-concurrency-and-system-accounts.md) | Optimistic wallet updates; no stored balance on system accounts | Accepted |
| [0003](0003-settlement-execution.md) | Settlement: SQS + ECS workers, durable fan-out, placement safety valve | Accepted |
| [0004](0004-event-bus-and-publishing.md) | Event bus: MSK Serverless, resequencing publisher, S3 history | Superseded by 0008 |
| [0005](0005-odds-and-market-state-for-placement.md) | Odds: ingest service, shared Redis, freshness guard, bounded fallback | Accepted |
| [0006](0006-balance-reads-and-holds.md) | Strong balance reads with flagged eventual fallback; per-minute hold buckets | Accepted |
| [0007](0007-region.md) | Region: Mexico Central (mx-central-1), single region, multi-AZ | Accepted |
| [0008](0008-event-publishing-revised.md) | Event publishing revised: one event per affected aggregate, raw JSON evidence | Accepted |

## Revision history
Records are never rewritten silently. When a decision is reopened, the old record is marked
superseded and the reason is logged here.

| Date | Record | Change | Reason |
|---|---|---|---|
| 2026-12-02 | 0001, 0002 | Amended: the late-bet consumer and the system-account projector read Kafka, not DynamoDB Streams. The decisions are unchanged. | With the publisher, three processes read Streams, and AWS recommends at most two per shard. The publisher stays the only Streams reader. The late-bet guarantee holds: the consumer gets the event after the commit and reads the market with a strongly consistent read; it only adds the publisher's lag. |
| 2026-12-02 | 0003, 0006 | Amended: settlement messages are per bucket with a cursor checkpoint per page (0003); the wallet item also carries the user `status` and its version (0006). Decisions unchanged. | Clarified while drafting `docs/architecture.md`: "one message per bucket page" was ambiguous, and user status moved onto the wallet so placement checks it in its own transaction. |
| 2026-12-02 | 0003 | Amended: the provider is acked only after the result is in SQS; the coordinator stores the result, and the same version resumes an unfinished fan-out. Decision unchanged. | A result stored before its trigger was sent could be lost if the provider never resent it (log #75, #80). |
| 2026-12-02 | 0002 | Amended: a ledger transaction lives under the aggregate that causes it (the user's wallet when its balance moves, otherwise the bet or withdrawal), not always under the user's wallet. Decision unchanged. | A lost bet or a confirmed withdrawal does not move the user's balance; writing it under the wallet would add a wallet write and conflicts with placements to half of all settlements (stage 6, decision 6.2). |
| 2026-12-02 | 0004 → 0008 | Superseded: one event per affected aggregate instead of one per fact; S3 history as raw gzip JSON under Object Lock instead of Parquet. | A bet's lifecycle was split across two topics, pushing cross-topic reordering onto consumers; Firehose silently drops fields missing from the Glue table, which would corrupt the evidence copy (log #88–91). |
| 2026-12-02 | 0001 | Amended: burst write capacity ≈ 550k WRU/s across four tables, not ≈ 300k. Decision unchanged. | Stage 7 recomputed capacity per table and operation with the final items and events (ADR 0008, TTL after publishing, cursors). |
| 2026-12-02 | 0001 | Amended: buckets per market fixed at creation by N ≥ (placement peak + settlement rate) × 2 ÷ 500, 80 for a 500k market (was 48–64). Decision unchanged. | Stage 7 sized buckets for placement and settlement at the same time (log #103). |
| 2026-12-03 | 0001–0008 | Every record condensed to one page (the brief's hard limit); figures updated to stage 7. | External audits found every ADR at 2 pages (log #110). |
| 2026-12-03 | 0001, 0003, 0005 | Amended: placement checks its bucket is open inside the transaction and settlement closes every bucket before sweeping; the late-bet consumer is removed; settlement floor raised to 8k/s; a market is complete only when every closed bucket is swept. Design refined (a new item in the placement transaction; the late-bet consumer removed), decision kept. | Audits A and B: a bet could escape the sweep if the bus lagged, and 6.7k/s left 1.5 s of margin for 2M bets (stage 7R). |
| 2026-12-03 | 0008 | Amended: an event's TTL is set by an S3 confirmer once its evidence copy exists, not by the publisher after Kafka. Design refined, decision kept. | The last DynamoDB copy could expire while Firehose was failing (stage 7R). |
| 2026-12-03 | 0003, 0005 | Amended: buckets are closed and verified on every coordinator path, replays included; the bucket close is the admission boundary (the clock-based void rule is dropped); 10 settlement tasks in live windows. Decisions unchanged. | Third audit (Codex) after 7R (log #118–120). |
| 2026-12-03 | 0001, 0003 | Amended: the bucket check is a decision conditioned on validation on real DynamoDB (spec T02b), with the Streams-based fallback named; buckets per market sized with the check (128 for 500k); a close barrier gates every sweep; 15 settlement tasks in live windows. | Fourth and fifth audits (Claude, Codex): concurrent transactions touching one item conflict; the buckets formula ignored the check; a worker could sweep before all buckets closed; an AZ loss left too few workers. |
