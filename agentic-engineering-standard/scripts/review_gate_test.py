#!/usr/bin/env python3
import os
import subprocess
import sys
import tempfile
from pathlib import Path

SCRIPT = Path(__file__).with_name("review-gate.py")
CLEAN_ENV = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
IDENTITY = ["-c", "user.name=Test", "-c", "user.email=t@example.com"]
HOOK = "agentic-engineering-standard/enforcement/hooks/guard.py"
CHECKER = "agentic-engineering-standard/scripts/check-rules.py"
PROSE = "backend-engineering-standard/rules/a.md"


def git(repo: Path, *args: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run(["git", *IDENTITY, *args], cwd=repo, env=CLEAN_ENV, capture_output=True, text=True)


def gate(repo: Path, *args: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run([sys.executable, str(SCRIPT), *args], cwd=repo, env=CLEAN_ENV, capture_output=True, text=True)


def write(repo: Path, name: str, text: str) -> None:
    path = repo / name
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")


def stage(repo: Path, name: str, text: str) -> None:
    write(repo, name, text)
    git(repo, "add", "--", name)


def record(repo: Path, report: str) -> int:
    path = repo.parent / "report.txt"
    path.write_text(report, encoding="utf-8")
    return gate(repo, "record", "--report", str(path)).returncode


def approve(repo: Path) -> int:
    return record(repo, f"No defects.\nBlockers: 0\nReviewed: {gate(repo, 'id').stdout.strip()}\n")


def commits(repo: Path, *paths: str) -> bool:
    return git(repo, "commit", "-m", "fix: change", *(["--", *paths] if paths else [])).returncode == 0


def make_repo(base: Path) -> Path:
    repo = base / "repo"
    repo.mkdir()
    git(repo, "init", "-q")
    for name in (HOOK, CHECKER, PROSE):
        stage(repo, name, "one\n")
    git(repo, "commit", "-q", "-m", "chore: start")
    hook = repo / ".git/hooks/pre-commit"
    hook.parent.mkdir(exist_ok=True)
    hook.write_text(f'#!/bin/sh\nexec "{sys.executable}" "{SCRIPT}" check\n', encoding="utf-8")
    hook.chmod(0o755)
    return repo


def main() -> int:
    failures: list[str] = []
    checks = 0

    def check(cond: bool, msg: str) -> None:
        nonlocal checks
        checks += 1
        if not cond:
            failures.append(msg)

    with tempfile.TemporaryDirectory() as tmp:
        repo = make_repo(Path(tmp).resolve())
        check(gate(repo, "check").returncode == 0, "nothing staged must pass")
        check(gate(repo, "id").returncode != 0, "nothing staged has no review id")
        stage(repo, PROSE, "two\n")
        check(commits(repo), "a prose rule change must commit without a recorded review")

        stage(repo, HOOK, "two\n")
        blocked = gate(repo, "check")
        check(blocked.returncode == 1 and HOOK in blocked.stderr, f"an unreviewed hook change must be named, got {blocked.stderr!r}")
        check(not commits(repo), "an unreviewed hook change must not commit")
        review_id = gate(repo, "id").stdout.strip()
        check(record(repo, f"Blockers: 1\nReviewed: {review_id}\n") != 0, "a report with blockers must be refused")
        check(record(repo, f"Blockers: 1\nBlockers: 0\nReviewed: {review_id}\n") != 0, "a report with mixed counts must be refused")
        check(record(repo, f"Blockers: 10\nReviewed: {review_id}\n") != 0, "ten blockers must be refused")
        for open_report in ("Blockers: 0 fixed, 2 open", "Blockers: 0-2", "BLOCKERS: 2\nBlockers: 0", "Total Blockers: 2\nBlockers: 0", "**Blockers**: 2\nBlockers: 0", "blocker a.py:1 rule\nBlockers: 0", "- **blocker** a.py:1 rule\nBlockers: 0", "Blockers = 2\nBlockers: 0", "Blockers (open): 2\nBlockers: 0", "2 blockers open\nBlockers: 0", "1. blocker a.py:1\nBlockers: 0", "Severity: blocker\nBlockers: 0", "__Blockers__: 2\nBlockers: 0", "Blockers\uff1a2\nBlockers: 0"):
            check(record(repo, f"{open_report}\nReviewed: {review_id}\n") != 0, f"{open_report!r} must be refused")
        check(not commits(repo), "a refused open report must record nothing")
        check(record(repo, f"Reviewed: {review_id}\n") != 0, "a report without a count must be refused")
        check(record(repo, "Blockers: 0\n") != 0, "a report without the review id must be refused")
        check(record(repo, "Blockers: 0\nReviewed: 0000000000000000\n") != 0, "a report for another diff must be refused")
        check(not commits(repo), "refused reports must record nothing")

        check(record(repo, f"No defects found.\n**Blockers**: 0\n__Blockers: 0__\n**Reviewed**: `{review_id.upper()}`\n") == 0, "a clean report for this diff must be recorded")
        stage(repo, HOOK, "three\n")
        check(not commits(repo), "an edit after the review must need a new review")
        stage(repo, HOOK, "two\n")
        git(repo, "update-index", "--chmod=+x", HOOK)
        check(not commits(repo), "a mode change after the review must need a new review")
        git(repo, "update-index", "--chmod=-x", HOOK)
        check(commits(repo), "the reviewed change must commit")

        stage(repo, HOOK, "one\n")
        check(approve(repo) == 0 and commits(repo), "a reviewed revert must commit")
        stage(repo, HOOK, "four\n")
        check(approve(repo) == 0 and commits(repo), "a later reviewed change must commit")
        stage(repo, HOOK, "two\n")
        check(not commits(repo), "content reviewed against another base must need a new review")
        git(repo, "reset", "-q")

        stage(repo, HOOK, "five\n")
        stage(repo, CHECKER, "five\n")
        check(approve(repo) == 0, "a two-file change must be recorded")
        check(commits(repo, HOOK) and commits(repo, CHECKER), "a reviewed change may be split into commits by path")

        write(repo, HOOK, "six\n")
        check(not commits(repo, HOOK), "commit by path must check the content being committed")
        git(repo, "checkout", "-q", "--", HOOK)
        git(repo, "rm", "-q", "--cached", CHECKER)
        check(not commits(repo), "deleting a checker must need a review")
        git(repo, "reset", "-q")
        git(repo, "mv", HOOK, "moved.py")
        check(not commits(repo), "moving a hook away must need a review")
        git(repo, "reset", "-q", "--hard")
        for name in (".github/workflows/verify.yml", "agentic-engineering-standard/agents/a.md", "agentic-engineering-standard/HARD-RULES.md", "agentic-engineering-standard/enforcement/é.py"):
            stage(repo, name, "new\n")
            check(not commits(repo), f"{name} must need a review")
            git(repo, "reset", "-q")

        stage(repo, HOOK, "literal\n")
        check(git(repo, "--literal-pathspecs", "commit", "-m", "fix: change").returncode != 0, "literal pathspecs must not hide a gate change")
        git(repo, "reset", "-q", "--hard")
        odd = os.fsdecode(b"agentic-engineering-standard/scripts/a\xff\tb\xe2\x80\xa8c.py")
        stage(repo, odd, "new\n")
        check(not commits(repo), "an unusual file name must need a review")
        check(approve(repo) == 0 and commits(repo), "a reviewed file with an unusual name must commit")

        git(repo, "checkout", "-q", "-b", "side")
        (repo / ".git/hooks/pre-commit").rename(repo / ".git/hooks/pre-merge-commit")
        stage(repo, HOOK, "side\n")
        git(repo, "commit", "-q", "-m", "fix: unreviewed")
        git(repo, "checkout", "-q", "-")
        stage(repo, PROSE, "three\n")
        git(repo, "commit", "-q", "-m", "docs: prose")
        check(git(repo, "merge", "--no-edit", "side").returncode != 0, "merging an unreviewed gate change must be refused")
        git(repo, "merge", "--abort")
        (repo / ".git/hooks/pre-merge-commit").rename(repo / ".git/hooks/pre-commit")

        broken = repo / ".git/gate-reviews/broken.json"
        broken.write_text("{", encoding="utf-8")
        check(gate(repo, "check").returncode == 0, "a broken record must not block an unrelated commit")
        stage(repo, HOOK, "seven\n")
        named = gate(repo, "check")
        check(named.returncode != 0 and "broken.json" in named.stderr and "Traceback" not in named.stderr, f"a broken record must be named, got {named.stderr!r}")
        broken.unlink()
        git(repo, "config", "diff.relative", "true")
        nested = subprocess.run([sys.executable, str(SCRIPT), "check"], cwd=repo / "backend-engineering-standard", env=CLEAN_ENV, capture_output=True)
        check(nested.returncode == 1, "running from a subfolder must still see the change")
        outside = subprocess.run([sys.executable, str(SCRIPT), "check"], cwd=tmp, env=CLEAN_ENV, capture_output=True)
        check(outside.returncode != 0, "a failing git command must not pass the gate")

    for failure in failures:
        print(f"FAIL {failure}")
    print(f"{checks - len(failures)}/{checks} passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
