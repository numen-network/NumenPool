# Beta 27 — Automatic Stratum TLS renewal
On Debian/systemd with Certbot and an existing trusted certificate named after the mining hostname:

    sudo bash scripts/install-stratum-renewal.sh pool.example.org /opt/numen-pool/config.numen.json
    sudo systemctl restart numen-pool
    sudo certbot renew --dry-run

For the direct service use its actual /etc/numen-pool/config.numen.json path instead. Existing TLS ports must either be absent or already use the managed paths; the configuration helper refuses conflicting ports. Migrate existing custom TLS paths manually before running. The installer does not obtain a certificate or modify nginx; use existing Certbot setup first. Certbot timer uses the existing renewal configuration. Deploy hook filters the exact lineage and validates key pairing, hostname, trust chain and expiry before atomically switching the protected certificate directory symlink. The private key is root:numen-pool 0640. Active pool reload uses SIGHUP to the pool executable only, not signer or wrapper; requires cgroup v2. If reload fails, the new validated pair remains on disk and previous generation is retained; inspect logs and restart manually. SIGHUP delivery is not proof of successful reload: verify both TLS ports using openssl s_client. No live Certbot/systemd test performed. Single managed hostname per host.
