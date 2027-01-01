"""Run a local UI scenario with durable output and an explicit terminal status."""
import argparse
import os
from pathlib import Path
import signal
import subprocess
import time

from capture_log import capture


def run(command, destination, timeout):
    stream = destination.with_suffix(destination.suffix + ".stream")
    if destination.exists() or stream.exists():
        raise FileExistsError("Use a new report path")
    destination.parent.mkdir(parents=True, exist_ok=True)
    with stream.open("xb") as output:
        child = subprocess.Popen(command, stdout=output, stderr=subprocess.STDOUT,
                                 start_new_session=True)
        try:
            def read():
                text = stream.read_text(errors="replace")
                code = child.poll()
                if code is not None:
                    text += "\nZMLAB DONE\n" if code == 0 else "\nZMLAB process FAIL exit-" + str(code) + "\n"
                return text
            # Only the process exit may finish the scenario. Prevent marker
            # text printed by a child from masking a later nonzero exit.
            def snapshot():
                text = read()
                if child.poll() is None:
                    text = text.replace("ZMLAB DONE", "ZMLAB pending")
                return text
            outcome = capture(snapshot, destination, timeout, interval=0.1)
            if child.poll() is None:
                os.killpg(child.pid, signal.SIGTERM)
                try:
                    child.wait(timeout=3)
                except subprocess.TimeoutExpired:
                    os.killpg(child.pid, signal.SIGKILL)
                    child.wait()
            # Record timeout as a terminal result without losing progress.
            with destination.open("a") as report:
                report.write("\nUI result " + outcome + "\n")
            return outcome
        finally:
            # Descendant browsers must not outlive the isolated scenario.
            try:
                os.killpg(child.pid, signal.SIGKILL)
            except ProcessLookupError:
                pass
            child.wait()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--timeout", type=float, default=60)
    parser.add_argument("command", nargs=argparse.REMAINDER)
    args = parser.parse_args()
    if not args.command or args.timeout <= 0:
        parser.error("Provide a command and a positive timeout")
    result = run(args.command, args.out, args.timeout)
    print(result)
    raise SystemExit(0 if result == "complete" else 1)
