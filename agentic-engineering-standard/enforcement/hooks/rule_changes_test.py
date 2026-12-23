#!/usr/bin/env python3
import importlib.util
import json
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

HOOK = Path(__file__).with_name("rule-changes.py")
STATE = tempfile.TemporaryDirectory()
CLEAN_ENV = {name: value for name, value in os.environ.items() if not name.startswith("GIT_")} | {"XDG_STATE_HOME": STATE.name}
FILES = {
    "package.json": json.dumps({"scripts": {"test": "vitest"}, "dependencies": {"zod": "1", "old": "1"}}),
    "eslint.config.ts": "export default [{ rules: { 'no-console': 'error', 'max-depth': 'error' } }]\n",
    ".github/workflows/verify.yml": "on: push\n",
    "tsconfig.json": "{}\n",
    "src/a.ts": "export const a = 1\n",
}
failures: list[str] = []
checks = 0


def check(condition: bool, message: str) -> None:
    global checks
    checks += 1
    if not condition:
        failures.append(message)


def git(root: Path, *arguments: str) -> None:
    subprocess.run(["git", "-c", "user.email=t@example.com", "-c", "user.name=T", *arguments], cwd=root, env=CLEAN_ENV, check=True, capture_output=True)


def new_repo(base: Path, name: str, has_remote: bool = True) -> Path:
    root = base / name
    root.mkdir()
    git(root, "init", "-q", "-b", "main")
    write(root, FILES)
    git(root, "add", "-A")
    git(root, "commit", "-q", "-m", "init")
    if has_remote:
        git(base, "clone", "-q", "--bare", str(root), f"{name}.git")
        git(root, "remote", "add", "origin", str(base / f"{name}.git"))
        git(root, "fetch", "-q")
        git(root, "branch", "-q", "--set-upstream-to=origin/main")
    return root


def write(root: Path, files: dict[str, str]) -> None:
    for relative, body in files.items():
        (root / relative).parent.mkdir(parents=True, exist_ok=True)
        (root / relative).write_text(body)


def ask_hook(cwd: Path, command: str | None = None, path: str = os.environ["PATH"]) -> str:
    payload = {"cwd": str(cwd), "hook_event_name": "Stop"} if command is None else {"cwd": str(cwd), "hook_event_name": "PostToolUse", "tool_name": "Bash", "tool_input": {"command": command}}
    result = subprocess.run([sys.executable, str(HOOK)], input=json.dumps(payload), capture_output=True, text=True, env=CLEAN_ENV | {"PATH": path})
    check(result.returncode == 0 and not result.stderr, f"the hook must never fail: {result.returncode} {result.stderr}")
    if not result.stdout.strip():
        return ""
    answer = json.loads(result.stdout)
    check("decision" not in answer and "permissionDecision" not in result.stdout, f"the summary must never stop work: {answer}")
    return answer["systemMessage"]


def verify_rule_files() -> None:
    sys.path.insert(0, str(HOOK.parent))
    spec = importlib.util.spec_from_file_location("rule_changes", HOOK)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    named = (
        "AGENTS.md apps/api/CLAUDE.md GEMINI.md HARD-RULES.md .cursorrules .windsurfrules agent-setup.json .agents/setup.json .claude/agents/a.md .codex/hooks.json .cursor/hooks.json "
        "managed-settings.json agentic-engineering-standard/rules/a.md .husky/pre-commit .pre-commit-config.yaml lefthook.yml scripts/gates.sh scripts/checks/semgrep.yml scripts/verify-all.mjs "
        ".github/workflows/a.yml .circleci/config.yml .gitlab-ci.yml Jenkinsfile azure-pipelines.yml bitbucket-pipelines.yml eslint.config.ts .eslintrc.json biome.jsonc .stylelintrc stylelint.config.js "
        "vitest.config.ts jest.config.js playwright.config.mjs pytest.ini cspell.json .cspell.json cspell.config.yaml packages/eslint-config/index.js tsconfig.base.json .dependency-cruiser.cjs ruff.toml .ruff.toml mypy.ini "
        "pyrightconfig.json .importlinter setup.cfg .gitleaksignore .gitleaks.toml .semgrep.yml .golangci.yml clippy.toml deny.toml rustfmt.toml phpstan.neon psalm.xml deptrac.yaml "
        "analysis_options.yaml Directory.Build.props .editorconfig apps/web/package.json pyproject.toml requirements-dev.txt go.mod Cargo.toml composer.json pubspec.yaml Gemfile pom.xml build.gradle.kts App.csproj"
    )
    missed = [name for name in named.split() if not module.RULE_FILES.search(name)]
    wrong = [name for name in "src/package_json.py docs/DECISIONS.md TASK.md src/a.ts package-lock.json src/agents/a.ts".split() if module.RULE_FILES.search(name)]
    check(not missed and not wrong, f"rule files missed: {missed}; ordinary files listed: {wrong}")


def verify_summary(base: Path) -> None:
    root = new_repo(base, "main repo")
    check(ask_hook(root) == "", "nothing changed, nothing to say")
    write(root, {"src/a.ts": "export const a = 2\n"})
    check(ask_hook(root) == "", "ordinary code is not a rule file")
    write(root, {
        "package.json": json.dumps({"scripts": {"test": "true"}, "dependencies": {"zod": "2"}, "devDependencies": {"left-pad": "1"}}),
        "eslint.config.ts": "export default [{ rules: { 'no-console': 'off', 'max-depth': 'error' } }]\n",
        "apps/api/AGENTS.md": "# x\n",
    })
    (root / "tsconfig.json").unlink()
    git(root, "add", "-A")
    git(root, "commit", "-q", "-m", "x")
    shown = ask_hook(root, "git commit -m x")
    for wanted in ("added left-pad", "removed old", "changed script test", "turned off no-console", "apps/api/AGENTS.md", "new file", "tsconfig.json", "deleted"):
        check(wanted in shown, f"the summary must show {wanted!r}: {shown}")
    check("src/a.ts" not in shown and "verify.yml" not in shown and "max-depth" not in shown, f"only changed rule files belong in it: {shown}")
    check(ask_hook(root) == "" and ask_hook(root, "git commit -m x") == "", "the same summary is shown once")
    write(root, {".github/workflows/verify.yml": "on: pull_request\n"})
    check("verify.yml" in ask_hook(root), "a later uncommitted change must be shown when the turn ends")
    git(root, "add", "-A")
    git(root, "commit", "-q", "-m", "y")
    git(root, "push", "-q")
    write(root, {"tsconfig.json": "{ }\n"})
    check("tsconfig.json" in ask_hook(root), "a new file is shown")
    git(root, "add", "-A")
    git(root, "commit", "-q", "-m", "z")
    git(root, "push", "-q")
    write(root, {"tsconfig.json": "{  }\n", ".github/workflows/verify.yml": "on: push\n"})
    check("tsconfig.json: changed" in ask_hook(root), "a change after a push is shown")
    git(root, "commit", "-q", "-a", "-m", "z")
    git(root, "push", "-q")
    write(root, {"tsconfig.json": "{   }\n", ".github/workflows/verify.yml": "on: pull_request\n"})
    check("tsconfig.json: changed" in ask_hook(root), "the same words after another push are a new change")


def verify_package_file(base: Path) -> None:
    root = new_repo(base, "package")
    package = {"dependencies": {"eslint": "9"}, "eslintConfig": {"rules": {"a": "error"}}, "lint-staged": {"*": "eslint"}}
    write(root, {"package.json": json.dumps(package)})
    git(root, "commit", "-q", "-a", "-m", "x")
    git(root, "push", "-q")
    write(root, {"package.json": json.dumps({"dependencies": {"eslint": "1"}, "eslintConfig": {"rules": {"a": "off"}}})})
    shown = ask_hook(root)
    for wanted in ("updated eslint", "changed eslintConfig, lint-staged"):
        check(wanted in shown, f"package.json must show {wanted!r}: {shown}")


def verify_unshared_branch(base: Path) -> None:
    root = new_repo(base, "branch")
    subprocess.run(["git", "remote", "set-head", "origin", "--delete"], cwd=root, env=CLEAN_ENV, capture_output=True)
    git(root, "checkout", "-q", "--no-track", "-b", "topic")
    write(root, {"tsconfig.json": "{ }\n"})
    git(root, "commit", "-q", "-a", "-m", "x")
    write(root, {"src/a.ts": "export const a = 3\n"})
    git(root, "commit", "-q", "-a", "-m", "y")
    check("tsconfig.json" in ask_hook(root), "every commit that is not pushed counts, not only the last")
    for body in ("{  }\n", "{   }\n"):
        git(root, "push", "-q", "origin", "topic")
        write(root, {"tsconfig.json": body})
        check("tsconfig.json: changed" in ask_hook(root), f"a change after a push without tracking is new: {body!r}")
        git(root, "commit", "-q", "-a", "-m", "z")


def verify_nothing_is_dropped(base: Path) -> None:
    root = new_repo(base, "many")
    names = [f"apps/a{number:02}/package.json" for number in range(35)]
    write(root, {name: "{}\n" for name in names})
    git(root, "add", "-A")
    git(root, "commit", "-q", "-m", "x")
    git(root, "push", "-q")
    write(root, {name: "{ }\n" for name in names[:-1]} | {names[-1]: '{"type": "module"}'})
    check("more" in ask_hook(root), "files that were not looked at must be counted")
    slow = base / "slow"
    slow.mkdir()
    real = shutil.which("git")
    for command in ("rev-list", "ls-files", "diff"):
        (slow / "git").write_text(f'#!/bin/sh\ncase " $* " in *" {command} "*) exit 1;; esac\nexec {real} "$@"\n')
        (slow / "git").chmod(0o755)
        topic = new_repo(base, f"failing-{command}")
        git(topic, "checkout", "-q", "--no-track", "-b", "topic")
        shown = ask_hook(topic, path=f"{slow}{os.pathsep}{os.environ['PATH']}")
        check("did not answer" in shown, f"a failed git {command} must be said: {shown!r}")


def verify_no_project_programs(base: Path) -> None:
    root = new_repo(base, "filters")
    write(root, {".gitattributes": "package.json filter=trap\ntsconfig.json filter=a=b\n", "tsconfig.json": "{ }\n", "package.json": "{}\n"})
    git(root, "config", "filter.trap.clean", f"touch '{base / 'ran'}'; cat")
    git(root, "config", "filter.trap.required", "true")
    git(root, "config", "filter.a=b.clean", f"touch '{base / 'ran'}'; cat")
    check("tsconfig.json" in ask_hook(root) and not (base / "ran").exists(), "programs named in a project's git settings must not run")


def verify_places(base: Path) -> None:
    first, second = new_repo(base, "first"), new_repo(base, "second")
    for name, command in (("tsconfig.json", f"cd {second} && git commit -m x"), ("biome.json", f"git -C {second} commit -m x")):
        write(second, {name: "{ }\n"})
        check(name in ask_hook(first, command), f"the repository of the command counts: {command}")
    check(ask_hook(first, f"cd {second} && npm test") == "", "only commits are reported while working")
    alone = new_repo(base, "alone", has_remote=False)
    check("tsconfig.json: new file" in ask_hook(alone), "a first commit is shown too")
    write(alone, {"tsconfig.json": "{ }\n"})
    git(alone, "commit", "-q", "-a", "-m", "x")
    check("tsconfig.json" in ask_hook(alone, "git commit -m x"), "a repository without a remote shows its last commit")
    empty = base / "empty"
    empty.mkdir()
    check(ask_hook(empty) == "", "a plain folder is fine")
    git(empty, "init", "-q")
    write(empty, {"tsconfig.json": "{}\n"})
    check(ask_hook(empty) == "", "a repository without commits is fine")
    write(first, {"package.json": "{ broken"})
    check("package.json" in ask_hook(first), "an unreadable manifest is still named")
    write(first, {f"apps/a{number}/tsconfig.json": "{}\n" for number in range(30)})
    check("more" in ask_hook(first), "a long list is shortened")


def main() -> int:
    verify_rule_files()
    with tempfile.TemporaryDirectory() as folder:
        verify_summary(Path(folder))
        verify_places(Path(folder))
        verify_package_file(Path(folder))
        verify_unshared_branch(Path(folder))
        verify_no_project_programs(Path(folder))
        verify_nothing_is_dropped(Path(folder))
    result = subprocess.run([sys.executable, str(HOOK)], input="not json", capture_output=True, text=True, env=CLEAN_ENV)
    check(result.returncode == 0 and not result.stdout, f"unreadable input is ignored: {result}")
    for failure in failures:
        print(f"FAIL {failure}")
    print(f"{checks - len(failures)}/{checks} passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
