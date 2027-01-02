#!/usr/bin/env bash
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
cd "$(dirname "$0")/.."
umask 077
if [[ "$PWD" == /mnt/[a-z]/* ]]; then
 echo 'Use the Linux filesystem for secure wallet permissions.'
 target="$HOME/numenpool"
 [[ ! -e "$target" ]] || { echo "Existing $target; run setup there."; exit 1; }
 [[ ! -f config.numen.json && ! -d secrets && ! -d data ]] || { echo "Existing Windows installation: migrate configuration and journals manually before setup."; exit 1; }; mkdir -m 700 "$target"; cp -a . "$target/"; cd "$target"; exec bash scripts/setup.sh "$@"
fi
if [[ -f "$HOME/.cargo/env" ]]; then source "$HOME/.cargo/env"; fi
if ! command -v apt-get >/dev/null; then echo 'Automatic dependencies support Debian/Ubuntu; install prerequisites manually.'; fi
missing=0
for tool in go cargo python3 flock redis-server redis-cli gcc pkg-config curl; do command -v "$tool" >/dev/null || missing=1; done
if [[ "$missing" == 1 ]] && command -v apt-get >/dev/null; then
 runner=(); [[ $EUID == 0 ]] || runner=(sudo env "LC_ALL=$LC_ALL" "LANG=$LANG" "LANGUAGE=$LANGUAGE")
 "${runner[@]}" apt-get update
 "${runner[@]}" apt-get install -y git curl build-essential pkg-config libssl-dev golang-go python3 redis-server redis-tools util-linux age ca-certificates
 if ! command -v cargo >/dev/null; then
  tmp=$(mktemp); curl --proto '=https' --tlsv1.2 -fsSL https://sh.rustup.rs -o "$tmp"; bash "$tmp" -y --profile minimal; rm -f "$tmp"; source "$HOME/.cargo/env"
 fi
fi
for tool in go cargo python3 flock; do command -v "$tool" >/dev/null || { echo "Missing dependency: $tool"; exit 1; }; done
exec 8>"$PWD/.startup.lock"; flock -n 8 || { echo 'Stop the pool before setup.'; exit 1; }
python3 scripts/remove-web-admin.py
mkdir -p secrets; chmod 700 secrets
if [[ -f config.numen.json ]]; then
 echo 'Existing installation: [1] repair/rebuild [2] reconfigure from .env [0] exit'
 read -rp 'Choice [1]: ' choice
 case "$choice" in 0) exit 0;; 2) python3 scripts/private-config.py apply;; 1|'') :;; *) exit 1;; esac
fi
printf "\nStep 1 of 3: Pool settings\n"
if [[ -f config.numen.json ]]; then echo "Existing configuration preserved. Use private-config.py apply explicitly to import .env settings."; elif [[ -f .env ]]; then python3 scripts/private-config.py apply "$@"; else python3 scripts/private-config.py setup "$@"; fi
printf "\nChecking node connectivity before building software...\n"
python3 scripts/rpc_preflight.py plan >/dev/null
printf "\nStep 2 of 3: Build and check software\n"
if ! python3 scripts/check-redis.py; then
 read -rp 'Start local Redis service? [y/N]: ' answer
 if [[ "$answer" =~ ^[Yy]$ ]]; then if [[ $EUID == 0 ]]; then service redis-server start; else sudo env "LC_ALL=$LC_ALL" "LANG=$LANG" "LANGUAGE=$LANGUAGE" service redis-server start; fi; fi
 python3 scripts/check-redis.py
fi
bash scripts/build-numen.sh
printf "\nStep 3 of 3: Secure reward wallet\n"
if python3 -c 'import json,sys; sys.exit(not json.load(open("config.numen.json"))["numen"]["payouts"]["enabled"])' && [[ ! -f secrets/wallet.enc ]]; then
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
printf '\nSetup complete. Existing accounting data preserved.\n'
read -rp 'Start pool now? [y/N]: ' answer
flock -u 8; exec 8>&-
if [[ "$answer" =~ ^[Yy]$ ]]; then exec bash scripts/start.sh; fi
