"""Optional real Redis recovery smoke test, isolated loopback ports."""

import socket, os, tempfile, shutil, unittest, subprocess, time
from pathlib import Path
from online_backup import archive, decrypt


@unittest.skipUnless(
    all(
        shutil.which(x)
        for x in ("age", "age-keygen", "redis-server", "redis-cli", "redis-check-rdb")
    ),
    "Redis or age CLI unavailable",
)
class RedisSnapshot(unittest.TestCase):
    def test_redis_archive(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            state = root / "state"
            state.mkdir()
            (root / "config.numen.json").write_text("{}")
            (state / "shares.jsonl").write_text("{}\n")
            key = os.urandom(32)
            identity = root / "key"

            def start(folder):
                with socket.socket() as sk:
                    sk.bind(("127.0.0.1", 0))
                    port = str(sk.getsockname()[1])
                pw = os.urandom(20).hex()
                p = subprocess.Popen(
                    [
                        "redis-server",
                        "--port",
                        port,
                        "--bind",
                        "127.0.0.1",
                        "--requirepass",
                        pw,
                        "--dir",
                        folder,
                        "--save",
                        "",
                    ],
                    stdout=subprocess.DEVNULL,
                )

                def cli(*args):
                    return subprocess.check_output(
                        ["redis-cli", "-h", "127.0.0.1", "-p", port, *args],
                        env={**os.environ, "REDISCLI_AUTH": pw},
                        text=True,
                        timeout=15,
                    ).strip()

                for _ in range(200):
                    if p.poll() != None:
                        break
                    try:
                        with socket.create_connection(
                            ("127.0.0.1", int(port)), timeout=0.2
                        ):
                            pass
                        if cli("ping") == "PONG":
                            return p, cli
                    except OSError:
                        pass
                    time.sleep(0.02)
                p.terminate()
                p.wait()
                self.fail("Redis unavailable")

            subprocess.run(
                ["age-keygen", "-o", identity], stderr=subprocess.DEVNULL, check=True
            )
            pub = subprocess.check_output(
                ["age-keygen", "-y", identity], text=True
            ).strip()
            p, cli = start(root)
            try:
                self.assertEqual(cli("set", "rc6:key", "before"), "OK")
                cli("--rdb", root / "online.rdb")
                protected = archive(root, state, root / "online.rdb", root, pub, key)
                self.assertEqual(cli("set", "rc6:key", "after"), "OK")
                decrypt(protected, identity, root / "clear", key)
                subprocess.run(
                    [
                        "python3",
                        Path(__file__).with_name("restore-backup.py"),
                        root / "clear",
                        root / "restore",
                    ],
                    check=True,
                )
                rdb = root / "restore/.redis-snapshot.rdb"
                subprocess.run(
                    ["redis-check-rdb", rdb], check=True, stdout=subprocess.DEVNULL
                )
                rdb.rename(root / "restore/dump.rdb")
                clone, read = start(root / "restore")
                try:
                    self.assertEqual(read("get", "rc6:key"), "before")
                    self.assertEqual(cli("get", "rc6:key"), "after")
                finally:
                    clone.terminate()
                    clone.wait()
            finally:
                p.terminate()
                p.wait()


if __name__ == "__main__":
    unittest.main()
