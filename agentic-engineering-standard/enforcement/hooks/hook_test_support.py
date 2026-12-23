import json
import os
import subprocess
import sys
from pathlib import Path

CHECK_RULES = Path(__file__).resolve().parents[2] / "scripts" / "check-rules.py"
CLEAN_ENV = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}


def add_checker(root: Path) -> None:
    subprocess.run(["git", "init", "-q"], cwd=root, env=CLEAN_ENV, check=True)
    checks = root / "scripts" / "checks"
    checks.mkdir(parents=True, exist_ok=True)
    (checks / "check-rules.py").write_text(CHECK_RULES.read_text(encoding="utf-8"), encoding="utf-8")


def run_hook(hook: Path, cli: str, payload: dict) -> tuple[int, str, str]:
    res = subprocess.run(
        [sys.executable, str(hook), f"--cli={cli}"],
        input=json.dumps(payload),
        capture_output=True,
        text=True,
        env=CLEAN_ENV,
    )
    return res.returncode, res.stdout, res.stderr
