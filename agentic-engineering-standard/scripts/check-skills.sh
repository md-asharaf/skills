#!/usr/bin/env bash
set -euo pipefail

unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_COMMON_DIR GIT_PREFIX
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT/agentic-engineering-standard/tools"
unformatted=$(gofmt -l .)
[ -z "$unformatted" ] || { echo "run gofmt -w on: $unformatted" >&2; exit 1; }
go vet ./...
go test -count=1 ./...
go run ./cmd/agent-standards check --include-untracked "$ROOT"
echo "skills checks passed"
