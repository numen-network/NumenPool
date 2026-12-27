import unittest, os, subprocess, tempfile, shutil
from pathlib import Path
from online_backup import capture, archive, decrypt


class TestBackup(unittest.TestCase):
    def test_snapshot(self):
        with tempfile.TemporaryDirectory() as tmp:
            r = Path(tmp)
            s = r / "state"
            s.mkdir()
            (s / "shares.jsonl").write_bytes(b"{}\n")
            capture(s, r / "copy")
            self.assertEqual((r / "copy/shares.jsonl").read_bytes(), b"{}\n")
            (s / "bad").symlink_to("/etc/hosts")
            with self.assertRaises(ValueError):
                capture(s, r / "copy2")

    @unittest.skipUnless(
        shutil.which("age") and shutil.which("age-keygen"), "age CLI missing"
    )
    def test_roundtrip(self):
        with tempfile.TemporaryDirectory() as tmp:
            r = Path(tmp)
            s = r / "state"
            s.mkdir()
            (s / "shares.jsonl").write_bytes(b"{}\n")
            (r / "config.numen.json").write_text("{}")
            (r / "dump").write_bytes(b"test")
            identity = r / "key"
            subprocess.run(
                ["age-keygen", "-o", identity], stderr=subprocess.DEVNULL, check=True
            )
            pub = subprocess.check_output(
                ["age-keygen", "-y", identity], text=True
            ).strip()
            key = os.urandom(32)
            f = archive(r, s, r / "dump", r, pub, key)
            decrypt(f, identity, r / "plain", key)
            subprocess.run(
                [
                    "python3",
                    Path(__file__).with_name("restore-backup.py"),
                    r / "plain",
                    r / "stage",
                ],
                check=True,
            )
            self.assertEqual(
                (r / "stage/var/lib/numen-pool/shares.jsonl").read_bytes(), b"{}\n"
            )
            f.write_bytes(b"invalid")
            with self.assertRaises(ValueError):
                decrypt(f, identity, r / "bad", key)


if __name__ == "__main__":
    unittest.main()
