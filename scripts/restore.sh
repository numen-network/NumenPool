#!/usr/bin/env bash
# Dedicated local Redis, private systemd installation only.
set -Eeuo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
umask 077
[[ $EUID == 0 && $# == 3 ]] || { echo 'Usage: sudo scripts/restore.sh /opt/pool /absolute/backup.tar.gz.age /path/to/age-identity'; exit 1; }
root=$(realpath "$1"); archive=$(realpath "$2"); state=/var/lib/numen-pool
[[ $root =~ ^/opt/[a-zA-Z0-9/_.-]+$ && -f /etc/numen-pool/config.numen.json && -d $state && -f $archive ]]
[[ $(systemctl show -p WorkingDirectory --value numen-pool) == "$root" ]]
[[ $(systemctl show -p User --value numen-pool) == numen-pool ]]
[[ $(redis-cli --raw CONFIG GET appendonly | tail -1) == no ]]
rdir=$(redis-cli --raw CONFIG GET dir | tail -1); rfile=$(redis-cli --raw CONFIG GET dbfilename | tail -1)
[[ $rdir == /var/lib/redis && $rfile == dump.rdb && -d $rdir ]]
exec 9>/run/lock/numen-backup.lock; flock -n 9
work=$(mktemp -d /var/lib/numen-restore.XXXXXXXX)
[[ $archive == *.age && -f $3 ]]
python3 -I "$root/scripts/online_backup.py" decrypt "$archive" "$3" "$work/backup.tar.gz"
python3 -I "$root/scripts/restore-backup.py" "$work/backup.tar.gz" "$work/staged"
rm -f "$work/backup.tar.gz" "$work/backup.tar.gz.sha256"
old="$work/staged/${root#/}"; incoming="$work/staged/var/lib/numen-pool"
[[ -d $incoming && -f $old/config.numen.json ]]
mapfile -t dumps < <(find "$work/staged" -maxdepth 1 -type f -name '.redis-*.rdb')
[[ ${#dumps[@]} == 1 ]]; redis-check-rdb "${dumps[0]}"
python3 -I - "/etc/numen-pool/config.numen.json" "$old/config.numen.json" <<'PY'
import json,sys
x,y=[json.load(open(p)) for p in sys.argv[1:]]
for c in (x,y):
 assert c['storage']=={'network':'tcp','host':'127.0.0.1','port':6379}, 'Unsupported Redis configuration'
 assert c['numen']['journal']=='/var/lib/numen-pool/shares.jsonl', 'Unsupported journal path'
assert x['poolAddress']==y['poolAddress'] and x['numen']['genesisHash']==y['numen']['genesisHash'], 'Wallet or chain mismatch'
PY
[[ -f $incoming/shares.jsonl ]]
echo "Recovery directory: $work. Current wallet/config will be preserved. Payments will remain locked pending historical reconciliation."
read -r -p 'Dedicated Redis confirmed? Type RESTORE to continue: ' answer
[[ $answer == RESTORE ]]
systemctl stop numen-pool
# Never automatically restart on failure. Preserve originals for rollback.
trap 'echo "Restore failed; keep pool stopped. Recovery files: $work" >&2' ERR
[[ $(redis-cli SAVE) == OK ]]
systemctl stop redis-server
cp -a "$state" "$work/original-state"
cp -a "$rdir/$rfile" "$work/original.rdb"
rollback(){
 trap - ERR; set +e
 systemctl stop numen-pool redis-server
 if [[ -d $work/original-state ]]; then
  if [[ -d $state ]]; then mv "$state" "$work/failed-state"; fi
  cp -a "$work/original-state" "$state"
 fi
 cp -a "$work/original.rdb" "$rdir/$rfile"
 touch "$state/restore-payment-hold"; chmod 644 "$state/restore-payment-hold"
 systemctl start redis-server
 echo "Rollback attempted; pool remains stopped. Inspect $work" >&2
 exit 1
}
trap rollback ERR
# Stage hold before switching state; keep live configuration and signer secrets.
rm -f "$incoming/shares.jsonl.effort.json"
touch "$incoming/restore-payment-hold"; chmod 644 "$incoming/restore-payment-hold"
chown -R numen-pool:numen-pool "$incoming"
mv "$state" "$work/replaced-state"
mv "$incoming" "$state"
install -o redis -g redis -m 600 "${dumps[0]}" "$rdir/$rfile"
systemctl start redis-server
[[ $(redis-cli PING) == PONG ]]
trap - ERR
echo "Restore complete. Pool remains stopped. Originals: $work. Start upgraded pool only after reviewing notes; payment hold remains active."
