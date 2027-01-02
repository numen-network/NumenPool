> Historical release documentation. The web management interface was removed in v2.0.0. See the current README for installation and terminal management.

# Numen Pool v1.0.0 — Stability preview

## Changes

Based on the fixed-payment-cycles release. SOLO/POOL accounting, payout cycles, dashboard, signer safety limits, journals and Redis data were preserved. Payout changes in this release concerned logging only.

- When RPC temporarily cannot provide trustworthy work, TCP sessions are retained. No new work is published until verifiable work becomes available. Submissions for previous chain heads receive a neutral rejection without rewards or ban penalties. Ordinary timeouts, flood limits, TLS and ban checks still apply; a prolonged outage or client disconnect may require reconnection.
- When the node recovers, valid mining.notify work is sent on the same socket. New clients can also wait after passing subscription and identity checks.
- VarDiff sampling restarts following an outage so downtime is not mistaken for low hashrate. Assigned difficulty and the calculated next target are retained; earlier template targets are unchanged.
- Short reconnections can reuse a difficulty proven by the last valid share using a five-minute, 10,000-entry in-memory cache. Worker, source IP, port, SOLO/POOL mode and port VarDiff settings must match. A new connection receives a new extranonce and job assignments. The cache is not a source of accounting or verification and is cleared on restart.
- Routine work, successful share, VarDiff and stale-share logs use DEBUG. Verifier-unavailable warnings are limited to one per 30 seconds. Node outages, recovery, actual invalid shares, payments and errors remain visible. SSE, Redis counters and durable share journals are unchanged.
- Reward logs include mode, gross reward, commission and beneficiary count. Payout logs include mode, recipient count and total atomic amount. A payment is recorded as finalized only after chain receipt verification.

## Tests run for this historical release

Go 1.24.1:
- go vet ./...
- go test -count=1 ./...
- go test -race -count=1 ./... (including TCP load and canonical accounting tests)
- go build -buildvcs=false ./...
- Real loopback TCP with canonical PoScan verification: offline rejection, stale rejection after a new chain head, fresh share accepted on the same session; Redis-compatible counters recorded only two valid shares and one duplicate.
- Eight sessions, three rounds, 192 canonical valid shares and 24 duplicate rejections; durable journal and isolated miniredis counters matched.
- SOLO discovery + 600 seconds, POOL 600-second cycles from process startup, empty cycles, multi-block allocation, separate modes for the same wallet, delayed finality and restarts passed.
- 100/500/1000 concurrent real TCP connections with five 500 ms outages per group, 8,000 neutral rejections and 8,000 successful submissions after recovery. Connections were retained and released after each group. Latency measurements apply only to the loopback environment.
- Integrated soak loop passed a two-second smoke test with 10 sessions.

The canonical Rust verifier used a previously built binary whose Rust source matched this release. A fresh Rust build, real Redis server test and live-chain payout test were not run in that environment. Verification was simulated for the 100–1000 connection load test; this was not a measurement of 1,000 production GPUs. The 24/48-hour soak was not completed and should be run on production-class hardware.

## Operator tests

Preserve private configuration, encrypted signer files, journals, payout ledgers and Redis data before upgrading. Do not run two versions against the same data or reset the wallet/accounting during setup. Follow the current README and applicable upgrade instructions.

Short connection load test (no wallet, signer or real node required):
```bash
NUMEN_LOAD_SIZES=100,500,1000 NUMEN_LOAD_ROUNDS=5 bash scripts/load-test.sh
```

24- or 48-hour outage/recovery test with 1,000 loopback sessions:
```bash
NUMEN_LOAD_SIZES=1000 bash scripts/stability-soak.sh 24
# Or run a separate 48-hour test:
NUMEN_LOAD_SIZES=1000 bash scripts/stability-soak.sh 48
```

This simulates a 500 ms outage every 30 seconds and writes timestamped reports under test-results. No real mining or transfers occur. Ensure sufficient CPU, RAM and file descriptor limits.

Canonical verifier plus isolated real Redis accounting load:
```bash
bash scripts/accounting-load.sh
NUMEN_ACCOUNTING_SECONDS=86400 bash scripts/accounting-load.sh soak
```

Requires redis-server, redis-cli and a built verifier. Before a public release, compare separate SOLO/POOL receipts and final amounts with a small, controlled mainnet team. Previous signer safety and release gates remained in effect.
