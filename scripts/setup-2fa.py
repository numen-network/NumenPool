import os, secrets, base64, pathlib

os.umask(0o077)
p = pathlib.Path(__file__).resolve().parents[1] / "secrets/admin.totp"
p.parent.mkdir(mode=0o700, exist_ok=True)
if not os.isatty(1):
    raise SystemExit("Use a private interactive terminal")
with p.open("x") as f:
    secret = base64.b32encode(secrets.token_bytes(20)).decode()
    f.write(secret)
print("Authenticator manual setup — TOTP, 6 digits, SHA1, 30 seconds")
print(secret)
print(
    "Save the secret offline. Reinstall the systemd units or restart scripts/start.sh."
)
