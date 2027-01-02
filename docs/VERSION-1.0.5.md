> Historical release documentation. The web management interface and its setup commands were removed in v2.0.0; see the current README for terminal management.

# Numen Pool 1.0.5

The public dashboard opens directly on the pool name, API health, finalized height and metrics. Theme selection is in the footer. The admin interface remains separate. Pagination, mobile charts and wallet search remain available.

## Read live data

Run `python3 scripts/live-dashboard.py` or open LIVE-DASHBOARD.bat on Windows with WSL. Visit http://127.0.0.1:20805/dashboard/. The local process loads this release's assets and reads public endpoints on pool.numen-network.org via HTTPS. Searches send the requested wallet or worker to that pool. No admin sessions, transfer requests, local node, or private keys are used. Public data can be unavailable on older pool versions. A missing endpoint does not activate example data.

## Mine locally

Run `bash scripts/live-local.sh` in Linux or WSL with a synchronized mining-enabled Numen mainnet node. Check the reward address before confirming. This starts a real loopback-only pool with POOL and SOLO, a 1% accounting fee and isolated Redis. The node can submit valid blocks. Automatic transfers are disabled. Use only your own miners. Do not import this test ledger into production. Ctrl+C closes the local processes. State persists per node wallet under ~/.local/state/numen-pool-local/.

See [previous operations API and compatibility notes](VERSION-1.0.4.md). No production configuration migration is required for this UI release.
