#!/usr/bin/env python3
from __future__ import annotations

import argparse
import re
import subprocess
import sys
from pathlib import Path

BACKEND_PATTERN = re.compile(r"(^|/)(api|backend|server|controllers?|services?|repositor(y|ies)|migrations?|jobs?|adapters?|ports?|models?|schemas?)(/|$)|\.sql$", re.IGNORECASE)
FRONTEND_PATTERN = re.compile(r"(^|/)(web|frontend|ui|components?|pages?|screens?|widgets?|styles?)(/|$)|\.(tsx|jsx|vue|svelte|astro|css|scss|sass|less)$", re.IGNORECASE)
MONOREPO_PATTERN = re.compile(r"(^|/)(packages|apps)/|(^|/)(pnpm-workspace\.yaml|turbo\.json|nx\.json|go\.work)$", re.IGNORECASE)
ENV_REF_RE = re.compile(r"\b(?:process\.env\.([A-Z][A-Z0-9_]+)|os\.environ(?:\.get)?\[?[\"']([A-Z][A-Z0-9_]+)|os\.(?:getenv|Getenv)\([\"']([A-Z][A-Z0-9_]+)|env::var\([\"']([A-Z][A-Z0-9_]+))")
MIGRATION_FILE_RE = re.compile(r"(^|/)(migrations?|drizzle|alembic|prisma)(/|$)|\.sql$", re.IGNORECASE)
TEST_PATH_RE = re.compile(r"(^|/)(tests?|__tests__|spec)/|[._-](test|spec)\.", re.IGNORECASE)
ATOMIC_RULE_HINTS = (
    (re.compile(r"(^|/)(migrations?|drizzle|alembic|prisma)(/|$)|\.sql$", re.IGNORECASE), (
        ".skills/backend-engineering-standard/rules/db-migrations-lifecycle.md",
        ".skills/backend-engineering-standard/rules/db-transactions-outbox.md",
        ".skills/backend-engineering-standard/rules/db-concurrency-locks.md",
    )),
    (re.compile(r"(^|/)(repositor(y|ies)|models?|queries?)(/|$)|\.(repository|repo)\.", re.IGNORECASE), (
        ".skills/backend-engineering-standard/rules/db-set-based-queries.md",
        ".skills/backend-engineering-standard/rules/sec-boundary-isolation.md",
    )),
    (re.compile(r"(^|/)(controllers?|routes?|api|handlers?|services?|jobs?|adapters?|ports?)(/|$)|\.(controller|service|job|adapter)\.", re.IGNORECASE), (
        ".skills/backend-engineering-standard/rules/arch-three-rings.md",
        ".skills/backend-engineering-standard/rules/arch-file-roles.md",
        ".skills/backend-engineering-standard/rules/api-domain-exceptions.md",
        ".skills/backend-engineering-standard/rules/sec-boundary-isolation.md",
    )),
    (FRONTEND_PATTERN, (
        ".skills/frontend-engineering-standard/rules/ui-primitives-props.md",
        ".skills/frontend-engineering-standard/rules/ui-five-view-states.md",
        ".skills/frontend-engineering-standard/rules/ui-design-tokens.md",
        ".skills/frontend-engineering-standard/rules/ui-plain-copy.md",
        ".skills/frontend-engineering-standard/rules/ui-visual-testing.md",
    )),
)


def git_changed_files(root: Path, diff_range: str | None) -> tuple[list[str], list[str], list[str]]:
    untracked: list[str] = []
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
            untracked_res = subprocess.run(["git", "-C", str(root), "ls-files", "--others", "--exclude-standard"], capture_output=True, text=True)
            untracked = [line.strip() for line in untracked_res.stdout.splitlines() if line.strip()]
    names_res = subprocess.run(cmd, capture_output=True, text=True)
    tracked = [line.strip() for line in names_res.stdout.splitlines() if line.strip()]
    files = list(dict.fromkeys([*tracked, *untracked]))
    return files, diff_cmd, untracked


def required_rule_files(files: list[str]) -> list[str]:
    rules: list[str] = [".skills/agentic-engineering-standard/enforcement/REVIEW.md"]
    if any(BACKEND_PATTERN.search(path) for path in files):
        rules.append(".skills/backend-engineering-standard/SKILL.md")
    if any(FRONTEND_PATTERN.search(path) for path in files):
        rules.append(".skills/frontend-engineering-standard/SKILL.md")
    if any(MONOREPO_PATTERN.search(path) for path in files):
        rules.append(".skills/monorepo-engineering-standard/SKILL.md")
    return rules


def suggested_atomic_rules(files: list[str]) -> list[str]:
    selected: list[str] = []
    for pattern, rule_paths in ATOMIC_RULE_HINTS:
        if any(pattern.search(path) for path in files):
            selected.extend(rule_paths)
    return list(dict.fromkeys(selected))


def project_review_context(root: Path, files: list[str]) -> tuple[list[str], list[str], list[str]]:
    review_laws: list[str] = []
    patterns: list[str] = []
    agents_file = root / "AGENTS.md"
    if agents_file.is_file():
        in_patterns = False
        for idx, raw in enumerate(agents_file.read_text(encoding="utf-8", errors="replace").splitlines(), 1):
            stripped = raw.strip()
            if re.search(r"enforced by:\s*[^|\n]*review", stripped, re.IGNORECASE) and len(review_laws) < 15:
                review_laws.append(f"AGENTS.md:{idx}: {stripped}")
            if stripped.startswith("## "):
                in_patterns = "patterns to copy" in stripped.lower()
                continue
            if in_patterns and stripped.startswith("|") and not stripped.startswith(("| The change needs", "| :---")) and "<fill in" not in stripped and len(patterns) < 15:
                patterns.append(stripped)
    dir_guides: list[str] = []
    for file_rel in files:
        parent = Path(file_rel).parent
        while parent != Path(".") and parent != Path(""):
            for guide_name in ("AGENTS.md", "CLAUDE.md"):
                candidate = (parent / guide_name).as_posix()
                if (root / candidate).is_file():
                    dir_guides.append(candidate)
            parent = parent.parent
    return review_laws, patterns, sorted(dict.fromkeys(dir_guides))[:15]


def print_review_context(root: Path, files: list[str]) -> None:
    print("\nRequired review specs:")
    for spec in required_rule_files(files):
        print(f"  - {spec}")
    atomic = suggested_atomic_rules(files)
    if atomic:
        print("\nSuggested atomic rules:")
        for rule_path in atomic:
            print(f"  - {rule_path}")
    review_laws, patterns, dir_guides = project_review_context(root, files)
    if review_laws:
        print("\nProject review-only laws:")
        for law in review_laws:
            print(f"  - {law}")
    if patterns:
        print("\nPatterns to copy:")
        for row in patterns:
            print(f"  - {row}")
    if dir_guides:
        print("\nTouched directory guides:")
        for guide in dir_guides:
            print(f"  - {guide}")


def scope_warnings(files: list[str], max_files: int) -> list[str]:
    warnings: list[str] = []
    has_backend = any(BACKEND_PATTERN.search(path) for path in files)
    has_frontend = any(FRONTEND_PATTERN.search(path) for path in files)
    if has_backend and has_frontend:
        warnings.append("scope-split: diff mixes backend and frontend changes (agentic §6.3 — split commits)")
    if max_files > 0 and len(files) > max_files:
        warnings.append(f"blast-radius: {len(files)} files changed (limit {max_files}, agentic §5.4 — verify surgical scope)")
    return warnings


def sync_reminders(root: Path, files: list[str], diff_stdout: str, untracked: list[str]) -> list[str]:
    reminders: list[str] = []
    if ".env.example" not in files:
        existing_env = (root / ".env.example").read_text(encoding="utf-8", errors="replace") if (root / ".env.example").is_file() else ""
        added_lines: list[str] = []
        current_file = ""
        for line in diff_stdout.splitlines():
            if line.startswith("+++ b/"):
                current_file = line[6:]
            elif line.startswith("+") and not line.startswith("+++") and not TEST_PATH_RE.search(current_file):
                added_lines.append(line[1:])
        for rel in untracked:
            if not TEST_PATH_RE.search(rel) and (root / rel).is_file():
                added_lines.extend((root / rel).read_text(encoding="utf-8", errors="replace").splitlines()[:200])
        found_vars: list[str] = []
        for line in added_lines:
            for match in ENV_REF_RE.finditer(line):
                name = next((g for g in match.groups() if g), "")
                if name and not re.search(rf"^{re.escape(name)}=", existing_env, re.MULTILINE) and name not in found_vars:
                    found_vars.append(name)
        if found_vars:
            reminders.append(f"env-sync: new env lookup(s) ({', '.join(found_vars[:8])}) without .env.example entry (agentic §8)")
    if any(MIGRATION_FILE_RE.search(path) for path in files):
        reminders.append("migration-sync: schema/SQL changed — verify forward-only expand/contract, SPEC.md, and throwaway DB check")
    return reminders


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
    files, diff_cmd, untracked = git_changed_files(root, args.range)
    if not files:
        print("review-diff: no changed files found")
        return 0
    print("Changed files:")
    for path in files:
        print(f"  - {path}")
    print_review_context(root, files)
    warnings = scope_warnings(files, args.max_files)
    if warnings:
        print("\nScope warnings:")
        for warning in warnings:
            print(f"  - {warning}")
    diff_res = subprocess.run(diff_cmd, capture_output=True, text=True)
    diff_stdout = diff_res.stdout or ""
    reminders = sync_reminders(root, files, diff_stdout, untracked)
    if reminders:
        print("\nSync reminders:")
        for reminder in reminders:
            print(f"  - {reminder}")
    fix_count = open_fix_count(root)
    if fix_count > 0:
        print(f"\nAudit backlog open FIX items: {fix_count}")
    rc = run_static_check(root, files)
    if not args.no_diff:
        if diff_stdout:
            print("\nDiff preview:")
            lines = diff_stdout.splitlines()
            print("\n".join(lines[:200]))
            if len(lines) > 200:
                print(f"... ({len(lines) - 200} more lines; inspect per file)")
        if untracked:
            print("\nUntracked new files (inspect first 150 lines):")
            for path in untracked:
                print(f"  - {path}")
    return 1 if rc != 0 or (args.strict and warnings) else 0


if __name__ == "__main__":
    sys.exit(main())
