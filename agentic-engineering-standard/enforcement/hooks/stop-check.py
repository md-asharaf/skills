#!/usr/bin/env python3
from __future__ import annotations

import json
import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from hook_utils import SKIP_DIRS, extract_cwd, find_check_rules, parse_cli_and_payload, project_level, project_root, run_check_rules_inprocess

STOP_SKIP_REASONS = {
    "USER_CANCELED",
    "MAX_INVOCATIONS",
    "MAX_FORCED_INVOCATIONS",
    "MAX_TOKEN_BUDGET_EXCEEDED",
    "ERROR",
    "TERMINAL_CUSTOM_HOOK",
}


def dirty_files(root: Path) -> list[str]:
    res = subprocess.run(["git", "-C", str(root), "status", "--porcelain", "-uall"], capture_output=True, text=True)
    if res.returncode != 0:
        return []
    paths: list[str] = []
    for line in res.stdout.splitlines():
        if len(line) <= 3 or "D" in line[:2]:
            continue
        raw_path = line[3:].strip()
        if " -> " in raw_path:
            raw_path = raw_path.split(" -> ")[-1].strip()
        rel = Path(raw_path.strip('"'))
        if not (set(rel.parts) & SKIP_DIRS) and (root / rel).is_file():
            paths.append(rel.as_posix())
    return paths


def emit(cli: str, problems: list[str]) -> int:
    if not problems:
        if cli in ("antigravity", "cursor"):
            print(json.dumps({}))
        return 0
    summary = "\n".join(problems[:15])
    if len(problems) > 15:
        summary += f"\n... and {len(problems) - 15} more"
    reason = f"Stop gate: fix these standards violations in uncommitted changes before finishing:\n{summary}"
    if cli == "antigravity":
        print(json.dumps({"decision": "continue", "reason": reason}))
        return 0
    if cli == "claude":
        print(json.dumps({"decision": "block", "reason": reason}))
        return 0
    if cli == "cursor":
        print(json.dumps({}))
        return 0
    print(reason, file=sys.stderr)
    return 2


def main() -> int:
    cli, payload = parse_cli_and_payload("Stop lifecycle gate for dirty repository files.")
    if payload.get("continuationActive") is True or payload.get("stop_hook_active") is True:
        return emit(cli, [])
    term_reason = payload.get("terminationReason")
    if isinstance(term_reason, str) and term_reason in STOP_SKIP_REASONS:
        return emit(cli, [])
    root = project_root(extract_cwd(payload))
    if root is None or not ((root / ".skills").exists() or (root / "scripts" / "checks" / "check-rules.py").is_file()) or project_level(root) != "full":
        return emit(cli, [])
    changed = dirty_files(root)
    if not changed:
        return emit(cli, [])
    checker = find_check_rules(__file__)
    if checker is None:
        return emit(cli, [])
    problems = run_check_rules_inprocess(root, checker, changed)
    return emit(cli, problems)


if __name__ == "__main__":
    sys.exit(main())
