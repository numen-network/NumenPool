# RPC failover stage 1
Set NUMEN_EXPECTED_GENESIS to the configured chain genesis and NUMEN_READ_RPC_FALLBACKS to comma-separated trusted HTTPS endpoints in the process environment before starting the pool. Hash-pinned reads use a two-second primary budget and two-second per-backup budget within the caller deadline. Each backup must return the expected genesis. No mining tasks, block submissions or payout submissions are retried. Primary is preferred on every request. Full mining failover is not implemented.

## Stage 2a
Mining task snapshot retrieval is isolated in fetchMiningTask. All three calls are pinned to the same endpoint. Existing task validation and invalidation remain unchanged. Backup task activation and endpoint-affine seal submission are not enabled yet. No payout changes.

## Beta 15 / Stage 2B
Added endpoint preflight helper and mock tests: genesis, sync status, hash-verified header and minimum trusted height. Not yet called by the mining scheduler; no routing or payment changes. Stage 2C must bind task and seal to the same endpoint and supply a trusted height. Full Go tests blocked by unavailable Go 1.24.1 download.

## Beta 16 / Stage 2C-1
Bind each newly issued mining job to its originating RPC client. Endpoint changes invalidate old jobs even on the same chain head. Seal submission is sent once to the originating endpoint; ambiguous results retain existing reconciliation behavior. The scheduler still selects the primary only; automatic backup selection is the next step. No payment changes.

## Beta 17: mining endpoint selection
Set NUMEN_MINING_RPC_FALLBACKS to comma-separated trusted HTTPS endpoints in the pool process environment. A verified primary height must first be observed; backups are rejected on genesis, sync, height, header hash or task identity failure. Tasks and seals retain endpoint affinity. Primary is tried first on each refresh. No payout RPC routing changes. This is not a consensus/finality proof or a production-tested failover. Startup still requires primary. Existing jobs are invalidated by the existing refresh logic on endpoint change. Configure only operator-controlled nodes with the same reward address.
