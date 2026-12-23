#!/usr/bin/env python3
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path

SCRIPT = Path(__file__).with_name("protection-check.py")
STANDARD = SCRIPT.parents[1]
GUARD = STANDARD / "enforcement/hooks/guard.py"
CLEAN_ENV = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}


def run(managed: Path, project: Path, state: Path) -> tuple[int, str]:
    result = subprocess.run(
        [sys.executable, str(SCRIPT), "--managed", str(managed), "--project", str(project)],
        capture_output=True, text=True, env=CLEAN_ENV | {"XDG_STATE_HOME": str(state)},
    )
    return result.returncode, result.stdout + result.stderr


def settings(command: str) -> str:
    entry = {"matcher": "Bash|Edit|Write", "hooks": [{"type": "command", "command": command}]}
    return json.dumps({"permissions": {"deny": ["Bash(git push)", "Bash(git push *)"]}, "hooks": {"PreToolUse": [entry]}})


def main() -> int:
    failures: list[str] = []
    with tempfile.TemporaryDirectory() as tmp:
        base = Path(tmp)
        managed, project = base / "managed", base / "project"
        managed.mkdir()
        (project / ".cursor").mkdir(parents=True)
        broken = base / "broken" / "guard.py"
        broken.parent.mkdir()
        broken.write_text('import json\nprint(json.dumps({"hookSpecificOutput": {"permissionDecision": "ask"}}))\n')
        cases = [
            ("working guard", f"python3 {GUARD}", 0, "PASS Claude"),
            ("guard that allows all", "true", 1, "FAIL Claude"),
            ("broken guard", f"python3 {broken}", 1, "FAIL Claude"),
            ("missing guard", "/nowhere/guard.py", 1, "FAIL Claude"),
        ]
        for label, command, want, text in cases:
            (managed / "managed-settings.json").write_text(settings(command))
            code, output = run(managed, project, base / "state")
            if code != want or text not in output:
                failures.append(f"{label}: exit {code}, wanted {want} with {text!r}: {output}")
        (managed / "managed-settings.json").write_text(settings(f"python3 {GUARD}"))
        (project / ".cursor/hooks.json").write_text(json.dumps({"version": 1, "hooks": {"beforeShellExecution": [{"command": "true"}]}}))
        code, output = run(managed, project, base / "state")
        if code != 1 or "FAIL Cursor" not in output:
            failures.append(f"a cursor hook that allows all must fail: exit {code}: {output}")
        (project / ".cursor/hooks.json").unlink()
        (managed / "managed-settings.json").write_text(json.dumps({"hooks": {}}))
        code, output = run(managed, project, base / "state")
        if code != 1 or "FAIL Claude" not in output:
            failures.append(f"an empty managed layer must fail: exit {code}: {output}")
        if (base / "state").exists():
            failures.append("the check must not write to the owner's decision log")
    for failure in failures:
        print(f"FAIL {failure}")
    print(f"{7 - len(failures)}/7 passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
