#!/usr/bin/env python3
from __future__ import annotations

import json
import sys
from pathlib import Path


def load_json(path_str: str) -> object:
    path = Path(path_str)
    if not path.is_file():
        return None
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except Exception as exc:
        print(f"{path_str}: invalid JSON ({exc})")
        return None


def check_antigravity(agy: object) -> None:
    if not isinstance(agy, dict):
        return
    event_keys = {"PreToolUse", "PostToolUse", "SessionStart", "Stop", "PreInvocation", "PostInvocation"}
    if not agy:
        print(".agents/hooks.json: must be a non-empty JSON object keyed by hook name")
        return
    if set(agy.keys()) & event_keys:
        print(".agents/hooks.json: events must sit under a named hook key, not at root")
        return
    pre_cmds: list[str] = []
    post_cmds: list[str] = []
    pre_inv_cmds: list[str] = []
    stop_cmds: list[str] = []
    sess_cmds: list[str] = []
    for name, cfg in agy.items():
        if not isinstance(cfg, dict):
            print(f".agents/hooks.json: hook '{name}' must be a JSON object")
            return
        for ev in ("PreToolUse", "PostToolUse"):
            entries = cfg.get(ev, [])
            if not isinstance(entries, list) or any(not isinstance(i, dict) or "matcher" not in i or not isinstance(i.get("hooks"), list) for i in entries):
                print(f".agents/hooks.json: {name}.{ev} items require matcher and hooks array")
                return
            cmds = [str(h.get("command", "")) for i in entries for h in i["hooks"] if isinstance(h, dict)]
            (pre_cmds if ev == "PreToolUse" else post_cmds).extend(cmds)
        for ev in ("SessionStart", "Stop", "PreInvocation", "PostInvocation"):
            entries = cfg.get(ev, [])
            if not isinstance(entries, list) or any(not isinstance(i, dict) or "hooks" in i or not isinstance(i.get("command"), str) for i in entries):
                print(f".agents/hooks.json: {name}.{ev} requires flat handler objects without nested hooks")
                return
            if ev == "SessionStart":
                sess_cmds.extend(str(i["command"]) for i in entries)
            elif ev == "Stop":
                stop_cmds.extend(str(i["command"]) for i in entries)
            elif ev == "PreInvocation":
                pre_inv_cmds.extend(str(i["command"]) for i in entries)
    checks = [
        ("PreToolUse", "guard.py", pre_cmds),
        ("PreToolUse", "inspection-log.py", pre_cmds),
        ("PostToolUse", "post-edit-check.py", post_cmds),
        ("PreInvocation", "context-budget.py", pre_inv_cmds),
        ("Stop", "stop-check.py", stop_cmds),
        ("SessionStart", "session-check.py", sess_cmds),
    ]
    for ev, script, cmds in checks:
        if not any(script in c and "--cli=antigravity" in c for c in cmds):
            print(f".agents/hooks.json: {ev} must invoke {script} --cli=antigravity")
            return


def check_claude(claude: object) -> None:
    if claude is None:
        return
    hooks = claude.get("hooks") if isinstance(claude, dict) else None
    if not isinstance(hooks, dict):
        print(".claude/settings.json: missing hooks object")
        return
    cmds_for = lambda ev: [str(h.get("command", "")) for e in hooks.get(ev, []) if isinstance(e, dict) for h in e.get("hooks", []) if isinstance(h, dict)]
    checks = [
        ("PreToolUse", "guard.py"),
        ("PreToolUse", "inspection-log.py"),
        ("PostToolUse", "post-edit-check.py"),
        ("Stop", "stop-check.py"),
        ("SessionStart", "session-check.py"),
    ]
    for ev, script in checks:
        if not any(script in c and "--cli=claude" in c for c in cmds_for(ev)):
            print(f".claude/settings.json: hooks.{ev} must invoke {script} --cli=claude")
            return


def check_cursor(cursor: object) -> None:
    if cursor is None:
        return
    hooks = cursor.get("hooks") if isinstance(cursor, dict) and cursor.get("version") == 1 else None
    if not isinstance(hooks, dict):
        print(".cursor/hooks.json: requires version 1 and hooks object")
        return
    pre_entries = hooks.get("preToolUse", [])
    if hooks.get("beforeShellExecution") and any(
        isinstance(e, dict) and "Shell" in str(e.get("matcher", ""))
        for e in (pre_entries if isinstance(pre_entries, list) else [])
    ):
        print(".cursor/hooks.json: hooks.preToolUse must not match Shell when beforeShellExecution runs guard.py")
        return
    cmds_for = lambda ev: [str(h.get("command", "")) for h in hooks.get(ev, []) if isinstance(h, dict)]
    checks = [
        ("preToolUse", "guard.py"),
        ("preToolUse", "inspection-log.py"),
        ("postToolUse", "post-edit-check.py"),
        ("beforeShellExecution", "guard.py"),
        ("sessionStart", "session-check.py"),
    ]
    for ev, script in checks:
        if not any(script in c and "--cli=cursor" in c for c in cmds_for(ev)):
            print(f".cursor/hooks.json: hooks.{ev} must invoke {script} --cli=cursor")
            return


def main() -> int:
    check_antigravity(load_json(".agents/hooks.json"))
    check_claude(load_json(".claude/settings.json"))
    check_cursor(load_json(".cursor/hooks.json"))
    return 0


if __name__ == "__main__":
    sys.exit(main())
