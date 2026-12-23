from __future__ import annotations

import fnmatch
import json
import re
import subprocess
from collections import Counter
from pathlib import Path

CODE_RULES = ("comment", "suppression", "type-bypass", "fn-length", "nesting", "params", "file-length", "duplication", "test-path", "test-quality", "diff-tests")
SETUP_CHECKS = ("gates", "ci", "ci-secret-scan", "secret-scan", "types-and-lint", "architecture", "migrations", "ui-checks", "spelling", "rule-check", "project-memory", "guides", "commit-message", "agent-links")
NEVER_EXCEPTED = ("rule-check", "secret-scan", "ci-secret-scan", "agent-links")
LEVELS = ("full", "light", "client")
SETTINGS = ("level", "checks", "exceptions")
SETTINGS_FILE = "agent-setup.json"
KNOWN_FILE = "scripts/checks/known-problems.json"
SKIP_DIRS = {"node_modules", "dist", "build", ".next", "vendor", "target", ".venv", "venv", "__pycache__", "coverage", ".turbo", ".git", ".skills"}
PROBLEM = re.compile(r"^(?P<path>.+?):\d+ (?P<rule>[a-z-]+): ")
PARTNER = "duplication-partner"
DUPLICATE_OF = re.compile(r" code lines duplicate (?P<path>.+):\d+$")


def allowed(path: str, rule: str, allow: list[str]) -> bool:
    return any(fnmatch.fnmatch(path, tokens[0]) and tokens[1:2] in ([], [rule]) for entry in allow if (tokens := entry.split()))


def read_project_file(root: Path, relative: str, staged: bool) -> str:
    if staged and not Path(relative).is_absolute():
        result = subprocess.run(["git", "show", f":./{relative}"], cwd=root, capture_output=True, text=True, errors="replace")
        return result.stdout if result.returncode == 0 else ""
    path = root / relative
    return path.read_text(encoding="utf-8", errors="replace") if path.is_file() else ""


def read_object(text: str) -> dict[str, object]:
    try:
        data = json.loads(text)
    except ValueError:
        return {}
    return data if isinstance(data, dict) else {}


def read_allowlist(root: Path, relative: str, staged: bool = False) -> list[str]:
    lines = read_project_file(root, relative, staged).splitlines()
    return [entry for line in lines if (entry := line.split("#", 1)[0].strip())]


def exception_problems(exceptions: object) -> list[str]:
    if not isinstance(exceptions, dict):
        return ["exceptions must map a check name to a reason"]
    problems: list[str] = []
    for name, reason in exceptions.items():
        if name not in SETUP_CHECKS + CODE_RULES:
            problems.append(f"unknown exception {name!r} (expected one of {', '.join(SETUP_CHECKS + CODE_RULES)})")
        elif name == "rule-check":
            problems.append(f"rule-check cannot be excepted; name one rule: {', '.join(CODE_RULES)}")
        elif name in NEVER_EXCEPTED:
            problems.append(f"{name} cannot be excepted")
        elif not isinstance(reason, str) or not reason.strip():
            problems.append(f"exception {name} needs a reason")
    return problems


def settings_problems(settings: dict[str, object]) -> list[str]:
    problems = [f"unknown setting {name!r} (expected {', '.join(SETTINGS)})" for name in settings if name not in SETTINGS]
    if settings.get("level", "full") not in LEVELS:
        problems.append(f"level must be one of {', '.join(LEVELS)}")
    checks = settings.get("checks", "x")
    if not isinstance(checks, str) or not checks.strip():
        problems.append("checks must be the command that runs this project's checks")
    return problems + exception_problems(settings.get("exceptions", {}))


def project_exceptions(root: Path, staged: bool = False) -> list[str]:
    settings = read_object(read_project_file(root, SETTINGS_FILE, staged))
    exceptions = settings.get("exceptions")
    if settings_problems(settings) or not isinstance(exceptions, dict):
        return []
    return [f"* {rule}" for rule in exceptions if rule in CODE_RULES]


def count_problems(problems: list[str]) -> Counter[tuple[str, str]]:
    return Counter((found["path"], found["rule"]) for problem in problems if (found := PROBLEM.match(problem)))


def drop_known(root: Path, problems: list[str], staged: bool = False) -> list[str]:
    known = read_object(read_project_file(root, KNOWN_FILE, staged))
    if not known:
        return problems
    counts = count_problems(problems)

    def known_limit(rules: dict[str, object], rule: str) -> int:
        names = [rule, PARTNER] if staged and rule == "duplication" else [rule]
        return sum(count for name in names if isinstance(count := rules.get(name), int))

    def is_known(problem: str) -> bool:
        found = PROBLEM.match(problem)
        rules = known.get(found["path"]) if found else None
        return found is not None and isinstance(rules, dict) and counts[found["path"], found["rule"]] <= known_limit(rules, found["rule"])

    return [problem for problem in problems if not is_known(problem)]


def record_known(root: Path, problems: list[str]) -> tuple[int, int]:
    files: dict[str, dict[str, int]] = {}
    counts = count_problems(problems)
    counts.update((other["path"], PARTNER) for problem in problems if (other := DUPLICATE_OF.search(problem)))
    for (path, rule), count in sorted(counts.items()):
        if rule != "diff-tests":
            files.setdefault(path, {})[rule] = count
    target = root / KNOWN_FILE
    if files:
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(json.dumps(files, indent=2) + "\n", encoding="utf-8")
    else:
        target.unlink(missing_ok=True)
    return sum(1 for problem in problems if PROBLEM.match(problem)), len(files)
