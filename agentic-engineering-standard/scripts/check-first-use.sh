#!/usr/bin/env bash
set -euo pipefail

unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_COMMON_DIR GIT_PREFIX
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
for tool in git go gitleaks cspell semgrep; do
  command -v "$tool" >/dev/null || { echo "$tool is required for this check" >&2; exit 1; }
done
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
GOCACHE=$(go env GOCACHE)
GOMODCACHE=$(go env GOMODCACHE)
export GOCACHE GOMODCACHE HOME="$WORK/home" AGENT_MANAGED_DIR="$WORK/managed" GIT_CONFIG_GLOBAL="$WORK/gitconfig"
unset SKILLS_SOURCE XDG_CACHE_HOME
RULES="$WORK/rules"
SCRIPTS="$RULES/agentic-engineering-standard/scripts"

fail() {
  echo "first use: $1" >&2
  [ ! -f "$WORK/log" ] || tail -n 40 "$WORK/log" >&2
  exit 1
}

must() {
  local step="$1"
  shift
  "$@" >"$WORK/log" 2>&1 || fail "$step failed"
}

mkdir -p "$HOME" "$RULES" "$WORK/app"
git config --global user.name "New User"
git config --global user.email "new.user@example.com"
(cd "$ROOT" && git ls-files -z -co --exclude-standard | while IFS= read -r -d '' file; do [ ! -e "$file" ] || printf '%s\0' "$file"; done | tar --null -T - -cf -) | tar -xf - -C "$RULES"
git init -q "$RULES"

must "install" "$SCRIPTS/install-machine.sh" --cli claude
[ -e "$HOME/.claude/skills/quality-loop/SKILL.md" ] || fail "the skills are not linked"

cd "$WORK/app"
git init -q -b main
echo '{"name":"app","private":true,"dependencies":{"express":"5"}}' > package.json
must "project setup" "$SCRIPTS/setup-project.sh" --level full .
git add -A
if git commit -q -m "feat: start the app" >"$WORK/log" 2>&1; then fail "a commit passed before the project named its checks"; fi
grep -q "Run /project-setup" "$WORK/log" || fail "the first refusal does not say what to do"
sed -i.bak -E 's/^  fill_in (fast|all)_gates$/  true/' scripts/gates.sh
rm scripts/gates.sh.bak
git add -A
must "the first commit" git commit -q -m "feat: start the app"
must "the CI command" env CI=true ./scripts/gates.sh ci

echo 'Every tenant has one shop.' > notes.md
git add -A
if git commit -q -m "docs: add notes" >"$WORK/log" 2>&1; then fail "a banned word was committed"; fi
grep -q "Forbidden word (tenant)" "$WORK/log" || fail "the commit was refused for another reason than the banned word"

sed -i.bak "s/(Service|Repository)/(Nothing)/" scripts/checks/semgrep.yml
rm scripts/checks/semgrep.yml.bak
git rm -qf notes.md
git add -A
if git commit -q -m "chore: change a rule" >"$WORK/log" 2>&1; then fail "a semgrep rule that catches nothing was committed"; fi
grep -q "ts-no-new-collaborator does not catch its bad example" "$WORK/log" || fail "the commit was refused for another reason than the rule without effect"

must "removal" "$SCRIPTS/install-machine.sh" --remove
[ -z "$(find "$HOME" -lname "$RULES/*" -print)" ] || fail "links are left after the removal"
if grep -q "HARD-RULES.md" "$HOME/.claude/CLAUDE.md"; then fail "the hard rules are still imported after the removal"; fi
echo "first use passed"
