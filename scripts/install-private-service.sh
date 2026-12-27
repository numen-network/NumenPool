#!/usr/bin/env bash
# Install from a dedicated, operator-controlled tree, never a shared checkout.
set -euo pipefail
umask 077
[[ $EUID == 0 && $# == 1 ]] || { echo 'Usage: sudo bash scripts/install-private-service.sh /opt/numen-pool';exit 1; }
root=$(realpath "$1")
[[ $root =~ ^/opt/[a-zA-Z0-9_.-]+$ && ! -L $root/secrets ]]
for unit in numen-pool numen-signer; do
 if systemctl is-active --quiet "$unit"; then echo "Stop $unit before upgrading";exit 1;fi
done
for b in numen-pool numen-payout-signer numen-poscan-verifier;do [[ -x $root/bin/$b && ! -L $root/bin/$b ]];done
[[ -f $root/config.numen.json && -f $root/secrets/wallet.enc ]]
[[ -z $(find "$root" -type l -print -quit) ]] || { echo 'Symlinks not supported in deployment tree';exit 1; }
command -v systemd-creds >/dev/null
for u in numen-pool numen-signer; do
 getent passwd "$u" >/dev/null || useradd --system --user-group --home-dir "/var/lib/$u" --shell /usr/sbin/nologin "$u"
 install -d -m 0700 -o "$u" -g "$u" "/var/lib/$u"
done
chown -R root:root "$root"
chmod -R go-w "$root"
chmod 755 "$root" "$root/bin" "$root"/bin/numen-*
chmod 700 "$root/secrets"
if [[ -f $root/.env ]]; then chmod 600 "$root/.env";fi
chmod 600 "$root/secrets/"* "$root/config.numen.json"
install -d -m 0750 -o root -g numen-pool /etc/numen-pool
install -d -m 0700 /etc/numen-signer
if [[ -f /etc/numen-signer/wallet.enc ]] && ! cmp -s "$root/secrets/wallet.enc" /etc/numen-signer/wallet.enc;then
 echo 'A different wallet is already installed. Refusing replacement.' >&2
 exit 1
fi
chgrp numen-signer /etc/numen-signer
chmod 0710 /etc/numen-signer
tmp=$(mktemp -d /etc/numen-signer/.staging.XXXXXX)
trap 'rm -rf "$tmp"' EXIT
passdir=$(mktemp -d /run/numen-credential.XXXXXX)
trap 'rm -rf "$tmp" "$passdir"' EXIT
python3 -I -c 'import getpass,sys;sys.stdout.write(getpass.getpass("Signer passphrase: "))' >"$passdir/check"
address=$(python3 -I -c 'import json,sys;print(json.load(open(sys.argv[1]))["poolAddress"]["address"])' "$root/config.numen.json")
"$root/bin/numen-payout-signer" check --key "$root/secrets/wallet.enc" --password-file "$passdir/check" --address "$address"
systemd-creds encrypt --name=wallet-password "$passdir/check" "$tmp/password.cred"
systemd-creds decrypt --name=wallet-password "$tmp/password.cred" - | cmp - "$passdir/check"
rm -f "$passdir/check"
install -m 0600 -o numen-signer -g numen-signer "$root/secrets/wallet.enc" /etc/numen-signer/wallet.enc
install -m 600 "$tmp/password.cred" /etc/numen-signer/password.cred
if [[ -f $root/secrets/admin-password.hash ]];then install -m 600 -o numen-pool "$root/secrets/admin-password.hash" /etc/numen-pool/admin.hash;fi
if [[ -f $root/secrets/admin.totp ]];then install -m 600 -o numen-pool "$root/secrets/admin.totp" /etc/numen-pool/admin.totp;fi
if [[ -f $root/branding/logo.png ]];then install -m 644 "$root/branding/logo.png" /etc/numen-pool/logo.png;fi
python3 -I - "$root" <<'PY'
import sys,json,re,os
from pathlib import Path
root=Path(sys.argv[1]);c=json.loads((root/'config.numen.json').read_text());n=c['numen'];p=n['payouts']
if n['journal']!='/var/lib/numen-pool/shares.jsonl':raise SystemExit('Expected standard journal path')
n['verifier']=str(root/'bin/numen-poscan-verifier')
p['signerSocket']='/run/numen-signer/signer.sock'
if c['api'].get('admin'):c['api']['admin']['passwordHashFile']='/etc/numen-pool/admin.hash'
if c['api'].get('poolLogo'):c['api']['poolLogo']='/etc/numen-pool/logo.png'
gen=n['genesisHash'];cap=p['maxBatchAtomic'];daily=p.get('dailySignAtomic','172800000000000000000000')
if not re.fullmatch('0x[0-9a-f]{64}',gen) or not re.fullmatch('[1-9][0-9]{0,38}',cap) or not re.fullmatch('0|[1-9][0-9]{0,38}',daily) or int(daily)>172800*10**18:raise SystemExit('Invalid signer settings')
Path('/etc/numen-signer/policy').write_text(f'GENESIS={gen}\nLIMIT={cap}\nDAILY={daily}\nADDRESS={c["poolAddress"]["address"]}\n')
path=Path('/etc/numen-pool/config.numen.json')
path.write_text(json.dumps(c,indent=2)+'\n')
PY
chown root:numen-pool /etc/numen-pool/config.numen.json
chmod 640 /etc/numen-pool/config.numen.json
cat >/etc/systemd/system/numen-signer.service <<UNIT
[Unit]
Description=Isolated Numen payout signer
[Service]
User=numen-signer
Group=numen-pool
SupplementaryGroups=numen-signer
RuntimeDirectory=numen-signer
RuntimeDirectoryMode=0750
UMask=0077
EnvironmentFile=/etc/numen-signer/policy
LoadCredentialEncrypted=wallet-password:/etc/numen-signer/password.cred
ExecStart=$root/bin/numen-payout-signer serve --address \$ADDRESS --key /etc/numen-signer/wallet.enc --password-file %d/wallet-password --group-socket --socket /run/numen-signer/signer.sock --budget /var/lib/numen-signer/daily.json --genesis \$GENESIS --max-atomic \$LIMIT --daily-atomic \$DAILY
Restart=on-failure
RestartSec=5
NoNewPrivileges=true
ProtectSystem=strict
ReadWritePaths=/var/lib/numen-signer
InaccessiblePaths=$root/secrets /var/lib/numen-pool /etc/numen-pool
PrivateNetwork=true
RestrictAddressFamilies=AF_UNIX
ProtectHome=true
PrivateTmp=true
[Install]
WantedBy=multi-user.target
UNIT
cat >/etc/systemd/system/numen-pool.service <<UNIT
[Unit]
Description=Numen Pool v0.9.0
After=network-online.target redis-server.service numen-signer.service
Wants=network-online.target numen-signer.service
[Service]
User=numen-pool
Group=numen-pool
WorkingDirectory=$root
ExecStart=$root/bin/numen-pool -c /etc/numen-pool/config.numen.json
ExecReload=/bin/kill -HUP \$MAINPID
Restart=on-failure
RestartSec=5
UMask=0077
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/var/lib/numen-pool
InaccessiblePaths=$root/secrets /etc/numen-signer /var/lib/numen-signer
EnvironmentFile=-$root/secrets/rpc-fallback.env
LimitNOFILE=65536
[Install]
WantedBy=multi-user.target
UNIT
if [[ -f /etc/numen-pool/admin.totp ]]; then sed -i '/^\[Service\]/a Environment=NUMEN_TOTP_FILE=/etc/numen-pool/admin.totp' /etc/systemd/system/numen-pool.service;fi
systemctl daemon-reload
echo 'Installed, stopped. Keep offline wallet recovery material. Remove legacy plaintext credentials after migration. Review /etc/numen-pool/config.numen.json before starting.'
