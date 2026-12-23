#!/usr/bin/env python3
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path

SCRIPTS = Path(__file__).resolve().parent
SKILLS = SCRIPTS.parents[1]
CLEAN_ENV = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")} | {"SKILLS_SOURCE": str(SKILLS)}


def main() -> int:
    failures: list[str] = []
    with tempfile.TemporaryDirectory() as tmp:
        base = Path(tmp)
        environment = CLEAN_ENV | {"HOME": str(base)}
        for name in ("group/tool", "shop", "plain"):
            (base / name).mkdir(parents=True)
            subprocess.run(["git", "init", "-q"], cwd=base / name, env=CLEAN_ENV, check=True)
        subprocess.run(["bash", str(SCRIPTS / "setup-project.sh"), "--cli", "claude", "--level", "light", str(base / "group/tool")], env=environment, capture_output=True, check=True)
        (base / "shop/agent-setup.json").write_text(json.dumps({"exceptions": {"ci": "no remote yet"}}))
        result = subprocess.run([sys.executable, str(SCRIPTS / "projects-overview.py"), str(base)], capture_output=True, text=True, env=environment)
        lines = {line.split()[0]: line for line in result.stdout.splitlines() if line.strip()}
        expected = [
            ("group/tool", "light"),
            ("group/tool", "ready"),
            ("shop", "full"),
            ("shop", "missing"),
        ]
        failures += [f"{name} must show {text!r}: {result.stdout}{result.stderr}" for name, text in expected if text not in lines.get(name, "")]
        if "no remote yet" not in result.stdout or "plain" in lines or result.returncode != 1:
            failures.append(f"exceptions are shown, unmanaged projects are not, and gaps fail: {result.returncode} {result.stdout}{result.stderr}")
    for failure in failures:
        print(f"FAIL {failure}")
    print(f"{5 - len(failures)}/5 passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
