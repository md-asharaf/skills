#!/usr/bin/env python3
from __future__ import annotations

import argparse
import fnmatch
import hashlib
import itertools
import json
import os
import platform
import re
import shutil
import subprocess
import sys
import textwrap
from pathlib import Path

CI_PATTERNS = (
    ".github/workflows/*.y*ml",
    ".gitlab-ci.yml",
    ".gitlab-ci.yaml",
    ".circleci/config.yml",
    "Jenkinsfile",
    "azure-pipelines.yml",
    "bitbucket-pipelines.yml",
)
SEMGREP_RULE_ID = re.compile(r"^(?:- |  )id:[ \t]*[\"']?([\w.-]+)[\"']?$", re.MULTILINE)
SKIP_DIRS = {"node_modules", ".skills", "dist", "build", ".next", ".turbo", "target", ".venv", "venv", "coverage", ".git"}
CORE_MEMORY = (
    "AGENTS.md",
    "TASK.md",
    "SPEC.md",
    "docs/README.md",
    "docs/BACKLOG.md",
    "docs/AUDIT_BACKLOG.md",
    "docs/DECISIONS.md",
)
MANAGED_HOOKS = (
    "hook_utils.py",
    "guard.py",
    "session-check.py",
    "inspection-log.py",
    "post-edit-check.py",
    "stop-check.py",
    "context-budget.py",
)
MIGRATION_DIRS = ("migrations", "drizzle", "alembic", "prisma/migrations", "apps/api/drizzle", "apps/api/migrations")
ALL_CLIS = ("antigravity", "claude", "codex", "cursor", "copilot")
CLI_ALIASES = {"agy": "antigravity", "gemini": "antigravity", "cursor-agent": "cursor"}
DELEGATE_RE = re.compile(r"^(?:(?:node|npx|pnpm|bun|npm)\b.*verify-all\.mjs|make\s+check|nox|mage)\b")
TOOLCHAIN_GATE_RE = re.compile(
    r"(?:^|[;\s|&])(pnpm|npm|yarn|bun|npx|pytest|unittest|ruff|mypy|go\s+test|cargo\s+(?:test|clippy)"
    r"|mvn|gradle|dotnet\s+test|phpunit|rspec|flutter\s+test|dart\s+test|swift\s+test|verify-all\.mjs|make\s+check|nox|mage)\b"
)


def read_safe(path: Path) -> str:
    return path.read_text(encoding="utf-8", errors="ignore")


def existing_glob(root: Path, patterns: tuple[str, ...]) -> list[Path]:
    found: list[Path] = []
    for pattern in patterns:
        found.extend(p for p in sorted(root.glob(pattern)) if p.is_file())
    return found


def walk_matching(root: Path, filename_patterns: tuple[str, ...]) -> list[Path]:
    matches: list[Path] = []
    for cur, dirs, files in os.walk(root):
        dirs[:] = [d for d in dirs if d not in SKIP_DIRS]
        for fname in files:
            if any(fnmatch.fnmatch(fname, pat) for pat in filename_patterns):
                matches.append(Path(cur) / fname)
    return matches


def extract_gate_branch(gates_text: str, mode: str) -> str:
    lines: list[str] = []
    inside = False
    start_re = re.compile(rf"^\s*{re.escape(mode)}\)")
    for line in gates_text.splitlines():
        if not inside and start_re.match(line):
            inside = True
            lines.append(line)
        elif inside:
            lines.append(line)
            if re.match(r"^\s*;;", line):
                break
    return "\n".join(lines)


def command_lines(branch_text: str) -> list[str]:
    cleaned: list[str] = []
    for raw in branch_text.splitlines():
        stripped = raw.strip()
        if not stripped or stripped.startswith("#") or stripped in (";;", "staged)", "ci)", "static)", "runtime)"):
            continue
        if stripped.startswith(("echo ", "printf ")):
            continue
        if stripped.startswith("run_bounded "):
            parts = stripped.split(None, 2)
            stripped = parts[2] if len(parts) == 3 else ""
        if stripped:
            cleaned.append(stripped)
    return cleaned


def branch_runs_gitleaks(branch_text: str) -> bool:
    for line in command_lines(branch_text):
        if re.match(r"^(?:exec\s+)?gitleaks\s+git(?:\s+--pre-commit)?\s+--staged(?:\s|$)", line) or DELEGATE_RE.match(line):
            return True
    return False


def branch_runs_rules(branch_text: str) -> bool:
    for line in command_lines(branch_text):
        if re.match(r"^(?:(?:exec\s+)?python3(?:\s+-[A-Za-z]+)*\s+)?(?:\./)?scripts/checks/check-rules\.py(?:\s|$)", line) or DELEGATE_RE.match(line):
            return True
    return False


def branch_runs_cspell(gates_text: str) -> bool:
    return any("cspell" in line or DELEGATE_RE.match(line) for line in command_lines(gates_text))


def branch_runs_toolchain(gates_text: str) -> bool:
    for line in command_lines(gates_text):
        if any(tok in line for tok in ("cspell", "run_cspell", "gitleaks", "check-rules.py", "run_semgrep", "semgrep")):
            continue
        if TOOLCHAIN_GATE_RE.search(line):
            return True
    return False


def has_gate_invocation(mode: str, paths: list[Path]) -> bool:
    pat = re.compile(rf"(?:^|[\s{{;])(?:-\s+)?(?:run:|script:|command:|entry:)?\s*(?:exec\s+|(?:bash|sh)\s+['\"]?)?(?:\./)?scripts/gates\.sh\s+{re.escape(mode)}(?:['\"]?(?:[\s;}}]|$))")
    return any(pat.search(read_safe(p)) for p in paths)


def has_ci_gate_invocation(ci_files: list[Path], gates_text: str) -> bool:
    has_ci = bool(re.search(r"^\s*ci\)", gates_text, re.MULTILINE))
    has_split = bool(re.search(r"^\s*static\)", gates_text, re.MULTILINE) and re.search(r"^\s*runtime\)", gates_text, re.MULTILINE))
    if has_gate_invocation("ci", ci_files) and has_ci:
        return True
    return has_gate_invocation("static", ci_files) and has_gate_invocation("runtime", ci_files) and has_split


def has_ci_secret_scan(ci_files: list[Path], gates_text: str) -> bool:
    pat = re.compile(r"(?:^|[\s{;])(?:-\s+)?(?:run:|script:|command:)?\s*(?:exec\s+|(?:bash|sh)\s+['\"]?)?(?:\./)?gitleaks\s+git(?:[\s;\"']|$)")
    if any(pat.search(read_safe(p)) for p in ci_files):
        return True
    if has_gate_invocation("ci", ci_files):
        for line in command_lines(extract_gate_branch(gates_text, "ci")):
            if re.match(r"^(?:exec\s+)?gitleaks\s+git(?:\s|$)", line):
                return True
    if has_gate_invocation("static", ci_files) and has_gate_invocation("runtime", ci_files):
        for line in command_lines(extract_gate_branch(gates_text, "static")):
            if re.match(r"^(?:exec\s+)?gitleaks\s+git(?:\s|$)", line):
                return True
    return False


def git_hooks_dir(root: Path) -> Path:
    result = subprocess.run(["git", "-C", str(root), "rev-parse", "--git-path", "hooks"], capture_output=True, text=True)
    return root / result.stdout.strip() if result.returncode == 0 else root / ".git" / "hooks"


def audit_git_hooks(root: Path, enforcement: str, missing: list[str]) -> None:
    managed_pre = [root / name for name in (".husky/pre-commit", "lefthook.yml", "lefthook.yaml", ".pre-commit-config.yaml") if (root / name).is_file()]
    git_pre = git_hooks_dir(root) / "pre-commit"
    hook_candidates = managed_pre if managed_pre else ([git_pre] if git_pre.is_file() and os.access(git_pre, os.X_OK) else [])
    if hook_candidates:
        if not has_gate_invocation("staged", hook_candidates):
            missing.append("pre-commit hook does not run scripts/gates.sh staged")
    elif git_pre.is_file():
        missing.append(".git/hooks/pre-commit is not executable")
    else:
        missing.append(f"pre-commit hook running ./scripts/gates.sh staged (template: {enforcement}/templates/pre-commit)")

    has_commit_msg = any("commit-msg" in read_safe(root / name) for name in ("lefthook.yml", "lefthook.yaml", ".pre-commit-config.yaml") if (root / name).is_file())
    if not has_commit_msg:
        husky_msg = root / ".husky" / "commit-msg"
        git_msg = git_hooks_dir(root) / "commit-msg"
        msg_targets = [husky_msg] if husky_msg.is_file() else ([git_msg] if git_msg.is_file() and os.access(git_msg, os.X_OK) else [])
        for hpath in msg_targets:
            htext = read_safe(hpath)
            has_commit_msg = True
            has_parser = bool(re.search(r"commitlint|conventional|grep|awk|sed|python3|node|exec\s+\./|^\./", htext, re.MULTILINE))
            if re.search(r"^\s*exit\s+0(?:\s|$)", htext, re.MULTILINE) and not has_parser:
                missing.append("commit-msg hook is inert (must enforce single-line Conventional Commits)")
            elif not has_parser:
                missing.append("commit-msg hook does not enforce single-line Conventional Commits")
        if not has_commit_msg and git_msg.is_file() and not husky_msg.is_file():
            missing.append(".git/hooks/commit-msg is not executable")
            has_commit_msg = True
    if not has_commit_msg:
        missing.append(f"commit-msg hook, single-line Conventional Commit (template: {enforcement}/templates/commit-msg)")


def audit_gates_and_hooks(root: Path, enforcement: str, ci_files: list[Path], ecosystems: str, missing: list[str]) -> None:
    gates_path = root / "scripts" / "gates.sh"
    gates_exec = gates_path.is_file() and os.access(gates_path, os.X_OK)
    gates_text = read_safe(gates_path) if gates_path.is_file() else ""
    has_staged = bool(re.search(r"^\s*staged\)", gates_text, re.MULTILINE))
    has_ci = bool(re.search(r"^\s*ci\)", gates_text, re.MULTILINE))
    has_split = bool(re.search(r"^\s*static\)", gates_text, re.MULTILINE) and re.search(r"^\s*runtime\)", gates_text, re.MULTILINE))
    if not gates_exec:
        missing.append(f"scripts/gates.sh with 'staged' and 'ci' modes, called by both the pre-commit hook and CI (template: {enforcement}/templates/gates.sh)")
    else:
        if not has_staged or not (has_ci or has_split):
            missing.append("scripts/gates.sh is missing staged or ci modes")
        elif re.search(r"fill_in|REPLACE_WITH_TOOLCHAIN|Replace this step", gates_text):
            missing.append("scripts/gates.sh still contains an unfilled gate placeholder")
        if not branch_runs_gitleaks(extract_gate_branch(gates_text, "staged")):
            missing.append("scripts/gates.sh staged mode does not run gitleaks git --staged")
        staged_rules = branch_runs_rules(extract_gate_branch(gates_text, "staged"))
        ci_branch = extract_gate_branch(gates_text, "ci") if has_ci else (extract_gate_branch(gates_text, "static") + "\n" + extract_gate_branch(gates_text, "runtime"))
        if not staged_rules or not branch_runs_rules(ci_branch):
            missing.append("scripts/gates.sh does not run scripts/checks/check-rules.py")

    audit_git_hooks(root, enforcement, missing)

    if ci_files and not (gates_exec and has_ci_gate_invocation(ci_files, gates_text)):
        missing.append("CI does not run scripts/gates.sh ci")
    if ci_files and not has_ci_secret_scan(ci_files, gates_text if gates_exec else ""):
        missing.append("CI does not run gitleaks git")

    spell_configs = existing_glob(root, ("cspell.json", ".cspell.json", "cspell.config.*"))
    if not spell_configs:
        missing.append(f"jargon check: cspell with flagWords in the hook and CI (template: {enforcement}/templates/cspell.json; run with --report flagged)")
    elif not any("flagWords" in read_safe(p) for p in spell_configs):
        missing.append("cspell configuration is missing flagWords")
    elif gates_exec and not branch_runs_cspell(gates_text):
        missing.append("scripts/gates.sh does not run cspell")

    if gates_exec and ecosystems and ecosystems != "none detected" and not branch_runs_toolchain(gates_text):
        missing.append(f"scripts/gates.sh does not run any test or toolchain gate for {ecosystems}")


def has_eslint_rule(root: Path, pattern: str) -> bool:
    files = walk_matching(root, ("eslint.config.*", ".eslintrc*"))
    if (root / "packages").is_dir():
        for pkg in (root / "packages").glob("*eslint*"):
            if pkg.is_dir():
                files.extend(p for p in pkg.rglob("*") if p.is_file() and p.suffix in (".js", ".mjs", ".ts") and not set(p.parts) & SKIP_DIRS)
    return any(re.search(pattern, read_safe(f)) for f in files)


def workspace_package_dirs(root: Path) -> dict[str, tuple[Path, object]]:
    dirs: dict[str, tuple[Path, object]] = {}
    for pkg_json in walk_matching(root, ("package.json",)):
        try:
            data = json.loads(read_safe(pkg_json))
        except json.JSONDecodeError:
            continue
        name = data.get("name") if isinstance(data, dict) else None
        if isinstance(name, str) and name:
            dirs[name] = (pkg_json.parent, data.get("exports"))
    return dirs


def resolve_pkg_subpath(pkg_dir: Path, exports: object, subpath: str) -> Path:
    if isinstance(exports, dict):
        key = f"./{subpath}" if subpath else "."
        target = exports.get(key)
        if isinstance(target, str):
            return (pkg_dir / target).resolve()
    return (pkg_dir / (subpath or "tsconfig.json")).resolve()


def resolve_tsconfig_extend(base: Path, target: str, pkg_dirs: dict[str, tuple[Path, object]]) -> Path | None:
    candidates: list[Path] = []
    if target.startswith("."):
        candidates.append((base.parent / target).resolve())
    else:
        parts = target.split("/")
        is_scoped = target.startswith("@") and len(parts) >= 2
        pkg_name = "/".join(parts[:2]) if is_scoped else parts[0]
        subpath = "/".join(parts[2:] if is_scoped else parts[1:])
        if pkg_name in pkg_dirs:
            pkg_dir, exports = pkg_dirs[pkg_name]
            candidates.append(resolve_pkg_subpath(pkg_dir, exports, subpath))
    for cand in candidates:
        if cand.is_file():
            return cand
        json_cand = cand.with_suffix(f"{cand.suffix}.json") if cand.suffix != ".json" else cand
        if json_cand.is_file():
            return json_cand
    return None


def tsconfig_chain_strict(start: Path, pkg_dirs: dict[str, tuple[Path, object]]) -> bool:
    queue, seen = [start], set()
    while queue:
        cfg = queue.pop(0).resolve()
        if cfg in seen or not cfg.is_file():
            continue
        seen.add(cfg)
        text = read_safe(cfg)
        if re.search(r'"strict"\s*:\s*false', text):
            return False
        if re.search(r'"strict"\s*:\s*true', text):
            return True
        ext_match = re.search(r'"extends"\s*:\s*(\[[^\]]*\]|"[^"]*")', text)
        if not ext_match:
            continue
        for target in re.findall(r'"([^"]+)"', ext_match.group(1)):
            resolved = resolve_tsconfig_extend(cfg, target, pkg_dirs)
            if resolved and resolved not in seen:
                queue.append(resolved)
    return False


def is_solution_tsconfig(path: Path) -> bool:
    text = read_safe(path)
    if not re.search(r'"references"\s*:', text) or re.search(r'"include"\s*:', text):
        return False
    if re.search(r'"files"\s*:', text) and not re.search(r'"files"\s*:\s*\[\s*\]', text):
        return False
    return not re.search(r'"extends"\s*:|"strict"\s*:', text)


FLOATING_PROMISES_ERROR = re.compile(r'(?:noFloatingPromises|no-floating-promises)"\s*:\s*(?:\[\s*|\{\s*"level"\s*:\s*)?"(?:error|deny)"')
SAMPLE_DIRS = {"examples", "example", "fixtures", "__fixtures__", "generated"}


def has_tsconfig_strict(root: Path) -> bool:
    pkg_dirs = workspace_package_dirs(root)
    configs = [cfg for cfg in walk_matching(root, ("tsconfig*.json",)) if not is_solution_tsconfig(cfg) and not SAMPLE_DIRS & set(cfg.relative_to(root).parts)]
    return bool(configs) and all(tsconfig_chain_strict(cfg, pkg_dirs) for cfg in configs)


def audit_ecosystems(root: Path, ecosystems: str, backend_dirs: list[str], frontend_dirs: list[str], missing: list[str]) -> None:
    eco = f",{ecosystems},"
    biome_or_ox = existing_glob(root, ("biome.json", "biome.jsonc"))
    if "typescript" in eco:
        promise_configs = existing_glob(root, ("biome.json", "biome.jsonc", "oxlintrc.json", ".oxlintrc.json"))
        active_lines = [line for path in promise_configs for line in read_safe(path).splitlines() if not line.lstrip().startswith("//")]
        if not (FLOATING_PROMISES_ERROR.search("\n".join(active_lines)) or has_eslint_rule(root, r"no-floating-promises")):
            missing.append("typescript: @typescript-eslint/no-floating-promises (ignoreVoid false) and no-misused-promises")
        if not (has_eslint_rule(root, r"complexity|max-depth|max-lines-per-function") or biome_or_ox):
            missing.append("typescript: complexity or function-size lint rule (complexity, max-depth, max-lines-per-function)")
        if not has_tsconfig_strict(root):
            missing.append("typescript: tsconfig strict: true")
    if "python" in eco:
        py_cfgs = existing_glob(root, ("mypy.ini", ".mypy.ini", "pyrightconfig.json"))
        py_meta = existing_glob(root, ("pyproject.toml", "setup.cfg"))
        has_type_cfg = bool(py_cfgs) or any(re.search(r"tool\.mypy|tool\.pyright|\[mypy", read_safe(p)) for p in py_meta)
        if not has_type_cfg:
            missing.append("python: strict type checking (mypy --strict or pyright strict)")
        elif not any(re.search(r'strict\s*=\s*[Tt]rue|"typeCheckingMode"\s*:\s*"strict"', read_safe(p)) for p in py_cfgs + py_meta):
            missing.append("python: mypy/pyright config must enable strict mode")
    if "go" in eco and not existing_glob(root, (".golangci.y*ml",)):
        missing.append("go: golangci-lint with errcheck, depguard, forbidigo, noctx")
    if "javascript" in eco:
        js_alt = existing_glob(root, ("biome.json", "biome.jsonc", "oxlintrc.json", ".oxlintrc.json"))
        if not (has_eslint_rule(root, r"catch-or-return|no-floating-promises") or js_alt):
            missing.append("javascript: eslint-plugin-promise catch-or-return and no-console (or move to TypeScript for no-floating-promises)")
        if not (has_eslint_rule(root, r"complexity|max-depth|max-lines-per-function") or biome_or_ox):
            missing.append("javascript: complexity or function-size lint rule (complexity, max-depth, max-lines-per-function)")
    if backend_dirs:
        arch_files = existing_glob(root, (".dependency-cruiser.js", ".dependency-cruiser.cjs", ".dependency-cruiser.mjs", ".importlinter", ".golangci.yml", ".golangci.yaml", "deptrac.yaml", "deptrac.yml"))
        if not (root / "scripts" / "checks" / "semgrep.yml").is_file() and not arch_files:
            missing.append("backend: architecture boundary or AST gate (scripts/checks/semgrep.yml, dependency-cruiser, import-linter, or ArchUnit)")
    mig_candidates = list(MIGRATION_DIRS) + [f"{b}/{sub}" for b in backend_dirs if b != "." for sub in ("migrations", "drizzle", "alembic")]
    if any((root / d).is_dir() for d in mig_candidates):
        mig_targets = list((root / "scripts").rglob("*")) if (root / "scripts").is_dir() else []
        mig_targets += existing_glob(root, (".github/workflows/*", ".gitlab-ci.y*ml"))
        mig_re = re.compile(r"drizzle-kit\s+check|prisma\s+migrate\s+diff|alembic\s+check|makemigrations\s+--check|sqlx\s+migrate\s+info|squawk|strong_migrations|django-migration-linter")
        if not any(p.is_file() and mig_re.search(read_safe(p)) for p in mig_targets):
            missing.append("migrations: drift or destructive-DDL check (drizzle-kit check, prisma migrate diff, alembic check, squawk)")
    if frontend_dirs:
        ui_lint = has_eslint_rule(root, r"jsx-a11y|vuejs-accessibility") or any(
            re.search(r"stylelint|declaration-strict-value|meetsGuideline", read_safe(f))
            for f in walk_matching(root, ("*.json", "*.js", "*.mjs", "*.ts", "*.dart"))
        )
        if not ui_lint:
            missing.append("frontend: accessibility or token lint (eslint-plugin-jsx-a11y, vuejs-accessibility, stylelint, or meetsGuideline)")
        if not any(re.search(r"playwright|cypress|@testing-library|vitest|jest|storybook|flutter_test|golden", read_safe(f)) for f in walk_matching(root, ("package.json", "pubspec.yaml", "*.config.*"))):
            missing.append("frontend: UI state, accessibility, or viewport test runner (Playwright, Testing Library, Storybook, or Flutter golden)")
    if "rust" in eco and not any(re.search(r"unused_must_use|clippy|\[lints", read_safe(f)) for f in walk_matching(root, ("Cargo.toml", "clippy.toml", "config.toml", "*.rs"))):
        missing.append("rust: clippy with -D warnings and deny(unused_must_use)")
    if "jvm" in eco and not any(re.search(r"errorprone|detekt|archunit", read_safe(f)) for f in walk_matching(root, ("*.gradle*", "pom.xml"))):
        missing.append("jvm: Error Prone or detekt with warnings as errors, ArchUnit for layers")
    if "dotnet" in eco and not any("TreatWarningsAsErrors" in read_safe(f) for f in walk_matching(root, ("*.csproj", "Directory.Build.props"))):
        missing.append("dotnet: <TreatWarningsAsErrors>, <Nullable>enable</Nullable>, CS4014 as error, NetArchTest")
    if "php" in eco and not existing_glob(root, ("phpstan.neon*", "psalm.xml")):
        missing.append("php: PHPStan or Psalm at max level, deptrac for layers")
    if "ruby" in eco and not (root / ".rubocop.yml").is_file():
        missing.append("ruby: rubocop with no disabled cops, strong_migrations, bullet for N+1")
    if "dart" in eco and not ((root / "analysis_options.yaml").is_file() and "strict-casts" in read_safe(root / "analysis_options.yaml")):
        missing.append("dart: analysis_options.yaml with strict-casts, strict-inference, unawaited_futures, avoid_print")
    if "swift" in eco and not (root / ".swiftlint.yml").is_file():
        missing.append("swift: SwiftLint with warnings as errors")


def audit_memory_and_owner(root: Path, args: argparse.Namespace, missing: list[str], owner: list[str]) -> tuple[bool, list[str]]:
    scripts, enforcement = Path(args.scripts), Path(args.enforcement)
    rule_lines: list[str] = []
    if (root / "AGENTS.md").is_file():
        res = subprocess.run([sys.executable, str(scripts / "check-rules.py"), "--skip-code", "."], cwd=root, capture_output=True, text=True)
        if res.returncode != 0:
            rule_lines = [line for line in (res.stdout + res.stderr).splitlines() if line]
            missing.append("project rules or memory checks failed (see check-rules.py output above)")

    local_only = any(
        (root / rel).exists() and subprocess.run(["git", "check-ignore", "-q", rel], cwd=root).returncode == 0
        for rel in CORE_MEMORY
    )
    if local_only:
        owner.append("Core guidance or memory files (AGENTS.md, SPEC.md, TASK.md, docs/) are ignored by Git; cross-device continuity is unverified until approved files are tracked")

    if subprocess.run(["git", "rev-parse", "--verify", "HEAD"], cwd=root, capture_output=True).returncode == 0:
        untracked = [
            rel
            for rel in CORE_MEMORY
            if (root / rel).exists()
            and subprocess.run(["git", "check-ignore", "-q", rel], cwd=root).returncode != 0
            and subprocess.run(["git", "ls-files", "--error-unmatch", rel], cwd=root, capture_output=True).returncode != 0
        ]
        if untracked:
            owner.append(f"Track project memory in Git: git add {' '.join(untracked)}")

    active_clis = normalize_clis([getattr(args, "clis", "")]) if getattr(args, "clis", "") else list(ALL_CLIS)
    if "claude" in active_clis:
        managed_dir = Path("/Library/Application Support/ClaudeCode") if platform.system() == "Darwin" else Path("/etc/claude-code")
        managed_stale = False
        expected_settings = read_safe(enforcement / "managed-settings.json").replace("/etc/claude-code", str(managed_dir))
        actual_settings = managed_dir / "managed-settings.json"
        if not actual_settings.is_file() or read_safe(actual_settings) != expected_settings:
            managed_stale = True
        for hook in MANAGED_HOOKS:
            src, dst = enforcement / "hooks" / hook, managed_dir / "hooks" / hook
            if not dst.is_file() or hashlib.sha256(src.read_bytes()).digest() != hashlib.sha256(dst.read_bytes()).digest():
                managed_stale = True
        if managed_stale:
            owner.append(f"Install or update the managed layer (machine-wide): run {scripts}/managed-layer.sh install (asks for sudo, writes {managed_dir})")

    home = Path.home()
    bundled_agents = sorted((Path(args.scripts).resolve().parent / "agents").glob("*.md"))
    missing_agents = [
        agent.name
        for agent in bundled_agents
        if not ((home / ".claude" / "agents" / agent.name).exists() or (home / ".agents" / "agents" / agent.name).exists())
    ]
    if missing_agents and ("claude" in active_clis or "antigravity" in active_clis):
        owner.append(f"Link standard subagent(s) ({', '.join(missing_agents)}): run {scripts}/install-machine.sh")

    dirty = args.created_count > 0 or bool(subprocess.run(["git", "status", "--porcelain"], cwd=root, capture_output=True, text=True).stdout.strip())
    ahead_res = subprocess.run(["git", "rev-list", "--count", "@{u}..HEAD"], cwd=root, capture_output=True, text=True)
    ahead = int(ahead_res.stdout.strip()) if ahead_res.returncode == 0 and ahead_res.stdout.strip().isdigit() else 0
    if args.mode == "setup" and subprocess.run(["git", "remote"], cwd=root, capture_output=True, text=True).stdout.strip():
        owner.append("On the remote: protect the default branch, require the CI check, require your review for .github/ changes")
    if dirty or ahead > 0:
        owner.append("Push yourself after reading the diff: ! git push")
    return local_only, rule_lines


def cmd_detect(root: Path) -> int:
    res = subprocess.run([sys.executable, str(Path(__file__).with_name("detect-project.py")), str(root)], capture_output=True, text=True, check=True)
    data = json.loads(res.stdout)
    ecosystems = ", ".join(data.get("ecosystems", [])) or "none detected"
    print(f"ecosystems\t{ecosystems}")
    print(f"workspace\t{1 if data.get('workspace') else 0}")
    for part in data.get("parts", []):
        if "backend" in part.get("roles", []):
            print(f"backend\t{part['dir']}")
        if "frontend" in part.get("roles", []):
            print(f"frontend\t{part['dir']}")
    return 0


def cmd_populate_agents(root: Path, be_count: int, fe_count: int) -> int:
    if be_count == 0 and fe_count == 0:
        return 0
    rows: list[str] = []
    if be_count:
        rows.extend([
            "| Vertical slice (controller + service + repo + tests) | <fill in> |",
            "| Set-based query & transaction | <fill in> |",
            "| Job handler / outbox | <fill in> |",
            "| Typed DomainException & error envelope | <fill in> |",
        ])
    if fe_count:
        rows.extend([
            "| Screen with 5 async view states | <fill in> |",
            "| Shared UI primitive & design tokens | <fill in> |",
        ])
    agents = root / "AGENTS.md"
    agents.write_text(agents.read_text(encoding="utf-8").replace("| <fill in as the project grows> | |", "\n".join(rows)), encoding="utf-8")
    return 0


def cmd_cursor_rule(src: Path, dest: Path, desc: str) -> int:
    text = src.read_text(encoding="utf-8")
    match = re.match(r"^---\n(.*?)\n---\n(.*)$", text, re.S)
    globs = next((line.split(":", 1)[1].strip() for line in match.group(1).splitlines() if line.startswith("globs:")), "") if match else ""
    body = match.group(2) if match else text
    dest.parent.mkdir(parents=True, exist_ok=True)
    dest.write_text(f"---\ndescription: {desc}\nglobs: {globs}\nalwaysApply: false\n---\n{body}", encoding="utf-8")
    return 0


def cmd_link_into(path: Path, rel: str, title: str, standard: str, check_only: bool) -> int:
    if path.is_file() and f"{standard}/SKILL.md" in read_safe(path):
        return 0
    if check_only:
        return 2
    line = f"Read the index `{rel}` and matching `rules/*.md` files before the first edit."
    if path.is_file():
        lines = path.read_text(encoding="utf-8").splitlines(True)
        at = 1 if lines and lines[0].startswith("#") else 0
        block = (["\n"] if at else []) + [line + "\n"]
        if at >= len(lines) or lines[at].strip():
            block.append("\n")
        lines[at:at] = block
        path.write_text("".join(lines), encoding="utf-8")
    else:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(
            f"# {title}\n\n{line}\n\nBefore the first edit of a task here, write the Primary Source Inspection Log in chat: the rule files read and existing pattern followed.\n",
            encoding="utf-8",
        )
    return 1


def normalize_clis(raw_values: list[str]) -> list[str]:
    tokens = [part for raw in raw_values for part in re.split(r"[\s,]+", raw.strip().lower()) if part and part != "auto"]
    selected: list[str] = []
    for part in tokens:
        expanded = list(ALL_CLIS) if part == "all" else [CLI_ALIASES.get(part, part)]
        for canonical in expanded:
            if canonical not in ALL_CLIS:
                raise SystemExit(f"unknown cli: {part} (expected one of {', '.join(ALL_CLIS)}, all, auto)")
            if canonical not in selected:
                selected.append(canonical)
    return selected


def detect_installed_clis() -> list[str]:
    home = Path.home()
    found: list[str] = []
    checks = (
        ("antigravity", shutil.which("agy") is not None or shutil.which("gemini") is not None or (home / ".gemini" / "antigravity-cli").exists() or (home / ".gemini" / "config").exists()),
        ("claude", shutil.which("claude") is not None or (home / ".claude").exists()),
        ("cursor", shutil.which("cursor") is not None or shutil.which("cursor-agent") is not None or (home / ".cursor").exists()),
        ("codex", shutil.which("codex") is not None or (home / ".codex").exists()),
    )
    for cli, present in checks:
        if present:
            found.append(cli)
    return found or ["antigravity", "claude"]


def resolve_clis(root: Path, raw_values: list[str], mode: str) -> list[str]:
    explicit = normalize_clis(raw_values)
    if explicit:
        return explicit
    repo_clis = root / ".agents" / "clis"
    if repo_clis.is_file():
        parsed = normalize_clis(read_safe(repo_clis).splitlines())
        if parsed:
            return parsed
    if mode == "check":
        inferred: list[str] = []
        signals = (
            ("antigravity", (root / ".agents" / "hooks.json").exists() or (root / "GEMINI.md").exists()),
            ("claude", (root / ".claude").exists() or (root / "CLAUDE.md").exists()),
            ("cursor", (root / ".cursor").exists()),
            ("codex", (root / ".codex").exists()),
            ("copilot", (root / ".github" / "copilot-instructions.md").exists()),
        )
        for cli, present in signals:
            if present:
                inferred.append(cli)
        if inferred:
            return inferred
    global_clis = Path.home() / ".config" / "agentic-standards" / "clis"
    if global_clis.is_file():
        parsed = normalize_clis(read_safe(global_clis).splitlines())
        if parsed:
            return parsed
    return detect_installed_clis()


def cmd_link_standard(args: argparse.Namespace) -> int:
    root = Path(args.root)
    target_dir = root / args.dir
    if not target_dir.is_dir():
        return 0
    clis = normalize_clis([args.clis]) if args.clis else list(ALL_CLIS)
    rel = os.path.relpath(root / ".skills" / args.standard / "SKILL.md", target_dir)
    targets = ([target_dir / "CLAUDE.md"] if "claude" in clis else []) + ([target_dir / "AGENTS.md"] if args.dir != "." else [])
    for file_path in targets:
        rc = cmd_link_into(file_path, rel, args.title, args.standard, args.check)
        rel_out = os.path.relpath(file_path, root)
        if rc == 2:
            print(f"missing\t{rel_out} pointer to {args.standard}")
        elif rc == 1:
            print(f"created\t{rel_out} pointer to {args.standard}")
    return 0


def cmd_audit(args: argparse.Namespace) -> int:
    root = Path(args.root).resolve()
    missing: list[str] = []
    owner: list[str] = []
    ci_files = existing_glob(root, CI_PATTERNS)
    if ci_files:
        for ci_path in ci_files:
            if re.search(r"REPLACE_WITH_TOOLCHAIN|Replace this step with the setup actions", read_safe(ci_path)):
                missing.append("CI still has the template Toolchain step: replace it with the project's language setup")
                break
    else:
        missing.append(f"CI that runs the gates (templates in {args.enforcement}/ci: verify.yml for GitHub, gitlab-ci.yml, bitbucket-pipelines.yml, Jenkinsfile)")

    audit_gates_and_hooks(root, args.enforcement, ci_files, args.ecosystems, missing)
    audit_ecosystems(root, args.ecosystems, args.backend, args.frontend, missing)
    local_only, rule_lines = audit_memory_and_owner(root, args, missing, owner)
    print(f"local_only\t{1 if local_only else 0}")
    for line in rule_lines:
        print(f"rule_line\t{line}")
    for item in missing:
        print(f"missing\t{item}")
    for item in owner:
        print(f"owner\t{item}")
    return 0


def semgrep_rules(path: Path) -> dict[str, str]:
    lines = [line.rstrip() for line in path.read_text(encoding="utf-8").splitlines() if line.strip() and not line.lstrip().startswith("#")]
    start = lines.index("rules:") + 1 if "rules:" in lines else len(lines)
    body = itertools.takewhile(lambda line: line.startswith((" ", "-")), lines[start:])
    rules: dict[str, str] = {}
    for block in re.split(r"(?m)^(?=- )", textwrap.dedent("\n".join(body))):
        if found := SEMGREP_RULE_ID.search(block):
            rules[found[1]] = block.replace(found[0], "", 1).strip()
    return rules


def cmd_semgrep_drift(project_file: Path, template_file: Path) -> int:
    try:
        project, template = semgrep_rules(project_file), semgrep_rules(template_file)
    except (OSError, UnicodeDecodeError) as error:
        print(f"Optional update: scripts/checks/semgrep.yml could not be compared with the skills template ({type(error).__name__}); check that it is readable UTF-8")
        return 0
    missing = [rule for rule in template if rule not in project]
    changed = [rule for rule in template if rule in project and project[rule] != template[rule]]
    parts = [f"{label} rules: {', '.join(rules)}" for label, rules in (("missing", missing), ("changed", changed)) if rules]
    if parts:
        print(f"Optional update: scripts/checks/semgrep.yml differs from the skills template; {'; '.join(parts)}; merge wanted rules after reviewing the diff, never copy over project tuning")
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description="Project setup and gate audit helpers.")
    sub = parser.add_subparsers(dest="cmd", required=True)

    p_det = sub.add_parser("detect")
    p_det.add_argument("--root", default=".")

    p_cli = sub.add_parser("resolve-clis")
    p_cli.add_argument("--root", default=".")
    p_cli.add_argument("--mode", choices=("setup", "check"), default="setup")
    p_cli.add_argument("--cli", action="append", default=[])

    p_pop = sub.add_parser("populate-agents")
    p_pop.add_argument("--root", default=".")
    p_pop.add_argument("--backend-count", type=int, required=True)
    p_pop.add_argument("--frontend-count", type=int, required=True)

    p_cur = sub.add_parser("cursor-rule")
    p_cur.add_argument("--src", required=True)
    p_cur.add_argument("--dest", required=True)
    p_cur.add_argument("--desc", required=True)

    p_link = sub.add_parser("link-standard")
    p_link.add_argument("--root", default=".")
    p_link.add_argument("--dir", required=True)
    p_link.add_argument("--standard", required=True)
    p_link.add_argument("--title", required=True)
    p_link.add_argument("--clis", default="")
    p_link.add_argument("--check", action="store_true")

    p_drift = sub.add_parser("semgrep-drift")
    p_drift.add_argument("--project", required=True)
    p_drift.add_argument("--template", required=True)

    p_audit = sub.add_parser("audit")
    p_audit.add_argument("--root", default=".")
    p_audit.add_argument("--mode", choices=("setup", "check"), required=True)
    p_audit.add_argument("--scripts", required=True)
    p_audit.add_argument("--enforcement", required=True)
    p_audit.add_argument("--ecosystems", default="")
    p_audit.add_argument("--clis", default="")
    p_audit.add_argument("--backend", action="append", default=[])
    p_audit.add_argument("--frontend", action="append", default=[])
    p_audit.add_argument("--created-count", type=int, default=0)

    args = parser.parse_args()
    if args.cmd == "detect":
        return cmd_detect(Path(args.root))
    if args.cmd == "resolve-clis":
        print(",".join(resolve_clis(Path(args.root), args.cli, args.mode)))
        return 0
    if args.cmd == "populate-agents":
        return cmd_populate_agents(Path(args.root), args.backend_count, args.frontend_count)
    if args.cmd == "cursor-rule":
        return cmd_cursor_rule(Path(args.src), Path(args.dest), args.desc)
    if args.cmd == "link-standard":
        return cmd_link_standard(args)
    if args.cmd == "semgrep-drift":
        return cmd_semgrep_drift(Path(args.project), Path(args.template))
    return cmd_audit(args)


if __name__ == "__main__":
    sys.exit(main())
