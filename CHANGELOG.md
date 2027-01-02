## v2.0.0 — Start mining card refinement

- Restore separate policy tiles for normal and daily payout thresholds and schedules, state badges, and port fee labels within the compact card.
- Keep configuration, payout rules, data sources and all other dashboard controls unchanged.

## v2.0.0 — compact dashboard and English CLI

- Centered 1240 px layout, compact statistics, recent block/payment and net result rows, shorter charts and mining policy.
- Kept all public activity tabs and wallet details; preserved ten-row pagination and exact profit/loss calculations.
- Selected an English UTF-8 locale for setup, builds and terminal commands; translated older documents and consolidated the historical beta README.
- No changes to Go or Rust backend sources.

## v2.0.0 — partial recorded net hotfix

- Show the difference of valid reported amounts when the accounting result is incomplete, clearly marked as partial and not final. Invalid or unavailable data remains unavailable.
- Keep all backend accounting and payment rules unchanged.

## v2.0.0 — dashboard refresh

- Unified pool and network metrics; keep last block and payment visible across activity tabs.
- Added compact period-selectable public recorded net commission/fee card, with incomplete evidence clearly marked.
- Removed the Stats tab and mining guide; simplified the mining connection and payout policy panel.
- Embedded My Miner within the Miners tab, shared by wallet links in both miner and payment lists.
- Preserved ten-row pagination and descending hashrate ordering.
- No changes to the mining, accounting, payout or signer backend.

## v2.0.0 — terminal management cleanup

- Removed web management interface, authentication and credentials; retained local setup and public mining/payment statistics.
- Added safe legacy credential cleanup and retired-route regressions.
- Tested public commission and verified payout fee reporting.

# Changelog

## 2.0.0

- Publish full public mining and finalized payment addresses. Click an address to check its balance in My Miner.
- Simplify the dashboard and improve mobile tables, light and dark themes, and exact amount inspection.
- Start a local mainnet pool from Windows with START-LOCAL.bat. Use loopback RPC only and keep transfers disabled in this profile.

## 1.0.10

- Decode bare v5 and v4 Timestamp.set inherents and retain block inclusion seconds in new payout progress records.
## 1.0.9

- Add opt-in daily POOL payments at UTC midnight, a setup minimum, a read-only wizard preview and per-address daily status. Keep standard POOL and SOLO payments independent.

## 1.0.8

- Display UTC payment dates and elapsed time. Recover timestamps from matching finalized block bodies when historical storage is pruned. Use English prompts throughout the pool and test launchers.

## 1.0.7

- Show address-specific POOL minimum, progress, latest payment and finalized receipts. Label the proposed daily window as inactive.

## 1.0.6

- Simplify the public dashboard, add a visible theme switch and show unpaid and in-flight rewards in My Miner even on servers without daily reports.

## 1.0.5

- Remove the top navigation, integrate finality and connection health, refine charts and mobile layout.
- Add a read-only live dashboard and an isolated local mainnet mining launcher with transfers disabled.

## 1.0.4

- Add UTC earnings, mode-specific progress, worker comparisons and finalized finder heights.
- Add commission windows, net fees, historical fee comparison and exact balance checks.
- Expose private operations metrics, Stratum expiry, verified backup time and session revocation.
- Limit VarDiff step changes, retry the primary less often during backup operation and gate new intents on probe freshness.
- Verify Redis TLS identity and suppress raw RPC transport and server error text.
- Add a two-process 10,000-session test, Docker test and preview targets, and an opt-in release check.

## 1.0.3

- Retry transient head transitions after 50, 100 and 200 ms. Reject any cached template from the previous parent.
- Match an exact positive author fee followed by one zero deposit when the tip is zero. Replay historical records using their original fee rule.
- Compare copied fee evidence offline and test the three reported amounts plus a synthetic 10400/2 case.
- Add a retrying local readiness check and update both systemd templates.
- Keep production credentials and deployment out of the local test flow.

## 1.0.2

- Paginate recent blocks in groups of ten. Preserve the selected page on refresh and keep chart markers and totals independent of pagination.
- Show the finalized inclusion height when historical payment timestamps are unavailable.
- Keep payout, reward and signing logic unchanged from v1.0.1.

## 1.0.1

- Added native payout and reward support for Numen runtime 10400 with transaction version 2.
- Retained support for 10300/1 and checked historical recovery, receipts and relay against their execution runtime.
- Added the transaction version to accounting, the admin overview and monitoring metrics.
- Updated sample dashboard data to the 20 NUMN mining reward and refreshed browser and chart tests.
- Added mixed-version rejection, dynamic subsidy and Sr25519 signature tests. Exercised lost RPC replies and restart recovery for POOL and SOLO under both runtime pairs.

See [upgrade instructions](docs/VERSION-1.0.1.md).
