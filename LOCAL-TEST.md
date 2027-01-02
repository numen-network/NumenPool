# Numen Pool v2.0.0 local testing

On Windows, extract the folder and run `bash scripts/live-local.sh` from WSL for isolated testing. **START-LOCAL.bat** instead opens the configurable pool setup wizard and can enable real payments. Use your existing Ubuntu WSL installation. Leave the Windows node running with a mining reward address configured. No SSH or remote pool API is used. The first build may download Go and Rust dependencies.

## Local mainnet pool

Use a synchronized mining-enabled node and run `bash scripts/live-local.sh` from WSL. The script checks ports 9944 and 19944 and, if needed, Windows localhost:9944 via Windows curl.exe, without modifying firewall rules. Confirm the public block reward address by typing YES. Never enter wallet secrets. Real blocks can be submitted to mainnet. Transfers are disabled. Use your own devices only.

Open http://127.0.0.1:20000/dashboard/. Connect miners to 127.0.0.1 on port 3032 for POOL or 3033 for SOLO. The local accounting fee is 1%. Test records persist under ~/.local/state/numen-pool-local/ per wallet. A separate Redis instance runs on 16379. Ctrl+C stops the local pool and this Redis process. Keep test data separate from production.

## Automated tests

Use Go 1.24.1 or compatible, Rust with Cargo and Clippy, Python 3 and Redis. On Ubuntu install missing dependencies with the following commands.

```bash
sudo apt-get update
sudo apt-get install -y unzip build-essential python3 age redis-server redis-tools
rustup component add clippy
bash scripts/test-local.sh
```

The local suite uses temporary services. For browser regression tests install Playwright and Chromium, then set NUMEN_UI_TESTS=1 and CHROMIUM to the executable path. The synthetic design preview is available separately with `python3 scripts/preview-ui.py` on port 20800.

Use `bash scripts/reconcile-local.sh "$HOME/numen-copy/shares.jsonl"` on an isolated copy for fee reconciliation. Optional local node observation uses `NUMEN_OBSERVE_LOCAL_FEES=1 go test -v -count=1 ./engine/numen -run '^TestLocalFeeObservation$'`. See README.md for the setup wizard and private deployment.
