#!/usr/bin/env bash
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
cd "$(dirname "$0")/.."
mkdir -p bin
go mod download github.com/ChainSafe/go-schnorrkel github.com/tyler-smith/go-bip39
cargo test --manifest-path verifier/Cargo.toml --locked --release -p poscan --test golden
cargo build --manifest-path verifier/Cargo.toml --locked --release
install -m 0755 verifier/target/release/numen-poscan-verifier bin/numen-poscan-verifier
NUMEN_VERIFIER_TEST="$PWD/bin/numen-poscan-verifier" go test ./engine/numen ./stratum ./pool ./storage ./api ./internal/numenpayout ./cmd/numen-payout-signer
go build -buildvcs=false -o bin/numen-pool ./cmd/numen-pool
go build -buildvcs=false -o bin/numen-payout-signer ./cmd/numen-payout-signer
echo "Built pool, canonical verifier and separate payout signer"
