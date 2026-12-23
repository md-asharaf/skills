#!/usr/bin/env bash
set -euo pipefail

SKILLS_SOURCE="${SKILLS_SOURCE:-$(cd "$(dirname "$0")/../.." && pwd)}"
export SKILLS_SOURCE
command -v git >/dev/null || { echo "git is required. Install it and run again." >&2; exit 1; }
if [ ! -d "$SKILLS_SOURCE/.git" ]; then
  [ -n "${SKILLS_REMOTE:-}" ] || { echo "Skills repository not found at $SKILLS_SOURCE. Set SKILLS_REMOTE=<url> or run install-machine.sh from your clone." >&2; exit 1; }
  mkdir -p "$(dirname "$SKILLS_SOURCE")"
  git clone "$SKILLS_REMOTE" "$SKILLS_SOURCE"
fi
exec "$SKILLS_SOURCE/agentic-engineering-standard/scripts/agent-standards" machine "$@"
