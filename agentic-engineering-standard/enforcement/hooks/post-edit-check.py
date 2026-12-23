#!/usr/bin/env python3
from __future__ import annotations

import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from hook_utils import READ_TOOLS, SKIP_DIRS, extract_cwd, extract_tool_targets, find_check_rules, parse_cli_and_payload, project_level, project_root, run_check_rules_inprocess

CODE_SUFFIXES = {
    ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".vue", ".svelte", ".astro",
    ".py", ".ipynb", ".go", ".rs", ".java", ".kt", ".kts", ".scala", ".php", ".cs", ".fs",
    ".dart", ".rb", ".swift", ".m", ".c", ".h", ".cc", ".cpp", ".hpp", ".ex", ".exs",
    ".sql", ".sh", ".bash", ".zsh", ".css", ".scss", ".sass", ".less", ".html",
}
AGENT_NAMES = {"AGENTS.md", "CLAUDE.md", "GEMINI.md"}


def is_checkable(relative: Path) -> bool:
    if set(relative.parts) & SKIP_DIRS:
        return False
    posix = relative.as_posix()
    if relative.suffix.lower() in CODE_SUFFIXES:
        return True
    if posix in ("TASK.md", ".github/copilot-instructions.md") or relative.name in AGENT_NAMES:
        return True
    return relative.parts[:1] == ("docs",) or relative.parts[:2] in ((".agents", "rules"), (".cursor", "rules"))


def run_check(root: Path, checker: Path, rel_paths: list[str]) -> list[str]:
    return run_check_rules_inprocess(root, checker, rel_paths)


def emit(cli: str, problems: list[str]) -> int:
    if not problems:
        if cli in ("antigravity", "cursor"):
            print(json.dumps({}))
        return 0
    summary = "\n".join(problems[:12])
    if len(problems) > 12:
        summary += f"\n... and {len(problems) - 12} more"
    message = f"PostToolUse standards gate failed on edited file(s):\n{summary}\nFix these immediately before continuing."
    if cli == "antigravity":
        print(json.dumps({"overwriteResult": message}))
        return 0
    if cli == "claude":
        print(json.dumps({"decision": "block", "reason": message}))
        return 0
    if cli == "cursor":
        print(json.dumps({"additional_context": message}))
        return 0
    print(message, file=sys.stderr)
    return 2


def main() -> int:
    cli, payload = parse_cli_and_payload("PostToolUse standards check on edited files.")
    if payload.get("error"):
        return emit(cli, [])
    name, raw_paths = extract_tool_targets(payload)
    if name in READ_TOOLS or not raw_paths:
        return emit(cli, [])
    cwd = extract_cwd(payload)
    by_root: dict[Path, list[str]] = {}
    for raw in raw_paths:
        target = Path(raw)
        target = (cwd / target).resolve() if not target.is_absolute() else target.resolve()
        if not target.is_file():
            continue
        root = project_root(target.parent)
        if root is None or not ((root / ".skills").exists() or (root / "scripts" / "checks" / "check-rules.py").is_file()) or project_level(root) != "full":
            continue
        try:
            relative = target.relative_to(root.resolve())
        except ValueError:
            continue
        if is_checkable(relative):
            by_root.setdefault(root, []).append(relative.as_posix())
    problems: list[str] = []
    for root, rel_paths in by_root.items():
        checker = find_check_rules(__file__)
        if checker is not None:
            problems.extend(run_check(root, checker, rel_paths))
    return emit(cli, problems)


if __name__ == "__main__":
    sys.exit(main())
