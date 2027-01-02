> Historical release documentation. The web management interface and its setup commands were removed in v2.0.0; see the current README for terminal management.

# Numen Pool 1.0.4

## Local workflow

Extract to a new Linux directory. Use `bash scripts/test-local.sh` to check the toolchain and run the suite. Set `NUMEN_UI_TESTS=1` with Python Playwright and a Chromium executable in `CHROMIUM` for four browser suites. The Stratum tests use synthetic work. The separate 10,000-socket test uses one server and one load process on loopback. It checks subscription, authorization, concurrent worker count and receipt of a second work notification. This does not establish a production capacity or change the configured connection limits.

For a synthetic read-only preview run `python3 scripts/preview-ui.py` or `docker compose up --build preview`. Open [Dashboard](http://127.0.0.1:20800/dashboard/) and [Admin](http://127.0.0.1:20800/admin/). Only the preview container uses the container binding flag. Keep its published port on loopback. Run `docker compose --profile test run --rm --build tests` for an isolated build and local test suite. Compose does not run a production signer, node or funded pool.

Run `python3 scripts/release.py --stage ../NumenPool-v1.0.3` in a fresh sibling checkout to build and test without migrating private data. The old configuration remains in the old installation. No service replacement occurs. Optional `python3 scripts/release.py --check` reads the latest published stable GitHub release. Set `NUMEN_CHECK_RELEASE=1` to request this on each local test run. No executable or archive is downloaded by the checker.

## API additions

All monetary values are decimal strings in 10^-18 NUMN. Avoid conversion to floating point.

| Method and path | Purpose |
|---|---|
| GET /api/accounting | Gross commission for trailing 24 hours, 7 and 30 days by discovery time, verified historical fee difference, unresolved event count and runtime probe freshness. |
| GET /api/accounting/miner/{wallet} | 30 UTC calendar days including today, split by mode. Returns up to 20 latest finalized discovered heights and unpaid POOL and SOLO balances when attributable. |
| GET /admin-api/finance | Accounting snapshot, signed net commission, floor mean batch cost, evidence coverage and allocation check. |
| GET /admin-api/operations | In-memory counters, other session expiry times, rolling RPC statistics, node health and host resources. |
| POST /admin-api/operations/revoke | Revokes all sessions except the caller. Requires session cookie, matching origin and X-CSRF-Token. |
| GET /admin-api/maintenance | Active Stratum certificate expiry times and the latest verified backup-service timestamp if available. |

Administrative routes require authentication. No session IDs, RPC URLs, wallet keys or client addresses are returned by operations. The median and p95 cover the latest 128 successful RPC calls across endpoints. Admission and disconnect figures are process totals. EOF includes sockets closed by the server. CPU is a Linux host interval sample and appears after the second read. The filesystem sample is for the working directory. Backup service success means that the stored ciphertext MAC was checked again after writing. Regular restore drills remain necessary.

## Accounting and runtime

Net commission is cumulative pool plus solo plus unclassified commission minus actual finalized payout costs. Any missing batch cost suppresses the net figure. Hosting costs are excluded. The ledger check compares gross with allocation plus commission and allocation with paid plus outstanding plus held plus self-credit. It complements the separate wallet balance check.

On startup, old rule-zero records with review events are replayed under their original rule and compared with rule one using the same immutable evidence. Differences are gross, reported separately and never reallocated. Retain a compatible reader for rule-one records. The seven-day POOL estimate uses seven complete UTC days, counting absent days as zero. It excludes SOLO, rounds up to whole days and cannot predict the payout time.

A stale runtime probe over 180 seconds blocks creation of new payout intents. Existing pending transfers retain their receipt reconciliation path. Runtime and metadata changes are compared between consecutive valid samples in memory. Unsupported schemas still require review. The existing miner endpoint preflight remains active during the five-second primary cooldown. Payout RPC selection is independent.

Redis TLS now requires a valid trust chain and a matching host. Install the private CA in the operating system trust store before using a private Redis certificate. Plain local Redis settings are unchanged. VarDiff proportional changes are bounded to half or twice the current difficulty per retarget, subject to configured bounds.

Keep credentials, snapshots, active journals and keys outside any public checkout. This build was designed for local validation. Real transfers, a prolonged soak, production TLS rollover and external operator review are separate acceptance steps.
