#!/usr/bin/env bash
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
cd "$(dirname "$0")/.."
while true; do
 printf '\nNumen Pool management\n1) Start pool (foreground)\n2) Setup / repair / reconfigure (stop pool first)\n3) Accounting statistics\n4) Check node and Redis\n0) Exit\n'
 read -rp 'Choice: ' choice
 case "$choice" in
  1) bash scripts/start.sh;;
  2) bash scripts/setup.sh;;
  3) python3 - <<'PY'
import json,urllib.request
c=json.load(open('config.numen.json'))
print('Use the local dashboard API /api/accounting for detailed accounting.')
try:
 print(json.dumps(json.load(urllib.request.urlopen('http://127.0.0.1:'+str(c["api"]["port"])+'/api/accounting',timeout=5)),indent=2))
except OSError as e: print(e)
PY
 ;;
  4) python3 scripts/check-node.py; python3 scripts/check-redis.py;;
  0) exit 0;;
 esac
done
