#!/usr/bin/env python3
import os
import subprocess
import sys
import tempfile
from pathlib import Path

SCRIPTS = Path(__file__).resolve().parent
CLEAN_ENV = {k: v for k, v in os.environ.items() if not k.startswith("GIT_") and k != "SKILLS_SOURCE"}
FAKE_SUDO = """#!/bin/sh
count=$(cat "$COUNT_FILE" 2>/dev/null || echo 0)
count=$((count + 1))
echo "$count" > "$COUNT_FILE"
[ "$count" != "${FAIL_AT:-0}" ] || exit 1
exec "$@"
"""


def main() -> int:
    failures: list[str] = []
    total = 0
    with tempfile.TemporaryDirectory() as tmp:
        base = Path(tmp)
        tools = base / "tools"
        tools.mkdir()
        (tools / "sudo").write_text(FAKE_SUDO)
        (tools / "sudo").chmod(0o755)

        def new_layer(name: str) -> Path:
            managed = base / name / "layer folder"
            (managed / "hooks").mkdir(parents=True)
            (managed / "managed-settings.json").write_text('{"first": true}\n')
            (managed / "hooks/guard.py").write_text("first\n")
            (managed / "guard.off").touch()
            return managed

        def state(folder: Path) -> str:
            settings, guard = folder / "managed-settings.json", folder / "hooks/guard.py"
            if not settings.is_file() and not guard.is_file():
                return "none"
            if not settings.is_file() or not guard.is_file():
                return "half"
            first = settings.read_text() == '{"first": true}\n', guard.read_text() == "first\n"
            return "first" if all(first) else "mixed" if any(first) else "current"

        def run(managed: Path, word: str, fail_at: int = 0) -> subprocess.CompletedProcess[str]:
            counter = base / "count"
            counter.unlink(missing_ok=True)
            environment = CLEAN_ENV | {"HOME": str(base), "AGENT_MANAGED_DIR": str(managed), "PATH": f"{tools}:{os.environ['PATH']}", "COUNT_FILE": str(counter), "FAIL_AT": str(fail_at)}
            return subprocess.run(["bash", str(SCRIPTS / "managed-layer.sh"), word], capture_output=True, text=True, env=environment)

        managed = new_layer("steps")
        for word, want_code, want in [("install", 0, "current"), ("install", 0, "current"), ("rollback", 0, "first"), ("rollback", 0, "current"), ("remove", 0, "none"), ("remove", 0, "none"), ("rollback", 0, "current"), ("nonsense", 2, "current")]:
            total += 1
            result = run(managed, word)
            if result.returncode != want_code or state(managed) != want or not (managed / "guard.off").is_file():
                failures.append(f"{word}: exit {result.returncode}, {state(managed)}, wanted {want_code}, {want}: {result.stdout}{result.stderr}")

        for fail_at in range(1, 20):
            managed = new_layer(f"fail-{fail_at}")
            result = run(managed, "install", fail_at)
            total += 1
            if state(managed) not in ("first", "current"):
                failures.append(f"install stopped at step {fail_at} left {state(managed)}: {result.stderr}")
            run(managed, "install")
            result = run(managed, "rollback")
            total += 1
            if state(managed) != "first":
                failures.append(f"the first version is lost after a stop at step {fail_at}: {state(managed)} {result.stderr}")

        for fail_at in range(1, 20):
            managed = new_layer(f"undo-{fail_at}")
            run(managed, "install")
            run(managed, "rollback", fail_at)
            stopped = state(managed)
            result = run(managed, "rollback")
            total += 1
            if result.returncode != 0 or {stopped, state(managed)} != {"first", "current"}:
                failures.append(f"rollback must still work after a stop at step {fail_at}: {stopped}, {state(managed)} {result.stderr}")

        managed = new_layer("killed")
        run(managed, "install")
        saved = managed.with_name(f"{managed.name}.previous")
        saved.rename(managed.with_name(f"{managed.name}.discard"))
        result = run(managed, "rollback")
        total += 1
        if result.returncode != 0 or state(managed) != "first":
            failures.append(f"rollback must recover a version left over by a stopped run: {state(managed)} {result.stderr}")

        managed = new_layer("no-hooks")
        (managed / "hooks/guard.py").unlink()
        result = run(managed, "install")
        total += 1
        if result.returncode != 0 or state(managed) != "current":
            failures.append(f"install must repair missing hooks: {result.returncode} {result.stderr}")
        managed = base / "absent" / "layer"
        managed.parent.mkdir()
        result = run(managed, "install")
        total += 1
        if result.returncode != 0 or state(managed) != "current":
            failures.append(f"install must work on a clean machine: {result.returncode} {result.stderr}")
    for failure in failures:
        print(f"FAIL {failure}")
    print(f"{total - len(failures)}/{total} passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
