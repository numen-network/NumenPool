#!/usr/bin/env bash
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
umask 077
[[ $EUID == 0 && $# == 2 ]]
root=$(realpath "$1"); out=$(realpath -m "$2")
[[ $root =~ ^/opt/[a-zA-Z0-9/_.-]+$ && $out =~ ^/[a-zA-Z0-9/_.-]+$ && $out != "$root"* && $out != /var/lib/numen-pool* ]]
[[ $(systemctl show -p WorkingDirectory --value numen-pool) == "$root" ]]
if [[ ! -d $out ]]; then install -d -m 700 "$out"; fi
[[ $(stat -c '%u:%a' "$out") == 0:700 ]]
exec 9>/run/lock/numen-backup.lock
flock -n 9
systemctl is-active --quiet numen-pool
python3 -I "$root/scripts/online_backup.py" "$root" "$out"
# Publish only the completion timestamp, outside the ledger and backup tree.
install -d -m 0755 /var/lib/numen-backup-status
tmp=$(mktemp /var/lib/numen-backup-status/.verified.XXXXXXXX)
date +%s > "$tmp"
chmod 0644 "$tmp"
mv -f "$tmp" /var/lib/numen-backup-status/verified
