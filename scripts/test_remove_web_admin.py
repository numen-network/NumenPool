import importlib.util, json, tempfile, unittest
from pathlib import Path
spec = importlib.util.spec_from_file_location("cleanup", Path(__file__).with_name("remove-web-admin.py"))
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)

class CleanupTest(unittest.TestCase):
    def test_preserves_everything_else(self):
        with tempfile.TemporaryDirectory() as d:
            r = Path(d)
            (r/"secrets").mkdir()
            expected = {"api":{"port":20000,"poolName":"3DPool"},"numen":{"payouts":{"enabled":True}},"poolAddress":{"address":"public"}}
            cfg = r/"config.numen.json"
            cfg.write_text(json.dumps(dict(expected,api=dict(expected["api"],admin={"passwordHashFile":"/some/unrelated/file"}))))
            for name in m.CREDENTIALS: (r/"secrets"/name).write_text("obsolete")
            for p in [r/"secrets/wallet.enc",r/"secrets/wallet.enc.budget",r/"shares.jsonl"]:
                p.write_bytes(b"keep")
            self.assertTrue(m.clean(r))
            self.assertEqual(json.loads(cfg.read_text()),expected)
            self.assertEqual(cfg.stat().st_mode & 0o777,0o600)
            for name in m.CREDENTIALS: self.assertFalse((r/"secrets"/name).exists())
            for p in [r/"secrets/wallet.enc",r/"secrets/wallet.enc.budget",r/"shares.jsonl"]:
                self.assertEqual(p.read_bytes(),b"keep")
            self.assertFalse(m.clean(r))
    def test_draft_and_symlink_refused_before_changes(self):
        with tempfile.TemporaryDirectory() as d:
            r=Path(d); (r/"secrets").mkdir()
            cfg=r/"config.numen.json"; cfg.write_text('{"api":{"admin":{}}}')
            pending=r/"config.numen.json.pending";pending.write_text("{}")
            with self.assertRaisesRegex(ValueError,"Pending"): m.clean(r)
            self.assertIn("admin",cfg.read_text())
            pending.unlink()
            target=r/"wallet";target.write_text("keep")
            (r/"secrets/admin.hash").symlink_to(target)
            with self.assertRaisesRegex(ValueError,"non-regular"): m.clean(r)
            self.assertEqual(target.read_text(),"keep")
            self.assertIn("admin",cfg.read_text())

if __name__=="__main__":unittest.main()
