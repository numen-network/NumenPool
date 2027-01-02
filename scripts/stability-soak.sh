#!/usr/bin/env bash
# Loopback TCP recovery soak only: no wallet, signer, real mining or funds.
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
cd "$(dirname "$0")/.."
umask 077
hours=${1:-24}
case "$hours" in 24|48) ;; *) echo "Usage: $0 [24|48]"; exit 2;; esac
export NUMEN_LOAD_SIZES=${NUMEN_LOAD_SIZES:-1000}
[[ "$NUMEN_LOAD_SIZES" =~ ^[1-9][0-9]*$ ]] || { echo "Set NUMEN_LOAD_SIZES to one concurrent session count"; exit 2; }
export NUMEN_LOAD_SOAK_SECONDS=$((hours*3600))
export NUMEN_LOAD_ROUNDS=100000
export NUMEN_LOAD_INTERVAL_MS=30000
export NUMEN_LOAD_OUTAGE_MS=500
export NUMEN_LOAD_TIMEOUT="$((hours+2))h"
mkdir -p test-results
bash scripts/load-test.sh 2>&1 | tee "test-results/stability-${hours}h-$(date -u +%Y%m%dT%H%M%SZ).log"
