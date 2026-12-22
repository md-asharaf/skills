#!/usr/bin/env python3
from __future__ import annotations

import argparse
import hashlib
import json
import os
import re
import subprocess
import sys
from pathlib import Path

REVIEWED_PATHS = (
    "agentic-engineering-standard/enforcement/",
    "agentic-engineering-standard/scripts/",
    "agentic-engineering-standard/agents/",
    "agentic-engineering-standard/HARD-RULES.md",
    ".github/",
)
BLOCKER_WORD = re.compile(r"blocker", re.IGNORECASE)
NO_BLOCKERS = re.compile(r"\W*blockers\W*:\W*0\W*", re.IGNORECASE)
REVIEW_ID = re.compile(r"^\W*reviewed\W*:\W*([0-9a-f]{16})\W*$", re.IGNORECASE | re.MULTILINE)


def git(*args: str) -> str:
    return os.fsdecode(subprocess.run(["git", *args], stdout=subprocess.PIPE, check=True).stdout)


def staged_changes() -> list[str]:
    fields = git("diff", "--cached", "--raw", "-z", "--no-abbrev", "--no-renames", "--no-relative", "--ignore-submodules=none").split("\0")
    return sorted(f"{entry}\t{path}" for entry, path in zip(fields[::2], fields[1::2]) if path.startswith(REVIEWED_PATHS))


def review_id(changes: list[str]) -> str:
    return hashlib.sha256(os.fsencode("\0".join(changes))).hexdigest()[:16]


def records_folder() -> Path:
    return Path(git("rev-parse", "--path-format=absolute", "--git-common-dir").strip()) / "gate-reviews"


def reviewed_changes() -> set[str]:
    changes: set[str] = set()
    for path in records_folder().glob("*.json"):
        try:
            changes.update(json.loads(path.read_text(encoding="utf-8"))["changes"])
        except (ValueError, KeyError, TypeError):
            raise SystemExit(f"review-gate: unreadable record {path}; remove it and record that review again") from None
    return changes


def report_problem(report: str, expected_id: str) -> str:
    blocker_lines = [line for line in report.replace("_", "").splitlines() if BLOCKER_WORD.search(line)]
    if not blocker_lines or not all(NO_BLOCKERS.fullmatch(line) for line in blocker_lines):
        return "the report must state `Blockers: 0` on its own line and not mention blockers anywhere else"
    if {found.lower() for found in REVIEW_ID.findall(report)} != {expected_id}:
        return f"the report must contain `Reviewed: {expected_id}`, the id of the changes staged now"
    return ""


def record(changes: list[str], report: str) -> int:
    if problem := report_problem(report, review_id(changes)):
        print(f"review-gate: not recorded, {problem}", file=sys.stderr)
        return 1
    folder = records_folder()
    folder.mkdir(exist_ok=True)
    path = folder / f"{review_id(changes)}.json"
    path.write_text(json.dumps({"changes": changes, "report": report}, indent=2) + "\n", encoding="utf-8")
    print(f"review-gate: recorded {len(changes)} reviewed file(s) in {path}")
    return 0


def check(changes: list[str]) -> int:
    reviewed = reviewed_changes() if changes else set()
    missing = [change.split("\t", 1)[1] for change in changes if change not in reviewed]
    if not missing:
        return 0
    print("review-gate: these staged gate files have no recorded review of this exact change:", file=sys.stderr)
    for path in missing:
        print(f"  {path}", file=sys.stderr)
    print("Stage the change, have `standards-reviewer` review it, then run `review-gate.py record --report <file>`.", file=sys.stderr)
    return 1


def main() -> int:
    parser = argparse.ArgumentParser(description="Require a recorded review for changes to gates and hooks")
    commands = parser.add_subparsers(dest="command", required=True)
    commands.add_parser("id", help="print the review id of the staged gate changes")
    commands.add_parser("check", help="fail when a staged gate change has no recorded review")
    commands.add_parser("record", help="record a clean review of the staged gate changes").add_argument("--report", required=True, type=Path)
    options = parser.parse_args()
    changes = staged_changes()
    if options.command == "check":
        return check(changes)
    if not changes:
        print("review-gate: no gate changes are staged", file=sys.stderr)
        return 1
    if options.command == "record":
        return record(changes, options.report.read_text(encoding="utf-8"))
    print(review_id(changes))
    return 0


if __name__ == "__main__":
    sys.exit(main())
