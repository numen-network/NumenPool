#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
for tool in go cargo python3 flock; do
 command -v "$tool" >/dev/null || { echo "Missing dependency: $tool. See README.md for build prerequisites."; exit 1; }
done
printf "\nStep 1 of 4: Pool settings\n"
if [[ -f config.numen.json ]]; then echo "Existing configuration preserved. Use private-config.py apply explicitly to import .env settings."; elif [[ -f .env ]]; then python3 scripts/private-config.py apply "$@"; else python3 scripts/private-config.py setup "$@"; fi
printf "\nChecking node connectivity before building software...\n"
python3 scripts/rpc_preflight.py plan >/dev/null
printf "\nStep 2 of 4: Build and check software\n"
python3 scripts/check-redis.py || { echo "Start Redis (Ubuntu/Debian: sudo service redis-server start), then rerun setup."; exit 1; }
bash scripts/build-numen.sh
printf "\nStep 3 of 4: Secure reward wallet\n"
if [[ ! -f secrets/wallet.enc ]]; then
 printf '\nWallet setup: use a dedicated reward wallet. Secrets are entered only at hidden prompts.\n'
 printf 'sr25519 is typical for Numen wallets; select ed25519 only if your wallet uses it.\n'
 while true; do
  read -rp 'Wallet algorithm [1=sr25519, 2=ed25519] (1): ' choice
  case "$choice" in ''|1|sr25519) algorithm=sr25519; break;; 2|ed25519) algorithm=ed25519; break;; *) printf 'Choose 1 or 2. Never paste a key here.\n';; esac
 done
 printf 'Mnemonic = recovery words; raw = 32-byte hexadecimal seed (64 hex digits, optional 0x).\n'
 while true; do
  read -rp 'Wallet format [1=mnemonic, 2=raw] (1): ' choice
  case "$choice" in ''|1|mnemonic) format=mnemonic; break;; 2|raw) format=raw; break;; *) printf 'Choose 1 or 2. Never paste a key here.\n';; esac
 done
 bash scripts/import-wallet.sh "$algorithm" "$format"
fi
printf "\nStep 4 of 4: Administrator account\n"
if [[ ! -f secrets/admin-password.hash ]]; then bash scripts/setup-admin.sh; fi
printf '\nSetup complete. Start the signer and pool using the documented startup procedure.\n'
