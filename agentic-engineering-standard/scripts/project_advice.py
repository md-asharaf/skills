from __future__ import annotations

import json
import os
import re
import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "enforcement" / "hooks"))
from hook_utils import project_settings

CODE = {".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".vue", ".svelte", ".py", ".go", ".rs", ".java", ".kt", ".php", ".cs", ".dart", ".rb", ".swift", ".c", ".cpp", ".ex"}
SCRIPTS = {".sh", ".bash", ".zsh"}
TEST_NAME = re.compile(r"(^|/)(tests?|__tests__|spec)/|[._-](test|spec)\.|(^|/)test_")
COMMAND_FILES = ("package.json", "Makefile", "justfile", "Taskfile.yml", "pyproject.toml", "tox.ini", "scripts/gates.sh", ".pre-commit-config.yaml", "lefthook.yml", "lefthook.yaml", ".husky/pre-commit")
SKIPPED_FOLDERS = {".git", ".skills", ".venv", "venv", "node_modules", "vendor", "dist", "build", "target", "coverage"}
CREATED_BY_SETUP = ("scripts/checks/", "scripts/gates.sh")
FULL_MEMORY = ("TASK.md", "docs/AUDIT_BACKLOG.md")
TOOLS = (
    ("script", ("shellcheck",), "shell scripts: shellcheck"),
    ("infrastructure", ("tflint", "terraform validate", "tofu validate"), "infrastructure: terraform fmt -check, terraform validate and tflint"),
    ("image", ("hadolint", "trivy"), "Dockerfile: hadolint, and a trivy scan of the built image"),
    ("pages", ("html-validate", "htmlhint", "lychee"), "web pages: html-validate and a link check such as lychee"),
    ("published", ("publint", "attw"), "published package: publint, so that others can import it"),
)


def run_git(root: Path, *arguments: str) -> list[str]:
    result = subprocess.run(["git", "-C", str(root), *arguments], capture_output=True, text=True)
    return result.stdout.splitlines() if result.returncode == 0 else []


def read_text(path: Path) -> str:
    return path.read_text(encoding="utf-8", errors="ignore") if path.is_file() else ""


def project_files(root: Path) -> list[str]:
    if run_git(root, "rev-parse", "--git-dir"):
        names = run_git(root, "ls-files", "--cached", "--others", "--exclude-standard")
    else:
        names = [
            (Path(folder) / name).relative_to(root).as_posix()
            for folder, folders, files in os.walk(root)
            if not folders.__setitem__(slice(None), [name for name in folders if name not in SKIPPED_FOLDERS])
            for name in files
        ]
    return [name for name in names if not name.startswith(CREATED_BY_SETUP)]


def is_published(root: Path) -> bool:
    try:
        package = json.loads(read_text(root / "package.json") or "{}")
    except ValueError:
        return False
    return isinstance(package, dict) and bool(package.get("name")) and not package.get("private") and any(key in package for key in ("exports", "main", "types", "bin"))


def project_traits(root: Path) -> set[str]:
    names = project_files(root)
    endings = {Path(name).suffix.lower() for name in names}
    traits = {
        "code": bool(endings & CODE),
        "script": bool(endings & SCRIPTS),
        "infrastructure": bool(endings & {".tf", ".tofu"}),
        "image": any(Path(name).name.startswith("Dockerfile") for name in names),
        "pages": ".html" in endings and not (root / "package.json").is_file(),
        "published": is_published(root),
        "tested": any(TEST_NAME.search(name) for name in names),
    }
    return {name for name, present in traits.items() if present}


def is_set_up(root: Path) -> bool:
    return (root / ".skills").exists() or project_settings(root) != ({}, "") or all((root / name).is_file() for name in FULL_MEMORY)


def belongs_to_others(root: Path) -> bool:
    own = run_git(root, "config", "user.email")
    authors = {author.lower() for author in run_git(root, "log", "-n", "500", "--format=%ae")}
    return bool(own and authors) and own[0].lower() not in authors


def suggested_level(root: Path) -> tuple[str, str]:
    if belongs_to_others(root):
        return "client", "none of its recent commits are yours"
    result = subprocess.run([sys.executable, str(Path(__file__).with_name("detect-project.py")), str(root)], capture_output=True, text=True, check=True)
    roles = {role for part in json.loads(result.stdout)["parts"] for role in part["roles"]}
    if roles:
        return "full", "it has " + " and ".join(word for role, word in (("backend", "a server"), ("frontend", "a UI")) if role in roles)
    traits = project_traits(root)
    kinds = (("infrastructure", "infrastructure files"), ("code", "a library or tool"), ("script", "a few scripts"), ("pages", "static web pages"))
    return "light", "it looks like " + next((words for trait, words in kinds if trait in traits), "notes or documents")


def level_question(root: Path) -> str:
    if is_set_up(root):
        return ""
    level, reason = suggested_level(root)
    return "\n".join((
        f"Nothing was created: this project has no setup level yet ({root.resolve()}).",
        f"Suggested level: {level}, because {reason}.",
        "  full    your products: task and decision files, checks at commit and in CI",
        "  light   scripts, libraries, prototypes: a short guide and a secret scan",
        "  client  other people's repositories: local help only, nothing git can see",
        f"Choose with: setup-project.sh --level {level}",
    ))


def advice(root: Path, commands: list[str], has_checks: bool) -> list[str]:
    traits = project_traits(root)
    known = "\n".join([*commands, *(read_text(root / name) for name in COMMAND_FILES)])
    items = [text for trait, words, text in TOOLS if trait in traits and not any(word in known for word in words)]
    if "code" in traits and "tested" not in traits:
        items.append("no tests found: start with the part that would hurt most if it broke")
    if not has_checks and traits & {"code", "script", "infrastructure"}:
        items.append("one command that runs this project's checks, saved as `checks` in agent-setup.json and run before each commit")
    return items
