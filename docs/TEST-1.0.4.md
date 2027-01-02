> Historical release documentation. The web management interface and its setup commands were removed in v2.0.0; see the current README for terminal management.

# Local verification of 1.0.4

Linux amd64, Go 1.24.1, Rust 1.101.0. Tested with an isolated Redis instance and synthetic Stratum clients. No production services, wallets or private journals were used.

Run `bash scripts/test-local.sh` for the core suite. Add `NUMEN_UI_TESTS=1` with Playwright and Chromium for web tests.

- Go package tests, race detector, vet, repeated subsystem checks and Rust workspace tests and Clippy passed. The golden vector regeneration test stayed ignored.
- Backup encryption, tamper checks and Redis restore tests passed.
- The 5,000-session local outage exercise retained 5,000 connections and observed 5,000 recovered submissions. Notification p95 was 12.58 ms in one run.
- The separate 10,000-session exercise counted 10,000 simultaneous authorized workers and received the subsequent notification at every client.
- Accounting load and verifier pressure checks passed.
- All four browser suites passed using synthetic data, including a 411-miner list, admin sessions and finance metrics, desktop and mobile layouts.
- The three historical fee examples reproduced an uncredited difference of 6428547278000000 atomic units in simulated events. No funds moved.

These results do not cover real-world sustained throughput, mainnet settlement, live failover, external GitHub availability, container execution or a production security audit. Do not raise connection limits on the basis of the local exercise alone.
