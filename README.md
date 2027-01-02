# Numen Pool v2.0.0

The setup, build and management scripts use an English UTF-8 locale for project and dependency-tool output without changing the operating system language. System-controlled authentication prompts may still use the host language.

Numen Pool is an open-source mining pool for Numen Network (NUMN), supporting POOL and SOLO mining through the Proof of Scan (`poscan-v1`) algorithm.

### Local start on Windows

With Ubuntu WSL and a synchronized, mining-enabled Numen mainnet node running, open **START-LOCAL.bat** or run `bash scripts/setup.sh`. Configure the pool, build the software and import the isolated reward wallet if payouts are enabled. Review the configuration and choose whether to start. The default dashboard is http://127.0.0.1:20000/dashboard/. For a test without transfers, run `bash scripts/live-local.sh` instead. Press Ctrl+C to stop the foreground pool.

**Public addresses** — The dashboard and public API expose full connected mining addresses and confirmed recipients. Selecting a wallet opens My Miner. Inform miners before publishing a public instance. Never provide a seed or private key to this dashboard.

## Local development

See [WSL local testing](LOCAL-TEST.md). Run `bash scripts/test-local.sh` from a fresh checkout. Launch a real local mainnet pool with transfers disabled using `bash scripts/live-local.sh`. No production credentials are required.

For a read-only comparison of copied reward records and evidence use `bash scripts/reconcile-local.sh /path/to/shares.jsonl`. New reward records use feeRule 1. Keep a compatible ledger reader after new records have been committed. Differences shown in the report do not issue credits.

## Runtime compatibility

The pool and the isolated signer support `numen-runtime` spec **10400** with transaction version **2**. The previous **10300/1** pair remains supported for historical signatures, payment receipts and recovery. Other version combinations require review.

Upgrade the pool and signer together. See [v1.0.1 upgrade and validation](docs/VERSION-1.0.1.md) before restarting either service. Existing installations that already applied the 10400 hotfix can keep their current accounting data.

## Features

- Native Numen Proof of Scan support.
- POOL and SOLO mining.
- Share-weighted POOL reward distribution over the configured window.
- Independent POOL and SOLO commissions.
- Automatic NUMN payments.
- Fixed 10-minute payment periods.
- Variable difficulty (VarDiff).
- Canonical Rust-based share verification.
- Duplicate, invalid and stale share protection.
- Automatic recovery from node interruptions.
- RPC failover support.
- TCP and TLS Stratum connections.
- Isolated payout signer.
- Encrypted wallet storage.
- Duplicate payment prevention.
- Redis-backed storage.
- Public Numen mining pool directory.
- Real-time mining dashboard.
- Terminal-based installation and management; read-only public web dashboard.
- Encrypted backups and systemd support.

## Requirements

- Linux (Debian 13 recommended).
- Go 1.24.1 or newer compatible version.
- Rust and Cargo.
- Python 3.
- Redis.
- GCC and standard build tools.
- A synchronized Numen mainnet node.

The Numen node and mining pool can run on the same server.

## Installation

Install the required dependencies:

```bash
sudo apt update
sudo apt install -y git curl build-essential pkg-config libssl-dev golang-go python3 redis-server redis-tools util-linux age
```

Install Rust:

```bash
curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh -s -- -y
source "$HOME/.cargo/env"
```

Start Redis:

```bash
sudo systemctl enable --now redis-server
```

Download Numen Pool:

```bash
git clone https://github.com/numen-network/NumenPool.git
cd NumenPool
```

Run the installation wizard:

```bash
bash scripts/setup.sh
```

The wizard configures the pool, builds the required binaries, imports the reward wallet when automatic payouts are enabled. On Windows with WSL, `START-LOCAL.bat` opens this same wizard. On Linux or WSL, `bash scripts/setup-and-start.sh` runs setup and asks before starting the configured pool. Existing configuration is preserved. For isolated testing without transfers, use `bash scripts/live-local.sh` instead.

## Pool Configuration

The installation wizard requests the following settings:

| Setting | Description |
|---|---|
| Pool name | Name displayed on the dashboard |
| Reward address | Pool's NUMN reward wallet |
| Public hostname | Domain or IP address advertised to miners |
| POOL commission | Percentage deducted from POOL rewards |
| SOLO commission | Percentage deducted from SOLO rewards |
| Minimum POOL payout | Minimum balance required for POOL payments |
| Node RPC | Numen node RPC endpoint |
| Journal path | Persistent accounting journal |
| Daily signing limit | Maximum daily amount authorized by the signer |

For a node running on the same server, use:

```text
http://127.0.0.1:9944
```

The node's mining reward address must match the pool reward wallet.

Additional settings, including difficulty, connection limits, payout limits, wallet reserves and TLS configuration, are available in the configuration file.

```text
config.numen.json
```

See [config.numen.example.json](config.numen.example.json) for available configuration options.

## Start the Pool

```bash
bash scripts/start.sh
```

For persistent production operation with an isolated payout signer, use the supplied `scripts/install-private-service.sh` installer and review the deployment documentation.

Run offline tests before starting the services. The private setup can enable automatic payments. Check the active configuration and signer policy before using a funded wallet.

## Mining Connections

| Mode | Protocol | Default port |
|---|---|---:|
| POOL | TCP | 3032 |
| SOLO | TCP | 3033 |
| POOL | TLS | 3332 |
| SOLO | TLS | 3333 |
| Dashboard | HTTP | 20000 |

### POOL

```text
stratum+tcp://pool.example.com:3032
stratum+ssl://pool.example.com:3332
```

### SOLO

```text
stratum+tcp://pool.example.com:3033
stratum+ssl://pool.example.com:3333
```

Replace `pool.example.com` with your pool hostname.

TLS connections require certificate configuration. Public mining ports must be accessible through the server firewall.

### Mining Software

- [Numen Desktop Miner](https://github.com/numen-network/numen-desktop-miner)
- [Numen Web Miner](https://miner.numen-network.org/)
- [Numen CLI Miner](https://github.com/numen-network/numen-miner)

## Payment System

### POOL Mining

- Share-weighted POOL reward distribution over the configured window.
- Fixed 10-minute payment periods.
- Configurable commission and minimum payout.
- Multiple eligible block rewards are combined.
- Unpaid balances are preserved for future payments.

### SOLO Mining

- Each finalized block reward belongs to its finder, minus the SOLO commission.
- Payments become eligible 10 minutes after block discovery.
- No minimum payout requirement.
- Transaction fees are covered by the pool wallet.

Actual payments depend on blockchain finality, reward verification, signer availability and financial safety limits.

POOL and SOLO balances are accounted for separately.

## Pool directory

The public home page (`http://127.0.0.1:20000/`) lists seven known Numen mining
pools in compact responsive cards. Each shows its logo, mining mode, reward
method, website and known public explorer account. The local pool is shown
first and opens `/dashboard/`, with the same visual treatment as the other
pools. Names and the optional local logo come from configuration.
Pool commissions, minimum payouts and payment timing are intentionally not
listed: miners should review each operator's terms directly. Numen Network
does not officially endorse or recommend any pool. The three miner buttons
open the official Web Miner and GitHub release pages. Edit
`api/directory/index.html` and rebuild to update external pool details.
See [POOL-DIRECTORY-UPGRADE.md](POOL-DIRECTORY-UPGRADE.md) for deployment.

The JSON API index remains at `/api` and `/api/`; other existing JSON
public mining and accounting endpoints remain available. The former web management interface is removed.

## Dashboard

The public dashboard provides real-time mining statistics.

- Pool/network hashrate, network share, POOL/SOLO split, active miners/workers, and finalized blocks.
- Always-visible last block, last payment, payment amount and average network block time.
- Compact public net commission/fee card with 24h, 7d, 30d and all-time periods.
- Three activity tabs: Miners (hashrate descending), Blocks and Payments, each with ten rows per page.
- My Miner inside the Miners tab: enter an address or select a wallet in the miner/payment lists to open the same detail panel.
- Hashrate history and mining connection information with configuration-derived payout policies.
- Responsive light and dark designs.

Default local address:

```text
http://127.0.0.1:20000/dashboard/
```

## Terminal management

```bash
bash scripts/manage.sh
```

For existing installations, stop the pool and signer before setup. Select
repair/rebuild to preserve the active configuration; edit the private
`.env` and select reconfigure to change supported settings. Use
`bash scripts/configure.sh` to apply edited settings while stopped.
Restart by pressing Ctrl+C in the foreground pool terminal, then run
`bash scripts/start.sh`. For installed systemd services, stop both services
and follow the coordinated service installation procedure.

The old web interface and management endpoints are removed. On setup/start,
known obsolete local management credentials and the active legacy API
configuration field are removed automatically. Existing wallet, signer
budget, journal, payout receipts, and Redis records are not removed.
A pending settings draft blocks startup until reviewed offline. To apply a
reviewed draft explicitly, use `python3 scripts/apply-pending.py` while
both services are stopped, or archive the draft outside the installation
if it is not wanted. Do not erase journals or signer state.
Old offline backups are intentionally not rewritten.

The dashboard profit and loss card includes 24-hour, 7-day, 30-day and retained all-time
commission revenue, verified payout transaction fees and net amounts.
This is not full business profit: off-chain costs and untracked
transaction fees are excluded. When evidence is incomplete, the dashboard shows
the difference of reported amounts as a partial recorded net, not a final result.
Missing or invalid amounts remain unavailable.

## Security

Numen Pool uses an isolated payout signer, encrypted wallet storage, transaction reconciliation and configurable financial limits.

Never expose Redis or node RPC directly to the public internet.

Always preserve wallet files, accounting journals, Redis data and signer state when updating the pool.

Never publish private keys, recovery words or private configuration files.

## Testing

Run the complete test suite:

```bash
bash scripts/test-local.sh
```

Preview the directory and dashboard using synthetic mining data:

```bash
python3 scripts/preview-ui.py
```

```text
http://127.0.0.1:20800/
http://127.0.0.1:20800/dashboard/
```

Live mainnet payment verification and extended stability testing are required before accepting external miners.

## Documentation

- [Configuration Example](config.numen.example.json)
- [Runtime upgrade and diagnostics](docs/VERSION-1.0.1.md)
- [Version 1.0.0 Guide](docs/VERSION-1.0.0.md)
- [Stability Testing](docs/STABILITY-1.0.0.md)
- [Installation Scripts](scripts/)

## Numen Network

- Website: https://numen-network.org/
- Explorer: https://explorer.numen-network.org/
- Wallet: https://wallet.numen-network.org/
- GitHub: https://github.com/numen-network
- Telegram: https://t.me/numen_network

## License

MIT License.

The Go mining pool infrastructure derives from [Not Only Mining Pool](https://github.com/mining-pool/not-only-mining-pool), revision `528ce507d9882db633281460de4e84a424cefc15`.

Original license notices and verifier component licenses are retained.

---

**Numen Pool — Open-source POOL and SOLO mining infrastructure for Numen Network.**
