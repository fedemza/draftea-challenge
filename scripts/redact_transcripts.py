#!/usr/bin/env python3
"""Redact personal terms from raw AI transcript exports.

Reads every file in ai/transcripts-raw/ (git-ignored) and writes a redacted copy with the
same name to ai/transcripts/. Redaction only replaces terms; it never removes or rewrites
conversation turns, so the transcript stays complete.

Replacements:
  - every term in .privacy-denylist (case-insensitive, longest first) -> [REDACTED]
  - home-directory paths and their encoded form                      -> REDACTED user segment
  - email addresses (except allowed ones)                            -> [REDACTED_EMAIL]
  - share-link keys (?sk=..., &token=...)                            -> REDACTED value

Usage: python3 -I scripts/redact_transcripts.py [--raw DIR] [--out DIR] [--denylist FILE]
Run with -I so nothing is imported from the transcript folders.
"""
import argparse
import re
import sys
from pathlib import Path

ALLOWED_EMAILS = re.compile(r"^(noreply@anthropic\.com|[\w.%+-]+@example\.(com|org|net))$", re.I)
EMAIL = re.compile(r"[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}")
HOME = re.compile(r"(/Users|/home)/[A-Za-z0-9._-]+")
ENCODED_HOME = re.compile(r"-Users-[A-Za-z0-9._]+?-")
SHARE_KEY = re.compile(r"([?&](?:sk|token|key|sig|signature)=)[A-Za-z0-9_%-]{10,}")


def load_denylist(path: Path) -> list[str]:
    if not path.is_file():
        sys.exit(f"missing denylist: {path}")
    terms = [t.strip() for t in path.read_text(encoding="utf-8").splitlines()]
    terms = [t for t in terms if t and not t.startswith("#")]
    return sorted(set(terms), key=len, reverse=True)


def redact(text: str, terms: list[str]) -> tuple[str, int]:
    count = 0

    def sub(pattern, repl, s):
        nonlocal count
        s, n = pattern.subn(repl, s)
        count += n
        return s

    for term in terms:
        text = sub(re.compile(re.escape(term), re.I), "[REDACTED]", text)
    text = sub(HOME, r"\1/REDACTED", text)
    text = sub(ENCODED_HOME, "-Users-REDACTED-", text)
    text = sub(EMAIL, lambda m: m.group(0) if ALLOWED_EMAILS.match(m.group(0)) else "[REDACTED_EMAIL]", text)
    text = sub(SHARE_KEY, r"\1REDACTED", text)
    return text, count


def main() -> None:
    root = Path(__file__).resolve().parent.parent
    ap = argparse.ArgumentParser()
    ap.add_argument("--raw", type=Path, default=root / "ai" / "transcripts-raw")
    ap.add_argument("--out", type=Path, default=root / "ai" / "transcripts")
    ap.add_argument("--denylist", type=Path, default=root / ".privacy-denylist")
    args = ap.parse_args()

    terms = load_denylist(args.denylist)
    files = sorted(p for p in args.raw.glob("*") if p.is_file())
    if not files:
        sys.exit(f"no files in {args.raw}")
    args.out.mkdir(parents=True, exist_ok=True)
    for src in files:
        text = src.read_text(encoding="utf-8", errors="strict")
        redacted, n = redact(text, terms)
        (args.out / src.name).write_text(redacted, encoding="utf-8")
        print(f"{src.name}: {n} replacements, {len(text.splitlines())} lines kept")


if __name__ == "__main__":
    main()
