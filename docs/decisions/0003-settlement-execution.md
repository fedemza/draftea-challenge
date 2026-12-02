# 0003 Settlement execution

Status: **Accepted** (2026-12-02). Amended 2026-12-02 (stage 5): see the revision history.

## Context
A result must settle 95% of a market's bets in 60 s and 100% in 5 min, even when many markets resolve
during a goal burst (stage 3, S2–S3). The settlement must survive a crashed process without paying
twice (brief question 3). Bets are stored by `market#bucket` (ADR 0001); each bet's settlement is a
conditional update, idempotent per (bet, result version).

## Options considered
**Orchestration**: (A) SQS and a Go worker pool on ECS Fargate; (B) Step Functions Distributed Map;
(C) our own leases in DynamoDB and a coordinator; (D) SQS and Lambda. B adds a service and a
definition language without solving anything A does not. C rebuilds what SQS provides. D gives
coarser rate control and per-account concurrency limits.
**Write granularity**: one transaction per bet, or about 25 bets per transaction (100-item limit).
WRU cost is identical. A batch is cancelled entirely by one conflict with that user's placement.
**Saturation policy**: (A) headroom only; (B) headroom plus a placement safety valve; (C) a fixed placement cap.

## Decision
- **SQS + ECS Fargate workers, one transaction per bet**, run in parallel to isolate failures.
- **Durable fan-out.** The result arrives as an SQS message; the provider is acked only after it is enqueued.
  1. The coordinator stores the result and marks the market (only if `applied_version < v`) and creates
     per-bucket progress items (`market#v#bucket`: cursor, state) in one transaction. The same
     version resumes from the progress items.
  2. It enqueues one message per bucket; the worker processes it page by page, with a cursor checkpoint after each page.
  3. It deletes the result message only after every bucket message is accepted.
  - A crash at any step replays it: duplicates cost reads, never money.
- **Crash recovery.** The visibility timeout is 15 s with a heartbeat; a page resumes from its cursor.
  A watchdog runs every 30 s and re-enqueues stalled buckets. It also raises the alarm when
  open bets remain on a settled market after 5 min.
- **Pace.** Settlement backs off adaptively (AIMD) on throttling, but not below a floor of
  2M bets / 300 s ≈ 6.7k bets/s.
- **Saturation (B).** If throttling lasts more than 10 s and settlement is below the floor, a global
  limiter sheds part of the new placements (retryable rejection). Rationale: honour bets already
  accepted before taking new ones. The valve opens only when the 5-minute bound is at risk.
  **To validate with Draftea**: it trades revenue and placement availability for settlement. It
  only frees capacity if DynamoDB is healthy but saturated; shedding placements cannot create
  capacity during a DynamoDB fault.
- **Capacity prepared ahead, not reactive.** Tables and GSIs are pre-warmed once to the S3 target.
  Compute is scaled out on a schedule from the match calendar (T-30 min). A pre-match readiness
  check runs before big matches (runbook in stage 7).

## What we give up
More calls than batching. A global limiter on the placement path. Lost revenue while the valve is
open. Idle pre-scaled compute around big matches.

## What would make us change our mind
Measured per-bet latency too high for 8k bets/s at reasonable worker counts (then batch by user).
Draftea preferring placement over settlement under saturation.
