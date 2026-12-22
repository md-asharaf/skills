#!/usr/bin/env python3
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

SKILLS_ROOT = Path(__file__).resolve().parents[2]
RULES = "coding/skills/agentic-engineering-standard/HARD-RULES.md"
CLEAN_ENV = {k: v for k, v in os.environ.items() if not k.startswith("GIT_") and k not in ("SKILLS_SOURCE", "SKILLS_REMOTE")}


def make_home(base: Path, name: str, global_rules: str | None) -> Path:
    home = base / name
    skills = home / "coding" / "skills"
    shutil.copytree(SKILLS_ROOT, skills, ignore=shutil.ignore_patterns(".git", "__pycache__"))
    subprocess.run(["git", "init", "-q", str(skills)], env=CLEAN_ENV, check=True)
    if global_rules is not None:
        (home / ".claude").mkdir()
        (home / ".claude" / "CLAUDE.md").write_text(global_rules, encoding="utf-8")
    return home


def install(home: Path) -> None:
    script = home / "coding/skills/agentic-engineering-standard/scripts/install-machine.sh"
    subprocess.run(["bash", str(script), "--cli", "claude"], env=CLEAN_ENV | {"HOME": str(home)}, capture_output=True, text=True, check=True)


def commit_exit_code(skills: Path, message: str) -> int:
    identity = ["-c", "user.name=Test", "-c", "user.email=t@example.com"]
    (skills / ".git/hooks/pre-commit").unlink(missing_ok=True)
    result = subprocess.run(["git", *identity, "commit", "--allow-empty", "-m", message], cwd=skills, env=CLEAN_ENV, capture_output=True)
    return result.returncode


def main() -> int:
    failures: list[str] = []
    checks = 0

    def check(cond: bool, msg: str) -> None:
        nonlocal checks
        checks += 1
        if not cond:
            failures.append(msg)

    with tempfile.TemporaryDirectory() as tmp:
        base = Path(tmp).resolve()

        fresh = make_home(base, "fresh", None)
        install(fresh)
        install(fresh)
        rules = (fresh / ".claude/CLAUDE.md").read_text(encoding="utf-8")
        check(rules.count("HARD-RULES.md") == 1, f"two installs must leave one import, got {rules!r}")
        skills = fresh / "coding/skills"
        check(commit_exit_code(skills, "fix: a valid subject") == 0, "installed commit-msg hook must accept a valid subject")
        check(commit_exit_code(skills, "fix: a subject\n\nCo-Authored-By: A <a@example.com>") != 0, "installed commit-msg hook must reject a trailer")

        short_form = make_home(base, "short-form", f"# Mine\n@~/{RULES}\n")
        own_hook = short_form / "coding/skills/.git/hooks/commit-msg"
        own_hook.parent.mkdir(parents=True, exist_ok=True)
        own_hook.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
        install(short_form)
        rules = (short_form / ".claude/CLAUDE.md").read_text(encoding="utf-8")
        check(rules.count("HARD-RULES.md") == 1, f"a ~ import must be recognised, got {rules!r}")
        check(own_hook.read_text(encoding="utf-8") == "#!/bin/sh\nexit 0\n", "an existing commit-msg hook must be kept")

    for failure in failures:
        print(f"FAIL {failure}")
    print(f"{checks - len(failures)}/{checks} passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
