import hashlib
import tempfile
import unittest
from pathlib import Path

from exclusive_tun import prepare_exclusive_tun, SOURCE_SHA256

SOURCE = Path.home() / "go/pkg/mod/github.com/sagernet/sing-tun@v0.9.7-0.20261215065133-72d5a0b1f096"


class ExclusiveTunTest(unittest.TestCase):
    def test_isolated_adaptation(self):
        before = (SOURCE / "tun_linux.go").read_bytes()
        with tempfile.TemporaryDirectory() as work:
            copied = Path(work) / "tun"
            prepare_exclusive_tun(SOURCE, copied)
            modified = (copied / "tun_linux.go").read_text()
            self.assertIn('if runtime.GOOS == "android" {\n\t\tflags |= unix.IFF_TUN_EXCL', modified)
            self.assertEqual((SOURCE / "tun_linux.go").read_bytes(), before)
            self.assertEqual(hashlib.sha256(before).hexdigest(), SOURCE_SHA256)
            with self.assertRaises(ValueError):
                prepare_exclusive_tun(copied, Path(work) / "again")


if __name__ == "__main__":
    unittest.main()
