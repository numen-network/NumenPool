#!/usr/bin/env bash
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
cd "$(dirname "$0")/.."
[[ $EUID == 0 ]] || { echo 'Run as root after building as a normal user'; exit 1; }
[[ -x bin/numen-pool && -x bin/numen-poscan-verifier ]] || { echo 'Build first'; exit 1; }
getent passwd numen-pool >/dev/null || useradd --system --home-dir /var/lib/numen-pool --shell /usr/sbin/nologin numen-pool
install -d -m 0755 /opt/numen-pool/bin
install -d -m 0750 -o root -g numen-pool /etc/numen-pool
install -d -m 0700 -o numen-pool -g numen-pool /var/lib/numen-pool
if systemctl is-active --quiet numen-pool; then echo 'Stop service before upgrading'; exit 1; fi
install -m 0755 bin/numen-pool bin/numen-poscan-verifier /opt/numen-pool/bin/
install -m 0644 deploy/numen-pool.service /etc/systemd/system/
if [[ ! -e /etc/numen-pool/config.numen.json ]]; then
 install -m 0640 -o root -g numen-pool config.numen.example.json /etc/numen-pool/config.numen.json
fi
systemctl daemon-reload
echo 'Review config and migrate existing journal/Redis manually. Service NOT started or enabled.'
