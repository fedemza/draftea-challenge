# 0003 Settlement execution

Status: **Accepted** (2026-12-02). Amended in stages 5–7R: see the revision history.

**Context.**  
95% of a market's bets in 60 s and all in 5 min, also when many markets resolve during a burst (S2–S3), and
never paying twice after a crash (question 3).

**Options considered.**  
**Orchestration**: (A) SQS and Go workers on Fargate; (B) Step Functions Distributed Map: one more service;
(C) own leases in DynamoDB: rebuilds SQS; (D) SQS and Lambda: coarser rate control. **Writes**: one
transaction per bet, or ≈ 25 per transaction (one conflict cancels all). **Saturation**: headroom only;
headroom plus a placement safety valve; a fixed placement cap.

**Decision.**  
- **SQS + Fargate workers, one transaction per bet.** The provider is acked once the result is in SQS. The
  coordinator stores the result and its progress items only if the version is newer (the same version
  resumes). On every path it **closes all N buckets**, verifies them and sets a close barrier before fan-out, enqueues one message per
  bucket not yet swept and deletes the result message only after all are accepted. A worker never sweeps an
  open bucket, and advances a page cursor only when every bet of the page is applied.
- **Complete** means all N buckets swept to their end. A watchdog (30 s) re-enqueues stalled buckets and
  projects each market, alerting at 45 s and 3 min.
- **Pace**: AIMD on throttling, never below **8k bets/s** (2M bets in 250 s); 15 tasks in live windows.
- **Saturation**: when the 5-minute bound is at risk, a limiter sheds new placements (C6). It frees capacity
  only if DynamoDB is healthy but saturated.
- **Prepared capacity**: pre-warm to S3 + 20% once; compute pre-scaled from the match calendar.

**What we give up.**  
More calls than batching; a limiter on the placement path; lost revenue while it is open; idle capacity.

**What would make us change our mind.**  
Per-bet latency too high for 8k/s at reasonable worker counts (then batch by user); Draftea preferring
placement over settlement.
