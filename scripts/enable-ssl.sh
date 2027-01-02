#!/usr/bin/env bash
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
[[ $EUID == 0 && $# == 2 ]] || { echo 'Usage: sudo scripts/enable-ssl.sh pool.example.org email'; exit 1; }
domain=$1; email=$2
[[ $domain =~ ^[a-zA-Z0-9]([a-zA-Z0-9.-]*[a-zA-Z0-9])?$ && $domain == *.* ]] || exit 1
cd "$(dirname "$0")/.."
apt-get install -y nginx certbot python3-certbot-nginx
file=/etc/nginx/conf.d/numen-pool.conf
[[ ! -e $file ]] || { echo 'Existing nginx configuration; refusing overwrite'; exit 1; }
sed "s/pool.example.org/$domain/g" deploy/nginx.conf > "$file"
if ! nginx -t; then rm -f "$file"; exit 1; fi
systemctl reload nginx
certbot --nginx --non-interactive --agree-tos --email "$email" -d "$domain" --redirect
systemctl enable --now certbot.timer
