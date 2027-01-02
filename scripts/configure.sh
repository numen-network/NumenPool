#!/usr/bin/env bash
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
cd "$(dirname "$0")/.."
umask 077
exec 8>"$PWD/.startup.lock"; flock -n 8 || { echo "Stop the pool before changing settings."; exit 1; }
python3 scripts/remove-web-admin.py
python3 scripts/private-config.py apply "$@"
