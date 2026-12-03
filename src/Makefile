.PHONY: test integration up down aws-conflict-test

# Unit tests: domain rules only, no Docker.
test:
	go vet ./... && go test ./... -count=1

# DynamoDB Local in Docker, then waits until it answers.
up:
	docker compose up -d dynamodb-local
	./scripts/wait-for-dynamodb.sh

down:
	docker compose down

# Unit and integration tests against DynamoDB Local. Proves conditions, atomicity, idempotency and crash
# recovery; not latency and not real transaction conflicts.
integration: up
	go vet -tags integration ./...
	DYNAMODB_ENDPOINT=http://localhost:8000 go test -tags integration ./... -count=1 -v

# PREPARED, NOT RUN: real DynamoDB in a test account; creates and deletes its own tables.
aws-conflict-test:
	./scripts/aws-conflict-test.sh
