#!/usr/bin/env bash
# Spike T02b on REAL DynamoDB. PREPARED, NOT RUN in this repository.
#
# What it does: creates four on-demand tables named "<TABLE_PREFIX>-<timestamp>-*", runs placements that all
# check their bucket item at 12, 50 and 150 bets/s per bucket for SECONDS_PER_RATE each, then the same load
# closing the buckets halfway, prints conflicts and latency, and deletes the tables (also on failure).
#
# Requirements: a TEST account (never production), credentials in the environment (AWS_PROFILE or
# AWS_ACCESS_KEY_ID), a role limited to "<TABLE_PREFIX>-*" tables, and explicit confirmation.
# Cost: on-demand requests only, a few dollars per full run [C]. Nothing stays deployed.
#
# Usage: CONFIRM_TEST_ACCOUNT=yes AWS_REGION=mx-central-1 TABLE_PREFIX=spike ./scripts/aws-conflict-test.sh
set -euo pipefail
cd "$(dirname "$0")/.."

if [[ "${CONFIRM_TEST_ACCOUNT:-}" != "yes" ]]; then
  echo "Refusing to run: set CONFIRM_TEST_ACCOUNT=yes to confirm this is a test account." >&2
  exit 2
fi
: "${AWS_REGION:?set AWS_REGION, e.g. mx-central-1}"
export TABLE_PREFIX="${TABLE_PREFIX:-spike}"
export SECONDS_PER_RATE="${SECONDS_PER_RATE:-60}"
export DYNAMODB_ENDPOINT=aws

go test -tags 'integration awsconflict' ./internal/app/ -run TestBucketCheckConflictRate -count=1 -v -timeout 30m
