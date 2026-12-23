#!/usr/bin/env python3
import re
import sys
from pathlib import Path

SKILLS_ROOT = Path(__file__).resolve().parents[2]
STANDARD = SKILLS_ROOT / "agentic-engineering-standard"
CHECKSUM = "5bc41815076e6ed6ef8fbecc9d9b75bcae31f39029ceb55da08086315316e3ba"
ASSET = "gitleaks_8.21.2_linux_x64.tar.gz"


def has_full_commit_pin(text: str) -> bool:
    actions = re.findall(r"^\s+-\s+uses:\s+(\S+)", text, re.MULTILINE)
    return bool(actions) and all(re.fullmatch(r".+@[0-9a-f]{40}", action) for action in actions)


def has_verified_archive(text: str) -> bool:
    download = text.find(ASSET)
    verify = text.find(CHECKSUM)
    extract = text.find("tar -x")
    return (
        download >= 0
        and verify > download
        and extract > verify
        and "sha256sum --check" in text
        and "gitleaks git" in text
    )


def subagent_checks(standard: Path) -> list[tuple[str, bool]]:
    agents_dir = standard / "agents"
    expected = ("standards-reviewer.md", "codebase-researcher.md", "runtime-qa-verifier.md")
    checks: list[tuple[str, bool]] = [
        (f"subagent {name} exists", (agents_dir / name).is_file())
        for name in expected
    ]
    for name in expected:
        path = agents_dir / name
        if not path.is_file():
            continue
        text = path.read_text(encoding="utf-8")
        stem = path.stem
        checks.extend([
            (f"{name} declares matching frontmatter name", f"\nname: {stem}\n" in text and text.startswith("---\n")),
            (f"{name} declares description and tools", "\ndescription: " in text and "\ntools: " in text),
            (f"{name} forbids editing or committing files", "NEVER edit" in text and "commit" in text),
            (f"{name} enforces sliced reading <= 150 lines", "150" in text),
            (f"{name} enforces honest NOT VERIFIED/NOT RUN reporting", "NOT VERIFIED" in text or "NOT RUN" in text),
        ])
    qa_path = agents_dir / "runtime-qa-verifier.md"
    if qa_path.is_file():
        qa_text = qa_path.read_text(encoding="utf-8")
        checks.extend([
            ("runtime-qa-verifier forbids real DB migrations", "NEVER run real DB migrations" in qa_text),
            ("runtime-qa-verifier enforces PID cleanup", "PID" in qa_text and "pkill -f" in qa_text),
            ("runtime-qa-verifier checks 5 UI states and 320px", "Five view states" in qa_text and "320px" in qa_text),
            ("runtime-qa-verifier checks 404 isolation", "404" in qa_text and "403" in qa_text),
        ])
    review_gate = (standard / "scripts/review-gate.py").read_text(encoding="utf-8")
    managed = (standard / "enforcement/managed-settings.json").read_text(encoding="utf-8")
    checks.extend([
        ("managed-settings asks before edits to the reviewers and review-gate.py", all(f"{tool}(**/agentic-engineering-standard/{path})" in managed for tool in ("Edit", "Write") for path in ("agents/**", "scripts/review-gate.py"))),
        ("review-gate.py needs a review of changes to agentic-engineering-standard/agents", '"agentic-engineering-standard/agents/' in review_gate),
        ("quality-loop skill exists with cross-CLI dispatch", (standard.parent / "quality-loop" / "SKILL.md").is_file()),
    ])
    return checks


def main() -> int:
    template = (STANDARD / "enforcement/ci/verify.yml").read_text()
    shared = (SKILLS_ROOT / ".github/workflows/verify.yml").read_text()
    gitlab = (STANDARD / "enforcement/ci/gitlab-ci.yml").read_text()
    bitbucket = (STANDARD / "enforcement/ci/bitbucket-pipelines.yml").read_text()
    jenkins = (STANDARD / "enforcement/ci/Jenkinsfile").read_text()
    checks = [
        ("GitHub template has read-only token permissions", "permissions:\n  contents: read" in template),
        ("GitHub template pins checkout by commit", has_full_commit_pin(template)),
        ("GitHub template verifies Gitleaks before extracting", has_verified_archive(template)),
        ("GitHub Toolchain placeholder is quoted", "run: 'echo \"REPLACE_WITH_TOOLCHAIN:" in template),
        ("shared workflow has read-only token permissions", "permissions:\n  contents: read" in shared),
        ("shared workflow pins checkout by commit", has_full_commit_pin(shared)),
        ("shared workflow verifies Gitleaks before extracting", has_verified_archive(shared)),
        ("shared workflow installs a pinned semgrep before the checks", re.search(r"pipx install semgrep==\d+\.\d+\.\d+\n(?:.*\n)*.*check-skills\.sh", shared) is not None),
        ("GitLab pins Gitleaks to a release", "gitleaks/gitleaks:v8.21.2" in gitlab),
        ("Bitbucket verifies Gitleaks before extracting", has_verified_archive(bitbucket)),
        ("Jenkins verifies Gitleaks before extracting", has_verified_archive(jenkins)),
        *subagent_checks(STANDARD),
    ]
    failures = [name for name, passed in checks if not passed]
    for failure in failures:
        print(f"FAIL {failure}")
    print(f"{len(checks) - len(failures)}/{len(checks)} passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
