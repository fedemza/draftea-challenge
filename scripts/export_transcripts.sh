#!/usr/bin/env bash
# Copy every Claude Code session transcript of this project into ai/transcripts-raw/ (git-ignored).
#
# Sessions:   <project-dir>/<session>.jsonl                      -> <session>.jsonl
# Subagents:  <project-dir>/<session>/subagents/agent-<id>.jsonl -> <session>_subagent-<id>.jsonl
#
# Files are copied byte for byte and never read or printed, so raw (unredacted) content stays
# out of the terminal. Then run: python3 -I scripts/redact_transcripts.py && scripts/privacy-scan.sh tree
#
# Usage: scripts/export_transcripts.sh [PROJECT_DIR]
#   PROJECT_DIR defaults to ~/.claude/projects/<repo path with "/" and "." replaced by "-">.
set -euo pipefail

repo="$(cd "$(dirname "$0")/.." && pwd)"
encoded="$(printf '%s' "$repo" | tr '/.' '--')"
src="${1:-$HOME/.claude/projects/$encoded}"
dst="$repo/ai/transcripts-raw"

[ -d "$src" ] || { echo "no session folder found for this repo" >&2; exit 1; }
mkdir -p "$dst"

sessions=0; subagents=0
for f in "$src"/*.jsonl; do
  [ -e "$f" ] || continue
  cp -p "$f" "$dst/"
  sessions=$((sessions + 1))
done
for f in "$src"/*/subagents/agent-*.jsonl; do
  [ -e "$f" ] || continue
  session="$(basename "$(dirname "$(dirname "$f")")")"
  id="$(basename "$f" .jsonl)"; id="${id#agent-}"
  cp -p "$f" "$dst/${session}_subagent-${id}.jsonl"
  subagents=$((subagents + 1))
done
chmod 600 "$dst"/*.jsonl
echo "exported $sessions sessions and $subagents subagent transcripts to ai/transcripts-raw/"
