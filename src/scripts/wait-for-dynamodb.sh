#!/usr/bin/env bash
# Waits up to 30 s for DynamoDB Local on localhost:8000.
set -euo pipefail
for _ in {1..30}; do
  if curl -s -o /dev/null http://localhost:8000; then exit 0; fi
  sleep 1
done
echo "DynamoDB Local did not start on localhost:8000" >&2
exit 1
