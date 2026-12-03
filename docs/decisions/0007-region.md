# 0007 AWS region

Status: **Accepted** (2026-12-02)

**Context.**  
Users are in Mexico, a second country comes within 12 months, and residency rules are unknown (C5). Every
service chosen in ADRs 0001–0006 must exist in the region.

**Options considered (AWS announcements and Price List, 2026-12-02).**  
- **us-east-1**: Services: All; Residency: At risk; Latency to users: +≈ 50–60 ms [V]; Prices: Base.
- **mx-central-1**: Services: All we use: DynamoDB, MSK Serverless (Apr 2026), Firehose, ElastiCache, Fargate, Lambda, SQS, S3; Residency: Met; Latency to users: Lowest; Prices: +5% on every pair read.
- **Data in Mexico, bus in us-east-1**: Services: All; Residency: Not met: events carry money data; Latency to users: As Mexico for the API; Prices: Plus cross-region transfer.

**Decision.**  
**mx-central-1, single region, multi-AZ.** We pay ≈ +5% to remove the regulatory risk, cut latency and avoid
a later migration. Full costs, now with Mexico prices, are in `operations.md`; losing the whole region is
handled there (recovery abroad, subject to residency).

**What we give up.**  
≈ 5% cost; a younger region where features may land later; every new dependency must be checked there.

**What would make us change our mind.**  
A feature critical to the design missing in mx-central-1; Draftea confirming no residency requirement and
that latency does not matter.
