#!/usr/bin/env bash
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
cd "$(dirname "$0")/.."
export PATH="$HOME/.cargo/bin:/usr/local/go/bin:$HOME/go/bin:$PATH"
for dep in go cargo python3 redis-server redis-cli; do
  command -v "$dep" >/dev/null || { echo "Missing $dep — see LOCAL-TEST.md"; exit 1; }
done
mkdir -p bin
cargo build --manifest-path verifier/Cargo.toml --locked --release
install -m 0755 verifier/target/release/numen-poscan-verifier bin/numen-poscan-verifier
go build -mod=readonly -buildvcs=false -o bin/numen-pool ./cmd/numen-pool
exec python3 scripts/live-local.py
