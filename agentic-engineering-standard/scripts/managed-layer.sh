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
  [ -f "$1/managed-settings.json" ] && [ -f "$1/hooks/guard.py" ]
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
  prepare_next
  sudo install -d -m 755 "$NEXT/hooks"
  sudo install -m 755 "$1"/hooks/*.py "$NEXT/hooks/"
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
  local hook
  mkdir "$STAGE/hooks"
  for hook in hook_utils guard session-check inspection-log post-edit-check stop-check rule-changes context-budget; do
    cp "$ENFORCEMENT/hooks/$hook.py" "$STAGE/hooks/"
  done
  sed "s#/etc/claude-code#$TARGET#g" "$ENFORCEMENT/managed-settings.json" > "$STAGE/managed-settings.json"
}

is_installed() {
  local hook
  cmp -s "$STAGE/managed-settings.json" "$TARGET/managed-settings.json" || return 1
  for hook in "$STAGE"/hooks/*.py; do
    cmp -s "$hook" "$TARGET/hooks/${hook##*/}" || return 1
  done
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
    sudo rm -rf "$NEXT/managed-settings.json" "$NEXT/hooks"
    swap_in_next
    echo "Removed the global hooks and settings; bring them back with: $0 rollback"
    ;;
  *) echo "usage: managed-layer.sh install|rollback|remove" >&2; exit 2 ;;
esac
