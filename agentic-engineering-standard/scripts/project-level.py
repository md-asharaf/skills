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
sys.path.insert(0, str(Path(__file__).resolve().parent))
from hook_utils import LEVELS, project_level, project_settings
from project_advice import FULL_MEMORY, advice, level_question
from rule_exceptions import CODE_RULES, settings_problems

REQUIRED, RECOMMENDED, SKIPPED = "required", "recommended", "skipped"
RULES = (
    ("gates", re.compile(r"^pre-commit hook does not run `"), (REQUIRED, RECOMMENDED, SKIPPED)),
    ("ci", re.compile(r"^CI does not run `"), (REQUIRED, RECOMMENDED, SKIPPED)),
    ("ci-secret-scan", re.compile(r"^CI does not run gitleaks"), (REQUIRED, RECOMMENDED, SKIPPED)),
    ("secret-scan", re.compile(r"gitleaks|^secret scan"), (REQUIRED, REQUIRED, REQUIRED)),
    ("types-and-lint", re.compile(r"^(typescript|javascript|python|go|rust|jvm|dotnet|php|ruby|dart|swift): "), (RECOMMENDED, RECOMMENDED, SKIPPED)),
    ("architecture", re.compile(r"^backend: |semgrep"), (RECOMMENDED, RECOMMENDED, SKIPPED)),
    ("migrations", re.compile(r"^migrations: "), (RECOMMENDED, RECOMMENDED, SKIPPED)),
    ("ui-checks", re.compile(r"^frontend: "), (RECOMMENDED, RECOMMENDED, SKIPPED)),
    ("spelling", re.compile(r"cspell|^jargon"), (RECOMMENDED, SKIPPED, SKIPPED)),
    ("rule-check", re.compile(r"^project rules|check-rules\.py"), (REQUIRED, SKIPPED, SKIPPED)),
    ("project-memory", re.compile(r"^(TASK|SPECS?)\.md|^docs/"), (REQUIRED, SKIPPED, SKIPPED)),
    ("guides", re.compile(r"(^|/)(AGENTS|CLAUDE|GEMINI)\.md|^\.github/copilot-instructions|^\.cursor/rules/standards"), (REQUIRED, REQUIRED, SKIPPED)),
    ("ci", re.compile(r"^CI "), (REQUIRED, SKIPPED, SKIPPED)),
    ("commit-message", re.compile(r"commit-msg"), (REQUIRED, SKIPPED, SKIPPED)),
    ("gates", re.compile(r"gates\.sh|pre-commit"), (REQUIRED, SKIPPED, SKIPPED)),
    ("agent-links", re.compile(r"^\.(skills|agents|claude|cursor|codex|github)\b|^git repository|^hook smoke"), (REQUIRED, REQUIRED, REQUIRED)),
)
MANAGED_HOOKS = (".husky/pre-commit", "lefthook.yml", "lefthook.yaml", ".pre-commit-config.yaml")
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


def code_exceptions(root: Path, reasons: dict[str, str]) -> list[tuple[str, str]]:
    named = [name for name in CODE_RULES if name in reasons]
    result = [("excepted", f"{name}: {reasons[name]} (not checked while editing or at commit)") for name in named]
    checker = root / "scripts/checks/check-rules.py"
    if named and checker.is_file() and not ("rule_exceptions" in AUDIT.read_safe(checker) and checker.with_name("rule_exceptions.py").is_file()):
        source = Path(__file__).resolve().parent
        result.append((RECOMMENDED, f"scripts/checks/check-rules.py ignores the exceptions at commit: copy check-rules.py, memory_rules.py and rule_exceptions.py from {source}"))
    return result


def sort_items(root: Path, items: list[str], level: str) -> list[tuple[str, str]]:
    settings, read_problem = project_settings(root)
    problems = [read_problem] if read_problem else settings_problems(settings)
    if settings.get("exceptions") and level != "client" and not (root / "agent-setup.json").is_file():
        problems.append("exceptions belong in the tracked agent-setup.json, not in .agents/setup.json")
    exceptions = settings.get("exceptions")
    reasons = {str(name): str(reason) for name, reason in exceptions.items()} if isinstance(exceptions, dict) and not problems else {}
    result = [(REQUIRED, f"agent-setup.json: {problem}") for problem in problems]
    for item in adapted_items(root, settings.get("checks"), items):
        name, needs = classify(item)
        need = needs[LEVELS.index(level)]
        if name in reasons and need != SKIPPED:
            result.append(("excepted", f"{name}: {reasons[name]} ({item})"))
        elif need != SKIPPED:
            result.append((need, item))
    if level != "client":
        commands = with_gate_lines(root, [*installed_hooks(root), *AUDIT.existing_glob(root, AUDIT.CI_PATTERNS)], ("staged", "ci", "static", "runtime"))
        has_checks = bool(settings.get("checks")) or level == "full"
        result += code_exceptions(root, reasons) + [(RECOMMENDED, item) for item in advice(root, commands, has_checks)]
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
    parser = argparse.ArgumentParser(description="Read a project's setup level and sort setup gaps by it", allow_abbrev=False)
    parser.add_argument("command", choices=("ask", "level", "checks", "save", "sort"))
    parser.add_argument("--root", type=Path, default=Path())
    parser.add_argument("--level", choices=LEVELS)
    options = parser.parse_args()
    level = options.level or project_level(options.root)
    if options.command == "save":
        return save_level(options.root, level)
    if options.command == "sort":
        lines = [line for line in sys.stdin.read().splitlines() if line]
        print("\n".join(f"{need}\t{item}" for need, item in sort_items(options.root, lines, level)))
        return 0
    checks = project_settings(options.root)[0].get("checks")
    answers = {"ask": level_question(options.root), "level": level, "checks": checks if isinstance(checks, str) else ""}
    print(answers[options.command])
    return 0


if __name__ == "__main__":
    sys.exit(main())
