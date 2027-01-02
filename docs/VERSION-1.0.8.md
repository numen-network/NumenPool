# Payment timestamps and English controls

Payments shows the UTC inclusion date and time of the confirmed transfer along with elapsed time. The explorer height remains available on hover. If the timestamp is absent, the dashboard shows the inclusion height and marks the latest time unavailable. No date is estimated from the nominal block interval.

The server test uses a temporary read-only helper to query the local node for dates omitted by a previous pool API. The helper checks the chain and canonical block. If state is pruned, it can use the unsigned timestamp inherent from a matching block body containing the payout extrinsic. The node must retain the relevant data. The helper never signs or submits an extrinsic.

Pool setup remains available through scripts/setup.sh. The dashboard footer links to the open-source project. Block discovery animation follows new imported candidates after the initial snapshot and respects reduced motion preferences.

See [local and server test instructions](../LOCAL-TEST.md).
