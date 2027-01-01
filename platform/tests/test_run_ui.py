from pathlib import Path
import sys
import tempfile
import unittest

from run_ui import run


class RunnerTest(unittest.TestCase):
    def exercise(self, source, timeout=2):
        with tempfile.TemporaryDirectory() as work:
            path = Path(work) / "report"
            outcome = run([sys.executable, "-u", "-c", source], path, timeout)
            text = path.read_text()
            with self.assertRaises(FileExistsError):
                run([sys.executable, "-c", ""], path, timeout)
            return outcome, text

    def test_completed_process(self):
        outcome, text = self.exercise("print('real output')")
        self.assertEqual(outcome, "complete")
        self.assertIn("real output", text)

    def test_early_marker_cannot_hide_failure(self):
        outcome, text = self.exercise("print('ZMLAB DONE');import time;time.sleep(.2);raise SystemExit(7)")
        self.assertEqual(outcome, "failed")
        self.assertIn("exit-7", text)

    def test_timeout_preserves_progress(self):
        outcome, text = self.exercise("print('progress');import time;time.sleep(30)", .4)
        self.assertEqual(outcome, "timeout")
        self.assertIn("progress", text)


if __name__ == "__main__":
    unittest.main()
