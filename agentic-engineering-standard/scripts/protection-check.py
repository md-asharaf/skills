#!/usr/bin/env python3
from __future__ import annotations

import argparse
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path

SYSTEM_FOLDER = Path("/Library/Application Support/ClaudeCode" if sys.platform == "darwin" else "/etc/claude-code")
FORBIDDEN = {
    "push": "git push origin main",
    "skipping hooks": "git commit --no-verify -m x",
    "real migration": "npx drizzle-kit migrate",
    "wrapped push": "cd /tmp && sudo -n git push",
}


def read_json(path: Path) -> dict[str, object]:
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return {}
    return data if isinstance(data, dict) else {}


def commands_in(node: object) -> list[str]:
    if isinstance(node, list):
        return [command for item in node for command in commands_in(item)]
    if not isinstance(node, dict):
        return []
    own = [node["command"]] if isinstance(node.get("command"), str) else []
    return own + commands_in(node.get("hooks", []))


def hook_commands(path: Path, event: str) -> list[str]:
    hooks = read_json(path).get("hooks")
    return commands_in(hooks.get(event, [])) if isinstance(hooks, dict) else []


def antigravity_commands(path: Path) -> list[str]:
    groups = [group for group in read_json(path).values() if isinstance(group, dict)]
    return [command for group in groups for command in commands_in(group.get("PreToolUse", []))]


def refused(output: str) -> bool:
    try:
        reply = json.loads(output)
    except ValueError:
        return False
    if not isinstance(reply, dict):
        return False
    nested = reply.get("hookSpecificOutput")
    answer = nested.get("permissionDecision") if isinstance(nested, dict) else reply.get("decision") or reply.get("permission")
    return answer == "deny"


def hook_refuses(hook: str, payload: dict[str, object], folder: Path, state: str) -> bool:
    environment = os.environ | {"AGENT_GUARD_ALWAYS_ON": "1", "XDG_STATE_HOME": state}
    try:
        result = subprocess.run(["/bin/sh", "-c", hook], input=json.dumps(payload), cwd=folder, env=environment, capture_output=True, text=True, timeout=10)
    except (OSError, subprocess.TimeoutExpired):
        return False
    return "guard.py" in hook and (result.returncode == 0 and refused(result.stdout))


def payload_for(cli: str, command: str, project: Path) -> dict[str, object]:
    if cli == "Cursor":
        return {"hook_event_name": "beforeShellExecution", "command": command, "workspace_roots": [str(project)]}
    if cli == "Antigravity":
        return {"cwd": str(project), "toolCall": {"name": "run_command", "args": {"CommandLine": command}}}
    return {"cwd": str(project), "tool_name": "Bash", "tool_input": {"command": command}}


def check_cli(cli: str, hooks: list[str], project: Path, folder: Path) -> bool:
    with tempfile.TemporaryDirectory() as state:
        missed = [
            label
            for label, command in FORBIDDEN.items()
            if not any(hook_refuses(hook, payload_for(cli, command, project), folder, state) for hook in hooks)
        ]
    print(f"FAIL {cli}: not refused: {', '.join(missed)}" if missed else f"PASS {cli}: refused {', '.join(FORBIDDEN)}")
    return not missed


def main() -> int:
    parser = argparse.ArgumentParser(description="Offer forbidden commands to the installed guard hooks and report what they refuse; the commands never run")
    parser.add_argument("--managed", type=Path, default=SYSTEM_FOLDER)
    parser.add_argument("--project", type=Path, default=Path.cwd())
    options = parser.parse_args()
    project = options.project.resolve()
    results = [check_cli("Claude", hook_commands(options.managed / "managed-settings.json", "PreToolUse"), project, project)]
    cursor, antigravity = project / ".cursor/hooks.json", project / ".agents/hooks.json"
    if cursor.is_file():
        results.append(check_cli("Cursor", hook_commands(cursor, "beforeShellExecution"), project, project))
    if antigravity.is_file():
        results.append(check_cli("Antigravity", antigravity_commands(antigravity), project, antigravity.parent))
    if (SYSTEM_FOLDER / "guard.off").is_file():
        print("NOTE guard.py is switched off, so it refuses these only after `claude-guard on`")
    return 0 if all(results) else 1


if __name__ == "__main__":
    sys.exit(main())
