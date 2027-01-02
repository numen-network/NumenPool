> Historical release documentation. The web management interface and its setup commands were removed in v2.0.0; see the current README for terminal management.

# Numen Pool 1.0.0 — interface and security candidate

The public dashboard preserves the original SSE and canonical PoScan graph.
Connection endpoints, POOL minimum payout and fixed ten-minute payment cycle are displayed above
the graph; earnings estimates and public runtime diagnostics were removed.
The rewards section is condensed to three totals. Finalized payout receipts
appear in a paginated list with masked recipient addresses, transaction-hash
copy and an Explorer link. The explorer's exact transaction route has not
been verified; paste the copied hash into the Explorer search.

The redesigned administrator UI offers Overview, Finance, Mining, Settings,
Legal & privacy, and Security. Branding and operator-specific legal text
are saved in config drafts; generic notices are not jurisdiction-specific
legal advice. The operator must supply real privacy, hosting and contact
details. Authenticator use is optional (existing deployments can explicitly
set NUMEN_ENABLE_TOTP=1 for the coordinated launcher). Password creation uses
8 or more characters, at least one uppercase, lowercase and punctuation or
symbol, up to bcrypt's 72-byte limit; existing hashes are not invalidated.

Web settings reject wallet identity, node RPC, journal path, logo file path,
commission policy, miner-specific overrides, signer budgets, API security
settings, and ports. The server enforces this, not just the browser. The
ordinary web settings remain branding, legal text, POOL minimum payout,
payment activation and connection timeout. Protected legacy pending drafts
need explicit offline local maintenance approval; do not approve unknown
drafts. Keep signer and journals private.

## Security limitations / release gate

The signer currently validates fixed permitted call types, genesis, sender
and signing budgets, but does NOT independently reconstruct real miner debts.
It is still possible for a compromised pool process with signer socket
access to request a transfer inside its signing budget. A fully independent
signer needs separate OS identities and a trusted verification source for
canonical block evidence, share journal, credits and settled payment history.
The isolated systemd installer is not a substitute for this verification.

Therefore the public-admin-by-default requirement is NOT activated in this
candidate. Local HTTP remains loopback only. Remote administration requires
a verified deployment with TLS termination, valid credentials, and the
independent authorization gate above. Existing Nginx configuration blocks
admin paths. Do not remove that restriction or expose a funded production
pool until the security gate has been completed. No mainnet funds were sent
by development/test tools.

## Upgrade for local testing only

Stop existing pool and signer, privately back up the entire installation,
Redis, journals and encrypted wallet. Preserve config.numen.json, .env,
secrets, data, and signature budget. Do not create a new installation or run
setup if existing unpaid credits are present. Extract the source ZIP into a
new directory, overlay the code onto the existing installation, then run
scripts/build-numen.sh followed by scripts/start.sh. Default node RPC for
new same-server installation is 127.0.0.1:9944; retain 19944 when an existing
WSL bridge uses that endpoint.

The v0.9.0 guide is historical; its web financial-setting permissions have
been superseded. Financial maintenance must be performed locally. This
candidate is for UI review and regression testing, not a public release.


## Visual review without live mining
Run `python3 scripts/preview-ui.py` from this extracted source directory.
Open `http://127.0.0.1:20800/dashboard/` and `http://127.0.0.1:20800/admin`.
It is loopback-only and read-only, uses synthetic balances and a simulated
block transition after 8 and 16 seconds. No setup, secrets, database or RPC
is needed. The demonstration automatically opens the sample administrator
workspace and cannot save changes. Do not treat it as a real login service.

## Checks performed for this package
Go package tests passed with the previous compiled canonical verifier after
verifying its Rust source tree is identical. Both Go executables built.
JavaScript syntax, shell syntax, Python configuration and pending migration
tests, and the canvas simulation passed. The headless Chromium smoke failed
to launch because the installed wrapper has no browser executable.
No fresh Rust build, public internet deployment, independent signer
authorization test, or mainnet payment was performed in this turn.
