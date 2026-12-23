#!/usr/bin/env bash
set -euo pipefail

case "$(uname -s)" in
  Darwin) FLAG="/Library/Application Support/ClaudeCode/guard.off" ;;
  *) FLAG="/etc/claude-code/guard.off" ;;
esac
case "${1:-status}" in
  on) sudo rm -f "$FLAG" ;;
  off) sudo mkdir -p "$(dirname "$FLAG")" && sudo touch "$FLAG" ;;
  status) ;;
  *) echo "usage: claude-guard on|off|status" >&2; exit 2 ;;
esac
if [ -f "$FLAG" ]; then echo "guard.py is OFF in every project"; else echo "guard.py is ON in every project"; fi
