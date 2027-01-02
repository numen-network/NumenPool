# Numen Pool v2.0.0 — compact dashboard and English command-line output

## Dashboard

- Centered content with a maximum width of 1240 px and responsive layouts.
- Five compact statistics columns: pool hashrate and POOL/SOLO rates, network
  hashrate and block time, miners/workers/connections, confirmed blocks, and
  network share with a proportional indicator.
- Last block, last payment and last payment amount remain visible in every tab.
- A smaller Pool Profit & Loss card uses a 24h, 7d, 30d or All time selector.
  Its exact atomic accounting and partial/unavailable indicators are unchanged.
- Shorter hashrate history graph; compact Start mining connection details and
  payout settings. Disabled daily payout hides its unused minimum/schedule.
- Miners, Blocks and Payments preserve ten-row pagination; My Miner remains
  integrated with the miner list.

## Language

All bundled shell entrypoints explicitly select the English C.UTF-8 locale
for their own and child-process output. The setup script also passes it
through sudo to apt and Redis startup. The Windows launcher uses an English
close prompt. The operating system language is not changed. Native WSL,
sudo authentication, or other OS-controlled messages may still be localized.

Translated historical stability and recovery documentation and consolidated
the older bilingual closed-beta README into an English historical archive.
Use the current README rather than old release defaults.

## Deployment and scope

The Go backend, Rust verifier, signer and accounting source files are unchanged
from the dashboard hotfix. For a new installation use bash scripts/setup.sh
on Linux. To refresh an existing systemd deployment, build the new pool
executable in an isolated source directory and replace the pool executable
only after tests pass. Preserve active configuration, node, signer, wallet,
signer budget, Redis, accounting and journal data. No setup or migration is
required solely to update the live dashboard.

## Validation

- Go 1.24.1: go test -count=1 ./... and pool executable build passed.
- Dashboard JavaScript syntax, exact atomic profit card regression and
  four Chromium UI regression suites passed.
- Responsive layout checked from 320 to 1920 px, including a centered
  maximum-width container and no page-level horizontal overflow.
- Shell syntax checked; language environment verified with a Turkish starting
  locale and simulated build command.
- Real mainnet operations, new Rust compilation and production deployment
  were not run for this visual and language-only change.
