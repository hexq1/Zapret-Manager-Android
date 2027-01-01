"""Preserve nonempty UI log snapshots and report explicit completion."""
import argparse
from pathlib import Path
import subprocess
import time


def capture(read, destination, timeout, interval=1, clock=time.monotonic, sleep=time.sleep):
    deadline = clock() + timeout
    last = ""
    while clock() < deadline:
        snapshot = read()
        if snapshot.strip():
            last = snapshot
            temporary = destination.with_suffix(destination.suffix + ".tmp")
            temporary.write_text(snapshot)
            temporary.replace(destination)
            lines = snapshot.splitlines()
            failed = any(" FAIL " in line or "startup failed" in line for line in lines)
            done = any(line.strip().endswith("ZMLAB DONE") for line in lines)
            if failed:
                return "failed"
            if done:
                return "complete"
        sleep(interval)
    return "timeout" if last else "no-output"


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--timeout", type=float, default=45)
    parser.add_argument("command", nargs=argparse.REMAINDER)
    args = parser.parse_args()
    if not args.command or args.timeout <= 0:
        parser.error("Provide a bounded command and a positive timeout")
    def read():
        result = subprocess.run(args.command, capture_output=True, text=True,
                                timeout=min(10, args.timeout), check=True)
        return result.stdout
    try:
        outcome = capture(read, args.out, args.timeout)
    except (OSError, subprocess.SubprocessError) as error:
        parser.exit(2, "Log command failed: " + type(error).__name__ + "\n")
    print(outcome)
    raise SystemExit(0 if outcome == "complete" else 1)
