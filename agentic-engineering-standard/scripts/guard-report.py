#!/usr/bin/env python3
from __future__ import annotations

import json
import os
import sys
from collections import Counter
from pathlib import Path


def label(line: str) -> tuple[str, str]:
    try:
        entry = json.loads(line)
        return str(entry["decision"]), str(entry["reason"])
    except (ValueError, KeyError, TypeError):
        return "unreadable", "damaged log line"


def main() -> int:
    folder = Path(os.environ.get("XDG_STATE_HOME") or Path.home() / ".local" / "state") / "agent-guard"
    logs = [path for name in ("decisions.old", "decisions.jsonl") if (path := folder / name).is_file()]
    counts = Counter(label(line) for path in logs for line in path.read_text(encoding="utf-8").splitlines())
    if not counts:
        print("guard.py has not refused anything yet")
    for (decision, reason), count in counts.most_common():
        print(f"{count:5}  {decision:5}  {reason}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
