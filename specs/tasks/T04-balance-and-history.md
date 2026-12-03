# T04 Balance and history reads

**Depends on**: T02, T03. **Read first**: ADR 0006, `docs/data-and-events.md` §2.

## Goal
`GET /wallets/{currency}` (balance, withdrawable, debt) and `GET /bets` (history), owner-only.

## Scope
Strong `GetItem` of the wallet; on a failed strong read, an eventual read flagged `stale_possible: true`.
`withdrawable = max(0, balance − active holds)`, ignoring expired buckets. History through GSI1 (eventual).
A bet read by id checks the owner and answers 404 otherwise.

## Acceptance criteria
- **AC1** A balance read right after an accepted bet, from any client, shows the debit.
- **AC2** With strong reads failing (fault hook), the response carries `stale_possible: true`.
- **AC3** A credit at t is withdrawable from `ceil_to_minute(t + 10 min)` and not before.
- **AC4** Another user's bet id returns 404, never 403.

## Verify
`go test -tags=integration ./internal/app/reads/...`

## Done when
AC1–AC4 pass.
