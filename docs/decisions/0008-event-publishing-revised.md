# 0008 Event publishing, revised: one event per affected aggregate, raw JSON evidence

Status: **Accepted** (2026-12-02). Supersedes 0004. Amended in stage 7R: see the revision history.

**Context.**  
Under 0004 a bet's lifecycle was split over two topics (a won bet was a wallet event, a lost bet a bet event),
so five teams would reorder across topics. Firehose converts to Parquet only through a Glue table and drops
unknown fields silently, which would corrupt the evidence copy.

**Options considered.**  
**Events**: one per fact with entity versions for consumers to reorder; **one per affected aggregate**;
every bet fact on the bet aggregate, which splits the balance history instead.
**History**: Parquet from Firehose; **the original JSON, gzip, with Parquet derived later**.

**Decision.**  
Kept from 0004: MSK Serverless (30 days), the resequencing publisher (only Streams reader) and its guarantee.
- **One event per affected aggregate**, each with that aggregate's contiguous `seq`, written in the same
  transaction: every topic is complete and ordered by its key.
- Every event of a fact that posts a ledger transaction carries the **full transaction block**. Money is
  counted by `txn_id`, never by `event_id`.
- **Evidence**: Firehose writes raw gzip JSON under S3 Object Lock (5 years); Parquet is derived when needed.
- **The last copy stays until the evidence exists**: an S3 confirmer (Lambda) sets an event's TTL only after
  finding it in a delivered object. Producer compression is mandatory.

**What we give up.**  
One more item per transaction and ≈ +$1.4k/month at 200 bets/s; Parquet is a derived step.

**What would make us change our mind.**  
Consumers that only ever read one topic; a regulator requiring another evidence format.
