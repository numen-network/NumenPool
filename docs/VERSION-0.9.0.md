> Historical release documentation. The web management interface and its setup commands were removed in v2.0.0; see the current README for terminal management.

# Numen Pool 0.9.0

## Operator workflow

Run node and pool on the same Linux server. Default private RPC is
`http://127.0.0.1:9944`. A local Windows/WSL bridge may use a different
loopback port such as 19944. The installer does not change either port or
open RPC to the internet. The launcher verifies chain genesis before starting.

Admin Settings supports the original wizard fields plus automatic payment
activation, separate POOL/SOLO commission, payment minimum and interval,
daily signature budget (0–172800 NUMN), maximum batch size and recipient
count, reserve, fee cap, per-miner minimum overrides and POOL share-window multiplier. Values are
validated server-side. Currency amounts use exact integer atomic NUMN.

Network-only settings that support live reload apply immediately. Branding,
financial and installation settings are saved to `config.numen.json.pending`
with the hash of the original configuration. The running pool and signer
continue using the original configuration until the coordinated restart.
The admin UI displays whether the draft is pending; it can discard a draft
with a version check. To activate, stop the pool and signer with Ctrl+C and
run `bash scripts/start.sh`. The local launcher applies the draft offline,
checks RPC and generates the .env mirror, then starts the signer with the
same batch, daily cap and reward wallet identity. Disabling automatic
payments starts the pool without the signer. The existing signature budget
is retained, even when the cap or reward wallet changes.

The supported coordinated launcher for this workflow is scripts/start.sh.
Existing isolated systemd units remain supported for ordinary operation.
For those units, edit the service configuration and signer policy through
the existing privileged maintenance procedure while both units are stopped.
The root-owned service config does not support automatic admin-draft
activation. Do not use both launch methods concurrently.

## Accounting preservation

The original distribution policy files stay immutable. A changed fee or
POOL window multiplier creates versioned, content-addressed policies. A
candidate retains the ID assigned at share acceptance; its fee and ledger
evidence are checked against that original policy. New POOL candidates use
the new fee/window policy and can include prior accepted POOL shares under
known historical policies in their window. Existing credits and signed
payout intents are never recomputed or removed. Old versions of the pool
cannot read newly created versioned policies, so do not roll back once new
blocks are credited without a supported migration.

Same-wallet journal relocation requires an unused absolute target path.
The launcher copies the share journal, block journal, evidence and accounting
directories, verifies hashes and retains the source as an offline backup.
An interrupted copy can be resumed only if the target files are identical.
Never run against or restore that old copy after new data is written at the
new location. Preserve signer budget, Redis and all source/target records.

Wallet rotation requires an unused new journal path, the old ledger fully
settled and no unresolved candidates or payout intents. The old journal
and key remain archived. Its historical reports are not merged into the
new wallet's ledger; unpaid credits are never discarded. Unallocated POOL
share work ends with the old wallet epoch. Plan rotation between mining
rounds. The following commands import and use a replacement key locally:

1. Enter the new reward address and unused journal in Admin Settings, then
   save the draft. Pay and settle all old debt first.
2. Stop pool and signer. Run `bash scripts/import-next-wallet.sh sr25519 mnemonic`
   (use raw instead of mnemonic for a 32-byte seed). Enter secrets only
   at hidden prompts. Back up the entire private secrets directory and
   all archived journals.
3. Restart the node with the new reward address and wait for a valid
   mining task. Run `bash scripts/start.sh`. The offline ledger check
   rejects unsettled debt, missing history or unresolved candidates.
4. If activation fails, preserve files and inspect the error. Discard
   the pending draft from Admin Settings before retrying old settings.
   When the pool cannot start due to the draft, stop both processes and
   move only the unapplied `config.numen.json.pending` to a private backup
   filename. Do not delete or replace accounting files.

## Upgrade from RC16 or RC17

Do not run setup as a new pool while unpaid earnings exist. Keep the same
journal path, encrypted wallet and daily signature budget, Redis and config.
Stop both pool and signer. Back up the entire current installation and
any external journal directories and Redis snapshot privately. Extract
the 0.9.0 source ZIP into a separate directory. From that extracted directory:

```bash
# Example for RC16; use the actual existing installation directory.
cp -a . "$HOME/numen-pool-v0.9.0-rc.16/"
cd "$HOME/numen-pool-v0.9.0-rc.16"
bash scripts/build-numen.sh
bash scripts/start.sh
```

This ZIP contains source and public examples only. It has no private config,
.env, journal, signer key, or Redis database. Overlaying the code preserves
those private files. For an existing WSL test using 19944, keep that actual
RPC port in config. A same-server new installation uses 9944.

## Live visualization

The live graph receives verified share telemetry via SSE. Imported block
events and finalized status come from the block API. A six-to-eight-second
faceted asteroid, converging particles and orbital scan effect appear in
the corresponding POOL or SOLO lane; the chart keeps scrolling and
retains the real block marker. A separate finality effect appears when
GRANDPA finalizes the candidate. The reward count-up uses only an actual
verified reward amount. Pending reward and noncanonical events are
identified; the first page snapshot does not replay old celebrations.
Geometric mesh is illustrative and seeded by the block identity, not the
actual mined object. Public block data remains anonymous to preserve
existing miner privacy. English UI, light and dark themes, reduced motion.

## Verification scope

- Go package tests (including canonical verifier loopback and pressure),
  payout lost-response/restart, known-vector System.Account storage key,
  fee policy replay, draft validation and wallet rotation guards: passed.
- Go race tests and go vet passed on the final source.
- Go binaries built locally. Verifier was reused from an earlier build
  after confirming the source tree (excluding target) was identical.
- Local connection load smoke test at 100, 500, 1000 sessions passed.
- Python configuration/monitor/relocation tests and shell/JS syntax passed.
- Canvas rendering smoke test with mock telemetry, discovery/finality,
  light/dark and reduced motion passed. Full browser smoke test could not
  launch because Chromium executable was unavailable.
- New Rust compilation/clippy, real Redis/age backup roundtrip, real
  accounting load/24–72 hour soak and mainnet payout confirmation were
  not run here. No mainnet transaction was broadcast. Rebuild and run
  test-all.sh on the target machine before accepting public miners.
