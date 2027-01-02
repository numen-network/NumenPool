# Optional daily POOL payments

New installations ask whether to enable an extra daily POOL round. The default is no. Run `python3 scripts/private-config.py daily-preview` to try the questions without writing files or contacting the node. Run `bash scripts/setup.sh` on a fresh installation for the full wizard. Existing settings are preserved by setup.

For an existing private installation managed with .env, review the entire private file before applying it offline with `python3 scripts/private-config.py apply`. This imports all settings. Keep the live service configuration path in mind. Installations managed outside this directory must change the actual active configuration. Back up configuration and ledger before any upgrade. Never commit credentials.

```dotenv
DAILY_PAYOUT_ENABLED="true"
DAILY_MINIMUM_PAYOUT_NUMN="0.1"
```

Equivalent JSON fields under numen.payouts are dailyPayoutEnabled (boolean) and dailyMinimumPayoutAtomic (decimal string, "100000000000000000" for 0.1 NUMN). The daily minimum is positive, has at most 18 decimal places and must fit the standard minimum. A custom higher wallet minimum is respected. This feature does not enable the global signer or override signing limits.

The first round is due at the next 00:00 UTC after activation. The worker uses a single UTC cutoff for finalized POOL credits from blocks found before midnight. It pays the full available qualifying amount, not just the minimum. Recipients are split across batches. Amounts above the batch cap use the normal POOL path. Paid and unresolved intents prevent a duplicate daily selection. A transaction proven expired may be retried. The shared payout worker resolves outstanding transactions before creating new ones. Insufficient funds, signer limits, SOLO payments, RPC problems or review holds can delay settlement.

The daily-pool.utc file in the payout ledger records the most recent completed boundary. Preserve it together with the signed payout journal. After downtime the most recent missed boundary is processed once. A missing checkpoint starts a new schedule at the next midnight. Ordinary ten-minute POOL payouts and independent SOLO maturity still apply, including to new earnings later that day. The once-per-day rule applies only to the extra daily round.

My Miner reports whether the daily option is active and the effective minimum. The countdown uses the browser clock. A read-only server test cannot change the active payment engine. Test the upgraded engine in an isolated environment before enabling real transfers.
