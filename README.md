# Draftea wallet and bet settlement

**Approach.** A double-entry ledger on DynamoDB (mx-central-1). Every money movement is one conditional
transaction that writes balance, immutable entries, bet and events together: money is never lost, created or
paid twice. Settlement fans out per market bucket over SQS, idempotent per bet and result version; events
leave through a resequencing publisher to Kafka. Go, one module, eight units. Start with
[`docs/architecture.md`](docs/architecture.md).

**Five decisions that matter most** ([`docs/decisions/`](docs/decisions/))
1. DynamoDB with an optimistic `seq` per wallet and no stored system balances: no overdraft, no hot row (0001, 0002).
2. Settlement by closed buckets: placement checks its bucket inside its transaction; settlement closes every
   bucket before sweeping, so no bet is missed or paid twice (0003).
3. One event per affected aggregate; an event is deleted only after its locked S3 copy exists (0008).
4. Odds from a shared cache trusted only while the provider pipeline is healthy (0005).
5. Strong balance reads, per-minute withdrawal holds; one Region, recovery abroad (0006, 0007).

**Three biggest risks**
1. Concurrent bucket checks may conflict on real DynamoDB (conditional decision, 0001): measured first by spec
   T02b, script ready in [`src/`](src/), fallback named.
2. Kafka publishing at ≈ 50% of MSK Serverless connections from day one: alert at 50%, migrate at 70%.
3. Unvalidated assumptions ([`docs/assumptions.md`](docs/assumptions.md)): corrections, provider idempotency,
   residency, burst distribution.

**Not built** (question 9): parlays, cash-out, bonuses, taxes, FX; external past-posting; RPO 0 across Regions;
event sourcing, CQRS, sagas, microservices; reopening after a lost Region without proof of complete data.

**Next**: T02b on a test account, then T03 and T07 under [`specs/`](specs/), then the load test (T12).
Cost ≈ $24.9k/month at 200 bets/s, ±25% ([`docs/operations.md`](docs/operations.md)).
Code slice: `cd src && make integration`. AI collaboration: [`ai/notes.md`](ai/notes.md).
