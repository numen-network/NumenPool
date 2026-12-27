# Beta 26 — Stratum TLS
The existing native TLS listener and dashboard TLS endpoint rendering are reused. Added explicit TLS handshake with a 10-second deadline before registering clients; Numen admission limits apply before handshake and failed handshakes release the slot. TLS 1.2 minimum remains unchanged.

Configure dedicated ports (defaults POOL 3332, SOLO 3333), keeping TCP 3032/3033:

```
python3 scripts/configure-stratum-tls.py --cert /path/fullchain.pem --key /path/privkey.pem
```

Use a trusted certificate matching the public mining hostname. Certificate and key must be readable by the pool service account; do not make the key world-readable. For Let's Encrypt, copy renewed files into a protected service-readable directory and rerun/reload as appropriate. Existing certificate reload uses SIGHUP to the actual numen-pool binary, not the start.sh wrapper. Alternatively restart the service. Renewal automation is not installed by this release. Ensure numen.listenHost is reachable externally (default loopback is not); use firewall rules for mining ports only, never expose Redis or private API. Verify each endpoint with `openssl s_client -connect pool.example.org:3332 -servername pool.example.org -verify_hostname pool.example.org -verify_return_error`. Miner URLs: stratum+ssl://pool.example.org:3332 and :3333. Existing TCP ports remain unencrypted. No certificate/private key included. Full Go build and live miner tests pending.
