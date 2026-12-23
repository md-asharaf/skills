#!/usr/bin/env bash
set -euo pipefail

SCRIPTS="$(cd "$(dirname "$0")" && pwd)"
ENFORCEMENT="$SCRIPTS/../enforcement"
case "$(uname -s)" in
  Darwin) SYSTEM_DIR="/Library/Application Support/ClaudeCode" ;;
  *) SYSTEM_DIR="/etc/claude-code" ;;
esac
TARGET="${AGENT_MANAGED_DIR:-$SYSTEM_DIR}"
PREVIOUS="$TARGET.previous"
NEXT="$TARGET.next"
DISCARD="$TARGET.discard"
STAGE=$(mktemp -d)
trap 'rm -rf "$STAGE"' EXIT

is_complete() {
  [ -f "$1/managed-settings.json" ] && { [ -f "$1/bin/agent-standards" ] || [ -f "$1/hooks/guard.py" ]; }
}

restore_saved() {
  if [ -d "$DISCARD" ] && [ ! -d "$PREVIOUS" ] && is_complete "$DISCARD"; then sudo mv "$DISCARD" "$PREVIOUS"; fi
}

stop_unchanged() {
  restore_saved
  echo "The change could not be made; the earlier files are still in $TARGET" >&2
  exit 1
}

prepare_next() {
  sudo rm -rf "$NEXT" "$DISCARD"
  if [ -d "$TARGET" ]; then sudo cp -a "$TARGET" "$NEXT"; else sudo install -d -m 755 "$NEXT"; fi
}

fill_next() {
  local folder
  prepare_next
  if [ -d "$TARGET/bin" ]; then sudo rm -rf "$NEXT/hooks"; fi
  for folder in bin hooks; do
    [ -d "$1/$folder" ] || continue
    sudo rm -rf "$NEXT/$folder"
    sudo install -d -m 755 "$NEXT/$folder"
    sudo install -m 755 "$1/$folder"/* "$NEXT/$folder/"
  done
  sudo install -m 644 "$1/managed-settings.json" "$NEXT/managed-settings.json"
}

swap_in_next() {
  local kept="$DISCARD"
  if is_complete "$TARGET"; then
    kept="$PREVIOUS"
    if [ -d "$PREVIOUS" ]; then sudo mv "$PREVIOUS" "$DISCARD"; fi
  fi
  if [ -d "$TARGET" ]; then sudo mv "$TARGET" "$kept" || stop_unchanged; fi
  if ! sudo mv "$NEXT" "$TARGET"; then
    if [ -d "$kept" ]; then sudo mv "$kept" "$TARGET"; fi
    stop_unchanged
  fi
  sudo rm -rf "$DISCARD"
}

build_new() {
  local built
  command -v go >/dev/null || { echo "Go is required (https://go.dev/dl). Install it and run again." >&2; exit 1; }
  built=$(cd "$SCRIPTS/../tools" && go run ./cmd/agent-standards fingerprint .)
  (cd "$SCRIPTS/../tools" && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X agent-standards/internal/source.Built=$built" -o "$STAGE/bin/agent-standards" ./cmd/agent-standards)
  AGENT_GUARD_ALWAYS_ON=1 "$STAGE/bin/agent-standards" guard <<<'{"cwd":"/","tool_name":"Bash","tool_input":{"command":"git push"}}' | grep -q '"deny"' || { echo "The new guard does not refuse git push, so nothing was installed" >&2; exit 1; }
  sed "s#/etc/claude-code#$TARGET#g" "$ENFORCEMENT/managed-settings.json" > "$STAGE/managed-settings.json"
}

is_installed() {
  cmp -s "$STAGE/managed-settings.json" "$TARGET/managed-settings.json" && cmp -s "$STAGE/bin/agent-standards" "$TARGET/bin/agent-standards"
}

restore_saved
case "${1:-}" in
  install)
    build_new
    if is_installed; then echo "Already up to date in $TARGET"; exit 0; fi
    fill_next "$STAGE"
    swap_in_next
    echo "Installed in $TARGET; undo with: $0 rollback"
    ;;
  rollback)
    is_complete "$PREVIOUS" || { echo "No earlier version is saved in $PREVIOUS" >&2; exit 1; }
    fill_next "$PREVIOUS"
    swap_in_next
    echo "Restored the earlier version; run rollback again to undo this"
    ;;
  remove)
    prepare_next
    sudo rm -rf "$NEXT/managed-settings.json" "$NEXT/hooks" "$NEXT/bin"
    swap_in_next
    echo "Removed the global hooks and settings; bring them back with: $0 rollback"
    ;;
  *) echo "usage: managed-layer.sh install|rollback|remove" >&2; exit 2 ;;
esac
