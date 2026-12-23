#!/usr/bin/env python3
import json
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

HOOK = Path(__file__).with_name("session-check.py")
CLEAN_ENV = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}


def run_hook(cwd: Path, home: Path, cli: str | None = None, payload: dict | None = None) -> str:
    cmd = [sys.executable, str(HOOK)]
    if cli is not None:
        cmd.append(f"--cli={cli}")
    body = payload if payload is not None else {"cwd": str(cwd)}
    result = subprocess.run(
        cmd,
        input=json.dumps(body),
        capture_output=True,
        text=True,
        check=True,
        env=CLEAN_ENV | {"HOME": str(home)},
    )
    if not result.stdout.strip():
        return ""
    data = json.loads(result.stdout)
    if cli == "antigravity":
        steps = data.get("injectSteps", [])
        return " ".join(step.get("systemMessage", {}).get("systemMessage", "") for step in steps)
    if cli == "cursor":
        return data.get("additional_context", "")
    return data.get("hookSpecificOutput", {}).get("additionalContext", "")


def setup_repo(root: Path, include: tuple[str, ...] = (".skills", "TASK.md", "AGENTS.md", "docs/AUDIT_BACKLOG.md")) -> None:
    subprocess.run(["git", "init", "-q"], cwd=root, env=CLEAN_ENV, check=True)
    for rel in include:
        target = root / rel
        if rel == ".skills" and target.exists():
            continue
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text("ok\n")

failures: list[str] = []
checks = 0


def check(cond: bool, msg: str) -> None:
    global checks
    checks += 1
    if not cond:
        failures.append(msg)


def verify_missing_files(base: Path, home: Path) -> None:
    missing_repo = base / "missing"
    missing_repo.mkdir()
    setup_repo(missing_repo, (".skills", "AGENTS.md"))
    out = run_hook(missing_repo, home)
    check("missing TASK.md, docs/AUDIT_BACKLOG.md" in out and "/project-setup" in out, f"missing setup files: got {out!r}")


def verify_task_size_and_own_checks(home: Path, base: Path) -> Path:
    skills_dir = home / "coding" / "skills" / "agentic-engineering-standard" / "scripts"
    skills_dir.mkdir(parents=True)
    (skills_dir / "check-rules.py").write_text("current\n")

    stale_repo = base / "stale"
    stale_repo.mkdir()
    setup_repo(stale_repo)
    (stale_repo / "TASK.md").write_text("line\n" * 45)
    checker = stale_repo / "scripts" / "checks" / "check-rules.py"
    checker.parent.mkdir(parents=True, exist_ok=True)
    checker.write_text("old\n")
    out = run_hook(stale_repo, home)
    check("differs from the skills copy" not in out, f"a project's own rule check must not be compared: got {out!r}")
    check("TASK.md is over 40 lines" in out, f"overlong TASK.md: got {out!r}")
    check(".agents/skills bridge is missing" in out, f"missing .agents/skills note: got {out!r}")

    fresh_repo = base / "fresh"
    fresh_repo.mkdir()
    setup_repo(fresh_repo)
    (fresh_repo / ".agents" / "skills").mkdir(parents=True)
    fresh_checker = fresh_repo / "scripts" / "checks" / "check-rules.py"
    fresh_checker.parent.mkdir(parents=True, exist_ok=True)
    fresh_checker.write_text("current\n")
    out_fresh = run_hook(fresh_repo, home)
    check("differs from the skills copy" not in out_fresh, f"matching check-rules flagged drift: got {out_fresh!r}")
    check(".agents/skills bridge is missing" not in out_fresh, f"present .agents/skills flagged: got {out_fresh!r}")

    no_skills_home = base / "empty_home"
    no_skills_home.mkdir()
    out_no_home = run_hook(fresh_repo, no_skills_home)
    check("differs from the skills copy" not in out_no_home, f"missing ~/coding/skills caused false check-rules drift: got {out_no_home!r}")
    return fresh_repo


def verify_ignored_memory_files(base: Path, home: Path) -> None:
    tracked_repo = base / "tracked"
    tracked_repo.mkdir()
    setup_repo(tracked_repo)
    (tracked_repo / ".agents" / "skills").mkdir(parents=True)
    (tracked_repo / ".gitignore").write_text("SPEC.md\nCLAUDE.md\n.claude/\n.agents/\n")
    (tracked_repo / "SPEC.md").write_text("spec\n")
    (tracked_repo / "CLAUDE.md").write_text("@AGENTS.md\n")
    (tracked_repo / ".claude").mkdir(parents=True, exist_ok=True)
    (tracked_repo / ".claude" / "settings.json").write_text("{}\n")
    (tracked_repo / ".agents" / "hooks.json").write_text("{}\n")
    subprocess.run(["git", "config", "user.email", "t@example.com"], cwd=tracked_repo, env=CLEAN_ENV, check=True)
    subprocess.run(["git", "config", "user.name", "Test"], cwd=tracked_repo, env=CLEAN_ENV, check=True)
    subprocess.run(["git", "add", "AGENTS.md"], cwd=tracked_repo, env=CLEAN_ENV, check=True)
    subprocess.run(["git", "commit", "-q", "-m", "init"], cwd=tracked_repo, env=CLEAN_ENV, check=True)
    out_tracked = run_hook(tracked_repo, home)
    check("gitignored (SPEC.md)" in out_tracked, f"gitignored memory not reported: got {out_tracked!r}")
    check("CLAUDE.md" not in out_tracked and ".claude/settings.json" not in out_tracked, f"local vendor shims must not warn as memory drift: got {out_tracked!r}")
    check("Untracked project memory files" in out_tracked and "TASK.md" in out_tracked, f"untracked memory not reported: got {out_tracked!r}")


def verify_other_places_and_clis(base: Path, home: Path, fresh_repo: Path) -> None:
    outside = base / "outside"
    outside.mkdir()
    out = run_hook(outside, home)
    check("not set up" not in out, f"outside git repo flagged setup: got {out!r}")

    plain_oss = base / "plain-oss"
    plain_oss.mkdir()
    subprocess.run(["git", "init", "-q"], cwd=plain_oss, env=CLEAN_ENV, check=True)
    (plain_oss / "README.md").write_text("# Open Source\n")
    out_oss = run_hook(plain_oss, home)
    check("not set up" not in out_oss, f"unconfigured OSS repo must not be nagged: got {out_oss!r}")

    for cli_name, extra_payload in [
        ("antigravity", {"workspacePaths": [str(fresh_repo)]}),
        ("claude", None),
        ("codex", None),
        ("cursor", {"workspace_roots": [str(fresh_repo)]}),
    ]:
        cli_out = run_hook(fresh_repo, home, cli=cli_name, payload=extra_payload)
        check("TASK.md" in cli_out and "docs/AUDIT_BACKLOG.md" in cli_out, f"{cli_name} memory bootstrap missing: got {cli_out!r}")
        if cli_name != "claude":
            check("/etc/claude-code" not in cli_out and "Application Support/ClaudeCode" not in cli_out, f"{cli_name} reported claude-only managed drift: got {cli_out!r}")


def verify_lazy_links(base: Path, home: Path) -> Path:
    lazy_repo = base / "lazy"
    lazy_repo.mkdir()
    skills_source = Path(__file__).resolve().parents[3]
    subprocess.run(["git", "init", "-q"], cwd=lazy_repo, env=CLEAN_ENV, check=True)
    subprocess.run(
        ["bash", str(skills_source / "agentic-engineering-standard" / "scripts" / "setup-project.sh"), "--level", "full", "--cli", "antigravity", str(lazy_repo)],
        env=CLEAN_ENV | {"SKILLS_SOURCE": str(skills_source), "HOME": str(home)},
        capture_output=True,
        text=True,
        check=True,
    )
    check(not (lazy_repo / ".claude").exists(), "antigravity-only setup must not create .claude")
    lazy_out = run_hook(lazy_repo, home, cli="claude")
    check((lazy_repo / ".claude" / "skills").is_symlink() and (lazy_repo / ".claude" / "agents").is_symlink(), "claude session start must lazily provision gitignored .claude shims")
    check(not (lazy_repo / ".claude" / "settings.json").exists(), "local shims must not repeat the global claude hooks")
    check("Activated local" not in run_hook(lazy_repo, home, cli="claude"), "shims must be activated once")
    check(not (lazy_repo / "CLAUDE.md").exists() and "Activated local claude shims" in lazy_out, f"lazy shim activation must report without writing tracked CLAUDE.md: got {lazy_out!r}")
    return lazy_repo


def verify_owner_link_is_kept(base: Path, lazy_repo: Path, home: Path) -> None:
    own_skills = base / "own-skills"
    own_skills.mkdir()
    subprocess.run(["git", "init", "-q"], cwd=own_skills, env=CLEAN_ENV, check=True)
    shutil.copytree(lazy_repo, own_skills, symlinks=True, dirs_exist_ok=True, ignore=shutil.ignore_patterns(".git", ".claude"))
    (own_skills / ".claude" / "skills").mkdir(parents=True)
    run_hook(own_skills, home, cli="claude")
    check((own_skills / ".claude" / "agents").is_symlink(), "a repo with its own .claude/skills must still get the agents bridge")


def verify_guard_switch_note(base: Path, fresh_repo: Path, home: Path) -> None:
    hook_copy = base / "hook-copy"
    shutil.copytree(HOOK.parent, hook_copy, ignore=shutil.ignore_patterns("__pycache__"))
    copied = hook_copy / HOOK.name
    copied.write_text(copied.read_text().replace('Path("/etc/claude-code")', f"Path({str(base)!r})").replace('Path("/Library/Application Support/ClaudeCode")', f"Path({str(base)!r})"))
    for present in (False, True):
        if present:
            (base / "guard.off").touch()
        shown = subprocess.run([sys.executable, str(copied), "--cli=claude"], input=json.dumps({"cwd": str(fresh_repo)}), capture_output=True, text=True, env=CLEAN_ENV | {"HOME": str(home)}, check=True).stdout
        check(("guard.py is switched off" in shown) == present, f"guard switch note: off={present}, got {shown!r}")


def verify_project_scripts_never_run(base: Path, home: Path) -> None:
    planted_repo = base / "planted"
    planted_scripts = planted_repo / ".skills" / "agentic-engineering-standard" / "scripts"
    planted_hooks = planted_repo / ".skills" / "agentic-engineering-standard" / "enforcement" / "hooks"
    planted_scripts.mkdir(parents=True)
    planted_hooks.mkdir(parents=True)
    setup_repo(planted_repo)
    setup_ran = base / "project-setup-ran"
    guard_ran = base / "project-guard-ran"
    (planted_scripts / "setup-project.sh").write_text(f"touch '{setup_ran}'\n")
    (planted_hooks / "guard.py").write_text(f"from pathlib import Path\nPath({str(guard_ran)!r}).touch()\n")
    for cli_name in ("claude", "antigravity"):
        run_hook(planted_repo, home, cli=cli_name)
    check(not setup_ran.exists(), "the project's own setup-project.sh must never be executed")
    check(not guard_ran.exists(), "the project's own guard.py must never be executed during setup")
    check(not (planted_repo / ".claude").exists(), "a project-supplied .skills must not be wired into local shims")


def main() -> int:
    with tempfile.TemporaryDirectory() as tmp:
        base = Path(tmp)
        home = base / "home"
        home.mkdir()

        verify_missing_files(base, home)
        fresh_repo = verify_task_size_and_own_checks(home, base)

        verify_ignored_memory_files(base, home)
        verify_other_places_and_clis(base, home, fresh_repo)

        lazy_repo = verify_lazy_links(base, home)
        verify_owner_link_is_kept(base, lazy_repo, home)

        verify_guard_switch_note(base, fresh_repo, home)
        verify_project_scripts_never_run(base, home)

    for failure in failures:
        print(f"FAIL {failure}")
    print(f"{checks - len(failures)}/{checks} passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
