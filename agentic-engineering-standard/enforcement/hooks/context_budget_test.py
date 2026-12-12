#!/usr/bin/env python3
import json
import subprocess
import sys
import tempfile
from pathlib import Path

HOOK = Path(__file__).with_name("context-budget.py")


def run_hook(payload: dict, max_bytes: int = 200) -> dict:
    res = subprocess.run(
        [sys.executable, str(HOOK), "--cli=antigravity", "--max-bytes", str(max_bytes)],
        input=json.dumps(payload),
        capture_output=True,
        text=True,
        check=True,
    )
    return json.loads(res.stdout)


def main() -> int:
    failures: list[str] = []
    checks = 0

    def check(cond: bool, msg: str) -> None:
        nonlocal checks
        checks += 1
        if not cond:
            failures.append(msg)

    with tempfile.TemporaryDirectory() as tmp:
        base = Path(tmp)
        tr = base / "transcript.jsonl"
        art = base / "artifacts"
        tr.write_text(json.dumps({"type": "PLANNER_RESPONSE", "content": "ok"}) + "\n")

        small = run_hook({"invocationNum": 0, "conversationId": "c1", "transcriptPath": str(tr), "artifactDirectoryPath": str(art)}, max_bytes=200)
        check(small == {"injectSteps": [], "terminationBehavior": ""}, f"small transcript must not inject: {small!r}")

        tr.write_text(json.dumps({"type": "PLANNER_RESPONSE", "content": "x" * 300}) + "\n")
        mid_turn = run_hook({"invocationNum": 2, "conversationId": "c1", "transcriptPath": str(tr), "artifactDirectoryPath": str(art)}, max_bytes=200)
        check(mid_turn == {"injectSteps": [], "terminationBehavior": ""}, f"invocationNum != 0 must not inject: {mid_turn!r}")

        first = run_hook({"invocationNum": 0, "conversationId": "c1", "transcriptPath": str(tr), "artifactDirectoryPath": str(art)}, max_bytes=200)
        check(len(first["injectSteps"]) == 1 and "Context budget notice" in first["injectSteps"][0]["systemMessage"]["systemMessage"], f"over-budget first call must inject: {first!r}")

        second = run_hook({"invocationNum": 0, "conversationId": "c1", "transcriptPath": str(tr), "artifactDirectoryPath": str(art)}, max_bytes=200)
        check(second == {"injectSteps": [], "terminationBehavior": ""}, f"repeat in same cycle must debounce: {second!r}")

        tr.write_text(
            json.dumps({"type": "PLANNER_RESPONSE", "content": "x" * 300}) + "\n"
            + json.dumps({"type": "COMPACTION"}) + "\n"
            + json.dumps({"type": "PLANNER_RESPONSE", "content": "fresh"}) + "\n"
        )
        post_compact = run_hook({"invocationNum": 0, "conversationId": "c1", "transcriptPath": str(tr), "artifactDirectoryPath": str(art)}, max_bytes=200)
        check(post_compact == {"injectSteps": [], "terminationBehavior": ""}, f"fresh post-compaction slice must reset size: {post_compact!r}")

    for failure in failures:
        print(f"FAIL {failure}")
    print(f"{checks - len(failures)}/{checks} passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
