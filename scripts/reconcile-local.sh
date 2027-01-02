#!/usr/bin/env bash
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
[[ $# == 1 ]] || { echo "Usage: bash scripts/reconcile-local.sh /path/to/copied/journal-prefix";exit 2; }
export NUMEN_OFFLINE_JOURNAL="$(realpath -m -- "$1")"
cd "$(dirname "$0")/.."
GOWORK=off go test -mod=readonly -count=1 -v ./engine/numen -run '^TestLocalFeeSnapshot$'
