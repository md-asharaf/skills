from __future__ import annotations

import os
import re
from pathlib import Path

from rule_exceptions import SKIP_DIRS, allowed

DOCS_ROOT = {"README.md", "BACKLOG.md", "AUDIT_BACKLOG.md", "DECISIONS.md", "designs", "reports", "archive"}
AUDIT_TYPES = {"FIX", "VERIFY", "DECIDE", "WATCH"}
TASK_SECTIONS = ["## 1. Goal", "## 2. Active Task", "## 3. Queued Tasks", "## 4. Waiting on User / Blockers"]
AGENT_FILE_NAMES = {"AGENTS.md", "CLAUDE.md", "GEMINI.md"}
AT_INCLUDE = re.compile(r"^\s*@(?:(?:\[[^\]]*\]\(([^)]+)\))|(\S+))\s*$")
LARGE_INLINE_TARGET = re.compile(r"(?:^|/)[^/\s]+/SKILL\.md$")
GEMINI_MAX_BYTES, CODEX_MAX_BYTES, CLAUDE_MAX_BYTES, ANTIGRAVITY_MAX_TOKENS = 24000, 32768, 40000, 18000
TOKEN_PIECES = re.compile(r"[A-Z]?[a-z]+|[A-Z]+(?=[A-Z][a-z]|\b)|[0-9]+|[^\w\s]")


def check_task(root: Path, task_max: int) -> list[str]:
    task = root / "TASK.md"
    if not task.is_file():
        return []
    lines = task.read_text(encoding="utf-8", errors="replace").splitlines()
    problems = [f"TASK.md: {len(lines)} lines, the limit is {task_max} (move done work to docs/archive)"] if len(lines) > task_max else []
    problems += [f"TASK.md: missing section '{section}'" for section in TASK_SECTIONS if section not in lines]
    return problems


def iter_agent_files(root: Path) -> list[Path]:
    found: list[Path] = []
    for current, dirs, files in os.walk(root):
        current_path = Path(current)
        dirs[:] = sorted(d for d in dirs if d not in SKIP_DIRS and not (d == "skills" and current_path.name in {".agents", ".claude", ".codex", ".cursor"}))
        for name in sorted(files):
            path = current_path / name
            rel = path.relative_to(root)
            is_agents_rule = len(rel.parts) >= 3 and rel.parts[-3:-1] == (".agents", "rules") and path.suffix == ".md"
            if (
                name in AGENT_FILE_NAMES
                or rel.as_posix() == ".github/copilot-instructions.md"
                or (rel.parts[:2] == (".cursor", "rules") and path.suffix == ".mdc")
                or is_agents_rule
            ):
                found.append(path)
    return found


def collect_expanded(root: Path, path: Path, seen: set[Path]) -> tuple[list[str], list[tuple[int, str]]]:
    resolved = path.resolve()
    if resolved in seen or not path.is_file():
        return [], []
    seen.add(resolved)
    raw = path.read_text(encoding="utf-8", errors="replace")
    chunks = [raw]
    bad_includes: list[tuple[int, str]] = []
    in_fence = False
    for number, line in enumerate(raw.splitlines(), 1):
        if line.lstrip().startswith("```"):
            in_fence = not in_fence
            continue
        if in_fence or not (match := AT_INCLUDE.match(line)):
            continue
        target_text = (match.group(1) or match.group(2) or "").strip()
        if LARGE_INLINE_TARGET.search(target_text):
            bad_includes.append((number, target_text))
        candidate = (path.parent / target_text).resolve()
        if candidate.is_file() and (candidate.is_relative_to(root) or ".skills" in target_text):
            sub_chunks, sub_bad = collect_expanded(root, candidate, seen)
            chunks.extend(sub_chunks)
            bad_includes.extend(sub_bad)
    return chunks, bad_includes


def estimate_tokens(text: str) -> int:
    byte_estimate = (len(text.encode("utf-8")) * 2 + 6) // 7
    return max(byte_estimate, len(TOKEN_PIECES.findall(text)))


def is_always_on_antigravity_rule(path: Path) -> bool:
    if path.name in ("AGENTS.md", "GEMINI.md"):
        return True
    if path.parent.name != "rules" or path.parent.parent.name != ".agents":
        return False
    lines = path.read_text(encoding="utf-8", errors="replace").splitlines()
    if not lines or lines[0].strip() != "---":
        return True
    for line in lines[1:]:
        if line.strip() == "---":
            break
        match = re.match(r"^\s*trigger\s*:\s*(\S+)", line)
        if match and match.group(1).strip("'\"") in ("model_decision", "manual", "glob"):
            return False
    return True


def check_agent_files(root: Path, agents_max: int, allow: list[str]) -> list[str]:
    problems: list[str] = []
    files, raw_sizes, agy_seen, agy_tokens = iter_agent_files(root), {}, set(), 0
    for path in files:
        relative = path.relative_to(root).as_posix()
        size = path.stat().st_size
        raw_sizes[path] = size
        raw_limit = GEMINI_MAX_BYTES if path.name == "GEMINI.md" else (CLAUDE_MAX_BYTES if path.name == "CLAUDE.md" else agents_max)
        if not allowed(relative, "agent-size", allow) and size > raw_limit:
            problems.append(f"{relative}: {size} bytes, the limit is {raw_limit} (move details to docs/ or pointer links)")
        chunks, bad_includes = collect_expanded(root, path, set())
        expanded = sum(len(chunk.encode("utf-8")) for chunk in chunks)
        for line, target in bad_includes:
            if not allowed(relative, "agent-inline", allow):
                problems.append(f"{relative}:{line} oversized-inline-import: '{target}' must be a path pointer, not an @ inline expansion")
        for fname, limit, label in (("GEMINI.md", GEMINI_MAX_BYTES, "Antigravity"), ("CLAUDE.md", CLAUDE_MAX_BYTES, "Claude Code")):
            if path.name == fname and expanded > limit and not allowed(relative, "agent-size", allow):
                problems.append(f"{relative}: expanded size {expanded} bytes exceeds {label} limit {limit}")
        if is_always_on_antigravity_rule(path) and not allowed(relative, "agent-size", allow):
            agy_chunks, _ = collect_expanded(root, path, agy_seen)
            agy_tokens += sum(estimate_tokens(chunk) for chunk in agy_chunks)
    if agy_tokens > ANTIGRAVITY_MAX_TOKENS:
        problems.append(f"Antigravity aggregate rules total ~{agy_tokens} tokens, exceeding {ANTIGRAVITY_MAX_TOKENS}-token budget")
    problems.extend(check_agents_chain_limits(root, files, raw_sizes, allow))
    return problems


def check_agents_chain_limits(root: Path, files: list[Path], raw_sizes: dict[Path, int], allow: list[str]) -> list[str]:
    problems: list[str] = []
    for path in files:
        if path.name != "AGENTS.md" or allowed(rel := path.relative_to(root).as_posix(), "agent-size", allow):
            continue
        chain_bytes, cursor = 0, path.parent
        while True:
            chain_bytes += raw_sizes.get(cursor / "AGENTS.md", 0)
            if cursor == root:
                break
            cursor = cursor.parent
        if chain_bytes > CODEX_MAX_BYTES:
            problems.append(f"{rel}: cumulative AGENTS.md chain is {chain_bytes} bytes, exceeding Codex limit {CODEX_MAX_BYTES}")
    return problems


def check_audit_backlog(root: Path, audit: Path) -> list[str]:
    problems: list[str] = []
    text = audit.read_text(encoding="utf-8", errors="replace")
    if "## Counts" not in text:
        problems.append("docs/AUDIT_BACKLOG.md: missing '## Counts'")
    counts = {kind: 0 for kind in AUDIT_TYPES}
    for number, row in enumerate(text.splitlines(), 1):
        cells = [cell.strip() for cell in row.strip().strip("|").split("|")]
        if row.startswith("|") and len(cells) > 1 and re.fullmatch(r"[A-Z]+-?\d+", cells[0]):
            if cells[1] not in AUDIT_TYPES:
                problems.append(f"docs/AUDIT_BACKLOG.md:{number} type '{cells[1]}' is not one of FIX, VERIFY, DECIDE, WATCH")
            else:
                counts[cells[1]] += 1
    counts_line = next((line for line in text.splitlines() if line.startswith("- FIX:")), None)
    count_match = re.fullmatch(r"- FIX: (\d+) \| VERIFY: (\d+) \| DECIDE: (\d+) \| WATCH: (\d+) \| Total: (\d+)", counts_line or "")
    if counts_line is None or count_match is None:
        problems.append("docs/AUDIT_BACKLOG.md: invalid or missing count line")
        return problems
    reported = dict(zip(("FIX", "VERIFY", "DECIDE", "WATCH"), map(int, count_match.groups()[:4])))
    total = sum(counts.values())
    if reported != counts or int(count_match.group(5)) != total:
        problems.append("docs/AUDIT_BACKLOG.md: Counts do not match the open items table")
    task = root / "TASK.md"
    task_count = re.search(r"Open items \((\d+)\)", task.read_text(encoding="utf-8", errors="replace")) if task.is_file() else None
    if task_count and int(task_count.group(1)) != total:
        problems.append(f"TASK.md: open-item count {task_count.group(1)} does not match AUDIT_BACKLOG.md count {total}")
    return problems


def check_docs(root: Path, allow: list[str]) -> list[str]:
    docs = root / "docs"
    if not docs.is_dir():
        return []
    problems = [
        f"docs/{e.name}: not allowed at the docs root (process-git-memory.md)"
        for e in docs.iterdir()
        if e.name not in DOCS_ROOT and not e.name.startswith(".") and not allowed(f"docs/{e.name}", "docs", allow)
    ]
    for sub, pat, msg in (
        ("archive", r"COMPLETED_\d{4}_\d{2}\.md|\..*", "archive files are COMPLETED_YYYY_MM.md"),
        ("reports", r"\d{4}_\d{2}_[a-z0-9_-]+\.md|benchmarks|\..*", "reports are YYYY_MM_<topic>.md"),
    ):
        for e in (docs / sub).glob("*") if (docs / sub).is_dir() else []:
            if not re.fullmatch(pat, e.name):
                problems.append(f"docs/{sub}/{e.name}: {msg}")
    if (audit := docs / "AUDIT_BACKLOG.md").is_file():
        problems.extend(check_audit_backlog(root, audit))
    if (decisions := docs / "DECISIONS.md").is_file():
        for num, row in enumerate(decisions.read_text(encoding="utf-8", errors="replace").splitlines(), 1):
            if row.startswith("## ") and not re.match(r"## ADR-\d{3,}: .+? \(\d{4}-\d{2}-\d{2}\)\s*$", row):
                problems.append(f"docs/DECISIONS.md:{num} headings are '## ADR-NNN: <title> (YYYY-MM-DD)'")
    return problems


def should_check_memory(root: Path, explicit_files: list[Path]) -> tuple[bool, bool, bool]:
    rels = [p.resolve().relative_to(root.resolve()) for p in explicit_files]
    run_task = any(rel.as_posix() == "TASK.md" for rel in rels)
    run_agents = any(
        p.name in AGENT_FILE_NAMES or rel.as_posix() == ".github/copilot-instructions.md" or rel.parts[:2] in ((".agents", "rules"), (".cursor", "rules"))
        for p, rel in zip(explicit_files, rels)
    )
    return run_task, run_task or any(rel.parts[:1] == ("docs",) for rel in rels), run_agents
