# T00 Repository skeleton and CI guards

**Depends on**: nothing. **Read first**: `docs/architecture.md` §6, `specs/guardrails.md`.

## Goal
The Go module, the package layout and the CI checks every later task relies on.

## Scope
- One module, Go 1.23+ [A]. Layout: `cmd/<unit>` for the eight units (`wallet-api`, `odds-ingest`,
  `results-ingest`, `settlement`, `payments`, `publisher`, `stream-jobs`, `ops-jobs`), `internal/domain`,
  `internal/app`, `internal/adapters/{dynamo,redis,sqs,kafka,s3,providers,http}`, `internal/platform`,
  `internal/contract`, `internal/testkit` (harness of `specs/testing.md`, filled in T02).
- Each `cmd` builds and exits cleanly with `--help`; no business logic yet.
- CI: `go vet`, `go test ./...`, a reproducible build (`-trimpath -buildvcs=false`), the import rule, schema
  validation of `specs/events/*.json`, and `python3 scripts/page_check.py --allow-missing`.

## Acceptance criteria
- **AC1** An import of `internal/adapters/...` or `github.com/aws/...` from `internal/domain` fails CI.
- **AC2** Two builds of the same commit produce identical binaries (same SHA-256).
- **AC3** Every schema in `specs/events/` loads and resolves its `$ref`s.
- **AC4** `go test ./...` passes with zero tests skipped.

## Verify
`go vet ./... && go test ./...`; `make build && sha256sum bin/* > a && make build && sha256sum bin/* | diff - a`.

## Done when
CI is green on a PR that only adds this skeleton, and AC1 is demonstrated by a deliberately failing commit.
