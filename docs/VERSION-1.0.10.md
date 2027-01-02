# Payment timestamp recovery

When historical state is pruned, the read-only helper and pool can decode the first bare v4 or v5 Timestamp.set inherent in a matching block body. They check its header, height and transfer hash before displaying a time. If the body or compatible metadata is unavailable, the dashboard still reports the height without inventing a date.

New verified receipts and recovered transfers store the decoded block inclusion time as paidAt (UTC seconds) in progress.json when available. This is the timestamp of the inclusion block, not the time when a finality notification reached the pool. Existing signed intents and historical receipts are not rewritten. A read-only SSH session cannot upgrade the running service or save payment data on its behalf.

See [server testing](../LOCAL-TEST.md) and [daily payouts](VERSION-1.0.9.md).
