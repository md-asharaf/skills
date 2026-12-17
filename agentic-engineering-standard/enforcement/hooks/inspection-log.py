#!/usr/bin/env python3
from __future__ import annotations

import json
import re
import sys
import time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from hook_utils import (
    COMMAND_KEYS,
    READ_TOOLS,
    TOOL_ACTIONS,
    extract_cwd,
    extract_shell_write_targets,
    extract_tool_call,
    extract_tool_targets,
    first_str,
    parse_cli_and_payload,
)

CODE_SUFFIXES = {
    ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".vue", ".svelte", ".astro",
    ".py", ".ipynb", ".go", ".rs", ".java", ".kt", ".kts", ".scala", ".php", ".cs", ".fs",
    ".dart", ".rb", ".swift", ".m", ".c", ".h", ".cc", ".cpp", ".hpp", ".ex", ".exs",
    ".sql", ".sh", ".bash", ".zsh", ".css", ".scss", ".sass", ".less", ".html",
}
LOG_HEADING = re.compile(r"inspection\s+log", re.IGNORECASE)
FILE_REFERENCE = re.compile(r"[\w.-]+/[\w./-]*\.\w{1,6}\b|`[\w./-]+\.\w{1,6}`")
MARKER_CACHE = Path.home() / ".cache" / "agentic-inspection-log"
MARKER_TTL_SECONDS = 7 * 24 * 3600
BACKEND_HINT = re.compile(r"(^|/)(api|backend|server|controllers?|services?|repositor(y|ies)|migrations?|jobs?|adapters?|ports?|models?|schemas?)(/|$)|\.sql$", re.IGNORECASE)
FRONTEND_HINT = re.compile(r"(^|/)(web|frontend|ui|components?|pages?|app|screens?|widgets?|styles?)(/|$)|\.(tsx|jsx|vue|svelte|astro|css|scss|sass|less)$", re.IGNORECASE)
REASON = (
    "Inspection log first (owner rule 1, hard rule 2): before the first code edit of this session, "
    "write the Primary Source Inspection Log in chat, naming the standard or spec sections you read "
    "and the existing pattern file you follow (with its path). Then retry this edit. "
    "This reminder is shown once per session and after each compaction."
)


def target_areas(targets: list[str]) -> list[str]:
    areas: list[str] = []
    normalized = [path.replace("\\", "/") for path in targets]
    if any(BACKEND_HINT.search(path) for path in normalized):
        areas.append("backend")
    if any(FRONTEND_HINT.search(path) for path in normalized):
        areas.append("frontend")
    return areas or ["general"]


def build_reason(targets: list[str]) -> str:
    standards: list[str] = []
    areas = target_areas(targets)
    if "backend" in areas:
        standards.append(".skills/backend-engineering-standard/SKILL.md")
    if "frontend" in areas:
        standards.append(".skills/frontend-engineering-standard/SKILL.md")
    if not standards:
        return REASON
    return f"{REASON} Area standard(s) to check for this target: {', '.join(standards)}."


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


def has_area_log(texts: list[str], area: str) -> bool:
    for text in texts:
        if not (LOG_HEADING.search(text) and FILE_REFERENCE.search(text)):
            continue
        if area == "general":
            return True
        if area == "backend" and ("backend-engineering-standard" in text or BACKEND_HINT.search(text)):
            return True
        if area == "frontend" and ("frontend-engineering-standard" in text or FRONTEND_HINT.search(text)):
            return True
    return False


def scan(transcript: Path, areas: list[str]) -> tuple[bool, int]:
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
    return all(has_area_log(texts, area) for area in areas), boundaries


def scan_transcript(transcript_path: Path, areas: list[str]) -> tuple[bool, int]:
    logged, boundaries = scan(transcript_path, areas)
    if logged:
        return True, boundaries
    full_path = transcript_path.with_name("transcript_full.jsonl")
    if full_path.is_file():
        full_logged, full_boundaries = scan(full_path, areas)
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


def first_reminder(cli: str, session: str, boundaries: int, area_key: str) -> bool:
    cli_dir = MARKER_CACHE / cli
    prune_old_markers(cli_dir)
    marker = cli_dir / f"{re.sub(r'[^\w-]', '_', session)}-{boundaries}-{area_key}"
    if marker.exists():
        return False
    marker.parent.mkdir(parents=True, exist_ok=True)
    marker.touch()
    return True


def emit(cli: str, deny: bool, reason: str = REASON) -> int:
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
                        "permissionDecisionReason": reason,
                    }
                }
            )
        )
        return 0
    if cli == "antigravity":
        print(json.dumps({"decision": "deny", "reason": reason}))
        return 0
    if cli == "cursor":
        print(json.dumps({"permission": "deny", "user_message": reason, "agent_message": reason}))
        return 0
    print(reason, file=sys.stderr)
    return 2


def resolve_code_targets(payload: dict[str, object], cwd: Path) -> list[str]:
    name, args = extract_tool_call(payload, COMMAND_KEYS)
    action = TOOL_ACTIONS.get(name, "")
    if action == "read" or name in READ_TOOLS:
        return []
    command = first_str(args, COMMAND_KEYS)
    if action == "shell" or (not action and command is not None):
        raw_paths = extract_shell_write_targets(command or "")
    else:
        _, raw_paths = extract_tool_targets(payload)
    code_paths: list[str] = []
    for file_path in raw_paths:
        target = Path(file_path)
        if not target.is_absolute():
            target = (cwd / target).resolve()
        if target.suffix.lower() in CODE_SUFFIXES and inside_repository(target.parent):
            code_paths.append(file_path)
    return code_paths


def main() -> int:
    cli, payload = parse_cli_and_payload("Pre-edit inspection log reminder hook.")
    cwd = extract_cwd(payload)
    code_targets = resolve_code_targets(payload, cwd)
    if not code_targets:
        return emit(cli, False)
    areas = target_areas(code_targets)
    area_key = "_".join(areas)
    reason = build_reason(code_targets)
    transcript = payload.get("transcript_path") or payload.get("transcriptPath")
    session_raw = payload.get("session_id") or payload.get("conversationId") or payload.get("conversation_id")
    if isinstance(transcript, str) and Path(transcript).is_file():
        transcript_path = Path(transcript)
        logged, boundaries = scan_transcript(transcript_path, areas)
        session = str(session_raw or transcript_path.stem)
        should_deny = not logged and first_reminder(cli, session, boundaries, area_key)
        return emit(cli, should_deny, reason)
    if isinstance(session_raw, str) and session_raw:
        return emit(cli, first_reminder(cli, session_raw, 0, area_key), reason)
    return emit(cli, False)


if __name__ == "__main__":
    sys.exit(main())
