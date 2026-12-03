# T12 Load test and measurements

**Depends on**: T03, T07, T08, T13. **Read first**: `docs/operations.md` §1–5, `specs/testing.md`.

## Goal
Replace every [V] with a measurement before the first flagged match.

## Scenarios
S1 burst (12k placements/s for 60 s), S2 (burst + a 500k market settling), S3 (burst + 2M bets at a match
end), a correction of a 500k market while S1 runs, a publisher restart during S3, the loss of one AZ during S1.

## Acceptance criteria
- **AC1** Placement p99 < 400 ms server side in S1–S3; availability ≥ 99.95% of valid requests.
- **AC2** Settlement: 95% of each market ≤ 60 s and all ≤ 5 min in S2 and S3; with 10 tasks in an unflagged
  live window for one 500k market.
- **AC3** Every measurement listed in `specs/testing.md` is recorded, and `docs/operations.md` and
  `scripts/capacity_cost_model.py` are updated with it (human-approved).
- **AC4** Publisher connections and requests stay below 50% of MSK limits, or the migration trigger fires.
- **AC5** Invariant checkers pass after every scenario.

## Done when
AC1–AC5 recorded in a report under `docs/` (human decision on any SLO miss).
