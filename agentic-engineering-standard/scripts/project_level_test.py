#!/usr/bin/env python3
import ast
import importlib.util
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path

SCRIPTS = Path(__file__).resolve().parent
SKILLS = SCRIPTS.parents[1]
HOOKS = SCRIPTS.parent / "enforcement/hooks"
CLEAN_ENV = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")} | {"AGENT_GUARD_ALWAYS_ON": "1"}
FAILURES: list[str] = []
TOTAL = [0]


def check(condition: bool, message: str) -> None:
    TOTAL[0] += 1
    if not condition:
        FAILURES.append(message)


def new_repo(base: Path, name: str, files: dict[str, str]) -> Path:
    root = base / name
    root.mkdir()
    subprocess.run(["git", "init", "-q"], cwd=root, env=CLEAN_ENV, check=True)
    for relative, body in files.items():
        path = root / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(body)
    return root


def setup(root: Path, *options: str) -> tuple[int, str]:
    environment = CLEAN_ENV | {"SKILLS_SOURCE": str(SKILLS), "HOME": str(root.parent)}
    result = subprocess.run(["bash", str(SCRIPTS / "setup-project.sh"), "--cli", "all", *options, str(root)], capture_output=True, text=True, env=environment)
    return result.returncode, result.stdout + result.stderr


def section(output: str, title: str) -> str:
    return output.partition(f"{title} (")[2].partition("\n\n")[0]


def visible_files(root: Path) -> list[str]:
    result = subprocess.run(["git", "status", "--porcelain", "-uall"], cwd=root, env=CLEAN_ENV, capture_output=True, text=True, check=True)
    return result.stdout.splitlines()


def verify_client(base: Path) -> None:
    root = new_repo(base, "client", {"package.json": '{"dependencies":{"express":"1","typescript":"1"}}\n', "README.md": "x\n"})
    before = visible_files(root)
    code, output = setup(root, "--level", "client")
    check(code == 0 and visible_files(root) == before, f"client setup must add nothing git can see: {code} {visible_files(root)} {output}")
    check((root / ".claude/skills").is_symlink() and (root / ".git/hooks/pre-commit").is_file(), "client setup must add local links and a local secret scan")
    code, output = setup(root, "--check")
    check(code == 0 and "level: client" in output, f"a client repo must pass after setup: {output}")
    (root / ".git/hooks/pre-commit").unlink(missing_ok=True)
    code, output = setup(root, "--check")
    check(code == 1 and "secret scan" in section(output, "Still missing"), f"a client repo without a secret scan must fail: {output}")


def verify_light(base: Path) -> None:
    root = new_repo(base, "light", {"tool.py": "print(1)\n", "requirements.txt": "rich\n"})
    code, output = setup(root, "--level", "light")
    check(code == 0 and json.loads((root / "agent-setup.json").read_text()) == {"level": "light"}, f"light level must be saved: {output}")
    check((root / "AGENTS.md").is_file() and not any((root / name).exists() for name in ("SPEC.md", "TASK.md", "docs", "scripts/gates.sh", "cspell.json")), f"light setup must stay small: {sorted(p.name for p in root.iterdir())}")
    code, output = setup(root, "--check")
    check(code == 0 and "strict type checking" in section(output, "Recommended"), f"light gaps must be recommendations: {output}")
    (root / "AGENTS.md").unlink(missing_ok=True)
    code, output = setup(root, "--check")
    check(code == 1 and "AGENTS.md" in section(output, "Still missing"), f"a light project still needs AGENTS.md: {output}")


def verify_full(base: Path) -> None:
    root = new_repo(base, "full", {"tool.py": "print(1)\n", "requirements.txt": "rich\n"})
    code, output = setup(root, "--check", "--level", "full")
    check(code == 1 and "level: full" in output and "SPEC.md" in section(output, "Still missing"), f"--check --level must show what a level would need: {output}")
    check(len(list(root.iterdir())) == 3, "looking at a level must create nothing")
    check("cspell" in section(output, "Recommended") and "cspell" not in section(output, "Still missing"), f"spelling must be a recommendation: {output}")
    (root / "agent-setup.json").write_text(json.dumps({"exceptions": {"types-and-lint": "generated prototype"}}))
    _, output = setup(root, "--check")
    check("strict type checking" in section(output, "Allowed exceptions") and "generated prototype" in output, f"an exception must be shown with its reason: {output}")


def verify_settings(base: Path) -> None:
    root = new_repo(base, "settings", {})
    bad = [
        ("{", "not valid JSON"),
        ('{"level":"loose"}', "level must be"),
        ('{"exceptions":{"secret-scan":"slow"}}', "secret-scan cannot be excepted"),
        ('{"exceptions":{"ci":""}}', "needs a reason"),
        ('{"exceptions":{"nonsense":"x"}}', "unknown exception"),
        ('{"checks":5}', "checks must be"),
        ('{"levl":"light"}', "unknown setting"),
    ]
    for body, expected in bad:
        (root / "agent-setup.json").write_text(body)
        code, output = setup(root, "--check")
        check(code == 1 and expected in section(output, "Still missing"), f"{body}: expected {expected!r}: {output}")
    (root / "agent-setup.json").write_text('{"level":"full"}')
    (root / ".agents").mkdir(exist_ok=True)
    (root / ".agents/setup.json").write_text('{"level":"client"}')
    _, output = setup(root, "--check")
    check("level: full" in output, f"a local file must not lower the tracked level: {output}")
    code, output = setup(root, "--level", "light")
    check(code == 2 and json.loads((root / "agent-setup.json").read_text()) == {"level": "full"}, f"--level must not change a saved level: {code} {output}")
    code, output = setup(root, "--level", "wrong")
    check(code == 2, f"an unknown --level must be refused: {code}")


def verify_declared_checks(base: Path) -> None:
    root = new_repo(base, "declared", {
        "agent-setup.json": '{"checks":"make check"}',
        ".husky/pre-commit": "gitleaks git --staged --redact .\nmake check\n",
        ".github/workflows/ci.yml": "steps:\n  - run: gitleaks git --redact .\n  - run: make check\n",
    })
    subprocess.run(["git", "config", "core.hooksPath", ".husky/_"], cwd=root, env=CLEAN_ENV, check=True)
    (root / ".husky/_").mkdir()
    (root / ".husky/_/pre-commit").write_text("#!/bin/sh\n")
    (root / ".husky/_/pre-commit").chmod(0o755)
    _, output = setup(root, "--check")
    check("gates.sh" not in section(output, "Still missing") and "does not run" not in section(output, "Still missing"), f"a declared command must replace gates.sh: {output}")
    (root / ".husky/pre-commit").write_text("gitleaks git --staged --redact .\n# make check\n")
    (root / ".github/workflows/ci.yml").write_text("steps:\n  - run: gitleaks git --redact .\n")
    _, output = setup(root, "--check")
    missing = section(output, "Still missing")
    check("pre-commit hook does not run `make check`" in missing and "CI does not run `make check`" in missing, f"a declared command must really run: {output}")


CI_SCAN = "steps:\n  - run: gitleaks git --redact .\n  - run: make check\n"
HOOK_SCAN = "gitleaks git --staged --redact .\nmake check\n"
EXPECTED_NAMES = {
    "secret-scan": ["scripts/gates.sh staged mode does not run gitleaks"],
    "ci-secret-scan": ["CI does not run gitleaks"],
    "spelling": ["jargon check", "cspell configuration", "scripts/gates.sh does not run cspell"],
    "rule-check": ["project rules or memory checks failed", "scripts/gates.sh does not run scripts/checks/check-rules.py"],
    "commit-message": ["commit-msg hook", ".git/hooks/commit-msg"],
    "gates": ["scripts/gates.sh with", "scripts/gates.sh is missing", "scripts/gates.sh still", "scripts/gates.sh does not run any test", "pre-commit hook", ".git/hooks/pre-commit"],
    "ci": ["CI does not run scripts/gates.sh", "CI still", "CI that runs"],
    "architecture": ["backend: "],
    "migrations": ["migrations: "],
    "ui-checks": ["frontend: "],
    "types-and-lint": ["typescript: ", "python: ", "go: ", "javascript: ", "rust: ", "jvm: ", "dotnet: ", "php: ", "ruby: ", "dart: ", "swift: "],
}


def load_script(name: str) -> object:
    spec = importlib.util.spec_from_file_location(name.replace("-", "_"), SCRIPTS / f"{name}.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def audit_messages() -> list[str]:
    messages = []
    for node in ast.walk(ast.parse((SCRIPTS / "audit-project.py").read_text())):
        if isinstance(node, ast.Call) and isinstance(node.func, ast.Attribute) and node.func.attr == "append" and getattr(node.func.value, "id", "") == "missing":
            value = node.args[0]
            parts = value.values if isinstance(value, ast.JoinedStr) else [value]
            messages.append("".join(part.value if isinstance(part, ast.Constant) else "x" for part in parts))
    return messages


def verify_names(base: Path) -> None:
    level = load_script("project-level")
    messages = audit_messages()
    check(len(messages) > 30, f"audit messages must be found: {len(messages)}")
    for message in messages:
        wanted = [name for name, starts in EXPECTED_NAMES.items() if message.startswith(tuple(starts))]
        check(wanted == [level.classify(message)[0]], f"{message!r}: wanted {wanted}, got {level.classify(message)[0]}")


def verify_lost_protection(base: Path) -> None:
    settings = '{"checks":"make check"}'
    root = new_repo(base, "lost", {"agent-setup.json": settings, "AGENTS.md": "rules\n", "TASK.md": "line\n" * 80, ".github/workflows/ci.yml": "steps:\n  - run: make check\n", ".git/hooks/pre-commit": HOOK_SCAN})
    _, output = setup(root, "--check")
    missing = section(output, "Still missing")
    for expected in ("project rules or memory checks failed", "scripts/checks/check-rules.py", "pre-commit is not executable", "CI does not run gitleaks", "secret scan before each commit"):
        check(expected in missing, f"declared checks must not hide {expected!r}: {output}")
    root = new_repo(base, "no-hook", {"agent-setup.json": settings, "scripts/gates.sh": 'case "$1" in\n  staged)\n    gitleaks git --staged .\n    make check\n    ;;\nesac\n'})
    _, output = setup(root, "--check")
    missing = section(output, "Still missing")
    check("secret scan before each commit" in missing and "does not run `make check`" in missing, f"gates.sh is no hook: {output}")
    root = new_repo(base, "spelling-command", {"agent-setup.json": '{"checks":"npm run lint && npx cspell ."}', ".github/workflows/ci.yml": "steps:\n  - run: gitleaks git .\n"})
    _, output = setup(root, "--check")
    check(section(output, "Still missing").count("does not run `npm run lint") == 2, f"the command's own words must not change what is required: {output}")
    for name, body in ((".pre-commit-config.yaml", "repos:\n  - hooks:\n      - id: gitleaks\n"), ("lefthook.yml", "pre-commit:\n  commands:\n    scan:\n      run: gitleaks git --staged .\n"), (".husky/pre-commit", "gitleaks git --staged .\n")):
        root = new_repo(base, f"unused-{Path(name).name}", {name: body})
        setup(root, "--level", "client")
        code, output = setup(root, "--check")
        check(code == 1 and f"{name} is not installed" in section(output, "Still missing"), f"{name} git does not run is no secret scan: {output}")
        hook = root / ".git/hooks/pre-commit"
        hook.write_text("#!/bin/sh\nexec pre-commit run\nlefthook run\n")
        hook.chmod(0o755)
        if name == ".husky/pre-commit":
            subprocess.run(["git", "config", "core.hooksPath", ".husky/_"], cwd=root, env=CLEAN_ENV, check=True)
            (root / ".husky/_").mkdir()
            hook.rename(root / ".husky/_/pre-commit")
        code, output = setup(root, "--check")
        check(code == 0, f"{name} that git runs is a secret scan: {output}")
    for name, body in ((".pre-commit-config.yaml", "repos:\n  - hooks:\n      - id: gitleaks\n"), ("lefthook.yml", "run: gitleaks git --staged .\n")):
        root = new_repo(base, f"mentioned-{name}", {name: body, ".git/hooks/pre-commit": "#!/bin/sh\n# pre-commit hook, not lefthook run\nnpm test\n"})
        (root / ".git/hooks/pre-commit").chmod(0o755)
        setup(root, "--level", "client")
        code, output = setup(root, "--check")
        check(code == 1 and f"{name} is not installed" in output, f"a comment does not install {name}: {output}")
    root = new_repo(base, "light-off", {"tool.py": "print(1)\n"})
    setup(root, "--level", "light")
    (root / ".git/hooks/pre-commit").chmod(0o644)
    code, output = setup(root, "--check")
    check(code == 1 and "secret scan before each commit" in section(output, "Still missing"), f"a hook git skips is no secret scan: {output}")
    elsewhere = base / "elsewhere"
    elsewhere.mkdir()
    root = new_repo(base, "moved-hooks", {"tool.py": "print(1)\n"})
    subprocess.run(["git", "config", "core.hooksPath", str(elsewhere)], cwd=root, env=CLEAN_ENV, check=True)
    code, output = setup(root, "--level", "light")
    check(code == 0 and not list(elsewhere.iterdir()) and "secret scan before each commit" in section(output, "Still missing"), f"a shared hooks folder is reported, not written: {output}")


def verify_worktrees(base: Path) -> None:
    for level in ("light", "client"):
        root = new_repo(base, f"main-{level}", {"tool.py": "print(1)\n"})
        subprocess.run(["git", "-c", "user.email=t@example.com", "-c", "user.name=T", "commit", "-q", "--allow-empty", "-m", "x"], cwd=root, env=CLEAN_ENV, check=True)
        if level == "client":
            setup(root, "--level", level)
        copy = base / f"copy of {level}"
        subprocess.run(["git", "worktree", "add", "-q", "-b", "copy", str(copy)], cwd=root, env=CLEAN_ENV, check=True)
        code, output = setup(copy, *([] if level == "client" else ["--level", level]))
        check(code == 0 and f"level: {level}" in output and (root / ".git/hooks/pre-commit").is_file(), f"{level} setup must work in a linked worktree: {code} {output}")
        code, output = setup(copy, "--check")
        check(code == 0 and "git repository" not in output, f"a set-up {level} worktree must pass the check: {output}")
        if level == "client":
            check(visible_files(copy) == [], f"a client worktree must stay clean: {visible_files(copy)}")


def verify_level_changes(base: Path) -> None:
    root = new_repo(base, "established", {"TASK.md": "x\n", "docs/AUDIT_BACKLOG.md": "x\n"})
    code, output = setup(root, "--level", "client")
    check(code == 2 and not (root / ".agents/setup.json").exists(), f"a full project must not be lowered: {code} {output}")
    broken = '{"checks": "make check",}'
    (root / "agent-setup.json").write_text(broken)
    code, output = setup(root, "--level", "full")
    check(code == 2 and (root / "agent-setup.json").read_text() == broken, f"a broken settings file must be kept: {code} {output}")
    root = new_repo(base, "tracked-notes", {"package.json": '{"dependencies":{"express":"1"}}\n', ".github/copilot-instructions.md": "theirs\n", ".cursor/rules/standards.mdc": "theirs\n"})
    setup(root, "--level", "client")
    kept = [(root / name).read_text() for name in (".github/copilot-instructions.md", ".cursor/rules/standards.mdc")]
    root = new_repo(base, "tracked-link", {"team/skill.md": "x\n"})
    (root / ".claude").mkdir()
    (root / ".claude/skills").symlink_to("../team")
    subprocess.run(["git", "add", "-A"], cwd=root, env=CLEAN_ENV, check=True)
    before = visible_files(root)
    setup(root, "--level", "client")
    code, output = setup(root, "--check")
    check(code == 0 and visible_files(root) == before and os.readlink(root / ".claude/skills") == "../team", f"client setup must keep a tracked link: {output}")
    check(kept == ["theirs\n", "theirs\n"], f"client setup must not change the owners' files: {kept}")


def verify_other_tools(base: Path) -> None:
    audit = load_script("audit-project")
    cases = [
        ("biome.json", '{"noFloatingPromises": "error"}', False),
        ("biome.json", '{"noFloatingPromises": {"level": "error"}}', False),
        ("biome.json", '{"noFloatingPromises": "off"}', True),
        ("biome.jsonc", '// "noFloatingPromises": "error"\n{}', True),
        (".oxlintrc.json", '{"typescript/no-floating-promises": ["deny"]}', False),
        (".oxlintrc.json", '{"typescript/no-floating-promises": "allow"}', True),
    ]
    for index, (name, body, wanted) in enumerate(cases):
        root = new_repo(base, f"tool-{index}", {name: body, "tsconfig.json": '{"compilerOptions":{"strict":true}}', "examples/tsconfig.json": '{"compilerOptions":{"strict":false}}'})
        missing: list[str] = []
        audit.audit_ecosystems(root, "typescript", [], [], missing)
        check(any("no-floating-promises" in item for item in missing) == wanted, f"{name} {body}: {missing}")
        check(not any("tsconfig strict" in item for item in missing), f"example settings must not count: {missing}")
    (root / "src").mkdir()
    (root / "src/tsconfig.json").write_text('{"compilerOptions":{"strict":false}}')
    missing = []
    audit.audit_ecosystems(root, "typescript", [], [], missing)
    check(any("tsconfig strict" in item for item in missing), "loose settings of own code must count")


def verify_added_tool(base: Path) -> None:
    root = new_repo(base, "added-tool", {"package.json": '{"dependencies":{"express":"1"}}\n'})
    setup(root, "--level", "full")
    (root / ".cursor/rules/backend-api.mdc").unlink()
    code, output = setup(root, "--shims-only")
    check(code == 0 and (root / ".cursor/rules/backend-api.mdc").is_file(), f"adding local tool files must work with Cursor: {code} {output}")


def verify_edit_hooks(base: Path) -> None:
    for level, blocked in (("full", True), ("light", False), ("client", False)):
        root = new_repo(base, f"edit-{level}", {"agent-setup.json": json.dumps({"level": level}), "src/a.py": "# note\nx = 1\n"})
        (root / ".skills").symlink_to(SKILLS)
        payload = {"cwd": str(root), "tool_name": "Edit", "tool_input": {"file_path": str(root / "src/a.py")}}
        for hook in ("post-edit-check.py", "stop-check.py"):
            result = subprocess.run([sys.executable, str(HOOKS / hook)], input=json.dumps(payload), capture_output=True, text=True, env=CLEAN_ENV)
            check(result.returncode == 0 and ("block" in result.stdout) == blocked, f"{hook} at {level}: wanted blocked={blocked}: {result.stdout}{result.stderr}")
        note = subprocess.run([sys.executable, str(HOOKS / "session-check.py")], input=json.dumps(payload), capture_output=True, text=True, env=CLEAN_ENV | {"HOME": str(base)})
        check(("docs/AUDIT_BACKLOG.md" in note.stdout) == blocked, f"session note at {level}: {note.stdout}")


def main() -> int:
    with tempfile.TemporaryDirectory() as tmp:
        base = Path(tmp)
        for verify in (verify_client, verify_light, verify_full, verify_settings, verify_declared_checks, verify_names, verify_lost_protection, verify_worktrees, verify_level_changes, verify_other_tools, verify_added_tool, verify_edit_hooks):
            verify(base)
    for failure in FAILURES:
        print(f"FAIL {failure}")
    print(f"{TOTAL[0] - len(FAILURES)}/{TOTAL[0]} passed")
    return 1 if FAILURES else 0


if __name__ == "__main__":
    sys.exit(main())
