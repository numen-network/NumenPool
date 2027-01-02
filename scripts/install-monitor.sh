#!/usr/bin/env bash
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
cd "$(dirname "$0")/.."
[[ $EUID == 0 && $# == 1 ]]
install -d /usr/local/libexec
install -d -m 750 /etc/numen-pool
install -m 600 "$1" /etc/numen-pool/monitor.json
install -m 644 scripts/monitor.py /usr/local/libexec/numen-monitor.py
install -m 644 deploy/numen-monitor.service /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now numen-monitor
