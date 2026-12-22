#!/usr/bin/env python3
import subprocess
import sys
import tempfile
from pathlib import Path

TEMPLATE = Path(__file__).resolve().parents[1] / "enforcement" / "templates" / "commit-msg"
SUBJECT_AT_LIMIT = "fix: " + "a" * 95

CASES = [
    ("plain subject", "fix: handle empty carts\n", True),
    ("scoped subject", "feat(api): add order export\n", True),
    ("breaking change marker", "feat(api)!: drop the old export\n", True),
    ("git comment lines ignored", "fix: handle empty carts\n\n# Changes to be committed:\n", True),
    ("exactly 100 characters", SUBJECT_AT_LIMIT, True),
    ("101 characters", SUBJECT_AT_LIMIT + "a", False),
    ("ends with a full stop", "fix: handle empty carts.\n", False),
    ("no type", "handle empty carts\n", False),
    ("unknown type", "wip: carts\n", False),
    ("missing space after the colon", "fix:handle empty carts\n", False),
    ("body", "fix: handle empty carts\n\nCarts could be empty.\n", False),
    ("co-author trailer", "fix: handle empty carts\n\nCo-Authored-By: A <a@example.com>\n", False),
    ("empty", "\n", False),
    ("long merge subject", "Merge branch '" + "a" * 100 + "'\n", True),
    ("long revert subject", 'Revert "' + SUBJECT_AT_LIMIT + '"\n', True),
    ("long fixup subject", "fixup! " + SUBJECT_AT_LIMIT + "\n", True),
]


def main() -> int:
    failures: list[str] = []
    with tempfile.TemporaryDirectory() as tmp:
        message = Path(tmp) / "message"
        for label, text, accepted in CASES:
            message.write_text(text, encoding="utf-8")
            result = subprocess.run(["bash", str(TEMPLATE), str(message)], capture_output=True, text=True)
            if (result.returncode == 0) != accepted:
                failures.append(f"{label}: want accepted={accepted} got exit={result.returncode}")
    for failure in failures:
        print(f"FAIL {failure}")
    print(f"{len(CASES) - len(failures)}/{len(CASES)} passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
