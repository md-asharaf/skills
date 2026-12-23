#!/usr/bin/env python3
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
from collections.abc import Callable
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

SCRIPTS = Path(__file__).resolve().parent
SKILLS = SCRIPTS.parents[1]
HOOKS = SCRIPTS.parent / "enforcement/hooks"
CLEAN_ENV = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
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
    result = subprocess.run(["bash", str(SCRIPTS / "setup-project.sh"), "--cli", "claude", *options, str(root)], capture_output=True, text=True, env=environment)
    return result.returncode, result.stdout + result.stderr


def section(output: str, title: str) -> str:
    return output.partition(f"{title} (")[2].partition("\n\n")[0]


def commit_as(root: Path, email: str) -> None:
    subprocess.run(["git", "-c", f"user.email={email}", "-c", "user.name=T", "commit", "-q", "--allow-empty", "-m", "x"], cwd=root, env=CLEAN_ENV, check=True)


def verify_level_is_asked(base: Path) -> None:
    cases = [
        ("notes", {"README.md": "# notes\n"}, "light", "notes"),
        ("script", {"run.sh": "echo hi\n"}, "light", "script"),
        ("infrastructure", {"main.tf": 'resource "x" "y" {}\n'}, "light", "infrastructure"),
        ("server", {"requirements.txt": "fastapi\n"}, "full", "server"),
        ("site", {"package.json": '{"dependencies":{"next":"1"}}'}, "full", "UI"),
    ]
    for name, files, level, reason in cases:
        root = new_repo(base, name, files)
        for options in ((), ("--check",)):
            code, output = setup(root, *options)
            left = {path.name for path in root.iterdir()} - {".git"}
            check(code == 1 and f"Suggested level: {level}" in output and reason in output, f"{name} {options}: wanted {level} because of {reason}: {code} {output}")
            check(left == {Path(file).parts[0] for file in files}, f"{name} {options} must create nothing: {left}")
    root = new_repo(base, "theirs", {"requirements.txt": "fastapi\n"})
    commit_as(root, "other@example.com")
    subprocess.run(["git", "config", "user.email", "me@example.com"], cwd=root, env=CLEAN_ENV, check=True)
    check("Suggested level: client" in setup(root)[1], "a repository with only other people's commits is a client repository")
    commit_as(root, "me@example.com")
    check("Suggested level: full" in setup(root)[1], "a repository with own commits is no client repository")
    root = new_repo(base, "established", {"TASK.md": "x\n", "docs/AUDIT_BACKLOG.md": "x\n"})
    check("level: full" in setup(root, "--check")[1], "a project already set up stays full")


def verify_local_checks_are_theirs(base: Path) -> None:
    root = new_repo(base, "own-rules", {"requirements.txt": "fastapi\n"})
    setup(root, "--level", "full")
    (root / "scripts/checks/semgrep.yml").write_text("rules:\n  - id: only-ours\n")
    (root / "cspell.json").write_text('{"flagWords":["ours"]}')
    for name in ("scripts/checks/check-rules.py", "scripts/gates.sh"):
        path = root / name
        path.write_text(path.read_text() + "\ntrue\n")
    _, output = setup(root, "--check")
    check("differs" not in output and "outdated" not in output and "Optional update" not in output, f"own checks must not be compared: {output}")


def verify_advice(base: Path) -> None:
    cases = [
        ("shell", {"run.sh": "echo hi\n"}, ["shellcheck"], ["semgrep", "cspell", "commit-msg", "gates.sh", "Conventional"]),
        ("shell-done", {"run.sh": "echo hi\n", "Makefile": "check:\n\tshellcheck run.sh\n"}, [], ["shellcheck"]),
        ("terraform", {"main.tf": "x\n"}, ["tflint"], ["eslint", "no tests found"]),
        ("docker", {"Dockerfile": "FROM x\n", "a.go": "package a\n"}, ["hadolint", "no tests found"], []),
        ("pages", {"index.html": "<p>\n"}, ["html-validate"], ["no tests found"]),
        ("package", {"package.json": '{"name":"p","exports":"./i.js"}', "i.js": "1\n", "i.test.js": "1\n"}, ["publint"], ["no tests found"]),
        ("docs", {"README.md": "x\n"}, [], ["one command", "shellcheck", "tests"]),
    ]
    for name, files, wanted, unwanted in cases:
        root = new_repo(base, f"advice-{name}", files)
        code, output = setup(root, "--level", "light")
        advice = section(output, "Recommended")
        check(code == 0 and all(word in advice for word in wanted) and not any(word in advice for word in unwanted), f"{name}: wanted {wanted}, not {unwanted}: {advice}")
    root = new_repo(base, "advice-full", {"package.json": '{"dependencies":{"next":"1","typescript":"1"}}'})
    setup(root, "--level", "full")
    _, output = setup(root, "--check")
    check("frontend: " in section(output, "Recommended") and "typescript: " in section(output, "Recommended") and "frontend: " not in section(output, "Still missing"), f"tools are recommended, not demanded: {output}")
    root = new_repo(base, "advice-client", {"run.sh": "echo hi\n"})
    check("shellcheck" not in setup(root, "--level", "client")[1], "client repositories get no advice")


def verify_fitting_files(base: Path) -> None:
    cases = [
        ("py-rules", {"requirements.txt": "fastapi\n"}, "py-sql-fstring-injection", "ts-no"),
        ("ts-rules", {"package.json": '{"dependencies":{"express":"1","typescript":"1"}}'}, "ts-no-sql-string-interpolation", "ui-prefer"),
        ("ui-rules", {"package.json": '{"dependencies":{"next":"1"}}'}, "ui-prefer-shared-controls", "py-"),
    ]
    for name, files, wanted, unwanted in cases:
        root = new_repo(base, name, files)
        setup(root, "--level", "full")
        rules = (root / "scripts/checks/semgrep.yml").read_text()
        check(rules.startswith("rules:\n") and wanted in rules and f"id: {unwanted}" not in rules, f"{name}: rules must fit the project: {rules[:300]}")
    root = new_repo(base, "no-rules", {"run.sh": "echo hi\n"})
    setup(root, "--level", "full")
    check(not (root / "scripts/checks/semgrep.yml").exists() and "semgrep" not in setup(root, "--check")[1], "a project no rule fits gets no semgrep file")
    root = new_repo(base, "own-command", {"agent-setup.json": '{"level":"full","checks":"make check"}', "Makefile": "check:\n\ttrue\n"})
    setup(root)
    hook = (root / ".git/hooks/pre-commit").read_text()
    check(not (root / "scripts/gates.sh").exists() and "gitleaks git --staged" in hook and hook.rstrip().endswith("make check"), f"an own check command replaces gates.sh: {hook}")
    _, output = setup(root, "--check")
    check("make check" not in section(output, "Still missing") and "secret scan" not in section(output, "Still missing"), f"the created hook must satisfy the check: {output}")


def verify_exceptions_apply(base: Path) -> None:
    source = "# note\ndef f(a, b, c, d, e, g):\n    return a\n"
    root = new_repo(base, "excepted", {"agent-setup.json": json.dumps({"level": "full", "exceptions": {"comment": "teaching code"}})})
    setup(root)
    (root / "src").mkdir()
    (root / "src/a.py").write_text(source)
    payload = json.dumps({"cwd": str(root), "tool_name": "Edit", "tool_input": {"file_path": str(root / "src/a.py")}})
    for hook in ("post-edit-check.py", "stop-check.py"):
        answer = subprocess.run([sys.executable, str(HOOKS / hook)], input=payload, capture_output=True, text=True, env=CLEAN_ENV).stdout
        check("params" in answer and " comment: " not in answer, f"{hook} must follow the exception and nothing else: {answer}")
    answer = subprocess.run([sys.executable, "scripts/checks/check-rules.py", "--include-untracked"], cwd=root, capture_output=True, text=True, env=CLEAN_ENV).stdout
    check("params" in answer and "a.py:1 comment" not in answer, f"the commit check must follow the exception: {answer}")
    _, output = setup(root, "--check")
    check("comment: teaching code" in section(output, "Allowed exceptions"), f"a rule exception must be listed: {output}")
    (root / "scripts/checks/check-rules.py").write_text("print('check-rules: 0 problem(s)')\n")
    check("ignores the exceptions" in section(setup(root, "--check")[1], "Recommended"), "a rule check that ignores exceptions must be reported")
    (root / "agent-setup.json").write_text(json.dumps({"exceptions": {"rule-check": "too strict"}}))
    check("name one rule" in section(setup(root, "--check")[1], "Still missing"), "the whole rule check cannot be excepted")
    (root / "agent-setup.json").write_text(json.dumps({"exceptions": {"comment": ""}}))
    answer = subprocess.run([sys.executable, str(HOOKS / "post-edit-check.py")], input=payload, capture_output=True, text=True, env=CLEAN_ENV).stdout
    check(" comment: " in answer, f"an exception without a reason must not count: {answer}")


def verify_old_code(base: Path) -> None:
    root = new_repo(base, "old-code", {"src/a.py": "# old note\nx = 1\ny = 2\n", "src/b.py": "z = 1\n"})
    _, output = setup(root, "--level", "full")
    check("recorded 1 existing problem(s) in 1 file(s)" in section(output, "Owner actions"), f"old problems must be recorded and reported: {output}")
    payload = json.dumps({"cwd": str(root), "tool_name": "Edit", "tool_input": {"file_path": str(root / "src/a.py")}})
    steps = [("# old note\nx = 1\ny = 3\n", False), ("# old note\n# more\nx = 1\n", True), ("x = 1\ny = 3\n", False)]
    for body, blocked in steps:
        (root / "src/a.py").write_text(body)
        subprocess.run(["git", "add", "-A"], cwd=root, env=CLEAN_ENV, check=True)
        edit = subprocess.run([sys.executable, str(HOOKS / "post-edit-check.py")], input=payload, capture_output=True, text=True, env=CLEAN_ENV).stdout
        commit = subprocess.run([sys.executable, "-I", "scripts/checks/check-rules.py", "--staged"], cwd=root, capture_output=True, text=True, env=CLEAN_ENV).stdout
        check((" comment: " in edit) == blocked and (" comment: " in commit) == blocked, f"{body!r}: wanted blocked={blocked}: {edit} {commit}")
    (root / "scripts/checks/known-problems.json").write_text("{")
    (root / "src/b.py").write_text("# x\n")
    edit = subprocess.run([sys.executable, str(HOOKS / "post-edit-check.py")], input=payload.replace("a.py", "b.py"), capture_output=True, text=True, env=CLEAN_ENV).stdout
    check(" comment: " in edit, f"a broken record must hide nothing: {edit}")


def rules(root: Path, *options: str) -> str:
    return subprocess.run([sys.executable, "scripts/checks/check-rules.py", *options], cwd=root, capture_output=True, text=True, env=CLEAN_ENV).stdout


def stage(root: Path) -> None:
    subprocess.run(["git", "add", "-A"], cwd=root, env=CLEAN_ENV, check=True)


def verify_nothing_slips(base: Path) -> None:
    root = new_repo(base, "in-use", {"src/a.py": "x = 1\n"})
    setup(root, "--level", "full")
    (root / "src/a.py").write_text("# note\nx = 1\n")
    (root / "scripts/checks/check-rules.py").unlink()
    setup(root)
    check(not (root / "scripts/checks/known-problems.json").exists() and " comment: " in rules(root, "--include-untracked"), "setup must not hide new problems of a project in use")
    for short in ("--rec", "--record"):
        check("recorded" not in rules(root, short), f"{short} must not stand for --record-known")
    stage(root)
    (root / "scripts/checks/known-problems.json").write_text('{"src/a.py": {"comment": 9}}')
    (root / "scripts/checks/rules-allow.txt").write_text("*\n")
    (root / "agent-setup.json").write_text('{"level":"full","exceptions":{"comment":"x"}}')
    check(" comment: " in rules(root, "--staged"), "settings outside the commit must not loosen the commit check")
    stage(root)
    check(" comment: " not in rules(root, "--staged"), "settings inside the commit count")
    root = new_repo(base, "invalid", {"agent-setup.json": '{"level":"full"}'})
    setup(root)
    (root / "a.py").write_text("# note\nx = 1\n")
    for body in ('{"level":"bogus","exceptions":{"comment":"x"}}', '{"exceptions":{"comment":"x","rule-check":"x"}}', '{"exceptions":{"comment":"x","made-up":"x"}}'):
        (root / "agent-setup.json").write_text(body)
        check(" comment: " in rules(root, "--include-untracked"), f"exceptions in invalid settings must not count: {body}")
    (root / "agent-setup.json").unlink()
    (root / ".agents/setup.json").write_text('{"level":"full","exceptions":{"comment":"x"}}')
    check("belong in the tracked agent-setup.json" in section(setup(root, "--check")[1], "Still missing"), "exceptions nobody else can see must be reported")


def verify_old_duplicates(base: Path) -> None:
    body = "".join(f"value_{number} = {number}\n" for number in range(14))
    root = new_repo(base, "twins", {"src/a.py": body, "src/b.py": body})
    commit_as(root, "t@example.com")
    setup(root, "--level", "full")
    for name in ("a", "b"):
        (root / f"src/{name}.py").write_text(body + f"{name} = 1\n")
        stage(root)
        check("duplication" not in rules(root, "--staged"), f"an old duplicate must not block a change to {name}.py")
        (root / f"src/{name}.py").write_text(body)
    fresh = "".join(f"fresh_{number} = {number}\n" for number in range(14))
    (root / "src/a.py").write_text(body + fresh)
    (root / "src/0.py").write_text(fresh)
    stage(root)
    check("duplication" in rules(root, "--include-untracked"), "a new duplicate must not use the place of an old one")
    (root / "src/a.py").write_text(body)
    (root / "src/0.py").unlink()
    (root / "src/c.py").write_text(body)
    stage(root)
    check("src/c.py" in rules(root, "--staged"), "a third copy is new")


def verify_duplicate_order(base: Path) -> None:
    body = "".join(f"value_{number} = {number}\n" for number in range(14))
    root = new_repo(base, "order", {"b.py": body})
    stage(root)
    commit_as(root, "t@example.com")
    (root / "a.py").write_text(body)
    setup(root, "--level", "full")
    stage(root)
    check("duplication" not in rules(root), "an old duplicate must stay known once its files are tracked")


def verify_plain_folder(base: Path) -> None:
    root = base / "plain folder"
    (root / "node_modules").mkdir(parents=True)
    (root / "main.py").write_text("x = 1\n")
    (root / "node_modules/x.sh").write_text("x\n")
    _, output = setup(root)
    check("a library or tool" in output and not (root / ".git").exists(), f"a folder without git must be understood and left alone: {output}")
    _, output = setup(root, "--check", "--level", "light")
    check("no tests found" in output and "shellcheck" not in output, f"advice must work without git and skip installed packages: {output}")


def verify_names_agree(base: Path) -> None:
    sys.path[:0] = [str(SCRIPTS), str(HOOKS)]
    import hook_utils
    import rule_exceptions
    names = set(re.findall(r'^    \("([a-z-]+)", re\.compile', (SCRIPTS / "project-level.py").read_text(), re.MULTILINE))
    check(names == set(rule_exceptions.SETUP_CHECKS) and hook_utils.LEVELS == rule_exceptions.LEVELS, f"check names and levels must agree everywhere: {names ^ set(rule_exceptions.SETUP_CHECKS)}")


def verify_installed_hooks_keep_working(base: Path) -> None:
    root = new_repo(base, "older-hook", {"README.md": "# x\n"})
    setup(root, "--level", "full")
    (root / "a.py").write_text("# note\nx = 1\n")
    payload = json.dumps({"cwd": str(root), "tool_name": "Edit", "tool_input": {"file_path": str(root / "a.py")}})
    older = base / "older-hooks"
    shutil.copytree(HOOKS, older / "enforcement/hooks")
    utils = older / "enforcement/hooks/hook_utils.py"
    current = utils.read_text()
    utils.write_text(current.replace('"drop_known"', '"load_allowlist"').replace('module.read_allowlist(root, "scripts/checks/rules-allow.txt")', 'module.load_allowlist(root / "scripts/checks/rules-allow.txt")'))
    check(utils.read_text().count("load_allowlist") == 2, "the older hook must be recreated")
    result = subprocess.run([sys.executable, str(older / "enforcement/hooks/post-edit-check.py")], input=payload, capture_output=True, text=True, env=CLEAN_ENV | {"SKILLS_SOURCE": str(SCRIPTS.parents[1])})
    check(" comment: " in result.stdout, f"hooks installed before this version must keep checking: {result.stdout}{result.stderr}")


def verify_moving_to_full(base: Path) -> None:
    root = new_repo(base, "grown", {"t.py": "# old\nx = 1\n"})
    setup(root, "--level", "light")
    (root / "agent-setup.json").write_text('{"level":"full"}')
    _, output = setup(root)
    check("--record-known" in section(output, "Owner actions") and not (root / "scripts/checks/known-problems.json").exists(), f"the owner must be offered the list of old problems: {output}")
    clean = new_repo(base, "grown-clean", {"t.py": "x = 1\n"})
    setup(clean, "--level", "light")
    (clean / "agent-setup.json").write_text('{"level":"full"}')
    check("--record-known" not in setup(clean)[1], "clean code needs no list of old problems")
    rules(root, "--include-untracked")
    check(not (root / "scripts/checks/__pycache__").exists(), "the rule check must leave no files in the project")


def verify_subfolder(base: Path) -> None:
    root = new_repo(base, "nested", {"sub/a.py": "# old\nx = 1\n", "sub/scripts/checks/rules-allow.txt": "sub/a.py comment\n"})
    stage(root)
    command = [sys.executable, str(SCRIPTS / "check-rules.py"), "--staged"]
    for options in (["sub"], ["--allow", str(root / "sub/scripts/checks/rules-allow.txt"), "sub"]):
        output = subprocess.run([*command, *options], cwd=root, capture_output=True, text=True, env=CLEAN_ENV).stdout
        check(" comment: " not in output, f"a subfolder's own allowlist must count: {options} {output}")


def main() -> int:
    parts: list[Callable[[Path], None]] = [verify_level_is_asked, verify_local_checks_are_theirs, verify_advice, verify_fitting_files, verify_exceptions_apply, verify_old_code, verify_nothing_slips, verify_old_duplicates, verify_duplicate_order, verify_plain_folder, verify_names_agree, verify_installed_hooks_keep_working, verify_moving_to_full, verify_subfolder]
    with tempfile.TemporaryDirectory() as tmp, ThreadPoolExecutor(max_workers=4) as pool:
        bases = [Path(tmp, part.__name__) for part in parts]
        for base in bases:
            base.mkdir()
        for future in [pool.submit(part, base) for part, base in zip(parts, bases)]:
            future.result()
    for failure in FAILURES:
        print(f"FAIL {failure}")
    print(f"{TOTAL[0] - len(FAILURES)}/{TOTAL[0]} passed")
    return 1 if FAILURES else 0


if __name__ == "__main__":
    sys.exit(main())
