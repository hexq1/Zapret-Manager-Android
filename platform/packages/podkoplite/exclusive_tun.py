"""Apply the Android-only exclusive-open adaptation to a private dependency copy."""
import hashlib
from pathlib import Path
import shutil

SOURCE_SHA256 = "f949ad436b5ba912cf4ffbaea50c2bbafa6feb15470ee38c4a481b8e40d7046c"
GUARD = "flags := unix.IFF_TUN | unix.IFF_NO_PI"


def prepare_exclusive_tun(source: Path, destination: Path):
    original = (source / "tun_linux.go").read_bytes()
    if hashlib.sha256(original).hexdigest() != SOURCE_SHA256:
        raise ValueError("Review the pinned sing-tun open implementation")
    code = original.decode()
    if code.count(GUARD) != 1:
        raise ValueError("Unexpected TUN flag initialization")
    shutil.copytree(source, destination, copy_function=shutil.copyfile)
    changed = code.replace(GUARD, GUARD + '''
	// Android root services must not attach an existing named interface.
	if runtime.GOOS == "android" {
		flags |= unix.IFF_TUN_EXCL
	}''', 1)
    (destination / "tun_linux.go").write_text(changed)
