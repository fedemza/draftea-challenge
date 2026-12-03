# Brief compliance checklist

Each requirement of the brief, where it is answered, and its status. **Done**: answered and checked against
the numbers. **Conditional**: answered, but depends on a measurement not yet made (T02b, T12). Questions for
Draftea are in `docs/assumptions.md`.

## The nine questions
| # | Question | Where | Status |
|---|---|---|---|
| 1 | Two concurrent bets exceed the balance | architecture §3; ADR 0002; `src/` `TestConcurrentBetsNeverOverdraw` | Done (DynamoDB Local) |
| 2 | Placement retried after a client timeout | architecture §3; data-and-events §2; `TestRetrySameKeyIsIdempotent`, `TestRejectionIsStoredUnderTheKey` | Done |
| 3 | 500k-bet market: how, how long, crash halfway | architecture §4–5; ADR 0003; operations §1; `TestWorkerCrashMidPageNoDoublePay`, `TestCoordinatorCrashBeforeAllBucketsClosed` | Conditional: bucket-check conflicts (T02b), settlement rate (T12) |
| 4 | Duplicate, out-of-order, correction after payout | architecture §4; domain rules; assumptions C1, G2; specs T06, T07 | Done (specs; not in `src/`) |
| 5 | Source of truth for a balance, rebuild, proof | data-and-events §4; ADR 0002; invariant checker in `src/internal/store` | Done |
| 6 | Downstream events, ordering, schema evolution | data-and-events §5; ADRs 0004, 0008; `specs/events/` | Done |
| 7 | What breaks first at 10× | operations §5; `scripts/capacity_cost_model.py` | Done [A] |
| 8 | Code organisation, patterns used and left out | architecture §6; `src/README.md` | Done |
| 9 | What we chose not to build or solve | README "Not built"; architecture §6 "left out"; assumptions G1, G11 | Done |

## Scope and numbers
| Brief item | Where | Status |
|---|---|---|
| Wallet: duplicate deposits, withdrawals, constant reads | ADR 0006; assumptions G4; specs T04, T09; `TestDepositIsIdempotent` | Done |
| Placement at the odds; stake leaves the balance | architecture §3; ADR 0005; assumptions C2 | Done |
| Settlement: at least once, out of order, corrections | architecture §4; ADR 0003 | Done |
| Events for other teams | data-and-events §5 | Done |
| Audit: explainable, immutable, 5 years | data-and-events §4, §6; assumptions C4 | Done |
| 4k/s sustained, 12k/s burst, 20 reads per bet | operations §1 | Done [A]; load test T12 not run |
| p99 < 400 ms; settlement 95% ≤ 60 s, all ≤ 5 min | operations §1–2; specs T12 | Conditional (T02b, T12) |
| 99.95% placement availability in live events | operations §2–4; assumptions C5 | Done (one Region, recovery abroad) |
| Second currency within 12 months | assumptions G6; data-and-events §2 | Done (one wallet per currency, no FX) |
| A team of 6 builds and runs it | architecture §2, §6; ADR 0007 | Done (8 units, one Region) |
| Money never lost, created or paid twice | ADRs 0001–0003; `src/` invariant checker after each test | Done |
| Rough monthly cost | operations §7 | Done: ≈ $24.9k at 200 bets/s, ±25% |
| Gaps, vague items and conflicts | assumptions (C1–C6, G1–G15) | Done |

## Deliverables
| Path | Limit | Status |
|---|---|---|
| `README.md`, `docs/assumptions.md`, `ai/notes.md` | 1 page each | Within limit (`scripts/page_check.py`) |
| `docs/architecture.md` (context, containers, placement, settlement, failure, code) | 6 pages | Within limit |
| `docs/data-and-events.md` | 5 pages | Within limit |
| `docs/operations.md` | 3 pages | Within limit |
| `docs/decisions/` | 5–8 records, 1 page each | 8 records, each within limit |
| `specs/` | none | Done: guardrails, tasks T00–T13 and T02b, contracts, event schemas |
| `ai/transcripts/` | none | Done: every Claude Code session, retries and dead ends included, redacted ([`INDEX.md`](../ai/transcripts/INDEX.md)); the audit reports are pasted in the main session |
| `src/` (optional) | thinnest slice, risk named | Done: money boundary on DynamoDB Local; the real-DynamoDB spike is prepared, not run |

Redaction replaces personal terms with `[REDACTED]` and removes no turn, so the transcripts are complete but
not byte-identical to the exports; the brief asks for no personal data in them, and we put that first.
