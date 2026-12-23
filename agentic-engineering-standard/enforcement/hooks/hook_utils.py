from __future__ import annotations

import argparse
import importlib.util
import json
import os
import posixpath
import re
import shlex
import subprocess
import sys
from pathlib import Path

SKIP_DIRS = {
    "node_modules", "dist", "build", ".next", "vendor", "target", ".venv",
    "venv", "__pycache__", "coverage", ".turbo", ".git", ".skills",
}
PROJECT_SETTINGS = ("agent-setup.json", ".agents/setup.json")
LEVELS = ("full", "light", "client")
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
CODE_SUFFIXES = {
    ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".vue", ".svelte", ".astro",
    ".py", ".ipynb", ".go", ".rs", ".java", ".kt", ".kts", ".scala", ".php", ".cs", ".fs",
    ".dart", ".rb", ".swift", ".m", ".c", ".h", ".cc", ".cpp", ".hpp", ".ex", ".exs",
    ".sql", ".sh", ".bash", ".zsh", ".css", ".scss", ".sass", ".less", ".html",
}
COMMAND_KEYS = ("command", "CommandLine", "cmd", "command_line")
SCRIPT_WRITE_MARKERS = [
    r"open\([^)]*['\"][wa]",
    r"write_text|write_bytes|writeFile|\.write\(",
    r"Path\([^)]*\)\.(?:write_text|write_bytes|unlink|rmdir|rename|replace)",
    r"os\.(?:remove|unlink|rename|replace)",
    r"shutil\.(?:copy|copy2|copyfile|move|rmtree)",
]
REDIRECT_MARKER = r"(?<![<>&0-9])>{1,2}(?!&)"
SHELL_FILE_WRITE_MARKERS = [
    r"\b(?:sed|perl|ruby|python[23]?)\b[^|;&\n]*\s-i(?:\S*)?(?:\s|$)|--in-place",
    REDIRECT_MARKER,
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
REDIRECT_TOKEN = re.compile(REDIRECT_MARKER)
LEADING_CD = re.compile(
    r"\s*(?P<assignments>(?:\w+=[^\s;&|$`()<>\\'\"]+\s*(?:;|&&|\n)\s*)*)cd[ \t]+(?P<quote>['\"]?)(?P<path>[\w./~$][^\s;&|`()<>\\'\"]*)(?P=quote)[ \t]*(?:&&|;|\n)"
)
DIRECTORY_CHANGE = re.compile(r"\b(?:cd|pushd|popd)\b|\s(?:-C|--chdir)\b")
BACKGROUND = re.compile(r"(?<![&<>|])&(?![&>])")
ARGUMENT_WRITER = re.compile(r"\b(?:patch|truncate|sort|install|rsync|ln|git\s+(?:apply|checkout|restore))\b")
SHELL_VARIABLE = re.compile(r"\$(?:\{(\w+)\}|(\w+))")
REDIRECT_SCAN = re.compile(r"\"(?:\\.|[^\"\\])*\"|'[^']*'|\\.|(?<![<>&0-9])(?:&>|>)>?\s*((?:\"(?:\\.|[^\"\\])*\"|'[^']*'|\\.|[^\s;|&<>()\"'\\])+)")
REDIRECT_TARGET = re.compile(r"(?<![<>&0-9])(?:&>|>)>?\s*([^\s;|&<>()]+)")
ASSIGNMENT = r"\w+=(?:\"[^\"]*\"|'[^']*'|[^\s\"'])*\s+"
WRAPPER_VALUE_FLAGS = {
    "sudo": "ughpCrtTUDR",
    "doas": "uC",
    "env": "uC",
    "nice": "n",
    "ionice": "cnp",
    "stdbuf": "ioe",
    "timeout": "sk",
    "xargs": "InPLdaEs",
    "exec": "a",
}
WRAPPER_LONG_VALUE_FLAGS = r"--(?:user|group|signal|kill-after|max-args|max-procs|unset|chdir|adjustment)\s+\S+\s+"
WRAPPERS = "|".join(
    [rf"{name}\s+(?:-[{flags}]\s+\S+\s+|{WRAPPER_LONG_VALUE_FLAGS}|-\S+\s+)*" for name, flags in WRAPPER_VALUE_FLAGS.items()]
    + [r"(?:command|builtin|nohup|setsid)\s+(?:-\S+\s+)*"]
)
COMMAND_PREFIX = re.compile(
    rf"\s*(?:[({{!]\s*|(?:if|then|elif|else|do|while|until|time)\s+|{ASSIGNMENT}|(?:[\w./-]*/)?(?:{WRAPPERS})(?:\d[\d.]*[smhd]?\s+)?)"
)
SHELL_INTERPRETER = re.compile(r"^\s*(?:[\w./-]*/)?(?:ba|z|da|k)?sh\b")
SCRIPT_INTERPRETER = re.compile(r"^\s*(?:[\w./-]*/)?(?:python[\d.]*|node|ruby|perl|php|deno|bun)\b")
FILE_COMMANDS = {"rm", "mv", "cp", "tee", "sed", "perl", "ln", "chmod", "truncate"}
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


def strip_command_prefix(segment: str) -> str:
    while match := COMMAND_PREFIX.match(segment):
        segment = segment[match.end():]
    return segment


def heredoc_bodies(command: str, interpreter: re.Pattern[str]) -> list[str]:
    bodies: list[str] = []
    for match in HEREDOC_BLOCK.finditer(command):
        before = split_shell_segments(command[: match.start()].rsplit("\n", 1)[-1])
        after = match.group(1).split("|")[1:]
        readers = [strip_command_prefix(part) for part in [*before[-1:], *after]]
        if any(interpreter.match(reader) for reader in readers):
            body = match.group(0)[len(match.group(1)) + 1:]
            bodies.append(body.rpartition("\n")[0])
    return bodies


def is_background_operator(text: str, index: int) -> bool:
    return text[index] == "&" and text[index - 1 : index] not in ("<", ">") and text[index + 1 : index + 2] != ">"


def split_shell_segments(command: str) -> list[str]:
    cleaned = HEREDOC_BLOCK.sub(r"\1", command)
    segments: list[str] = []
    extra_segments = [part for body in heredoc_bodies(command, SHELL_INTERPRETER) for part in split_shell_segments(body)]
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
        elif ch in ("|", "`") or is_background_operator(cleaned, i):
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
        if not READ_SEARCH_CMD.match(seg) and (wrapper := SHELL_WRAPPER_CMD.match(strip_command_prefix(seg))):
            inner = wrapper.group(1) if wrapper.group(1) is not None else wrapper.group(2)
            if inner:
                expanded.extend(split_shell_segments(inner))
    return expanded


def shell_words(segment: str) -> list[str]:
    try:
        return shlex.split(strip_command_prefix(segment))
    except ValueError:
        return []


def copy_destinations(words: list[str]) -> list[str]:
    operands = [word for word in words[1:] if not word.startswith("-")]
    if len(operands) < 2 or any(word.startswith(("-t", "--target-directory")) for word in words):
        return operands + [word.partition("=")[2] for word in words if word.startswith("--target-directory=")]
    *sources, destination = operands
    target = Path(destination)
    names = [Path(source).name for source in sources]
    is_file = len(names) == 1 and target.suffix != "" and (target.suffix == Path(names[0]).suffix or target.name.startswith(names[0]))
    if is_file and not destination.endswith("/"):
        return [destination]
    return [destination, *(f"{destination.rstrip('/')}/{name}" for name in names)]


def shell_write_operands(segment: str) -> list[str]:
    targets = [target.strip("'\"") for target in REDIRECT_TARGET.findall(segment)]
    words = shell_words(REDIRECT_TARGET.sub("", segment))
    name = Path(words[0]).name if words else ""
    if name == "cp":
        return targets + copy_destinations(words)
    in_place = any(word.startswith(("-i", "--in-place")) for word in words)
    if name in FILE_COMMANDS and (name not in ("sed", "perl") or in_place):
        targets.extend(word for word in words[1:] if not word.startswith("-"))
    return targets


def leading_directory(command: str) -> str:
    match = LEADING_CD.match(command)
    if match is None or len(DIRECTORY_CHANGE.findall(command)) != 1 or BACKGROUND.search(command):
        return ""
    variables = dict(re.findall(r"(\w+)=([^\s;&]+)", match.group("assignments")))
    path = SHELL_VARIABLE.sub(lambda found: variables.get(found.group(1) or found.group(2), found.group(0)), match.group("path"))
    directory = os.path.expanduser(path)
    is_known = os.path.isdir(directory) if os.path.isabs(directory) else ".." not in directory
    return directory if is_known and "$" not in directory else ""


def segment_write_targets(segment: str) -> list[str]:
    markers = [marker for marker in SHELL_FILE_WRITE_MARKERS if re.search(marker, segment)]
    redirected = [re.sub(r"[\"'\\]", "", target) for target in REDIRECT_SCAN.findall(segment) if target]
    if markers == [REDIRECT_MARKER] and redirected and not ARGUMENT_WRITER.search(segment):
        return redirected
    return [match.group(1) for match in SHELL_PATH_TOKEN.finditer(segment)] if markers else []


def extract_shell_write_targets(command: str) -> list[str]:
    targets: list[str] = []
    for segment in split_shell_segments(command):
        no_msg = COMMIT_MSG_ARG.sub("", DEVNULL_REDIRECT.sub("", segment))
        if READ_SEARCH_CMD.match(segment) and not REDIRECT_TOKEN.search(no_msg):
            continue
        targets.extend(segment_write_targets(no_msg))
    for match in HEREDOC_BLOCK.finditer(command):
        block = match.group(0)
        if any(re.search(marker, block) for marker in SCRIPT_WRITE_MARKERS):
            targets.extend(m.group(1) for m in SHELL_PATH_TOKEN.finditer(block))
    directory = leading_directory(command)
    located = [target if not directory or target.startswith(("/", "~", "$")) else posixpath.join(directory, target) for target in targets]
    return list(dict.fromkeys(located))


def project_root(start: Path) -> Path | None:
    for candidate in [start, *start.parents]:
        if (candidate / ".git").exists():
            return candidate
    return None


def main_worktree(root: Path) -> Path | None:
    marker = root / ".git"
    if not marker.is_file():
        return None
    target = Path(marker.read_text(encoding="utf-8", errors="ignore").partition("gitdir:")[2].strip())
    folder = target if target.is_absolute() else root / target
    if folder.parent.name != "worktrees" or folder.parent.parent.name != ".git":
        return None
    return folder.parents[2]


def project_settings(root: Path) -> tuple[dict[str, object], str]:
    places = [root / name for name in PROJECT_SETTINGS]
    main = main_worktree(root)
    if main is not None:
        places.append(main / PROJECT_SETTINGS[1])
    path = next((place for place in places if place.is_file()), None)
    if path is None:
        return {}, ""
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return {}, f"{path.name} is not valid JSON"
    return (data, "") if isinstance(data, dict) else ({}, f"{path.name} must hold a JSON object")


def project_level(root: Path) -> str:
    level = project_settings(root)[0].get("level", "full")
    return level if isinstance(level, str) and level in LEVELS else "full"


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


def find_check_rules(hook_file: str) -> Path | None:
    env_skills = os.environ.get("SKILLS_SOURCE")
    candidates = [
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
    if not (hasattr(module, "drop_known") and hasattr(module, "should_check_memory")):
        file_args = [arg for path in rel_paths for arg in ("--file", path)]
        res = subprocess.run([sys.executable, str(checker), *file_args, str(root)], cwd=root, capture_output=True, text=True)
        return [] if res.returncode == 0 else [l for l in res.stdout.splitlines() if l.strip() and not l.startswith("check-rules:")]
    allow = module.read_allowlist(root, "scripts/checks/rules-allow.txt") + module.project_exceptions(root)
    files = module.resolve_explicit_files(root, rel_paths[:200])
    run_task, run_docs, run_agents = module.should_check_memory(root, files)
    quality_limits = (80, 4, 5, 800)
    problems = list(module.check_code(root, files, allow, staged=False, quality_limits=quality_limits))
    problems = module.drop_known(root, problems)
    if run_agents:
        problems.extend(module.check_agent_files(root, 12000, allow))
    if run_task:
        problems.extend(module.check_task(root, 40))
    if run_docs:
        problems.extend(module.check_docs(root, allow))
    return problems


def is_boundary(entry: dict[str, object]) -> bool:
    return (entry.get("type") == "system" and entry.get("subtype") == "compact_boundary") or entry.get("type") in (
        "COMPACTION",
        "COMPACT_BOUNDARY",
    )


def emit_permission(cli: str, decision: str | None, reason: str, plain_reason: str = "") -> int:
    if decision is None:
        if cli == "antigravity":
            print(json.dumps({"decision": "allow"}))
        elif cli == "cursor":
            print(json.dumps({"permission": "allow"}))
        return 0
    answers = {
        "claude": {"hookSpecificOutput": {"hookEventName": "PreToolUse", "permissionDecision": decision, "permissionDecisionReason": reason}},
        "antigravity": {"decision": decision, "reason": reason},
        "cursor": {"permission": decision, "user_message": reason, "agent_message": reason},
    }
    if cli in answers:
        print(json.dumps(answers[cli]))
        return 0
    print(plain_reason or reason, file=sys.stderr)
    return 2


def parse_cli_and_payload(description: str) -> tuple[str, dict[str, object]]:
    parser = argparse.ArgumentParser(description=description)
    parser.add_argument("--cli", choices=("claude", "antigravity", "codex", "cursor"), default="claude")
    args = parser.parse_args()
    try:
        raw_payload = json.load(sys.stdin)
    except ValueError:
        raw_payload = {}
    payload = {str(k): v for k, v in raw_payload.items()} if isinstance(raw_payload, dict) else {}
    return str(args.cli), payload
