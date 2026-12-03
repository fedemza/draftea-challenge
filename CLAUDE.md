# CLAUDE.md

Working agreement for the Draftea Senior Backend Challenge (wallet and bet settlement).
The brief lives locally in `brief/` (git-ignored). Never commit it.

## Language
- Conversation with the user: **Spanish**.
- Everything in the repo (docs, code, comments, commit messages, specs): **English**.

## How we work
- We design together. For every decision Claude presents 2–3 options, their costs, a recommendation
  and a confidence level. **The user decides.** Claude pushes back, with reasons, when it disagrees.
- **Do not move to the next stage until the current one has been discussed and explicitly approved.**
- Each stage ends with a draft of its deliverable written to the repo, so page limits are visible early.
- The 9 questions in the brief are a checklist reviewed at the end of every stage.
- Claude flags every claim that needs external verification (cloud prices, engine limits, benchmarks).
- **Do not over-design.** Prefer the simplest design that meets the numbers and that a team of 6 can
  run on-call. Time is not a constraint on decisions.

## Stages (specs before code: spec-driven development)
| # | Stage | Deliverable |
|---|---|---|
| 0 | Ground rules, repo, privacy hooks | `CLAUDE.md`, hooks |
| 1 | Brief analysis: requirements, gaps, conflicts, questions | `docs/assumptions.md` |
| 2 | Domain and invariants (no technology) | notes feeding 4–6 |
| 3 | Numbers: capacity, settlement throughput, storage, hot spots | `docs/operations.md` (capacity) |
| 4 | Key decisions, one by one | `docs/decisions/` (5–8 ADRs) |
| 5 | Architecture: context, containers, sequences, code organization | `docs/architecture.md` |
| 6 | Data and events: schemas, consistency, catalog, versioning | `docs/data-and-events.md` |
| 7 | Operations: SLOs, failure modes, 10x, rollout, cost | `docs/operations.md` |
| 7R | Review and correction after two external AI audits: findings checked one by one, before the specs | `ai/audits.md`, fixes in docs |
| 8 | Specs for an AI agent: tasks, acceptance criteria, guardrails; then decide on the code slice | `specs/` |
| 9 | Code slice (decided after stage 8, once architecture and specs are done), built against the specs | `src/`: built, then dropped before submission (`ai/log.md` #131) |
| 10 | Synthesis: README, AI notes, page-limit review, defense rehearsal | `README.md`, `ai/notes.md` |

If coding reveals a gap in a spec: update the spec first, log it, then change the code.

## Stack
- Language: **Go** (user preference).
- Cloud: AWS preferred. Every other component (datastore, messaging, cache) is evaluated against
  the numbers in stage 3 and recorded as an ADR. Preferences do not replace justification.

## Revisiting decisions
- Any earlier decision can be reopened when a later stage shows it was wrong.
- ADRs are never rewritten silently: mark the old one `Superseded by NNNN`, write the new one,
  and add a row to the revision history in `docs/decisions/README.md` with the reason.
- Log the change in `ai/log.md` as well.

## AI collaboration log (continuous, not at the end)
- `ai/log.md` is the running log: every AI error, shallow answer, disagreement, override and
  verification, appended **when it happens**, with date, stage, what the AI said, what we did, why.
- `ai/notes.md` (1-page limit) is distilled from `ai/log.md` in stage 10.

## Privacy (hard rule)
- No personal data of the user or of any employer anywhere in the repo: not in docs, code
  or AI transcripts (git author identity is accepted as-is). That includes names, emails, usernames, home paths,
  machine names, employer names, and share links/keys.
- Raw transcript exports go to `ai/transcripts-raw/` (git-ignored). Only redacted copies are
  placed in `ai/transcripts/`. Redaction replaces terms, it never removes conversation turns.
- Personal terms to block are listed in `.privacy-denylist` (git-ignored, one term per line).
- Hooks in `.githooks/` run `scripts/privacy-scan.sh` on pre-commit (staged changes) and
  pre-push (content and messages of all pushed commits). Never bypass them
  with `--no-verify`. Enable once per clone: `git config core.hooksPath .githooks`.

## Stage close checklist
1. Deliverable draft written to the repo.
2. The 9 brief questions reviewed against what the stage produced.
3. `ai/log.md` up to date.
4. Transcripts: the user exports **every** session used so far (including retries and dead ends)
   into `ai/transcripts-raw/`; then run `python3 -I scripts/redact_transcripts.py` and
   `scripts/privacy-scan.sh tree`. Claude does not open raw transcript contents.
5. User explicitly approves the stage.
6. Claude commits and pushes to `origin` (public GitHub repo) without asking again — standing
   authorization from the user — **only if** the redaction and the privacy scan passed.
   If the scan fails, stop and report the locations without echoing the data.

## Submission layout and hard page limits
`README.md` 1p · `docs/assumptions.md` 1p · `docs/architecture.md` 6p · `docs/data-and-events.md` 5p ·
`docs/operations.md` 3p · `docs/decisions/` 5–8 records, 1p each · `specs/` · `ai/transcripts/` ·
`ai/notes.md` 1p · `src/` optional (thinnest slice that retires the riskiest part of the design).
