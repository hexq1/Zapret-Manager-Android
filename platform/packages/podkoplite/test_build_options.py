import tempfile
import unittest
from pathlib import Path

from build import build


class AndroidTestOutputTest(unittest.TestCase):
    def test_test_binary_stays_outside_payload(self):
        with tempfile.TemporaryDirectory() as work:
            payload = Path(work) / "payload"
            for target in [payload, payload / "tests", payload / "bin/tests"]:
                with self.assertRaisesRegex(ValueError, "outside the package payload"):
                    build(payload, None, None, None, False, target)
            self.assertFalse(payload.exists())


if __name__ == "__main__":
    unittest.main()
