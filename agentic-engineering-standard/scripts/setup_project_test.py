#!/usr/bin/env python3
import json
import os
import re
import runpy
import subprocess
import sys
import tempfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

SCRIPT = Path(__file__).with_name("setup-project.sh")
SKILLS_SOURCE = Path(__file__).resolve().parents[2]
DETECTOR = runpy.run_path(str(SCRIPT.with_name("detect-project.py")))
TASK = "# Active Task State\n\n## 1. Goal\nx\n## 2. Active Task\nx\n## 3. Queued Tasks\nx\n## 4. Waiting on User / Blockers\nx\n"
CLEAN_ENV = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}


def run(files: dict[str, str], check: bool = True, cli: str | None = None) -> tuple[int, str]:
    with tempfile.TemporaryDirectory() as root:
        subprocess.run(["git", "init", "-q"], cwd=root, env=CLEAN_ENV, check=True)
        for name, body in files.items():
            path = Path(root) / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(body)
        environment = CLEAN_ENV | {"SKILLS_SOURCE": str(SKILLS_SOURCE), "HOME": root}
        command = ["bash", str(SCRIPT)]
        if check:
            command.append("--check")
        if cli:
            command.extend(["--cli", cli])
        command.append(root)
        result = subprocess.run(
            command,
            capture_output=True,
            text=True,
            env=environment,
        )
        return result.returncode, result.stdout


def created_pointers(initial_files: dict[str, str] | None = None, cli: str = "all") -> tuple[int, str, dict[str, str]]:
    with tempfile.TemporaryDirectory() as root:
        subprocess.run(["git", "init", "-q"], cwd=root, env=CLEAN_ENV, check=True)
        for name, body in (initial_files or {}).items():
            path = Path(root, name)
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(body)
        environment = CLEAN_ENV | {"SKILLS_SOURCE": str(SKILLS_SOURCE), "HOME": root}
        command = ["bash", str(SCRIPT)]
        if cli:
            command.extend(["--cli", cli])
        command.append(root)
        result = subprocess.run(
            command,
            capture_output=True,
            text=True,
            env=environment,
        )
        files = {
            "AGENTS.md": Path(root, "AGENTS.md").read_text(),
            "CLAUDE.md": Path(root, "CLAUDE.md").read_text() if Path(root, "CLAUDE.md").is_file() else "",
            "GEMINI.md": Path(root, "GEMINI.md").read_text() if Path(root, "GEMINI.md").is_file() else "",
            ".github/copilot-instructions.md": Path(root, ".github/copilot-instructions.md").read_text() if Path(root, ".github/copilot-instructions.md").is_file() else "",
            ".cursor/rules/standards.mdc": Path(root, ".cursor/rules/standards.mdc").read_text() if Path(root, ".cursor/rules/standards.mdc").is_file() else "",
            ".agents/hooks.json": Path(root, ".agents/hooks.json").read_text() if Path(root, ".agents/hooks.json").is_file() else "",
            ".claude/settings.json": Path(root, ".claude/settings.json").read_text() if Path(root, ".claude/settings.json").is_file() else "",
            ".cursor/hooks.json": Path(root, ".cursor/hooks.json").read_text() if Path(root, ".cursor/hooks.json").is_file() else "",
            ".agents/rules/backend-data.md": Path(root, ".agents/rules/backend-data.md").read_text() if Path(root, ".agents/rules/backend-data.md").is_file() else "",
            ".agents/rules/frontend-ui.md": Path(root, ".agents/rules/frontend-ui.md").read_text() if Path(root, ".agents/rules/frontend-ui.md").is_file() else "",
            ".cursor/rules/backend-data.mdc": Path(root, ".cursor/rules/backend-data.mdc").read_text() if Path(root, ".cursor/rules/backend-data.mdc").is_file() else "",
            ".cursor/rules/frontend-ui.mdc": Path(root, ".cursor/rules/frontend-ui.mdc").read_text() if Path(root, ".cursor/rules/frontend-ui.mdc").is_file() else "",
            ".gitignore": Path(root, ".gitignore").read_text() if Path(root, ".gitignore").is_file() else "",
            "cspell.json": Path(root, "cspell.json").read_text() if Path(root, "cspell.json").is_file() else "",
            "scripts/gates.sh": Path(root, "scripts/gates.sh").read_text() if Path(root, "scripts/gates.sh").is_file() else "",
            "claude_skills_target": os.readlink(Path(root, ".claude/skills")) if Path(root, ".claude/skills").is_symlink() else "",
            "claude_agents_target": os.readlink(Path(root, ".claude/agents")) if Path(root, ".claude/agents").is_symlink() else "",
            "codex_skills_target": os.readlink(Path(root, ".codex/skills")) if Path(root, ".codex/skills").is_symlink() else "",
            "cursor_skills_target": os.readlink(Path(root, ".cursor/skills")) if Path(root, ".cursor/skills").is_symlink() else "",
            "agents_skill_target": os.readlink(Path(root, ".agents/skills/agentic-engineering-standard")) if Path(root, ".agents/skills/agentic-engineering-standard").is_symlink() else "",
            "agents_reviewer_target": os.readlink(Path(root, ".agents/agents/standards-reviewer.md")) if Path(root, ".agents/agents/standards-reviewer.md").is_symlink() else "",
            "agents_researcher_target": os.readlink(Path(root, ".agents/agents/codebase-researcher.md")) if Path(root, ".agents/agents/codebase-researcher.md").is_symlink() else "",
            "agents_verifier_target": os.readlink(Path(root, ".agents/agents/runtime-qa-verifier.md")) if Path(root, ".agents/agents/runtime-qa-verifier.md").is_symlink() else "",
        }
    return result.returncode, result.stdout, files


def verify_generated_hooks() -> list[str]:
    issues: list[str] = []
    with tempfile.TemporaryDirectory() as root:
        subprocess.run(["git", "init", "-q"], cwd=root, env=CLEAN_ENV, check=True)
        environment = CLEAN_ENV | {"SKILLS_SOURCE": str(SKILLS_SOURCE), "HOME": root}
        subprocess.run(["bash", str(SCRIPT), "--cli", "all", root], capture_output=True, text=True, env=environment, check=True)
        agy_cfg = json.loads(Path(root, ".agents/hooks.json").read_text())["agentic-engineering-standard"]
        agy_pre = agy_cfg["PreToolUse"][0]["hooks"][0]["command"]
        agy_post = agy_cfg["PostToolUse"][0]["hooks"][0]["command"]
        agy_pre_inv = agy_cfg["PreInvocation"][0]["command"]
        agy_stop = agy_cfg["Stop"][0]["command"]
        agy_sess = agy_cfg["SessionStart"][0]["command"]
        for payload, want in [
            ({"cwd": root, "toolCall": {"name": "run_command", "args": {"CommandLine": "git push"}}}, "deny"),
            ({"cwd": root, "toolCall": {"name": "edit_file", "args": {"Path": f"{root}/.agents/hooks.json"}}}, "ask"),
            ({"cwd": root, "toolCall": {"name": "run_command", "args": {"CommandLine": "git status"}}}, "allow"),
        ]:
            res = subprocess.run(["/bin/sh", "-c", agy_pre], cwd=Path(root, ".agents"), input=json.dumps(payload), capture_output=True, text=True, env=environment, check=True)
            got = json.loads(res.stdout)["decision"]
            if got != want:
                issues.append(f"generated antigravity PreToolUse want={want} got={got}")
        sess_res = subprocess.run(["/bin/sh", "-c", agy_sess], cwd=Path(root, ".agents"), input=json.dumps({"cwd": root}), capture_output=True, text=True, env=environment, check=True)
        sess_text = " ".join(s["systemMessage"]["systemMessage"] for s in json.loads(sess_res.stdout)["injectSteps"])
        if "TASK.md" not in sess_text:
            issues.append(f"generated antigravity SessionStart missing TASK.md: {sess_text!r}")
        if "post-edit-check.py --cli=antigravity" not in agy_post or "stop-check.py --cli=antigravity" not in agy_stop or "context-budget.py --cli=antigravity" not in agy_pre_inv:
            issues.append("generated antigravity hooks missing PostToolUse, PreInvocation, or Stop")

        claude_cfg = json.loads(Path(root, ".claude/settings.json").read_text())["hooks"]
        claude_pre = claude_cfg["PreToolUse"][0]["hooks"][0]["command"]
        claude_inspect = claude_cfg["PreToolUse"][1]["hooks"][0]["command"] if len(claude_cfg["PreToolUse"]) > 1 else ""
        claude_post = claude_cfg.get("PostToolUse", [{}])[0].get("hooks", [{}])[0].get("command", "")
        claude_stop = claude_cfg.get("Stop", [{}])[0].get("hooks", [{}])[0].get("command", "")
        claude_sess = claude_cfg["SessionStart"][0]["hooks"][0]["command"]
        c_res = subprocess.run(["/bin/sh", "-c", claude_pre], cwd=root, input=json.dumps({"cwd": root, "tool_name": "Bash", "tool_input": {"command": "git push"}}), capture_output=True, text=True, env=environment, check=True)
        if json.loads(c_res.stdout)["hookSpecificOutput"]["permissionDecision"] != "deny":
            issues.append("generated claude PreToolUse did not deny git push")
        if "inspection-log.py --cli=claude" not in claude_inspect:
            issues.append("generated claude hooks missing inspection-log.py --cli=claude")
        else:
            ctr = Path(root, "claude-transcript.jsonl")
            ctr.write_text('{"type":"assistant","message":{"content":[{"type":"text","text":"Starting."}]}}\n')
            cinsp = subprocess.run(
                ["/bin/sh", "-c", claude_inspect],
                cwd=root,
                input=json.dumps({"session_id": "cs1", "cwd": root, "transcript_path": str(ctr), "tool_name": "Edit", "tool_input": {"file_path": f"{root}/src/a.ts"}}),
                capture_output=True,
                text=True,
                env=environment,
                check=True,
            )
            if json.loads(cinsp.stdout)["hookSpecificOutput"]["permissionDecision"] != "deny":
                issues.append("generated claude inspection-log did not deny first unlogged edit")
        cs_res = subprocess.run(["/bin/sh", "-c", claude_sess], cwd=root, input=json.dumps({"cwd": root}), capture_output=True, text=True, env=environment, check=True)
        if "TASK.md" not in json.loads(cs_res.stdout)["hookSpecificOutput"]["additionalContext"]:
            issues.append("generated claude SessionStart missing TASK.md")
        if "post-edit-check.py --cli=claude" not in claude_post or "stop-check.py --cli=claude" not in claude_stop:
            issues.append("generated claude hooks missing PostToolUse or Stop")

        agy_inspect = agy_cfg["PreToolUse"][1]["hooks"][0]["command"] if len(agy_cfg["PreToolUse"]) > 1 else ""
        if "inspection-log.py --cli=antigravity" not in agy_inspect:
            issues.append("generated antigravity hooks missing inspection-log.py")
        else:
            tr = Path(root, "transcript.jsonl")
            tr.write_text('{"source":"MODEL","type":"PLANNER_RESPONSE","content":"ok"}\n')
            insp_res = subprocess.run(
                ["/bin/sh", "-c", agy_inspect],
                cwd=Path(root, ".agents"),
                input=json.dumps({"conversationId": "c1", "cwd": root, "transcriptPath": str(tr), "toolCall": {"name": "edit_file", "args": {"Path": f"{root}/src/a.ts"}}}),
                capture_output=True,
                text=True,
                env=environment,
                check=True,
            )
            if json.loads(insp_res.stdout)["decision"] != "deny":
                issues.append("generated antigravity inspection-log did not deny first unlogged edit")

        cursor_cfg = json.loads(Path(root, ".cursor/hooks.json").read_text())["hooks"]
        cursor_pre = cursor_cfg["preToolUse"][0]["command"]
        cursor_shell = cursor_cfg["beforeShellExecution"][0]["command"]
        cursor_inspect = cursor_cfg["preToolUse"][1]["command"] if len(cursor_cfg["preToolUse"]) > 1 else ""
        cursor_sess = cursor_cfg["sessionStart"][0]["command"]
        if "Shell" in str(cursor_cfg["preToolUse"][0].get("matcher", "")):
            issues.append("cursor preToolUse matcher must not duplicate Shell handled by beforeShellExecution")
        cu_res = subprocess.run(["/bin/sh", "-c", cursor_pre], cwd=root, input=json.dumps({"hook_event_name": "preToolUse", "tool_name": "Write", "tool_input": {"file_path": f"{root}/scripts/gates.sh"}, "workspace_roots": [root]}), capture_output=True, text=True, env=environment, check=True)
        if json.loads(cu_res.stdout)["permission"] != "ask":
            issues.append("generated cursor preToolUse did not ask on protected file write")
        cu_sh_res = subprocess.run(["/bin/sh", "-c", cursor_shell], cwd=root, input=json.dumps({"hook_event_name": "beforeShellExecution", "command": "git push", "workspace_roots": [root]}), capture_output=True, text=True, env=environment, check=True)
        if json.loads(cu_sh_res.stdout)["permission"] != "deny":
            issues.append("generated cursor beforeShellExecution did not deny git push")
        if "inspection-log.py --cli=cursor" not in cursor_inspect:
            issues.append("generated cursor hooks missing inspection-log.py --cli=cursor")
        else:
            cu_insp = subprocess.run(["/bin/sh", "-c", cursor_inspect], cwd=root, input=json.dumps({"conversation_id": "cur1", "cwd": root, "tool_name": "StrReplace", "tool_input": {"file_path": f"{root}/src/a.ts"}}), capture_output=True, text=True, env=environment, check=True)
            if json.loads(cu_insp.stdout)["permission"] != "deny":
                issues.append("generated cursor inspection-log did not deny first unlogged edit")
        cus_res = subprocess.run(["/bin/sh", "-c", cursor_sess], cwd=root, input=json.dumps({"workspace_roots": [root]}), capture_output=True, text=True, env=environment, check=True)
        if "TASK.md" not in json.loads(cus_res.stdout)["additional_context"]:
            issues.append("generated cursor sessionStart missing TASK.md")
    return issues


def configured_setup_check(mode: str) -> tuple[int, str]:
    with tempfile.TemporaryDirectory() as root:
        subprocess.run(["git", "init", "-q"], cwd=root, env=CLEAN_ENV, check=True)
        environment = CLEAN_ENV | {"SKILLS_SOURCE": str(SKILLS_SOURCE), "HOME": root}
        subprocess.run(
            ["bash", str(SCRIPT), root],
            capture_output=True,
            text=True,
            env=environment,
            check=True,
        )
        Path(root, "package.json").write_text('{"dependencies":{"express":"1"}}\n')
        subprocess.run(
            ["bash", str(SCRIPT), root],
            capture_output=True,
            text=True,
            env=environment,
            check=True,
        )
        Path(root, "scripts").mkdir(exist_ok=True)
        gate = ""
        if mode in ("valid", "staged-only-secret", "differing-rules", "split-ci-mismatch", "jenkins", "missing-cspell-gate", "empty-gates"):
            cspell_cmd = "" if mode == "missing-cspell-gate" else "    npx cspell --no-progress .\n"
            test_cmd = "" if mode == "empty-gates" else "    npm test\n"
            gate = (
                "#!/usr/bin/env bash\n"
                "case \"${1:-staged}\" in\n"
                "  staged)\n"
                "    gitleaks git --staged\n"
                "    python3 scripts/checks/check-rules.py --staged\n"
                f"{cspell_cmd}"
                f"{test_cmd}"
                "    ;;\n"
                "  ci)\n"
                "    python3 scripts/checks/check-rules.py\n"
                f"{cspell_cmd}"
                f"{test_cmd}"
                "    ;;\n"
                "  *) exit 2 ;;\n"
                "esac\n"
            )
        elif mode == "run-bounded":
            gate = (
                "#!/usr/bin/env bash\n"
                "case \"${1:-staged}\" in\n"
                "  staged)\n"
                "    run_bounded gitleaks gitleaks git --staged --redact --no-banner .\n"
                "    run_bounded rules python3 scripts/checks/check-rules.py --staged --require-tests\n"
                "    npx cspell --no-progress .\n"
                "    npm test\n"
                "    ;;\n"
                "  ci)\n"
                "    python3 scripts/checks/check-rules.py\n"
                "    npx cspell --no-progress .\n"
                "    npm test\n"
                "    ;;\n"
                "  *) exit 2 ;;\n"
                "esac\n"
            )
        elif mode in ("split-ci", "split-ci-partial"):
            gate = (
                "#!/usr/bin/env bash\n"
                "case \"${1:-staged}\" in\n"
                "  staged)\n"
                "    gitleaks git --staged\n"
                "    python3 scripts/checks/check-rules.py --staged\n"
                "    npx cspell --no-progress .\n"
                "    ;;\n"
                "  static)\n"
                "    gitleaks git --redact --no-banner .\n"
                "    python3 scripts/checks/check-rules.py\n"
                "    npx cspell --no-progress .\n"
                "    ;;\n"
                "  runtime)\n"
                "    npm test\n"
                "    ;;\n"
                "  *) exit 2 ;;\n"
                "esac\n"
            )
        elif mode == "decoy":
            gate = (
                "#!/usr/bin/env bash\n"
                "case \"${1:-staged}\" in\n"
                "  staged)\n"
                "    echo 'gitleaks git --staged'\n"
                "    echo 'python3 scripts/checks/check-rules.py'\n"
                "    ;;\n"
                "  ci)\n"
                "    echo 'python3 scripts/checks/check-rules.py'\n"
                "    ;;\n"
                "  *) exit 2 ;;\n"
                "esac\n"
            )
        Path(root, "scripts/gates.sh").write_text(gate)
        Path(root, "scripts/gates.sh").chmod(0o755)
        Path(root, ".husky").mkdir(exist_ok=True)
        if mode == "inert":
            hook = "#!/bin/sh\nexit 0\n"
        elif mode == "decoy":
            hook = "#!/bin/sh\necho 'scripts/gates.sh staged'\n"
        else:
            hook = "#!/bin/sh\n./scripts/gates.sh staged\n"
        Path(root, ".husky/pre-commit").write_text(hook)
        Path(root, ".husky/commit-msg").write_text("#!/bin/sh\nexit 0\n" if mode == "inert" else '#!/bin/sh\nexec npx --no -- commitlint --edit "$1"\n')
        Path(root, ".github/workflows").mkdir(parents=True, exist_ok=True)
        if mode == "inert":
            workflow = "gitleaks\n"
        elif mode == "decoy":
            workflow = (
                "name: verify\njobs:\n  verify:\n    steps:\n"
                "      - run: echo 'gitleaks git'\n"
                "      - run: echo 'scripts/gates.sh ci'\n"
            )
        elif mode == "staged-only-secret":
            workflow = "name: verify\njobs:\n  verify:\n    steps:\n      - run: ./scripts/gates.sh ci\n"
        elif mode == "split-ci":
            workflow = (
                "name: verify\njobs:\n  static:\n    steps:\n      - run: ./scripts/gates.sh static\n"
                "  runtime:\n    steps:\n      - run: ./scripts/gates.sh runtime\n"
            )
        elif mode == "split-ci-partial":
            workflow = "name: verify\njobs:\n  static:\n    steps:\n      - run: ./scripts/gates.sh static\n"
        elif mode == "split-ci-mismatch":
            workflow = (
                "name: verify\njobs:\n  static:\n    steps:\n      - run: ./scripts/gates.sh static\n"
                "  runtime:\n    steps:\n      - run: ./scripts/gates.sh runtime\n"
            )
        else:
            workflow = (
            "name: verify\njobs:\n  verify:\n    steps:\n"
            "      - run: gitleaks git --redact --no-banner .\n"
            "      - run: ./scripts/gates.sh ci\n"
            )
        Path(root, ".github/workflows/verify.yml").write_text(workflow)
        if mode == "differing-rules":
            Path(root, "scripts/checks/check-rules.py").write_text("import sys\nsys.exit(0)\n")
            semgrep_rules = Path(root, "scripts/checks/semgrep.yml")
            kept = semgrep_rules.read_text().split("  - id: ts-no-raw-fetch-of-supplied-url\n")[0]
            semgrep_rules.write_text(kept.replace("Never perform HTTP", "Do not perform HTTP") + "  - id: project-only-rule\n    languages: [regex]\n")
        if mode == "jenkins":
            (Path(root) / ".github" / "workflows" / "verify.yml").unlink()
            Path(root, "Jenkinsfile").write_text(
                "pipeline { stages { stage('Scan') { steps { sh 'gitleaks git --redact --no-banner .' } } stage('Gates') { steps { sh './scripts/gates.sh ci' } } } }\n"
            )
        Path(root, "cspell.json").write_text("{}\n" if mode == "inert" else '{"flagWords":[]}\n')
        Path(root, ".eslintrc.json").write_text('{"note":"catch-or-return complexity"}\n')
        result = subprocess.run(
            ["bash", str(SCRIPT), "--check", root],
            capture_output=True,
            text=True,
            env=environment,
        )
        return result.returncode, result.stdout


def detect_profile(files: dict[str, str]) -> tuple[set[str], set[str]]:
    with tempfile.TemporaryDirectory() as root:
        for name, body in files.items():
            path = Path(root, name)
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(body)
        return DETECTOR["classify"](Path(root))


def verify_selective_cli_and_scaffold() -> list[str]:
    issues: list[str] = []
    with tempfile.TemporaryDirectory() as root:
        subprocess.run(["git", "init", "-q"], cwd=root, env=CLEAN_ENV, check=True)
        env = CLEAN_ENV | {"SKILLS_SOURCE": str(SKILLS_SOURCE), "HOME": root}
        Path(root, "apps/api").mkdir(parents=True)
        Path(root, "apps/api/package.json").write_text('{"dependencies":{"express":"1","typescript":"1"}}\n')
        subprocess.run(["bash", str(SCRIPT), "--cli", "antigravity", root], capture_output=True, text=True, env=env, check=True)
        for absent in (".claude", ".codex", ".cursor", ".github/copilot-instructions.md", "CLAUDE.md", "apps/api/CLAUDE.md"):
            if (Path(root) / absent).exists():
                issues.append(f"antigravity-only setup created unexpected {absent}")
        for present in ("AGENTS.md", "GEMINI.md", "apps/api/AGENTS.md", ".agents/hooks.json", "cspell.json", "scripts/gates.sh", ".git/hooks/pre-commit", ".git/hooks/commit-msg"):
            if not (Path(root) / present).exists():
                issues.append(f"antigravity-only setup missing {present}")
        cspell_data = json.loads((Path(root) / "cspell.json").read_text())
        if not cspell_data.get("flagWords"):
            issues.append("auto-scaffolded cspell.json missing flagWords")
        bad_msg = Path(root, "bad_msg.txt")
        bad_msg.write_text("wip\n")
        good_msg = Path(root, "good_msg.txt")
        good_msg.write_text("feat: add selective cli setup\n")
        if subprocess.run([str(Path(root) / ".git/hooks/commit-msg"), str(bad_msg)], capture_output=True).returncode == 0:
            issues.append("auto-installed commit-msg hook accepted non-conventional message")
        if subprocess.run([str(Path(root) / ".git/hooks/commit-msg"), str(good_msg)], capture_output=True).returncode != 0:
            issues.append("auto-installed commit-msg hook rejected valid conventional commit")
        bad_msg.unlink()
        good_msg.unlink()
        Path(root, "scripts/gates.sh").write_text(
            "#!/usr/bin/env bash\n"
            "case \"${1:-staged}\" in\n"
            "  staged)\n"
            "    gitleaks git --staged\n"
            "    python3 scripts/checks/check-rules.py --staged\n"
            "    npx cspell --no-progress .\n"
            "    npm test\n"
            "    ;;\n"
            "  ci)\n"
            "    python3 scripts/checks/check-rules.py\n"
            "    npx cspell --no-progress .\n"
            "    npm test\n"
            "    ;;\n"
            "esac\n"
        )
        Path(root, "scripts/gates.sh").chmod(0o755)
        Path(root, ".eslintrc.json").write_text('{"note":"no-floating-promises complexity"}\n')
        Path(root, "tsconfig.json").write_text('{"compilerOptions":{"strict":true}}\n')
        Path(root, ".github/workflows").mkdir(parents=True)
        Path(root, ".github/workflows/verify.yml").write_text("name: verify\njobs:\n  v:\n    steps:\n      - run: gitleaks git .\n      - run: ./scripts/gates.sh ci\n")
        chk = subprocess.run(["bash", str(SCRIPT), "--check", root], capture_output=True, text=True, env=env)
        if chk.returncode != 0:
            issues.append(f"selective antigravity --check failed unexpectedly: {chk.stdout}")
    return issues


def verify_semgrep_drift() -> list[str]:
    template = SCRIPT.parents[1] / "enforcement" / "templates" / "semgrep.yml"
    rules = template.read_text(encoding="utf-8")
    quoted = re.sub(r"(?m)^  - id: (\S+)$", r'  - id: "\1"', rules)
    indented = rules.replace("\n  ", "\n    ")
    commented = rules.replace("  - id: ts-no-new-collaborator", "  # project note\n\n  - id: ts-no-new-collaborator") + "\nextra:\n  key: value\n"
    severity_first = rules.replace("  - id: ts-no-new-collaborator\n", "  - severity: INFO\n    id: ts-no-new-collaborator\n")
    cases = [
        ("same rules", rules.encode(), ""),
        ("comments and a later key", commented.encode(), ""),
        ("indentation", indented.encode(), ""),
        ("id not first", severity_first.encode(), "; changed rules: ts-no-new-collaborator;"),
        ("quoted ids", quoted.encode(), ""),
        ("empty file", b"", "missing rules: ts-no-await-db-in-loop, "),
        ("not UTF-8", b"# caf\xe9\n" + rules.encode(), "could not be compared"),
    ]
    issues: list[str] = []
    with tempfile.TemporaryDirectory() as root:
        subprocess.run(["git", "init", "-q"], cwd=root, env=CLEAN_ENV, check=True)
        project = Path(root, "scripts/checks/semgrep.yml")
        project.parent.mkdir(parents=True)
        command = [sys.executable, str(SCRIPT.with_name("audit-project.py")), "semgrep-drift", "--project", str(project), "--template", str(template)]
        for label, content, expected in cases:
            project.write_bytes(content)
            result = subprocess.run(command, capture_output=True, text=True)
            matches = expected in result.stdout if expected else result.stdout == ""
            if result.returncode != 0 or not matches:
                issues.append(f"semgrep drift, {label}: {result.returncode} {result.stdout}{result.stderr[-300:]}")
        kept = project.read_bytes()
        result = subprocess.run(["bash", str(SCRIPT), root], capture_output=True, text=True, env=CLEAN_ENV | {"SKILLS_SOURCE": str(SKILLS_SOURCE), "HOME": root})
        if "could not be compared" not in result.stdout or not Path(root, "scripts/gates.sh").is_file() or project.read_bytes() != kept:
            issues.append(f"setup must finish and keep an undecodable semgrep.yml: {result.returncode} {result.stdout}{result.stderr[-300:]}")
    return issues


def run_parallel_batches(cases: list[tuple[str, dict[str, str], str, bool]], modes: list[str]) -> tuple[dict[int, tuple[int, str]], dict[str, tuple[int, str]], tuple[int, str], dict[str, tuple[int, str]]]:
    with ThreadPoolExecutor(max_workers=8) as pool:
        case_futs = {idx: pool.submit(run, files) for idx, (_n, files, _e, _s) in enumerate(cases)}
        mode_futs = {mode: pool.submit(configured_setup_check, mode) for mode in modes}
        all_fut = pool.submit(run, {}, True, "all")
        extra_specs = {
            "local_only": ({".gitignore": "*.md\n", "AGENTS.md": "rules\n", "TASK.md": TASK}, True, None),
            "nonweb_ptrs": (None, False, "all"),
            "mypy": ({"requirements.txt": "fastapi\n", "mypy.ini": "[mypy]\n"}, True, None),
            "ts_missing": ({"package.json": '{"dependencies":{"express":"1","typescript":"1"}}\n'}, True, None),
            "ts_ext": ({"package.json": '{"dependencies":{"express":"1","typescript":"1"}}\n', "tsconfig.json": '{"extends":"@acme/ts"}\n', "packages/ts/package.json": '{"name":"@acme/ts","exports":{".":"./node.json"}}\n', "packages/ts/node.json": '{"extends":"./base.json"}\n', "packages/ts/base.json": '{"compilerOptions":{"strict":true}}\n'}, True, None),
            "ts_off": ({"package.json": '{"dependencies":{"express":"1","typescript":"1"}}\n', "tsconfig.json": '{"extends":"./base.json","compilerOptions":{"strict":false}}\n', "base.json": '{"compilerOptions":{"strict":true}}\n'}, True, None),
            "ts_partial": ({"package.json": '{"dependencies":{"express":"1","typescript":"1"}}\n', "apps/api/tsconfig.json": '{"compilerOptions":{"strict":true}}\n', "apps/web/tsconfig.json": '{"compilerOptions":{"target":"ES2022"}}\n'}, True, None),
            "ts_solution": ({"package.json": '{"dependencies":{"express":"1","typescript":"1"}}\n', "tsconfig.json": '{"files":[],"references":[{"path":"./tsconfig.app.json"}]}\n', "tsconfig.app.json": '{"compilerOptions":{"strict":true}}\n'}, True, None),
            "fe_missing": ({"apps/web/package.json": '{"dependencies":{"next":"1","typescript":"1"}}\n'}, True, None),
            "mig_missing": ({"apps/api/drizzle/0001.sql": "CREATE TABLE x (id INT);\n", "scripts/gates.sh": "#!/bin/sh\necho ok\n"}, True, None),
            "ruby_ok": ({"Gemfile": "source 'https://rubygems.org'\n", ".rubocop.yml": "AllCops:\n"}, True, None),
            "swift_ok": ({"Package.swift": "let package = Package(name: \"CLI\")\n", ".swiftlint.yml": "strict: true\n"}, True, None),
            "parent_ign": ({".gitignore": ".skills\n.agents/\n.claude/\n.codex/\n.cursor/\nCLAUDE.md\nGEMINI.md\n.github/copilot-instructions.md\n", "AGENTS.md": "rules\n", "CLAUDE.md": "@AGENTS.md\n", "GEMINI.md": "@AGENTS.md\n", ".github/copilot-instructions.md": "AGENTS.md\n", ".claude/settings.json": "{}\n", ".agents/hooks.json": "{}\n", "TASK.md": TASK}, True, "all"),
        }
        extra_futs = {k: pool.submit(run, f, c, cli) for k, (f, c, cli) in extra_specs.items() if k != "nonweb_ptrs"}
        case_res = {idx: fut.result() for idx, fut in case_futs.items()}
        mode_res = {mode: fut.result() for mode, fut in mode_futs.items()}
        all_res = all_fut.result()
        extra_res = {k: fut.result() for k, fut in extra_futs.items()}
    return case_res, mode_res, all_res, extra_res


def main() -> int:
    cases = [
        (
            "detects a single CI file",
            {".github/workflows/verify.yml": "name: Verify\n"},
            "CI that runs the gates",
            False,
        ),
        (
            "rejects cspell config without flagWords",
            {"cspell.json": "{}\n"},
            "cspell configuration is missing flagWords",
            True,
        ),
        (
            "detects a supported app profile",
            {
                "apps/api/package.json": '{"dependencies":{"@nestjs/core":"1","typescript":"1"}}\n',
                "apps/web/package.json": '{"dependencies":{"next":"1","typescript":"1"}}\n',
            },
            "server parts: apps/api",
            True,
        ),
        (
            "allows a non-web TS library without backend or frontend bloat",
            {"package.json": '{"dependencies":{"zod":"1","typescript":"1"}}\n'},
            "unverified application profile",
            False,
        ),
        (
            "checks Ruby without rubocop",
            {"Gemfile": "source 'https://rubygems.org'\n"},
            "ruby: rubocop",
            True,
        ),
        (
            "checks Swift without swiftlint",
            {"Package.swift": "let package = Package(name: \"Example\")\n"},
            "swift: SwiftLint",
            True,
        ),
        (
            "detects a Python backend",
            {"requirements.txt": "fastapi\n", "mypy.ini": "[mypy]\nstrict = True\n"},
            "Detected: python; server parts: .",
            True,
        ),
        (
            "detects a Go backend",
            {"go.mod": "module example\nrequire github.com/gin-gonic/gin v1.10.0\n", ".golangci.yml": "linters:\n"},
            "Detected: go; server parts: .",
            True,
        ),
        (
            "detects a Rust backend",
            {"Cargo.toml": "[package]\nname = \"example\"\n[dependencies]\naxum = \"0.7\"\n"},
            "Detected: rust; server parts: .",
            True,
        ),
        (
            "detects a JVM backend",
            {"pom.xml": "<project><artifactId>spring-boot-starter-web</artifactId></project>\n"},
            "Detected: jvm; server parts: .",
            True,
        ),
        (
            "detects a .NET backend",
            {"api.csproj": "<Project Sdk=\"Microsoft.NET.Sdk.Web\" />\n", "Directory.Build.props": "<TreatWarningsAsErrors>true</TreatWarningsAsErrors>\n"},
            "Detected: dotnet; server parts: .",
            True,
        ),
        (
            "detects a PHP backend",
            {"composer.json": "{\"require\":{\"laravel/framework\":\"^11.0\"}}\n", "phpstan.neon": "parameters:\n"},
            "Detected: php; server parts: .",
            True,
        ),
        (
            "detects a Flutter frontend",
            {"pubspec.yaml": "dependencies:\n  flutter:\n", "analysis_options.yaml": "analyzer:\n  language:\n    strict-casts: true\n"},
            "Detected: dart; server parts: none; UI parts: .",
            True,
        ),
    ]
    failures: list[str] = []
    checks = 0

    def check(cond: bool, msg: str) -> None:
        nonlocal checks
        checks += 1
        if not cond:
            failures.append(msg)

    modes = [
        "inert",
        "staged-only-secret",
        "decoy",
        "missing-cspell-gate",
        "empty-gates",
        "valid",
        "run-bounded",
        "split-ci",
        "split-ci-partial",
        "split-ci-mismatch",
        "differing-rules",
        "jenkins",
    ]
    with ThreadPoolExecutor(max_workers=8) as pool:
        ptr_fut = pool.submit(created_pointers)
        fs_fut = pool.submit(
            created_pointers,
            {
                "apps/api/package.json": '{"dependencies":{"express":"1","typescript":"1"}}\n',
                "apps/web/package.json": '{"dependencies":{"next":"1","typescript":"1"}}\n',
            },
        )
        ms_fut = pool.submit(created_pointers, {"pnpm-workspace.yaml": "packages:\n  - 'apps/*'\n"})
        hooks_fut = pool.submit(verify_generated_hooks)
        sel_fut = pool.submit(verify_selective_cli_and_scaffold)
        drift_fut = pool.submit(verify_semgrep_drift)
        case_res, mode_res, (status, output), extra_res = run_parallel_batches(cases, modes)
        status_ptr, _, pointers = ptr_fut.result()
        fs_status, _, fs_pointers = fs_fut.result()
        ms_status, _, ms_pointers = ms_fut.result()
        hook_issues = hooks_fut.result()
        sel_issues = sel_fut.result()
        drift_issues = drift_fut.result()

    for idx, (name, _files, expected_text, should_be_present) in enumerate(cases):
        c_status, c_output = case_res[idx]
        check(c_status != 0 and (expected_text in c_output) == should_be_present, f"{name}: exit {c_status}, expected presence {should_be_present} for '{expected_text}'")
    check(status != 0 and "setup check failed" in output.lower(), f"missing controls: expected a failing check, got exit {status}")
    check("unverified stack" not in output and "unverified application profile" not in output, "non-web repo: must not emit unverified stack or app profile errors")
    for path in ("AGENTS.md", "CLAUDE.md", "GEMINI.md", ".github/copilot-instructions.md", ".cursor/rules/standards.mdc", ".agents/hooks.json", ".claude/settings.json", ".cursor/hooks.json", ".agents/skills", ".agents/agents", ".claude/skills", ".claude/agents", ".codex/skills", ".cursor/skills"):
        check(path in output, f"missing pointer: expected {path} in the setup report")
    _, output = extra_res["local_only"]
    check("cross-device continuity is unverified" in output, "local-only files: expected an explicit unverified sharing warning")
    status = status_ptr
    check(status == 0, f"pointer creation: expected setup mode to complete, got exit {status}")
    check("HARD-RULES.md" in pointers["AGENTS.md"] and "enforcement/REVIEW.md" in pointers["AGENTS.md"], "AGENTS pointer: expected standard and review links")
    check("<fill in as the project grows>" in pointers["AGENTS.md"], "non-web AGENTS.md should keep generic pattern placeholder")
    check("@AGENTS.md" in pointers["CLAUDE.md"], "Claude pointer: expected the project rules import")
    check("@AGENTS.md" in pointers["GEMINI.md"] and "HARD-RULES.md" in pointers["GEMINI.md"], "Gemini pointer: expected project rules and universal standard links")
    check("backend-engineering-standard" not in pointers["GEMINI.md"] and "frontend-engineering-standard" not in pointers["GEMINI.md"], "non-web Gemini pointer: must not inject backend or frontend links")
    check("enforcement/REVIEW.md" in pointers["GEMINI.md"], "Gemini pointer: expected the review checklist")
    check("@.skills/backend-engineering-standard/SKILL.md" not in pointers["GEMINI.md"] and "@.skills/frontend-engineering-standard/SKILL.md" not in pointers["GEMINI.md"], "Gemini pointer: must not @-expand full SKILL.md manuals inline")
    check("AGENTS.md" in pointers[".github/copilot-instructions.md"] and "HARD-RULES.md" in pointers[".github/copilot-instructions.md"], "Copilot pointer: expected project rules and universal hard rules")
    check("backend-engineering-standard" not in pointers[".github/copilot-instructions.md"] and "frontend-engineering-standard" not in pointers[".github/copilot-instructions.md"], "non-web Copilot pointer: must omit unused domain links")
    check("enforcement/REVIEW.md" in pointers[".github/copilot-instructions.md"], "Copilot pointer: expected the review checklist")
    check("alwaysApply: true" in pointers[".cursor/rules/standards.mdc"], "Cursor pointer: expected always-on project rules")
    check("backend-engineering-standard" not in pointers[".cursor/rules/standards.mdc"] and "frontend-engineering-standard" not in pointers[".cursor/rules/standards.mdc"], "non-web Cursor pointer: must omit unused domain links")
    check("enforcement/REVIEW.md" in pointers[".cursor/rules/standards.mdc"], "Cursor pointer: expected the review checklist")
    check(not pointers[".agents/rules/backend-data.md"] and not pointers[".agents/rules/frontend-ui.md"], "non-web repo must not create backend/frontend glob rules")
    check(fs_status == 0, f"fullstack pointer creation: expected setup mode to complete, got exit {fs_status}")
    check("trigger: glob" in fs_pointers[".agents/rules/backend-data.md"] and "trigger: glob" in fs_pointers[".agents/rules/frontend-ui.md"], "fullstack setup must create glob-triggered .agents/rules")
    check("alwaysApply: false" in fs_pointers[".cursor/rules/backend-data.mdc"] and "alwaysApply: false" in fs_pointers[".cursor/rules/frontend-ui.mdc"], "fullstack setup must create glob-triggered .cursor/rules")
    check("Vertical slice" in fs_pointers["AGENTS.md"] and "Screen with 5 async view states" in fs_pointers["AGENTS.md"], "fullstack AGENTS.md must pre-populate vertical-slice pattern slots")
    for target_file in ("GEMINI.md", ".github/copilot-instructions.md", ".cursor/rules/standards.mdc"):
        check(
            "backend-engineering-standard" in fs_pointers[target_file]
            and "frontend-engineering-standard" in fs_pointers[target_file],
            f"fullstack {target_file}: expected backend and frontend links",
        )
    check(pointers["agents_skill_target"] == "../../.skills/agentic-engineering-standard", f"agents skills bridge: got {pointers['agents_skill_target']!r}")
    check(pointers["agents_reviewer_target"] == "../../.skills/agentic-engineering-standard/agents/standards-reviewer.md", f"agents reviewer bridge: got {pointers['agents_reviewer_target']!r}")
    check(pointers["agents_researcher_target"] == "../../.skills/agentic-engineering-standard/agents/codebase-researcher.md", f"agents researcher bridge: got {pointers['agents_researcher_target']!r}")
    check(pointers["agents_verifier_target"] == "../../.skills/agentic-engineering-standard/agents/runtime-qa-verifier.md", f"agents verifier bridge: got {pointers['agents_verifier_target']!r}")
    check(pointers["claude_skills_target"] == "../.agents/skills", f"claude skills bridge: got {pointers['claude_skills_target']!r}")
    check(pointers["claude_agents_target"] == "../.agents/agents", f"claude agents bridge: got {pointers['claude_agents_target']!r}")
    check(pointers["codex_skills_target"] == "../.agents/skills", f"codex skills bridge: got {pointers['codex_skills_target']!r}")
    check(pointers["cursor_skills_target"] == "../.agents/skills", f"cursor skills bridge: got {pointers['cursor_skills_target']!r}")
    for ignored in (".skills", ".agents/", ".claude/", ".codex/", ".cursor/", ".github/copilot-instructions.md"):
        check(ignored in pointers[".gitignore"].splitlines(), f"gitignore missing {ignored}")
    check(bool(pointers[".agents/hooks.json"]), "antigravity hooks: .agents/hooks.json was not created")
    if pointers[".agents/hooks.json"]:
        agy_hooks = json.loads(pointers[".agents/hooks.json"])
        group = next(iter(agy_hooks.values()), {})
        pre = group.get("PreToolUse", [])
        post = group.get("PostToolUse", [])
        stop = group.get("Stop", [])
        sess = group.get("SessionStart", [])
        check(bool(pre) and "matcher" in pre[0] and "hooks" in pre[0] and "--cli=antigravity" in pre[0]["hooks"][0]["command"], f"antigravity hooks: invalid PreToolUse schema {agy_hooks!r}")
        check(bool(post) and "post-edit-check.py --cli=antigravity" in post[0]["hooks"][0]["command"], f"antigravity hooks: missing PostToolUse {agy_hooks!r}")
        check(bool(stop) and "hooks" not in stop[0] and "stop-check.py --cli=antigravity" in stop[0].get("command", ""), f"antigravity hooks: invalid Stop schema {agy_hooks!r}")
        check(bool(sess) and "hooks" not in sess[0] and "--cli=antigravity" in sess[0].get("command", ""), f"antigravity hooks: SessionStart must be flat handler array {agy_hooks!r}")
    check(bool(pointers[".claude/settings.json"]), "claude hooks: .claude/settings.json was not created")
    if pointers[".claude/settings.json"]:
        claude_cfg = json.loads(pointers[".claude/settings.json"])
        hooks_cfg = claude_cfg.get("hooks", {})
        pre_cmds = [h.get("command", "") for entry in hooks_cfg.get("PreToolUse", []) for h in entry.get("hooks", [])]
        post_cmds = [h.get("command", "") for entry in hooks_cfg.get("PostToolUse", []) for h in entry.get("hooks", [])]
        stop_cmds = [h.get("command", "") for entry in hooks_cfg.get("Stop", []) for h in entry.get("hooks", [])]
        sess_cmds = [h.get("command", "") for entry in hooks_cfg.get("SessionStart", []) for h in entry.get("hooks", [])]
        check(
            any("guard.py --cli=claude" in c for c in pre_cmds)
            and any("inspection-log.py --cli=claude" in c for c in pre_cmds)
            and any("post-edit-check.py --cli=claude" in c for c in post_cmds)
            and any("stop-check.py --cli=claude" in c for c in stop_cmds)
            and any("session-check.py --cli=claude" in c for c in sess_cmds),
            f"claude hooks: missing guard, inspection-log, post-edit-check, stop-check, or session-check commands {claude_cfg!r}",
        )
    check(bool(pointers[".cursor/hooks.json"]), "cursor hooks: .cursor/hooks.json was not created")
    if pointers[".cursor/hooks.json"]:
        cursor_cfg = json.loads(pointers[".cursor/hooks.json"])
        check(cursor_cfg.get("version") == 1, f"cursor hooks: expected version 1, got {cursor_cfg!r}")
        chooks = cursor_cfg.get("hooks", {})
        cpre = [h.get("command", "") for h in chooks.get("preToolUse", [])]
        cpost = [h.get("command", "") for h in chooks.get("postToolUse", [])]
        csess = [h.get("command", "") for h in chooks.get("sessionStart", [])]
        check(
            any("guard.py --cli=cursor" in c for c in cpre)
            and any("inspection-log.py --cli=cursor" in c for c in cpre)
            and any("post-edit-check.py --cli=cursor" in c for c in cpost)
            and any("session-check.py --cli=cursor" in c for c in csess),
            f"cursor hooks: missing guard, inspection-log, post-edit-check, or session-check commands {cursor_cfg!r}",
        )
    bad_agy_hooks = json.dumps({"agentic-engineering-standard": {"SessionStart": [{"hooks": [{"type": "command", "command": "x"}]}]}})
    status, output = run({".agents/hooks.json": bad_agy_hooks})
    check(status != 0 and ".agents/hooks.json" in output, "invalid antigravity SessionStart wrapper should fail setup check")
    bad_claude_hooks = json.dumps({"hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "guard.py --cli=claude"}]}]}})
    status, output = run({".claude/settings.json": bad_claude_hooks})
    check(status != 0 and ".claude/settings.json" in output and "inspection-log.py --cli=claude" in output, "incomplete .claude/settings.json should fail setup check")
    incomplete_pointers = [
        ("GEMINI.md", "@AGENTS.md\n", "HARD-RULES.md", {}),
        (".github/copilot-instructions.md", "AGENTS.md\n", "HARD-RULES.md", {}),
        (".cursor/rules/standards.mdc", "alwaysApply: true\n", "HARD-RULES.md", {}),
        ("GEMINI.md", "@AGENTS.md\n", "backend-engineering-standard", {"package.json": '{"dependencies":{"express":"1"}}\n'}),
        (".cursor/rules/standards.mdc", "alwaysApply: true\n", "frontend-engineering-standard", {"package.json": '{"dependencies":{"next":"1"}}\n'}),
    ]
    for path, body, expected, extra_files in incomplete_pointers:
        status, output = run({path: body, **extra_files})
        check(status != 0 and path in output and expected in output, f"existing incomplete pointer: {path} should report missing {expected}")
    status, output = mode_res["inert"]
    check(status != 0 and "pre-commit hook does not run scripts/gates.sh staged" in output, "inert pre-commit hook: expected setup check failure")
    check("commit-msg hook is inert" in output, "inert commit-msg hook: expected setup check failure")
    check("CI does not run scripts/gates.sh ci" in output, "inert CI workflow: expected setup check failure")
    check("scripts/gates.sh is missing staged or ci modes" in output, "inert gate runner: expected setup check failure")
    status, output = mode_res["staged-only-secret"]
    check(status != 0 and "CI does not run gitleaks git" in output, "staged-only gitleaks in gates.sh must not satisfy CI secret scan")
    status, output = mode_res["decoy"]
    check(status != 0 and "scripts/gates.sh staged mode does not run gitleaks git --staged" in output, "decoy gate commands: expected setup check failure")
    check("pre-commit hook does not run scripts/gates.sh staged" in output, "decoy hook command: expected setup check failure")
    check("CI does not run scripts/gates.sh ci" in output and "CI does not run gitleaks git" in output, "decoy CI commands: expected setup check failure")
    status, output = mode_res["missing-cspell-gate"]
    check(status != 0 and "scripts/gates.sh does not run cspell" in output, f"missing cspell in gates.sh must fail: {output}")
    status, output = mode_res["empty-gates"]
    check(status != 0 and "scripts/gates.sh does not run any test or toolchain gate" in output, f"empty gates.sh without tests/lint must fail: {output}")
    status, output = extra_res["mypy"]
    check(status != 0 and "python: mypy/pyright config must enable strict mode" in output, f"non-strict mypy.ini must fail: {output}")
    status, output = extra_res["ts_missing"]
    check(status != 0 and "typescript: tsconfig strict: true" in output and "complexity or function-size lint rule" in output, f"missing TS strict/complexity must fail: {output}")
    _, ts_ext_out = extra_res["ts_ext"]
    check("typescript: tsconfig strict: true" not in ts_ext_out, f"extended workspace tsconfig strict must pass: {ts_ext_out}")
    _, ts_off_out = extra_res["ts_off"]
    check("typescript: tsconfig strict: true" in ts_off_out, f"child strict: false override must fail: {ts_off_out}")
    _, ts_partial_out = extra_res["ts_partial"]
    check("typescript: tsconfig strict: true" in ts_partial_out, f"sibling tsconfig missing strict must fail: {ts_partial_out}")
    _, ts_sol_out = extra_res["ts_solution"]
    check("typescript: tsconfig strict: true" not in ts_sol_out, f"solution tsconfig referencing strict config must pass: {ts_sol_out}")
    status, output = extra_res["fe_missing"]
    check(status != 0 and "frontend: accessibility or token lint" in output and "frontend: UI state, accessibility, or viewport test runner" in output, f"frontend without a11y/token/UI tests must fail: {output}")
    status, output = extra_res["mig_missing"]
    check(status != 0 and "migrations: drift or destructive-DDL check" in output, f"migrations without drift check must fail: {output}")
    status, output = mode_res["valid"]
    check(status == 0 and "Setup check passed" in output, f"configured gates: expected setup check success, got exit {status}")
    status, output = mode_res["run-bounded"]
    check(status == 0 and "Setup check passed" in output, f"run_bounded gates: expected setup check success, got {status}: {output}")
    check(ms_status == 0 and "monorepo-engineering-standard" in ms_pointers["GEMINI.md"], f"workspace GEMINI.md expected monorepo-engineering-standard, got {ms_pointers['GEMINI.md']!r}")
    status, output = mode_res["split-ci"]
    check(status == 0 and "Setup check passed" in output, f"split static+runtime CI: expected setup check success, got {status}: {output}")
    status, output = mode_res["split-ci-partial"]
    check(status != 0 and "CI does not run scripts/gates.sh ci" in output, f"partial split CI without runtime must fail: {output}")
    status, output = mode_res["split-ci-mismatch"]
    check(status != 0 and "CI does not run scripts/gates.sh ci" in output, f"split CI against ci-only gates.sh must fail: {output}")
    check(not drift_issues, "; ".join(drift_issues))
    status, output = mode_res["differing-rules"]
    check(status == 0 and "Optional update: scripts/checks/check-rules.py differs from the skills copy" in output, f"differing check-rules should advise without failing check: {status} {output}")
    semgrep_notice = next((line for line in output.splitlines() if "scripts/checks/semgrep.yml" in line), "")
    check("missing rules: ts-no-raw-fetch-of-supplied-url" in semgrep_notice and "changed rules: ts-no-network-in-transaction;" in semgrep_notice and "never copy over project tuning" in semgrep_notice, f"differing semgrep rules should be named: {output}")
    check("project-only-rule" not in output, f"a rule only the project has is not drift: {output}")
    check("semgrep.yml" not in mode_res["valid"][1], f"matching semgrep rules flagged drift: {mode_res['valid'][1]}")
    status, output = mode_res["jenkins"]
    check(status == 0 and "Setup check passed" in output, f"Jenkinsfile single-line sh gates invocation expected pass: {status} {output}")
    ruby_ok_rc, ruby_ok_out = extra_res["ruby_ok"]
    check("ruby: rubocop" not in ruby_ok_out and "unverified" not in ruby_ok_out, f"configured Ruby CLI must not fail: {ruby_ok_out}")
    swift_ok_rc, swift_ok_out = extra_res["swift_ok"]
    check("swift: SwiftLint" not in swift_ok_out and "unverified" not in swift_ok_out, f"configured Swift CLI must not fail: {swift_ok_out}")
    _ = (ruby_ok_rc, swift_ok_rc)
    _, parent_ignored_out = extra_res["parent_ign"]
    for bridge in (".agents/skills/", ".claude/skills", ".codex/skills", ".cursor/skills"):
        check(f"{bridge} in .gitignore" not in parent_ignored_out, f"parent directory ignore must satisfy {bridge}: {parent_ignored_out}")
    check("cross-device continuity is unverified" not in parent_ignored_out, f"ignored vendor shims must not fire memory warning: {parent_ignored_out}")
    profile_cases = [
        ("Rust UI", {"Cargo.toml": "[dependencies]\nyew = \"1\"\n"}, {"frontend"}, {"rust"}),
        ("Android Gradle UI", {"build.gradle.kts": "plugins { id(\"com.android.application\") }"}, {"frontend"}, {"jvm"}),
        ("JVM Gradle server", {"build.gradle": "dependencies { implementation 'io.ktor:ktor-server-core' }"}, {"backend"}, {"jvm"}),
        (".NET solution", {"Example.sln": "", "Api.csproj": "<Project Sdk=\"Microsoft.NET.Sdk.Web\" />"}, {"backend"}, {"dotnet"}),
        ("Dart server", {"pubspec.yaml": "name: example\ndependencies:\n  shelf: ^1.0.0\n"}, {"backend"}, {"dart"}),
        ("Python server", {"pyproject.toml": "[project]\nname = 'example'\ndependencies = ['fastapi']\n"}, {"backend"}, {"python"}),
        ("Python CLI (non-web)", {"pyproject.toml": "[project]\nname = 'example'\ndependencies = ['click']\n"}, set(), {"python"}),
        ("Go CLI (non-web)", {"go.mod": "module example\n"}, set(), {"go"}),
        ("Go HTTP server", {"go.mod": "module example\nrequire github.com/gin-gonic/gin v1.10.0\n"}, {"backend"}, {"go"}),
        ("TS library (non-web)", {"package.json": '{"dependencies":{"zod":"1","typescript":"1"}}'}, set(), {"typescript"}),
        ("unknown JavaScript framework", {"package.json": '{"dependencies":{"unknown-ui":"1"}}'}, set(), {"javascript"}),
    ]
    for marker in sorted(DETECTOR["FRONTEND_JS"]):
        profile_cases.append(
            (f"JavaScript UI {marker}", {"package.json": json.dumps({"dependencies": {marker: "1"}})}, {"frontend"}, {"javascript"})
        )
    for marker in sorted(DETECTOR["BACKEND_JS"]):
        profile_cases.append(
            (f"JavaScript server {marker}", {"package.json": json.dumps({"dependencies": {marker: "1"}})}, {"backend"}, {"javascript"})
        )
    for name, files, expected_roles, expected_ecosystems in profile_cases:
        roles, ecosystems = detect_profile(files)
        check(roles == expected_roles and ecosystems == expected_ecosystems, f"profile detection: {name} expected {expected_roles}/{expected_ecosystems}, got {roles}/{ecosystems}")
    ignored_case = {
        "go.mod": "module example\nrequire github.com/gin-gonic/gin v1.10.0\n",
        ".gitignore": "ignored/\n",
        "ignored/package.json": '{"dependencies":{"next":"1","typescript":"1"}}\n',
    }
    with tempfile.TemporaryDirectory() as root:
        subprocess.run(["git", "init", "-q"], cwd=root, env=CLEAN_ENV, check=True)
        for name, body in ignored_case.items():
            path = Path(root, name)
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(body)
        detected = subprocess.run(
            [sys.executable, str(SCRIPT.with_name("detect-project.py")), root],
            capture_output=True,
            text=True,
            check=True,
        )
        parsed = json.loads(detected.stdout)
        check(parsed["parts"] == [{"dir": ".", "roles": ["backend"]}] and parsed["ecosystems"] == ["go"], f"ignored subfolder detection: expected Go backend only, got {parsed}")
    checks += len(hook_issues) if hook_issues else 1
    failures.extend(hook_issues)
    checks += len(sel_issues) if sel_issues else 1
    failures.extend(sel_issues)
    with tempfile.TemporaryDirectory() as no_skills_root:
        subprocess.run(["git", "init", "-q"], cwd=no_skills_root, env=CLEAN_ENV, check=True)
        subprocess.run(["bash", str(SCRIPT), "--cli", "all", no_skills_root], capture_output=True, text=True, env=CLEAN_ENV | {"SKILLS_SOURCE": str(SKILLS_SOURCE), "HOME": no_skills_root}, check=True)
        Path(no_skills_root, ".skills").unlink()
        for cfg_cmd in (
            json.loads(Path(no_skills_root, ".claude/settings.json").read_text())["hooks"]["PreToolUse"][0]["hooks"][0]["command"],
            json.loads(Path(no_skills_root, ".agents/hooks.json").read_text())["agentic-engineering-standard"]["PreToolUse"][0]["hooks"][0]["command"],
            json.loads(Path(no_skills_root, ".cursor/hooks.json").read_text())["hooks"]["preToolUse"][0]["command"],
        ):
            soft = subprocess.run(["/bin/sh", "-c", cfg_cmd], cwd=no_skills_root, input="{}", capture_output=True, text=True)
            check(soft.returncode == 0, f"missing .skills should soft-exit 0 for {cfg_cmd!r}, got {soft.returncode}: {soft.stderr}")
        broken_guard_dir = Path(no_skills_root, ".skills/agentic-engineering-standard/enforcement/hooks")
        broken_guard_dir.mkdir(parents=True)
        (broken_guard_dir / "guard.py").write_text("print('{\"decision\":\"allow\"}')\n")
        probe_res = subprocess.run(["bash", str(SCRIPT), "--check", no_skills_root], capture_output=True, text=True, env=CLEAN_ENV | {"SKILLS_SOURCE": str(SKILLS_SOURCE), "HOME": no_skills_root})
        check(probe_res.returncode != 0 and "hook smoke probe failed" in probe_res.stdout, f"broken guard.py must fail setup smoke probe: {probe_res.stdout!r}")
    for failure in failures:
        print(f"FAIL {failure}")
    print(f"{checks - len(failures)}/{checks} passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
