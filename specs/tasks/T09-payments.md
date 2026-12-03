# T09 Payments: deposits and withdrawals

**Depends on**: T02. **Read first**: `docs/domain.md` (withdrawal, deposit), `docs/assumptions.md` G4,
`docs/data-and-events.md` §2 and §4.5. **Review gate**: withdrawals.

## Goal
Deposits credited once; withdrawals paid at most once, never released without provider evidence.

## Scope
- Deposit webhook (signature verified): credit through `D#{provider_tx_id}` put-if-absent in the same
  transaction.
- Withdrawal request (`POST /withdrawals` in `wallet-api`, `contracts/http-api.yaml`) with an `Idempotency-Key`:
  one transaction reserves the funds (wallet → pending), writes the withdrawal with a new `withdrawal_id` and the
  key record, respecting holds and debt. A retry returns the same `withdrawal_id`.
- `payments` loop polling GSI2 every 5–10 s: claim `Reserved → Sending` (condition on `version`), call the
  provider with `withdrawal_id` as idempotency key; accepted → `Sent`; definitive rejection → `Failed` with
  refund; no answer → `Unknown`. `Sending` older than 2 min [A] → `Unknown`.
- `Unknown` resolution by the provider's status for `withdrawal_id`; re-send only if the provider is configured
  as deduplicating. Callbacks are idempotent and accepted from `Sending`, `Sent` or `Unknown`.
- Daily reconciliation of the provider statement against `payments_clearing` (in T11).

## Acceptance criteria
- **AC1** The same deposit confirmation delivered 10 times, concurrently: one credit.
- **AC2** Two `payments` workers polling the same withdrawal: one provider call.
- **AC3** Crash after the claim and before the call: the withdrawal becomes `Unknown` after the orphan timeout,
  is resolved by a status query, and is paid at most once (provider fake counts calls per key).
- **AC4** Provider status "not found" never releases funds nor re-sends unless deduplication is configured.
- **AC5** A callback arriving before `Sent` is recorded confirms the withdrawal exactly once.
- **AC6** A withdrawal cannot use held or negative-balance funds.
- **AC7** Reservation committed, response lost, client retries 5 times: one withdrawal, one reservation, one
  provider call. Same key with another amount: 409.

## Verify
`go test -tags=integration ./internal/app/payments/... ./cmd/payments/...`

## Done when
AC1–AC6 pass with the invariant checkers.
