# Transcript inventory

Every Claude Code session used on this project, including retries and dead ends, exported with
`scripts/export_transcripts.sh` and redacted with `scripts/redact_transcripts.py` (terms replaced by
`[REDACTED]`, no turn removed). Times are UTC. The log of what happened in them is [`../log.md`](../log.md).

## Main line
| Session | From → to | Stages | Notes |
|---|---|---|---|
| `ea8893d9` | 12-01 15:56 → 12-02 02:36 | 0–2 | Ground rules, privacy hooks, brief analysis, domain. |
| `8d05f245` (+7 subagents) | 12-02 02:39 → end | 3–10 | Numbers, ADRs, architecture, data, operations, 7R, specs, code slice (later removed), synthesis. Subagents fetched AWS docs and ran checks. |

## Branches, retries and dead ends
| Session | From → to | What it is |
|---|---|---|
| `0a134501`, `f8e3b11a` | 12-01 15:56 → 20:52 | Stage 0–1 branches; stopped by a safety classifier while discussing transcript export. Retried. |
| `84c80d35`, `b0e95f28` | 12-01 15:56 → 23:21 | Same, while asking for a transcript-collection script. Retried. |
| `7e9559fc` | 12-01 15:56 → 23:37 | Same, while asking which commands to run at each stage close. Retried. |
| `fec5beee` | 12-01 15:56 → 12-02 02:31 | Stage 0–2 branch; stopped by the classifier during the stage 2 close. |
| `383d31ac` (+13 subagents) | 12-02 02:39 → 18:20 | Parallel branch of stage 3 onward (same first prompt as `8d05f245`); abandoned after the cost-Region discussion. |

The branches share their first turns with the main line because they were rewound from it.

## External audits
The human requested each audit and pasted its report into the main session `8d05f245`, where the AI checked
it finding by finding. The two Claude audits also ran in this project, so their sessions are here as well.

| # | Tool | Commit | Session that produced it |
|---|---|---|---|
| 1 | Claude Code | `d0f9837` | `8843917e` (+3 subagents), first prompt, 12-03 02:48 |
| 2 | Codex | `d0f9837` | Outside this project; report pasted into `8d05f245` |
| 3 | Codex | `211dbdd` | Same |
| 4 | Claude Code | `54757e5` | `8843917e`, second prompt ("redo the audit, specs included"), 12-03 10:30 |
| 5 | Codex | stage 8 working tree | Outside this project; report pasted into `8d05f245` |

Findings and how each was resolved: [`../audits.md`](../audits.md).
