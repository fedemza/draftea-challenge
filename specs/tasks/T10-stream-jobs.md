# T10 Stream jobs: projections, chain checks, user status

**Depends on**: T08. **Read first**: ADR 0002, `docs/data-and-events.md` §4–5, `docs/assumptions.md` G12.

## Goal
Continuous checks and projections fed by Kafka; user status applied to wallets.

## Scope
- System-account projections (`stakes_in_play`, `house`, …) from the money events: the `txn_id` dedup record and
  the projection update are written in one transaction, so a crash between them cannot lose or double a delta.
- Chain checks per owner: `seq` without gaps, entries sum to zero, previous `balance_after` + delta =
  `balance_after`; alarm within minutes.
- User-status consumer: apply `status` and `status_version` to the wallet only if newer (field-level update,
  `status_seq` + `WalletStatusChanged`).

## Acceptance criteria
- **AC1** The same money event read from `wallet-events` and `bet-events` is counted once.
- **AC2** A planted gap or unbalanced transaction raises the alarm.
- **AC3** Status "suspended" then "active" delivered in reverse order leaves the newer one; balances untouched.
- **AC4** Σ wallets + Σ system projections = 0 after a replay of a 1M-event fixture.
- **AC5** Crash after reading an event and before acknowledging it, then replay: every projection matches its
  expected balance per account and currency.

## Verify
`go test -tags=integration ./cmd/stream-jobs/... ./internal/app/projections/...`

## Done when
AC1–AC4 pass.
