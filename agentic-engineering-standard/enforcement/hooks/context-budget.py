#!/usr/bin/env python3
from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path

DEFAULT_MAX_BYTES = 250000
MESSAGE = (
    "Context budget notice: this session transcript is large. Finish the active milestone, "
    "commit with explicit paths, update TASK.md and docs/archive, and start a fresh session (/compact or /clear)."
)


def is_boundary(entry: dict[str, object]) -> bool:
    return (entry.get("type") == "system" and entry.get("subtype") == "compact_boundary") or entry.get("type") in (
        "COMPACTION",
        "COMPACT_BOUNDARY",
    )


def active_transcript_metrics(transcript: Path) -> tuple[int, int]:
    active_bytes = 0
    boundaries = 0
    for raw_line in transcript.read_text(encoding="utf-8", errors="replace").splitlines(True):
        try:
            entry = json.loads(raw_line)
        except json.JSONDecodeError:
            active_bytes += len(raw_line.encode("utf-8"))
            continue
        if isinstance(entry, dict) and is_boundary(entry):
            active_bytes = 0
            boundaries += 1
        else:
            active_bytes += len(raw_line.encode("utf-8"))
    return active_bytes, boundaries


def state_file_for(payload: dict[str, object]) -> Path:
    artifact_dir = payload.get("artifactDirectoryPath")
    if isinstance(artifact_dir, str) and artifact_dir:
        return Path(artifact_dir) / "scratch" / ".hook_state.json"
    return Path.home() / ".cache" / "agentic-context-budget" / "hook_state.json"


def already_warned(state_path: Path, key: str) -> bool:
    state: dict[str, object] = {}
    if state_path.is_file():
        try:
            loaded = json.loads(state_path.read_text(encoding="utf-8"))
            if isinstance(loaded, dict):
                state = loaded
        except (OSError, json.JSONDecodeError):
            state = {}
    warned = state.get("contextBudgetWarned", [])
    if isinstance(warned, list) and key in warned:
        return True
    next_warned = [str(item) for item in warned[-30:]] if isinstance(warned, list) else []
    next_warned.append(key)
    state["contextBudgetWarned"] = next_warned
    state_path.parent.mkdir(parents=True, exist_ok=True)
    state_path.write_text(json.dumps(state, indent=2) + "\n", encoding="utf-8")
    return False


def emit(inject: bool) -> int:
    steps = [{"systemMessage": {"systemMessage": MESSAGE}}] if inject else []
    print(json.dumps({"injectSteps": steps, "terminationBehavior": ""}))
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description="PreInvocation context-budget notice hook.")
    parser.add_argument("--cli", choices=("antigravity",), default="antigravity")
    parser.add_argument("--max-bytes", type=int, default=DEFAULT_MAX_BYTES)
    args = parser.parse_args()
    try:
        raw_payload = json.load(sys.stdin)
    except json.JSONDecodeError:
        return emit(False)
    payload = {str(k): v for k, v in raw_payload.items()} if isinstance(raw_payload, dict) else {}
    inv_num = payload.get("invocationNum")
    if isinstance(inv_num, int) and inv_num != 0:
        return emit(False)
    transcript_raw = payload.get("transcriptPath") or payload.get("transcript_path")
    if not isinstance(transcript_raw, str) or not Path(transcript_raw).is_file():
        return emit(False)
    active_bytes, boundaries = active_transcript_metrics(Path(transcript_raw))
    if active_bytes < args.max_bytes:
        return emit(False)
    conv_raw = str(payload.get("conversationId") or payload.get("session_id") or Path(transcript_raw).stem)
    key = f"{re.sub(r'[^\w-]', '_', conv_raw)}-{boundaries}"
    return emit(not already_warned(state_file_for(payload), key))


if __name__ == "__main__":
    sys.exit(main())
