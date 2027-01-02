#!/usr/bin/env python3
"""Remove obsolete local web management configuration and credentials offline."""
import json
import os
import stat
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CREDENTIALS = ("admin-password.hash", "admin.hash", "admin.totp")

def clean(root):
    path = root / "config.numen.json"
    pending = root / "config.numen.json.pending"
    secrets = root / "secrets"
    if pending.exists() or pending.is_symlink():
        raise ValueError("Pending settings exist. Stop services, review the draft offline and explicitly apply or archive it before continuing.")
    if path.is_symlink() or secrets.is_symlink():
        raise ValueError("Refusing configuration or secrets symlink")
    if secrets.exists() and not secrets.is_dir():
        raise ValueError("Expected secrets directory")
    files = [secrets / name for name in CREDENTIALS]
    for file in files:
        if file.is_symlink() or (file.exists() and not stat.S_ISREG(file.stat().st_mode)):
            raise ValueError("Refusing non-regular legacy credential: " + str(file))
    changed = False
    if path.exists():
        if not stat.S_ISREG(path.stat().st_mode):
            raise ValueError("Expected regular configuration")
        config = json.loads(path.read_text())
        api = config.get("api")
        if not isinstance(api, dict):
            raise ValueError("Invalid API configuration")
        if "admin" in api:
            del api["admin"]
            fd, name = tempfile.mkstemp(prefix=".config-clean-", dir=root)
            try:
                with os.fdopen(fd, "w") as out:
                    json.dump(config, out, indent=2)
                    out.write("\n")
                    out.flush()
                    os.fsync(out.fileno())
                os.replace(name, path)
                d = os.open(root, os.O_RDONLY | os.O_DIRECTORY)
                try: os.fsync(d)
                finally: os.close(d)
            finally:
                if os.path.exists(name): os.unlink(name)
            changed = True
    for file in files:
        if file.exists():
            file.unlink()
            changed = True
    return changed

if __name__ == "__main__":
    try:
        if clean(ROOT):
            print("Retired web management settings and local credentials removed. Wallet and accounting files preserved.")
    except (OSError, ValueError) as exc:
        sys.exit("Legacy settings cleanup failed: " + str(exc))
