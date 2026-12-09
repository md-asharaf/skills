#!/usr/bin/env bash
set -euo pipefail

SKILLS_SOURCE="${SKILLS_SOURCE:-${HOME}/coding/skills}"
ENFORCEMENT="${SKILLS_SOURCE}/agentic-engineering-standard/enforcement"
SCRIPTS="${SKILLS_SOURCE}/agentic-engineering-standard/scripts"
MODE="setup"
TARGET_DIR="."
FORCED_BACKEND=()
FORCED_FRONTEND=()
while [ $# -gt 0 ]; do
  case "$1" in
    --check) MODE="check" ;;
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
    -*)
      echo "unknown option: $1" >&2
      exit 2
      ;;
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
      for dir in ${FORCED_BACKEND[@]+"${FORCED_BACKEND[@]}"}; do
        args+=(--backend "$dir")
      done
      for dir in ${FORCED_FRONTEND[@]+"${FORCED_FRONTEND[@]}"}; do
        args+=(--frontend "$dir")
      done
      "$0" "${args[@]}" "$(pwd)/${child}" || child_status=$?
      echo
    done
    exit "$child_status"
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
  if [ -e "$path" ]; then return 1; fi
  if [ "$MODE" = "check" ]; then MISSING+=("$path"); return 1; fi
  mkdir -p "$(dirname "$path")"
  cat > "$path"
  CREATED+=("$path")
}

any_file_exists() {
  local path
  for path in "$@"; do
    [ -f "$path" ] && return 0
  done
  return 1
}

file_contains() {
  local text="$1"
  shift
  local path
  for path in "$@"; do
    [ -f "$path" ] && grep -Fq -- "$text" "$path" && return 0
  done
  return 1
}

has_gate_invocation() {
  local mode="$1"
  shift
  local path
  local pattern="(^|[[:space:]{;])(-[[:space:]]+)?(run:|script:|command:|entry:)?[[:space:]]*(exec[[:space:]]+|(bash|sh)[[:space:]]+['\"]?)?(\\./)?scripts/gates\\.sh[[:space:]]+${mode}(['\"]?([[:space:];}]|$))"
  for path in "$@"; do
    [ -f "$path" ] || continue
    if grep -Eqs "$pattern" "$path"; then
      return 0
    fi
  done
  return 1
}

gates_has_ci() {
  [ -f scripts/gates.sh ] && grep -Eq '^[[:space:]]*ci\)' scripts/gates.sh
}

gates_has_split() {
  [ -f scripts/gates.sh ] && grep -Eq '^[[:space:]]*static\)' scripts/gates.sh && grep -Eq '^[[:space:]]*runtime\)' scripts/gates.sh
}

has_ci_gate_invocation() {
  { has_gate_invocation ci "$@" && gates_has_ci; } && return 0
  has_gate_invocation static "$@" && has_gate_invocation runtime "$@" && gates_has_split
}

gate_branch() {
  local mode="$1"
  [ -f scripts/gates.sh ] || return 0
  sed -n "/^[[:space:]]*${mode})/,/^[[:space:]]*;;/p" scripts/gates.sh
}

has_secret_scan() {
  local path
  for path in "$@"; do
    [ -f "$path" ] || continue
    if grep -Eqs "(^|[[:space:]{;])(-[[:space:]]+)?(run:|script:|command:)?[[:space:]]*(exec[[:space:]]+|(bash|sh)[[:space:]]+['\"]?)?(\\./)?gitleaks[[:space:]]+git([[:space:];\"']|$)" "$path"; then
      return 0
    fi
  done
  if [ -x scripts/gates.sh ]; then
    if has_gate_invocation ci "$@" && gates_has_ci && gate_branch ci | grep -Eq '^[[:space:]]*gitleaks[[:space:]]+git([[:space:]]|$)'; then
      return 0
    fi
    if has_gate_invocation static "$@" && has_gate_invocation runtime "$@" && gates_has_split && gate_branch static | grep -Eq '^[[:space:]]*gitleaks[[:space:]]+git([[:space:]]|$)'; then
      return 0
    fi
  fi
  return 1
}

if [ ! -d .git ]; then
  if [ "$MODE" = "check" ]; then MISSING+=("git repository"); else git init -q; CREATED+=("git repository"); fi
fi

ensure_gitignore() {
  local entry="$1" pattern="$2"
  local check_path="${entry%/}"
  if grep -qxE "$pattern" .gitignore 2>/dev/null; then
    return 0
  fi
  if git rev-parse --git-dir >/dev/null 2>&1 && {
    git -c core.excludesFile=/dev/null check-ignore -q --no-index "$entry" 2>/dev/null \
      || git -c core.excludesFile=/dev/null check-ignore -q --no-index "$check_path" 2>/dev/null
  }; then
    return 0
  fi
  if [ "$MODE" = "check" ]; then
    MISSING+=("${entry} in .gitignore")
  else
    if [ -s .gitignore ] && [ "$(tail -c1 .gitignore | wc -l)" -eq 0 ]; then
      printf '\n' >> .gitignore
    fi
    printf '%s\n' "$entry" >> .gitignore
    CREATED+=("${entry} in .gitignore")
  fi
}

sync_symlink() {
  local link="$1" target="$2"
  if [ ! -e "$link" ] && [ ! -L "$link" ]; then
    if [ "$MODE" = "check" ]; then
      return 1
    fi
    mkdir -p "$(dirname "$link")"
    ln -s "$target" "$link"
    return 2
  fi
  if [ -L "$link" ] && [ "$(readlink "$link")" != "$target" ]; then
    if [ "$MODE" = "check" ]; then
      return 3
    fi
    ln -sfn "$target" "$link"
    return 2
  fi
  return 0
}

ensure_symlink() {
  local link="$1" target="$2" label="$3" rc=0
  sync_symlink "$link" "$target" || rc=$?
  case "$rc" in
    1) MISSING+=("${label}") ;;
    2) CREATED+=("${link} -> ${target}") ;;
    3) MISSING+=("${label} target mismatch") ;;
  esac
}

ensure_symlink .skills "$SKILLS_SOURCE" ".skills link"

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
[ "$agents_skills_missing" -eq 1 ] && MISSING+=(".agents/skills symlink bridge")
[ "$agents_skills_created" -eq 1 ] && CREATED+=(".agents/skills/* -> ../../.skills/*")

for bridge in .claude/skills .codex/skills .cursor/skills; do
  ensure_symlink "$bridge" ../.agents/skills "${bridge} symlink"
done

for ignored_entry in '.skills:\.skills/?' '.agents/skills/:\.agents/skills/?' '.claude/skills:\.claude/skills/?' '.codex/skills:\.codex/skills/?' '.cursor/skills:\.cursor/skills/?'; do
  ensure_gitignore "${ignored_entry%%:*}" "${ignored_entry#*:}"
done

DETECTED=$(python3 "${SCRIPTS}/detect-project.py" .)
ECOSYSTEMS=$(python3 -c "import json,sys;print(', '.join(json.loads(sys.argv[1])['ecosystems']) or 'none detected')" "$DETECTED")
BACKEND_DIRS=()
FRONTEND_DIRS=()
if [ ${#FORCED_BACKEND[@]} -gt 0 ] || [ ${#FORCED_FRONTEND[@]} -gt 0 ]; then
  BACKEND_DIRS=(${FORCED_BACKEND[@]+"${FORCED_BACKEND[@]}"})
  FRONTEND_DIRS=(${FORCED_FRONTEND[@]+"${FORCED_FRONTEND[@]}"})
else
  while IFS= read -r dir; do
    [ -n "$dir" ] && BACKEND_DIRS+=("$dir")
  done < <(python3 -c "import json,sys;[print(p['dir']) for p in json.loads(sys.argv[1])['parts'] if 'backend' in p['roles']]" "$DETECTED")
  while IFS= read -r dir; do
    [ -n "$dir" ] && FRONTEND_DIRS+=("$dir")
  done < <(python3 -c "import json,sys;[print(p['dir']) for p in json.loads(sys.argv[1])['parts'] if 'frontend' in p['roles']]" "$DETECTED")
fi
IS_WORKSPACE=0
if python3 -c "import json,sys;sys.exit(0 if json.loads(sys.argv[1])['workspace'] else 1)" "$DETECTED"; then
  IS_WORKSPACE=1
fi

create AGENTS.md <<'EOF' || true
# AGENTS.md

Single entry point for every agent and contributor. Read once per session, then only the slices it points to.

## 1. Sources of truth (highest first)
1. `SPEC.md`: the product and system specification. Wins every conflict.
2. This file and `.skills/` (agentic, backend, frontend, monorepo standards).
3. Existing code: a pattern source only where it follows 1 and 2; code that breaks them is a defect, never a pattern.

Live state is `TASK.md`; at session start, read `TASK.md` first and check `docs/AUDIT_BACKLOG.md`, `docs/BACKLOG.md`, and `docs/DECISIONS.md` as needed.

Every agent (Claude Code, Codex, Cursor, Copilot, Gemini and others) follows `.skills/agentic-engineering-standard/HARD-RULES.md` and, before committing, reviews its diff against `.skills/agentic-engineering-standard/enforcement/REVIEW.md`.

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
`TASK.md` (hot, <= 40 lines; aim for 30), `docs/BACKLOG.md`, `docs/AUDIT_BACKLOG.md`, `docs/DECISIONS.md`, `docs/designs/`, `docs/reports/`, `docs/archive/COMPLETED_YYYY_MM.md`, in the schemas of the agentic standard §9.2.
EOF

create CLAUDE.md <<'EOF' || true
@AGENTS.md

# Claude Code in this repository

Rules: `AGENTS.md`, `SPEC.md` and the standards in `.skills/`. Enforcement layers: `.skills/agentic-engineering-standard/enforcement/README.md`.
EOF

DOMAIN_POINTERS=""
[ ${#BACKEND_DIRS[@]} -gt 0 ] && DOMAIN_POINTERS="${DOMAIN_POINTERS} Server code also follows .skills/backend-engineering-standard/SKILL.md."
[ ${#FRONTEND_DIRS[@]} -gt 0 ] && DOMAIN_POINTERS="${DOMAIN_POINTERS} UI code follows .skills/frontend-engineering-standard/SKILL.md."
[ "$IS_WORKSPACE" -eq 1 ] && DOMAIN_POINTERS="${DOMAIN_POINTERS} Monorepo layout follows .skills/universal-enterprise-monorepo/SKILL.md."
POINTER="Read and follow AGENTS.md and .skills/agentic-engineering-standard/HARD-RULES.md before any change.${DOMAIN_POINTERS} Read matching standard sections before the first edit. Before committing, review the diff against .skills/agentic-engineering-standard/enforcement/REVIEW.md. Never push; the owner pushes."

GEMINI_EXTRA=""
[ ${#BACKEND_DIRS[@]} -gt 0 ] && GEMINI_EXTRA="${GEMINI_EXTRA}- Server code: \`.skills/backend-engineering-standard/SKILL.md\`\n"
[ ${#FRONTEND_DIRS[@]} -gt 0 ] && GEMINI_EXTRA="${GEMINI_EXTRA}- UI code: \`.skills/frontend-engineering-standard/SKILL.md\`\n"
[ "$IS_WORKSPACE" -eq 1 ] && GEMINI_EXTRA="${GEMINI_EXTRA}- Monorepo layout: \`.skills/universal-enterprise-monorepo/SKILL.md\`\n"

create GEMINI.md <<EOF || true
@AGENTS.md
@.skills/agentic-engineering-standard/HARD-RULES.md

Read matching sections with \`grep -n '^##'\` before editing (never inline-expand full manuals with \`@\`):
$(printf '%b' "$GEMINI_EXTRA")- Before commit: \`.skills/agentic-engineering-standard/enforcement/REVIEW.md\`
EOF

create .github/copilot-instructions.md <<EOF || true
${POINTER}
EOF

create .cursor/rules/standards.mdc <<EOF || true
---
description: Owner standards for every change
alwaysApply: true
---
${POINTER}
EOF

create .agents/hooks.json <<'EOF' || true
{
  "agentic-engineering-standard": {
    "PreToolUse": [
      {
        "matcher": "run_command|edit_file|write_file|write_to_file|replace_file_content|multi_replace_file_content",
        "hooks": [
          {
            "type": "command",
            "command": "sh -c 'if [ -f ../.skills/agentic-engineering-standard/enforcement/hooks/guard.py ]; then exec python3 ../.skills/agentic-engineering-standard/enforcement/hooks/guard.py --cli=antigravity; fi; if [ -f .skills/agentic-engineering-standard/enforcement/hooks/guard.py ]; then exec python3 .skills/agentic-engineering-standard/enforcement/hooks/guard.py --cli=antigravity; fi'",
            "timeout": 10
          }
        ]
      },
      {
        "matcher": "edit_file|write_file|write_to_file|replace_file_content|multi_replace_file_content",
        "hooks": [
          {
            "type": "command",
            "command": "sh -c 'if [ -f ../.skills/agentic-engineering-standard/enforcement/hooks/inspection-log.py ]; then exec python3 ../.skills/agentic-engineering-standard/enforcement/hooks/inspection-log.py --cli=antigravity; fi; if [ -f .skills/agentic-engineering-standard/enforcement/hooks/inspection-log.py ]; then exec python3 .skills/agentic-engineering-standard/enforcement/hooks/inspection-log.py --cli=antigravity; fi'",
            "timeout": 10
          }
        ]
      }
    ],
    "SessionStart": [
      {
        "type": "command",
        "command": "sh -c 'if [ -f ../.skills/agentic-engineering-standard/enforcement/hooks/session-check.py ]; then exec python3 ../.skills/agentic-engineering-standard/enforcement/hooks/session-check.py --cli=antigravity; fi; if [ -f .skills/agentic-engineering-standard/enforcement/hooks/session-check.py ]; then exec python3 .skills/agentic-engineering-standard/enforcement/hooks/session-check.py --cli=antigravity; fi'",
        "timeout": 10
      }
    ]
  }
}
EOF

create .claude/settings.json <<'EOF' || true
{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Bash|Edit|Write|NotebookEdit",
        "hooks": [
          {
            "type": "command",
            "command": "sh -c 'if [ -f .skills/agentic-engineering-standard/enforcement/hooks/guard.py ]; then exec python3 .skills/agentic-engineering-standard/enforcement/hooks/guard.py --cli=claude; fi'",
            "timeout": 10
          }
        ]
      },
      {
        "matcher": "Edit|Write|NotebookEdit",
        "hooks": [
          {
            "type": "command",
            "command": "sh -c 'if [ -f .skills/agentic-engineering-standard/enforcement/hooks/inspection-log.py ]; then exec python3 .skills/agentic-engineering-standard/enforcement/hooks/inspection-log.py --cli=claude; fi'",
            "timeout": 10
          }
        ]
      }
    ],
    "SessionStart": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "sh -c 'if [ -f .skills/agentic-engineering-standard/enforcement/hooks/session-check.py ]; then exec python3 .skills/agentic-engineering-standard/enforcement/hooks/session-check.py --cli=claude; fi'",
            "timeout": 10
          }
        ]
      }
    ]
  }
}
EOF

create .cursor/hooks.json <<'EOF' || true
{
  "version": 1,
  "hooks": {
    "preToolUse": [
      {
        "matcher": "Shell|Write|StrReplace|Edit|MultiEdit|Delete",
        "command": "sh -c 'if [ -f .skills/agentic-engineering-standard/enforcement/hooks/guard.py ]; then exec python3 .skills/agentic-engineering-standard/enforcement/hooks/guard.py --cli=cursor; fi'",
        "timeout": 10
      },
      {
        "matcher": "Write|StrReplace|Edit|MultiEdit",
        "command": "sh -c 'if [ -f .skills/agentic-engineering-standard/enforcement/hooks/inspection-log.py ]; then exec python3 .skills/agentic-engineering-standard/enforcement/hooks/inspection-log.py --cli=cursor; fi'",
        "timeout": 10
      }
    ],
    "beforeShellExecution": [
      {
        "command": "sh -c 'if [ -f .skills/agentic-engineering-standard/enforcement/hooks/guard.py ]; then exec python3 .skills/agentic-engineering-standard/enforcement/hooks/guard.py --cli=cursor; fi'",
        "timeout": 10
      }
    ],
    "sessionStart": [
      {
        "command": "sh -c 'if [ -f .skills/agentic-engineering-standard/enforcement/hooks/session-check.py ]; then exec python3 .skills/agentic-engineering-standard/enforcement/hooks/session-check.py --cli=cursor; fi'",
        "timeout": 10
      }
    ]
  }
}
EOF

while IFS= read -r hook_err; do
  [ -n "$hook_err" ] && MISSING+=("$hook_err")
done < <(python3 - <<'PY'
import json
from pathlib import Path

def load_json(path_str: str):
    path = Path(path_str)
    if not path.is_file():
        return None
    try:
        return json.loads(path.read_text())
    except Exception as exc:
        print(f"{path_str}: invalid JSON ({exc})")
        return None

agy = load_json(".agents/hooks.json")
if agy is not None:
    event_keys = {"PreToolUse", "PostToolUse", "SessionStart", "Stop", "PreInvocation", "PostInvocation"}
    if not isinstance(agy, dict) or not agy:
        print(".agents/hooks.json: must be a non-empty JSON object keyed by hook name")
    elif set(agy.keys()) & event_keys:
        print(".agents/hooks.json: events must sit under a named hook key, not at root")
    else:
        pre_cmds, sess_cmds, err = [], [], ""
        for name, cfg in agy.items():
            if not isinstance(cfg, dict):
                err = f"hook '{name}' must be a JSON object"
                break
            for ev in ("PreToolUse", "PostToolUse"):
                entries = cfg.get(ev, [])
                if not isinstance(entries, list) or any(not isinstance(i, dict) or "matcher" not in i or not isinstance(i.get("hooks"), list) for i in entries):
                    err = f"{name}.{ev} items require matcher and hooks array"
                    break
                if ev == "PreToolUse":
                    pre_cmds.extend(h.get("command", "") for i in entries for h in i["hooks"] if isinstance(h, dict))
            if err:
                break
            for ev in ("SessionStart", "Stop", "PreInvocation", "PostInvocation"):
                entries = cfg.get(ev, [])
                if not isinstance(entries, list) or any(not isinstance(i, dict) or "hooks" in i or not isinstance(i.get("command"), str) for i in entries):
                    err = f"{name}.{ev} requires flat handler objects without nested hooks"
                    break
                if ev == "SessionStart":
                    sess_cmds.extend(i["command"] for i in entries)
            if err:
                break
        if err:
            print(f".agents/hooks.json: {err}")
        elif not any("guard.py" in c and "--cli=antigravity" in c for c in pre_cmds):
            print(".agents/hooks.json: PreToolUse must invoke guard.py --cli=antigravity")
        elif not any("inspection-log.py" in c and "--cli=antigravity" in c for c in pre_cmds):
            print(".agents/hooks.json: PreToolUse must invoke inspection-log.py --cli=antigravity")
        elif not any("session-check.py" in c and "--cli=antigravity" in c for c in sess_cmds):
            print(".agents/hooks.json: SessionStart must invoke session-check.py --cli=antigravity")

claude = load_json(".claude/settings.json")
if claude is not None:
    hooks = claude.get("hooks") if isinstance(claude, dict) else None
    if not isinstance(hooks, dict):
        print(".claude/settings.json: missing hooks object")
    else:
        pre_cmds = [h.get("command", "") for e in hooks.get("PreToolUse", []) if isinstance(e, dict) for h in e.get("hooks", []) if isinstance(h, dict)]
        sess_cmds = [h.get("command", "") for e in hooks.get("SessionStart", []) if isinstance(e, dict) for h in e.get("hooks", []) if isinstance(h, dict)]
        if not any("guard.py" in c and "--cli=claude" in c for c in pre_cmds):
            print(".claude/settings.json: hooks.PreToolUse must invoke guard.py --cli=claude")
        elif not any("inspection-log.py" in c and "--cli=claude" in c for c in pre_cmds):
            print(".claude/settings.json: hooks.PreToolUse must invoke inspection-log.py --cli=claude")
        elif not any("session-check.py" in c and "--cli=claude" in c for c in sess_cmds):
            print(".claude/settings.json: hooks.SessionStart must invoke session-check.py --cli=claude")

cursor = load_json(".cursor/hooks.json")
if cursor is not None:
    hooks = cursor.get("hooks") if isinstance(cursor, dict) and cursor.get("version") == 1 else None
    if not isinstance(hooks, dict):
        print(".cursor/hooks.json: requires version 1 and hooks object")
    else:
        pre_cmds = [h.get("command", "") for h in hooks.get("preToolUse", []) if isinstance(h, dict)]
        shell_cmds = [h.get("command", "") for h in hooks.get("beforeShellExecution", []) if isinstance(h, dict)]
        sess_cmds = [h.get("command", "") for h in hooks.get("sessionStart", []) if isinstance(h, dict)]
        if not any("guard.py" in c and "--cli=cursor" in c for c in pre_cmds):
            print(".cursor/hooks.json: hooks.preToolUse must invoke guard.py --cli=cursor")
        elif not any("inspection-log.py" in c and "--cli=cursor" in c for c in pre_cmds):
            print(".cursor/hooks.json: hooks.preToolUse must invoke inspection-log.py --cli=cursor")
        elif not any("guard.py" in c and "--cli=cursor" in c for c in shell_cmds):
            print(".cursor/hooks.json: hooks.beforeShellExecution must invoke guard.py --cli=cursor")
        elif not any("session-check.py" in c and "--cli=cursor" in c for c in sess_cmds):
            print(".cursor/hooks.json: hooks.sessionStart must invoke session-check.py --cli=cursor")
PY
)

ensure_domain_pointer() {
  local path="$1" needle="$2" line="$3"
  [ "$MODE" = "setup" ] || return 0
  if [ -f "$path" ] && ! grep -Fq -- "$needle" "$path"; then
    if [ -s "$path" ] && [ "$(tail -c1 "$path" | wc -l)" -eq 0 ]; then
      printf '\n' >> "$path"
    fi
    printf '%s\n' "$line" >> "$path"
    CREATED+=("${path} pointer to ${needle}")
  fi
}

require_pointer() {
  local path="$1"
  local text="$2"
  if [ -f "$path" ] && ! grep -Fq -- "$text" "$path"; then
    MISSING+=("${path} is missing required instruction: ${text}")
  fi
}

require_pointer AGENTS.md "SPEC.md"
require_pointer AGENTS.md ".skills/agentic-engineering-standard/HARD-RULES.md"
require_pointer AGENTS.md ".skills/agentic-engineering-standard/enforcement/REVIEW.md"
require_pointer CLAUDE.md "@AGENTS.md"
require_pointer GEMINI.md "@AGENTS.md"
require_pointer .cursor/rules/standards.mdc "alwaysApply: true"
if [ ${#BACKEND_DIRS[@]} -gt 0 ]; then
  ensure_domain_pointer GEMINI.md ".skills/backend-engineering-standard/SKILL.md" "- Server code: \`.skills/backend-engineering-standard/SKILL.md\`"
  ensure_domain_pointer .github/copilot-instructions.md ".skills/backend-engineering-standard/SKILL.md" "Server code also follows .skills/backend-engineering-standard/SKILL.md (read matching sections before the first edit)."
  ensure_domain_pointer .cursor/rules/standards.mdc ".skills/backend-engineering-standard/SKILL.md" "Server code also follows .skills/backend-engineering-standard/SKILL.md (read matching sections before the first edit)."
fi
if [ ${#FRONTEND_DIRS[@]} -gt 0 ]; then
  ensure_domain_pointer GEMINI.md ".skills/frontend-engineering-standard/SKILL.md" "- UI code: \`.skills/frontend-engineering-standard/SKILL.md\`"
  ensure_domain_pointer .github/copilot-instructions.md ".skills/frontend-engineering-standard/SKILL.md" "UI code follows .skills/frontend-engineering-standard/SKILL.md (read matching sections before the first edit)."
  ensure_domain_pointer .cursor/rules/standards.mdc ".skills/frontend-engineering-standard/SKILL.md" "UI code follows .skills/frontend-engineering-standard/SKILL.md (read matching sections before the first edit)."
fi
for ptr_file in GEMINI.md .github/copilot-instructions.md .cursor/rules/standards.mdc; do
  for ptr_text in AGENTS.md HARD-RULES.md .skills/agentic-engineering-standard/enforcement/REVIEW.md; do
    require_pointer "$ptr_file" "$ptr_text"
  done
  [ ${#BACKEND_DIRS[@]} -gt 0 ] && require_pointer "$ptr_file" ".skills/backend-engineering-standard/SKILL.md"
  [ ${#FRONTEND_DIRS[@]} -gt 0 ] && require_pointer "$ptr_file" ".skills/frontend-engineering-standard/SKILL.md"
done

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
  if [ "$MODE" = "check" ]; then MISSING+=("scripts/checks/check-rules.py (language-independent rule check)"); else mkdir -p scripts/checks; cp "${SCRIPTS}/check-rules.py" scripts/checks/check-rules.py; chmod +x scripts/checks/check-rules.py; CREATED+=("scripts/checks/check-rules.py"); fi
elif ! cmp -s "${SCRIPTS}/check-rules.py" scripts/checks/check-rules.py; then
  OWNER+=("Optional update: scripts/checks/check-rules.py differs from the skills copy (cp ${SCRIPTS}/check-rules.py scripts/checks/ after reviewing diff)")
fi

for dir in docs/designs docs/reports; do
  if [ ! -d "$dir" ]; then
    if [ "$MODE" = "check" ]; then MISSING+=("$dir/"); else mkdir -p "$dir"; touch "$dir/.gitkeep"; CREATED+=("$dir/"); fi
  fi
done

link_into() {
  local file="$1" rel="$2" title="$3" standard="$4"
  local line="Read matching sections of \`${rel}\` (locate with \`grep -n '^##'\`) before the first edit."
  if [ -f "$file" ] && grep -qF "${standard}/SKILL.md" "$file"; then return 0; fi
  if [ "$MODE" = "check" ]; then MISSING+=("${file} pointer to ${standard}"); return 0; fi
  if [ -f "$file" ]; then
    python3 - "$file" "$line" <<'PY'
import sys
path, line = sys.argv[1], sys.argv[2]
lines = open(path, encoding="utf-8").read().splitlines(True)
at = 1 if lines and lines[0].startswith("#") else 0
block = (["\n"] if at else []) + [line + "\n"]
if at >= len(lines) or lines[at].strip():
    block.append("\n")
lines[at:at] = block
open(path, "w", encoding="utf-8").write("".join(lines))
PY
  else
    printf '# %s\n\n%s\n\nBefore the first edit of a task here, write the Primary Source Inspection Log in chat: the standard sections read and the existing file followed.\n' "$title" "$line" > "$file"
  fi
  CREATED+=("${file} pointer to ${standard}")
}

link_standard() {
  local dir="$1" standard="$2" title="$3"
  [ -d "$dir" ] || return 0
  local rel
  rel=$(python3 -c "import os,sys;print(os.path.relpath(sys.argv[1],sys.argv[2]))" "$(pwd)/.skills/${standard}/SKILL.md" "$(pwd)/${dir}")
  link_into "${dir}/CLAUDE.md" "$rel" "$title" "$standard"
  if [ "$dir" != "." ]; then
    link_into "${dir}/AGENTS.md" "$rel" "$title" "$standard"
  fi
}

for dir in ${BACKEND_DIRS[@]+"${BACKEND_DIRS[@]}"}; do
  [ -n "$dir" ] && link_standard "$dir" backend-engineering-standard "Server rules"
done
for dir in ${FRONTEND_DIRS[@]+"${FRONTEND_DIRS[@]}"}; do
  [ -n "$dir" ] && link_standard "$dir" frontend-engineering-standard "UI rules"
done
if [ "$IS_WORKSPACE" -eq 1 ]; then
  link_standard . universal-enterprise-monorepo "Repository rules"
fi

CI_FILES=(.github/workflows/*.y*ml .gitlab-ci.yml .gitlab-ci.yaml .circleci/config.yml Jenkinsfile azure-pipelines.yml bitbucket-pipelines.yml)
if any_file_exists "${CI_FILES[@]}"; then
  for ci_path in "${CI_FILES[@]}"; do
    if [ -f "$ci_path" ] && grep -qs "REPLACE_WITH_TOOLCHAIN\|Replace this step with the setup actions" "$ci_path"; then
      MISSING+=("CI still has the template Toolchain step: replace it with the project's language setup")
      break
    fi
  done
else
  MISSING+=("CI that runs the gates (templates in ${ENFORCEMENT}/ci: verify.yml for GitHub, gitlab-ci.yml, bitbucket-pipelines.yml, Jenkinsfile)")
fi
has_ci_branches() {
  gates_has_ci || gates_has_split
}
if [ ! -x scripts/gates.sh ]; then
  MISSING+=("scripts/gates.sh with 'staged' and 'ci' modes, called by both the pre-commit hook and CI (template: ${ENFORCEMENT}/templates/gates.sh)")
elif ! grep -Eq '^[[:space:]]*staged\)' scripts/gates.sh || ! has_ci_branches; then
  MISSING+=("scripts/gates.sh is missing staged or ci modes")
elif grep -Eq 'fill_in|REPLACE_WITH_TOOLCHAIN|Replace this step' scripts/gates.sh; then
  MISSING+=("scripts/gates.sh still contains an unfilled gate placeholder")
fi
if [ -x scripts/gates.sh ] && ! gate_branch staged | grep -Eq '^[[:space:]]*(gitleaks[[:space:]]+git([[:space:]]+--pre-commit)?[[:space:]]+--staged|((node|npx|pnpm|bun|npm)[[:space:]].*verify-all\.mjs|make[[:space:]]+check|nox|mage))([[:space:]]|$)'; then
  MISSING+=("scripts/gates.sh staged mode does not run gitleaks git --staged")
fi
branch_runs_rules() {
  gate_branch "$1" | grep -Eq '^[[:space:]]*(python3([[:space:]]+-[A-Za-z]+)*[[:space:]]+(\./)?scripts/checks/check-rules\.py|(\./)?scripts/checks/check-rules\.py|((node|npx|pnpm|bun|npm)[[:space:]].*verify-all\.mjs|make[[:space:]]+check|nox|mage))([[:space:]]|$)'
}
ci_branch_runs_rules() {
  if any_file_exists "${CI_FILES[@]}"; then
    if has_gate_invocation ci "${CI_FILES[@]}"; then
      gates_has_ci && branch_runs_rules ci && return 0
      return 1
    fi
    if has_gate_invocation static "${CI_FILES[@]}" && has_gate_invocation runtime "${CI_FILES[@]}"; then
      gates_has_split && { branch_runs_rules static || branch_runs_rules runtime; } && return 0
      return 1
    fi
  fi
  if gates_has_ci; then
    branch_runs_rules ci && return 0
  fi
  if gates_has_split; then
    { branch_runs_rules static || branch_runs_rules runtime; } && return 0
  fi
  return 1
}
if [ -x scripts/gates.sh ] && { ! branch_runs_rules staged || ! ci_branch_runs_rules; }; then
  MISSING+=("scripts/gates.sh does not run scripts/checks/check-rules.py")
fi
HOOK_FILES=(.husky/pre-commit lefthook.yml lefthook.yaml .pre-commit-config.yaml)
[ -x .git/hooks/pre-commit ] && HOOK_FILES+=(.git/hooks/pre-commit)
if any_file_exists "${HOOK_FILES[@]}"; then
  if ! has_gate_invocation staged "${HOOK_FILES[@]}"; then
    MISSING+=("pre-commit hook does not run scripts/gates.sh staged")
  fi
elif [ -f .git/hooks/pre-commit ]; then
  MISSING+=(".git/hooks/pre-commit is not executable")
else
  MISSING+=("pre-commit hook running ./scripts/gates.sh staged (template: ${ENFORCEMENT}/templates/pre-commit)")
fi
has_commit_msg=0
if grep -qs "commit-msg" lefthook.y*ml .pre-commit-config.yaml 2>/dev/null; then
  has_commit_msg=1
else
  for hook_file in .husky/commit-msg .git/hooks/commit-msg; do
    [ -f "$hook_file" ] || continue
    if [ "$hook_file" = ".git/hooks/commit-msg" ] && [ ! -x "$hook_file" ]; then
      continue
    fi
    if grep -Eq '^[[:space:]]*exit[[:space:]]+0([[:space:]]|$)' "$hook_file" && ! grep -Eq 'commitlint|conventional|grep|awk|sed|python3|node|exec[[:space:]]+\./' "$hook_file"; then
      MISSING+=("commit-msg hook is inert (must enforce single-line Conventional Commits)")
      has_commit_msg=1
    elif grep -Eq 'commitlint|conventional|grep|awk|sed|python3|node|exec[[:space:]]+|^\./' "$hook_file"; then
      has_commit_msg=1
    else
      MISSING+=("commit-msg hook does not enforce single-line Conventional Commits")
      has_commit_msg=1
    fi
  done
fi
if [ "$has_commit_msg" -eq 0 ]; then
  MISSING+=("commit-msg hook, single-line Conventional Commit (template: ${ENFORCEMENT}/templates/commit-msg)")
fi
if any_file_exists "${CI_FILES[@]}" && ! has_ci_gate_invocation "${CI_FILES[@]}"; then
  MISSING+=("CI does not run scripts/gates.sh ci")
fi
if any_file_exists "${CI_FILES[@]}" && ! has_secret_scan "${CI_FILES[@]}"; then
  MISSING+=("CI does not run gitleaks git")
fi
SPELL_CONFIGS=(cspell.json .cspell.json cspell.config.*)
if ! any_file_exists "${SPELL_CONFIGS[@]}"; then
  MISSING+=("jargon check: cspell with flagWords in the hook and CI (template: ${ENFORCEMENT}/templates/cspell.json; run with --report flagged)")
elif ! file_contains "flagWords" "${SPELL_CONFIGS[@]}"; then
  MISSING+=("cspell configuration is missing flagWords")
fi
has_eslint_rule() {
  local pattern="$1"
  if grep -rqs "$pattern" --include='eslint.config.*' --include='.eslintrc*' --exclude-dir=node_modules --exclude-dir=.skills --exclude-dir=dist . 2>/dev/null; then
    return 0
  fi
  if [ -d packages ] && grep -rqs "$pattern" --include='*.js' --include='*.mjs' --include='*.ts' --exclude-dir=node_modules --exclude-dir=dist packages/*eslint* 2>/dev/null; then
    return 0
  fi
  return 1
}

case ",${ECOSYSTEMS}," in *typescript*)
  has_eslint_rule "no-floating-promises" || MISSING+=("typescript: @typescript-eslint/no-floating-promises (ignoreVoid false) and no-misused-promises");;
esac
case ",${ECOSYSTEMS}," in *python*)
  any_file_exists mypy.ini .mypy.ini pyrightconfig.json || grep -qs "tool.mypy\|tool.pyright\|\[mypy" pyproject.toml setup.cfg 2>/dev/null \
    || MISSING+=("python: strict type checking (mypy --strict or pyright strict)");;
esac
case ",${ECOSYSTEMS}," in *go*)
  any_file_exists .golangci.y*ml || MISSING+=("go: golangci-lint with errcheck, depguard, forbidigo, noctx");;
esac
case ",${ECOSYSTEMS}," in *javascript*)
  has_eslint_rule "catch-or-return\|no-floating-promises" || any_file_exists biome.json biome.jsonc oxlintrc.json .oxlintrc.json \
    || MISSING+=("javascript: eslint-plugin-promise catch-or-return and no-console (or move to TypeScript for no-floating-promises)");;
esac
case ",${ECOSYSTEMS}," in *rust*)
  grep -rqs "unused_must_use\|clippy\|\[lints" --include='Cargo.toml' --include='clippy.toml' --include='config.toml' --include='*.rs' --exclude-dir=target . 2>/dev/null \
    || MISSING+=("rust: clippy with -D warnings and deny(unused_must_use)");;
esac
case ",${ECOSYSTEMS}," in *jvm*)
  grep -rqs "errorprone\|detekt\|archunit" --include='*.gradle*' --include='pom.xml' . 2>/dev/null \
    || MISSING+=("jvm: Error Prone or detekt with warnings as errors, ArchUnit for layers");;
esac
case ",${ECOSYSTEMS}," in *dotnet*)
  grep -rqs "TreatWarningsAsErrors" --include='*.csproj' --include='Directory.Build.props' . 2>/dev/null \
    || MISSING+=("dotnet: <TreatWarningsAsErrors>, <Nullable>enable</Nullable>, CS4014 as error, NetArchTest");;
esac
case ",${ECOSYSTEMS}," in *php*)
  any_file_exists phpstan.neon* psalm.xml || MISSING+=("php: PHPStan or Psalm at max level, deptrac for layers");;
esac
case ",${ECOSYSTEMS}," in *ruby*)
  any_file_exists .rubocop.yml || MISSING+=("ruby: rubocop with no disabled cops, strong_migrations, bullet for N+1");;
esac
case ",${ECOSYSTEMS}," in *dart*)
  grep -qs "strict-casts" analysis_options.yaml || MISSING+=("dart: analysis_options.yaml with strict-casts, strict-inference, unawaited_futures, avoid_print");;
esac
case ",${ECOSYSTEMS}," in *swift*)
  any_file_exists .swiftlint.yml || MISSING+=("swift: SwiftLint with warnings as errors");;
esac
if [ -f AGENTS.md ]; then
  if ! RULE_OUTPUT=$(python3 "${SCRIPTS}/check-rules.py" --skip-code . 2>&1); then
    printf '%s\n' "$RULE_OUTPUT"
    MISSING+=("project rules or memory checks failed (see check-rules.py output above)")
  fi
fi
CORE_MEMORY_FILES=(
  AGENTS.md TASK.md SPEC.md docs/README.md docs/BACKLOG.md docs/AUDIT_BACKLOG.md docs/DECISIONS.md
)
for path in "${CORE_MEMORY_FILES[@]}"; do
  if [ -e "$path" ] && git check-ignore -q "$path"; then
    LOCAL_ONLY=1
  fi
done
if [ "$LOCAL_ONLY" -eq 1 ]; then
  OWNER+=("Core guidance or memory files (AGENTS.md, SPEC.md, TASK.md, docs/) are ignored by Git; cross-device continuity is unverified until approved files are tracked")
fi
if git rev-parse --verify HEAD >/dev/null 2>&1; then
  UNTRACKED_META=()
  for path in "${CORE_MEMORY_FILES[@]}"; do
    if [ -e "$path" ] && ! git check-ignore -q "$path" && ! git ls-files --error-unmatch "$path" >/dev/null 2>&1; then
      UNTRACKED_META+=("$path")
    fi
  done
  if [ ${#UNTRACKED_META[@]} -gt 0 ]; then
    OWNER+=("Track project memory in Git: git add ${UNTRACKED_META[*]}")
  fi
fi

case "$(uname -s)" in
  Darwin) MANAGED_DIR="/Library/Application Support/ClaudeCode" ;;
  *) MANAGED_DIR="/etc/claude-code" ;;
esac
if ! sed "s#/etc/claude-code#${MANAGED_DIR}#g" "${ENFORCEMENT}/managed-settings.json" | cmp -s - "${MANAGED_DIR}/managed-settings.json" 2>/dev/null \
  || ! cmp -s "${ENFORCEMENT}/hooks/guard.py" "${MANAGED_DIR}/hooks/guard.py" 2>/dev/null \
  || ! cmp -s "${ENFORCEMENT}/hooks/session-check.py" "${MANAGED_DIR}/hooks/session-check.py" 2>/dev/null \
  || ! cmp -s "${ENFORCEMENT}/hooks/inspection-log.py" "${MANAGED_DIR}/hooks/inspection-log.py" 2>/dev/null; then
  OWNER+=("Install or update the managed layer (machine-wide): run ${SCRIPTS}/install-machine.sh and the sudo lines it prints for ${MANAGED_DIR}")
fi
if [ ! -e "$HOME/.claude/agents/standards-reviewer.md" ]; then
  OWNER+=("Link the reviewer agent: run ${SCRIPTS}/install-machine.sh")
fi
HAS_UNPUSHED=0
if [ ${#CREATED[@]} -gt 0 ] || [ -n "$(git status --porcelain 2>/dev/null)" ]; then
  HAS_UNPUSHED=1
elif [ "$(git rev-list --count '@{u}..HEAD' 2>/dev/null || echo 0)" -gt 0 ]; then
  HAS_UNPUSHED=1
fi
if [ "$MODE" = "setup" ] && { git remote get-url origin >/dev/null 2>&1 || [ -n "$(git remote 2>/dev/null)" ]; }; then
  OWNER+=("On the remote: protect the default branch, require the CI check, require your review for .github/ changes")
fi
if [ "$HAS_UNPUSHED" -eq 1 ]; then
  OWNER+=("Push yourself after reading the diff: ! git push")
fi

echo "Project setup report ($(pwd), mode: ${MODE})"
echo "Detected: ${ECOSYSTEMS}; server parts: ${BACKEND_DIRS[*]:-none}; UI parts: ${FRONTEND_DIRS[*]:-none}"
echo
echo "Created (${#CREATED[@]}):"
for item in "${CREATED[@]}"; do echo "  + ${item}"; done
echo
echo "Still missing (${#MISSING[@]}):"
for item in "${MISSING[@]}"; do echo "  - ${item}"; done
echo
echo "Owner actions (${#OWNER[@]}):"
for item in "${OWNER[@]}"; do echo "  ! ${item}"; done
if [ "$MODE" = "check" ]; then
  if [ ${#MISSING[@]} -eq 0 ]; then
    if [ "$LOCAL_ONLY" -eq 1 ]; then
      echo "Setup check passed locally; cross-device continuity unverified"
    else
      echo "Setup check passed"
    fi
  else
    echo "Setup check failed"
    exit 1
  fi
fi
