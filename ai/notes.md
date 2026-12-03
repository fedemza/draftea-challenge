# AI collaboration notes

Claude Code drafted options, numbers and documents; the human took each design decision through stage 7.
Trail: [`log.md`](log.md) (131 entries, cited below); five external audits in [`audits.md`](audits.md).

**Where the AI was wrong**
- Concurrency and failures: a read-free update cannot assign the wallet `seq` (#42); three Streams readers
  for a limit of two (#65); odds checked before the idempotency key (#76); a timing-based "final sweep" (#39);
  a void rule comparing clocks (#119); a replay that skipped closing buckets (#118).
- Facts: MSK Serverless "not in Mexico" from a stale page (#59); a 100 ms Lambda window that is whole seconds
  (#120); the bucket-check question lost when condensing ADRs (#122).
- Process: page limits checked on three documents only (#110). Shallow: capacity counted in operations, not
  writes per table (#33, #98); holds that inflated every write (#55).

**What the human overrode, and why**
- SLOs never relaxed; a reserved settlement floor (#31–32). One event per affected aggregate (#90–91) and raw
  JSON as evidence (#89). No event deleted before its S3 copy exists (#92, #114).
- Rehydration kept for late corrections, so each bet keeps state and version (#111); after losing a Region, a
  wallet reopens only if provably complete (#115).
- Kept the ULID expiry and eight units against audit advice (#109), and the bucket check, conditioned on a
  real-DynamoDB test rather than redesigned on a reading of the docs (#123).

**What we verified, and how**: AWS limits in the official docs (cited in the log); prices from the mx-central-1
Price List files (#105); costs in `scripts/capacity_cost_model.py`; pages with `scripts/page_check.py`. A Go
slice on DynamoDB Local was built, reviewed and then dropped (#125, #130, #131); its lessons are in the specs.
Not verified: real DynamoDB or load (`specs/testing.md`).

**Autonomous phases.** From 7R the AI resolved findings and wrote specs and code on its own (#112, #121); the
human checked it through independent audits, not line by line, which found two gaps (#122–124).
