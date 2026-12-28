# Numen Pool

Numen Pool is an open-source mining pool for Numen Network (NUMN), supporting POOL and SOLO mining through the Proof of Scan (`poscan-v1`) algorithm.

## Features

- Native Numen Proof of Scan support.
- POOL and SOLO mining.
- PPLNS reward distribution.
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
- Administration panel with optional two-factor authentication.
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

The wizard configures the pool, builds the required binaries, imports the reward wallet and creates the administrator account.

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

Keep automatic payments disabled during initial testing.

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

- PPLNS reward distribution.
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
endpoints and the separate admin interface are unchanged.

## Dashboard

The public dashboard provides real-time mining statistics.

- Network and pool hashrate.
- Connected miners.
- Separate POOL and SOLO statistics.
- Block history.
- Pool effort and luck.
- Recent payments.
- Reward allocations.
- Live share activity.
- Mining connection information.

Default local address:

```text
http://127.0.0.1:20000/dashboard/
```

## Admin Panel

The administration panel provides pool configuration and management.

- Pool branding.
- POOL and SOLO commission settings.
- Minimum payout settings.
- Financial configuration.
- Wallet management.
- Payment and accounting information.
- Password authentication.
- Optional TOTP two-factor authentication.

Default local address:

```text
http://127.0.0.1:20000/admin
```

Keep the administration panel private. Financial changes may require coordinated activation with the payout signer.

## Security

Numen Pool uses an isolated payout signer, encrypted wallet storage, transaction reconciliation and configurable financial limits.

Never expose Redis, node RPC or administrator endpoints directly to the public internet.

Always preserve wallet files, accounting journals, Redis data and signer state when updating the pool.

Never publish private keys, recovery words or private configuration files.

## Testing

Run the complete test suite:

```bash
bash test-all.sh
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
