#!/usr/bin/env bash
set -euo pipefail

case "$(uname -s)" in
  Darwin) FLAG="/Library/Application Support/ClaudeCode/guard.off" ;;
  *) FLAG="/etc/claude-code/guard.off" ;;
esac
PROGRAM="$(dirname "$(readlink -f "$0")")/agent-standards"
case "${1:-status}" in
  on) sudo rm -f "$FLAG" ;;
  off) sudo mkdir -p "$(dirname "$FLAG")" && sudo touch "$FLAG" ;;
  status) ;;
  test) shift; exec "$PROGRAM" protection "$@" ;;
  projects) shift; exec "$PROGRAM" projects "$@" ;;
  report) exec "$PROGRAM" guard-report ;;
  *) echo "usage: claude-guard on|off|status|test|report|projects" >&2; exit 2 ;;
esac
if [ -f "$FLAG" ]; then echo "The guard is OFF in every project"; else echo "The guard is ON in every project"; fi
