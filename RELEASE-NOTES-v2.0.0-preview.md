# v2.0.0 — terminal management cleanup

This source revision replaces the integration preview. The web management interface, API, authentication/session storage, TOTP, credential setup, host metrics collected exclusively for that interface, and related assets have been removed. Retired paths return 404. Tests now verify retired routes, configuration redaction, and public accounting privacy instead of requiring the former interface. Historical release notes are marked as such.

## Installation and migration

Run `bash scripts/setup.sh` on Debian/Ubuntu/WSL with a synchronized Numen node. Windows users can open START-LOCAL.bat. Existing installations: stop the pool and signer, and back up the project, any external journal, and Redis before replacing source. Setup preserves configuration by default. Option 2 applies edited .env settings. `bash scripts/manage.sh` provides foreground start, setup, accounting and checks. Ctrl+C then `bash scripts/start.sh` restarts the foreground pool.

Setup/start removes the obsolete active configuration field and known local credential files. The service installer removes its known old deployed credentials. Existing historical backups are not modified. A pending settings draft requires review instead of automatic activation. No wallet, accounting journal, signer budget, payment receipt, or Redis data is erased.

Public Stats includes rolling 24h/7d/30d and retained all-time commission less verified paid-batch fees. Missing or unresolved evidence suppresses net values. This is not full business profit; failed or otherwise untracked transaction fees and off-chain expenses are not fully tracked. Existing accounting journal remains authoritative. No new historical recovery mechanism.

## Validation

Go 1.24.1: unit suite, race suite, vet, dependency tidy and pool/signer build checked. Standard offline tests do not run the opt-in canonical verifier, live mainnet, load/soak or production payout scenarios. Python migration, configuration, RPC preflight, pending settings, monitor, readiness, release and backup tests checked (one backup case skipped without the required tool). JavaScript and shell syntax checked. Browser suites updated, but Chromium could not start in the execution environment (browser binary missing). Rust toolchain and live mainnet validation remain required on the test machine. Not a production release.
