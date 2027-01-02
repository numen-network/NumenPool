#!/usr/bin/env bash
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
[[ $EUID == 0 && $# == 2 && $1 =~ ^/opt/[a-zA-Z0-9/_.-]+$ && $2 =~ ^/[a-zA-Z0-9/_.-]+$ ]] || exit 1
cat >/etc/systemd/system/numen-backup.service <<UNIT
[Unit]
Description=Online encrypted Numen backup
[Service]
Type=oneshot
ExecStart=/bin/bash $1/scripts/backup-service.sh $1 $2
UNIT
cat >/etc/systemd/system/numen-backup.timer <<'UNIT'
[Unit]
Description=Daily Numen backup
[Timer]
OnCalendar=*-*-* 03:00:00 UTC
Persistent=true
[Install]
WantedBy=timers.target
UNIT
systemctl daemon-reload
systemctl enable --now numen-backup.timer
