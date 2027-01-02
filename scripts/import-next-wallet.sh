#!/usr/bin/env bash
# Import a replacement reward key for a reviewed offline wallet rotation.
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
cd "$(dirname "$0")/.."
umask 077
address=$(python3 - <<'PY'
import json,sys
old=json.load(open("config.numen.json"))
new=json.load(open("config.numen.json.pending"))["config"]
addr=new["poolAddress"]["address"]
if addr==old["poolAddress"]["address"]:sys.exit("No pending wallet rotation")
print(addr)
PY
)
[[ "$address" =~ ^[1-9A-HJ-NP-Za-km-z]{40,64}$ ]]
mkdir -p secrets/wallets
chmod 700 secrets/wallets
[[ ! -e "secrets/wallets/$address.enc" ]] || { echo 'Replacement key already exists. Refusing overwrite.';exit 1; }
./bin/numen-payout-signer import --key "$PWD/secrets/wallets/$address.enc" --address "$address" --algorithm "${1:-sr25519}" --format "${2:-mnemonic}"
