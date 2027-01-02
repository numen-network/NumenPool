#!/usr/bin/env bash
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
umask 077
[[ $EUID == 0 && $# == 2 && $2 == age1* ]]
for cmd in age redis-cli redis-check-rdb;do command -v "$cmd" >/dev/null;done
root=$(realpath "$1")
[[ $root =~ ^/opt/[a-zA-Z0-9/_.-]+$ && -f $root/scripts/online_backup.py ]]
install -d -m 700 /etc/numen-backup /var/backups/numen
cd /etc/numen-backup
printf 'test' | age -r "$2" >/dev/null
if [[ ! -e integrity.key ]];then head -c 32 /dev/urandom >integrity.key;fi
printf '%s\n' "$2" >recipient
bash "$root/scripts/backup-service.sh" "$root" /var/backups/numen
bash "$root/scripts/install-backup-timer.sh" "$root" /var/backups/numen
