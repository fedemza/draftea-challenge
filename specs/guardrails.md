# Guardrails for every task

Non-negotiable. A PR that breaks one is rejected, even if its tests pass.

## Money
1. Amounts are `int64` minor units with a currency; never floats. Odds are exact decimals (parse the string
   into a scaled integer or `big.Rat`); `payout = floor(stake × odds)` (`docs/domain.md`).
2. Every ledger transaction has ≥ 2 entries that sum to zero in one currency. The domain builds it; adapters
   never compute amounts.
3. The wallet is written only with `UpdateItem` on named attributes, conditioned on `seq`. Ledger items are
   written only with `Put` + `attribute_not_exists` and never updated. Only the archiver role (T11) deletes a
   hot ledger item, with `seq ≤` the wallet's verified checkpoint, after the locked S3 copy is verified.
4. A fact's state change, ledger items and event items go in **one** `TransactWriteItems`. A transaction never
   has two actions on the same item (a correction moving a wallet twice uses one net update).
5. Placement checks its bucket is `open` inside its transaction. Settlement never sweeps an open bucket.
6. Withdrawal funds are released only on a provider-confirmed failure; never on a timeout or "not found".

## Idempotency and versions
7. Every external input has its key: idempotency key (placement), provider transaction id (deposit),
   `withdrawal_id` (provider calls), (bet, provider result version) (settlement). A repeat has no new effect.
8. Provider versions appear only in conditions (`< v`); event order uses each aggregate's contiguous `seq`.
9. A cancelled transaction is diagnosed by reading the current items (or `CancellationReasons`), never
   assumed. Contention returns a retryable error that is not stored under the idempotency key.
10. `ClientRequestToken` is reused only for a byte-identical retry; a recomputed transaction gets a new one.

## Code
11. `internal/domain` imports no adapter and no AWS SDK, and reads no clock (time is a parameter).
    Use cases in `internal/app` declare the interfaces they need (`docs/architecture.md` §6).
12. No new dependency, AWS service or table without human approval. Standard library first. Pre-approved:
    `aws-sdk-go-v2` (dynamodb, sqs, s3, lambda events), `github.com/twmb/franz-go` with the MSK IAM signer,
    `github.com/redis/go-redis/v9`, `github.com/oklog/ulid/v2`, `github.com/golang-jwt/jwt/v5`.
13. No personal data in items, events or logs: pseudonymous ids only. No secrets in code or config files.
14. Structured logs; every money operation logs its `txn_id`, `correlation_id` and outcome, never amounts with
    user identity.

## Tests
15. Every acceptance criterion has a test. Money paths have level-2 tests against DynamoDB Local
    (`testing.md`); mocks of DynamoDB are not accepted for them.
16. Tests are never skipped or weakened to pass. A flaky concurrency test is a bug. Every money condition is
    mutation-checked: removing it (seq, funds, status, bucket check, barrier, each "if absent", the cursor
    rule) must make a test fail, or the PR names the other guard that covers it. Tests fail, never hang.

17. Agents never hold AWS credentials. Level 2b and T02b run in a human-provisioned test account with a
    role limited to test tables (`<prefix>-*`); never production.

## Review gates (a human must approve)
Changes to: domain money rules or invariants; transaction builders and conditions; event schemas; IAM;
migration or archive code; anything touching withdrawals. The PR lists which gate applies.
