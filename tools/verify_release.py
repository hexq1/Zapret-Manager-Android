"""Verify a downloaded release checksum set using its independently trusted key."""
import hashlib
from pathlib import Path
import re
import sys
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PublicKey
root = Path(sys.argv[1])
key = bytes.fromhex((root / 'publisher.hex').read_text().strip())
raw = (root / 'SHA256SUMS').read_bytes()
Ed25519PublicKey.from_public_bytes(key).verify((root / 'SHA256SUMS.sig').read_bytes(), raw)
seen = set()
for row in raw.decode('ascii').splitlines():
    match = re.fullmatch(r'([a-f0-9]{64})  ([A-Za-z0-9._+-]+)', row)
    if not match or match[2] in seen:
        raise ValueError('Unsafe or duplicate checksum entry')
    seen.add(match[2])
    path = root / match[2]
    if path.is_symlink() or hashlib.sha256(path.read_bytes()).hexdigest() != match[1]:
        raise ValueError('Checksum mismatch: ' + match[2])
    print('PASS', match[2])
if not seen:
    raise ValueError('Empty checksum set')
print('PASS Ed25519 checksum signature;', len(seen), 'files')
