# Assumptions

Conflicts and gaps in the brief, our assumption, and what we would ask Draftea. **G10**: the brief ends at
"The live session"; we would ask for that section.

| Conflict or gap | Assumption | Ask Draftea |
|---|---|---|
| **C1** Fast payout vs. later corrections | Pay; hold credits from withdrawal 10 min; reverse and re-settle; debt = negative balance | Correction rate; collect debt? |
| **C2** Moving odds vs. p99 < 400 ms | Accept if payout drops ≤ user tolerance (0–5%, default 0%); suspended rejects | Tolerance, rejections |
| **C3** No overdraft vs. 80k reads/s | Strong reads; every debit is a conditional write | Fallback staleness |
| **C4** 5-year audit vs. erasure rights | Pseudonymous ids; PII in KYC | Legal, crypto proof |
| **C5** 99.95% vs. one region, 6 people | Multi-AZ, recovery abroad; ≈ 6.6 min/month of live time | Residency, RPO/RTO, edge logs |
| **C6** Accepted vs. new bets | Under saturation, settlement first (ADR 0003) | Accept the revenue loss? |
| **G1** Scope rules | Single bets; minor units, payout floored; order per wallet; stake limits only | Parlays, rounding, limits, taxes |
| **G2** Results | Versioned full snapshots; provider retries until acked and can be queried | Payload, query API |
| **G4** Payments | Deposits idempotent on provider id; withdrawals claimed first, `withdrawal_id` as provider key, `Unknown` keeps funds | Idempotency, status query, chargebacks |
| **G6** Currency | One wallet per user and currency, no FX | Second country's users, rules |
| **G11** External past-posting | Out of scope; suspension mitigates | Void rules |
| **G12** Identity | Edge authenticates; we verify the token; status arrives as versioned events | Token, events, lag |
| **G13** Client retries | ULID keys, kept 7 days; older rejected; client corrects its clock | Retry behaviour |
| **G14** Existing wallet | Cohorts move with full state via `system:migration` | Current system, shadow mode |
| **G15** Volume, peaks | 100 / 200 / 300 bets/s average (200 = the quiet rate); 12k bursts only in flagged matches | Real distribution |
