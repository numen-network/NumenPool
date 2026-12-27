#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
umask 077
mkdir -p test-results
exec > >(tee test-results/v0.9.0.log) 2>&1
trap 'echo "FAIL at line $LINENO"' ERR
bash scripts/test-preflight.sh
go version
cargo --version
go mod download
go mod verify
go mod tidy -diff
cargo test --manifest-path verifier/Cargo.toml --locked --workspace --release
cargo clippy --manifest-path verifier/Cargo.toml --locked --workspace --all-targets --release -- -D warnings
bash scripts/build-numen.sh
export NUMEN_VERIFIER_TEST="$PWD/bin/numen-poscan-verifier"
test -x "$NUMEN_VERIFIER_TEST"
go test -count=1 -cover ./...
go test -race -count=1 ./...
go vet ./...
go test -count=5 ./storage ./stratum ./engine/numen ./api ./internal/numenpayout
for f in scripts/*.sh test-all.sh; do bash -n "$f"; done
python3 -m py_compile scripts/*.py
python3 scripts/test_monitor.py
python3 scripts/test_rpc_preflight.py
python3 scripts/test_private_config.py
python3 scripts/test_pending_settings.py
python3 scripts/test_backup.py -v
python3 scripts/test_redis_backup.py -v
bash scripts/load-test.sh
bash scripts/accounting-load.sh
go test -count=1 -v ./engine/numen -run '^TestCanonicalVerifierPressure$'
if command -v node >/dev/null; then node --check api/dashboard/admin.js; node --check api/dashboard/app.js; fi
for f in numen-pool numen-payout-signer numen-poscan-verifier; do test -x "bin/$f"; done
go list -buildvcs=false -deps ./cmd/numen-pool >test-results/dependencies.txt
test "$(grep '^github.com/numen-network/numen-pool/engine/' test-results/dependencies.txt)" = "github.com/numen-network/numen-pool/engine/numen"
echo 'PASS — Numen Pool v0.9.0'
