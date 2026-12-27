# Numen Pool v1.0.0 — installation preview

Open-source POOL and SOLO mining pool for Numen Network (NUMN, Proof of Scan / poscan-v1). Live mainnet payout confirmation and extended operation remain required before accepting external miners.

## Connection stability update

Temporary node-work suspension now retains miner sockets, recovers on the
same connection, and rejects stale/unavailable work without credit or ban.
VarDiff resumes with a fresh measurement window and a bounded five-minute
reconnect hint (same worker, source IP, port, mode and settings). Routine
share/job logging is DEBUG; verified payment logs include payout mode.
The fixed 10-minute SOLO/POOL payment rules are unchanged. See
[stability test results and 24/48-hour soak instructions](docs/STABILITY-1.0.0.md).

## Visual review first

Run `python3 scripts/preview-ui.py` and open `http://127.0.0.1:20800/dashboard/` or `http://127.0.0.1:20800/admin`. This local synthetic preview does not read configuration or move funds. It includes 324 synthetic POOL miners and 87 synthetic SOLO miners to exercise the connected-miner table. See the 1.0.0 candidate guide for security limitations.

## Connected miners

The public dashboard shows one page at a time (10 rows by default; 25 or 50 optional). POOL and SOLO are separate tabs with their own connected wallet counts, five-minute accepted-share hashrate and finalized reward allocations. A wallet connected in both modes appears in both tabs; each tab aggregates its workers. Share percentages use the selected mode's full five-minute accepted-work total, so recently disconnected miners can account for some of that total. Rewards are earned allocations, not finalized transfers or spendable balances.

The read-only endpoint `/api/connected-miners?mode=pool&page=1&limit=10&sort=hashrate&order=desc` returns a selected page plus both mode summaries. The optional `q` filters visible masked addresses or an exact full wallet address; responses never include full valid wallet addresses. Sort by `hashrate`, `connected` (connection duration), or `reward`. Pages are one-based and clamped to the last available page. Shared snapshots are cached for ten seconds; the dashboard refreshes every fifteen seconds without resetting the selected mode, filters or page. Redis queries are pipelined in bounded batches.

Tests: `go test ./api ./storage` covers the 411-wallet fixture and shared cache. Optional browser check (Playwright + Chromium installed): `python3 scripts/test_connected_miners_browser.py`. Set `CHROMIUM` to your Chromium executable if not at /usr/bin/chromium.

## Fixed POOL payment periods

The first POOL period closes exactly 600 seconds after the pool service starts; subsequent periods close at startup + 1200, +1800 seconds, etc. This schedule is independent of SOLO, RPC delay, successful payments and empty periods. A block found at the exact closing timestamp belongs to the following period. New POOL payout intents identify the closed-period cutoff and may debit only finalized, evidence-verified POOL credit discovered before that cutoff. Historical mode-tagged intents without a cutoff retain their original interpretation.

Each finalized POOL block keeps the existing verified POOL work-window (PPLNS) distribution and immutable commission policy. If multiple POOL blocks are found in a period, their net per-wallet allocations are added exactly in atomic units. An empty period creates no new reward or payment; SOLO balances are never available to POOL. The configured POOL minimum and per-wallet overrides still apply. Unpaid entitlements from earlier periods remain owed, including small sub-threshold balances or blocks awaiting finality. Once eligible, overdue earlier-period entitlements may be paid even during an otherwise empty later period. Multiple capped batches drain a closed period sequentially, without waiting for another ten-minute boundary between batches; new-period credits must wait for its cutoff. A restart starts a new ten-minute clock without resetting the reward ledger or existing transaction reservations.

Both modes share one signer and a single safe nonce stream; finality, fee caps, daily signing limits, wallet reserves and unresolved transactions can delay actual transfers. The interval is no longer configurable in Admin or the setup wizard; legacy interval settings are interpreted as 600 seconds. Keep accurate server time.

## SOLO payment policy

Each finalized, evidence-verified SOLO block credits only its actual finder wallet. The immutable SOLO fee policy at discovery determines commission (integer atomic units); the entire remaining net reward is sent to that wallet in a dedicated transaction. Transaction fees are paid from the pool wallet, not deducted again from the miner. A block is eligible at **discovery time + 600 seconds**, never earlier; the POOL minimum/override and fixed POOL payment cycle do not apply to SOLO. The scheduler checks SOLO every 15 seconds. Time to signed submission and final chain confirmation can be longer due to finality, evidence availability, signer, reserve, fee limits, batch/daily caps, RPC or a previous unresolved transfer. A full SOLO reward must fit the configured cap; it is never silently split. The reward wallet's own credits do not generate self-transfers.

New immutable payout intents record the mode, creation time, and (for SOLO) the exact source block. Paid and unresolved transfers debit only the relevant mode. POOL retains its own minimum threshold and fixed startup-anchored cycle, while both modes safely share one signer/wallet nonce stream. An unresolved transaction is always reconciled before signing another; no concurrent transactions or duplicate payouts are allowed. Legacy signed intents without mode metadata are reconciled against chain evidence/expiry without rebroadcasting. Historical debits are attributed only when the mode split is unambiguous at the original signed birth height. A partial historical mixed-mode transfer with ambiguous allocation enters review and stops new automatic payments rather than guessing. Do not delete/modify journals or downgrade the executable after mode-tagged payouts. Back up the full existing journal, evidence, accounting, configuration and signer material securely before upgrading. Do not reset Redis or ledger balances for an upgrade.

The public recent payment list labels new confirmed POOL/SOLO transfers; old receipts without mode metadata remain unlabeled. The ten-minute rule is tested with deterministic time boundaries and mock chain/signer receipts; live mainnet confirmation must still be verified before public deployment.

## Quick start (local testing only)

On Linux or WSL, install Go 1.24.1, Rust/Cargo, a C compiler, Python 3, Bash, Redis and age. Start a synchronized Numen node with its mining reward address set to the pool wallet. Keep RPC and Redis private.

```bash
bash scripts/setup.sh
bash scripts/start.sh
```

The wizard asks for pool branding, reward address, public hostname, separate POOL/SOLO fees, POOL minimum payout, RPC, journal, and daily signing limit. It builds the binaries and imports the wallet locally. The public hostname is advertised in connection instructions; it does not expose listeners. Default dashboard: http://localhost:20000/dashboard/; POOL 3032, SOLO 3033. Configure TLS and firewall separately before public deployment. See `deploy/` and existing service scripts.

Use Admin Settings to save financial changes for activation by the coordinated launcher. Existing fee policies remain immutable and versioned. The active JSON is authoritative; startup exports its private .env mirror. Explicit offline .env edits can be imported with `bash scripts/configure.sh`. Keep `disablePayment: true` (legacy payments disabled); native payments use `numen.payouts.enabled`. Never share seed, passphrase, `.env`, local configuration, wallet files, journals or backups.

## RPC discovery (Linux and Windows/WSL)

Keep the default `http://127.0.0.1:9944` for a node on the same Linux server. No proxy is needed. In WSL, if that local port (or an existing configured legacy port 19944) is unreachable, setup checks the private Windows gateway at port 9944 with the correct Host header. Startup automatically starts a bounded loopback-only relay on the configured port and stops it with the pool. The active JSON and .env keep the same RPC URL. A wrong chain or reward wallet is rejected, not bypassed. Start the node with its mining wallet set to the configured pool reward address, and wait until synced.

If Windows localhost is not yet reachable from WSL, elevate Windows PowerShell and run `scripts/setup-wsl-rpc.ps1` from the extracted source directory (or its Windows-accessible path, obtained in WSL with `wslpath -w "$PWD/scripts/setup-wsl-rpc.ps1"`). This one-time host-side step requires Windows administrator permission; it creates only a WSL-adapter port proxy and a firewall rule for the current WSL guest IP, not a public RPC listener. Rerun it if the guest IP changes. It refuses conflicting rules instead of replacing them. The Linux setup never modifies Windows firewall settings. WSL with working localhost access requires none of this. The standalone systemd deployment assumes a directly reachable local Linux node; it does not launch the WSL relay.

If the configured local RPC port is wrong, stop the pool and run `python3 scripts/private-config.py repair-rpc`. The replacement is verified before saving and does not alter wallet, accounting, journal or Redis settings. If setup is interrupted, rerun it in the same extracted directory. Existing configuration, wallet and journal are retained. Redis must be running; the wizard checks the configured database without deleting or resetting anything. For a fresh install, extract the archive, enter the extracted directory, and run setup. Run `bash scripts/start.sh` to launch.

## Upgrade from RC16 / RC17

Extract into a new directory. Stop the old pool before starting the new one. Back up Redis, journal and associated accounting files, encrypted wallet and configuration. Preserve the existing reward address, genesis, accounting policy and journal path. Copy local configuration and secrets privately; update verifier and signer socket paths to the new directory. Do not run both versions against the same journal or Redis. Do not rerun setup against an existing funded installation without checking its settings.

## Tests

```bash
export NUMEN_LOAD_SIZES=100,500,1000,5000
bash test-all.sh
```

The suite builds the three binaries and exercises Rust, Go, race checks, Redis, canonical verifier, accounting and connection load. Connection load is not equivalent to real mining load. No live payouts are sent by the test suite. See `docs/RC9-NOTES.md` and historical notes for limitations.

## License

MIT. The Go infrastructure derives from [Not Only Mining Pool](https://github.com/mining-pool/not-only-mining-pool), revision 528ce507d9882db633281460de4e84a424cefc15. Original license and verifier component licenses are retained.

### Daily payout safety limit

The setup wizard accepts 0–172800 NUMN (default 172800). Zero disables the daily cap, not the per-batch limit or other signer checks. The UTC budget records signed amounts, including failed broadcasts. A nonzero limit must be at least the minimum payout. Keep existing accounting and encrypted wallet files when upgrading. The wizard checks live RPC genesis, synchronization and mining reward address before building. The launcher repeats these checks before opening the signer.

### RC14 live shares
Anonymous accepted shares are captured after canonical verification and durable journal acceptance. `/api/live/shares` returns a rolling 60-second in-memory window, capped at 2,048 points per mode. Quality is the integer network target divided by the verified hash, capped at 100%. The dashboard polls once per second while visible; no SSE or persistent share log is included. Restart clears this display-only history. Existing block animations remain unchanged.

### Live telemetry
`/api/live/events` streams anonymous snapshots once per second using SSE (maximum 32 simultaneous streams). The dashboard reconnects automatically and closes its stream when hidden. Share Log aggregates engine submission outcomes independently of the capped plot points for the last 300 seconds in memory; stale and unavailable outcomes are separate from rejected shares. Data resets on restart. Protocol failures before engine submission are not included. Reverse proxies must disable buffering for this endpoint and allow streaming responses. `/api/live/shares` remains available for diagnostics.

See [1.0.0 interface and security candidate guide](docs/VERSION-1.0.0.md) for the complete upgrade, financial settings, rotation and verification details.
