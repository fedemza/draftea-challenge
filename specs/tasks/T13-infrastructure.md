# T13 Infrastructure

**Depends on**: T02 (table definitions). **Read first**: ADR 0007, `docs/operations.md` §1, §4, §6.

## Goal
Everything needed to run in mx-central-1 and recover abroad, as code. The IaC tool is the team's choice.

## Scope
Four tables with PITR, TTL and GSIs; quotas raised and warm throughput to S3 + 20%; SQS queues with DLQs
(5 receives); MSK Serverless topics and partitions; Firehose to an Object Lock bucket (compliance, 5 years);
ECS services with the fleet floors and calendar schedules; Lambda with provisioned concurrency in live
windows; internal ALB with an LCU reservation; IAM allow-lists; AWS Backup copies to the recovery Region.

## Acceptance criteria
- **AC1** A fresh environment comes up from code alone; a second apply changes nothing.
- **AC2** IAM denies `UpdateItem`/`DeleteItem` on `L#` keys (verified by an integration call).
- **AC3** An Object Lock object cannot be deleted or shortened, even by an admin role.
- **AC4** A restore drill in the recovery Region reaches a consistent state from backups and evidence.

## Done when
AC1–AC4 pass in a staging account.
