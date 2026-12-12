from __future__ import annotations

import argparse
import importlib.util
import json
import os
import re
import subprocess
import sys
from pathlib import Path

SKIP_DIRS = {
    "node_modules", "dist", "build", ".next", "vendor", "target", ".venv",
    "venv", "__pycache__", "coverage", ".turbo", ".git", ".skills",
}
READ_TOOLS = {
    "read", "read_file", "view_file", "view_file_outline", "view_code_item",
    "glob", "grep", "find_by_name", "grep_search", "list_dir", "ls",
}
PATH_KEYS = ("file_path", "notebook_path", "Path", "TargetFile", "AbsolutePath", "path", "file", "target_file")
PATCH_KEYS = ("patch", "input")
PATCH_PATH = re.compile(r"^(?:\*\*\* (?:(?:Update|Add|Delete) File|Move to): |\+\+\+ (?:[ab]/)?)(.+)$", re.MULTILINE)


def project_root(start: Path) -> Path | None:
    for candidate in [start, *start.parents]:
        if (candidate / ".git").exists():
            return candidate
    return None


def extract_cwd(payload: dict[str, object]) -> Path:
    cwd = payload.get("cwd")
    if isinstance(cwd, str) and cwd:
        return Path(cwd)
    for key in ("workspacePaths", "workspace_roots"):
        workspaces = payload.get(key)
        if isinstance(workspaces, list):
            for item in workspaces:
                if isinstance(item, str) and item:
                    return Path(item)
    return Path.cwd()


def parse_args_dict(raw: object) -> dict[str, object]:
    if isinstance(raw, dict):
        return {str(k): v for k, v in raw.items()}
    if isinstance(raw, str):
        try:
            parsed = json.loads(raw)
        except json.JSONDecodeError:
            return {}
        if isinstance(parsed, dict):
            return {str(k): v for k, v in parsed.items()}
    return {}


def extract_tool_call(payload: dict[str, object], command_keys: tuple[str, ...] = ()) -> tuple[str, dict[str, object]]:
    tool_call = payload.get("toolCall") or payload.get("tool_call")
    if isinstance(tool_call, dict):
        raw_name = tool_call.get("name")
        raw_args = tool_call.get("args") or tool_call.get("arguments")
    else:
        raw_name = payload.get("tool_name") or payload.get("tool") or payload.get("name")
        raw_args = payload.get("tool_input") or payload.get("input") or payload.get("args") or payload.get("arguments")
        if raw_name is None and payload.get("hook_event_name") == "beforeShellExecution":
            raw_name = "shell"
        if raw_args is None and any(k in payload for k in (*command_keys, *PATH_KEYS)):
            raw_args = payload
    name = raw_name.strip().lower().removeprefix("cortex_step_type_") if isinstance(raw_name, str) else ""
    return name, parse_args_dict(raw_args)


def extract_patch_paths(args: dict[str, object]) -> list[str]:
    paths: list[str] = []
    for key in PATCH_KEYS:
        value = args.get(key)
        if isinstance(value, str):
            for match in PATCH_PATH.finditer(value):
                candidate = match.group(1).strip()
                if candidate and candidate != "/dev/null":
                    paths.append(candidate)
    return paths


def extract_tool_targets(payload: dict[str, object]) -> tuple[str, list[str]]:
    name, args = extract_tool_call(payload)
    paths: list[str] = []
    for key in PATH_KEYS:
        value = args.get(key)
        if isinstance(value, str):
            paths.append(value)
            break
    paths.extend(extract_patch_paths(args))
    return name, paths


def find_check_rules(root: Path, hook_file: str) -> Path | None:
    env_skills = os.environ.get("SKILLS_SOURCE")
    candidates = [
        root / "scripts" / "checks" / "check-rules.py",
        root / ".skills" / "agentic-engineering-standard" / "scripts" / "check-rules.py",
        Path(hook_file).resolve().parents[2] / "scripts" / "check-rules.py",
    ]
    if env_skills:
        candidates.append(Path(env_skills) / "agentic-engineering-standard" / "scripts" / "check-rules.py")
    candidates.append(Path.home() / "coding" / "skills" / "agentic-engineering-standard" / "scripts" / "check-rules.py")
    for candidate in candidates:
        if candidate.is_file():
            return candidate
    return None


def run_check_rules_inprocess(root: Path, checker: Path, rel_paths: list[str]) -> list[str]:
    spec = importlib.util.spec_from_file_location("agentic_check_rules", checker)
    if spec is None or spec.loader is None:
        return []
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    if not (hasattr(module, "load_allowlist") and hasattr(module, "should_check_memory")):
        file_args = [arg for path in rel_paths for arg in ("--file", path)]
        res = subprocess.run([sys.executable, str(checker), *file_args, str(root)], cwd=root, capture_output=True, text=True)
        return [] if res.returncode == 0 else [l for l in res.stdout.splitlines() if l.strip() and not l.startswith("check-rules:")]
    allow = module.load_allowlist(root / "scripts" / "checks" / "rules-allow.txt")
    files = module.resolve_explicit_files(root, rel_paths[:200])
    run_task, run_docs, run_agents = module.should_check_memory(root, files)
    quality_limits = (80, 4, 5, 800)
    problems = list(module.check_code(root, files, allow, staged=False, quality_limits=quality_limits))
    if run_agents:
        problems.extend(module.check_agent_rules(root))
        problems.extend(module.check_agent_files(root, 12000, allow))
    if run_task:
        problems.extend(module.check_task(root, 40))
    if run_docs:
        problems.extend(module.check_docs(root, allow))
    return problems


def parse_cli_and_payload(description: str) -> tuple[str, dict[str, object]]:
    parser = argparse.ArgumentParser(description=description)
    parser.add_argument("--cli", choices=("claude", "antigravity", "codex", "cursor"), default="claude")
    args = parser.parse_args()
    try:
        raw_payload = json.load(sys.stdin)
    except json.JSONDecodeError:
        raw_payload = {}
    payload = {str(k): v for k, v in raw_payload.items()} if isinstance(raw_payload, dict) else {}
    return str(args.cli), payload
