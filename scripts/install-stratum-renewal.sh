#!/usr/bin/env bash
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
[[ $EUID == 0 && $# == 2 ]] || { echo 'Usage: sudo scripts/install-stratum-renewal.sh DOMAIN /opt/numen-pool/config.numen.json'; exit 1; }
domain=$1
[[ $domain =~ ^[a-zA-Z0-9][a-zA-Z0-9.-]*[a-zA-Z0-9]$ && $domain == *.* && $domain != *..* ]] || exit 1
config=$(realpath "$2")
[[ -f $config && $config =~ ^/[a-zA-Z0-9/_.-]+$ ]] || exit 1
getent group numen-pool >/dev/null
lineage=/etc/letsencrypt/live/$domain
[[ -f $lineage/fullchain.pem && -f $lineage/privkey.pem ]] || { echo 'Obtain certificate with certbot first'; exit 1; }
command -v certbot >/dev/null
systemctl cat certbot.timer >/dev/null
install -d -o root -g numen-pool -m 0750 /etc/numen-pool/stratum-tls
install -d -o root -g root -m 0755 /usr/local/libexec /etc/letsencrypt/renewal-hooks/deploy
install -o root -g root -m 0755 "$(dirname "$0")/renew-stratum-tls.py" /usr/local/libexec/numen-renew-stratum-tls
/usr/local/libexec/numen-renew-stratum-tls "$domain" "$lineage" --initial
python3 "$(dirname "$0")/configure-stratum-tls.py" --config "$config" --cert /etc/numen-pool/stratum-tls/current/fullchain.pem --key /etc/numen-pool/stratum-tls/current/privkey.pem
cat > /etc/letsencrypt/renewal-hooks/deploy/90-numen-stratum <<HOOK
#!/bin/sh
set -eu
[ "\${RENEWED_LINEAGE:-}" = '$lineage' ] || exit 0
exec /usr/local/libexec/numen-renew-stratum-tls '$domain' '$lineage'
HOOK
chmod 755 /etc/letsencrypt/renewal-hooks/deploy/90-numen-stratum
systemctl enable --now certbot.timer
echo 'Restart numen-pool once to activate configured TLS listeners. Future renewals reload automatically.'
