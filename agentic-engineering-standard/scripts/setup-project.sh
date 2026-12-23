#!/usr/bin/env bash
set -euo pipefail

SKILLS_SOURCE="${SKILLS_SOURCE:-${HOME}/coding/skills}"
ENFORCEMENT="${SKILLS_SOURCE}/agentic-engineering-standard/enforcement"
SCRIPTS="${SKILLS_SOURCE}/agentic-engineering-standard/scripts"
AUDIT_PY="${SCRIPTS}/audit-project.py"
MODE="setup"
SHIMS_ONLY=0
TARGET_DIR="."
FORCED_BACKEND=()
FORCED_FRONTEND=()
FORCED_CLIS=()
LEVEL_CHOICE=""
while [ $# -gt 0 ]; do
  case "$1" in
    --check) MODE="check" ;;
    --shims-only) SHIMS_ONLY=1 ;;
    --cli)
      [ $# -ge 2 ] || { echo "missing value for --cli" >&2; exit 2; }
      FORCED_CLIS+=("$2")
      shift
      ;;
    --level)
      case "${2:-}" in full | light | client) ;; *) echo "--level must be full, light or client" >&2; exit 2 ;; esac
      LEVEL_CHOICE="$2"
      shift
      ;;
    --backend)
      [ $# -ge 2 ] || { echo "missing value for --backend" >&2; exit 2; }
      FORCED_BACKEND+=("$2")
      shift
      ;;
    --frontend)
      [ $# -ge 2 ] || { echo "missing value for --frontend" >&2; exit 2; }
      FORCED_FRONTEND+=("$2")
      shift
      ;;
    -*) echo "unknown option: $1" >&2; exit 2 ;;
    *) TARGET_DIR="$1" ;;
  esac
  shift
done
cd "$TARGET_DIR"

if [ ! -d .git ] && ! git rev-parse --git-dir >/dev/null 2>&1; then
  CHILD_REPOS=()
  for child in */; do
    [ -d "${child}.git" ] && CHILD_REPOS+=("${child%/}")
  done
  if [ ${#CHILD_REPOS[@]} -gt 0 ]; then
    echo "$(pwd) is a folder of ${#CHILD_REPOS[@]} separate repositories: ${CHILD_REPOS[*]}. Setting up each one on its own; nothing is created in this folder."
    echo
    child_status=0
    for child in "${CHILD_REPOS[@]}"; do
      args=()
      [ "$MODE" = "check" ] && args+=(--check)
      [ "$SHIMS_ONLY" -eq 1 ] && args+=(--shims-only)
      [ -n "$LEVEL_CHOICE" ] && args+=(--level "$LEVEL_CHOICE")
      for cli_spec in ${FORCED_CLIS[@]+"${FORCED_CLIS[@]}"}; do args+=(--cli "$cli_spec"); done
      for dir in ${FORCED_BACKEND[@]+"${FORCED_BACKEND[@]}"}; do args+=(--backend "$dir"); done
      for dir in ${FORCED_FRONTEND[@]+"${FORCED_FRONTEND[@]}"}; do args+=(--frontend "$dir"); done
      "$0" "${args[@]}" "$(pwd)/${child}" || child_status=$?
      echo
    done
    exit "$child_status"
  fi
fi

LEVEL_QUESTION=""
if [ "$SHIMS_ONLY" -eq 0 ]; then
  LEVEL_QUESTION=$(python3 "${SCRIPTS}/project-level.py" ask)
  if [ -n "$LEVEL_QUESTION" ] && [ -z "$LEVEL_CHOICE" ]; then
    printf '%s\n' "$LEVEL_QUESTION"
    exit 1
  fi
fi

MONTH=$(date +"%Y_%m")
MONTH_DASH=$(date +"%Y-%m")
TODAY=$(date +"%Y-%m-%d")
CREATED=()
MISSING=()
OWNER=()
LOCAL_ONLY=0

create() {
  local path="$1"
  [ -e "$path" ] && return 1
  if [ "$MODE" = "check" ]; then MISSING+=("$path"); return 1; fi
  mkdir -p "$(dirname "$path")"
  cat > "$path"
  CREATED+=("$path")
}

create_from_template() {
  local path="$1" template="$2"
  [ -e "$path" ] && return 1
  if [ "$MODE" = "check" ]; then MISSING+=("$path"); return 1; fi
  mkdir -p "$(dirname "$path")"
  cp "$template" "$path"
  CREATED+=("$path")
}

create_cursor_rule() {
  if [ -e "$1" ]; then return 0; fi
  if [ "$MODE" = "check" ]; then MISSING+=("$1"); return 0; fi
  python3 "$AUDIT_PY" cursor-rule --dest "$1" --desc "$2" --src "$3"
  CREATED+=("$1")
}

if [ ! -e .git ]; then
  if [ "$MODE" = "check" ]; then MISSING+=("git repository"); else git init -q; CREATED+=("git repository"); fi
fi

if [ "$MODE" = "setup" ] && [ -n "$LEVEL_CHOICE" ]; then
  python3 "${SCRIPTS}/project-level.py" save --level "$LEVEL_CHOICE" || exit 2
fi
LEVEL=${LEVEL_CHOICE:-$(python3 "${SCRIPTS}/project-level.py" level)}
CHECKS=$(python3 "${SCRIPTS}/project-level.py" checks)
HOOKS_DIR=""
if [ ! -d .husky ] && [ ! -f lefthook.yml ] && [ ! -f lefthook.yaml ] && [ ! -f .pre-commit-config.yaml ]; then
  HOOKS_DIR=$(git rev-parse --git-path hooks 2>/dev/null || true)
  COMMON_DIR=$(git rev-parse --git-common-dir 2>/dev/null || true)
  [ "$HOOKS_DIR" = "${COMMON_DIR}/hooks" ] || HOOKS_DIR=""
fi
install_hook() {
  [ -n "$HOOKS_DIR" ] || return 0
  if [ "$1" = "pre-commit" ] && [ -n "$CHECKS" ]; then
    if create "${HOOKS_DIR}/$1" < <(sed 's/^exec //' "${ENFORCEMENT}/templates/pre-commit-secrets"; printf '%s\n' "$CHECKS"); then chmod +x "${HOOKS_DIR}/$1"; fi
    return 0
  fi
  if create_from_template "${HOOKS_DIR}/$1" "${ENFORCEMENT}/templates/$2"; then chmod +x "${HOOKS_DIR}/$1"; fi
}
IGNORE_FILE=".gitignore"
if [ "$LEVEL" = "client" ] && git rev-parse --git-dir >/dev/null 2>&1; then
  IGNORE_FILE=$(git rev-parse --git-path info/exclude)
  mkdir -p "$(dirname "$IGNORE_FILE")"
fi

ensure_gitignore() {
  local entry="$1" pattern="$2" check_path="${1%/}"
  grep -qxE "$pattern" "$IGNORE_FILE" 2>/dev/null && return 0
  if git rev-parse --git-dir >/dev/null 2>&1 && {
    git -c core.excludesFile=/dev/null check-ignore -q --no-index "$entry" 2>/dev/null \
      || git -c core.excludesFile=/dev/null check-ignore -q --no-index "$check_path" 2>/dev/null
  }; then
    return 0
  fi
  if [ "$MODE" = "check" ]; then
    MISSING+=("${entry} in ${IGNORE_FILE}")
  else
    [ -s "$IGNORE_FILE" ] && [ "$(tail -c1 "$IGNORE_FILE" | wc -l)" -eq 0 ] && printf '\n' >> "$IGNORE_FILE"
    printf '%s\n' "$entry" >> "$IGNORE_FILE"
    CREATED+=("${entry} in ${IGNORE_FILE}")
  fi
}

sync_symlink() {
  local link="$1" target="$2"
  if [ "$LEVEL" = "client" ] && git ls-files --error-unmatch -- "$link" >/dev/null 2>&1; then
    [ "$(readlink "$link" || true)" = "$target" ] || OWNER+=("Kept the repository's own ${link}; agent links there are not set up")
    return 0
  fi
  if [ ! -e "$link" ] && [ ! -L "$link" ]; then
    [ "$MODE" = "check" ] && return 1
    mkdir -p "$(dirname "$link")"
    ln -s "$target" "$link"
    return 2
  fi
  if [ -L "$link" ] && [ "$(readlink "$link")" != "$target" ]; then
    [ "$MODE" = "check" ] && return 3
    ln -sfn "$target" "$link"
    return 2
  fi
  return 0
}

ensure_symlink() {
  local rc=0
  sync_symlink "$1" "$2" || rc=$?
  case "$rc" in
    1) MISSING+=("$3") ;;
    2) CREATED+=("$1 -> $2") ;;
    3) MISSING+=("$3 target mismatch") ;;
  esac
}

ensure_symlink .skills "$SKILLS_SOURCE" ".skills link"

RESOLVE_ARGS=(resolve-clis --root . --mode "$MODE")
if [ "$SHIMS_ONLY" -eq 1 ] && [ -f .agents/clis ]; then
  EXISTING_CLIS=$(tr '\n' ',' < .agents/clis)
  RESOLVE_ARGS+=(--cli "$EXISTING_CLIS")
fi
for cli_spec in ${FORCED_CLIS[@]+"${FORCED_CLIS[@]}"}; do RESOLVE_ARGS+=(--cli "$cli_spec"); done
CLIS_CSV=$(python3 "$AUDIT_PY" "${RESOLVE_ARGS[@]}")
has_cli() { case ",$CLIS_CSV," in *",$1,"*) return 0 ;; *) return 1 ;; esac; }

if [ "$MODE" = "setup" ]; then
  mkdir -p .agents
  NEW_CLIS_TEXT=$(printf '%s\n' "${CLIS_CSV//,/$'\n'}")
  if [ ! -f .agents/clis ] || [ "$(cat .agents/clis)" != "$NEW_CLIS_TEXT" ]; then
    printf '%s\n' "$NEW_CLIS_TEXT" > .agents/clis
    CREATED+=(".agents/clis (${CLIS_CSV})")
  fi
fi

if [ "$MODE" = "setup" ] && [ -d .agents/skills ]; then
  for existing in .agents/skills/*; do
    [ -L "$existing" ] && [ ! -e "$existing" ] && rm "$existing"
  done
fi
agents_skills_missing=0
agents_skills_created=0
for skill in "$SKILLS_SOURCE"/*/SKILL.md; do
  [ -f "$skill" ] || continue
  skill_name=$(basename "$(dirname "$skill")")
  rc=0
  sync_symlink ".agents/skills/${skill_name}" "../../.skills/${skill_name}" || rc=$?
  if [ "$rc" -eq 1 ] || [ "$rc" -eq 3 ]; then
    agents_skills_missing=1
  elif [ "$rc" -eq 2 ]; then
    agents_skills_created=1
  fi
done
[ "$agents_skills_missing" -eq 1 ] && MISSING+=(".agents/skills symlink bridge") || true
[ "$agents_skills_created" -eq 1 ] && CREATED+=(".agents/skills/* -> ../../.skills/*") || true

if has_cli claude; then
  ensure_symlink .claude/skills ../.agents/skills ".claude/skills symlink"
  ensure_symlink .claude/agents ../.agents/agents ".claude/agents symlink"
fi
if has_cli codex; then
  ensure_symlink .codex/skills ../.agents/skills ".codex/skills symlink"
fi
if has_cli cursor; then
  ensure_symlink .cursor/skills ../.agents/skills ".cursor/skills symlink"
fi

if [ "$MODE" = "setup" ] && [ -d .agents/agents ]; then
  for existing in .agents/agents/*; do
    [ -L "$existing" ] && [ ! -e "$existing" ] && rm "$existing"
  done
fi
agents_def_missing=0
agents_def_created=0
for agent_file in "$SKILLS_SOURCE"/agentic-engineering-standard/agents/*.md; do
  [ -f "$agent_file" ] || continue
  agent_name=$(basename "$agent_file")
  rc=0
  sync_symlink ".agents/agents/${agent_name}" "../../.skills/agentic-engineering-standard/agents/${agent_name}" || rc=$?
  if [ "$rc" -eq 1 ] || [ "$rc" -eq 3 ]; then
    agents_def_missing=1
  elif [ "$rc" -eq 2 ]; then
    agents_def_created=1
  fi
done
[ "$agents_def_missing" -eq 1 ] && MISSING+=(".agents/agents symlink bridge") || true
[ "$agents_def_created" -eq 1 ] && CREATED+=(".agents/agents/* -> ../../.skills/agentic-engineering-standard/agents/*") || true

for ignored_entry in '.skills:\.skills/?' '.agents/:\.agents/?' '.claude/:\.claude/?' '.codex/:\.codex/?' '.cursor/:\.cursor/?' '.github/copilot-instructions.md:\.github/copilot-instructions\.md'; do
  ensure_gitignore "${ignored_entry%%:*}" "${ignored_entry#*:}"
done

ECOSYSTEMS="none detected"
IS_WORKSPACE=0
BACKEND_DIRS=(${FORCED_BACKEND[@]+"${FORCED_BACKEND[@]}"})
FRONTEND_DIRS=(${FORCED_FRONTEND[@]+"${FORCED_FRONTEND[@]}"})
USE_AUTO=0
[ ${#FORCED_BACKEND[@]} -eq 0 ] && [ ${#FORCED_FRONTEND[@]} -eq 0 ] && USE_AUTO=1
while IFS=$'\t' read -r kind val; do
  case "$kind" in
    ecosystems) ECOSYSTEMS="$val" ;;
    workspace) IS_WORKSPACE="$val" ;;
    backend) [ "$USE_AUTO" -eq 1 ] && BACKEND_DIRS+=("$val") || true ;;
    frontend) [ "$USE_AUTO" -eq 1 ] && FRONTEND_DIRS+=("$val") || true ;;
  esac
done < <(python3 "$AUDIT_PY" detect --root .)

if [ "$LEVEL" = "light" ]; then
  create AGENTS.md <<'EOF' || true
# AGENTS.md

Single entry point for every agent and contributor in this small project.

- Follow `.skills/agentic-engineering-standard/HARD-RULES.md`. This project has no `SPEC.md`, `TASK.md` or `docs/` unless they are added later, so skip the rules about them.
- Review diffs against `.skills/agentic-engineering-standard/enforcement/REVIEW.md` before commit.

## Commands
- Run: <fill in>
- Checks and tests: <fill in>
EOF
elif [ "$LEVEL" = "full" ] && create AGENTS.md <<'EOF'; then
# AGENTS.md

Single entry point for every agent and contributor. Read once per session, then only the atomic `rules/*.md` slices it points to.

## 1. Sources of truth (highest first)
1. `SPEC.md`: the product and system specification. Wins every conflict.
2. This file and `.skills/` (agentic, backend, frontend, monorepo standards).
3. Existing code: a pattern source only where it follows 1 and 2; code that breaks them is a defect, never a pattern.

Live state is `TASK.md`; at session start, read `TASK.md` first and inspect `docs/AUDIT_BACKLOG.md`, `docs/BACKLOG.md`, and `docs/DECISIONS.md` as needed.

Every agent follows `.skills/agentic-engineering-standard/HARD-RULES.md` and reviews diffs against `.skills/agentic-engineering-standard/enforcement/REVIEW.md` before commit.

## 2. Project commands
- Format and lint: <fill in>
- Typecheck: <fill in>
- Tests: <fill in>
- Pre-commit gate: <fill in>

## 3. Patterns to copy
| The change needs | Copy this file |
| :--- | :--- |
| <fill in as the project grows> | |

## 4. Stop and ask
Destructive data or schema actions, public contract changes, new dependencies or infrastructure, conflicting rules, gates that cannot both pass.

## 5. Memory
`TASK.md` (hot, <= 40 lines; aim for 30), `docs/BACKLOG.md`, `docs/AUDIT_BACKLOG.md`, `docs/DECISIONS.md`, `docs/designs/`, `docs/reports/`, `docs/archive/COMPLETED_YYYY_MM.md` (`agentic-engineering-standard/rules/process-git-memory.md`).
EOF
  python3 "$AUDIT_PY" populate-agents --root . --backend-count "${#BACKEND_DIRS[@]}" --frontend-count "${#FRONTEND_DIRS[@]}"
fi

if has_cli antigravity; then
  create_from_template .agents/hooks.json "${ENFORCEMENT}/templates/antigravity-hooks.json" || true
fi
if has_cli cursor; then
  create_from_template .cursor/hooks.json "${ENFORCEMENT}/templates/cursor-hooks.json" || true
fi

if [ "$SHIMS_ONLY" -eq 1 ]; then
  if has_cli antigravity && [ ${#BACKEND_DIRS[@]} -gt 0 ]; then
    create_from_template .agents/rules/backend-data.md "${ENFORCEMENT}/templates/rules-backend-data.md" || true
    create_from_template .agents/rules/backend-api.md "${ENFORCEMENT}/templates/rules-backend-api.md" || true
  fi
  if has_cli antigravity && [ ${#FRONTEND_DIRS[@]} -gt 0 ]; then
    create_from_template .agents/rules/frontend-ui.md "${ENFORCEMENT}/templates/rules-frontend-ui.md" || true
  fi
  if has_cli cursor && [ ${#BACKEND_DIRS[@]} -gt 0 ]; then
    create_cursor_rule .cursor/rules/backend-data.mdc "Backend persistence and migration rules" "${ENFORCEMENT}/templates/rules-backend-data.md"
    create_cursor_rule .cursor/rules/backend-api.mdc "Backend transport, service and API rules" "${ENFORCEMENT}/templates/rules-backend-api.md"
  fi
  if has_cli cursor && [ ${#FRONTEND_DIRS[@]} -gt 0 ]; then
    create_cursor_rule .cursor/rules/frontend-ui.mdc "Frontend UI primitives, tokens, states and a11y rules" "${ENFORCEMENT}/templates/rules-frontend-ui.md"
  fi
  echo "Synced local CLI shims (${CLIS_CSV}) in $(pwd): ${#CREATED[@]} created"
  exit 0
fi

if [ "$LEVEL" != "client" ] && has_cli claude; then
  create CLAUDE.md <<'EOF' || true
@AGENTS.md

# Claude Code in this repository

Rules: `AGENTS.md`, `SPEC.md` and `.skills/` rule packs. Enforcement: `.skills/agentic-engineering-standard/enforcement/README.md`.
EOF
fi

DOMAIN_POINTERS=""
[ ${#BACKEND_DIRS[@]} -gt 0 ] && DOMAIN_POINTERS="${DOMAIN_POINTERS} Server code also follows .skills/backend-engineering-standard/SKILL.md."
[ ${#FRONTEND_DIRS[@]} -gt 0 ] && DOMAIN_POINTERS="${DOMAIN_POINTERS} UI code follows .skills/frontend-engineering-standard/SKILL.md."
[ "$IS_WORKSPACE" -eq 1 ] && DOMAIN_POINTERS="${DOMAIN_POINTERS} Monorepo layout follows .skills/monorepo-engineering-standard/SKILL.md."
POINTER="Read and follow AGENTS.md and .skills/agentic-engineering-standard/HARD-RULES.md before any change.${DOMAIN_POINTERS} Read matching rules/*.md files before the first edit. Before committing, review the diff against .skills/agentic-engineering-standard/enforcement/REVIEW.md. Never push; the owner pushes."

GEMINI_EXTRA=""
[ ${#BACKEND_DIRS[@]} -gt 0 ] && GEMINI_EXTRA="${GEMINI_EXTRA}- Server code: \`.skills/backend-engineering-standard/SKILL.md\`\n"
[ ${#FRONTEND_DIRS[@]} -gt 0 ] && GEMINI_EXTRA="${GEMINI_EXTRA}- UI code: \`.skills/frontend-engineering-standard/SKILL.md\`\n"
[ "$IS_WORKSPACE" -eq 1 ] && GEMINI_EXTRA="${GEMINI_EXTRA}- Monorepo layout: \`.skills/monorepo-engineering-standard/SKILL.md\`\n"

if [ "$LEVEL" != "client" ] && has_cli antigravity; then
  create GEMINI.md <<EOF || true
@AGENTS.md
@.skills/agentic-engineering-standard/HARD-RULES.md

Read the matching index & atomic \`rules/*.md\` files before editing (never inline-expand full manuals with \`@\`):
$(printf '%b' "$GEMINI_EXTRA")- Before commit: \`.skills/agentic-engineering-standard/enforcement/REVIEW.md\`
EOF
fi

if has_cli copilot; then
  create .github/copilot-instructions.md <<EOF || true
${POINTER}
EOF
fi

if has_cli cursor; then
  create .cursor/rules/standards.mdc <<EOF || true
---
description: Owner standards for every change
alwaysApply: true
---
${POINTER}
EOF
fi

while IFS= read -r hook_err; do
  case "$hook_err" in
    "") ;;
    owner$'\t'*) OWNER+=("${hook_err#owner$'\t'}") ;;
    *) MISSING+=("$hook_err") ;;
  esac
done < <(python3 "${SCRIPTS}/check-hooks-config.py")
if [ -f .skills/agentic-engineering-standard/enforcement/hooks/guard.py ] && [ -f .agents/hooks.json ]; then
  if ! printf '{"cwd":".","toolCall":{"name":"run_command","args":{"CommandLine":"git push"}}}' | AGENT_GUARD_ALWAYS_ON=1 python3 .skills/agentic-engineering-standard/enforcement/hooks/guard.py --cli=antigravity 2>/dev/null | grep -q '"deny"'; then
    MISSING+=("hook smoke probe failed: guard.py did not deny git push")
  fi
fi

report_hook_drift() {
  if [ -f "$1" ] && ! cmp -s "$1" "${ENFORCEMENT}/templates/$2"; then
    OWNER+=("Optional update: $1 differs from the skills template (cp ${ENFORCEMENT}/templates/$2 $1 after reviewing diff)")
  fi
}
report_hook_drift .agents/hooks.json antigravity-hooks.json
report_hook_drift .cursor/hooks.json cursor-hooks.json

ensure_domain_pointer() {
  local path="$1" needle="$2" line="$3"
  [ "$MODE" = "setup" ] && [ "$LEVEL" != "client" ] || return 0
  if [ -f "$path" ] && ! grep -Fq -- "$needle" "$path"; then
    if [ -s "$path" ] && [ "$(tail -c1 "$path" | wc -l)" -eq 0 ]; then
      printf '\n' >> "$path"
    fi
    printf '%s\n' "$line" >> "$path"
    CREATED+=("${path} pointer to ${needle}")
  fi
}

require_pointer() {
  [ -f "$1" ] && ! grep -Fq -- "$2" "$1" && MISSING+=("${1} is missing required instruction: ${2}") || true
}

if [ "$LEVEL" = "full" ]; then require_pointer AGENTS.md "SPEC.md"; fi
require_pointer AGENTS.md ".skills/agentic-engineering-standard/HARD-RULES.md"
require_pointer AGENTS.md ".skills/agentic-engineering-standard/enforcement/REVIEW.md"
has_cli claude && require_pointer CLAUDE.md "@AGENTS.md" || true
has_cli antigravity && require_pointer GEMINI.md "@AGENTS.md" || true
has_cli cursor && require_pointer .cursor/rules/standards.mdc "alwaysApply: true" || true
if [ ${#BACKEND_DIRS[@]} -gt 0 ]; then
  has_cli antigravity && ensure_domain_pointer GEMINI.md ".skills/backend-engineering-standard/SKILL.md" "- Server code: \`.skills/backend-engineering-standard/SKILL.md\`" || true
  has_cli copilot && ensure_domain_pointer .github/copilot-instructions.md ".skills/backend-engineering-standard/SKILL.md" "Server code also follows .skills/backend-engineering-standard/SKILL.md (read matching rules/*.md before the first edit)." || true
  has_cli cursor && ensure_domain_pointer .cursor/rules/standards.mdc ".skills/backend-engineering-standard/SKILL.md" "Server code also follows .skills/backend-engineering-standard/SKILL.md (read matching rules/*.md before the first edit)." || true
fi
if [ ${#FRONTEND_DIRS[@]} -gt 0 ]; then
  has_cli antigravity && ensure_domain_pointer GEMINI.md ".skills/frontend-engineering-standard/SKILL.md" "- UI code: \`.skills/frontend-engineering-standard/SKILL.md\`" || true
  has_cli copilot && ensure_domain_pointer .github/copilot-instructions.md ".skills/frontend-engineering-standard/SKILL.md" "UI code follows .skills/frontend-engineering-standard/SKILL.md (read matching rules/*.md before the first edit)." || true
  has_cli cursor && ensure_domain_pointer .cursor/rules/standards.mdc ".skills/frontend-engineering-standard/SKILL.md" "UI code follows .skills/frontend-engineering-standard/SKILL.md (read matching rules/*.md before the first edit)." || true
fi
ACTIVE_POINTER_FILES=()
has_cli antigravity && ACTIVE_POINTER_FILES+=(GEMINI.md)
has_cli copilot && ACTIVE_POINTER_FILES+=(.github/copilot-instructions.md)
has_cli cursor && ACTIVE_POINTER_FILES+=(.cursor/rules/standards.mdc)
for ptr_file in ${ACTIVE_POINTER_FILES[@]+"${ACTIVE_POINTER_FILES[@]}"}; do
  for ptr_text in AGENTS.md HARD-RULES.md .skills/agentic-engineering-standard/enforcement/REVIEW.md; do
    require_pointer "$ptr_file" "$ptr_text"
  done
  if [ ${#BACKEND_DIRS[@]} -gt 0 ]; then
    require_pointer "$ptr_file" ".skills/backend-engineering-standard/SKILL.md"
  fi
  if [ ${#FRONTEND_DIRS[@]} -gt 0 ]; then
    require_pointer "$ptr_file" ".skills/frontend-engineering-standard/SKILL.md"
  fi
done

if [ "$LEVEL" = "full" ]; then
create TASK.md <<EOF || true
# Active Task State

**Last Updated:** ${TODAY}

## 1. Goal
<one line, from SPEC.md>

## 2. Active Task
- [ ] <step>

## 3. Queued Tasks
- Full backlog: \`docs/BACKLOG.md\`
- Open items: \`docs/AUDIT_BACKLOG.md\`

## 4. Waiting on User / Blockers
- None.
EOF

if [ ! -f SPEC.md ] && [ ! -f SPECS.md ]; then
  create SPEC.md <<EOF || true
# System Specification

**Version:** 0.1.0 (${TODAY})

## 1. Product overview
- Problem, users, core workflows

## 2. Architecture invariants
- Runtime and language
- Data persistence and transaction rules
- Public API contract and error envelope
EOF
fi

create docs/README.md <<'EOF' || true
# Project knowledge base

`BACKLOG.md` features and roadmap, `AUDIT_BACKLOG.md` open items, `DECISIONS.md` decisions, `designs/` blueprints, `reports/` point-in-time audits, `archive/` completed work by month.
EOF

create docs/BACKLOG.md <<'EOF' || true
# Product Backlog & Roadmap

## 1. Scheduled Phases
| Phase | Target | Scope | Design Doc |
| :--- | :--- | :--- | :--- |

## 2. Queued Features

## 3. Parked Ideas
EOF

create docs/AUDIT_BACKLOG.md <<'EOF' || true
# Audit Backlog

| ID | Type | Date | Source | Where | Summary |
| :--- | :--- | :--- | :--- | :--- | :--- |

## Counts
- FIX: 0 | VERIFY: 0 | DECIDE: 0 | WATCH: 0 | Total: 0
EOF

create docs/DECISIONS.md <<EOF || true
# Architecture Decision Records (ADRs)

## ADR-001: Agent rules and enforcement layers (${TODAY})
- **Context:** Agents skip written rules unless something outside them checks.
- **Decision:** Follow \`.skills\` standards; enforce through managed settings, directory pointers, project gates, CI and owner review before push.
- **Rejected:** Rules in documents only.
- **Status:** Approved
EOF

create "docs/archive/COMPLETED_${MONTH}.md" <<EOF || true
# Completed Tasks — ${MONTH_DASH}

## 1. Completed Milestones & Commits

## 2. Closed Audit Items
| ID | Closed | Outcome | Commit | Summary |
| :--- | :--- | :--- | :--- | :--- |
EOF

if [ ! -f scripts/checks/check-rules.py ]; then
  if [ "$MODE" = "check" ]; then
    MISSING+=("scripts/checks/check-rules.py (language-independent rule check)")
  else
    mkdir -p scripts/checks
    cp "${SCRIPTS}/check-rules.py" "${SCRIPTS}/memory_rules.py" "${SCRIPTS}/rule_exceptions.py" scripts/checks/
    CREATED+=("scripts/checks/check-rules.py" "scripts/checks/memory_rules.py" "scripts/checks/rule_exceptions.py")
    KNOWN=""
    if [ -n "$LEVEL_QUESTION" ] && [ ! -f scripts/checks/known-problems.json ]; then
      KNOWN=$(python3 scripts/checks/check-rules.py --include-untracked --record-known .)
    fi
    if [ -n "$KNOWN" ] && [ -f scripts/checks/known-problems.json ]; then
      CREATED+=("scripts/checks/known-problems.json")
      OWNER+=("Existing code: ${KNOWN} in scripts/checks/known-problems.json, so only new ones are reported. Lower the list as old code is fixed")
    elif [ ! -f scripts/checks/known-problems.json ] && [[ "$(python3 scripts/checks/check-rules.py --include-untracked .)" =~ :[0-9]+\ (comment|suppression|type-bypass|fn-length|nesting|params|file-length|duplication|test-path|test-quality):\  ]]; then
      OWNER+=("Existing code already breaks some rules: approve running scripts/checks/check-rules.py --record-known, so only new problems are reported")
    fi
  fi
fi
if [ ! -f scripts/checks/semgrep.yml ]; then
  SEMGREP_ARGS=(semgrep-rules --template "${ENFORCEMENT}/templates/semgrep.yml" --ecosystems "$ECOSYSTEMS")
  [ ${#BACKEND_DIRS[@]} -eq 0 ] || SEMGREP_ARGS+=(--server)
  [ ${#FRONTEND_DIRS[@]} -eq 0 ] || SEMGREP_ARGS+=(--ui)
  SEMGREP_RULES=$(python3 "$AUDIT_PY" "${SEMGREP_ARGS[@]}")
  if [ -n "$SEMGREP_RULES" ]; then create scripts/checks/semgrep.yml <<<"$SEMGREP_RULES" || true; fi
fi
if [ "$MODE" = "setup" ]; then
  if [ -z "$CHECKS" ] && create_from_template scripts/gates.sh "${ENFORCEMENT}/templates/gates.sh"; then
    chmod +x scripts/gates.sh
  fi
  if [ ! -f cspell.json ] && [ ! -f .cspell.json ] && ! ls cspell.config.* >/dev/null 2>&1; then
    create_from_template cspell.json "${ENFORCEMENT}/templates/cspell.json" || true
  fi
  install_hook pre-commit pre-commit
  install_hook commit-msg commit-msg
fi

for dir in docs/designs docs/reports; do
  if [ ! -d "$dir" ]; then
    if [ "$MODE" = "check" ]; then MISSING+=("$dir/"); else mkdir -p "$dir"; touch "$dir/.gitkeep"; CREATED+=("$dir/"); fi
  fi
done
elif [ "$MODE" = "setup" ]; then
  install_hook pre-commit pre-commit-secrets
fi

link_standard() {
  [ "$LEVEL" != "client" ] || return 0
  local args=(link-standard --root . --dir "$1" --standard "$2" --title "$3" --clis "$CLIS_CSV")
  if [ "$MODE" = "check" ]; then args+=(--check); fi
  while IFS=$'\t' read -r kind val; do
    if [ "$kind" = "missing" ]; then
      MISSING+=("$val")
    elif [ "$kind" = "created" ]; then
      CREATED+=("$val")
    fi
  done < <(python3 "$AUDIT_PY" "${args[@]}")
}

for dir in ${BACKEND_DIRS[@]+"${BACKEND_DIRS[@]}"}; do
  if [ -n "$dir" ]; then
    link_standard "$dir" backend-engineering-standard "Server rules"
  fi
done
if [ ${#BACKEND_DIRS[@]} -gt 0 ]; then
  if has_cli antigravity; then
    create_from_template .agents/rules/backend-data.md "${ENFORCEMENT}/templates/rules-backend-data.md" || true
    create_from_template .agents/rules/backend-api.md "${ENFORCEMENT}/templates/rules-backend-api.md" || true
  fi
  if has_cli cursor; then
    create_cursor_rule .cursor/rules/backend-data.mdc "Backend persistence and migration rules" "${ENFORCEMENT}/templates/rules-backend-data.md"
    create_cursor_rule .cursor/rules/backend-api.mdc "Backend transport, service and API rules" "${ENFORCEMENT}/templates/rules-backend-api.md"
  fi
fi
for dir in ${FRONTEND_DIRS[@]+"${FRONTEND_DIRS[@]}"}; do
  if [ -n "$dir" ]; then
    link_standard "$dir" frontend-engineering-standard "UI rules"
  fi
done
if [ ${#FRONTEND_DIRS[@]} -gt 0 ]; then
  if has_cli antigravity; then
    create_from_template .agents/rules/frontend-ui.md "${ENFORCEMENT}/templates/rules-frontend-ui.md" || true
  fi
  if has_cli cursor; then
    create_cursor_rule .cursor/rules/frontend-ui.mdc "Frontend UI primitives, tokens, states and a11y rules" "${ENFORCEMENT}/templates/rules-frontend-ui.md"
  fi
fi
if [ "$IS_WORKSPACE" -eq 1 ]; then
  link_standard . monorepo-engineering-standard "Repository rules"
fi

AUDIT_ARGS=(audit --root . --mode "$MODE" --scripts "$SCRIPTS" --enforcement "$ENFORCEMENT" --ecosystems "$ECOSYSTEMS" --clis "$CLIS_CSV" --created-count "${#CREATED[@]}")
for dir in ${BACKEND_DIRS[@]+"${BACKEND_DIRS[@]}"}; do AUDIT_ARGS+=(--backend "$dir"); done
for dir in ${FRONTEND_DIRS[@]+"${FRONTEND_DIRS[@]}"}; do AUDIT_ARGS+=(--frontend "$dir"); done
while IFS=$'\t' read -r kind val; do
  case "$kind" in
    local_only) LOCAL_ONLY="$val" ;;
    rule_line) printf '%s\n' "$val" ;;
    missing) MISSING+=("$val") ;;
    owner)
      if [ "$LEVEL" != "client" ] || [[ "$val" != "On the remote"* ]]; then OWNER+=("$val"); fi
      ;;
  esac
done < <(python3 "$AUDIT_PY" "${AUDIT_ARGS[@]}")

RECOMMENDED=()
EXCEPTED=()
SORTED=$(printf '%s\n' ${MISSING[@]+"${MISSING[@]}"} | python3 "${SCRIPTS}/project-level.py" sort --level "$LEVEL")
MISSING=()
while IFS=$'\t' read -r need item; do
  case "$need" in
    required) MISSING+=("$item") ;;
    recommended) RECOMMENDED+=("$item") ;;
    excepted) EXCEPTED+=("$item") ;;
  esac
done <<<"$SORTED"
echo "Project setup report ($(pwd), mode: ${MODE}, level: ${LEVEL}, clis: ${CLIS_CSV})"
echo "Detected: ${ECOSYSTEMS}; server parts: ${BACKEND_DIRS[*]:-none}; UI parts: ${FRONTEND_DIRS[*]:-none}"
echo
echo "Created (${#CREATED[@]}):"
for item in "${CREATED[@]}"; do echo "  + ${item}"; done
echo
echo "Still missing (${#MISSING[@]}):"
for item in "${MISSING[@]}"; do echo "  - ${item}"; done
echo
echo "Recommended (${#RECOMMENDED[@]}):"
for item in ${RECOMMENDED[@]+"${RECOMMENDED[@]}"}; do echo "  ~ ${item}"; done
echo
echo "Allowed exceptions (${#EXCEPTED[@]}):"
for item in ${EXCEPTED[@]+"${EXCEPTED[@]}"}; do echo "  = ${item}"; done
echo
echo "Owner actions (${#OWNER[@]}):"
for item in "${OWNER[@]}"; do echo "  ! ${item}"; done
if [ "$MODE" = "check" ]; then
  if [ ${#MISSING[@]} -eq 0 ]; then
    [ "$LOCAL_ONLY" -eq 1 ] && echo "Setup check passed locally; cross-device continuity unverified" || echo "Setup check passed"
  else
    echo "Setup check failed"
    exit 1
  fi
fi
