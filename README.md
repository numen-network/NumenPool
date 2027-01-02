<p align="center">
  <img src="api/dashboard/numen-logo.svg" alt="Numen Pool" width="80"/>
</p>

# Numen Pool

**Open-source mining pool software for Numen Network (NUMN).**

Build your own **POOL (PPLNS)** and **SOLO** mining pool using Numen's Proof of Scan (`poscan-v1`) algorithm. Choose your pool name, commissions, reward wallet and payment policy with a simple installation wizard.

[Numen Network](https://numen-network.org/) · [Live pool example](https://pool.numen-network.org/dashboard/) · [Block explorer](https://explorer.numen-network.org/)

## Features

- **POOL and SOLO mining** with independent commissions, PPLNS rewards and variable difficulty (VarDiff).
- **Automatic NUMN payments** with 10-minute POOL cycles, optional daily low-balance payouts and separate SOLO payouts.
- **Live dashboard** with hashrate, workers, blocks, payments, wallet balances and light/dark themes.
- **Pool transparency** with recorded profit/loss for 24 hours, 7 days, 30 days and all-time history.
- **Reliable mining** with canonical Rust PoScan verification, duplicate/stale share protection, RPC failover and node recovery.
- **Secure payments** with encrypted wallet storage, isolated signing, chain receipt verification and signing limits.
- **Easy operation** with customizable branding, TCP/TLS Stratum, Redis storage, terminal management, systemd and encrypted backups.

## Installation

### Requirements

- Linux (Debian 13 recommended), or Ubuntu WSL on Windows.
- A synchronized, mining-enabled Numen mainnet node.
- Git, internet access and a writable Linux installation directory.

The setup script can install missing dependencies on Debian/Ubuntu. Use Go 1.24.1 or newer compatible version, current stable Rust/Cargo, Python 3, Redis and standard build tools.

### Quick start

```bash
git clone https://github.com/numen-network/NumenPool.git
cd NumenPool
bash scripts/setup.sh
```

The installation wizard asks for:

| Setting | Description |
| --- | --- |
| Pool identity | Name, public hostname and optional logo |
| Reward wallet | Public NUMN address matching the node's mining address |
| Commissions | POOL and SOLO fees |
| Payment policy | POOL minimum and optional daily minimum |
| Signer limit | Maximum daily signing amount |
| Node and storage | RPC address and journal path |

The node and pool can run on the same server. The typical private node RPC address is `http://127.0.0.1:9944`.

Setup checks the node and Redis, builds the software and imports the encrypted reward wallet when payouts are enabled. Review the configuration before starting; the private setup can enable real NUMN payments.

If you did not start the pool at the end of setup:

```bash
bash scripts/start.sh
```

Open the dashboard at **http://127.0.0.1:20000/dashboard/**.

**Windows:** Open `START-LOCAL.bat` with Ubuntu WSL installed and the synchronized node running. Use the Linux filesystem for secure wallet permissions. See [local testing](LOCAL-TEST.md).

## Mining and payments

| Mode | Reward | Payment eligibility |
| --- | --- | --- |
| **POOL** | Shared according to accepted work in the PPLNS window | Every 10 minutes, subject to the configured minimum |
| **Daily POOL** (optional) | Accumulated eligible POOL balance | Once daily at 00:00 UTC, using the configured daily minimum |
| **SOLO** | Verified block reward minus SOLO commission | At least 10 minutes after discovery and after finality; no normal POOL minimum |

For example, the operator can choose a normal minimum of **1 NUMN** and an optional daily minimum of **0.1 NUMN**. Actual payments depend on verified rewards, available funds, signing limits and chain finality. Unpaid balances are preserved.

### Connect your miners

| Mode | TCP | Optional TLS |
| --- | --- | --- |
| POOL | `stratum+tcp://pool.example.com:3032` | `stratum+ssl://pool.example.com:3332` |
| SOLO | `stratum+tcp://pool.example.com:3033` | `stratum+ssl://pool.example.com:3333` |

Replace `pool.example.com` with your hostname or public IP address. Configure certificates, listening addresses and firewall rules before exposing public mining ports.

**Mining software:**

- [Numen Desktop Miner](https://github.com/numen-network/numen-desktop-miner)
- [Numen Web Miner](https://miner.numen-network.org/)
- [Numen CLI Miner](https://github.com/numen-network/numen-miner)

## Dashboard

- Live pool/network hashrate, network share, miners, workers, hashrate history, last block and last payment.
- Miners, Blocks and Payments: 10 entries per page.
- My Miner: public wallet lookup, balances, workers and payments.
- Mining connection details, active payment settings and a public mining pool directory.

The profit/loss card shows recorded commissions minus verified payout transaction fees. Hosting and other untracked costs are excluded; incomplete results are marked. Public miner and confirmed payment recipient addresses are visible. Never enter wallet secrets in the dashboard.

## Pool management

```bash
bash scripts/manage.sh
```

For foreground operation, stop with Ctrl+C and restart with `bash scripts/start.sh`.

To change supported settings, stop the pool and signer, edit the private `.env` and run:

```bash
bash scripts/configure.sh
```

Setup can also repair/rebuild while preserving configuration.

### Production server

For a trusted installation at `/opt/numen-pool`, prepare a writable journal at `/var/lib/numen-pool/shares.jsonl` and select that path during setup.

Complete wallet setup but leave the foreground pool stopped. After reviewing the configuration and signer credentials, use the private systemd installer:

```bash
sudo bash scripts/install-private-service.sh /opt/numen-pool
sudo systemctl enable --now numen-signer numen-pool
```

Restart the pool:

```bash
sudo systemctl restart numen-pool
```

The active service configuration is `/etc/numen-pool/config.numen.json`. Signing-limit changes require matching the signer policy.

## Security and testing

- Keep node RPC, Redis, private keys and signer credentials private.
- Never upload `.env`, private configuration or wallet files to GitHub.
- Preserve all journals, Redis data, payout records and signer state during upgrades.
- Never run two pool/signing instances against the same wallet or journal.
- Verify payouts and stability in a controlled environment before opening the pool to the public.

Run local tests:

```bash
bash scripts/test-local.sh
```

Preview the dashboard with synthetic mining data:

```bash
python3 scripts/preview-ui.py
```

Open `http://127.0.0.1:20800/dashboard/`.

## Documentation

- [Configuration example](config.numen.example.json)
- [Local setup and testing](LOCAL-TEST.md)
- [Daily POOL payment policy](docs/VERSION-1.0.9.md)
- [Runtime compatibility and upgrades](docs/VERSION-1.0.1.md)
- [Stability testing](docs/STABILITY-1.0.0.md)

## License

[MIT License](LICENSE).

Based on [Not Only Mining Pool](https://github.com/mining-pool/not-only-mining-pool), revision `528ce507d9882db633281460de4e84a424cefc15`. Original license notices and verifier component licenses are retained.

---

[Website](https://numen-network.org/) · [Wallet](https://wallet.numen-network.org/) · [GitHub](https://github.com/numen-network) · [Telegram](https://t.me/numen_network)

**Numen Pool — Open-source mining infrastructure for Numen Network.**
