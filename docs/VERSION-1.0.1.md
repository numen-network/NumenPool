> Historical release documentation. The web management interface and its setup commands were removed in v2.0.0; see the current README for terminal management.

# Numen Pool v1.0.1

## Runtime upgrade

The pool and signer accept the following exact version pairs for Numen native payments.

| Runtime name | Spec version | Transaction version | Use |
|---|---:|---:|---|
| numen-runtime | 10300 | 1 | Previous runtime and historical verification |
| numen-runtime | 10400 | 2 | Upgraded runtime |

The pool selects the transaction version from the node. Each historical payment uses the runtime at the parent of its inclusion block. An intent signed under one version pair cannot be relayed as a payment under the other. Unknown combinations remain under review.

Reward accounting reads the finalization deposit to the block author from SCALE events. Under the current split, a 40 NUMN total reward has a 20 NUMN mining component. The pool uses the actual verified author deposit. It does not credit the full issuance or assume a fixed future mining reward. The POOL or SOLO commission then applies under the block's recorded policy.

## Existing operators

1. Preserve the current config, reward address, journal and its evidence and accounting directories, Redis data, signer budget, encrypted wallet and recovery material. Check for unresolved batches and confirm the signer is dedicated to this pool.
2. Work in a clean checkout outside the running service directory. Build and test with the commands below. Keep the current service running during these checks.
3. For a synchronized local mainnet RPC on port 9944, run the optional live probe. It checks chain identity, the finalized header, execution runtime, metadata v14, payout call shape and the author deposit. It neither signs nor sends a payment.
4. Stop the pool first and then the signer. Install the matching binaries from bin/ at the executable paths configured in the service units. Preserve ownership, permissions, wallet and journal paths. Start the signer first, then the pool. Never run two instances against the same wallet or journal.
5. Review the accounting API and logs. The pool rechecks eligible finalized blocks missing from its ledger. Do not replay transfers manually or delete existing receipts. A node lacking historical state may need archived evidence to resolve older blocks.

Operators already running the 10400 hotfix do not need to reapply the hotfix or reset their ledger. Deploy this release through the usual upgrade process to receive the additional API, UI and monitoring changes.

## Validation

Run the complete local suite in a clean source directory with Go, Rust, Clippy, Python 3.12, Redis tools, age, Node.js and a C toolchain installed.

```bash
bash test-all.sh
```

Run the optional read-only mainnet check separately.

```bash
NUMEN_CHECK_10400=1 go test -count=1 -v ./engine/numen -run '^TestLocal10400Probe$'
```

Expected values for an upgraded node include spec 10400, tx 2, stage complete and schema ready. The sample reward is logged in atomic units and remains dynamic.

## Monitoring and payment confirmation

- GET /api/accounting exposes runtimeSpecVersion and runtimeTransactionVersion together. The admin overview displays the pair, schema status and payment status. The optional exporter exposes numen_runtime_spec and numen_runtime_transaction_version.
- Check runtimeStatus, payoutCallReady, reviewBlocks and pendingPaymentBatches. A successful probe does not prove a transfer finalized. Confirm the finalized receipt and exact recipient transfer events on the canonical chain.
- A POOL restart starts a fresh ten-minute round. eligibleMiners can remain zero until the first round closes. SOLO maturity is independent.
- The signer and pool retain the existing fee caps, nonce checks, preflight dry run and finality checks. If a dry run fails or an old intent remains unresolved, inspect service logs and pending receipts before making further changes.

## Release checks

Run the optional browser tests against local synthetic data with Playwright and a Chromium executable. Set CHROMIUM if the browser is outside /usr/bin/chromium. The standalone chart test requires @napi-rs/canvas.

```bash
python3 scripts/test_dashboard_browser.py
python3 scripts/test_connected_miners_browser.py
node scripts/test_dashboard_canvas.js
```
