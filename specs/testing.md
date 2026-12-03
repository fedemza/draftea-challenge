# Testing

## Levels (`docs/architecture.md` §6)
| Level | What | Where | When |
|---|---|---|---|
| 1. Domain | Property tests: entries sum to zero, payout floor, version ordering, state machines, snapshot validity | `go test ./internal/domain/...` (stdlib `testing/quick`) | Every PR |
| 2. Adapter integration | Conditions, atomicity, idempotency, crash and replay against the DynamoDB API | `go test -tags=integration ./...` with DynamoDB Local (Docker) | Every PR; 500k–1M runs nightly |
| 2b. Same suite on AWS | Transaction conflicts, throttling, latency: DynamoDB Local raises no native conflict errors | T02b script, test account | Before T03 ships, then each release |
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

## What each environment proves
| Proven by DynamoDB Local | Proven only by fault injection | Proven only on AWS (T02b, T12) |
|---|---|---|
| Conditions, atomicity, idempotency, invariants under concurrency | Crashes between steps, unknown outcomes, throttling responses | Conflict rates between concurrent transactions, p99, partition limits, quotas |

## Verification register: every [V] in the docs and where it is closed
| Claim [V] | Closed by |
|---|---|
| Concurrent checks on one bucket item do not conflict above 1% | T02b AC1 |
| The bucket check costs 2 WRU; placement p99 under burst | T02b, T12 |
| `CancellationReason.Item` returned with `ReturnValuesOnConditionCheckFailure` | T02 AC2 |
| Per-task rates (placement, reads, settlement, events) | T12 |
| `events` Streams shard count; publisher connections and requests | T12 AC4 |
| Producer compression ratio; event item size ≤ 1 KB | T12 |
| Bucket close window after `received_at` | T02b AC2, T06 AC7 |
| Pre-warm pricing; PITR 35 days; Deep Archive restore time | T13 |
| Business Support tiers; Deep Archive price in Mexico | Billing review before launch |

