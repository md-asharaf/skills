#!/usr/bin/env bash
set -euo pipefail

case "$(uname -s)" in
  Darwin) FLAG="/Library/Application Support/ClaudeCode/guard.off" ;;
  *) FLAG="/etc/claude-code/guard.off" ;;
esac
SELF=$(python3 -c "import os,sys;print(os.path.dirname(os.path.realpath(sys.argv[1])))" "$0")
case "${1:-status}" in
  on) sudo rm -f "$FLAG" ;;
  off) sudo mkdir -p "$(dirname "$FLAG")" && sudo touch "$FLAG" ;;
  status) ;;
  test) shift; exec python3 "$SELF/protection-check.py" "$@" ;;
  projects) shift; exec python3 "$SELF/projects-overview.py" "$@" ;;
  report) exec python3 "$SELF/guard-report.py" ;;
  *) echo "usage: claude-guard on|off|status|test|report|projects" >&2; exit 2 ;;
esac
if [ -f "$FLAG" ]; then echo "guard.py is OFF in every project"; else echo "guard.py is ON in every project"; fi
