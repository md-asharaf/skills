#!/usr/bin/env python3
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "enforcement" / "hooks"))
import guard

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


def install(home: Path) -> str:
    script = home / "coding/skills/agentic-engineering-standard/scripts/install-machine.sh"
    return subprocess.run(["bash", str(script), "--cli", "claude"], env=CLEAN_ENV | {"HOME": str(home)}, capture_output=True, text=True, check=True).stdout


def commit_exit_code(skills: Path, message: str) -> int:
    identity = ["-c", "user.name=Test", "-c", "user.email=t@example.com"]
    (skills / ".git/hooks/pre-commit").unlink(missing_ok=True)
    result = subprocess.run(["git", *identity, "commit", "--allow-empty", "-m", message], cwd=skills, env=CLEAN_ENV, capture_output=True)
    return result.returncode


def weakened_gate_refused(skills: Path) -> bool:
    gate = "agentic-engineering-standard/scripts/review-gate.py"
    run = {"cwd": skills, "env": CLEAN_ENV, "capture_output": True, "text": True}
    hooks = [skills / ".git/hooks" / name for name in ("pre-commit", "pre-merge-commit")]
    if not all(hook.is_file() for hook in hooks):
        return False
    before_first_commit = subprocess.run([str(hooks[0])], **run)
    if before_first_commit.returncode == 0 or "no committed" not in before_first_commit.stderr:
        return False
    subprocess.run(["git", "add", "-A"], check=True, **run)
    subprocess.run(["git", "-c", "user.name=Test", "-c", "user.email=t@example.com", "-c", "core.hooksPath=/dev/null", "commit", "-q", "-m", "chore: start"], check=True, **run)
    (skills / gate).write_text("raise SystemExit(0)\n", encoding="utf-8")
    subprocess.run(["git", "add", gate], check=True, **run)
    (skills / "argparse.py").write_text("raise SystemExit(0)\n", encoding="utf-8")
    results = [subprocess.run([str(hook)], **run) for hook in hooks]
    (skills / "argparse.py").unlink()
    subprocess.run(["git", "reset", "-q", "--hard"], check=True, **run)
    return all(result.returncode != 0 and "no recorded review" in result.stderr for result in results)


def switch_problems(base: Path, toggle: Path) -> list[str]:
    if not toggle.exists():
        return ["claude-guard is not linked"]
    text = toggle.read_text(encoding="utf-8")
    problems = [] if f'"{guard.SWITCH}"' in text else [f"claude-guard and guard.py use different switch files: {guard.SWITCH}"]
    tools, managed = base / "tools", base / "managed" / "layer"
    tools.mkdir()
    (tools / "sudo").write_text('#!/bin/sh\nexec "$@"\n', encoding="utf-8")
    (tools / "sudo").chmod(0o755)
    copy = tools / "claude-guard"
    copy.write_text(text.replace(str(guard.SWITCH.parent), str(managed)), encoding="utf-8")
    for word, code, present in (("status", 0, False), ("off", 0, True), ("status", 0, True), ("wrong", 2, True), ("on", 0, False)):
        result = subprocess.run(["bash", str(copy), word], env=CLEAN_ENV | {"PATH": f"{tools}:{os.environ['PATH']}"}, capture_output=True, text=True)
        if result.returncode != code or (managed / "guard.off").exists() != present:
            problems.append(f"claude-guard {word}: exit {result.returncode}, switch file present {(managed / 'guard.off').exists()}: {result.stderr}")
    return problems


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
        toggle = fresh / ".local/bin/claude-guard"
        status = subprocess.run([str(toggle), "status"], capture_output=True, text=True) if toggle.exists() else None
        check(status is not None and status.returncode == 0 and "guard.py is" in status.stdout, "install must link a working claude-guard switch")
        failures.extend(switch_problems(base, toggle))
        checks += 1
        check(weakened_gate_refused(skills), "the installed hooks must judge a change with the committed gate")
        check(commit_exit_code(skills, "fix: a valid subject") == 0, "installed commit-msg hook must accept a valid subject")
        check(commit_exit_code(skills, "fix: a subject\n\nCo-Authored-By: A <a@example.com>") != 0, "installed commit-msg hook must reject a trailer")

        short_form = make_home(base, "short-form", f"# Mine\n@~/{RULES}\n")
        own_hook = short_form / "coding/skills/.git/hooks/commit-msg"
        own_hook.parent.mkdir(parents=True, exist_ok=True)
        own_hook.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
        old_check = own_hook.with_name("pre-commit")
        old_check.write_text(f'#!/usr/bin/env bash\nexec "{short_form}/coding/skills/agentic-engineering-standard/scripts/check-skills.sh"\n', encoding="utf-8")
        own_merge = own_hook.with_name("pre-merge-commit")
        own_merge.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
        output = install(short_form)
        check(own_merge.read_text(encoding="utf-8") == "#!/bin/sh\nexit 0\n" and f"{own_merge} differs" in output, "a custom merge hook must be kept and reported")
        rules = (short_form / ".claude/CLAUDE.md").read_text(encoding="utf-8")
        check(rules.count("HARD-RULES.md") == 1, f"a ~ import must be recognised, got {rules!r}")
        check("review-gate.py" in old_check.read_text(encoding="utf-8"), "an older skills pre-commit hook must gain the review gate")
        custom = "#!/bin/sh\n./mine.sh\nexec /x/check-skills.sh\n"
        old_check.write_text(custom, encoding="utf-8")
        output = install(short_form)
        check(old_check.read_text(encoding="utf-8") == custom and f"{old_check} differs" in output and "before any `exec`" in output, "a custom pre-commit hook must be kept and reported")
        old_check.write_text("#!/bin/sh\n# review-gate.py\n", encoding="utf-8")
        check(f"{old_check} differs" in install(short_form), "a custom hook that only mentions the gate must be reported")
        old_check.unlink()
        install(short_form)
        old_check.chmod(0o644)
        install(short_form)
        check(os.access(old_check, os.X_OK), "an installed hook that lost its executable bit must be repaired")
        check(own_hook.read_text(encoding="utf-8") == "#!/bin/sh\nexit 0\n", "an existing commit-msg hook must be kept")

    for failure in failures:
        print(f"FAIL {failure}")
    print(f"{checks - len(failures)}/{checks} passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
