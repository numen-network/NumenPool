#!/usr/bin/env bash
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
cd "$(dirname "$0")/.."
if [[ $(ulimit -Sn) != unlimited ]] && (( $(ulimit -Sn) < 11024 )); then ulimit -Sn 11024; fi
unset NUMEN_SCALE_CHILD
NUMEN_SCALE_TEST=1 go test -count=1 -timeout 3m -v ./stratum -run '^TestTenThousandLocal$'
