#!/usr/bin/env bash
set -euo pipefail

unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_COMMON_DIR GIT_PREFIX
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BASE="$ROOT/agentic-engineering-standard"

run_test() {
  local output rc=0
  output=$(python3 "$1" 2>&1) || rc=$?
  printf '%s: %s\n' "${1##*/}" "$output"
  return "$rc"
}
export -f run_test
TESTS=("$BASE"/enforcement/hooks/*_test.py "$BASE"/scripts/*_test.py "$BASE"/evals/*_test.py)
if [ "${1:-}" = "--changed" ]; then
  SELECTED=()
  UNMATCHED=0
  while IFS= read -r name; do
    [ -n "$name" ] || continue
    matched=0
    for test_file in "${TESTS[@]}"; do
      if [ "$name" = "${test_file##*/}" ] || grep -qF -- "$name" "$test_file" || { [ "$name" = "hook_utils.py" ] && [[ "$test_file" == */hooks/* ]]; }; then
        SELECTED+=("$test_file")
        matched=1
      fi
    done
    [ "$matched" -eq 1 ] || UNMATCHED=1
  done < <( (git -C "$ROOT" diff --name-only HEAD; git -C "$ROOT" ls-files --others --exclude-standard) | grep -v '\.md$' | sed 's#.*/##' | sort -u)
  if [ "$UNMATCHED" -eq 1 ]; then
    echo "a changed file is named by no test, so every test runs"
  elif [ ${#SELECTED[@]} -eq 0 ]; then
    TESTS=()
    echo "no changed file needs a test; the commit hook and CI run them all"
  else
    TESTS=()
    while IFS= read -r test_file; do TESTS+=("$test_file"); done < <(printf '%s\n' "${SELECTED[@]}" | sort -u)
    echo "running the ${#TESTS[@]} test file(s) that name a changed file; the commit hook and CI run them all"
  fi
fi
jobs=$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 2)
[ "$jobs" -le 8 ] || jobs=8
[ ${#TESTS[@]} -eq 0 ] || printf '%s\0' "${TESTS[@]}" | xargs -0 -n 1 -P "$jobs" bash -c 'run_test "$1"' _
python3 "$BASE/scripts/check-rules.py" --include-untracked "$ROOT"
for script in "$BASE"/enforcement/templates/gates.sh "$BASE"/enforcement/templates/pre-commit "$BASE"/enforcement/templates/commit-msg "$BASE"/enforcement/templates/pre-commit-secrets; do
  bash -n "$script"
done
for file in "$BASE"/enforcement/templates/*.json; do python3 -m json.tool "$file" >/dev/null; done
for agent in "$BASE"/agents/*.md; do
  head -1 "$agent" | grep -qx -- "---" && grep -q "^name: " "$agent" && grep -q "^description: " "$agent" && grep -q "^tools: " "$agent" || {
    echo "agent frontmatter missing: $agent"
    exit 1
  }
done
for script in "$BASE"/scripts/*.sh; do bash -n "$script"; done
for script in "$BASE"/scripts/*.py "$BASE"/enforcement/hooks/*.py "$BASE"/evals/*.py; do python3 -m py_compile "$script"; done
python3 -m json.tool "$BASE/enforcement/managed-settings.json" >/dev/null
python3 -c "from pathlib import Path; text = Path('$BASE/enforcement/templates/semgrep.yml').read_text(); assert text.startswith('rules:\n') and 'id:' in text"
for skill in "$ROOT"/*/SKILL.md; do
  head -1 "$skill" | grep -qx -- '---' || { echo "missing frontmatter: $skill"; exit 1; }
  grep -q '^name: ' "$skill" && grep -q '^description: ' "$skill" || { echo "name or description missing: $skill"; exit 1; }
done
echo "skills checks passed"
