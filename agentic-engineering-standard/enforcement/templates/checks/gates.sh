#!/usr/bin/env bash
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

fill_in() {
  echo "scripts/gates.sh: $1 has no commands yet. Run /project-setup, or put this project's lint, type and test commands in $1() and remove its fill_in line" >&2
  exit 1
}

run_bounded() {
  local label="$1"
  shift
  local log_file="${TMPDIR:-/tmp}/gates-last.log"
  local rc=0
  "$@" >"$log_file" 2>&1 || rc=$?
  if [ "$rc" -ne 0 ]; then
    echo "gate failed (${label}, exit ${rc}):" >&2
    head -n 80 "$log_file" >&2
    local total
    total=$(wc -l < "$log_file")
    if [ "$total" -gt 80 ]; then
      echo "... (${total} lines total; full log in ${log_file})" >&2
    fi
    return "$rc"
  fi
}

run_cspell() {
  if [ -f cspell.json ] || [ -f .cspell.json ] || ls cspell.config.* >/dev/null 2>&1; then
    if command -v cspell >/dev/null 2>&1; then
      run_bounded cspell cspell --no-progress --report flagged "$@"
    elif command -v npx >/dev/null 2>&1; then
      run_bounded cspell npx --no -- cspell --no-progress --report flagged "$@"
    else
      echo "cspell is required for jargon checks (GATES.md)" >&2
      exit 1
    fi
  fi
}

run_semgrep() {
  if [ -f scripts/checks/semgrep.yml ]; then
    if command -v semgrep >/dev/null 2>&1; then
      run_bounded semgrep semgrep --config scripts/checks/semgrep.yml --error "$@"
      local module_files=()
      while IFS= read -r file; do
        [ -n "$file" ] && module_files+=("$file")
      done < <(git ls-files --cached --others --exclude-standard -- "$@" | grep -E '\.[cm]ts$' || true)
      if [ ${#module_files[@]} -gt 0 ]; then
        run_bounded semgrep semgrep --config scripts/checks/semgrep.yml --error --scan-unknown-extensions "${module_files[@]}"
      fi
    elif [ "${CI:-}" = "true" ] && [ "${ALLOW_MISSING_SEMGREP:-0}" != "1" ]; then
      echo "semgrep is required in CI when scripts/checks/semgrep.yml exists" >&2
      exit 1
    else
      echo "semgrep not found; skipping scripts/checks/semgrep.yml AST scan locally" >&2
    fi
  fi
}

run_semgrep_examples() {
  case " ${*:-scripts/checks/semgrep} " in *" scripts/checks/semgrep"*) ;; *) return 0 ;; esac
  if [ -f scripts/checks/semgrep-examples/main.go ] && command -v semgrep >/dev/null 2>&1; then
    run_bounded "semgrep examples" go run -C scripts/checks/semgrep-examples . ../../..
  fi
}

fast_gates() {
  fill_in fast_gates
}

all_gates() {
  fill_in all_gates
}

case "${1:-staged}" in
  staged)
    command -v gitleaks >/dev/null || { echo "gitleaks is not installed; install it to commit" >&2; exit 1; }
    run_bounded gitleaks gitleaks git --staged --redact --no-banner .
    go run -C scripts/checks/rules . --staged --require-tests ../../..
    STAGED_FILES=()
    while IFS= read -r file; do
      [ -n "$file" ] && STAGED_FILES+=("$file")
    done < <(git diff --cached --name-only --diff-filter=ACMR)
    if [ ${#STAGED_FILES[@]} -gt 0 ]; then
      run_cspell --dot --no-must-find-files "${STAGED_FILES[@]}"
      run_semgrep "${STAGED_FILES[@]}"
      run_semgrep_examples "${STAGED_FILES[@]}"
    fi
    fast_gates
    ;;
  ci)
    go run -C scripts/checks/rules . ../../..
    run_cspell .
    run_semgrep .
    run_semgrep_examples
    all_gates
    ;;
  *)
    echo "usage: scripts/gates.sh staged|ci" >&2
    exit 2
    ;;
esac
