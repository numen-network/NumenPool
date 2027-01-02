#!/usr/bin/env bash
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
cd "$(dirname "$0")/.."
umask 077
export NUMEN_VERIFIER_TEST="${NUMEN_VERIFIER_TEST:-$PWD/bin/numen-poscan-verifier}"
test -x "$NUMEN_VERIFIER_TEST"
command -v redis-server >/dev/null
command -v redis-cli >/dev/null
work=$(mktemp -d)
pid=''
cleanup(){ if [[ -n "$pid" ]]; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi; rm -rf "$work"; }
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
# Private test instance, never connect to the production Redis.
export NUMEN_TEST_REDIS_PORT=$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])')
redis-server --bind 127.0.0.1 --port "$NUMEN_TEST_REDIS_PORT" --protected-mode yes --save '' --appendonly no --dir "$work" --daemonize no >"$work/redis.log" 2>&1 &
pid=$!
for i in {1..100}; do kill -0 "$pid"; if redis-cli -h 127.0.0.1 -p "$NUMEN_TEST_REDIS_PORT" ping 2>/dev/null | grep -qx PONG; then break; fi; sleep .1; done
kill -0 "$pid"
# Verify the responding Redis belongs to our process, not a port collision.
redis-cli -h 127.0.0.1 -p "$NUMEN_TEST_REDIS_PORT" info server | tr -d '\r' | grep -qx "process_id:$pid"
export NUMEN_ACCOUNTING_LOAD=1
mkdir -p test-results
if [[ ${1:-} == soak ]]; then
 export NUMEN_ACCOUNTING_SOAK=1
 export NUMEN_ACCOUNTING_SECONDS="${NUMEN_ACCOUNTING_SECONDS:-86400}"
 timeout="${NUMEN_ACCOUNTING_TIMEOUT:-73h}"
else
 export NUMEN_ACCOUNTING_SOAK=0
 timeout="${NUMEN_ACCOUNTING_TIMEOUT:-20m}"
fi
go test -count=1 -v -timeout "$timeout" ./engine/numen -run '^TestAccountingLoad$' 2>&1 | tee "test-results/accounting-${1:-load}.log"
