# T02 DynamoDB adapter and test harness

**Depends on**: T01. **Read first**: `docs/data-and-events.md` §1–3, ADR 0001, ADR 0002, `specs/testing.md`.

## Goal
Tables, keys and the transaction builder that turns domain decisions into conditional `TransactWriteItems`,
plus the harness every money task uses.

## Scope
- Table definitions for `ledger`, `betting`, `events`, `control` (keys, GSI1 keys-only, sparse GSI2, TTL, PITR)
  as code usable by tests and by T13.
- Key helpers with 20-digit zero-padded `seq`; `bet_id` embedding market and bucket.
- `TxBuilder`: wallet `UpdateItem` conditioned on `seq` (and `balance ≥ stake`, `status = active` when
  debiting), ledger `Put` if absent, bet and idempotency `Put` if absent, bucket `ConditionCheck`, event items.
- Error mapping: `TransactionCanceledException` reasons → typed errors (wallet moved, funds, blocked, key
  exists, bucket closed, version not newer), reading current items when reasons are not enough.
- `internal/testkit`: DynamoDB Local lifecycle, table setup, race helper, crash hooks, invariant checkers.

## Acceptance criteria
- **AC1** A transaction with two actions on one item is refused by the builder before reaching DynamoDB.
- **AC2** Each typed error above is produced by a forced scenario against DynamoDB Local.
- **AC3** `BatchGetItem` with unprocessed keys retries them; it never reports a missing item.
- **AC4** Retrying a timed-out commit with the same `ClientRequestToken` and identical items has no second
  effect; a changed item set uses a new token.
- **AC5** IAM policy documents allow `UpdateItem`/`DeleteItem` only on mutable prefixes (unit test on the JSON).
- **AC6** The checkers of `testing.md` detect a planted unbalanced entry and a planted `seq` gap.

## Verify
`go test -tags=integration ./internal/adapters/dynamo/... ./internal/testkit/...`

## Done when
AC1–AC6 pass; T03, T06, T07, T09 can import the harness without changes.
