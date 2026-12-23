#!/usr/bin/env python3
from __future__ import annotations

import contextlib
import json
import os
import posixpath
import re
import signal
import sys
import time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from hook_utils import (
    COMMAND_KEYS,
    COMMIT_MSG_ARG,
    DEVNULL_REDIRECT,
    HEREDOC_BLOCK,
    PATH_KEYS,
    READ_SEARCH_CMD,
    SCRIPT_INTERPRETER,
    SCRIPT_WRITE_MARKERS,
    TOOL_ACTIONS,
    WRITE_MARKERS,
    extract_cwd,
    extract_patch_paths,
    extract_tool_call,
    first_str,
    heredoc_bodies,
    parse_cli_and_payload,
    shell_words,
    shell_write_operands,
    split_shell_segments,
    strip_command_prefix,
)

SWITCH = Path("/Library/Application Support/ClaudeCode" if sys.platform == "darwin" else "/etc/claude-code") / "guard.off"
TIME_BUDGET = 5.0
LOG_LIMIT = 1_000_000

PROTECTED_PATHS = [
    r"/etc/claude-code",
    r"/Library/Application Support/ClaudeCode",
    r"managed-settings\.json",
    r"agentic-engineering-standard/(?:enforcement|scripts|rules|agents)/",
    r"HARD-RULES\.md",
    r"(^|/)agent-setup\.json$",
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
    r"(^|/)\.?semgrep\.ya?ml",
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

GIT_COMMAND = re.compile(
    r"^\s*(?:(?:env|command)\s+)?(?:\w+=\S*\s+)*(?:(?:/[\w./-]+/)?git)(?:\s+(?:-[Cc]\s+(?:\"[^\"]*\"|'[^']*'|\S+)|-[pP]|--[a-zA-Z0-9-]+(?:=(?:\"[^\"]*\"|'[^']*'|\S+))?))*\s+(?P<rest>.*)$"
)

GIT_DENY = [
    (r"^push\b", "Pushing is done by the user after reviewing the diff. Ask the user to run `! git push`."),
    (r"^commit\b.*\s-[a-zA-Z]*n[a-zA-Z]*(\s|$)", "`git commit -n` skips hooks; hooks are never bypassed."),
    (r"^commit\b.*\s--no-verify(\s|$)", "Hooks are never bypassed."),
    (r"^filter-(branch|repo)\b", "Rewriting history needs the user."),
    (r"(?i)^config\b.*\bcore\.hooksPath\b", "Hooks are never redirected."),
]

HOOKS_PATH_READ = re.compile(
    r"(?i)config\s+(?:--(?:local|global|system|worktree|show-origin|show-scope)\s+)*(?P<getter>(?:--get|--get-all|get)\s+)?core\.hooksPath\s*(?:2>\s*/dev/null\s*)?"
)

COMMAND_SUBSTITUTION = re.compile(r"`|[$<>]\(")
HOOKS_PATH_WITH_VALUE = re.compile(r"(?i)core\.hooksPath(?!\s*(?:2>\s*/dev/null\s*)?(?:$|[;&|\n]))")

GIT_ASK = [
    (r"^reset\b.*--hard", "Discards work."),
    (r"^rebase\b", "Rewrites history."),
    (r"^clean\b.*\s(?:-[a-zA-Z]*f|--force\b)", "Deletes untracked files."),
    (r"^checkout\b.*\s(?:--\s+\S|\.[\s)}]*$|-f\b|--force\b)", "Discards changes."),
    (r"^switch\b.*\s(?:--discard-changes|-f|--force)\b", "Discards changes."),
    (r"^stash\s+(?:drop|clear)\b", "Deletes stashed work."),
    (r"^restore\b(?![^#\n]*--staged\b)|^restore\b.*(?:--worktree|-W\b)", "Discards changes."),
    (r"^branch\b.*\s-D\b|^branch\b(?=.*\s(?:-d|--delete)\b)(?=.*\s(?:-f|--force)\b)", "Deletes a branch."),
]

GUARD_OFF = (
    r"^(?:[^'\"]|'[^']*'|\"[^\"]*\")*(?<![^\s({!])(?:(?P<quote>['\"])[^'\"]*claude-guard(?:\.sh)?(?P=quote)|[^\s'\"]*claude-guard(?:\.sh)?)\s+['\"]?off\b"
    r"|\b(?:touch|tee|cp|mv|ln|install|truncate|dd|mkdir|rsync)\b.*\bguard\.off(?=['\"\s;)]|$)"
    r"|>\s*['\"]?[^\s'\">]*\bguard\.off(?=['\"\s;)]|$)"
)

LAYER_REMOVED = r"^(?:[^'\"]|'[^']*'|\"[^\"]*\")*(?<![^\s({!])(?:(?P<quote>['\"])[^'\"]*managed-layer\.sh(?P=quote)|[^\s'\"]*managed-layer\.sh)\s+['\"]?(?:remove|rollback)\b"
LEVEL_CHOSEN = r"^(?:[^'\"]|'[^']*'|\"[^\"]*\")*(?<![^\s({!])(?:(?P<quote>['\"])[^'\"]*(?:setup-project\.sh|project-level\.py)(?P=quote)|[^\s'\"]*(?:setup-project\.sh|project-level\.py))\s(?:.*\s)?['\"]?--level\b"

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
    (r"(?i)\bcore\.hooksPath\b", "Hooks are never redirected."),
    (GUARD_OFF, "Only the user turns the guard off. Ask the user to run `claude-guard off`."),
    (LAYER_REMOVED, "Only the user removes or restores the global hooks."),
    (MIGRATIONS, "Migrations and schema changes against a database are applied by the user."),
    (r"(?:^|\s)--dangerously-skip-permissions(?:\s|$)", "Permission checks are never bypassed."),
]

ASK = [
    (r"(?:^|\s)--record-known\b", "Records existing rule problems so that they are no longer reported."),
    (LEVEL_CHOSEN, "Chooses how strict this project's setup is."),
    (
        r"\brm\s+(?=(?:.*\s)?(?:-[a-zA-Z]*[rR]|--recursive\b))(?=(?:.*\s)?(?:-[a-zA-Z]*f|--force\b))"
        r"|\bfind\b.*\s(?:-delete\b|-exec(?:dir)?\s+rm\b)",
        "Deletes files recursively.",
    ),
    (r"(?:^|\s)(?:(?:ba|z|da)?sh|python[23]?|node|ruby|perl)\s+(?:/tmp/|/var/tmp/|/dev/shm/)", "Runs an uninspected script from a temporary directory."),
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

PIPE_TO_SHELL = re.compile(r"(?:\b(?:curl|wget|base64)\b[^;\n&|]*|[^;\n&|]*\|\s*base64\b[^;\n&|]*)\|\s*(?:env\s+)?(?:/[\w./-]+/)?(?:ba|z|da)?sh\b")
QUOTED_TEXT = re.compile(r"'[^']*'|\"[^\"]*\"")
SHELL_COMMENT = re.compile(r"(?<![^\s;|&()])#")
PIPELINE_SPLIT = re.compile(r"(?:&&|\|\||[;\n])")


def read_protected_patterns(listing: Path) -> list[str]:
    if not listing.is_file():
        return []
    lines = listing.read_text(encoding="utf-8", errors="ignore").splitlines()
    return [re.escape(cleaned) for line in lines if (cleaned := line.split("#", 1)[0].strip())]


def project_paths(cwd: Path | str | None) -> list[str]:
    start = Path(cwd) if cwd else Path.cwd()
    for candidate in [start, *start.parents]:
        patterns: list[str] = []
        for rel in PROJECT_PROTECTED_FILES:
            patterns.extend(read_protected_patterns(candidate / rel))
        if patterns or (candidate / ".git").exists():
            return patterns
    return []


def git_verdict(segments: list[str], rules: list[tuple[str, str]], command: str) -> str | None:
    for segment in segments:
        match = GIT_COMMAND.match(strip_command_prefix(segment))
        if not match:
            continue
        rest = match.group("rest")
        if reads_hooks_path(segment, command):
            continue
        stripped_rest = COMMIT_MSG_ARG.sub("", rest)
        for pattern, reason in rules:
            if re.search(pattern, stripped_rest):
                return reason
    return None


def reads_hooks_path(segment: str, command: str) -> bool:
    match = GIT_COMMAND.match(strip_command_prefix(segment))
    read = HOOKS_PATH_READ.fullmatch(match.group("rest")) if match else None
    if read is None or re.search(r"\bxargs\b", command):
        return False
    return read.group("getter") is not None or not (HOOKS_PATH_WITH_VALUE.search(command) or COMMAND_SUBSTITUTION.search(command))


def matches_protected(text: str, protected: list[str]) -> bool:
    return any(re.search(path, text) for path in protected)


def resolve_operand(directory: str, operand: str) -> str:
    joined = posixpath.normpath(posixpath.join(directory, operand))
    return re.sub(r"^.*\.claude/worktrees/[^/]+(?:/|$)", "", joined)


def writes_protected(segment: str, directory: str, protected: list[str]) -> bool:
    text = COMMIT_MSG_ARG.sub("", DEVNULL_REDIRECT.sub("", segment))
    if not any(re.search(marker, text) for marker in WRITE_MARKERS):
        return False
    words = shell_words(text)
    is_copy = bool(words) and Path(words[0]).name == "cp"
    if not is_copy and matches_protected(text, protected):
        return True
    for operand in shell_write_operands(text):
        located = operand if operand.startswith(("/", "~", "$")) else resolve_operand(directory, operand)
        if matches_protected(operand, protected) or matches_protected(located, protected):
            return True
    return False


def script_writes_protected(command: str, protected: list[str]) -> bool:
    return any(
        matches_protected(body, protected) and any(re.search(marker, body) for marker in SCRIPT_WRITE_MARKERS)
        for body in heredoc_bodies(command, SCRIPT_INTERPRETER)
    )


def changes_protected_file(command: str, segments: list[str], protected: list[str], cwd: str) -> bool:
    directory = cwd
    for segment in segments:
        words = shell_words(segment)
        if len(words) > 1 and words[0] in ("cd", "pushd"):
            directory = posixpath.normpath(posixpath.join(directory, words[-1]))
        elif writes_protected(segment, directory, protected):
            return True
    return script_writes_protected(command, protected)


def join_continued_lines(command: str) -> str:
    joined: list[str] = []
    pending = ""
    for line in command.split("\n"):
        text = pending + line
        continued = (len(line) - len(line.rstrip("\\"))) % 2 == 1
        if continued:
            text = text[:-1]
        if continued and not SHELL_COMMENT.search(QUOTED_TEXT.sub("x", text)):
            pending = text
            continue
        joined.append(text)
        pending = ""
    return "\n".join([*joined, pending] if pending else joined)


def decide(command: str, protected: list[str], cwd: str = "") -> tuple[str, str] | None:
    command = join_continued_lines(command)
    segments = split_shell_segments(command)
    reason = git_verdict(segments, GIT_DENY, command)
    if reason:
        return "deny", reason
    for segment in segments:
        if READ_SEARCH_CMD.match(segment) or reads_hooks_path(segment, command):
            continue
        inspectable = COMMIT_MSG_ARG.sub("", segment)
        for pattern, reason in DENY:
            if re.search(pattern, inspectable):
                return "deny", reason
    if changes_protected_file(command, segments, protected, cwd):
        return "ask", "This command may change a gate, hook, lint, CI, dependency or permission file. Only the user approves such changes."
    reason = git_verdict(segments, GIT_ASK, command)
    if reason:
        return "ask", reason
    for segment in segments:
        if READ_SEARCH_CMD.match(segment):
            continue
        no_msg = COMMIT_MSG_ARG.sub("", segment)
        for pattern, reason in ASK:
            if re.search(pattern, no_msg):
                return "ask", reason
    for pipeline in PIPELINE_SPLIT.split(HEREDOC_BLOCK.sub(r"\1", COMMIT_MSG_ARG.sub("", command))):
        if not re.match(r"^\s*(?:(?:env|command)\s+)?(?:\w+=\S*\s+)*(?:grep|rg|git\s+grep)\b", pipeline) and PIPE_TO_SHELL.search(pipeline):
            return "ask", "Pipes remote or encoded output directly to a shell."
    return None


def decide_file(file_path: str, protected: list[str]) -> tuple[str, str] | None:
    if any(re.search(path, file_path) for path in protected):
        return "ask", "This file is a gate, hook, lint, CI, dependency or permission file. Only the user approves changes to it."
    return None


def evaluate_tool(payload: dict[str, object], protected: list[str]) -> tuple[str, str] | None:
    name, args = extract_tool_call(payload, COMMAND_KEYS)
    action = TOOL_ACTIONS.get(name, "")
    if action == "read":
        return None
    command = first_str(args, COMMAND_KEYS)
    if action == "shell" or (not action and command is not None):
        if command is not None:
            verdict = decide(command, protected, str(extract_cwd(payload)))
            if verdict is not None:
                return verdict
    if action == "write" or not action:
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


def switched_off() -> bool:
    return os.environ.get("AGENT_GUARD_ALWAYS_ON") != "1" and SWITCH.is_file()


def stop_slow_check(signum: int, frame: object) -> None:
    raise TimeoutError


def judge(payload: dict[str, object]) -> tuple[str, str] | None:
    if not payload:
        return "ask", "The tool call could not be read, so it was not checked."
    previous = signal.signal(signal.SIGALRM, stop_slow_check)
    signal.setitimer(signal.ITIMER_REAL, TIME_BUDGET)
    try:
        return evaluate_tool(payload, PROTECTED_PATHS + project_paths(extract_cwd(payload)))
    except TimeoutError:
        return "ask", "The command took too long to check, so it was not checked."
    except Exception as error:
        return "ask", f"The guard failed ({type(error).__name__}), so the call was not checked."
    finally:
        signal.setitimer(signal.ITIMER_REAL, 0)
        signal.signal(signal.SIGALRM, previous)


def record_decision(cli: str, payload: dict[str, object], verdict: tuple[str, str]) -> None:
    folder = Path(os.environ.get("XDG_STATE_HOME") or Path.home() / ".local" / "state") / "agent-guard"
    log = folder / "decisions.jsonl"
    entry = {"time": int(time.time()), "cli": cli, "project": extract_cwd(payload).name, "decision": verdict[0], "reason": verdict[1]}
    with contextlib.suppress(Exception):
        folder.mkdir(parents=True, exist_ok=True)
        if log.is_file() and log.stat().st_size > LOG_LIMIT:
            log.replace(log.with_suffix(".old"))
        with log.open("a", encoding="utf-8") as stream:
            stream.write(json.dumps(entry) + "\n")


def main() -> int:
    cli, payload = parse_cli_and_payload("Guard pre-tool hook.")
    if switched_off():
        return emit(cli, None)
    verdict = judge(payload)
    if verdict is not None:
        record_decision(cli, payload, verdict)
    return emit(cli, verdict)


if __name__ == "__main__":
    sys.exit(main())
