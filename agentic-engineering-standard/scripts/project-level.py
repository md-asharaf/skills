#!/usr/bin/env python3
from __future__ import annotations

import argparse
import importlib.util
import json
import os
import re
import sys
from pathlib import Path
from types import ModuleType

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "enforcement" / "hooks"))
from hook_utils import LEVELS, project_level, project_settings

REQUIRED, RECOMMENDED, SKIPPED = "required", "recommended", "skipped"
RULES = (
    ("gates", re.compile(r"^pre-commit hook does not run `"), (REQUIRED, RECOMMENDED, SKIPPED)),
    ("ci", re.compile(r"^CI does not run `"), (REQUIRED, RECOMMENDED, SKIPPED)),
    ("ci-secret-scan", re.compile(r"^CI does not run gitleaks"), (REQUIRED, RECOMMENDED, SKIPPED)),
    ("secret-scan", re.compile(r"gitleaks|^secret scan"), (REQUIRED, REQUIRED, REQUIRED)),
    ("types-and-lint", re.compile(r"^(typescript|javascript|python|go|rust|jvm|dotnet|php|ruby|dart|swift): "), (REQUIRED, RECOMMENDED, SKIPPED)),
    ("architecture", re.compile(r"^backend: "), (REQUIRED, RECOMMENDED, SKIPPED)),
    ("migrations", re.compile(r"^migrations: "), (REQUIRED, RECOMMENDED, SKIPPED)),
    ("ui-checks", re.compile(r"^frontend: "), (REQUIRED, RECOMMENDED, SKIPPED)),
    ("spelling", re.compile(r"cspell|^jargon"), (RECOMMENDED, RECOMMENDED, SKIPPED)),
    ("rule-check", re.compile(r"^project rules|check-rules\.py"), (REQUIRED, RECOMMENDED, SKIPPED)),
    ("project-memory", re.compile(r"^(TASK|SPECS?)\.md|^docs/"), (REQUIRED, RECOMMENDED, SKIPPED)),
    ("guides", re.compile(r"(^|/)(AGENTS|CLAUDE|GEMINI)\.md|^\.github/copilot-instructions|^\.cursor/rules/standards"), (REQUIRED, REQUIRED, SKIPPED)),
    ("ci", re.compile(r"^CI "), (REQUIRED, RECOMMENDED, SKIPPED)),
    ("commit-message", re.compile(r"commit-msg"), (REQUIRED, RECOMMENDED, SKIPPED)),
    ("gates", re.compile(r"gates\.sh|semgrep|pre-commit"), (REQUIRED, RECOMMENDED, SKIPPED)),
    ("agent-links", re.compile(r"^\.(skills|agents|claude|cursor|codex|github)\b|^git repository|^hook smoke"), (REQUIRED, REQUIRED, REQUIRED)),
)
NEVER_EXCEPTED = ("secret-scan", "ci-secret-scan", "agent-links")
SETTINGS = ("level", "checks", "exceptions")
MANAGED_HOOKS = (".husky/pre-commit", "lefthook.yml", "lefthook.yaml", ".pre-commit-config.yaml")
FULL_MEMORY = ("TASK.md", "docs/AUDIT_BACKLOG.md")
STAGED_SCAN = re.compile(r"\bgitleaks\s+(git|protect)\b.*\s--staged\b|^-?\s*id:\s*gitleaks\b")
STARTS_LEFTHOOK = re.compile(r"lefthook[\"']?\s+run\b")
STARTS_PRE_COMMIT = re.compile(r"\bpre_commit\b|\bhook-impl\b|\bpre-commit\s+run\b")
REPLACED_BY_CHECKS = (
    "scripts/gates.sh",
    "pre-commit hook does not run scripts/gates.sh",
    "pre-commit hook running ./scripts/gates.sh",
    "CI does not run scripts/gates.sh",
)


def load_audit() -> ModuleType:
    spec = importlib.util.spec_from_file_location("audit_project", Path(__file__).with_name("audit-project.py"))
    if spec is None or spec.loader is None:
        raise ImportError("audit-project.py cannot be loaded")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


AUDIT = load_audit()


def settings_problems(settings: dict[str, object], read_problem: str) -> list[str]:
    problems = [read_problem] if read_problem else []
    problems += [f"unknown setting {name!r} (expected {', '.join(SETTINGS)})" for name in settings if name not in SETTINGS]
    if settings.get("level", "full") not in LEVELS:
        problems.append(f"level must be one of {', '.join(LEVELS)}")
    checks = settings.get("checks", "x")
    if not isinstance(checks, str) or not checks.strip():
        problems.append("checks must be the command that runs this project's checks")
    exceptions = settings.get("exceptions", {})
    if not isinstance(exceptions, dict):
        return [*problems, "exceptions must map a check name to a reason"]
    known = list(dict.fromkeys(name for name, _, _ in RULES))
    for name, reason in exceptions.items():
        if name not in known:
            problems.append(f"unknown exception {name!r} (expected one of {', '.join(known)})")
        elif name in NEVER_EXCEPTED:
            problems.append(f"{name} cannot be excepted")
        elif not isinstance(reason, str) or not reason.strip():
            problems.append(f"exception {name} needs a reason")
    return problems


def classify(item: str) -> tuple[str, tuple[str, str, str]]:
    return next(((name, needs) for name, pattern, needs in RULES if pattern.search(item)), ("other", (REQUIRED, REQUIRED, REQUIRED)))


def with_gate_lines(root: Path, files: list[Path], modes: tuple[str, ...]) -> list[str]:
    lines = [line for path in files for line in AUDIT.command_lines(AUDIT.read_safe(path))]
    gates = AUDIT.read_safe(root / "scripts/gates.sh") if (root / "scripts/gates.sh").is_file() else ""
    for mode in modes:
        if AUDIT.has_gate_invocation(mode, files):
            lines += AUDIT.command_lines(AUDIT.extract_gate_branch(gates, mode))
    return lines


def installed_hooks(root: Path) -> list[Path]:
    own = AUDIT.git_hooks_dir(root) / "pre-commit"
    if not own.is_file() or not os.access(own, os.X_OK):
        return []
    starts = "\n".join(AUDIT.command_lines(AUDIT.read_safe(own)))
    lefthook = STARTS_LEFTHOOK.search(starts) is not None
    in_husky = ".husky" in own.relative_to(root).parts if own.is_relative_to(root) else False
    used = {".husky/pre-commit": in_husky, "lefthook.yml": lefthook, "lefthook.yaml": lefthook, ".pre-commit-config.yaml": STARTS_PRE_COMMIT.search(starts) is not None}
    return [own, *(root / name for name in MANAGED_HOOKS if used[name] and (root / name).is_file())]


def runs_command(lines: list[str], command: str) -> bool:
    pattern = re.compile(rf"(?<![\w-]){re.escape(command)}(?![\w-])")
    return any(pattern.search(line) for line in lines)


def adapted_items(root: Path, checks: object, items: list[str]) -> list[str]:
    adapted = list(items)
    installed = installed_hooks(root)
    lines = with_gate_lines(root, installed, ("staged",))
    if isinstance(checks, str) and checks.strip():
        adapted = [item for item in adapted if not item.startswith(REPLACED_BY_CHECKS)]
        if not runs_command(lines, checks):
            adapted.append(f"pre-commit hook does not run `{checks}`")
        ci_files = AUDIT.existing_glob(root, AUDIT.CI_PATTERNS)
        if ci_files and not runs_command(with_gate_lines(root, ci_files, ("ci", "static", "runtime")), checks):
            adapted.append(f"CI does not run `{checks}`")
    if not any(STAGED_SCAN.search(line) or AUDIT.branch_runs_gitleaks(line) for line in lines):
        unused = [name for name in MANAGED_HOOKS if (root / name).is_file() and root / name not in installed]
        hint = f"; {unused[0]} is not installed in this copy, run its install command" if unused else ""
        adapted.append(f"secret scan before each commit (gitleaks git --staged in a pre-commit hook that git runs{hint})")
    return adapted


def sort_items(root: Path, items: list[str]) -> list[tuple[str, str]]:
    settings, read_problem = project_settings(root)
    problems = settings_problems(settings, read_problem)
    level = project_level(root)
    exceptions = settings.get("exceptions")
    reasons = exceptions if isinstance(exceptions, dict) and not problems else {}
    result = [(REQUIRED, f"agent-setup.json: {problem}") for problem in problems]
    for item in adapted_items(root, settings.get("checks"), items):
        name, needs = classify(item)
        need = needs[LEVELS.index(level)]
        if name in reasons and need != SKIPPED:
            result.append(("excepted", f"{name}: {reasons[name]} ({item})"))
        elif need != SKIPPED:
            result.append((need, item))
    return result


def save_problem(root: Path, level: str) -> str:
    settings, read_problem = project_settings(root)
    if read_problem:
        return f"{read_problem}; fix it first, nothing was changed"
    if settings and project_level(root) != level:
        return "This project already has a saved setup level; the owner changes it in agent-setup.json (or .agents/setup.json)"
    if level != "full" and not settings and all((root / name).is_file() for name in FULL_MEMORY):
        return "This project is set up at the full level; the owner lowers it by writing agent-setup.json"
    return ""


def save_level(root: Path, level: str) -> int:
    problem = save_problem(root, level)
    if problem:
        print(problem, file=sys.stderr)
        return 2
    settings = project_settings(root)[0]
    if settings.get("level") == level:
        return 0
    path = root / (".agents/setup.json" if level == "client" else "agent-setup.json")
    path.parent.mkdir(exist_ok=True)
    path.write_text(json.dumps(settings | {"level": level}, indent=2) + "\n", encoding="utf-8")
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description="Read a project's setup level and sort setup gaps by it")
    parser.add_argument("command", choices=("level", "save", "sort"))
    parser.add_argument("--root", type=Path, default=Path())
    parser.add_argument("--level", choices=LEVELS)
    options = parser.parse_args()
    if options.command == "level":
        print(project_level(options.root))
    elif options.command == "save":
        return save_level(options.root, options.level)
    else:
        for need, item in sort_items(options.root, [line for line in sys.stdin.read().splitlines() if line]):
            print(f"{need}\t{item}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
