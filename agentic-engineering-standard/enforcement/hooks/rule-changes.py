#!/usr/bin/env python3
from __future__ import annotations

import contextlib
import hashlib
import json
import os
import re
import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from hook_utils import COMMAND_KEYS, extract_cwd, extract_tool_call, first_str, parse_cli_and_payload, project_root

AGENT_FILES = r"(?:AGENTS|CLAUDE|GEMINI|HARD-RULES)\.md$|\.(?:cursor|windsurf)rules$|(?:agent-setup|managed-settings)\.json$|\.(?:agents|claude|codex|cursor)/"
STANDARD_FILES = r"agentic-engineering-standard/(?:enforcement|scripts|rules|agents)/"
HOOK_FILES = r"\.husky/|\.pre-commit-config\.ya?ml$|lefthook\.ya?ml$|scripts/(?:verify|checks|gates)"
CI_FILES = r"\.(?:github|circleci)/|\.gitlab-ci\.ya?ml$|Jenkinsfile|(?:azure|bitbucket)-pipelines\.ya?ml$"
WEB_CHECKS = r"(?:eslint|stylelint|cspell|vitest|jest|playwright)\.config\.|\.eslintrc|\.?stylelintrc|biome\.jsonc?$|eslint-config[^/]*(?:/|$)|\.?cspell\.json$|tsconfig[\w.-]*\.json$|\.dependency-cruiser"
PYTHON_CHECKS = r"\.?ruff\.toml$|(?:mypy|pytest)\.ini$|pyrightconfig\.json$|\.importlinter$|setup\.cfg$"
OTHER_CHECKS = (
    r"\.gitleaksignore$|\.?gitleaks\.toml$|\.?semgrep\.ya?ml$|\.golangci\.ya?ml$|(?:clippy|deny|rustfmt)\.toml$"
    r"|phpstan\.neon|psalm\.xml$|deptrac\.ya?ml$|analysis_options\.yaml$|Directory\.Build\.props$|\.editorconfig$"
)
PACKAGE_FILES = (
    r"(?:package|composer)\.json$|(?:pyproject|Cargo)\.toml$|requirements[\w.-]*\.txt$|go\.mod$|pubspec\.yaml$|Gemfile$"
    r"|pom\.xml$|build\.gradle(?:\.kts)?$|[\w.-]+\.csproj$"
)
RULE_FILES = re.compile(rf"(^|/)(?:{'|'.join((AGENT_FILES, STANDARD_FILES, HOOK_FILES, CI_FILES, WEB_CHECKS, PYTHON_CHECKS, OTHER_CHECKS, PACKAGE_FILES))})")
GIT_COMMIT = re.compile(r"\bgit\b[^\n;|&]*\scommit\b")
FOLDER = re.compile(r"(?:\bcd|\bgit\s+-C)\s+(?:\"([^\"]+)\"|'([^']+)'|([^\s'\";&|)]+))")
TURNED_OFF = re.compile(r"['\"]?([@\w][\w@/.-]*)['\"]?\s*:\s*\[?\s*(?:['\"]off['\"]|0\b)")
DEPENDENCY_GROUPS = ("dependencies", "devDependencies", "peerDependencies", "optionalDependencies")
LIST_LIMIT = 15
TITLE = "Rule files changed and not pushed yet (nothing was blocked; look at these before you push):"
NOTE = "Repeat this list in your final report to the user, with the reason for each change."


def run_git(root: Path, *arguments: str, settings: dict[str, str] | None = None) -> str | None:
    pairs = {"core.quotePath": "false", "core.fsmonitor": "false", **(settings or {})}
    environment = os.environ | {"GIT_CONFIG_COUNT": str(len(pairs))}
    for index, (name, value) in enumerate(pairs.items()):
        environment |= {f"GIT_CONFIG_KEY_{index}": name, f"GIT_CONFIG_VALUE_{index}": value}
    with contextlib.suppress(OSError, subprocess.TimeoutExpired):
        result = subprocess.run(["git", *arguments], cwd=root, env=environment, capture_output=True, text=True, errors="replace", timeout=3)
        return result.stdout if result.returncode == 0 else None
    return None


def compare(root: Path, *arguments: str) -> str | None:
    names = (run_git(root, "config", "--name-only", "--get-regexp", r"^filter\..*\.(clean|process|required)$") or "").splitlines()
    settings = {name: "false" if name.endswith(".required") else "" for name in names}
    return run_git(root, "diff", "--no-ext-diff", "--no-textconv", "--ignore-submodules=all", *arguments, settings=settings)


def last_shared_commit(root: Path) -> str | None:
    shared = run_git(root, "merge-base", "HEAD", "@{upstream}")
    if shared:
        return shared.strip()
    newest = first_unshared = (run_git(root, "rev-parse", "HEAD") or "").strip()
    if run_git(root, "remote"):
        commits = run_git(root, "rev-list", "--topo-order", "HEAD", "--not", "--remotes")
        if commits is None:
            return None
        if not commits:
            return newest
        first_unshared = commits.split()[-1]
    parent = run_git(root, "rev-parse", "--verify", "--quiet", f"{first_unshared}~1") or run_git(root, "hash-object", "-t", "tree", os.devnull)
    return parent.strip() if parent else None


def read_json(text: str) -> dict[str, object] | None:
    try:
        data = json.loads(text)
    except ValueError:
        return None
    return data if isinstance(data, dict) else None


def named_entries(package: dict[str, object], groups: tuple[str, ...]) -> dict[str, object]:
    return {name: value for group in groups if isinstance(entries := package.get(group), dict) for name, value in entries.items()}


def package_changes(before: str, after: str) -> list[str] | None:
    old, new = read_json(before), read_json(after)
    if old is None or new is None:
        return None
    old_packages, new_packages = named_entries(old, DEPENDENCY_GROUPS), named_entries(new, DEPENDENCY_GROUPS)
    old_scripts, new_scripts = named_entries(old, ("scripts",)), named_entries(new, ("scripts",))
    others = [name for name in {**old, **new} if name not in (*DEPENDENCY_GROUPS, "scripts") and old.get(name) != new.get(name)]
    groups = (
        ("added", [name for name in new_packages if name not in old_packages]),
        ("removed", [name for name in old_packages if name not in new_packages]),
        ("updated", [name for name, version in new_packages.items() if name in old_packages and old_packages[name] != version]),
        ("changed script", [name for name in {**old_scripts, **new_scripts} if old_scripts.get(name) != new_scripts.get(name)]),
        ("changed", others),
    )
    return [f"{word} {', '.join(names)}" for word, names in groups if names]


def turned_off(root: Path, base: str, path: str) -> list[str]:
    lines = (compare(root, "-U0", base, "--", path) or "").splitlines()
    found = {sign: {name for line in lines if line.startswith(sign) for name in TURNED_OFF.findall(line)} for sign in "+-"}
    return sorted(found["+"] - found["-"])


def describe(root: Path, base: str, path: str, status: str) -> str | None:
    if status == "D":
        return "deleted"
    if status == "A":
        return "new file"
    if path.rsplit("/", 1)[-1] == "package.json":
        after = (root / path).read_text(encoding="utf-8", errors="replace") if (root / path).is_file() else ""
        changes = package_changes(run_git(root, "show", f"{base}:{path}") or "", after)
        if changes is not None:
            return "; ".join(changes) or None
    names = turned_off(root, base, path)
    return f"turned off {', '.join(names)}" if names else "changed"


def rule_changes(root: Path, base: str | None) -> str:
    listing = compare(root, "--no-renames", "--name-status", "-z", base) if base else None
    untracked = run_git(root, "ls-files", "--others", "--exclude-standard", "-z")
    if listing is None or untracked is None:
        return "  git did not answer; look at the changed files yourself"
    fields = listing.split("\0")
    changed = dict(zip(fields[1::2], fields[::2]))
    changed |= {path: "A" for path in untracked.split("\0") if path}
    paths = sorted(path for path in changed if RULE_FILES.search(path))
    described = [(path, describe(root, base, path, changed[path])) for path in paths[: LIST_LIMIT * 2]]
    lines = [f"  {path}: {text}" for path, text in described if text]
    hidden = max(0, len(lines) - LIST_LIMIT) + len(paths[LIST_LIMIT * 2 :])
    return "\n".join([*lines[:LIST_LIMIT], *([f"  ... and {hidden} more"] if hidden else [])])


def is_new(root: Path, base: str | None, summary: str) -> bool:
    shown = f"{base}\n{summary}"
    folder = Path(os.environ.get("XDG_STATE_HOME") or Path.home() / ".local" / "state") / "agent-guard" / "rule-changes"
    marker = folder / hashlib.sha256(str(root.resolve()).encode()).hexdigest()[:24]
    with contextlib.suppress(OSError):
        if not summary:
            marker.unlink(missing_ok=True)
        elif marker.is_file() and marker.read_text(encoding="utf-8") == shown:
            return False
        else:
            folder.mkdir(parents=True, exist_ok=True)
            marker.write_text(shown, encoding="utf-8")
    return bool(summary)


def command_folders(cwd: Path, command: str) -> list[Path]:
    folders = [cwd]
    for match in FOLDER.finditer(command):
        folder = folders[-1] / Path(next(filter(None, match.groups()))).expanduser()
        if folder.is_dir():
            folders.append(folder)
    return folders


def main() -> int:
    cli, payload = parse_cli_and_payload("Shows changed rule files after a commit and at the end of a turn.")
    event = payload.get("hook_event_name")
    if cli != "claude" or event not in ("PostToolUse", "Stop"):
        return 0
    folders = [extract_cwd(payload)]
    if event == "PostToolUse":
        command = first_str(extract_tool_call(payload, COMMAND_KEYS)[1], COMMAND_KEYS) or ""
        if not GIT_COMMIT.search(command):
            return 0
        folders = command_folders(folders[0], command)
    roots = dict.fromkeys(root for folder in folders if (root := project_root(folder)) is not None)
    found = []
    for root in roots:
        if run_git(root, "rev-parse", "--verify", "--quiet", "HEAD") is None:
            continue
        base = last_shared_commit(root)
        summary = rule_changes(root, base)
        if is_new(root, base, summary):
            found.append((root, summary))
    if not found:
        return 0
    message = "\n".join([TITLE, *(f"{root.name}\n{summary}" for root, summary in found)])
    answer: dict[str, object] = {"systemMessage": message}
    if event == "PostToolUse":
        answer["hookSpecificOutput"] = {"hookEventName": "PostToolUse", "additionalContext": f"{message}\n{NOTE}"}
    print(json.dumps(answer))
    return 0


if __name__ == "__main__":
    sys.exit(main())
