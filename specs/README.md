# Specs for an AI coding agent

How to build the wallet and settlement system with an AI agent, one task at a time. The design is in
`docs/` and the ADRs; these specs say **what to build, in what order, and how to know it is done**. They do
not repeat the design: each task points to the sections it implements.

## Files
| File | Purpose |
|---|---|
| [`guardrails.md`](guardrails.md) | Rules that apply to every task. The agent reads it first, every time |
| [`testing.md`](testing.md) | Test levels, the concurrency and crash harness, the load test |
| [`events/`](events/) | JSON Schemas of every event (contract) |
| [`contracts/`](contracts/) | HTTP API (OpenAPI), SQS messages, item attributes, Redis keys, configuration defaults |
| [`tasks/`](tasks/) | One spec per task: goal, inputs, acceptance criteria, verification, definition of done |

## Order and dependencies
```
T00 skeleton and CI ─► T01 domain ─► T02 DynamoDB adapter ─► T02b real-DynamoDB spike (gate)
                                                           ┬─► T03 place a bet ─► T04 reads
                                                           ├─► T06 results + coordinator ─► T07 settlement worker
                                                           ├─► T08 publisher + S3 confirmer ─► T10 stream jobs
                                                           ├─► T09 payments
                                                           └─► T05 odds ingest (T03 uses its port; a fake until then)
T07 + T08 + T09 ─► T11 ops jobs (reconciliation, archive)      T13 infrastructure ─► T12 load test (all tasks)
```
Arrows are **build** dependencies: a task can start with fakes of what it consumes. **Integration gates** are
stricter: T02b must pass before T03 ships, and T12 runs only on all tasks integrated. T03, T06, T08 and T09
can run in parallel once T02 is merged; they share `contracts/`. **T03 and T07 are the riskiest.**

## Coverage of the brief
| Brief requirement | Where it is built and proven |
|---|---|
| Q1 concurrent bets over the balance | T03 AC1, T07 AC7; real-DynamoDB conflicts in T02b |
| Q2 placement retry | T03 AC2–AC4 |
| Q3 500k market, crash halfway | T06 AC1–AC2, AC6; T07 AC1–AC3, AC6; T12 AC2 |
| Q4 duplicate, out-of-order, correction after payout | T01 AC3–AC4; T06 AC3–AC4; T07 AC4; T11 AC4 |
| Q5 source of truth, rebuild, proof | T01 AC1; T02 AC6; T10 AC2, AC4; T11 AC1–AC3 |
| Q6 events, ordering, schema evolution | T08 AC1–AC5; T10 AC1; `specs/events/` |
| Q7 10× and the numbers | T12; `scripts/capacity_cost_model.py` |
| Deposits duplicated, withdrawals | T09 AC1–AC7 |
| Odds moving many times per second | T05 AC1–AC4 |
| 5-year immutable audit | T11, T13 AC3 |
| p99 400 ms, 99.95% live, settlement 60 s / 5 min | T12 AC1–AC2 |

## Running a task
1. Open a fresh agent session on a branch named after the task (`t03-place-bet`).
2. Give it the prompt below, filled in.
3. The agent works until every acceptance criterion passes locally, then opens a PR.
4. A human reviews against the task's criteria and the review gates in `guardrails.md`, then merges.

Prompt template:
```
You are implementing task {Txx} of the Draftea wallet and settlement system, in Go.
Read, in this order: specs/guardrails.md, specs/testing.md, specs/tasks/{Txx}-*.md, then every document
section the task lists under "Read first". Do not read or change other tasks' code unless the task says so.
Implement only what the task asks. Write the tests listed in its acceptance criteria first, see them fail,
then make them pass. Run every command under "Verify" and paste the output in the PR description.
If the spec is ambiguous, contradicts a document, or needs a decision, stop and write the question in
specs/QUESTIONS.md and in the PR description instead of guessing.
```

## When a spec is wrong
If coding shows a gap, the spec is fixed first (with the human), logged in `ai/log.md`, then the code follows
(CLAUDE.md). The agent never edits `docs/`, ADRs or event schemas without a human decision.
