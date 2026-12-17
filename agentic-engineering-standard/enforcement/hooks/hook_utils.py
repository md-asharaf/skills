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
TOOL_ACTIONS = {
    "bash": "shell",
    "run_command": "shell",
    "shell": "shell",
    "shell_exec": "shell",
    "shell_command": "shell",
    "execute_command": "shell",
    "run_shell": "shell",
    "run_terminal_cmd": "shell",
    "terminal": "shell",
    "local_shell": "shell",
    "command": "shell",
    "exec": "shell",
    "edit": "write",
    "write": "write",
    "multiedit": "write",
    "multi_edit": "write",
    "notebookedit": "write",
    "edit_notebook": "write",
    "edit_file": "write",
    "write_file": "write",
    "write_to_file": "write",
    "write_blob": "write",
    "file_change": "write",
    "replace_file_content": "write",
    "multi_replace_file_content": "write",
    "strreplace": "write",
    "delete": "write",
    "delete_directory": "write",
    "move": "write",
    "apply_patch": "write",
    "apply_diff": "write",
    "create_file": "write",
    "create_or_edit": "write",
    "update_file": "write",
    "remove_file": "write",
    "rm_file": "write",
    "search_replace": "write",
    "patch": "write",
    "read": "read",
    "read_file": "read",
    "view_file": "read",
    "view_file_outline": "read",
    "view_code_item": "read",
    "glob": "read",
    "grep": "read",
    "find_by_name": "read",
    "grep_search": "read",
    "list_dir": "read",
    "ls": "read",
}
COMMAND_KEYS = ("command", "CommandLine", "cmd", "command_line")
SCRIPT_WRITE_MARKERS = [
    r"open\([^)]*['\"][wa]",
    r"write_text|write_bytes|writeFile|\.write\(",
    r"Path\([^)]*\)\.(?:write_text|write_bytes|unlink|rmdir|rename|replace)",
    r"os\.(?:remove|unlink|rename|replace)",
    r"shutil\.(?:copy|copy2|copyfile|move|rmtree)",
]
SHELL_FILE_WRITE_MARKERS = [
    r"\b(?:sed|perl|ruby|python[23]?)\b[^|;&\n]*\s-i(?:\S*)?(?:\s|$)|--in-place",
    r"(?<![<>&0-9])>{1,2}(?!&)",
    r"\btee\b",
    r"\bmv\b",
    r"\bcp\b",
    r"\bdd\b[^\n;|&]*\bof=",
    *SCRIPT_WRITE_MARKERS,
]
WRITE_MARKERS = [
    *SHELL_FILE_WRITE_MARKERS,
    r"\brm\b",
    r"\bchmod\b",
    r"\btruncate\b",
    r"\bln\b",
    r"\bgit\s+(checkout|restore|apply|am|stash|mv)\b",
]
DEVNULL_REDIRECT = re.compile(r"[0-9]*>>?\s*/dev/null(?:\s+[0-9]*>&[0-9]+)?")
HEREDOC_BLOCK = re.compile(r"(<<-?\s*(['\"]?)([A-Za-z_]\w*)\2[^\n]*)\n.*?\n[ \t]*\3(?=\n|$)", re.DOTALL)
READ_SEARCH_CMD = re.compile(r"^\s*(?:(?:env|command)\s+)?(?:\w+=\S*\s+)*(?:grep|rg|git\s+grep|echo|printf)\b")
COMMIT_MSG_ARG = re.compile(r"(\s-(?:[a-zA-Z]*m|-message)(?:=|\s+))(?:'[^']*'|\"(?:\\.|[^\"])*\")")
SHELL_WRAPPER_CMD = re.compile(
    r"^\s*(?:(?:env|command)\s+)?(?:\w+=\S*\s+)*(?:(?:/[\w./-]+/)?(?:sh|bash|zsh|dash)\b(?:\s+-[a-zA-Z]+)*\s+-[a-zA-Z]*c\s+|eval\s+)(?:'([^']*)'|\"((?:\\.|[^\"])*)\")"
)
REDIRECT_TOKEN = re.compile(r"(?<![<>&0-9])>{1,2}(?!&)")
SHELL_PATH_TOKEN = re.compile(r"(?:^|['\"`\s=:,(\[>])([^\s'\"`;|&<>()[\]]+\.[A-Za-z0-9]{1,6})")


def first_str(args: dict[str, object], keys: tuple[str, ...]) -> str | None:
    for key in keys:
        value = args.get(key)
        if isinstance(value, str):
            return value
    return None


def extract_paren_expr(text: str, start: int) -> int:
    depth = 1
    j = start
    quote: str | None = None
    length = len(text)
    while j < length and depth > 0:
        c = text[j]
        if quote:
            if c == "\\" and quote == '"' and j + 1 < length:
                j += 2
                continue
            if c == quote:
                quote = None
            j += 1
            continue
        if c in ("'", '"'):
            quote = c
        elif c == "\\" and j + 1 < length:
            j += 2
            continue
        elif c == "(":
            depth += 1
        elif c == ")":
            depth -= 1
        j += 1
    return j


def split_shell_segments(command: str) -> list[str]:
    cleaned = HEREDOC_BLOCK.sub(r"\1", command)
    segments: list[str] = []
    extra_segments: list[str] = []
    current: list[str] = []
    quote: str | None = None
    i = 0
    length = len(cleaned)
    while i < length:
        ch = cleaned[i]
        if quote:
            if quote == '"' and cleaned.startswith("$(", i):
                end = extract_paren_expr(cleaned, i + 2)
                inner = cleaned[i + 2 : end - 1 if end > i + 2 and cleaned[end - 1] == ")" else end]
                extra_segments.extend(split_shell_segments(inner))
                current.append(cleaned[i:end])
                i = end
                continue
            if quote == '"' and ch == "`":
                j = i + 1
                while j < length and cleaned[j] != "`":
                    j += 2 if cleaned[j] == "\\" and j + 1 < length else 1
                extra_segments.extend(split_shell_segments(cleaned[i + 1 : j]))
                end = min(j + 1, length)
                current.append(cleaned[i:end])
                i = end
                continue
            current.append(ch)
            if ch == "\\" and quote == '"' and i + 1 < length:
                i += 1
                current.append(cleaned[i])
            elif ch == quote:
                quote = None
            i += 1
            continue
        if ch in ("'", '"'):
            quote = ch
            current.append(ch)
        elif ch == "\\" and i + 1 < length:
            current.append(ch)
            i += 1
            current.append(cleaned[i])
        elif ch in ("\n", ";"):
            segments.append("".join(current))
            current.clear()
        elif cleaned.startswith(("&&", "||", "$("), i):
            segments.append("".join(current))
            current.clear()
            i += 1
        elif ch in ("|", "`"):
            segments.append("".join(current))
            current.clear()
        else:
            current.append(ch)
        i += 1
    if current:
        segments.append("".join(current))
    segments.extend(extra_segments)
    expanded: list[str] = []
    for seg in [s for s in segments if s.strip()]:
        expanded.append(seg)
        if not READ_SEARCH_CMD.match(seg) and (wrapper := SHELL_WRAPPER_CMD.match(seg)):
            inner = wrapper.group(1) if wrapper.group(1) is not None else wrapper.group(2)
            if inner:
                expanded.extend(split_shell_segments(inner))
    return expanded


def extract_shell_write_targets(command: str) -> list[str]:
    targets: list[str] = []
    for segment in split_shell_segments(command):
        no_msg = COMMIT_MSG_ARG.sub("", DEVNULL_REDIRECT.sub("", segment))
        if READ_SEARCH_CMD.match(segment) and not REDIRECT_TOKEN.search(no_msg):
            continue
        if any(re.search(marker, no_msg) for marker in SHELL_FILE_WRITE_MARKERS):
            targets.extend(m.group(1) for m in SHELL_PATH_TOKEN.finditer(no_msg))
    for match in HEREDOC_BLOCK.finditer(command):
        block = match.group(0)
        if any(re.search(marker, block) for marker in SCRIPT_WRITE_MARKERS):
            targets.extend(m.group(1) for m in SHELL_PATH_TOKEN.finditer(block))
    return list(dict.fromkeys(targets))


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
