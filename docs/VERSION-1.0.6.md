# Numen Pool 1.0.6

The dashboard starts in dark mode unless a theme was previously selected. Switch from the header. Miners, blocks, payments and stats share the same space.

My Miner accepts a public address. Unpaid balance shows outstandingAtomic. Transfers in progress, confirmed payments and pool wallet credits are shown separately. A daily series is optional. Missing amounts display as unavailable when a complete ledger breakdown cannot establish the balance. Check balance again to refresh. Address storage is opt-in.

The packaged test-server.sh uses SSH to test the embedded source snapshot against a running pool. It opens a local dashboard at http://127.0.0.1:20805/dashboard/ and reads the existing server through loopback. The previous test session must be closed first. No production service replacement is performed. See [1.0.5](VERSION-1.0.5.md) for other workflows.
