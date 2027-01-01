import tempfile
import unittest
from pathlib import Path
from capture_log import capture


class CaptureTest(unittest.TestCase):
    def run_capture(self, samples):
        now = [0]
        source = iter(samples)
        def advance(_):
            now[0] += 1
        with tempfile.TemporaryDirectory() as work:
            path = Path(work) / "ui.log"
            result = capture(lambda: next(source, ""), path, 4,
                             clock=lambda: now[0], sleep=advance)
            return result, path.read_text() if path.exists() else None

    def test_exit_does_not_erase_progress(self):
        self.assertEqual(self.run_capture(["ZMLAB icons OK\n", "", ""]),
                         ("timeout", "ZMLAB icons OK\n"))

    def test_completion_and_failure(self):
        self.assertEqual(self.run_capture(["ZMLAB DONE\n"])[0], "complete")
        self.assertEqual(self.run_capture(["ZMLAB x FAIL check-save\nZMLAB DONE\n"])[0],
                         "failed")
        self.assertEqual(self.run_capture(["ZMLAB startup failed\n"])[0], "failed")
        self.assertEqual(self.run_capture(["ZMLAB DONE later\n"])[0], "timeout")

    def test_empty_source(self):
        self.assertEqual(self.run_capture([]), ("no-output", None))


if __name__ == "__main__":
    unittest.main()
