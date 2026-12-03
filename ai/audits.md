# External audits after stage 7

Two independent audits of the repository at commit `d0f9837` (stages 0–7), requested by the human
on 2026-12-03 and run in separate AI sessions: one with Claude (audit **A**) and one with Codex
(audit **B**). Their full text is in this session's redacted transcript (`ai/transcripts/`). The
sessions that produced them are AI conversations too and are exported with the others.

Neither recommendation was taken as correct by default. Each finding below was checked against the
repository and, where needed, against AWS documentation. Verdict: **Agree**, **Partly**, **Disagree**.
Disposition: **7R** (resolve before the specs), **Later** (stage 8–10) or **Drop**.

## Consolidated findings

| # | Finding | Source | Priority | Verdict and why | Disposition |
|---|---|---|---|---|---|
| R1 | Withdrawal sending is not idempotent towards the payment provider. Kafka redelivers; no conditional `Reserved → Sending` before the call; G4 says funds are released on timeout, `domain.md` forbids it | A, B | Critical | **Agree.** The ledger is safe, the external transfer is not. Contradiction confirmed in `assumptions.md` G4 | 7R.1 |
| R2 | A bet can be accepted after its market already has a result, and a market can be declared settled while a bet is still pending (late-bet path depends on the bus; a page cursor can advance past a failed bet) | A, B | Critical | **Agree.** Confirmed: the late-bet rescue goes through Kafka; completion is "all buckets done" | 7R.2 |
| R3 | Regional recovery can be consistent but incomplete; "RPO 1–2 min" is not a measured figure | B (A partly) | Critical | **Partly.** Agree on the risk and on dropping the figure. A full proof of completeness is impossible without synchronous replication; what is possible is a bounded superset of affected wallets to freeze | 7R.4 |
| R4 | The last recoverable copy of an event can disappear before it is in S3; archived bets cannot be reversed from a rehydrated bet alone; archiving one object per owner means ≈ 289M PUTs/month (≈ $1.5k) | A, B | High | **Agree** on batching, the archive index and wallet-only checkpoints. **Partly** on the last copy: S3 completeness is checked hourly and Kafka keeps 30 days; the residual risk needs to be stated, not removed at any cost | 7R.3 |
| R5 | No audited manual adjustment (support credits, regulator orders, post-archive corrections) | A | High | **Agree.** Every real wallet needs it, and it replaces the complex rehydration path | 7R.3 |
| R6 | Event contracts: schemas accept invalid money events (missing `balance_after`, `reason` ≠ `txn.type`, negative versions, empty selections), reject `system:migration`; two sequences share one wallet topic key; no bootstrap for a consumer joining after 30 days; same version with a different payload treated as a duplicate; results must be full snapshots | B (A minor) | High | **Agree.** Checked: the account pattern rejects `system:migration`. Split structural validation, domain invariants and replay fixtures; do not put arithmetic in JSON Schema | 7R.5 |
| R7 | Placement under unknown outcome: `BatchGetItem` `UnprocessedKeys` is not "absent"; re-read the winner after a cancellation; a recomputed transaction needs a new `ClientRequestToken` | B | Medium | **Agree.** Small, precise rules for the specs | 7R.5 |
| R8 | Ledger sums prove internal consistency, not agreement with the payment provider | B | Medium | **Agree.** Add daily reconciliation against provider statements | 7R.1 |
| R9 | Stale or inconsistent documents: ADR 0001 ($8.2k, "one event per fact", 44k), ADR 0007 cost table, `architecture.md` "0001–0007", "44k/s", one `BetPlaced` in the placement diagram, "event items live 7 days", C5 "≈ 22 min", broken sentence in `domain.md`, G10/G11 order, GSI1 projection unstated, read targets of `events`/`control` missing, "3.2M reads" mislabelled | A, B | Medium | **Agree.** All confirmed in the repository | 7R.8 |
| R10 | The 6.7k/s settlement floor finishes 2M bets in 298.5 s: no margin | B | Medium | **Agree.** Raise the floor | 7R.2 |
| R11 | `wallet-api` runs 14 tasks in an ordinary live hour; the brief's 4k/s sustained peak needs ≈ 94 and Fargate cannot react inside a 60 s burst; "peaks only in calendar matches" is unstated | A, B | High | **Partly.** Agree the assumption must be stated and that a live-window floor is needed. Bursts of 12k outside flagged matches remain an assumption to validate | 7R.7 |
| R12 | Publisher and MSK Serverless limits at 1×: 100 connection attempts/s, 3,000 connections, 15,000 requests/s per cluster, one Lambda per Streams shard (≈ 256) | A, B | High | **Agree** it must be modelled at 1×, not only at 10×. The fix is a decision, not automatic | 7R.6 |
| R13 | Cost omissions: support plan, non-production environments, error band, item-size sensitivity, model scripts not in the repo; base volume not declared | A, B | Medium | **Agree**, except A's proposal to make 300/s the only base: the three scenarios stay, with the volume assumption declared | 7R.7 |
| R14 | SLO budget framed as ≈ 22 min/month; the live-window budget is ≈ 6.6 min | A, B | Medium | **Agree** | 7R.7 |
| R15 | Page limits: `assumptions.md` 4 pages (limit 1), every ADR 2 pages (limit 1). AI had only measured three documents | A, B | Critical | **Agree.** Confirmed with the stage's own render check | 7R.9 |
| L1 | Odds freshness per selection and the validate-then-commit race | B | Medium | **Partly.** Covered in part by R2; the rest is a product question (G11) | Later (8) |
| L2 | Migration: freezing a user does not freeze callbacks or settlement | B | Medium | **Agree** | Later (8) |
| L3 | p99 budget per step | A, B | Low | **Agree**, but it needs measurement | Later (9–10) |
| L4 | On-call load for a team of six | A, B | Medium | **Agree** | Later (10) |
| L5 | One section answering question 9 | A | Medium | **Agree** | Later (10, README) |
| L6 | Readable transcript index | A | Low | **Agree** | Later (10) |
| L7 | Transcripts of the audit sessions themselves | A, B | High | **Agree.** The brief asks for every AI conversation used | 7R close |
| L8 | ULID expiry depends on the client clock | A | Low | **Partly.** Keep the expiry (human decision); the client corrects its clock offset from the server `Date` header | 7R.8 |
| L9 | 10×: ≈ 800 buckets do not fit in one 100-item transaction | B | Low | **Agree.** Progress items created in idempotent batches | 7R.8 |
| D1 | Remove the ULID key expiry | A | — | **Disagree.** It reopens late retries being treated as new bets (log #93) | Drop |
| D2 | Merge results intake with the settlement coordinator | B | — | **Disagree.** No measured need; the human kept 8 units (5.1) | Drop |
| D3 | Make 300/s the single cost base | A | — | **Disagree.** Three scenarios were a human decision (stage 3) | Drop |
| D4 | Derive wallet events from ledger items to avoid writing money three times | A | — | **Disagree.** A itself keeps the current design; prepare the defense | Drop |
| D5 | Hash chain, broker change, Aurora benchmark now | B | — | **Disagree** for now; already conditional (6.3, 7.4, ADR 0001) | Drop |
| D6 | Encode ledger arithmetic in JSON Schema | — | — | **Disagree** (B also advises against it) | Drop |
| D7 | Re-open the rebet and write-off policy | B | — | **Disagree.** Already stated in C1 with a question for Draftea | Drop |
| D8 | Per-jurisdiction rules for the second country | B | — | **Disagree.** Out of scope; G6 and C5 already ask | Drop |

## Resolution (stage 7R, 2026-12-03)
The human approved 7R.1 one by one, then asked the AI to resolve the rest autonomously, favouring the
simplest fix, no new technology and no redesign of what works, and to consult only on major decisions.

| # | Resolution |
|---|---|
| R1, R8 | Withdrawals claimed with a conditional `Reserved → Sending` before the provider call; `withdrawal_id` is the provider key; no answer = `Unknown` with funds reserved, re-sent only if the provider deduplicates; `payments` polls a sparse GSI instead of Kafka; daily reconciliation with the provider statement. G4 fixed |
| R2, R10 | Placement checks its bucket is open inside the transaction (7 items); the coordinator closes every bucket before sweeping; the late-bet consumer is removed; bets committed after the result was received are voided; a page cursor advances only when every bet is applied; complete = every closed bucket swept; floor 8k/s |
| R4, R5 | Human kept rehydration for late corrections (it restores state and version per bet); bet items now carry outcome, payout and `last_txn_id`. Archive in large daily objects with an index; checkpoints only for wallets. Audited manual adjustments (four eyes) for support and regulator cases. The last event copy is kept by construction: an S3 confirmer sets the TTL only after the evidence object exists |
| R3 | No RPO figure claimed. A wallet reopens only if provably complete (money inputs through Draftea's edge logs, settlements recomputed, withdrawals matched); without complete edge logs none reopens |
| R6, R7 | Schemas: `system:migration`, manual adjustments, `balance_after` required for wallet owners, versions ≥ 1, non-empty full-snapshot results. Dedup identity (`aggregate_type`, `aggregate_id`), late-joiner bootstrap, 20-digit padding, validation layers; unknown-outcome rules for placement |
| R11, R13, R14 | Live-window floor of 141 `wallet-api` tasks (4k/s with N+1 AZ); bursts only in flagged matches (G15). Cost adds the bucket check, the floor, staging (10%), Business Support and a ±25% band: ≈ $15.1k / $24.8k / $34.5k. Model in `scripts/capacity_cost_model.py`. Live budget ≈ 6.6 min |
| R12 | Lambda publisher kept: modelled at 1× (≈ 256 shards, ≈ 1.5k connections, ≈ 8k requests/s against 3,000 and 15,000), with a 100 ms batching window and provisioned concurrency in live windows; migration triggers at 50% |
| R9, L8, L9 | Documents aligned (ADR figures, diagram, counts, labels); ULID clock correction in G13; batched progress items at 10× |
| R15 | Every limited document now fits (`scripts/page_check.py`): assumptions 1, ADRs 1 each, architecture 6, data-and-events 5, operations 3 |
| Later | L1 odds per selection (specs), L2 migration ownership (specs), L3 p99 budget (load test), L4 on-call load, L5 question 9, L6 transcript index (stage 10), L7 audit transcripts (7R close) |

## Re-audit after 7R (Codex, commit `211dbdd`)
Score 84/100 for the work, 77/100 if delivered as is. The human asked the AI to fix its three main findings
and the concrete minor ones without reopening a review stage, and to move the rest into specs.

| Finding | Verdict | Resolution |
|---|---|---|
| A coordinator replay could skip closing the remaining buckets | Agree | Every path closes and verifies all N buckets before fan-out; a worker never sweeps an open bucket; complete = all N swept |
| "Committed after `received_at`" cannot be decided by clocks | Agree | The bucket close is the admission boundary; bets between arrival and close are settled and the window measured; voiding them is G11 |
| A `Sending` claim can be orphaned | Agree | Orphaned after 2 min → `Unknown`; resolved only by provider evidence; "not found" never releases funds |
| `ManualAdjustment` without approvals; a selection both won and lost | Agree | Schema requires approval data; the domain checks distinct approvers and an exact snapshot (spec T01) |
| ADR 0003 "open bucket"; catalog misses adjustments and migration | Agree | Fixed |
| Lambda batching window is whole seconds; 50% thresholds already reached | Agree | 1 s window, ≈ 3k requests/s; alert at 50%, migrate at 70% |
| Two settlement tasks cannot meet 60 s for an unflagged 500k market | Agree | 10 settlement tasks in live windows (≈ +$0.07k/month); 8k/s stays the 5-minute floor |
| Partial regional reopening not demonstrated; ALB logs are best effort | Agree | Requires Draftea's durable request log proven in a drill; otherwise nothing reopens |
| Reversing an archived winner needs its wallet entry by id | Agree | Archive index includes `txn_id`; acceptance test in T11 |
| Incremental consumers vs. projections needing history | Agree | Distinguished in `data-and-events.md` §5 |
| `page_check` succeeds when deliverables are missing | Agree | Fails unless `--allow-missing` |
| Corrections and backlog variant in the cost model | Partly | Load test scenario (T12), not a model change |

## Fourth and fifth audits (Claude on `54757e5`, Codex on the stage 8 working tree)
Claude: 81/100 for the work, 71 if delivered as is. Codex: 88 and 82. Both checked before acting; findings
already fixed in the repo were not reworked. The human has no AWS account, and asked to keep the design as a
decision conditioned on validation rather than change it on a reading of the documentation.

| Finding | Source | Resolution |
|---|---|---|
| Concurrent placements touch the same bucket item and may conflict (DynamoDB cancels transactions sharing an item) | Claude | **Kept, conditional.** ADR 0001 names the risk, the 1% threshold and the fallback (Streams-based late-bet detection, or K admission items). New gate T02b runs first on real DynamoDB; the script prepared in `src/` was later removed with the code slice (#131), and T02b specifies it |
| Bucket formula ignored the check | Claude | 4 WRU per placement in the bucket partition: 128 buckets for 500k |
| S3 confirmer updates re-trigger the publisher | Claude | Event source filter `INSERT` (T08 AC6) |
| Pages fit only with the repo's CSS | Claude | `page_check.py` now uses GitHub's table style; documents trimmed |
| Codex transcripts missing | Claude | Codex ran outside this project; the human pasted each report into the main session, so they are in its transcript (`ai/transcripts/INDEX.md`) |
| Autonomous phases need human-review evidence | Claude | `ai/notes.md` states what the human reviewed and how |
| [V] items lost when ADRs were condensed | Claude | Verification register in `specs/testing.md` |
| No interface contracts; components without a task; dependency list; AWS credentials; config scattered; availability in a 60 s test | Claude | `specs/contracts/` (OpenAPI, SQS messages, items, Redis, defaults); market creation (T06), shedding valve (T03), withdrawal request (T09), manual adjustment (T11), SLO dashboards (T13); pre-approved dependencies and rule 17; error rate per scenario (T12) |
| A retried withdrawal request can create a second withdrawal | Codex | Client key; one transaction for reservation, withdrawal and key (T09 AC7) |
| Archive must delete hot ledger copies, but rules forbid any delete | Codex | Only the archiver role, only `seq ≤` the verified checkpoint (guardrail 3, T11 AC6, T13 AC2) |
| 100 actions per transaction, not 100 progress items; crash during batched creation; workers could sweep before every bucket closed | Codex | Batched creation with replay (T06 AC5); market close barrier `closed_v` gates workers and watchdog (T07 AC5) |
| Projection dedup and update must be atomic; restore with a missing debit must not reopen that wallet | Codex | T10 AC5; T13 AC4 |
| Build vs. integration dependencies; T05 writes the market item; overflow; fallback wording; 50/70 in T12; AZ loss during a 500k settlement | Codex | DAG note; T05 depends on T02; T01 AC8; T05 AC1; T12 AC4; 15 settlement tasks in live windows |
| Late-bet void legality; Deep Archive 12 h for corrections; MSK at 50% on day 1 | Claude | Already G11 and C1 questions; kept as documented limitations |
