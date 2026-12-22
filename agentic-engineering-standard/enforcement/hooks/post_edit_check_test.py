#!/usr/bin/env python3
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path

HOOK = Path(__file__).with_name("post-edit-check.py")
CHECK_RULES = Path(__file__).resolve().parents[2] / "scripts" / "check-rules.py"
CLEAN_ENV = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}


def setup_repo(root: Path) -> None:
    subprocess.run(["git", "init", "-q"], cwd=root, env=CLEAN_ENV, check=True)
    checks = root / "scripts" / "checks"
    checks.mkdir(parents=True, exist_ok=True)
    (checks / "check-rules.py").write_text(CHECK_RULES.read_text(encoding="utf-8"), encoding="utf-8")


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

        bad_ts = repo / "src" / "a.ts"
        bad_ts.parent.mkdir(parents=True, exist_ok=True)
        bad_ts.write_text("export const x: any = 1;\n// bad comment\n", encoding="utf-8")

        rc, out, _ = run_hook("antigravity", {"cwd": str(repo), "toolCall": {"name": "edit_file", "args": {"Path": str(bad_ts)}}})
        parsed = json.loads(out)
        check(rc == 0 and "type-bypass" in parsed.get("overwriteResult", "") and "comment" in parsed.get("overwriteResult", ""), f"antigravity bad file expected overwriteResult, got {out!r}")

        rc, out, _ = run_hook("antigravity", {"cwd": str(repo / "src"), "toolCall": {"name": "edit_file", "args": {"Path": "a.ts"}}})
        check(rc == 0 and "type-bypass" in json.loads(out).get("overwriteResult", ""), f"relative edit from subdir should still resolve and check, got {out!r}")

        rc, out, _ = run_hook("claude", {"cwd": str(repo), "tool_name": "Edit", "tool_input": {"file_path": str(bad_ts)}})
        parsed_c = json.loads(out)
        check(rc == 0 and parsed_c.get("decision") == "block" and "type-bypass" in parsed_c.get("reason", ""), f"claude bad file expected block, got {out!r}")

        rc, out, _ = run_hook("cursor", {"cwd": str(repo), "tool_name": "StrReplace", "tool_input": {"file_path": str(bad_ts)}})
        check(rc == 0 and "type-bypass" in json.loads(out).get("additional_context", ""), f"cursor bad file expected additional_context, got {out!r}")

        rc, _, err = run_hook("codex", {"cwd": str(repo), "tool_name": "Edit", "tool_input": {"file_path": str(bad_ts)}})
        check(rc == 2 and "type-bypass" in err, f"codex bad file expected exit 2, got rc={rc} err={err!r}")

        good_ts = repo / "src" / "clean.ts"
        good_ts.write_text("export const add = (a: number, b: number): number => a + b;\n", encoding="utf-8")
        rc, out, _ = run_hook("antigravity", {"cwd": str(repo), "toolCall": {"name": "edit_file", "args": {"Path": str(good_ts)}}})
        check(rc == 0 and json.loads(out) == {}, f"clean file expected empty json, got {out!r}")

        rc, out, _ = run_hook("antigravity", {"cwd": str(repo), "error": "failed", "toolCall": {"name": "edit_file", "args": {"Path": str(bad_ts)}}})
        check(rc == 0 and json.loads(out) == {}, f"errored tool call should skip check, got {out!r}")

        rc, out, _ = run_hook("antigravity", {"cwd": str(repo), "toolCall": {"name": "read_file", "args": {"Path": str(bad_ts)}}})
        check(rc == 0 and json.loads(out) == {}, f"read tool should skip check, got {out!r}")

        unconfigured = Path(tmp) / "plain"
        unconfigured.mkdir()
        subprocess.run(["git", "init", "-q"], cwd=unconfigured, env=CLEAN_ENV, check=True)
        plain_file = unconfigured / "a.ts"
        plain_file.write_text("// ok in plain repo\n", encoding="utf-8")
        rc, out, _ = run_hook("antigravity", {"cwd": str(unconfigured), "toolCall": {"name": "edit_file", "args": {"Path": str(plain_file)}}})
        check(rc == 0 and json.loads(out) == {}, f"unconfigured repo should skip check, got {out!r}")

        ran = Path(tmp) / "project-checker-ran"
        (repo / "scripts" / "checks" / "check-rules.py").write_text(f"from pathlib import Path\nPath({str(ran)!r}).touch()\n", encoding="utf-8")
        rc, out, _ = run_hook("claude", {"cwd": str(repo), "tool_name": "Edit", "tool_input": {"file_path": str(bad_ts)}})
        check(not ran.exists(), "the project's own check-rules.py must never be executed")
        check(rc == 0 and "type-bypass" in out, f"trusted checker must still run, got {out!r}")

    for failure in failures:
        print(f"FAIL {failure}")
    print(f"{checks - len(failures)}/{checks} passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
