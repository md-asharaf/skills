#!/usr/bin/env python3
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path

HOOK = Path(__file__).with_name("inspection-log.py")

LOG = "### Primary Source Inspection Log\n- Pattern: `src/jobs/send-email.job.ts`"
HEADING_ONLY = "Primary Source Inspection Log: done"


def assistant(text: str) -> dict:
    return {"type": "assistant", "message": {"content": [{"type": "text", "text": text}]}}


def thinking(text: str) -> dict:
    return {"type": "assistant", "message": {"content": [{"type": "thinking", "thinking": text}]}}


def agy_planner(content: str, thinking_text: str = "") -> dict:
    return {"source": "MODEL", "type": "PLANNER_RESPONSE", "content": content, "thinking": thinking_text}


BOUNDARY = {"type": "system", "subtype": "compact_boundary"}

CASES = [
    ("no log yet", [assistant("Starting.")], "src/a.ts", "deny"),
    ("log written", [assistant(LOG)], "src/a.ts", "allow"),
    ("heading without a file", [assistant(HEADING_ONLY)], "src/a.ts", "deny"),
    ("log only in thinking", [thinking(LOG)], "src/a.ts", "deny"),
    ("log before compaction", [assistant(LOG), BOUNDARY], "src/a.ts", "deny"),
    ("log after compaction", [assistant(LOG), BOUNDARY, assistant(LOG)], "src/a.ts", "allow"),
    ("docs edit", [assistant("x")], "docs/notes.md", "allow"),
    ("config edit", [assistant("x")], "package.json", "allow"),
    ("python edit", [assistant("x")], "app/main.py", "deny"),
    ("outside a repository", [assistant("x")], "OUTSIDE", "allow"),
    ("retry after the reminder", [assistant("x")], "src/a.ts", "allow-on-retry"),
]


def run(
    entries: list[dict],
    relative: str,
    attempts: int = 1,
    cli: str | None = None,
    full_entries: list[dict] | None = None,
    relative_target: bool = False,
    omit_transcript: bool = False,
) -> str:
    with tempfile.TemporaryDirectory() as repo, tempfile.TemporaryDirectory() as outside, tempfile.TemporaryDirectory() as home:
        (Path(repo) / ".git").mkdir()
        transcript = Path(repo) / "transcript.jsonl"
        transcript.write_text("\n".join(json.dumps(entry) for entry in entries) + "\n")
        if full_entries is not None:
            (Path(repo) / "transcript_full.jsonl").write_text("\n".join(json.dumps(entry) for entry in full_entries) + "\n")
        target = Path(outside) / "a.ts" if relative == "OUTSIDE" else Path(repo) / relative
        arg_path = relative if relative_target else str(target)
        if cli == "antigravity":
            payload: dict = {
                "conversationId": "c1",
                "cwd": repo,
                "toolCall": {"name": "edit_file", "args": {"Path": arg_path}},
            }
            if not omit_transcript:
                payload["transcriptPath"] = str(transcript)
        elif cli == "cursor":
            payload = {
                "conversation_id": "c1",
                "cwd": repo,
                "tool_name": "StrReplace",
                "tool_input": {"file_path": arg_path},
            }
            if not omit_transcript:
                payload["transcript_path"] = str(transcript)
        elif cli == "codex":
            payload = {
                "session_id": "x1",
                "cwd": repo,
                "tool_name": "Edit",
                "tool_input": {"file_path": arg_path},
            }
            if not omit_transcript:
                payload["transcript_path"] = str(transcript)
        else:
            payload = {"session_id": "s1", "cwd": repo, "tool_name": "Edit", "tool_input": {"file_path": arg_path}}
            if not omit_transcript:
                payload["transcript_path"] = str(transcript)
        cmd = [sys.executable, str(HOOK)]
        if cli is not None:
            cmd.append(f"--cli={cli}")
        decision = ""
        for _ in range(attempts):
            result = subprocess.run(cmd, input=json.dumps(payload), capture_output=True, text=True, env={**os.environ, "HOME": home})
            if cli == "antigravity":
                if result.returncode != 0:
                    raise AssertionError(f"antigravity exit={result.returncode} stderr={result.stderr!r}")
                decision = json.loads(result.stdout)["decision"]
            elif cli == "cursor":
                if result.returncode != 0:
                    raise AssertionError(f"cursor exit={result.returncode} stderr={result.stderr!r}")
                decision = json.loads(result.stdout)["permission"]
            elif cli == "codex":
                if result.returncode == 0 and not result.stdout.strip() and not result.stderr.strip():
                    decision = "allow"
                elif result.returncode == 2 and result.stderr.strip():
                    decision = "deny"
                else:
                    raise AssertionError(f"codex exit={result.returncode} out={result.stdout!r} err={result.stderr!r}")
            else:
                if result.returncode != 0:
                    raise AssertionError(f"claude exit={result.returncode} stderr={result.stderr!r}")
                decision = json.loads(result.stdout)["hookSpecificOutput"]["permissionDecision"] if result.stdout.strip() else "allow"
        return decision


def main() -> int:
    failures = []
    for name, entries, path, expected in CASES:
        actual = run(entries, path, 2) if expected == "allow-on-retry" else run(entries, path)
        if actual != expected.removesuffix("-on-retry"):
            failures.append((name, expected, actual))
    multi_cases = [
        ("antigravity planner missing log", [agy_planner("Starting.", LOG)], None, "src/a.ts", 1, "antigravity", False, False, "deny"),
        ("antigravity planner retry allowed", [agy_planner("Starting.")], None, "src/a.ts", 2, "antigravity", False, False, "allow"),
        ("antigravity planner log present", [agy_planner(LOG)], None, "src/a.ts", 1, "antigravity", False, False, "allow"),
        ("antigravity full transcript fallback", [agy_planner("truncated...")], [agy_planner(LOG)], "src/a.ts", 1, "antigravity", False, False, "allow"),
        ("antigravity relative path resolves against cwd", [agy_planner("Starting.")], None, "src/a.ts", 1, "antigravity", True, False, "deny"),
        ("cursor strreplace missing log", [assistant("Starting.")], None, "src/a.ts", 1, "cursor", False, False, "deny"),
        ("cursor strreplace log present", [assistant(LOG)], None, "src/a.ts", 1, "cursor", False, False, "allow"),
        ("cursor without transcript reminds once", [], None, "src/a.ts", 1, "cursor", False, True, "deny"),
        ("cursor without transcript allows retry", [], None, "src/a.ts", 2, "cursor", False, True, "allow"),
        ("codex missing log exits 2", [assistant("Starting.")], None, "src/a.ts", 1, "codex", False, False, "deny"),
        ("codex log present exits 0", [{"type": "item.completed", "item": {"type": "agent_message", "text": LOG}}], None, "src/a.ts", 1, "codex", False, False, "allow"),
        ("notebook edit without log denies", [assistant("Starting.")], None, "nb/eda.ipynb", 1, None, False, False, "deny"),
        ("codex without transcript reminds once then allows", [], None, "src/a.ts", 2, "codex", False, True, "allow"),
    ]
    for name, entries, full_entries, path, attempts, cli, rel_flag, omit_flag, expected in multi_cases:
        actual = run(entries, path, attempts, cli=cli, full_entries=full_entries, relative_target=rel_flag, omit_transcript=omit_flag)
        if actual != expected:
            failures.append((name, expected, actual))
    with tempfile.TemporaryDirectory() as repo, tempfile.TemporaryDirectory() as home:
        (Path(repo) / ".git").mkdir()
        tr = Path(repo) / "transcript.jsonl"
        tr.write_text('{"source":"MODEL","type":"PLANNER_RESPONSE","content":"ok"}\n')
        res = subprocess.run(
            [sys.executable, str(HOOK), "--cli=antigravity"],
            input=json.dumps({"conversationId": "area-be", "cwd": repo, "transcriptPath": str(tr), "toolCall": {"name": "edit_file", "args": {"Path": f"{repo}/apps/api/orders.repository.ts"}}}),
            capture_output=True,
            text=True,
            env={**os.environ, "HOME": home},
        )
        reason = json.loads(res.stdout).get("reason", "")
        if "backend-engineering-standard" not in reason:
            failures.append(("backend target hints backend standard", "backend-engineering-standard", reason))
        res_fe = subprocess.run(
            [sys.executable, str(HOOK), "--cli=antigravity"],
            input=json.dumps({"conversationId": "area-fe", "cwd": repo, "transcriptPath": str(tr), "toolCall": {"name": "edit_file", "args": {"Path": f"{repo}/apps/web/OrderCard.tsx"}}}),
            capture_output=True,
            text=True,
            env={**os.environ, "HOME": home},
        )
        reason_fe = json.loads(res_fe.stdout).get("reason", "")
        if "frontend-engineering-standard" not in reason_fe:
            failures.append(("frontend target hints frontend standard", "frontend-engineering-standard", reason_fe))
        tr_be_only = Path(repo) / "tr_be.jsonl"
        tr_be_only.write_text(json.dumps(agy_planner("### Primary Source Inspection Log\n- Read: `.skills/backend-engineering-standard/rules/db-set-based-queries.md`\n- Pattern: `apps/api/orders.repository.ts`")) + "\n")
        res_switch = subprocess.run(
            [sys.executable, str(HOOK), "--cli=antigravity"],
            input=json.dumps({"conversationId": "area-switch", "cwd": repo, "transcriptPath": str(tr_be_only), "toolCall": {"name": "edit_file", "args": {"Path": f"{repo}/apps/web/NewCard.tsx"}}}),
            capture_output=True,
            text=True,
            env={**os.environ, "HOME": home},
        )
        dec_switch = json.loads(res_switch.stdout)
        if dec_switch.get("decision") != "deny" or "frontend-engineering-standard" not in dec_switch.get("reason", ""):
            failures.append(("switching from backend log to frontend target must re-prompt frontend standard", "deny frontend-engineering-standard", str(dec_switch)))
        shell_cases = [
            ("claude bash sed -i denies without log", None, {"session_id": "sh-sed", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "sed -i 's/a/b/' src/a.ts"}}, "deny", ""),
            ("claude bash python open w denies and hints backend", None, {"session_id": "sh-py", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "python3 -c \"open('apps/api/orders.ts','w').write('x')\""}}, "deny", "backend-engineering-standard"),
            ("claude bash heredoc redirect denies and hints frontend", None, {"session_id": "sh-heredoc", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "cat <<'EOF' > apps/web/Card.tsx\nexport {};\nEOF"}}, "deny", "frontend-engineering-standard"),
            ("antigravity run_command redirect denies without log", "antigravity", {"conversationId": "sh-agy", "cwd": repo, "transcriptPath": str(tr), "toolCall": {"name": "run_command", "args": {"CommandLine": "printf 'x' > src/a.ts"}}}, "deny", ""),
            ("cursor shell tee denies without log", "cursor", {"conversation_id": "sh-cur", "cwd": repo, "transcript_path": str(tr), "hook_event_name": "beforeShellExecution", "command": "tee src/a.ts"}, "deny", ""),
            ("claude bash read command allowed without log", None, {"session_id": "sh-read", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "rg open src/a.ts && git status -s"}}, "allow", ""),
            ("claude bash redirect to /dev/null or /tmp allowed", None, {"session_id": "sh-tmp", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "echo x > /tmp/out.ts && pytest > /dev/null && echo hi > notes.txt"}}, "allow", ""),
            ("running a script into a log is not an edit", None, {"session_id": "sh-run", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "bash scripts/run.sh > out.log 2>&1"}}, "allow", ""),
            ("reading code into a text file is not an edit", None, {"session_id": "sh-cat", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "cat src/a.ts > notes.txt"}}, "allow", ""),
            ("redirect into quoted code file denies", None, {"session_id": "sh-quoted", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "cat notes.txt > 'src/a.ts'"}}, "deny", ""),
            ("write after cd out of the repository allowed", None, {"session_id": "sh-cd-out", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": f"cd {home} && printf x > src/a.ts"}}, "allow", ""),
            ("write after cd to a variable outside allowed", None, {"session_id": "sh-cd-var", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": f"S={home}\ncd $S\nprintf x > src/a.ts"}}, "allow", ""),
            ("write after cd inside the repository denies", None, {"session_id": "sh-cd-in", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "cd src && printf x > a.ts"}}, "deny", ""),
            ("write after a subshell cd denies", None, {"session_id": "sh-cd-sub", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": f"(cd {home} && ls) && printf x > src/a.ts"}}, "deny", ""),
            ("write after cd to an unknown variable denies", None, {"session_id": "sh-cd-unknown", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "cd $UNKNOWN && printf x > src/a.ts"}}, "deny", ""),
            ("code write still seen 1", None, {"session_id": "seen-1", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "ROOT=$(git rev-parse --show-toplevel); echo x > $ROOT/scripts/a.py"}}, "deny", ""),
            ("code write still seen 2", None, {"session_id": "seen-2", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "cd /tmp; ls; cd -; echo x > src/a.py"}}, "deny", ""),
            ("code write still seen 3", None, {"session_id": "seen-3", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "pushd /tmp; popd; echo x > src/a.py"}}, "deny", ""),
            ("code write still seen 4", None, {"session_id": "seen-4", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "cd /tmp && ls && cd \"$OLDPWD\" && echo x > src/a.py"}}, "deny", ""),
            ("code write still seen 5", None, {"session_id": "seen-5", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "cd /tmp; cd $(git rev-parse --show-toplevel); echo x > src/a.py"}}, "deny", ""),
            ("code write still seen 6", None, {"session_id": "seen-6", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "bash -c 'cd /tmp'; echo x > src/a.py"}}, "deny", ""),
            ("code write still seen 7", None, {"session_id": "seen-7", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "x=`cd /tmp; pwd`; echo x > src/a.py"}}, "deny", ""),
            ("code write still seen 8", None, {"session_id": "seen-8", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "(true; cd /tmp); echo x > src/a.py"}}, "deny", ""),
            ("code write still seen 9", None, {"session_id": "seen-9", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "false && cd /tmp; echo x > src/a.py"}}, "deny", ""),
            ("code write still seen 10", None, {"session_id": "seen-10", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "cd /tmp | true; echo x > src/a.py"}}, "deny", ""),
            ("code write still seen 11", None, {"session_id": "seen-11", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "cd /tmp & echo x > src/a.py"}}, "deny", ""),
            ("code write still seen 12", None, {"session_id": "seen-12", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "python3 - <<'PY'\nopen('scripts/a.py','w').write('x')\nPY\ncd /tmp"}}, "deny", ""),
            ("code write still seen 13", None, {"session_id": "seen-13", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "echo x > \"app/(shop)/page.tsx\""}}, "deny", ""),
            ("code write still seen 14", None, {"session_id": "seen-14", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "echo x > \"my dir/a.py\""}}, "deny", ""),
            ("code write still seen 15", None, {"session_id": "seen-15", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "echo x > src/my\\ file.py"}}, "deny", ""),
            ("code write still seen again 1", None, {"session_id": "again-1", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "echo \">\" > src/a.py \"tail\""}}, "deny", ""),
            ("code write still seen again 2", None, {"session_id": "again-2", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "echo \"<br>\" > src/a.tsx \"x\""}}, "deny", ""),
            ("code write still seen again 3", None, {"session_id": "again-3", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "node -e \"a=>1\" > src/a.js \"x\""}}, "deny", ""),
            ("code write still seen again 4", None, {"session_id": "again-4", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "cd /tmp && sleep 1 & echo x > src/a.py"}}, "deny", ""),
            ("code write still seen again 5", None, {"session_id": "again-5", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "cd /tmp && ls &\nsed -i s/a/b/ src/a.py"}}, "deny", ""),
            ("code write still seen again 6", None, {"session_id": "again-6", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "cd /nonexistent-dir; echo x > src/a.py"}}, "deny", ""),
            ("code write still seen again 7", None, {"session_id": "again-7", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "cd /tmp && env -C /repo sed -i s/a/b/ src/a.py"}}, "deny", ""),
            ("code write still seen again 8", None, {"session_id": "again-8", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "patch src/a.py < f.diff > /tmp/log"}}, "deny", ""),
            ("code write still seen again 9", None, {"session_id": "again-9", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "sort -o src/a.py data > /tmp/log"}}, "deny", ""),
            ("code write still seen again 10", None, {"session_id": "again-10", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "su -c \"echo x > src/a.py\""}}, "deny", ""),
            ("markup echoed outside the repository allowed", None, {"session_id": "markup", "cwd": repo, "transcript_path": str(tr), "tool_name": "Bash", "tool_input": {"command": "echo \"<div>\" > \"/tmp/x.tsx\""}}, "allow", ""),
        ]
        for s_name, s_cli, s_payload, s_expected, s_hint in shell_cases:
            s_cmd = [sys.executable, str(HOOK)]
            if s_cli:
                s_cmd.append(f"--cli={s_cli}")
            s_res = subprocess.run(s_cmd, input=json.dumps(s_payload), capture_output=True, text=True, env={**os.environ, "HOME": home})
            if s_cli == "antigravity":
                s_out = json.loads(s_res.stdout)
                s_actual, s_reason = s_out["decision"], s_out.get("reason", "")
            elif s_cli == "cursor":
                s_out = json.loads(s_res.stdout)
                s_actual, s_reason = s_out["permission"], s_out.get("agent_message", "")
            else:
                s_out = json.loads(s_res.stdout) if s_res.stdout.strip() else {}
                s_hook = s_out.get("hookSpecificOutput", {})
                s_actual = s_hook.get("permissionDecision", "allow")
                s_reason = s_hook.get("permissionDecisionReason", "")
            if s_actual != s_expected or (s_hint and s_hint not in s_reason):
                failures.append((s_name, f"{s_expected} ({s_hint})", f"{s_actual} ({s_reason})"))
    total = len(CASES) + len(multi_cases) + 3 + len(shell_cases)
    for name, expected, actual in failures:
        print(f"FAIL {name}: expected {expected}, got {actual}")
    print(f"{total - len(failures)}/{total} passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
