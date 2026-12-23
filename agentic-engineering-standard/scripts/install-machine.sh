#!/usr/bin/env bash
set -euo pipefail

DEFAULT_SOURCE="$(cd "$(dirname "$0")/../.." && pwd)"
SKILLS_SOURCE="${SKILLS_SOURCE:-$DEFAULT_SOURCE}"
SKILLS_REMOTE="${SKILLS_REMOTE:-}"
ENFORCEMENT="${SKILLS_SOURCE}/agentic-engineering-standard/enforcement"
AUDIT_PY="${SKILLS_SOURCE}/agentic-engineering-standard/scripts/audit-project.py"
FORCED_CLIS=()
while [ $# -gt 0 ]; do
  case "$1" in
    --cli)
      [ $# -ge 2 ] || { echo "missing value for --cli" >&2; exit 2; }
      FORCED_CLIS+=("$2")
      shift
      ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
  shift
done
DONE=()
TODO=()

command -v python3 >/dev/null || { echo "python3 is required (the hooks are Python). Install it and run again."; exit 1; }
command -v git >/dev/null || { echo "git is required. Install it and run again."; exit 1; }

if [ ! -d "$SKILLS_SOURCE/.git" ]; then
  if [ -n "$SKILLS_REMOTE" ]; then
    mkdir -p "$(dirname "$SKILLS_SOURCE")"
    git clone "$SKILLS_REMOTE" "$SKILLS_SOURCE"
    DONE+=("cloned the skills repository to $SKILLS_SOURCE")
  else
    echo "Skills repository not found at $SKILLS_SOURCE. Set SKILLS_REMOTE=<url> or run install-machine.sh from your clone." >&2
    exit 1
  fi
fi

resolve_path() {
  python3 -c "import os,sys;print(os.path.realpath(sys.argv[1]))" "$1"
}

RESOLVE_ARGS=(resolve-clis --root "$SKILLS_SOURCE")
for cli_spec in ${FORCED_CLIS[@]+"${FORCED_CLIS[@]}"}; do RESOLVE_ARGS+=(--cli "$cli_spec"); done
CLIS_CSV=$(python3 "$AUDIT_PY" "${RESOLVE_ARGS[@]}")
has_cli() { case ",$CLIS_CSV," in *",$1,"*) return 0 ;; *) return 1 ;; esac; }

CLIS_CFG="$HOME/.config/agentic-standards/clis"
CLIS_TEXT=$(printf '%s\n' "${CLIS_CSV//,/$'\n'}")
if [ ${#FORCED_CLIS[@]} -gt 0 ] || [ ! -f "$CLIS_CFG" ]; then
  mkdir -p "$(dirname "$CLIS_CFG")"
  if [ ! -f "$CLIS_CFG" ] || [ "$(cat "$CLIS_CFG")" != "$CLIS_TEXT" ]; then
    printf '%s\n' "$CLIS_TEXT" > "$CLIS_CFG"
    DONE+=("saved active CLIs (${CLIS_CSV}) to $CLIS_CFG")
  fi
fi

SKILL_TARGETS=("$HOME/.agents/skills")
has_cli claude && SKILL_TARGETS+=("$HOME/.claude/skills")
has_cli antigravity && SKILL_TARGETS+=("$HOME/.gemini/config/skills")
has_cli codex && SKILL_TARGETS+=("$HOME/.codex/skills")
has_cli cursor && SKILL_TARGETS+=("$HOME/.cursor/skills")

for target in "${SKILL_TARGETS[@]}"; do
  mkdir -p "$target"
  for existing in "$target"/*; do
    [ -L "$existing" ] && [ ! -e "$existing" ] && rm "$existing"
  done
  for skill in "$SKILLS_SOURCE"/*/SKILL.md; do
    [ -f "$skill" ] || continue
    name=$(basename "$(dirname "$skill")")
    if [ "$(resolve_path "$target/$name")" != "$(resolve_path "$(dirname "$skill")")" ]; then
      ln -sfn "$(dirname "$skill")" "$target/$name"
      DONE+=("linked $name into $target")
    fi
  done
done

AGENT_TARGETS=("$HOME/.agents/agents")
has_cli claude && AGENT_TARGETS+=("$HOME/.claude/agents")
for agent_dir in "${AGENT_TARGETS[@]}"; do
  mkdir -p "$agent_dir"
  for existing in "$agent_dir"/*; do
    [ -L "$existing" ] && [ ! -e "$existing" ] && rm "$existing"
  done
  for agent in "$SKILLS_SOURCE"/agentic-engineering-standard/agents/*.md; do
    [ -f "$agent" ] || continue
    link="$agent_dir/$(basename "$agent")"
    if [ "$(resolve_path "$link")" != "$(resolve_path "$agent")" ]; then
      ln -sfn "$agent" "$link"
      DONE+=("linked the $(basename "$agent" .md) agent into $agent_dir")
    fi
  done
done

SWITCH_LINK="$HOME/.local/bin/claude-guard"
if [ "$(resolve_path "$SWITCH_LINK")" != "$(resolve_path "$SKILLS_SOURCE/agentic-engineering-standard/scripts/claude-guard.sh")" ]; then
  mkdir -p "$(dirname "$SWITCH_LINK")"
  ln -sfn "$SKILLS_SOURCE/agentic-engineering-standard/scripts/claude-guard.sh" "$SWITCH_LINK"
  DONE+=("linked the claude-guard switch into $(dirname "$SWITCH_LINK")")
fi

CHECK_COMMAND="exec \"$SKILLS_SOURCE/agentic-engineering-standard/scripts/check-skills.sh\""
OLD_COMMIT_HOOK=$(printf '#!/usr/bin/env bash\n%s' "$CHECK_COMMAND")
COMMIT_HOOK=$(cat <<'HOOK'
#!/usr/bin/env bash
set -euo pipefail
gate=agentic-engineering-standard/scripts/review-gate.py
git cat-file -e "HEAD:$gate" 2>/dev/null || { echo "review-gate: this branch has no committed $gate; rebase it onto the default branch first" >&2; exit 1; }
git show "HEAD:$gate" | python3 -I - check
HOOK
)
COMMIT_HOOK="$COMMIT_HOOK"$'\n'"$CHECK_COMMAND"
MERGE_HOOK=$(printf '#!/usr/bin/env bash\nexec "%s/.git/hooks/pre-commit"' "$SKILLS_SOURCE")

install_gate_hook() {
  local path="$SKILLS_SOURCE/.git/hooks/$1" wanted="$2" replaceable="$3" current=""
  [ ! -e "$path" ] || current=$(cat "$path")
  if [ "$current" = "$wanted" ]; then
    [ -x "$path" ] || { chmod +x "$path"; DONE+=("made the skills repository $1 check executable again"); }
    return 0
  fi
  if [ -n "$current" ] && [ "$current" != "$replaceable" ]; then
    TODO+=("$path differs from the generated hook and was kept. Unless it already does, make it run these lines before any \`exec\`:" "$wanted")
    return 0
  fi
  printf '%s\n' "$wanted" > "$path"
  chmod +x "$path"
  DONE+=("installed the skills repository $1 check with the review gate")
}
install_gate_hook pre-commit "$COMMIT_HOOK" "$OLD_COMMIT_HOOK"
install_gate_hook pre-merge-commit "$MERGE_HOOK" ""
MESSAGE_HOOK="$SKILLS_SOURCE/.git/hooks/commit-msg"
if [ ! -e "$MESSAGE_HOOK" ]; then
  printf '#!/usr/bin/env bash\nexec bash "%s/templates/commit-msg" "$1"\n' "$ENFORCEMENT" > "$MESSAGE_HOOK"
  chmod +x "$MESSAGE_HOOK"
  DONE+=("installed the skills repository commit-msg check")
fi

if has_cli claude; then
GLOBAL="$HOME/.claude/CLAUDE.md"
IMPORT="@${SKILLS_SOURCE}/agentic-engineering-standard/HARD-RULES.md"
HOME_IMPORT="${IMPORT/#"@$HOME/"/"@~/"}"
if ! grep -qF -e "$IMPORT" -e "$HOME_IMPORT" "$GLOBAL" 2>/dev/null; then
  mkdir -p "$(dirname "$GLOBAL")"
  printf '\n# Global rules (every project on this machine)\n\nAlways loaded: the hard rules below. Area standards load through each project'"'"'s concise directory pointers (run /project-setup in a project). Enforcement: %s/README.md.\n%s\n' "$ENFORCEMENT" "$IMPORT" >> "$GLOBAL"
  DONE+=("added the hard-rules import to $GLOBAL")
fi

case "$(uname -s)" in
  Darwin) MANAGED_DIR="/Library/Application Support/ClaudeCode" ;;
  *) MANAGED_DIR="/etc/claude-code" ;;
esac
MANAGED_CURRENT=0
if sed "s#/etc/claude-code#$MANAGED_DIR#g" "$ENFORCEMENT/managed-settings.json" | cmp -s - "$MANAGED_DIR/managed-settings.json" 2>/dev/null \
  && cmp -s "$ENFORCEMENT/hooks/hook_utils.py" "$MANAGED_DIR/hooks/hook_utils.py" 2>/dev/null \
  && cmp -s "$ENFORCEMENT/hooks/guard.py" "$MANAGED_DIR/hooks/guard.py" 2>/dev/null \
  && cmp -s "$ENFORCEMENT/hooks/session-check.py" "$MANAGED_DIR/hooks/session-check.py" 2>/dev/null \
  && cmp -s "$ENFORCEMENT/hooks/inspection-log.py" "$MANAGED_DIR/hooks/inspection-log.py" 2>/dev/null \
  && cmp -s "$ENFORCEMENT/hooks/post-edit-check.py" "$MANAGED_DIR/hooks/post-edit-check.py" 2>/dev/null \
  && cmp -s "$ENFORCEMENT/hooks/stop-check.py" "$MANAGED_DIR/hooks/stop-check.py" 2>/dev/null \
  && cmp -s "$ENFORCEMENT/hooks/context-budget.py" "$MANAGED_DIR/hooks/context-budget.py" 2>/dev/null; then
  MANAGED_CURRENT=1
fi

SETTINGS_OUTPUT=$(python3 - "$HOME/.claude/settings.json" "$ENFORCEMENT" "$MANAGED_CURRENT" <<'PY'
import json, re, sys
from pathlib import Path
path, enforcement, managed_active = Path(sys.argv[1]), Path(sys.argv[2]), sys.argv[3] == "1"
managed = json.loads((enforcement / "managed-settings.json").read_text(encoding="utf-8"))
data = json.loads(path.read_text(encoding="utf-8")) if path.is_file() else {}
before = json.dumps(data, sort_keys=True)
perms = data.setdefault("permissions", {})
perms["deny"] = sorted(set(perms.get("deny", [])) | set(managed["permissions"]["deny"]))
perms["ask"] = sorted(set(perms.get("ask", [])) | set(managed["permissions"]["ask"]))
hooks = data.setdefault("hooks", {})
hook_cmds = {
    str(enforcement / "hooks/guard.py"),
    str(enforcement / "hooks/inspection-log.py"),
    str(enforcement / "hooks/session-check.py"),
    str(enforcement / "hooks/post-edit-check.py"),
    str(enforcement / "hooks/stop-check.py"),
}
if managed_active:
    for event in ("PreToolUse", "PostToolUse", "Stop", "SessionStart"):
        entries = hooks.get(event, [])
        if isinstance(entries, list):
            kept = [
                e for e in entries
                if not any(h.get("command") in hook_cmds for h in e.get("hooks", []) if isinstance(h, dict))
            ]
            if kept:
                hooks[event] = kept
            else:
                hooks.pop(event, None)
else:
    def ensure(event, entry):
        present = hooks.setdefault(event, [])
        commands = {h.get("command") for e in present for h in e.get("hooks", [])}
        if entry["hooks"][0]["command"] not in commands:
            present.append(entry)
    ensure("PreToolUse", {"matcher": "Bash|Edit|Write|NotebookEdit", "hooks": [{"type": "command", "command": str(enforcement / "hooks/guard.py"), "timeout": 10}]})
    ensure("PreToolUse", {"matcher": "Bash|Edit|Write|NotebookEdit", "hooks": [{"type": "command", "command": str(enforcement / "hooks/inspection-log.py"), "timeout": 10}]})
    ensure("PostToolUse", {"matcher": "Edit|Write|NotebookEdit", "hooks": [{"type": "command", "command": str(enforcement / "hooks/post-edit-check.py"), "timeout": 10}]})
    ensure("Stop", {"hooks": [{"type": "command", "command": str(enforcement / "hooks/stop-check.py"), "timeout": 10}]})
    ensure("SessionStart", {"hooks": [{"type": "command", "command": str(enforcement / "hooks/session-check.py"), "timeout": 10}]})
risky = re.compile(r"\bpush\b|filter-branch|filter-repo|git rebase|git reset|--no-verify|(npm|pnpm|yarn) (install|add) \*")
flagged = [rule for rule in perms.get("allow", []) if risky.search(rule)]
if json.dumps(data, sort_keys=True) != before:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(data, indent=2) + "\n", encoding="utf-8")
    print("CHANGED")
for rule in flagged:
    print(f"REVIEW allow rule that weakens the guard: {rule}")
PY
)
if grep -q "^CHANGED$" <<<"$SETTINGS_OUTPUT"; then DONE+=("updated ~/.claude/settings.json"); fi
while IFS= read -r line; do
  [[ "$line" == REVIEW* ]] && TODO+=("$line")
done <<<"$SETTINGS_OUTPUT"

if [ "$MANAGED_CURRENT" -eq 0 ]; then
  TODO+=("Install the root-owned managed layer (the agent cannot change it):")
  TODO+=("  sudo install -d -m 755 \"$MANAGED_DIR/hooks\"")
  TODO+=("  sudo install -m 755 \"$ENFORCEMENT/hooks/hook_utils.py\" \"$ENFORCEMENT/hooks/guard.py\" \"$ENFORCEMENT/hooks/session-check.py\" \"$ENFORCEMENT/hooks/inspection-log.py\" \"$ENFORCEMENT/hooks/post-edit-check.py\" \"$ENFORCEMENT/hooks/stop-check.py\" \"$ENFORCEMENT/hooks/context-budget.py\" \"$MANAGED_DIR/hooks/\"")
  TODO+=("  sed \"s#/etc/claude-code#$MANAGED_DIR#g\" \"$ENFORCEMENT/managed-settings.json\" | sudo tee \"$MANAGED_DIR/managed-settings.json\" >/dev/null")
fi
fi

if has_cli antigravity; then
  AGY_CHANGED=$(python3 - "$HOME/.gemini/antigravity-cli/settings.json" <<'PY'
import json, sys
from pathlib import Path
path = Path(sys.argv[1])
data = json.loads(path.read_text(encoding="utf-8")) if path.is_file() else {}
before = json.dumps(data, sort_keys=True)
perms = data.setdefault("permissions", {})
required_deny = [
    "command(git push*)",
    "command(*--no-verify*)",
    "command(*git commit -n*)",
    "command(*HUSKY=0*)",
    "command(*git filter-branch*)",
    "command(*git filter-repo*)",
    "command(*drizzle-kit migrate*)",
    "command(*drizzle-kit push*)",
]
perms["deny"] = sorted(set(perms.get("deny", [])) | set(required_deny))
if json.dumps(data, sort_keys=True) != before:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(data, indent=2) + "\n", encoding="utf-8")
    print("CHANGED")
PY
)
  if [ "$AGY_CHANGED" = "CHANGED" ]; then DONE+=("updated ~/.gemini/antigravity-cli/settings.json deny rules"); fi
fi

echo "Machine setup (clis: ${CLIS_CSV})"
for item in "${DONE[@]}"; do echo "  + $item"; done
[ ${#DONE[@]} -eq 0 ] && echo "  (already up to date)"
if [ ${#TODO[@]} -gt 0 ]; then
  echo
  for item in "${TODO[@]}"; do echo "$item"; done
fi
echo
echo "Then in any project, start Claude Code, Antigravity (agy), Codex, or Cursor and run /project-setup"
