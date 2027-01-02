import unittest
from unittest.mock import patch
from pathlib import Path
from release import version,stage,ROOT

class ReleaseTest(unittest.TestCase):
    def test_version(self):
        self.assertGreater(version("v1.0.10"),version("1.0.9"))
        for s in ["1.0.4-rc", "v1.0.4/../", "1.1"]:
            with self.assertRaises(ValueError):
                version(s)
    def test_separate(self):
        with patch("release.subprocess.run") as run:
            for path in [ROOT,ROOT.parent,ROOT/"scripts"]:
                with self.assertRaises(ValueError):
                    stage(path)
            run.assert_not_called()

if __name__=="__main__":
    unittest.main()
