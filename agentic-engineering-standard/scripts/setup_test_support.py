import os
import subprocess
from pathlib import Path

SCRIPTS = Path(__file__).resolve().parent
SKILLS = SCRIPTS.parents[1]
HOOKS = SCRIPTS.parent / "enforcement/hooks"
CLEAN_ENV = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")} | {"AGENT_GUARD_ALWAYS_ON": "1"}
FAILURES: list[str] = []
TOTAL = [0]


def check(condition: bool, message: str) -> None:
    TOTAL[0] += 1
    if not condition:
        FAILURES.append(message)


def new_repo(base: Path, name: str, files: dict[str, str]) -> Path:
    root = base / name
    root.mkdir()
    subprocess.run(["git", "init", "-q"], cwd=root, env=CLEAN_ENV, check=True)
    for relative, body in files.items():
        path = root / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(body)
    return root


def run_setup(root: Path, cli: str, *options: str) -> tuple[int, str]:
    environment = CLEAN_ENV | {"SKILLS_SOURCE": str(SKILLS), "HOME": str(root.parent)}
    result = subprocess.run(["bash", str(SCRIPTS / "setup-project.sh"), "--cli", cli, *options, str(root)], capture_output=True, text=True, env=environment)
    return result.returncode, result.stdout + result.stderr


def section(output: str, title: str) -> str:
    return output.partition(f"{title} (")[2].partition("\n\n")[0]
