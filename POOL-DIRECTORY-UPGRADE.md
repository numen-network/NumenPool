> **Directory-only instructions for v1.0.0.** For the 10400/2 upgrade, follow [v1.0.1](docs/VERSION-1.0.1.md) and upgrade the pool and signer together.

# Numen mining pool directory

This update presents the public, read-only directory as compact responsive cards in the existing Go API
server. There is no new process, proxy, RPC, database, signer or Stratum port.

## Preview (no wallet, node or Redis)
From the extracted source directory on your own computer:

```bash
python3 scripts/preview-ui.py
```

Open http://127.0.0.1:20800/ in your browser. The directory uses the example
name 3DPool; the dashboard uses synthetic data and does not mine or pay.

## Public paths

- `/` — pool directory, with your configured local pool first.
- `/dashboard/` — existing pool dashboard.
- `/api`, `/api/` — existing JSON API index (previously also served at `/`).
- Former web management routes return 404.

Pool links and reward methods are maintained in
`api/directory/index.html`. The directory presents all pools neutrally and
intentionally excludes fees, payment thresholds and payout frequency.
Miners are directed to each independent operator for current terms.
The local pool uses the configured PNG logo if available, otherwise a 3D
monogram for 3DPool. The published 3DPool account is included only for that
named installation. All six external logos are bundled locally under
`api/directory/logos/`. The directory is not an availability or trust rating.
The three miner buttons open the Web Miner and the two official GitHub release
pages. No third-party tracking scripts, external API calls or fonts are loaded
by the page.

The community notice states that Numen Network does not officially endorse
or recommend any mining pool. The previous directory-only minimum payout
field has been removed from public configuration; existing dashboard fee
and payout information and the underlying reward ledger are unchanged.

Logo provenance: NitoPool, ninjaraider.com, AxeHub and Rplant images were
retrieved from the MiningBoard public pool directory; PouncePool and DiffPool
SVG marks were taken from their own websites. Logos identify the independent
operators; rights remain with their respective owners.

## Upgrade an existing 3DPool installation

Use the following only if the existing source tree is based on the supplied
NumenPool-main archive. If you have since changed the Go API, merge the minimal
routing and dashboard link changes instead of overwriting your newer version.

1. Back up your existing source files and pool executable. Keep **all** active
   configuration, accounting records, keys and signer files in place. Do not
   rerun the setup wizard, wallet import or service installer.
2. From the extracted archive, copy the new `api/directory/` directory and
   `api/directory.go`, `api/directory_test.go`, and use the corresponding
   `api/server.go` (removes the directory-only minimum field from the previous
   compact release); merge the changes to
   `api/http.go`, `api/http_test.go` and `api/dashboard/index.html`.
   If the earlier directory is already installed, the routing and dashboard
   link changes are already present; only replace the directory assets and
   `api/directory.go`, `api/directory_test.go` and the
   `api/server.go` correction if upgrading from the previous compact release.
   Optional development-only changes: `scripts/preview-ui.py` and README.
3. In your existing source directory (e.g. `/opt/3dpool`), run:

```bash
go vet ./...
go test -count=1 ./...
go build -o bin/numen-pool.new ./cmd/numen-pool
```

4. If the checks pass, use the running service's normal deployment procedure.
   For the existing `numen-pool.service` with executable
   `/opt/3dpool/bin/numen-pool`, back up that executable, verify the new binary
   has the correct owner and executable permissions, stop only the pool service,
   replace the binary and start the service. Do not restart or replace the
   signer or node for this UI update. A pool restart interrupts miners briefly
   and restarts the startup-based POOL payment cycle.
5. Ensure the existing reverse proxy forwards `/` unchanged to the same API
   listener it currently uses for the dashboard. If it explicitly redirects
   `/` to `/dashboard/`, remove only that redirect. Leave RPC, signer,
   TLS, firewall, auth and all other service settings unchanged.
6. Visit `https://pool.numen-network.org/` and
   `https://pool.numen-network.org/dashboard/`. Confirm the directory shows
   3DPool first, the dashboard loads and retired management paths return 404.

## Verification commands

On a Go-equipped installation use `go test -count=1 ./api` to exercise the
new routes, pool order and links, escaping, HTTP methods, and unchanged
JSON/dashboard routes.
