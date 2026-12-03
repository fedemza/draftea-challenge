# T08 Publisher and S3 confirmer

**Depends on**: T02. **Read first**: ADR 0008, `docs/data-and-events.md` §5, `specs/events/`.
**Review gate**: event schemas.

## Goal
Publish every event in order per aggregate, and let an event expire only after its evidence copy is in S3.

## Scope
- Publisher (Lambda on `events` Streams, 1 s batching window): for each aggregate touched, query events with
  `seq > last_seq` (strong), produce them in order (key = aggregate id, idempotent producer, `acks=all`,
  compression on), then advance the cursor conditionally. The event source mapping filters `eventName = INSERT`,
  so TTL deletions and the confirmer's `expires_at` updates never trigger it.
- Catch-up mode for an outage over 24 h: parallel Scan of `events` for items past each cursor.
- S3 confirmer (Lambda on object created by Firehose): read the gzip JSON lines; set `expires_at` (now + 7 d)
  on each event found. Hourly check: alarm on events older than 1 h without `expires_at`.

## Acceptance criteria
- **AC1** Events of one aggregate written in random order of Streams records are produced in `seq` order
  with no gaps; a forced retry produces only duplicates of already delivered `seq`.
- **AC2** Two publishers on one cursor: consumers deduplicating by (`aggregate_type`, `aggregate_id`, `seq`)
  see each `seq` applied once.
- **AC3** With Firehose stopped for a simulated week, no event in DynamoDB gets `expires_at`; after it resumes,
  every event delivered to S3 gets it.
- **AC4** Every produced event validates against its schema (contract test); an invalid event fails the build.
- **AC6** The confirmer's `expires_at` writes cause no extra publisher query (filter verified).
- **AC5** Catch-up after a simulated 30 h outage publishes everything past the cursors in order.

## Verify
`go test -tags=integration ./cmd/publisher/... ./internal/app/publish/... ./internal/contract/...`

## Done when
AC1–AC5 pass.
