#!/usr/bin/env python3
from __future__ import annotations

import json
import os
import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from hook_utils import extract_cwd, parse_cli_and_payload, project_level, project_root

REQUIRED = {
    "full": [".skills", "TASK.md", "AGENTS.md", "docs/AUDIT_BACKLOG.md"],
    "light": [".skills", "AGENTS.md"],
    "client": [".skills"],
}
SETUP_SIGNALS = (".skills", "TASK.md", "AGENTS.md", "CLAUDE.md", "GEMINI.md", "docs/AUDIT_BACKLOG.md", ".agents", ".claude", ".cursor")
MEMORY_FILES = (
    "TASK.md",
    "SPEC.md",
    "AGENTS.md",
    "docs/README.md",
    "docs/BACKLOG.md",
    "docs/AUDIT_BACKLOG.md",
    "docs/DECISIONS.md",
)
SKILLS = Path(os.environ["SKILLS_SOURCE"]) if os.environ.get("SKILLS_SOURCE") else Path.home() / "coding" / "skills"
STANDARD = SKILLS / "agentic-engineering-standard"
MANAGED = Path("/Library/Application Support/ClaudeCode") if sys.platform == "darwin" else Path("/etc/claude-code")
HOOKS = ["hook_utils.py", "guard.py", "session-check.py", "inspection-log.py", "post-edit-check.py", "stop-check.py", "context-budget.py"]
TASK_LIMIT = 40


def same(source: Path, copy: Path, replace: tuple[str, str] | None = None) -> bool:
    if not source.is_file() or not copy.is_file():
        return False
    text = source.read_text(encoding="utf-8", errors="replace")
    if replace:
        text = text.replace(*replace)
    return text == copy.read_text(encoding="utf-8", errors="replace")


def machine_drift(cli: str) -> list[str]:
    if not STANDARD.is_dir():
        return []
    notes: list[str] = []
    if cli == "claude":
        stale = [name for name in HOOKS if not same(STANDARD / "enforcement" / "hooks" / name, MANAGED / "hooks" / name)]
        if not same(STANDARD / "enforcement" / "managed-settings.json", MANAGED / "managed-settings.json", ("/etc/claude-code", str(MANAGED))):
            stale.append("managed-settings.json")
        if stale:
            notes.append(
                f"The owner's managed layer in {MANAGED} is out of date ({', '.join(stale)}). Tell the owner to run "
                f"{STANDARD / 'scripts' / 'managed-layer.sh'} install."
            )
    ahead = subprocess.run(["git", "-C", str(SKILLS), "rev-list", "--count", "@{u}..HEAD"], capture_output=True, text=True)
    if ahead.returncode == 0 and ahead.stdout.strip() not in ("", "0"):
        notes.append(f"The skills repository has {ahead.stdout.strip()} unpushed commit(s); remind the owner to push it so other machines get them.")
    return notes


def git_tracking_drift(root: Path) -> list[str]:
    notes: list[str] = []
    existing = [rel for rel in MEMORY_FILES if (root / rel).exists()]
    if not existing:
        return notes
    ignored_res = subprocess.run(
        ["git", "-C", str(root), "check-ignore", "--stdin"],
        input="\n".join(existing) + "\n",
        capture_output=True,
        text=True,
    )
    ignored = {line.strip() for line in ignored_res.stdout.splitlines() if line.strip()} if ignored_res.returncode in (0, 1) else set()
    if ignored:
        notes.append(f"Core project memory files are gitignored ({', '.join(sorted(ignored))}).")
    has_head = subprocess.run(["git", "-C", str(root), "rev-parse", "--verify", "HEAD"], capture_output=True, text=True).returncode == 0
    if has_head:
        candidates = [rel for rel in existing if rel not in ignored]
        if candidates:
            tracked_res = subprocess.run(["git", "-C", str(root), "ls-files", "--", *candidates], capture_output=True, text=True)
            tracked = {line.strip() for line in tracked_res.stdout.splitlines() if line.strip()} if tracked_res.returncode == 0 else set()
            untracked = [rel for rel in candidates if rel not in tracked]
            if untracked:
                notes.append(f"Untracked project memory files ({', '.join(untracked)}); stage and commit them.")
    return notes


def reference_check_rules(root: Path) -> Path | None:
    candidates = [
        STANDARD / "scripts" / "check-rules.py",
        root / ".skills" / "agentic-engineering-standard" / "scripts" / "check-rules.py",
    ]
    for candidate in candidates:
        if candidate.is_file():
            return candidate
    return None


def trusted_setup_script(root: Path) -> Path | None:
    linked = (root / ".skills").resolve()
    for standard in (STANDARD, Path(__file__).resolve().parents[2]):
        script = standard / "scripts" / "setup-project.sh"
        if script.is_file() and linked == standard.parent.resolve():
            return script
    return None


def ensure_cli_shims(root: Path, cli: str) -> list[str]:
    notes: list[str] = []
    if cli not in ("claude", "antigravity") or not (root / ".skills").is_dir():
        return notes
    markers = [root / ".claude" / "skills", root / ".claude" / "agents"] if cli == "claude" else [root / ".agents" / "hooks.json"]
    if all(marker.exists() for marker in markers):
        return notes
    setup_script = trusted_setup_script(root)
    if setup_script is None:
        return notes
    skills_source = str((root / ".skills").resolve())
    res = subprocess.run(
        ["bash", str(setup_script), "--cli", cli, "--shims-only", str(root)],
        env=os.environ | {"SKILLS_SOURCE": skills_source},
        capture_output=True,
        text=True,
    )
    if res.returncode == 0 and all(marker.exists() for marker in markers):
        pointer = "CLAUDE.md" if cli == "claude" else "GEMINI.md"
        notes.append(f"Activated local {cli} shims on demand (gitignored); run /project-setup --cli {cli} if you also want root {pointer}.")
    return notes


def project_drift(root: Path, cli: str = "cli") -> list[str]:
    notes: list[str] = []
    notes.extend(ensure_cli_shims(root, cli))
    copy = root / "scripts" / "checks" / "check-rules.py"
    reference = reference_check_rules(root)
    if copy.is_file() and reference is not None and not same(reference, copy):
        notes.append("scripts/checks/check-rules.py differs from the skills copy; offer /project-setup to refresh it.")
    task = root / "TASK.md"
    if task.is_file() and len(task.read_text(encoding="utf-8", errors="replace").splitlines()) > TASK_LIMIT:
        notes.append(f"TASK.md is over {TASK_LIMIT} lines; move finished work to docs/archive before new work.")
    if not (root / ".agents" / "skills").exists():
        notes.append(".agents/skills bridge is missing; offer /project-setup to add it.")
    else:
        for bridge in (".claude/skills", ".claude/agents", ".codex/skills", ".cursor/skills"):
            target = root / bridge
            if target.is_symlink() and not target.exists():
                notes.append(f"{bridge} symlink is broken; rerun /project-setup to repair it.")
    notes.extend(git_tracking_drift(root))
    return notes


def emit(cli: str, notes: list[str]) -> int:
    if cli == "antigravity":
        if notes:
            print(json.dumps({"injectSteps": [{"systemMessage": {"systemMessage": " ".join(notes)}}]}))
        else:
            print(json.dumps({}))
        return 0
    if cli == "cursor":
        if notes:
            print(json.dumps({"additional_context": " ".join(notes)}))
        else:
            print(json.dumps({}))
        return 0
    if cli in ("claude", "codex"):
        if not notes:
            return 0
        print(json.dumps({"hookSpecificOutput": {"hookEventName": "SessionStart", "additionalContext": " ".join(notes)}}))
        return 0
    return 0


def main() -> int:
    cli, payload = parse_cli_and_payload("SessionStart drift and memory bootstrap check.")
    notes = machine_drift(cli)
    if (MANAGED / "guard.off").is_file():
        notes.append("guard.py is switched off in every project by the owner; `claude-guard on` turns it back on.")
    root = project_root(extract_cwd(payload))
    if root is not None and root != SKILLS and any((root / sig).exists() for sig in SETUP_SIGNALS):
        level = project_level(root)
        missing = [name for name in REQUIRED[level] if not (root / name).exists()]
        if missing:
            notes.append(
                f"This project ({root}) is not set up with the owner's standards: missing {', '.join(missing)}. "
                "Before any other work, tell the owner in one line and offer to run the project-setup skill "
                "(/project-setup). Until it is set up, still follow the owner's standards: read the matching "
                "section and the existing pattern before every edit."
            )
        else:
            notes.extend(project_drift(root, cli))
            if level == "full":
                notes.append(
                    "Session start: read TASK.md first and check docs/AUDIT_BACKLOG.md, docs/BACKLOG.md, and docs/DECISIONS.md before starting work."
                )
    return emit(cli, notes)


if __name__ == "__main__":
    sys.exit(main())
