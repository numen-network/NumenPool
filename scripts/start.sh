#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
[[ -f config.numen.json ]] || { echo "Pool is not configured. Run bash scripts/setup.sh first."; exit 1; }
[[ -x bin/numen-pool && -x bin/numen-poscan-verifier ]] || { echo "Pool binaries are missing. Run bash scripts/setup.sh to build them."; exit 1; }
exec 9>"$PWD/.startup.lock"
flock -n 9 || { echo "Pool startup already active."; exit 1; }
bridge= signer= pool=
cleanup() {
  for pid in "$pool" "$signer" "$bridge"; do
    [[ -z "$pid" ]] || kill "$pid" 2>/dev/null || true
  done
  for pid in "$pool" "$signer" "$bridge"; do
    [[ -z "$pid" ]] || wait "$pid" 2>/dev/null || true
  done
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
python3 scripts/apply-pending.py
mode=$(python3 scripts/rpc_preflight.py plan)
if [[ "$mode" == bridge ]]; then
  python3 scripts/rpc_preflight.py serve &
  bridge=$!
  ready=0
  for i in {1..30}; do
    kill -0 "$bridge" 2>/dev/null || { echo "Private RPC relay exited."; exit 1; }
    if python3 scripts/check-node.py >/dev/null 2>&1; then ready=1; break; fi
    sleep .2
  done
  [[ "$ready" == 1 ]] || { echo "Private RPC relay did not become ready. Check Windows node and retry."; exit 1; }
fi
python3 scripts/check-node.py
python3 scripts/private-config.py export
# Do not silently change the Redis database or start an unrelated remote instance.
if ! python3 scripts/check-redis.py; then
  echo "Start your configured Redis service (on Ubuntu/Debian: sudo service redis-server start), then retry."
  exit 1
fi
if [[ "${NUMEN_ENABLE_TOTP:-0}" == 1 && -f secrets/admin.totp ]]; then export NUMEN_TOTP_FILE="$PWD/secrets/admin.totp"; else unset NUMEN_TOTP_FILE; fi
if ! python3 -c 'import json,sys; sys.exit(0 if json.load(open("config.numen.json"))["numen"]["payouts"]["enabled"] else 1)'; then
 echo "Automatic payments disabled; running pool without signer."
else
 [[ -x bin/numen-payout-signer ]] || { echo "Signer binary missing; run setup.sh."; exit 1; }
 readarray -t args < <(python3 -c 'import json; p=json.load(open("config.numen.json"))["numen"]["payouts"]; print(p["confirmGenesis"]); print(p["maxBatchAtomic"]); print(p["signerSocket"]); print(p.get("dailySignAtomic","172800000000000000000000")); print(json.load(open("config.numen.json"))["poolAddress"]["address"])')
 [[ ${#args[@]} == 5 ]] || { echo "Incomplete signer configuration."; exit 1; }
 [[ ! -e "${args[2]}" ]] || { echo "Signer socket already exists. Stop existing processes before removing a stale socket."; exit 1; }
 [[ ${args[4]} =~ ^[1-9A-HJ-NP-Za-km-z]{40,64}$ ]] || { echo "Invalid reward wallet."; exit 1; }
 key="$PWD/secrets/wallet.enc"
 if [[ -f "$PWD/secrets/wallets/${args[4]}.enc" ]]; then key="$PWD/secrets/wallets/${args[4]}.enc"; fi
 [[ -f "$key" ]] || { echo "Encrypted reward wallet missing. Run setup.sh."; exit 1; }
 [[ -r /dev/tty ]] || { echo "Interactive terminal required for signer passphrase."; exit 1; }
 ./bin/numen-payout-signer serve --address "${args[4]}" --daily-atomic "${args[3]}" --key "$key" --budget "$PWD/secrets/wallet.enc.budget" --genesis "${args[0]}" --max-atomic "${args[1]}" --socket "${args[2]}" </dev/tty &
 signer=$!
 for i in {1..1200}; do
   kill -0 "$signer" 2>/dev/null || { echo "Signer exited; check the passphrase and wallet."; exit 1; }
   [[ -S "${args[2]}" ]] && break
   sleep .1
 done
 [[ -S "${args[2]}" ]] || { echo "Signer startup timed out."; exit 1; }
fi
python3 -c 'import json; print("Starting pool: " + json.load(open("config.numen.json"))["api"].get("poolName", "Numen Pool"))'
./bin/numen-pool -c config.numen.json &
pool=$!
children=("$pool")
[[ -z "$signer" ]] || children+=("$signer")
[[ -z "$bridge" ]] || children+=("$bridge")
wait -n "${children[@]}" || true
echo "A pool component stopped. Shutting down remaining components."
exit 1
