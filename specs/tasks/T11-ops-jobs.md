# T11 Ops jobs: reconciliation, archive, rehydration

**Depends on**: T07, T08, T09. **Read first**: `docs/data-and-events.md` §4 and §6, `docs/operations.md` §4.
**Review gate**: archive.

## Goal
Daily proofs, the 5-year archive, and the slow path for late corrections.

## Scope
- Daily: incremental export to the locked bucket; Athena checks (`data-and-events.md` §4.3); provider
  statement reconciliation; manifest of version ids and checksums.
- Archive: eligible items into large daily objects with the index (owner, market, `txn_id`, `seq` range,
  offset); wallet checkpoints; copy, verify, advance checkpoint, delete; idempotent at every step.
- Rehydration of an archived market for a late correction; then the normal settlement flow.
- Deletion of hot ledger items only by the archiver role, conditioned on `seq ≤` the verified checkpoint.
- Manual adjustment command (support, regulator): request and a second, different approver; posts through
  the normal transaction path with its reason code.

## Acceptance criteria
- **AC1** A torn export pair is rechecked next run; an amount mismatch pages at once.
- **AC2** A crash between archive steps resumes from the checkpoint with no loss and no duplicate.
- **AC3** After archiving, balance = checkpoint sum + hot entries for every wallet.
- **AC4** A correction on an archived market whose winners' `L#W#…` entries are also archived reverses every
  bet once, found through the index without scanning the history, and never overrides a newer version.
- **AC6** The archiver cannot delete an `L#` item above the checkpoint; no other role can delete one at all.
- **AC7** A manual adjustment approved by its requester is rejected; an approved one emits `ManualAdjustment`.
- **AC5** An uncredited deposit in the provider statement is credited through `D#…` once.

## Verify
`go test -tags=integration ./cmd/ops-jobs/... ./internal/app/archive/...`

## Done when
AC1–AC5 pass on fixtures with at least one archived market.
