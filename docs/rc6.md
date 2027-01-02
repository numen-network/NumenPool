> Historical release documentation. The web management interface and its setup commands were removed in v2.0.0. Current installation instructions are in README.md; old runtime and payout defaults below are historical.

# RC6 operations and recovery guide

## Testing and upgrading

Run `bash test-all.sh` in a fresh directory first. The original build used Go 1.24.1, Rust 1.101.0, Cargo, Clippy and a C compiler. Repeated tests and race checks may take several minutes. The original report was written to test-results/rc6.log. Additional Ubuntu checks require age, redis-server, redis-tools and nodejs. The 5,000-connection test temporarily raises limits in a separate Stratum instance.

Back up payment records, journals, Redis and recovery information separately. Never run two signers for the same wallet. Compare journal paths, reward policy, genesis, miner addresses and outstanding transactions before upgrading. Do not overwrite existing configuration with examples. Stop live payouts if the updated installation cannot find the prior payment history.

## Private installation

The historical private installer was intended for a newly prepared, trusted, single-operator /opt/numen-pool tree without symlinks. Test in an isolated copy and follow the current README. Separate web authentication setup is no longer used.

The wallet can use Sr25519 or Ed25519 and mnemonic or raw key format. Store its password and recovery information offline. An older secrets/signer.password file is not automatically removed; securely remove obsolete plaintext copies after verifying the new installation.

The installer transfers ownership of the tree to root and requires encrypted systemd credentials support. The signer runs as numen-signer and the pool as numen-pool. The wallet is under /etc/numen-signer and communication uses a Unix socket. The installer leaves services stopped. Local scripts/start.sh runs both processes under one account for development; do not combine these methods.

After configuration checks, enable and inspect the services:
```bash
sudo systemctl enable --now numen-signer numen-pool
sudo systemctl status numen-signer numen-pool --no-pager
```
Verify TLS, access rules and listenHost before exposing ports; the example Stratum configuration listens locally.

## Payments and statistics (historical)

- The original defaults were a 1 NUMN minimum, 10-minute check interval, 100 NUMN batch maximum and 1,000 NUMN daily signing limit. These are operator settings, not current guaranteed defaults. Match the signing policy to the pool configuration.
- UTC day boundaries apply. A signed amount consumes the daily limit even if broadcast fails. Rebroadcast of a stored signature does not require a new signature. Do not roll back /var/lib/numen-signer/daily.json or lose daily-limit state during migration.
- The operator-managed numen.accounting.minerMinimums in /etc/numen-pool/config.numen.json maps addresses to atomic amount strings; 2 NUMN is "2000000000000000000". Respect pool minimum and batch limits.
- Rewards are read from chain events. RC6 supported numen-runtime spec 10300, transaction version 1. Unknown runtimes or payment layouts require review. Check runtimeStatus and payoutCallReady separately.
- Historical Stratum defaults: maxConnections 2048, maxPerIP 64, requestsPerSecond 10. Review IP limits for many devices behind NAT.
- Long-range history starts accumulating after installation. Older periods without records may appear as zero. Estimated daily gross income is based on recent hashrate, not finalized balances.

## Backup and restore

The original backup process supported a dedicated Redis instance on 127.0.0.1:6379, AOF disabled, using /var/lib/redis/dump.rdb. The journal was /var/lib/numen-pool/shares.jsonl. Generate an age identity on a separate secure device and provide only its age1 recipient public key to the server.

```bash
sudo bash scripts/setup-backup.sh /opt/numen-pool age1_RECIPIENT_PUBLIC_KEY
sudo systemctl list-timers numen-backup.timer
```

The initial backup is taken from the running pool; later backups run at 03:00 UTC. Copy .tar.gz.age and .hmac pairs from /var/backups/numen to another machine. Monitor disk use. Back up /etc/numen-backup/integrity.key, the age private identity and wallet recovery information separately. Archives contain configuration but not the signer wallet or daily signing counter. Redis and accounting snapshots are taken at different times; share journals and accounting evidence are authoritative. The old backup-numen.py is for unencrypted offline exports only.

Restore requires downtime and replaces the dedicated Redis database. Test on an isolated copy; the installation path, network, wallet, integrity key and configuration must match.

```bash
sudo bash scripts/restore.sh /opt/numen-pool /absolute/path/backup.tar.gz.age /absolute/path/age-identity
```

Validation precedes RESTORE confirmation. The previous records' recovery directory is printed and the pool remains stopped. Shares after the backup timestamp cannot be retrieved from the archive. Investigate missing journals and external transfers. On restart, restore-payment-hold prevents payments. Automatic reconciliation requires a wallet dedicated to this pool, an account that has never been reset and verified transaction nonces. Only if these conditions are verified, set Environment=NUMEN_RESTORE_DEDICATED_WALLET=1 in the numen-pool systemd service, reload and start. Remove this temporary declaration after reconciliation. Never manually delete the hold file.

## Monitoring

Copy deploy/monitor.example.json to a private file outside the repository with 0600 permissions. Add wallet and rig objects to watch. Configure Telegram token and chat or SMTP TLS host, port, user, password, from and to. Empty channels remain disabled. The historical alert threshold is three consecutive samples.

```bash
sudo bash scripts/install-monitor.sh /private/directory/monitor.json
curl -fsS http://127.0.0.1:9216/metrics
```

Use deploy/prometheus.yml and deploy/grafana.json as examples. The monitor cannot access wallet keys. Verify message delivery, actual systemd service behavior and live-chain payments separately.
