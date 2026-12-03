# Code slice: the money boundary on DynamoDB

The thinnest slice that retires the riskiest part of the design: **that DynamoDB's conditional transactions
really give the guarantees the docs claim** for placing and settling bets. Go, DynamoDB Local in Docker, no
other service.

## Run it
```bash
make test          # domain and adapter unit tests, no Docker
make integration   # starts DynamoDB Local (docker compose), runs unit + integration tests
make down          # stops DynamoDB Local
```
Requirements: Go 1.24+, Docker. Nothing else; no AWS account.

## What the tests prove (against the DynamoDB API, via DynamoDB Local)
| Test | Brief / spec | Property |
|---|---|---|
| `TestConcurrentBetsNeverOverdraw` | Q1, T03 AC1 | 50 concurrent bets on a wallet that covers 10: exactly 10 accepted, 40 rejected, balance 0, ledger balanced |
| `TestRetrySameKeyIsIdempotent` | Q2, T03 AC2 | 20 concurrent retries of one key: one bet, one debit, identical answers; same key with another stake: conflict |
| `TestRejectionIsStoredUnderTheKey` | Q2 | A rejection is final: a retry after a deposit gets the same rejection |
| `TestContentionIsNotStored` | T03 AC4 | Contention is retryable and not stored; the same key succeeds later |
| `TestDepositIsIdempotent` | Wallet | The same provider deposit delivered 10 times concurrently: one credit |
| `TestPlacementRacesBucketClose` | T03 AC5, T06 | Placements racing the close of their buckets: every accepted bet is settled by the sweep; none is lost |
| `TestWorkerCrashMidPageNoDoublePay` | Q3, T07 AC1 | Crash after 37 of 100 payments, before the cursor: the replay pays the other 63, none twice |
| `TestCoordinatorCrashBeforeAllBucketsClosed` | T06 AC1, T07 AC5 | Crash after closing 3 of 8 buckets: no sweep before the barrier; the replay closes the rest |
| `TestBlockedStatusIsCheckedInsideTheTransaction` | T03 AC6 | A status change after the read is enforced at commit; money untouched by the status write |
| `TestConcurrentWorkersOnOneBucketPayOnce` | Q3, T07 | Four workers sweep one bucket at once (redelivery, lost lease): each bet paid once |
| `TestSweepCoversEveryPage` | T07 | Buckets of 2.5 and exactly 2 pages are swept to the end; the end is "no more items", not a short page |
| `TestSameKeyFromTwoUsersPlacesTwoBets` | Q2 | Keys are scoped by user: the same key from two users places two bets |
| `TestOutcomeIsNeverOverwritten` | Q2 | A second outcome for a key (a racing rejection) cannot overwrite the first |
| `TestStatusBeforeFirstDeposit` | Wallet | A status change before any money movement does not block the first deposit |

After each money test an invariant checker scans the ledger: every transaction sums to zero, each wallet's
`seq` is contiguous, its balance equals its entries and its last `balance_after`, and every bet of a swept
market is settled once at the version.

**The tests can fail.** Each guarantee was removed in turn and a test failed: the wallet's `seq` condition,
the status condition, the bucket check, the close barrier, the idempotency "if absent", the deposit id "if
absent", and the cursor rule. Removing the bet's `settled_result_version` condition alone is still caught by
the bet event's unique key (two independent guards); removing both fails `TestConcurrentWorkersOnOneBucketPayOnce`.

## What it does **not** prove
DynamoDB Local does not model transaction conflicts, throttling, partition limits or latency. Passing here is
**not** evidence of performance or of the absence of real conflicts. In particular, whether concurrent
placements that check the same bucket item cancel each other is open (ADR 0001, conditional decision).

## Prepared, not run: the real-DynamoDB spike (spec T02b)
`scripts/aws-conflict-test.sh` (and `internal/app/aws_conflict_test.go`) measures, on real tables in a test
account, the conflict rate and p50/p99 of placements at 12, 50 and 150 bets/s per bucket, and the time to close
the buckets under load. It refuses to run without `CONFIRM_TEST_ACCOUNT=yes`, creates and deletes its own
tables, and costs a few dollars. It has not been run: there is no AWS account in this project.

## Layout and simplifications
`internal/domain` (pure rules, no I/O), `internal/store` (DynamoDB adapter, conditional transactions,
invariant checker), `internal/app` (placement, coordinator, worker; fault hooks for crash tests).
Simplified on purpose: no HTTP, token, odds feed, Redis, Kafka, SQS (the worker is called directly and
re-run to simulate redelivery), holds, corrections or withdrawals; ledger entries and event payloads are JSON
strings. Each simplification is covered by a spec in `specs/tasks/`.
