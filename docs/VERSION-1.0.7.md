# My Miner payments

The current balance, amount being transferred and total paid are distinct. The POOL minimum uses the address-specific threshold when available. A pool-wide fallback is labelled explicitly. Only POOL credit counts toward that progress bar.

Last payment and history use finalized receipts for this address, most recent block first. The API returns up to 100 entries. If a verified timestamp is cached it is shown in UTC. Otherwise the block height identifies the receipt.

The proposed daily 0.1 NUMN window is inactive. The clock shows time until UTC midnight using the browser clock. This release changes no payout eligibility, fees or signing rules.

See [server test instructions](VERSION-1.0.6.md).
