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
- **AC2** IAM denies `UpdateItem` on `L#` keys to every role, and `DeleteItem` to every role but the archiver.
- **AC3** An Object Lock object cannot be deleted or shortened, even by an admin role.
- **AC4** A restore drill reaches a consistent state from backups and evidence; with one confirmed debit planted
  only in the edge log, that wallet stays frozen and every other wallet reopens.
- **AC5** SLO metrics, burn-rate alerts and dashboards exist for availability, latency and settlement.

## Done when
AC1–AC4 pass in a staging account.
