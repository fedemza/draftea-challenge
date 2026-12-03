# Architecture

Choices are argued in `docs/decisions/` (0001–0008); keys and events in `data-and-events.md`; failure
modes and cost in `operations.md`. Tags: **[A]** assumption, **[C]** calculated, **[V]** to verify.

## 1. Context

```mermaid
flowchart LR
  U[Users: app and web] --> E[Draftea edge: TLS, WAF, authentication A]
  E --> S[[Wallet and settlement]]
  PP[Payment provider] -- deposit confirmations, via edge --> S
  S -- withdrawals --> PP
  OP[Odds provider] -- prices, market status --> S
  RP[Results provider] -- results, corrections --> S
  US[User service] -- suspensions, self-exclusions --> S
  S -- events on Kafka --> D[Notifications, bonuses, risk, analytics, regulatory]
```

**We own** wallets, ledger, bets, settlement and the events. **Not ours**: authentication, KYC, odds,
provider integrations, consumers. Each external input enters through an anti-corruption layer.

## 2. Containers

One Go module, one shared domain, **eight independently deployed units** (decision 5.1). Placement and
the wallet debit stay in one DynamoDB transaction, so no saga is needed. Units are split where the
scaling signal, the failure impact or the security exposure differ.

```mermaid
flowchart LR
  E[Draftea edge] -- internal ALB --> API[wallet-api]
  E --> PAY[payments]
  OP[Odds provider] --> ODDS[odds-ingest]
  RP[Results provider] --> RES[results-ingest]
  ODDS --> R[(Redis)]
  API --> R
  API --> DB[(DynamoDB)]
  RES --> QR[[SQS results]] --> SET[settlement]
  SET <--> QP[[SQS pages]]
  SET --> DB
  PAY --> DB
  OPS[ops-jobs] --> DB
  DB -- Streams, only reader --> PUB[publisher Lambda] --> K[(MSK Serverless)]
  US[User service] --> SJ[stream-jobs]
  K --> SJ
  K --> FH[Firehose to S3] -- copy confirmed: set TTL --> PUB
  K --> DT[Downstream teams]
```
*odds-ingest and stream-jobs also write DynamoDB (market status, user status). `payments` polls pending withdrawals; it reads no Kafka.*

| Unit | Runs on, scales on | If it fails |
|---|---|---|
| `wallet-api` | Fargate; RPS, CPU, match calendar | Placement and balance reads fail: the 99.95% SLO |
| `odds-ingest` | Fargate, 2 tasks | Cache not fresh: bounded provider fallback, then retryable rejections. Settlement goes on (C6) |
| `results-ingest` | Fargate, 2 tasks | Settlement waits; the provider redelivers. Placement goes on |
| `settlement` | Fargate; SQS depth, match calendar | Messages are redelivered; the watchdog re-enqueues stalled buckets (§5) |
| `payments` | Fargate, 2 tasks; holds the payment secrets | Deposits wait for provider retries [A]; withdrawals wait, reserved |
| `publisher` | Lambda per Streams shard, plus the S3 confirmer | Events delayed, not lost: an event leaves DynamoDB only after its copy is in S3 |
| `stream-jobs` | Fargate, per Kafka partition | System projections and user status lag (alarm on lag) |
| `ops-jobs` | Fargate scheduled tasks | Detection delayed; on no money path |

- **Edge (5.2).** Draftea's edge does TLS, WAF, rate limiting and authentication (G12); an internal ALB
  is enough behind it. API Gateway defaults to 2,500 RPS in Mexico (our bursts: ~250k) and costs ≈ $10.5k/month against < $1k for an ALB [V].
- **Authorisation.** `wallet-api` verifies the signed token locally (cached public keys); `user_id` comes
  only from it. Wallet keys are `user_id#currency`, so no user can address another's wallet. A bet read
  checks the owner and answers 404 otherwise. Settlement, deposits and corrections never pass the ALB.
- **User status.** `status` and `status_version` live on the wallet. `stream-jobs` applies user-service
  notifications only if newer; placement checks `status = active` in its transaction (G12).
- **Field-level writes.** After creation the wallet is only updated on named attributes, never replaced:
  money writes touch `balance`, `seq`, `holds`, `debt`; status writes touch `status`, `status_version`
  and do not advance `seq`. Neither overwrites the other; an integration test races both.

## 3. Placement (questions 1 and 2)

```mermaid
sequenceDiagram
  autonumber
  participant C as Client
  participant A as wallet-api
  participant R as Redis
  participant D as DynamoDB
  C->>A: POST /bets with Idempotency-Key (through edge and ALB)
  A->>A: verify token, user_id = sub
  A->>D: one strong batch read: idempotency record (user_id, key) and wallet (balance, seq = n, status)
  alt Q2: the key already has an outcome
    A-->>C: same payload hash: the stored outcome, never re-validated. Different payload: 409
  else new key
    A->>R: market status, odds, feed heartbeat
    A->>A: open, fresh, within the user's tolerance, stake limits, funds
    A->>D: TransactWriteItems
    Note over A,D: wallet: balance -= stake, seq = n+1, if seq = n and balance >= stake and status = active<br/>+ check: the bet's bucket is open + ledger entry (wallet, n+1) + bet<br/>+ idempotency record if absent + 2 events (wallet, bet): 7 items
    alt committed
      A-->>C: 201 bet accepted at the accepted odds
    else Q1: wallet condition failed, DynamoDB returns the current wallet
      A->>A: funds short or status blocked: final rejection, stored under the key
      A->>A: only seq moved: retry from the batch read, at most 3 attempts
      A-->>C: 422 insufficient funds (stored) or 503 retryable contention (not stored)
    end
  end
```

- **Q2.** The key (scoped by `user_id`) is read **before** odds are validated, so a retry of an accepted
  bet gets its original answer even if the odds have moved. Every outcome, acceptance or rejection
  (odds, funds, status), is written with "if absent", so exactly one outcome per key ever exists.
- **Q1.** DynamoDB commits one of two bets that read `seq = n`; the other gets the current wallet back [V].
  **Insufficient funds** is final and stored. **Contention** (only `seq` moved) is retried; after 3
  attempts a retryable 503 is returned and not stored, so the key can still succeed (ADR 0002). Unprocessed
  keys of the batch read are retried, never taken as absent; a recomputed transaction gets a new token.
- The bet goes to bucket `hash(bet_id) mod N` of its market (N fixed at market creation, 80 for 500k bets). The
  p99 budget is one batch read, one Redis read and one transaction [V].

## 4. Settlement (questions 3 and 4)

```mermaid
sequenceDiagram
  autonumber
  participant P as Results provider
  participant I as results-ingest
  participant D as DynamoDB
  participant Q as SQS
  participant K as coordinator
  participant W as worker
  P->>I: result for market M, version v
  I->>Q: validate and enqueue the result (M, v)
  I-->>P: ack only after SQS accepted it
  Q->>K: result (M, v)
  alt v > applied_result_version
    K->>D: one transaction: store result, applied_result_version = v, a progress item per bucket
    K->>D: close every bucket of M (idempotent batches)
  else v = applied_result_version (replay, crash or duplicate)
    K->>D: read the progress items: resume, no new effect
  else v < applied_result_version
    K->>K: record as stale
  end
  K->>Q: one message per bucket not done (batches, failed entries retried)
  K->>Q: delete the result message only after every bucket is enqueued
  par every bucket, across workers
    Q->>W: bucket (M, v, b)
    loop pages of 100 bets after the bucket's cursor (strong query)
      W->>D: one transaction per bet, bets of a page in parallel: if bet.settled_result_version < v<br/>+ wallet credit and hold for won or void + ledger + event
      W->>D: advance the cursor only when every bet of the page is applied
    end
    W->>Q: delete the message
  end
```

- **Versions only move forward.** The market takes v only if `applied_result_version < v`, and each bet only
  if `settled_result_version < v`, so a stale worker still holding v1 cannot undo a v2 correction. These are the provider's versions, which
  may skip numbers; events use each aggregate's own contiguous `seq`. A worker
  also drops its message when the market has moved past its v, to avoid paying and then reversing.
- **No lost result.** The provider is acked only once the result is in SQS. The coordinator deletes that
  message only after every bucket message is accepted; if it dies halfway, the message reappears and the
  same version resumes from the progress items. If the provider never sends a result, the watchdog alarms
  on a market closed in the odds feed with no result after N minutes [A]; `results-ingest` then pulls it
  from the provider's API if there is one, or an operator loads it, audited (G2).
- **Duplicate result**: same version, so it only resumes the fan-out and every bet condition fails.
  **Out of order**: a lower version is recorded and ignored.
  **Correction**: a higher version re-runs the same flow; each bet settled at an older version gets a
  full reversal plus the new outcome, with holds and debt as in C1 (rules in `data-and-events.md`).
- **Admission cut, no dependency on the bus.** Buckets are closed before any sweep, and placement checks its
  bucket inside the transaction: a racing bet either commits first, and the sweep sees it, or fails. A bet
  committed after `received_at` is voided and alarmed (domain rule 6). A market is complete only when every
  closed bucket has been swept to its end.
- **Duration**: 95% of 500k in 60 s needs ≥ 7.9k bets/s [C]; tables are pre-warmed to S3 + 20%, workers sized
  on measured rate [V]. The 8k/s floor settles 2M bets in 250 s, within 5 minutes (ADR 0003).

## 5. Failure case: a worker dies after paying, before it records progress

The process dies halfway through a page (question 3). The page has 100 bets, settled in parallel; 37 of them are already paid.

```mermaid
sequenceDiagram
  autonumber
  participant Q as SQS pages
  participant A as worker A
  participant B as worker B
  participant D as DynamoDB
  Q->>A: bucket (M, v, 17), invisible for 15 s, extended by heartbeat
  A->>D: settle 37 bets of the page: each transaction commits
  Note over A: crash: cursor not advanced, message not deleted
  Note over Q: heartbeat stops, the message is visible again after at most 15 s
  Q->>B: same bucket message
  B->>D: read cursor: still at the start of the page
  B->>D: settle a paid bet: condition settled_result_version < v fails
  Note over B,D: whole transaction cancelled: no credit, no ledger entry, no event
  B->>D: the other 36 paid bets the same, the 63 unpaid ones commit
  B->>D: advance cursor, condition: cursor unchanged
  B->>Q: delete message
  Note over Q,B: crash after the cursor and before the delete: the next worker resumes from the new cursor
```

- **Why nothing is paid twice**: the credit, the ledger entry, the event and the bet's
  `settled_result_version = v` mark are one transaction. Either all exist or none does, and the mark is the condition for the credit.
  The cursor and the SQS delete are only optimisations: losing them costs re-reads, never money.
- **Unknown outcome** (commit timeout): retried with the same `ClientRequestToken` and the same items (idempotent for 10 min
  [V]); the bet condition holds anyway. A **zombie worker** is stopped by the same conditions and the cursor's.
- **Effect on the SLO**: a crash delays only the buckets it held, by ≈ 15–20 s (one of 80 is 1.25% [C]).
  Capping a worker at 2 buckets per market [A] limits one crash to ≈ 2.5%; it is not an SLO guarantee, since
  several crashes or throttling can still miss 60 s (measured in `operations.md`). The watchdog (30 s)
  re-enqueues stalled buckets and alarms if open bets remain on a settled market after 5 minutes.

## 6. Code organisation (question 8)

```
cmd/                one main per unit: wiring only
internal/domain/    money, ledger, wallet, bet, market, withdrawal: rules,
                    state machines, invariants. No AWS SDK, no I/O, no clock
internal/app/       use cases (PlaceBet, SettlePage, ApplyResult, ApplyDeposit,
                    RequestWithdrawal, ApplyUserStatus), each with the
                    small interfaces it needs
internal/adapters/  dynamo, redis, sqs, kafka, providers, payments, http
internal/platform/  config, logs, metrics, tracing, token verification
```

**Light hexagonal (ports and adapters), and why for this problem.** Money rules are the riskiest code
and five use cases share them (placement, settlement, corrections, deposits, withdrawals), so they live
once in `domain`. The domain decides: from the state read, it returns the new state, entries, event and
expected `seq`. The DynamoDB adapter turns that into a conditional transaction: the store enforces
atomicity, the domain is testable without AWS. CI fails if `domain` imports adapters or the AWS SDK,
a guardrail for the AI agent too (`specs/`). One repository and one layout suit a team of six.

| Patterns used | Where |
|---|---|
| Double-entry ledger, state machines, optimistic `seq` | `domain`, ADR 0002 |
| Outbox, resequencer, idempotent consumer and keys | ADR 0001, 0008, §3 |
| Competing consumers, durable fan-out, checkpoints | ADR 0003, §4–5 |
| Anti-corruption layer | every external input |
| Circuit breaker, rate limiter, single-flight, bulkhead, shedding | ADR 0005, 0003 |

| Left out | Why |
|---|---|
| Event sourcing | Balance check needs current state in one item; replays add work, not safety |
| CQRS read store | Strong reads straight from DynamoDB (ADR 0006) |
| Sagas, microservices | Placement is one transaction; a split needs compensations |
| Actor per user | Contention too low to pay its latency (ADR 0002) |
| ORM, generic repository | Hides the keys and conditions that matter |
| Heavy tactical DDD | Ceremony without risk reduction at this size |

**Tests.** (1) *Domain*, every PR: property tests (entries sum to zero, result versions, `floor` payout).
(2) *Adapter integration*: concurrency and atomicity live in DynamoDB conditions, so they need a store.
Parallel bets over one wallet's balance, retries with same and different payload, duplicate and
out-of-order settlement, status racing bets. DynamoDB Local on every PR, a real table before each
release, as the emulator does not model throttling and may differ on conflicts [V]. (3) *Contract*:
event order per aggregate and duplicates (stage 8).
