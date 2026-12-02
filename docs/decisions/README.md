# Decision records

Format per record (1 page max): Context · Options considered · Decision · What we give up ·
What would make us change our mind. Status: `Proposed` → `Accepted` → (`Superseded by NNNN`).

## Index
| # | Title | Status |
|---|---|---|
| [0001](0001-transactional-store.md) | Transactional store: DynamoDB | Accepted |
| [0002](0002-balance-concurrency-and-system-accounts.md) | Optimistic wallet updates; no stored balance on system accounts | Accepted |
| [0003](0003-settlement-execution.md) | Settlement: SQS + ECS workers, durable fan-out, placement safety valve | Accepted |
| [0004](0004-event-bus-and-publishing.md) | Event bus: MSK Serverless, resequencing publisher, S3 history | Accepted |
| [0005](0005-odds-and-market-state-for-placement.md) | Odds: ingest service, shared Redis, freshness guard, bounded fallback | Accepted |
| [0006](0006-balance-reads-and-holds.md) | Strong balance reads with flagged eventual fallback; per-minute hold buckets | Accepted |
| [0007](0007-region.md) | Region: Mexico Central (mx-central-1), single region, multi-AZ | Accepted |

## Revision history
Records are never rewritten silently. When a decision is reopened, the old record is marked
superseded and the reason is logged here.

| Date | Record | Change | Reason |
|---|---|---|---|
