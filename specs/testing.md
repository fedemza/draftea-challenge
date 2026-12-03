# Testing

## Levels (`docs/architecture.md` §6)
| Level | What | Where | When |
|---|---|---|---|
| 1. Domain | Property tests: entries sum to zero, payout floor, version ordering, state machines, snapshot validity | `go test ./internal/domain/...` (stdlib `testing/quick`) | Every PR |
| 2. Adapter integration | Concurrency, atomicity, idempotency, crash and replay against a real DynamoDB API | `go test -tags=integration ./...` with DynamoDB Local | Every PR |
| 2b. Same suite on AWS | Conflicts and throttling DynamoDB Local does not model | A test account table, `-tags=integration,aws` | Before each release |
| 3. Contract | Every produced event validates against `specs/events/`; replay fixtures check domain invariants | `go test ./internal/contract/...` | Every PR |
| 4. Load | Scenarios S1–S3 and the measurements below | T12 | Before the first flagged match |

## Harness (built in T02, used by every money task)
- **Race**: start N goroutines at a barrier, release them together, collect outcomes. Default N = 50.
- **Crash points**: code that writes money exposes named hooks (`fault.Point("after_commit_before_cursor")`);
  in tests a hook can panic the worker. Production builds compile the hooks out (build tag).
- **Replay**: re-deliver the same SQS message or event after a crash; assert no new effect.
- **Checkers**, run after every level-2 test: per wallet, `balance` equals the sum of its entries and
  `seq` has no gaps; all entries sum to zero; every bet in a swept bucket is settled exactly once at the
  market's version; events validate and their `seq` are contiguous per aggregate.

## Load test (T12) measures every [V] in the docs
Per-task rates (placement, balance read, settlement, events); p99 of the 7-item transaction under burst;
conflict and cancellation rates; Streams shard count of `events`; publisher concurrency, Kafka connections
and requests/s; producer compression ratio on real events; event item size; result-arrival-to-close window;
backlog after a correction of a 500k market; reconnect behaviour after a publisher restart.
