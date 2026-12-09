#!/usr/bin/env python3
from __future__ import annotations

import argparse
import json
import re
import sys
import time
from pathlib import Path

CODE_SUFFIXES = {
    ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".vue", ".svelte", ".astro",
    ".py", ".ipynb", ".go", ".rs", ".java", ".kt", ".kts", ".scala", ".php", ".cs", ".fs",
    ".dart", ".rb", ".swift", ".m", ".c", ".h", ".cc", ".cpp", ".hpp", ".ex", ".exs",
    ".sql", ".sh", ".bash", ".zsh", ".css", ".scss", ".sass", ".less", ".html",
}
READ_TOOLS = {
    "read", "read_file", "view_file", "view_file_outline", "view_code_item",
    "glob", "grep", "find_by_name", "grep_search", "list_dir", "ls",
}
PATH_KEYS = ("file_path", "notebook_path", "Path", "TargetFile", "AbsolutePath", "path", "file", "target_file")
PATCH_KEYS = ("patch", "input")
PATCH_PATH = re.compile(r"^(?:\*\*\* (?:(?:Update|Add|Delete) File|Move to): |\+\+\+ (?:[ab]/)?)(.+)$", re.MULTILINE)
LOG_HEADING = re.compile(r"inspection\s+log", re.IGNORECASE)
FILE_REFERENCE = re.compile(r"[\w.-]+/[\w./-]*\.\w{1,6}\b|`[\w./-]+\.\w{1,6}`")
MARKER_CACHE = Path.home() / ".cache" / "agentic-inspection-log"
MARKER_TTL_SECONDS = 7 * 24 * 3600
REASON = (
    "Inspection log first (owner rule 1, hard rule 2): before the first code edit of this session, "
    "write the Primary Source Inspection Log in chat, naming the standard or spec sections you read "
    "and the existing pattern file you follow (with its path). Then retry this edit. "
    "This reminder is shown once per session and after each compaction."
)


def inside_repository(path: Path) -> bool:
    return any((candidate / ".git").exists() for candidate in [path, *path.parents])


def is_boundary(entry: dict[str, object]) -> bool:
    return (entry.get("type") == "system" and entry.get("subtype") == "compact_boundary") or entry.get("type") in (
        "COMPACTION",
        "COMPACT_BOUNDARY",
    )


def assistant_texts(entry: dict[str, object]) -> list[str]:
    if entry.get("type") == "PLANNER_RESPONSE" and entry.get("source") == "MODEL":
        content = entry.get("content")
        return [content] if isinstance(content, str) else []
    if entry.get("type") == "item.completed" and isinstance(entry.get("item"), dict):
        item = entry["item"]
        if item.get("type") == "agent_message" and isinstance(item.get("text"), str):
            return [item["text"]]
        return []
    if entry.get("type") != "assistant":
        return []
    message = entry.get("message")
    if not isinstance(message, dict):
        return []
    content = message.get("content", [])
    if isinstance(content, str):
        return [content]
    if not isinstance(content, list):
        return []
    return [
        str(block.get("text", ""))
        for block in content
        if isinstance(block, dict) and block.get("type") == "text"
    ]


def scan(transcript: Path) -> tuple[bool, int]:
    texts: list[str] = []
    boundaries = 0
    for line in transcript.read_text(encoding="utf-8", errors="replace").splitlines():
        try:
            raw_entry = json.loads(line)
        except json.JSONDecodeError:
            continue
        if not isinstance(raw_entry, dict):
            continue
        entry = {str(k): v for k, v in raw_entry.items()}
        if is_boundary(entry):
            texts = []
            boundaries += 1
            continue
        texts.extend(assistant_texts(entry))
    return any(LOG_HEADING.search(text) and FILE_REFERENCE.search(text) for text in texts), boundaries


def scan_transcript(transcript_path: Path) -> tuple[bool, int]:
    logged, boundaries = scan(transcript_path)
    if logged:
        return True, boundaries
    full_path = transcript_path.with_name("transcript_full.jsonl")
    if full_path.is_file():
        full_logged, full_boundaries = scan(full_path)
        return full_logged, max(boundaries, full_boundaries)
    return False, boundaries


def prune_old_markers(directory: Path) -> None:
    if not directory.is_dir():
        return
    cutoff = time.time() - MARKER_TTL_SECONDS
    for candidate in directory.iterdir():
        try:
            if candidate.is_file() and candidate.stat().st_mtime < cutoff:
                candidate.unlink()
        except OSError:
            pass


def first_reminder(cli: str, session: str, boundaries: int) -> bool:
    cli_dir = MARKER_CACHE / cli
    prune_old_markers(cli_dir)
    marker = cli_dir / f"{re.sub(r'[^\w-]', '_', session)}-{boundaries}"
    if marker.exists():
        return False
    marker.parent.mkdir(parents=True, exist_ok=True)
    marker.touch()
    return True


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


def extract_tool_targets(payload: dict[str, object]) -> tuple[str, list[str]]:
    tool_call = payload.get("toolCall") or payload.get("tool_call")
    if isinstance(tool_call, dict):
        raw_name = tool_call.get("name")
        raw_args = tool_call.get("args") or tool_call.get("arguments")
    else:
        raw_name = payload.get("tool_name") or payload.get("tool") or payload.get("name")
        raw_args = payload.get("tool_input") or payload.get("input") or payload.get("args") or payload.get("arguments")
    name = raw_name.strip().lower().removeprefix("cortex_step_type_") if isinstance(raw_name, str) else ""
    args = parse_args_dict(raw_args)
    paths: list[str] = []
    for key in PATH_KEYS:
        value = args.get(key)
        if isinstance(value, str):
            paths.append(value)
            break
    for key in PATCH_KEYS:
        value = args.get(key)
        if isinstance(value, str):
            for match in PATCH_PATH.finditer(value):
                candidate = match.group(1).strip()
                if candidate and candidate != "/dev/null":
                    paths.append(candidate)
    return name, paths


def emit(cli: str, deny: bool) -> int:
    if not deny:
        if cli == "antigravity":
            print(json.dumps({"decision": "allow"}))
        elif cli == "cursor":
            print(json.dumps({"permission": "allow"}))
        return 0
    if cli == "claude":
        print(
            json.dumps(
                {
                    "hookSpecificOutput": {
                        "hookEventName": "PreToolUse",
                        "permissionDecision": "deny",
                        "permissionDecisionReason": REASON,
                    }
                }
            )
        )
        return 0
    if cli == "antigravity":
        print(json.dumps({"decision": "deny", "reason": REASON}))
        return 0
    if cli == "cursor":
        print(json.dumps({"permission": "deny", "user_message": REASON, "agent_message": REASON}))
        return 0
    print(REASON, file=sys.stderr)
    return 2


def main() -> int:
    parser = argparse.ArgumentParser(description="Pre-edit inspection log reminder hook.")
    parser.add_argument("--cli", choices=("claude", "antigravity", "codex", "cursor"), default="claude")
    args = parser.parse_args()
    try:
        raw_payload = json.load(sys.stdin)
    except json.JSONDecodeError:
        return emit(args.cli, False)
    payload = {str(k): v for k, v in raw_payload.items()} if isinstance(raw_payload, dict) else {}
    name, raw_paths = extract_tool_targets(payload)
    if name in READ_TOOLS or not raw_paths:
        return emit(args.cli, False)
    cwd = extract_cwd(payload)
    has_code_target = False
    for file_path in raw_paths:
        target = Path(file_path)
        if not target.is_absolute():
            target = (cwd / target).resolve()
        if target.suffix.lower() in CODE_SUFFIXES and inside_repository(target.parent):
            has_code_target = True
            break
    if not has_code_target:
        return emit(args.cli, False)
    transcript = payload.get("transcript_path") or payload.get("transcriptPath")
    session_raw = payload.get("session_id") or payload.get("conversationId") or payload.get("conversation_id")
    if isinstance(transcript, str) and Path(transcript).is_file():
        transcript_path = Path(transcript)
        logged, boundaries = scan_transcript(transcript_path)
        session = str(session_raw or transcript_path.stem)
        should_deny = not logged and first_reminder(args.cli, session, boundaries)
        return emit(args.cli, should_deny)
    if isinstance(session_raw, str) and session_raw:
        return emit(args.cli, first_reminder(args.cli, session_raw, 0))
    return emit(args.cli, False)


if __name__ == "__main__":
    sys.exit(main())
