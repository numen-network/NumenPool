#!/usr/bin/env python3
"""Explicitly apply a reviewed legacy configuration draft offline."""
import hashlib
import json
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

SUFFIXES = ("", ".blocks.jsonl", ".evidence", ".accounting")
ROOT = Path(__file__).resolve().parent.parent

def atomic(path, data):
    if path.is_symlink():
        raise ValueError("Refusing symlink: " + str(path))
    fd, tmp = tempfile.mkstemp(dir=path.parent, prefix=".settings-")
    try:
        with os.fdopen(fd, "wb") as f:
            f.write(data)
            f.flush()
            os.fsync(f.fileno())
        os.replace(tmp, path)
        d = os.open(path.parent, os.O_RDONLY | os.O_DIRECTORY)
        try: os.fsync(d)
        finally: os.close(d)
    finally:
        if os.path.exists(tmp): os.unlink(tmp)

def manifest(path):
    if path.is_symlink():
        raise ValueError("Symlink in journal: " + str(path))
    if path.is_file():
        with path.open("rb") as f: return {"": hashlib.file_digest(f, "sha256").hexdigest()}
    if not path.is_dir(): raise ValueError("Not a regular journal file/directory")
    out = {"": "directory"}
    for p in path.rglob("*"):
        if p.is_symlink(): raise ValueError("Symlink in journal")
        key = str(p.relative_to(path))
        if p.is_dir(): out[key] = "directory"
        elif p.is_file():
            with p.open("rb") as f: out[key] = hashlib.file_digest(f, "sha256").hexdigest()
        else: raise ValueError("Unsupported journal entry")
    return out

def relocate(old, new):
    if old == new: return
    if new.resolve() != new or old.resolve() != old: raise ValueError("Journal relocation requires real absolute paths")
    for s in SUFFIXES:
        source=Path(str(old)+s)
        for suffix in SUFFIXES:
            target=Path(str(new)+suffix)
            if source==target or source in target.parents or target in source.parents:raise ValueError("Journal paths overlap")
    new.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    # Source is retained as an offline backup. Verify every copy and never overwrite.
    with tempfile.TemporaryDirectory(dir=new.parent, prefix=".journal-copy-") as temp:
        for index, suffix in enumerate(SUFFIXES):
            a,b = Path(str(old)+suffix),Path(str(new)+suffix)
            if not a.exists():
                if b.exists() or b.is_symlink(): raise ValueError("Unexpected journal target")
                continue
            expected=manifest(a)
            if b.exists() or b.is_symlink():
                # Only an identical copy may resume an interrupted relocation.
                if manifest(b)!=expected: raise ValueError("Existing target differs: "+str(b))
                continue
            t=Path(temp)/str(index)
            if a.is_dir(): shutil.copytree(a,t)
            else: shutil.copy2(a,t)
            if manifest(t)!=expected: raise ValueError("Journal copy verification failed")
            # Flush data before publishing a copy.
            for f in ([t] if t.is_file() else [p for p in t.rglob("*") if p.is_file()]):
                with f.open("rb") as fd: os.fsync(fd.fileno())
            dirs = ([p for p in t.rglob("*") if p.is_dir()] + [t]) if t.is_dir() else []
            for d in dirs:
                fd=os.open(d,os.O_RDONLY|os.O_DIRECTORY)
                try: os.fsync(fd)
                finally: os.close(fd)
            if b.exists() or b.is_symlink(): raise ValueError("Journal target appeared during migration")
            os.rename(t,b)
            fd=os.open(new.parent,os.O_RDONLY|os.O_DIRECTORY)
            try: os.fsync(fd)
            finally: os.close(fd)

def main():
    os.umask(0o077)
    path=ROOT/"config.numen.json"
    draft=Path(str(path)+".pending")
    if not draft.exists(): return
    if draft.is_symlink() or path.is_symlink(): raise ValueError("Refusing configuration symlink")
    raw=path.read_bytes()
    d=json.loads(draft.read_text())
    old=json.loads(raw); new=d["config"]
    if hashlib.sha256(raw).hexdigest()!=d["baseVersion"]:
        if old==new:
            draft.unlink()
            print("Recovered completed settings activation.")
            return
        raise ValueError("Active configuration changed since draft; review pending settings offline")
    # Older releases allowed sensitive web drafts. Fail closed on upgrade.
    # A local operator can review and explicitly authorize offline maintenance.
    def protected(c):
        n=c["numen"]; a=n["accounting"]; p=n["payouts"]; api=c["api"]
        return [c["poolAddress"],n.get("nodeRpc"),n.get("journal"),n.get("genesisHash"),
            {k:v for k,v in a.items() if k!="minimumPayoutAtomic"},
            {k:v for k,v in p.items() if k not in ("enabled","intervalSeconds")},
            {k:v for k,v in api.items() if k not in ("poolName","publicHost","operatorContact","noticeText","privacyText","miningText","disclaimerText")},
            c.get("ports"),c.get("tcpProxyProtocol")]
    if protected(old)!=protected(new) and os.environ.get("NUMEN_APPROVE_LOCAL_MAINTENANCE")!="1":
        raise ValueError("Protected draft requires local review; do not approve unknown changes")
    for entry in Path("/proc").iterdir():
        if not entry.name.isdigit(): continue
        try: exe=(entry/"exe").readlink().name.removesuffix(" (deleted)")
        except OSError: continue
        if exe in ("numen-pool","numen-payout-signer"):
            raise ValueError("Stop pool and signer before applying saved settings")
    a,b=Path(old["numen"]["journal"]),Path(new["numen"]["journal"])
    rotating=old["poolAddress"]!=new["poolAddress"]
    if rotating:
        if a==b or any(Path(str(b)+suffix).exists() or Path(str(b)+suffix).is_symlink() for suffix in SUFFIXES):
            raise ValueError("Wallet rotation requires an unused new journal")
        subprocess.run([str(ROOT/"bin/numen-pool"),"-c",str(path),"-check-wallet-rotation"],check=True)
        # The old reward wallet and journal stay intact. The replacement is
        # imported separately, and is checked before switching the config.
        address=new["poolAddress"]["address"]
        if not 40<=len(address)<=64 or any(c not in "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz" for c in address):
            raise ValueError("Invalid wallet address")
        key=ROOT/"secrets"/"wallets"/(address+".enc")
        if not key.is_file() or key.is_symlink():raise ValueError("Import pending reward wallet with scripts/import-next-wallet.sh")
        subprocess.run([str(ROOT/"bin/numen-payout-signer"),"check","--key",str(key),"--address",address],check=True)
        b.parent.mkdir(mode=0o700,parents=True,exist_ok=True)
    socket=old["numen"]["payouts"].get("signerSocket","")
    if socket and Path(socket).exists(): raise ValueError("Existing signer socket; stop signer and inspect before activation")
    from rpc_preflight import plan
    plan(new, check_task=rotating)
    if not rotating:relocate(a,b)
    atomic(Path(str(path)+".pre-maintenance"),raw)
    new["api"].pop("admin", None)
    atomic(path,(json.dumps(new,indent=2)+"\n").encode())
    draft.unlink()
    print("Saved settings activated. Original journal retained if relocated or wallet rotated.")
if __name__=="__main__":
    try: main()
    except Exception as e: sys.exit("Settings activation failed: "+str(e))
