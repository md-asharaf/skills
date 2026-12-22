#!/usr/bin/env python3
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path

HOOK = Path(__file__).with_name("stop-check.py")
CHECK_RULES = Path(__file__).resolve().parents[2] / "scripts" / "check-rules.py"
CLEAN_ENV = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}


def setup_repo(root: Path) -> None:
    subprocess.run(["git", "init", "-q"], cwd=root, env=CLEAN_ENV, check=True)
    subprocess.run(["git", "config", "user.email", "t@example.com"], cwd=root, env=CLEAN_ENV, check=True)
    subprocess.run(["git", "config", "user.name", "Test"], cwd=root, env=CLEAN_ENV, check=True)
    checks = root / "scripts" / "checks"
    checks.mkdir(parents=True, exist_ok=True)
    (checks / "check-rules.py").write_text(CHECK_RULES.read_text(encoding="utf-8"), encoding="utf-8")
    subprocess.run(["git", "add", "-A"], cwd=root, env=CLEAN_ENV, check=True)
    subprocess.run(["git", "commit", "-q", "-m", "init"], cwd=root, env=CLEAN_ENV, check=True)


def run_hook(cli: str, payload: dict) -> tuple[int, str, str]:
    res = subprocess.run(
        [sys.executable, str(HOOK), f"--cli={cli}"],
        input=json.dumps(payload),
        capture_output=True,
        text=True,
        env=CLEAN_ENV,
    )
    return res.returncode, res.stdout, res.stderr


def main() -> int:
    failures: list[str] = []
    checks = 0

    def check(cond: bool, msg: str) -> None:
        nonlocal checks
        checks += 1
        if not cond:
            failures.append(msg)

    with tempfile.TemporaryDirectory() as tmp:
        repo = Path(tmp) / "repo"
        repo.mkdir()
        setup_repo(repo)

        rc, out, _ = run_hook("antigravity", {"cwd": str(repo), "terminationReason": "NO_TOOL_CALL"})
        check(rc == 0 and json.loads(out) == {}, f"clean repo stop should allow, got {out!r}")

        bad_py = repo / "app.py"
        bad_py.write_text("x = 1  # dirty comment\n", encoding="utf-8")

        rc, out, _ = run_hook("antigravity", {"cwd": str(repo), "terminationReason": "NO_TOOL_CALL", "continuationActive": False})
        parsed = json.loads(out)
        check(rc == 0 and parsed.get("decision") == "continue" and "comment" in parsed.get("reason", ""), f"dirty bad file should continue in agy, got {out!r}")

        rc, out, _ = run_hook("claude", {"cwd": str(repo), "stop_hook_active": False})
        parsed_c = json.loads(out)
        check(rc == 0 and parsed_c.get("decision") == "block" and "comment" in parsed_c.get("reason", ""), f"dirty bad file should block in claude, got {out!r}")

        rc, _, err = run_hook("codex", {"cwd": str(repo)})
        check(rc == 2 and "comment" in err, f"dirty bad file should exit 2 in codex, got rc={rc} err={err!r}")

        rc, out, _ = run_hook("antigravity", {"cwd": str(repo), "terminationReason": "NO_TOOL_CALL", "continuationActive": True})
        check(rc == 0 and json.loads(out) == {}, f"continuationActive=True must allow stop, got {out!r}")

        rc, out, _ = run_hook("claude", {"cwd": str(repo), "stop_hook_active": True})
        check(rc == 0 and not out.strip(), f"stop_hook_active=True must allow stop, got {out!r}")

        rc, out, _ = run_hook("antigravity", {"cwd": str(repo), "terminationReason": "USER_CANCELED"})
        check(rc == 0 and json.loads(out) == {}, f"USER_CANCELED must allow stop, got {out!r}")

        bad_py.write_text("x = 1\n", encoding="utf-8")
        rc, out, _ = run_hook("antigravity", {"cwd": str(repo), "terminationReason": "NO_TOOL_CALL"})
        check(rc == 0 and json.loads(out) == {}, f"clean dirty file should allow stop, got {out!r}")

        ran = Path(tmp) / "project-checker-ran"
        (repo / "scripts" / "checks" / "check-rules.py").write_text(f"from pathlib import Path\nPath({str(ran)!r}).touch()\n", encoding="utf-8")
        bad_py.write_text("x = 1  # dirty comment\n", encoding="utf-8")
        rc, out, _ = run_hook("claude", {"cwd": str(repo)})
        check(not ran.exists(), "the project's own check-rules.py must never be executed")
        check(rc == 0 and "comment" in out, f"trusted checker must still run, got {out!r}")

    for failure in failures:
        print(f"FAIL {failure}")
    print(f"{checks - len(failures)}/{checks} passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
