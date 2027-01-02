"""Online capture of an append-only journal and immutable/atomic evidence."""

from pathlib import Path
import os, stat, time, tempfile, tarfile, subprocess, sys, hashlib, hmac, json, shutil


def inventory(state):
    result = {}
    for p in sorted(state.rglob("*")):
        s = p.lstat()
        if stat.S_ISDIR(s.st_mode):
            continue
        if not stat.S_ISREG(s.st_mode):
            raise ValueError("Unexpected file type in state")
        if (
            p.name.startswith((".write-", ".tmp-"))
            or p.name == "shares.jsonl.effort.json"
        ):
            continue
        result[p.relative_to(state)] = (s.st_dev, s.st_ino, s.st_size, s.st_mtime_ns)
    return result


def capture(state, dest):
    journal = Path("shares.jsonl")
    for attempt in range(5):
        try:
            first = inventory(state)
            if journal not in first:
                raise ValueError("Missing shares.jsonl")
            for name, info in first.items():
                dst = dest / name
                dst.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
                remaining = info[2]
                with os.fdopen(
                    os.open(state / name, os.O_RDONLY | os.O_NOFOLLOW), "rb"
                ) as src, dst.open("wb") as out:
                    while remaining:
                        data = src.read(min(remaining, 1048576))
                        if not data:
                            raise BlockingIOError("State changed")
                        out.write(data)
                        remaining -= len(data)
                    if info[2] and name.suffix == ".jsonl" and not data.endswith(b"\n"):
                        raise BlockingIOError("Incomplete journal row")
            after = inventory(state)
            a, b = first.pop(journal), after.pop(journal)
            if (
                first == after
                and a[:2] == b[:2]
                and b[2] >= a[2]
                and (b[2] > a[2] or a == b)
            ):
                return
        except (FileNotFoundError, BlockingIOError, KeyError):
            pass
        if dest.exists():
            shutil.rmtree(dest)
        time.sleep(0.25)
    raise RuntimeError("Unstable accounting files, no backup published")


def mac(file, key):
    h = hmac.new(key, digestmod="sha256")
    with file.open("rb") as f:
        for chunk in iter(lambda: f.read(1048576), b""):
            h.update(chunk)
    return h.hexdigest()


def archive(root, state, rdb, out, recipient, key, config=None):
    if not recipient.startswith("age1") or len(key) < 32:
        raise ValueError("Set backup recipient and integrity key")
    with tempfile.TemporaryDirectory(dir=out) as tmp:
        tmp = Path(tmp)
        data = tmp / "data"
        capture(state, data)
        name = "numen-" + time.strftime("%Y%m%dT%H%M%SZ", time.gmtime()) + ".tar.gz.age"
        dest = out / name
        if dest.exists():
            raise FileExistsError(name)
        arc = tmp / "pool.tar.gz"
        with tarfile.open(arc, "w:gz") as t:
            t.add(data, arcname="var/lib/numen-pool")
            t.add(
                config or root / "config.numen.json",
                arcname=str(root).lstrip("/") + "/config.numen.json",
            )
            t.add(rdb, arcname=".redis-snapshot.rdb")
        enc = tmp / name
        subprocess.run(["age", "-r", recipient, "-o", str(enc), str(arc)], check=True)
        tag = tmp / "tag"
        tag.write_text(mac(enc, key) + "\n")
        for f in [enc, tag]:
            with f.open("rb") as fd:
                os.fsync(fd)
        os.replace(tag, str(dest) + ".hmac")
        os.replace(enc, dest)
        if not hmac.compare_digest(mac(dest, key), Path(str(dest) + ".hmac").read_text().strip()):
            raise ValueError("Backup verification after write failed")
        return dest


def decrypt(arc, identity, out, key):
    if len(key) < 32 or not hmac.compare_digest(
        mac(arc, key), Path(str(arc) + ".hmac").read_text().strip()
    ):
        raise ValueError("Backup authentication failed")
    subprocess.run(
        ["age", "-d", "-i", str(identity), "-o", str(out), str(arc)], check=True
    )
    with out.open("rb") as f:
        Path(str(out) + ".sha256").write_text(
            hashlib.file_digest(f, "sha256").hexdigest()
        )


if __name__ == "__main__":
    os.umask(0o077)
    key = Path("/etc/numen-backup/integrity.key").read_bytes()
    if sys.argv[1] == "decrypt":
        decrypt(*map(Path, sys.argv[2:]), key)
    else:
        root, out = map(Path, sys.argv[1:])
        c = json.loads(Path("/etc/numen-pool/config.numen.json").read_text())
        if c["numen"]["journal"] != "/var/lib/numen-pool/shares.jsonl" or c[
            "storage"
        ] != {"network": "tcp", "host": "127.0.0.1", "port": 6379}:
            raise ValueError("Dedicated local Redis and standard journal required")
        recipient = Path("/etc/numen-backup/recipient").read_text().strip()
        with tempfile.TemporaryDirectory(dir=out) as tmp:
            rdb = Path(tmp) / "dump.rdb"
            subprocess.run(
                ["redis-cli", "-h", "127.0.0.1", "-p", "6379", "--rdb", str(rdb)],
                check=True,
            )
            subprocess.run(["redis-check-rdb", str(rdb)], check=True)
            print(
                archive(
                    root,
                    Path("/var/lib/numen-pool"),
                    rdb,
                    out,
                    recipient,
                    key,
                    Path("/etc/numen-pool/config.numen.json"),
                )
            )
