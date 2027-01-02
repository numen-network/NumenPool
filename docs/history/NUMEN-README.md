# Numen Pool — historical releases (v0.2.0–v0.8.0 beta)

This English archive summarizes the earlier closed-test README. It records the design, compatibility and test limitations of those versions, not current operating instructions. For current installation, payment configuration and deployment, use the root README.

## v0.8.0-beta.2 — accounting diagnostics

The accounting API reports runtimeProbeStage and payoutSchemaStatus separately. The payout call layout probe runs independently of subsidy decoding; it is not authorization to pay. Local logs report payout schema errors and distinguish missing or ambiguous author deposits from amount mismatches. Ledger validation and payment safety gates remain unchanged. Relevant messages contain "Numen runtime reward probe", "Numen payout schema probe" and "Numen reward review". This diagnostic release did not assert a live runtime compatibility fix.

## v0.7.0 — mixed modes and isolated payouts (closed beta)

The release integrated:
- Concurrent POOL and SOLO on separate ports, typically 3032 and 3033, with integer VarDiff. Shares and candidates carry immutable policy labels; SOLO shares never enter a POOL reward window. Existing v0.6 policy is retained and a separate policy recorded for the other mode. Unlabelled v0.5 history is not automatically converted to payment entitlements.
- Native transaction fees credited only when TransactionPayment.TransactionFeePaid and Balances.Deposit events match the miner within the same extrinsic and satisfy the reviewed runtime 10300 rule (20% native fee plus tip). Ambiguous, unmatched, own-transaction and EVM fees are excluded and counted for review. Previously finalized rewards remain unchanged.
- Exact 18-decimal integer accounting for commissions, credits, reserved payouts, finalized payments and outstanding balances. Shares attributed to the pool reward wallet are tracked separately and not transferred back to itself.
- Separate Ed25519 signer using AES-GCM, scrypt, hidden terminal password input and a private Unix socket. The pool process never receives the seed. The signer is restricted to the configured genesis, its own address and amount ceiling, signing native transfer_keep_alive calls within Utility.batch_all. This local process separation is not an isolation boundary against the same OS user.
- Nonce, finalized and best runtime, metadata, free balance, reserve, fee limit, payment_queryInfo and system_dryRun checks; 64-block mortal extrinsics, bounded recipient count and zero tip. Release support was spec 10300 / transaction version 1 only. Missing RPC methods or an unsuccessful dry run prevent submission.
- Signed transactions are durably and atomically stored before submission. At most one unresolved batch is allowed. RPC timeouts are reconciled against the original signature, not retried with a new nonce. Deduction requires GRANDPA finality, exact transaction hash, ExtrinsicSuccess, BatchCompleted, and matching recipient and amount Transfer events at the correct extrinsic index. Reservations are automatically released only after a fully scanned mortal expiry with unchanged finalized nonce; failed or ambiguous finalized results require review.
- A read-only bilingual dashboard displayed mode ports, accounting, payment status, fees, reserves and wallet-specific finalized payment receipts without exposing private keys or signed transactions.

### Historical upgrade and test procedure

Stop the previous process, preserve a consistent backup of journal sidecars and Redis, and unpack into a separate Linux directory. The upgrade-numen-config.py helper preserved RPC, genesis, reward address, Redis and journal, refused to overwrite an existing new configuration, and retained loopback listeners for local testing. It accepted old v0.5 or v0.6 configuration. Never run two versions on the same journal.

The beta test used a synchronized node in Desktop Miner's Multi-Remote Solo + Pool mode and tested the two ports separately. Read-only endpoints included /api/accounting, /api/config/ports and /api/blocks. Expected settings were mixed mode with automatic payments disabled. runtimeStatus:ready describes verification of a sample network block; payoutCallReady:true describes call layout only, not a successful transfer. sampleNativeFeeAtomic and sampleFeeReview describe the sample, not actual pool revenue.

For payout experiments the release required an isolated testnet wallet, data tree and Redis namespace. Its original signer generated only Ed25519 wallets and did not import existing Sr25519 keys. Reward address, node miner address and signer address must agree. Never reuse journals bound to another wallet or genesis. The historical payout configuration included enabled, confirmGenesis, signerSocket, maxBatchRecipients, maxBatchAtomic, maxFeeAtomic, reserveAtomic and intervalSeconds; legacy disablePayment remained true. Unsafe payment RPC was never to be exposed publicly. Back up journals, blocks, evidence, accounting and payout state together while stopped. Disable payouts and reconcile chain history before restoring older backups. Keep the signer and recovery material private.

Tests: canonical Rust PoScan golden vectors; Go engine, Stratum, pool, storage and API; signed extrinsics; mode-specific reward windows; native fee and transfer event fixtures; lost RPC responses and restart idempotency; rejection of corrupted receipts. Live-chain transfers and WSL Unix socket integration were not established by these tests.

## v0.6.0 — reward accounting and VarDiff

### accounting

- A background probe decoded System.Events from a recent GRANDPA-finalized network block using author and parent metadata. It never recorded the sample as pool revenue. /api/accounting reported runtimeStatus, runtimeSpecVersion, metadataVersion, sampleHeight and sampleRewardAtomic; unsupported metadata and unexpected events required review.
- The decoder used reviewed numen-runtime spec 10300, transaction version 1 and portable SCALE metadata v14/v15 without hard-coded event indices. A Finalization-phase Balances.Deposit had to match the true PoScan author and amount. The 40 NUMN initial gross reward, half assigned to mining, and 12,500,000-block halving schedule were used only for comparison. No credits were fabricated from a subsidy formula. Transaction fees, tips, validator rewards and burn were outside this version.
- Pool accounting required a finalized candidate hash, identity, matching parent metadata hash, event evidence and reward wallet. Unsupported or ambiguous blocks remained under review. Legacy unlabelled shares did not automatically produce retroactive credits.
- All amounts used big.Int in atomic units rather than Redis floating-point stats. Each block was recorded in an immutable file and loaded once after verifying evidence. Fees and miner allocations must sum exactly to the actual reward; deterministic largest-remainder allocation handles rounding.
- POOL used a PPLNS window of assigned share difficulty, initially twice network difficulty. The finding share closed the window; the oldest share could contribute fractional work weight and a partially filled initial window used available valid weight. SOLO credited the finding wallet. Each process/journal was bound to one policy at this stage.
- Test defaults were zero commission, 1 NUMN minimum and poolMultiplier:2. feeBps 100 equals 1%. The minimum could change, while the originally recorded distribution policy was locked.
- journal.accounting/policy.json and rewards/block-*.json were persistent. payout-preview.json was an operator-only preview of balances above the threshold, not a transaction. No private key or transfer API was required. paidAtomic remained zero and autoPaymentEnabled false.
- Public account and per-address endpoints returned reward, allocated amounts, commission, minimum and runtime samples. Block API added accounting status; the full payout plan was never public.

### VarDiff

An integer target was recorded for every issued job. A target change took effect with a new template; earlier jobs were verified and accounted against their originally assigned targets without blind tolerance. New port defaults: difficulty 131072, minimum 65536, maximum 16777216, five-second target, 30-second retarget, variance 0.30. Each adjustment was at most double or half and never exceeded network difficulty. Downward retargeting supported idle or slow miners. varDiff:null kept fixed difficulty. The miner TCP format and matching preHash job book were preserved.

### Compatibility and limitations

The historical config upgrade helper preserved old RPC, wallet, journals and Redis and supplied a new verifier path and VarDiff. Operators verified actual finalized rewards and miner previews against chain evidence; a ready runtime sample was not a pool credit.

Synthetic portable metadata, mock RPC, event decoding, mismatched amounts and authors, truncated/duplicate records, exact targets, window boundaries, SOLO, rounding, restart, commissions and read-only APIs were tested. Live VarDiff, reward event decoding and actual finalized payment receipts remained unverified. Transfers were disabled. The file-based POOL scan limit was 1 GiB of share journal and one million active-window shares; larger pools required indexing, archival and load testing.

## v0.5.0 — block discovery and chain finality

- A canonical PoScan share meeting the network target was recorded durably as a candidate before submission. A lost RPC response did not cause automatic resubmission.
- Node submit acceptance was not finality or a reward. SCALE header, Blake2b-256 hash, parent, preHash, seal and miner identity were verified. A matching canonical block could revert to pending before finality; a finalized-height mismatch became not_canonical.
- The read-only /api/blocks exposed candidates, pending, canonical, finalized, notCanonical, chainReady and the latest 100 candidates. Tracking continued approximately every 15 seconds, or five seconds when candidates were present, without blocking mining. RPC failure preserved previous results and marked tracking degraded.
- The durable .blocks.jsonl sidecar imported valid prior candidates once. The share journal and Redis were retained. A finalized block's raw System.Events, parent runtime metadata and runtime version were stored under .evidence/. rewardEvidence:captured meant raw evidence only; decoding and allocation were not yet implemented. Archive-state RPC and storage growth needed planning.
- Tested with canonical verifier and simulated node RPC: hashes, lost replies, reorgs, finality, noncanonical candidates, restarts, legacy journals and evidence files. Live mainnet finality was not tested end-to-end. Automatic payouts and VarDiff were disabled.

Local testers used stratum+tcp://127.0.0.1:3032 and checked /api/blocks for chainReady and updated best/finalized heights. Zero candidates was normal. Actual blocks required chain/explorer verification; mainnet difficulty must not be changed or rewards fabricated to accelerate a test.

## v0.4.1 — logo

The supplied original Numen WebP logo was added to the dashboard header and favicon without modifying its bytes. Mining, statistics, APIs and payment behavior were unchanged.

## v0.4.0 — live dashboard

The embedded Go dashboard was served at /dashboard/ on the default API port 20000. No separate Node.js, npm or Nginx server was necessary. Original JSON APIs were preserved.

- Mobile-friendly, read-only bilingual dashboard with five-second same-origin updates.
- Real Redis share history for 1/6/24 hours used 60 completed buckets (1/6/24 minutes). The unfinished period was excluded. Empty buckets showed zero, and retained Redis data remained available after upgrades. /api/pool/history?window=1h supported the three windows and cached until the minute ended; the beta request cap was 250,000 share samples, with an explicit error instead of an incomplete graph.
- Wallet lookup returned 1/5/10-minute worker rates and active connections only for that wallet; the worker table showed ten rows at a time. The global miner/worker list was private at this stage.
- Difficulty and Stratum port came from public configuration. The displayed connection address used the browser hostname. No transfers or management operations were available.
- Redis failure returned 503; stale data was labelled. Private RPC, journal and password information was not exposed. Bind addresses remained unchanged; the version was intended for controlled local testing.

## v0.3.0 — pool and network stats

- Added five- and ten-minute rates to pool, miner and worker APIs while preserving the previous 1-minute, 30-minute and 1/6/24-hour fields. Rates use assigned difficulty of accepted shares divided by the window length; initial long-window rates may be low.
- activeMinerCount counts distinct authorized wallets, activeWorkerCount counts wallet/worker pairs, activeConnectionCount counts authorized open connections; minerCount preserves the historical Redis index.
- shareStats includes accepted, rejected, stale and unavailable, with percentages over all recorded outcomes (null when empty). Stale/unavailable work earns neither rewards nor bans. Unauthorized submissions and protocol errors are excluded. shareStats10min only has data since v0.3; old counters were preserved and missing historical outcomes were not inferred.
- /api/network and network expose finalized height, 32-byte little-endian difficulty as an exact decimal string, average interval over up to 100 finalized block intervals and estimated hashrate (difficulty / average seconds). updatedAt is Unix seconds. Sampling runs in the background around every 15 seconds, independent of mining; status is available, stale or unavailable and last valid values survive RPC errors.
- API, Redis, active-worker counters, mock RPC and legacy data behavior were tested. Live-node network API verification remained outstanding.

## v0.2.0 — RPC and job management

A Windows/WSL test showed job-not-found errors after an RPC timeout and disconnect following 92/100 invalid shares. This version distinguished neutral stale/unavailable work from actual invalid submissions. The historical implementation disconnected without a ban during outages and allowed reconnect on recovery; error logs repeated at ten-second intervals. HTTP polling disabled connection reuse to mitigate WSL connection issues. It validated older jobs on the same head by canonical replay; previous-head jobs were stale and excluded from invalid/ban counters. Existing configuration, journals and Redis data could be retained.

## Original core protocol and compatibility

- NOMP Stratum TCP/TLS, banning, Redis statistics and HTTP APIs; Numen Miner v1 wire format, eight-byte extranonce, integer difficulty, mining.notify [jobId, preHash, clean] and mining.submit [wallet.worker, jobId, nonceBE, work].
- SS58 prefix 14240 with checksum; identity fixed for each connection. RPC chain_getBlockHash and mining_getTask polled every 500 ms plus request latency. mining_submitSeal [preHash, SCALE(nonce) || work] sent only for shares meeting the actual network target.
- poscan-v1, genesis and reward-address validation; acceptance suspended when RPC was unavailable. Up to 32 jobs retained on the same head, clean jobs on a new head or recovery. Stale and unavailable results did not earn rewards or bans.
- Every share replayed with canonical Compute::work; startup reference hash and build-script golden vectors checked. Fake work, insufficient target, bad nonce prefix, duplicate and stale shares rejected.
- fsync-backed JSONL share/candidate journals; imported meant node acceptance, not finality; unknown outcomes required chain research. Default loopback binding and bounded parallel verification.

Historical beta requirements were Debian 13/Linux x86_64, Go 1.24.1+, stable Rust (edition 2024, tested 1.101.0), C compiler and Redis. The original local procedure used an isolated synchronized Numen node, a dedicated miner address matching the pool, loopback RPC and Redis, one pool instance and configurable positive integer difficulty. Web Miner requires a gateway allowlist; browsers do not connect directly to TCP Stratum.

### Source provenance

- NOMP: `528ce507d9882db633281460de4e84a424cefc15`, MIT.
- Numen node: `8e64b5cf12987966e9e39bc16ee3a5f99ca41099`, MIT; runtime source spec 10300; poscan-v1. The verifier retained obj-asteroid and poscan sources from this snapshot with adapted workspace dependency manifests.
- spectral3d: `af77fd99dc8dce93adb4eb869b667a03bccfe78b`, MIT.
- Wire compatibility was compared with Numen Miner 1.0.0 and Web Miner 1.0.0 source. No live device/mainnet end-to-end verification was claimed.
- The upstream web portal was not included because the retrieved revision lacked a license file.

Early testing included four Rust golden hash vectors and reproducibility, SS58 checksum, endian conversion, exact U256 targets, canonical verifier, mock RPC SCALE payloads, TCP subscribe/authorize/difficulty/notify/submit and duplicate rejection, Redis-compatible counters, outage/reconnect and earlier-job protection. Live TLS, GPU performance, long-duration load, multi-port operation, disk-full and Redis faults, persistent duplicate state and resource hardening still required validation before a public release. Later versions introduced finalized receipt reconciliation and isolated signing; never treat old preview amounts as payment orders.
