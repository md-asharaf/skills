#!/usr/bin/env python3
from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path

PROTECTED_PATHS = [
    r"/etc/claude-code",
    r"/Library/Application Support/ClaudeCode",
    r"managed-settings\.json",
    r"agentic-engineering-standard/enforcement/",
    r"HARD-RULES\.md",
    r"(^|/)\.agents/",
    r"(^|/)\.claude/",
    r"(^|/)\.codex/",
    r"(^|/)\.cursor/",
    r"(^|/)(AGENTS|CLAUDE|GEMINI)\.md$",
    r"(^|/)\.cursorrules$|(^|/)\.windsurfrules$",
    r"(^|/)\.husky/",
    r"(^|/)\.git/hooks/",
    r"(^|/)\.pre-commit-config\.ya?ml",
    r"(^|/)lefthook\.ya?ml",
    r"(^|/)\.github/",
    r"(^|/)\.gitlab-ci\.ya?ml",
    r"(^|/)\.circleci/",
    r"(^|/)Jenkinsfile",
    r"(^|/)azure-pipelines\.ya?ml",
    r"(^|/)bitbucket-pipelines\.ya?ml",
    r"(^|/)scripts/(verify|checks|gates)",
    r"(^|/)eslint\.config\.|(^|/)\.eslintrc",
    r"(^|/)(vitest|jest|playwright)\.config\.|(^|/)pytest\.ini$",
    r"(^|/)biome\.jsonc?",
    r"(^|/)\.?stylelintrc|(^|/)stylelint\.config\.",
    r"(^|/)\.?cspell\.json|(^|/)cspell\.config\.",
    r"(^|/)\.gitleaksignore|(^|/)\.?gitleaks\.toml",
    r"(^|/)tsconfig[\w.-]*\.json",
    r"(^|/)\.dependency-cruiser",
    r"(^|/)(\.)?ruff\.toml|(^|/)mypy\.ini|(^|/)pyrightconfig\.json|(^|/)\.importlinter|(^|/)setup\.cfg",
    r"(^|/)\.golangci\.ya?ml",
    r"(^|/)clippy\.toml|(^|/)deny\.toml|(^|/)rustfmt\.toml",
    r"(^|/)phpstan\.neon|(^|/)psalm\.xml|(^|/)deptrac\.ya?ml",
    r"(^|/)analysis_options\.yaml",
    r"(^|/)Directory\.Build\.props|(^|/)\.editorconfig",
    r"(^|/)(package\.json|pyproject\.toml|requirements[\w.-]*\.txt|go\.mod|Cargo\.toml|composer\.json|pubspec\.yaml|Gemfile|pom\.xml|build\.gradle(\.kts)?|[\w.-]+\.csproj)$",
]

PROTECTED_PATHS = [
    re.sub(r"(?<!\\)\$", lambda _: r"(?=$|[\s'\";|&)])", pattern.replace("(^|/)", r"(^|[\s/'\"=:])"))
    for pattern in PROTECTED_PATHS
]

PROJECT_PROTECTED_FILES = (".agents/protected-paths.txt", ".claude/protected-paths.txt")

TOOL_ACTIONS = {
    "bash": "shell",
    "run_command": "shell",
    "shell": "shell",
    "shell_exec": "shell",
    "execute_command": "shell",
    "terminal": "shell",
    "local_shell": "shell",
    "command": "shell",
    "edit": "write",
    "write": "write",
    "multiedit": "write",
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
    "create_file": "write",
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
PATH_KEYS = ("file_path", "notebook_path", "Path", "TargetFile", "AbsolutePath", "path", "file", "target_file")
PATCH_KEYS = ("patch", "input")
PATCH_PATH = re.compile(r"^(?:\*\*\* (?:(?:Update|Add|Delete) File|Move to): |\+\+\+ (?:[ab]/)?)(.+)$", re.MULTILINE)

WRITE_MARKERS = [
    r"\b(?:sed|perl|ruby|python[23]?)\b[^|;&\n]*\s-i(?:\S*)?(?:\s|$)|--in-place",
    r"(?<![<>&0-9])>{1,2}(?!&)",
    r"\btee\b",
    r"\bmv\b",
    r"\bcp\b",
    r"\brm\b",
    r"\bchmod\b",
    r"\btruncate\b",
    r"\bln\b",
    r"\bgit\s+(checkout|restore|apply|am|stash)\b",
    r"open\([^)]*['\"][wa]",
    r"write_text|write_bytes|writeFile|\.write\(",
]

GIT_COMMAND = re.compile(
    r"^\s*(?:(?:env|command)\s+)?(?:\w+=\S*\s+)*(?:(?:/[\w./-]+/)?git)(?:\s+(?:-[Cc]\s+(?:\"[^\"]*\"|'[^']*'|\S+)|-[pP]|--[a-zA-Z0-9-]+(?:=(?:\"[^\"]*\"|'[^']*'|\S+))?))*\s+(?P<rest>.*)$"
)

GIT_DENY = [
    (r"^push\b", "Pushing is done by the user after reviewing the diff. Ask the user to run `! git push`."),
    (r"^commit\b.*\s-[a-zA-Z]*n[a-zA-Z]*(\s|$)", "`git commit -n` skips hooks; hooks are never bypassed."),
    (r"^commit\b.*\s--no-verify(\s|$)", "Hooks are never bypassed."),
    (r"^filter-(branch|repo)\b", "Rewriting history needs the user."),
    (r"^config\b.*\bcore\.hooksPath\b", "Hooks are never redirected."),
]

GIT_ASK = [
    (r"^reset\b.*--hard", "Discards work."),
    (r"^rebase\b", "Rewrites history."),
    (r"^clean\b.*\s-[a-zA-Z]*f", "Deletes untracked files."),
    (r"^checkout\b\s+(--\s|\.\s*$)", "Discards changes."),
    (r"^restore\b(?![^#\n]*--staged\b)|^restore\b.*(?:--worktree|-W\b)", "Discards changes."),
    (r"^branch\b.*\s-D\b", "Deletes a branch."),
]

MIGRATIONS = (
    r"drizzle-kit\s+(migrate|push|drop)"
    r"|\bdb:(migrate|push|rollback|reset|drop|seed)"
    r"|prisma\s+(migrate\s+(deploy|dev|reset|resolve)|db\s+(push|execute))"
    r"|alembic\s+(upgrade|downgrade|stamp)"
    r"|manage\.py\s+(migrate|flush|sqlflush)"
    r"|\brake\s+db:|\brails\s+db:"
    r"|\bgoose\b.*\b(up|down|redo|reset)\b"
    r"|\bflyway\b.*\b(migrate|clean|undo|repair)\b"
    r"|\bliquibase\b.*\b(update|rollback|drop-all)\b"
    r"|sqlx\s+(migrate\s+(run|revert)|database\s+(drop|reset))"
    r"|diesel\s+(migration\s+(run|revert|redo)|database\s+reset)"
    r"|artisan\s+(migrate|db:wipe)"
    r"|knex\s+migrate:|sequelize(-cli)?\s+db:|typeorm\s+(migration:(run|revert)|schema:(drop|sync))"
    r"|dotnet\s+ef\s+database\s+(update|drop)"
    r"|mix\s+ecto\.(migrate|rollback|drop|reset)"
)

DENY = [
    (r"(?:^|\s)--no-verify(?:\s|$)", "Hooks are never bypassed."),
    (r"(^|\s)HUSKY=0\b|\bHUSKY_SKIP|\bPRE_COMMIT_ALLOW_NO_CONFIG|\bLEFTHOOK=0\b|\bSKIP=\S+.*\b(git\s+commit|pre-commit|lefthook|husky)\b", "Hooks are never bypassed."),
    (MIGRATIONS, "Migrations and schema changes against a database are applied by the user."),
    (r"(?:^|\s)--dangerously-skip-permissions(?:\s|$)", "Permission checks are never bypassed."),
]

ASK = [
    (r"\brm\s+-[a-zA-Z]*r[a-zA-Z]*f|\brm\s+-[a-zA-Z]*f[a-zA-Z]*r", "Deletes files recursively."),
    (r"(?:^|\s)(psql|pg_restore|dropdb|mysql|mongosh|mongo|redis-cli|sqlcmd|sqlite3(?!\s+:memory:))\b", "Runs commands against a database."),
    (
        r"(?:^|\s)("
        r"(?:npm|pnpm|yarn|bun)\s+(?:add|install|i)\s+(?:-[A-Za-z]+\s+)*[^-\s]"
        r"|(?:pnpm|npm)\s+(?:--filter\s+\S+\s+)*(?:add|install)\s+(?:-[A-Za-z]+\s+)*[^-\s]"
        r"|pip3?\s+install\s+(?!-r\b|-e\s+\.)(?:-[A-Za-z]+\s+)*[^-\s]|uv\s+(?:add|pip\s+install\s+(?!-r\b|-e\s+\.)[^-\s])|poetry\s+add|pipenv\s+install\s+[^-\s]"
        r"|go\s+get\s|cargo\s+(?:add|install)\s|composer\s+require\s|bundle\s+add\s|gem\s+install\s"
        r"|dotnet\s+add\s.*package|flutter\s+pub\s+add|dart\s+pub\s+add"
        r")",
        "Adds a dependency; new dependencies need the user's approval.",
    ),
]

DEVNULL_REDIRECT = re.compile(r"[0-9]*>>?\s*/dev/null(?:\s+[0-9]*>&[0-9]+)?")
HEREDOC_BLOCK = re.compile(r"(<<-?\s*(['\"]?)([A-Za-z_]\w*)\2[^\n]*)\n.*?\n[ \t]*\3(?=\n|$)", re.DOTALL)
READ_SEARCH_CMD = re.compile(r"^\s*(?:(?:env|command)\s+)?(?:\w+=\S*\s+)*(?:grep|rg|git\s+grep|echo|printf)\b")
COMMIT_MSG_ARG = re.compile(r"(\s-(?:[a-zA-Z]*m|-message)(?:=|\s+))(?:'[^']*'|\"(?:\\.|[^\"])*\")")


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
            i += 1
            continue
        if ch == "\\" and i + 1 < length:
            current.append(ch)
            i += 1
            current.append(cleaned[i])
            i += 1
            continue
        if ch in ("\n", ";"):
            segments.append("".join(current))
            current.clear()
            i += 1
            continue
        if cleaned.startswith(("&&", "||", "$("), i):
            segments.append("".join(current))
            current.clear()
            i += 2
            continue
        if ch in ("|", "`"):
            segments.append("".join(current))
            current.clear()
            i += 1
            continue
        current.append(ch)
        i += 1
    if current:
        segments.append("".join(current))
    segments.extend(extra_segments)
    return [seg for seg in segments if seg.strip()]


def project_paths(cwd: str | None) -> list[str]:
    start = Path(cwd) if cwd else Path.cwd()
    for candidate in [start, *start.parents]:
        patterns: list[str] = []
        for rel in PROJECT_PROTECTED_FILES:
            listing = candidate / rel
            if listing.is_file():
                lines = listing.read_text(encoding="utf-8", errors="ignore").splitlines()
                for line in lines:
                    stripped = line.split("#", 1)[0].strip()
                    if stripped:
                        patterns.append(re.escape(stripped))
        if patterns or (candidate / ".git").exists():
            return patterns
    return []


def git_verdict(segments: list[str], rules: list[tuple[str, str]]) -> str | None:
    for segment in segments:
        match = GIT_COMMAND.match(segment)
        if not match:
            continue
        rest = match.group("rest")
        stripped_rest = COMMIT_MSG_ARG.sub("", rest)
        for pattern, reason in rules:
            if re.search(pattern, stripped_rest):
                return reason
    return None


def decide(command: str, protected: list[str]) -> tuple[str, str] | None:
    segments = split_shell_segments(command)
    reason = git_verdict(segments, GIT_DENY)
    if reason:
        return "deny", reason
    for segment in segments:
        if READ_SEARCH_CMD.match(segment):
            continue
        inspectable = COMMIT_MSG_ARG.sub("", segment)
        for pattern, reason in DENY:
            if re.search(pattern, inspectable):
                return "deny", reason
    for segment in segments:
        no_msg = COMMIT_MSG_ARG.sub("", DEVNULL_REDIRECT.sub("", segment))
        if any(re.search(path, no_msg) for path in protected) and any(
            re.search(marker, no_msg) for marker in WRITE_MARKERS
        ):
            return "ask", "This command may change a gate, hook, lint, CI, dependency or permission file. Only the user approves such changes."
    reason = git_verdict(segments, GIT_ASK)
    if reason:
        return "ask", reason
    for segment in segments:
        if READ_SEARCH_CMD.match(segment):
            continue
        no_msg = COMMIT_MSG_ARG.sub("", segment)
        for pattern, reason in ASK:
            if re.search(pattern, no_msg):
                return "ask", reason
    return None


def decide_file(file_path: str, protected: list[str]) -> tuple[str, str] | None:
    if any(re.search(path, file_path) for path in protected):
        return "ask", "This file is a gate, hook, lint, CI, dependency or permission file. Only the user approves changes to it."
    return None


def extract_cwd(payload: dict[str, object]) -> str | None:
    cwd = payload.get("cwd")
    if isinstance(cwd, str) and cwd:
        return cwd
    for key in ("workspacePaths", "workspace_roots"):
        workspaces = payload.get(key)
        if isinstance(workspaces, list):
            for item in workspaces:
                if isinstance(item, str) and item:
                    return item
    return None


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


def extract_tool(payload: dict[str, object]) -> tuple[str, dict[str, object]]:
    tool_call = payload.get("toolCall") or payload.get("tool_call")
    if isinstance(tool_call, dict):
        raw_name = tool_call.get("name")
        raw_args = tool_call.get("args") or tool_call.get("arguments")
    else:
        raw_name = payload.get("tool_name") or payload.get("tool") or payload.get("name")
        raw_args = payload.get("tool_input") or payload.get("input") or payload.get("args") or payload.get("arguments")
        if raw_name is None and payload.get("hook_event_name") == "beforeShellExecution":
            raw_name = "shell"
        if raw_args is None and any(k in payload for k in (*COMMAND_KEYS, *PATH_KEYS)):
            raw_args = payload
    name = raw_name.strip().lower().removeprefix("cortex_step_type_") if isinstance(raw_name, str) else ""
    return name, parse_args_dict(raw_args)


def first_str(args: dict[str, object], keys: tuple[str, ...]) -> str | None:
    for key in keys:
        value = args.get(key)
        if isinstance(value, str):
            return value
    return None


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


def evaluate_tool(payload: dict[str, object], protected: list[str]) -> tuple[str, str] | None:
    name, args = extract_tool(payload)
    action = TOOL_ACTIONS.get(name, "")
    if action == "read":
        return None
    command = first_str(args, COMMAND_KEYS)
    if action == "shell" or (not name and command is not None):
        return decide(command, protected) if command is not None else None
    if action == "write" or not name:
        paths: list[str] = []
        single = first_str(args, PATH_KEYS)
        if single is not None:
            paths.append(single)
        paths.extend(extract_patch_paths(args))
        for path in paths:
            verdict = decide_file(path, protected)
            if verdict is not None:
                return verdict
        return None
    return None


def emit(cli: str, verdict: tuple[str, str] | None) -> int:
    if verdict is None:
        if cli == "antigravity":
            print(json.dumps({"decision": "allow"}))
        elif cli == "cursor":
            print(json.dumps({"permission": "allow"}))
        return 0
    decision, reason = verdict
    if cli == "claude":
        print(
            json.dumps(
                {
                    "hookSpecificOutput": {
                        "hookEventName": "PreToolUse",
                        "permissionDecision": decision,
                        "permissionDecisionReason": f"Guard: {reason}",
                    }
                }
            )
        )
        return 0
    if cli == "antigravity":
        print(json.dumps({"decision": decision, "reason": f"Guard: {reason}"}))
        return 0
    if cli == "cursor":
        message = f"Guard: {reason}"
        print(json.dumps({"permission": decision, "user_message": message, "agent_message": message}))
        return 0
    print(f"Guard ({decision}): {reason}", file=sys.stderr)
    return 2


def main() -> int:
    parser = argparse.ArgumentParser(description="Guard pre-tool hook.")
    parser.add_argument("--cli", choices=("claude", "antigravity", "codex", "cursor"), default="claude")
    args = parser.parse_args()
    try:
        raw_payload = json.load(sys.stdin)
    except json.JSONDecodeError:
        return emit(args.cli, None)
    payload = {str(k): v for k, v in raw_payload.items()} if isinstance(raw_payload, dict) else {}
    protected = PROTECTED_PATHS + project_paths(extract_cwd(payload))
    return emit(args.cli, evaluate_tool(payload, protected))


if __name__ == "__main__":
    sys.exit(main())
