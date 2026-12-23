#!/usr/bin/env bash
exec "$(dirname "$(readlink -f "$0")")/agent-standards" setup "$@"
