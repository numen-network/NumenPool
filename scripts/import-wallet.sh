#!/usr/bin/env bash
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
cd "$(dirname "$0")/.."
umask 077
mkdir -p secrets
chmod 700 secrets
address=$(python3 -c 'import json; print(json.load(open("config.numen.json"))["poolAddress"]["address"])')
./bin/numen-payout-signer import --key "$PWD/secrets/wallet.enc" --address "$address" --algorithm "${1:-ed25519}" --format "${2:-raw}"
