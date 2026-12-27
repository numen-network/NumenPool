#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
mkdir -p secrets
chmod 700 secrets
printf '\nAdministrator account: used to manage the pool website, not your wallet.\n'
while true; do
 read -rp 'Administrator username [admin]: ' username
 username=${username:-admin}
 if [[ "$username" =~ ^[a-zA-Z0-9_.-]{1,128}$ ]]; then break; fi
 printf 'Use 1–128 letters, numbers, dots, underscores or hyphens.\n'
done
tmp=$(mktemp secrets/.private-admin-XXXXXX)
trap 'rm -f "$tmp"' EXIT
printf 'Choose a separate password (8+ characters, max 72 bytes; uppercase, lowercase and special character). Input is hidden.\n'
until ./bin/numen-pool -hash-admin-password > "$tmp"; do
 printf 'Password setup failed. Try again or press Ctrl+C to cancel.\n'
done
python3 - "$username" "$tmp" <<'PY'
import sys,json,os,tempfile
from pathlib import Path
name=sys.argv[1].strip()
if not name or len(name)>128: raise SystemExit('Invalid username')
p=Path('config.numen.json'); c=json.loads(p.read_text())
if p.is_symlink(): raise SystemExit('Refusing symlink')
h=Path('secrets/admin-password.hash').absolute()
os.replace(sys.argv[2],h)
c['api']['admin']={'username':name,'passwordHashFile':str(h),'sessionTTLSeconds':1800,'allowInsecureHTTP':True,'cookieSameSite':'strict'}
fd,t=tempfile.mkstemp(dir=p.parent)
with os.fdopen(fd,'w') as f: json.dump(c,f,indent=2); f.write('\n')
os.replace(t,p)
PY
printf 'Admin configured. Restart pool; access /admin locally or via SSH tunnel.\n'
