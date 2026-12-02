#!/usr/bin/env bash
# Privacy and secret scanner used by the git hooks in .githooks/.
#
# Usage:
#   scripts/privacy-scan.sh staged   # pre-commit: staged changes
#   scripts/privacy-scan.sh push     # pre-push: content and messages of every pushed commit
#   scripts/privacy-scan.sh tree     # manual: every tracked and untracked, non-ignored file
#
# Checks:
#   1. Terms in .privacy-denylist (git-ignored, one term per line, case-insensitive).
#      Denylist hits can never be allowed.
#   2. Generic patterns: emails, home-directory paths, cloud/API credentials, private keys,
#      share-link keys, JWTs, hard-coded passwords. A line containing the marker
#      "privacy-scan: allow" is exempt from these pattern checks (not from the denylist).
#   3. Forbidden files (brief, raw transcripts, env files, keys, the denylist itself).
set -euo pipefail

MODE="${1:-}"
ROOT="$(git rev-parse --show-toplevel)"
DENYLIST="$ROOT/.privacy-denylist"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

RECORDS="$TMP/records"     # "<source>\t<line>" for every added/scanned line
FILES="$TMP/files"         # one path per line
: > "$RECORDS"; : > "$FILES"
FAIL=0

EMAIL_RE='[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}'
ALLOWED_EMAIL_RE='noreply@anthropic\.com|[A-Za-z0-9._%+-]+@example\.(com|org|net)'
BLOCKED_FILES_RE='(^|/)brief/|(^|/)ai/transcripts-raw/|\.pdf$|(^|/)\.env(\..*)?$|\.(pem|key|p12)$|(^|/)\.privacy-denylist$|(^|/)credentials(\.json)?$|settings\.local\.json$'

fail() { printf '  ✗ %s\n' "$1" >&2; FAIL=1; }

# Append the added lines of a unified diff (stdin) to RECORDS, labelled "<label>:<path>".
collect_diff() {
  awk -v p="$1" '
    /^\+\+\+ / { f = $2; sub(/^b\//, "", f); next }
    /^\+/      { print p ":" f "\t" substr($0, 2) }
  ' >> "$RECORDS"
}

case "$MODE" in
  staged)
    git diff --cached --name-only --diff-filter=ACMR >> "$FILES"
    git diff --cached -U0 --no-color --diff-filter=ACMR | collect_diff "staged"
    ;;
  push)
    while read -r _lref lsha _rref rsha; do
      [[ "$lsha" =~ ^0+$ ]] && continue   # branch deletion
      if [[ "$rsha" =~ ^0+$ ]]; then range=("$lsha" --not --remotes); else range=("$rsha..$lsha"); fi
      for c in $(git rev-list "${range[@]}"); do
        short="${c:0:8}"
        git log -1 --format=%B "$c" | awk -v p="commit $short:message" '{ print p "\t" $0 }' >> "$RECORDS"
        git show --format= --name-only --diff-filter=ACMR "$c" >> "$FILES"
        git show --format= -U0 --no-color --diff-filter=ACMR "$c" | collect_diff "commit $short"
      done
    done
    ;;
  tree)
    while IFS= read -r f; do
      printf '%s\n' "$f" >> "$FILES"
      [ -f "$ROOT/$f" ] && grep -Iq . "$ROOT/$f" 2>/dev/null || continue   # skip binary/empty
      awk -v p="$f" '{ print p "\t" $0 }' "$ROOT/$f" >> "$RECORDS"
    done < <(git -C "$ROOT" ls-files -co --exclude-standard)
    ;;
  *)
    echo "usage: $0 staged|push|tree" >&2; exit 2 ;;
esac

echo "privacy-scan ($MODE): $(wc -l < "$RECORDS" | tr -d ' ') lines, $(sort -u "$FILES" | grep -c . || true) files" >&2

# 1. Denylist (never allowable). Matches are reported by location only, never echoed.
if [ ! -f "$DENYLIST" ]; then
  fail "missing .privacy-denylist: create it (git-ignored) with your personal terms, one per line"
else
  grep -vE '^[[:space:]]*(#|$)' "$DENYLIST" | sed -E 's/^[[:space:]]+|[[:space:]]+$//g' > "$TMP/deny" || true
  if [ -s "$TMP/deny" ]; then
    hits="$(grep -iF -f "$TMP/deny" "$RECORDS" | cut -f1 | sort -u | head -20 || true)"
    [ -n "$hits" ] && while IFS= read -r h; do fail "denylisted personal term in: $h"; done <<< "$hits"
    fhits="$(grep -iF -f "$TMP/deny" "$FILES" | sort -u || true)"
    [ -n "$fhits" ] && while IFS= read -r h; do fail "denylisted personal term in file name: $h"; done <<< "$fhits"
  fi
fi

# 2. Generic patterns, on lines without the allow marker and with allowed values removed.
grep -v 'privacy-scan: allow' "$RECORDS" \
  | sed -E "s/($ALLOWED_EMAIL_RE)//g; s#(/Users|/home)/(user|USER|redacted|REDACTED)([^A-Za-z0-9._-]|\$)#\\3#g; s#-Users-REDACTED-##g; s#(AKIA|ASIA)[0-9A-Z]{9}EXAMPLE##g" \
  > "$TMP/sanitized" || true

check() { # check <description> <grep flags> <regex>
  local hits
  hits="$(grep "$2" -- "$3" "$TMP/sanitized" | cut -f1 | sort -u | head -20 || true)"
  [ -n "$hits" ] && while IFS= read -r h; do fail "$1 in: $h"; done <<< "$hits"
  return 0
}
check "email address"            -E  "$EMAIL_RE"
check "home directory path"      -E  '(/Users|/home)/[A-Za-z0-9._-]+'
check "encoded home path"        -E  '-Users-[A-Za-z0-9._]+-'
check "AWS access key id"        -E  '(AKIA|ASIA)[0-9A-Z]{16}'
check "AWS secret key"           -iE 'aws_secret_access_key[[:space:]]*[:=]'
check "private key"              -E  '-----BEGIN[A-Z ]*PRIVATE KEY-----'
check "GitHub token"             -E  'gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{20,}'
check "Slack token"              -E  'xox[abprs]-[A-Za-z0-9-]{10,}'
# Word boundary before sk-: slugs such as "msk-serverless-..." in AWS URLs are not keys.
check "API key (sk-)"            -E  '(^|[^A-Za-z0-9])sk-(ant-)?[A-Za-z0-9_-]{20,}'
check "share-link key or token"  -E  '[?&](sk|token|key|sig|signature)=[A-Za-z0-9_%-]{10,}'
check "JWT"                      -E  'eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.'
check "hard-coded secret"        -iE "(password|passwd|secret|token|api[_-]?key)[\"']?[[:space:]]*[:=][[:space:]]*[\"'][^\"' ]{8,}[\"']"

# 3. Forbidden files.
fbad="$(sort -u "$FILES" | grep -E "$BLOCKED_FILES_RE" || true)"
[ -n "$fbad" ] && while IFS= read -r f; do fail "forbidden file: $f"; done <<< "$fbad"

if [ "$FAIL" -ne 0 ]; then
  echo "privacy-scan: BLOCKED. Remove or redact the findings above. Do not bypass with --no-verify." >&2
  exit 1
fi
echo "privacy-scan: OK" >&2
