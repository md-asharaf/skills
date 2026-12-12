#!/usr/bin/env python3
from __future__ import annotations

import argparse
import re
import subprocess
import sys
from pathlib import Path

BACKEND_PATTERN = re.compile(r"(^|/)(api|backend|server|controllers?|services?|repositor(y|ies)|migrations?|jobs?|adapters?|ports?|models?|schemas?)(/|$)|\.sql$", re.IGNORECASE)
FRONTEND_PATTERN = re.compile(r"(^|/)(web|frontend|ui|components?|pages?|screens?|widgets?|styles?)(/|$)|\.(tsx|jsx|vue|svelte|astro|css|scss|sass|less)$", re.IGNORECASE)


def git_changed_files(root: Path, diff_range: str | None) -> tuple[list[str], list[str]]:
    if diff_range:
        cmd = ["git", "-C", str(root), "diff", "--name-only", diff_range]
        diff_cmd = ["git", "-C", str(root), "diff", "-U8", diff_range]
    else:
        staged = subprocess.run(["git", "-C", str(root), "diff", "--cached", "--name-only"], capture_output=True, text=True)
        if staged.returncode == 0 and staged.stdout.strip():
            cmd = ["git", "-C", str(root), "diff", "--cached", "--name-only"]
            diff_cmd = ["git", "-C", str(root), "diff", "--cached", "-U8"]
        else:
            cmd = ["git", "-C", str(root), "diff", "--name-only"]
            diff_cmd = ["git", "-C", str(root), "diff", "-U8"]
    names_res = subprocess.run(cmd, capture_output=True, text=True)
    files = [line.strip() for line in names_res.stdout.splitlines() if line.strip()]
    return files, diff_cmd


def required_rule_files(files: list[str]) -> list[str]:
    rules: list[str] = [".skills/agentic-engineering-standard/enforcement/REVIEW.md"]
    if any(BACKEND_PATTERN.search(path) for path in files):
        rules.append(".skills/backend-engineering-standard/SKILL.md")
    if any(FRONTEND_PATTERN.search(path) for path in files):
        rules.append(".skills/frontend-engineering-standard/SKILL.md")
    return rules


def scope_warnings(files: list[str], max_files: int) -> list[str]:
    warnings: list[str] = []
    has_backend = any(BACKEND_PATTERN.search(path) for path in files)
    has_frontend = any(FRONTEND_PATTERN.search(path) for path in files)
    if has_backend and has_frontend:
        warnings.append("scope-split: diff mixes backend and frontend changes (agentic §6.3 — split commits)")
    if max_files > 0 and len(files) > max_files:
        warnings.append(f"blast-radius: {len(files)} files changed (limit {max_files}, agentic §5.4 — verify surgical scope)")
    return warnings


def open_fix_count(root: Path) -> int:
    audit = root / "docs" / "AUDIT_BACKLOG.md"
    if not audit.is_file():
        return 0
    match = re.search(r"^- FIX:\s*(\d+)\s*\|", audit.read_text(encoding="utf-8", errors="replace"), re.MULTILINE)
    return int(match.group(1)) if match else 0


def run_static_check(root: Path, files: list[str]) -> int:
    checker = root / "scripts" / "checks" / "check-rules.py"
    if not checker.is_file():
        checker = Path(__file__).resolve().with_name("check-rules.py")
    if not checker.is_file() or not files:
        return 0
    existing = [f for f in files if (root / f).is_file()]
    if not existing:
        return 0
    file_args = [arg for path in existing for arg in ("--file", path)]
    res = subprocess.run([sys.executable, str(checker), *file_args, str(root)], capture_output=True, text=True)
    if res.stdout.strip():
        print(res.stdout.strip())
    return res.returncode


def main() -> int:
    parser = argparse.ArgumentParser(description="Portable diff review context and pre-review check across CLIs.")
    parser.add_argument("--range", default=None, help="git commit range to inspect (defaults to staged, else working tree)")
    parser.add_argument("--no-diff", action="store_true", help="skip printing diff hunks")
    parser.add_argument("--max-files", type=int, default=15, help="warn when changed file count exceeds this threshold")
    parser.add_argument("--strict", action="store_true", help="fail on scope-split or blast-radius warnings")
    parser.add_argument("root", nargs="?", default=".")
    args = parser.parse_args()
    root = Path(args.root).resolve()
    files, diff_cmd = git_changed_files(root, args.range)
    if not files:
        print("review-diff: no changed files found")
        return 0
    print("Changed files:")
    for path in files:
        print(f"  - {path}")
    print("\nRequired review specs:")
    for spec in required_rule_files(files):
        print(f"  - {spec}")
    warnings = scope_warnings(files, args.max_files)
    if warnings:
        print("\nScope warnings:")
        for warning in warnings:
            print(f"  - {warning}")
    fix_count = open_fix_count(root)
    if fix_count > 0:
        print(f"\nAudit backlog open FIX items: {fix_count}")
    rc = run_static_check(root, files)
    if not args.no_diff:
        diff_res = subprocess.run(diff_cmd, capture_output=True, text=True)
        if diff_res.stdout:
            print("\nDiff preview:")
            lines = diff_res.stdout.splitlines()
            print("\n".join(lines[:200]))
            if len(lines) > 200:
                print(f"... ({len(lines) - 200} more lines; inspect per file)")
    return 1 if rc != 0 or (args.strict and warnings) else 0


if __name__ == "__main__":
    sys.exit(main())
