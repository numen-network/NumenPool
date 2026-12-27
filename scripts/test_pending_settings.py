import hashlib, importlib.util, json, tempfile, unittest
from pathlib import Path
from unittest.mock import patch

spec=importlib.util.spec_from_file_location("pending",Path(__file__).with_name("apply-pending.py"))
m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m)

class PendingTest(unittest.TestCase):
    def test_relocate_and_resume(self):
        with tempfile.TemporaryDirectory() as d:
            a,b=Path(d)/"old"/"shares.jsonl",Path(d)/"new"/"shares.jsonl"
            a.parent.mkdir()
            a.write_bytes(b"share\n")
            Path(str(a)+".blocks.jsonl").write_bytes(b"block\n")
            acc=Path(str(a)+".accounting");acc.mkdir()
            (acc/"policy.json").write_bytes(b"policy")
            (acc/"payouts").mkdir();(acc/"payouts"/"intent").write_bytes(b"payment")
            m.relocate(a,b)
            for s in ("",".blocks.jsonl",".accounting"):
                self.assertEqual(m.manifest(Path(str(a)+s)),m.manifest(Path(str(b)+s)))
            m.relocate(a,b)
            b.write_bytes(b"changed")
            with self.assertRaises(ValueError):m.relocate(a,b)
            self.assertEqual(a.read_bytes(),b"share\n")

    def test_stale_draft(self):
        with tempfile.TemporaryDirectory() as d:
            root=Path(d);cfg=root/"config.numen.json";cfg.write_text("{}")
            draft=Path(str(cfg)+".pending");draft.write_text(json.dumps({"baseVersion":"stale","config":{"changed":True}}))
            with patch.object(m,"ROOT",root):
                with self.assertRaisesRegex(ValueError,"changed since draft"):m.main()
            self.assertEqual(cfg.read_text(),"{}")
            self.assertTrue(draft.exists())

if __name__=="__main__":unittest.main()
