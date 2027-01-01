"""Prepare an isolated fixture using the pinned platform process implementation."""
import argparse
import hashlib
from pathlib import Path
import shutil
import subprocess as sp

root = Path(__file__).resolve().parents[2]
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("out", type=Path)
parser.add_argument("--test-binary", type=Path, required=True)
parser.add_argument("--android", action="store_true")
args = parser.parse_args()
args.out.mkdir(parents=True, exist_ok=False)
(args.out / "bin").mkdir()
shutil.copyfile(args.test_binary, args.out / "bin/control")
(args.out / "bin/control").chmod(0o700)
script = sp.check_output(["git", "-C", root, "show", "63ab4dd:standalone/module/lib/process.sh"])
(args.out / "process.sh").write_bytes(script)
if args.android:
    launcher = root / "standalone/module/bin/zm-launch"
    assert hashlib.sha256(launcher.read_bytes()).hexdigest() == "2e77ad50f6282cda419948132c5b9a2d9f8570a32ae69e37d9fcca4e4ebb01e0"
    shutil.copyfile(launcher, args.out / "bin/zm-launch")
else:
    sp.run(["cc", "-O2", root / "standalone/native/launcher/main.c", "-o", args.out / "bin/zm-launch"], check=True)
(args.out / "bin/zm-launch").chmod(0o700)
# Host applets execute the host tools; Android uses APatch's real BusyBox.
(args.out / "bin/multi").write_text('#!/bin/sh\nexec "$@"\n')
(args.out / "bin/multi").chmod(0o700)
(args.out / "worker-control.sh").write_text("""
set -eu
MODDIR=$ZM_PROCESS_FIXTURE
STATE=$ZM_TUN_WORKER_CHILD
LOG=$STATE
BB=$ZM_TEST_BUSYBOX
PROCESS_LOG_SILENT=1
log(){ :; }
. "$MODDIR/process.sh"
case "$1" in
 start) process_start podworker control '-test.run=^TestTUNWorkerChild$' -test.timeout=30s ;;
 status) process_running podworker control ;;
 pid) process_pid podworker control ;;
 stop) process_stop podworker control ;;
 *) exit 2 ;;
esac
""")
print("Prepared original process.sh and launcher fixture")
