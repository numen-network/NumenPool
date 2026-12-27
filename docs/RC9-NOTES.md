# RC9 release candidate

- English-only dashboard with hash-routed Overview, Blocks, Rewards, Miners, Connect and Status views; light/dark theme retained.
- Independent connection cards and configured fee display. Public hostname is advertised, not used to change listener exposure.
- Existing separate POOL/SOLO fee policy retained. Setup wizard labels improved; local journal default and public hostname added.
- No changes to PoScan, Stratum or payout accounting algorithms. Existing journals must retain their policy.
- Full Go/Rust build and browser rendering must be verified on the operator's machine. Mainnet block and payout tests remain pending.
- Existing deployment, backup and restore scripts retained; automatic OS dependency installation and automatic service installation are not added.
