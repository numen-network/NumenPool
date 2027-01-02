# Numen Pool v2.0.0 — dashboard refresh

This source archive is based on the v2.0.0 terminal-management (adminless) release.
Only dashboard assets, UI preview/test scripts, and documentation have changed.
Wallet, signer, payment, accounting, Redis, and node integration code is unchanged.

## Dashboard
- Compact overview including pool/network hashrate, network share, POOL/SOLO split,
  active miners/workers/connections, finalized block count, last block, last
  payment and its amount, and average block time.
- Public recorded net result card with 24h, 7d, 30d and all-time choices. The
  card subtracts verified payout transaction fees from recorded commissions,
  excludes off-chain or untracked expenses. Incomplete but valid reported
  amounts display as a partial recorded difference, clearly not a final net.
  Missing/invalid amounts remain unavailable. All time is limited to retained records.
- Only Miners, Blocks and Payments tabs; ten entries per page. Miners are
  sorted by hashrate descending. The wallet-detail panel opens in Miners from
  either a manual address query or a wallet link in either public table.
- Start mining shows configured fees, addresses and payout policies; the
  separate Guide and Stats views are removed.

## Updating an existing installation
Stop the pool first. Copy only api/dashboard/index.html, style.css and app.js
from this archive into the existing installation. Preserve active configuration,
wallet, signer budget, accounting journals, Redis data, and all other local
state. Rebuild the pool executable with:
```bash
go build -buildvcs=false -o bin/numen-pool ./cmd/numen-pool
bash scripts/start.sh
```
For a fresh installation use `bash scripts/setup.sh` on the Linux filesystem.

## Validation
- Go 1.24.1: `go test -count=1 ./...` passed.
- Pool executable build passed.
- Dashboard JavaScript syntax and unique HTML IDs checked.
- Chromium browser regressions passed: dashboard/live events, 411 connected
  miners, blocks/payments pagination, wallet detail, four profit/loss periods,
  payout policy, and responsive layouts.
- Synthetic browser fixtures only; live mainnet mining and transfers were not
  exercised for this dashboard refresh. No wallet or production state is
  included in this archive.

## Dashboard hotfix validation
- Dependency-free JavaScript calculation/render test passed, including exact
  atomic arithmetic, partial positive/negative/zero values, bad data and API errors.
- Updated Chromium earnings/insights regression passed. No backend changes.
