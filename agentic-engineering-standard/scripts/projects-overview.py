#!/usr/bin/env python3
from __future__ import annotations

import argparse
import os
import re
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

SCRIPTS = Path(__file__).resolve().parent
SKILLS = SCRIPTS.parents[1]
SIGNS = (".skills", "agent-setup.json", ".agents/setup.json")
SKIPPED = {"node_modules", "vendor", "dist", "build", "target", "venv"}
MAX_DEPTH = 5


def find_projects(base: Path) -> list[Path]:
    found: list[Path] = []
    for current, folders, _ in os.walk(base):
        here = Path(current)
        if here.resolve() == SKILLS or len(here.relative_to(base).parts) > MAX_DEPTH:
            folders.clear()
            continue
        if (here / ".git").exists():
            folders.clear()
            if any((here / sign).exists() for sign in SIGNS):
                found.append(here)
        folders[:] = sorted(name for name in folders if name not in SKIPPED and not name.startswith("."))
    return found


def section(report: str, title: str) -> list[str]:
    body = report.partition(f"\n{title} (")[2].partition("\n\n")[0]
    return [line.strip()[2:] for line in body.splitlines()[1:]]


def describe(base: Path, project: Path) -> tuple[bool, str]:
    result = subprocess.run(["bash", str(SCRIPTS / "setup-project.sh"), "--check", str(project)], capture_output=True, text=True)
    level = re.search(r"level: (\w+)", result.stdout)
    name = str(project.relative_to(base)) if project != base else project.name
    if level is None:
        return False, f"{name:36} check failed: {result.stderr.strip()[-200:]}"
    missing, advice = section(result.stdout, "Still missing"), section(result.stdout, "Recommended")
    updates = [item for item in section(result.stdout, "Owner actions") if item.startswith("Optional update")]
    state = f"missing {len(missing)}" if missing else "ready"
    lines = [f"{name:36} {level[1]:7} {state:11} {len(advice)} recommended, {len(updates)} outdated"]
    lines += [f"    missing: {item}" for item in missing[:5]]
    lines += [f"    outdated: {item.removeprefix('Optional update: ').split(' ', 1)[0]}" for item in updates]
    lines += [f"    exception: {item}" for item in section(result.stdout, "Allowed exceptions")]
    return not missing and result.returncode == 0, "\n".join(lines)


def main() -> int:
    parser = argparse.ArgumentParser(description="Show the setup level, gaps, outdated copies and exceptions of every project")
    parser.add_argument("folder", type=Path, nargs="?", default=Path.home() / "coding")
    base = parser.parse_args().folder.resolve()
    projects = find_projects(base)
    if not projects:
        print(f"No set-up projects found in {base}")
        return 0
    with ThreadPoolExecutor(max_workers=4) as pool:
        results = list(pool.map(lambda project: describe(base, project), projects))
    print("\n".join(text for _, text in results))
    return 0 if all(ready for ready, _ in results) else 1


if __name__ == "__main__":
    sys.exit(main())
