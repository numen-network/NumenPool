#!/bin/bash
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
cd "$(dirname "$0")/.."
export NUMEN_LOAD_SIZES="${NUMEN_LOAD_SIZES:-100,500,1000,5000}"
max=$(python3 - <<'PY'
import os
sizes=[int(x) for x in os.environ['NUMEN_LOAD_SIZES'].split(',')]
assert sizes and all(1<=x<=25000 for x in sizes)
print(max(sizes))
PY
)
need=$((2*max+1024))
if [[ $(ulimit -n) != unlimited ]] && (( $(ulimit -n) < need )); then ulimit -Sn "$need" || { echo "ENVIRONMENT: need $need file descriptors"; exit 1; }; fi
if [[ -r /proc/sys/net/ipv4/ip_local_port_range ]]; then
 read -r lo hi </proc/sys/net/ipv4/ip_local_port_range
 if (( hi-lo+1 < max )); then echo "ENVIRONMENT: ephemeral port range insufficient for $max simultaneous sessions; use native Linux or WSL NAT"; exit 1; fi
fi
bash scripts/test-preflight.sh
NUMEN_LOAD=1 go test -timeout "${NUMEN_LOAD_TIMEOUT:-15m}" -v -count=1 ./stratum -run '^TestLocalLoad$'
