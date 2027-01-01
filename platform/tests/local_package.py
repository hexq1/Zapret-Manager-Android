"""Sign one locally built test ZIP with an in-memory throwaway publisher.
Never use a test ZIP to update a real installation.
"""
import json
from pathlib import Path
import sys
import zipfile
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

sys.path.insert(0,str(Path(__file__).resolve().parents[1]/'tools'))
from package import package


def build(manifest, payload, output):
    meta = json.loads(manifest.read_text())
    key = Ed25519PrivateKey.generate()
    meta['Publisher'] = key.public_key().public_bytes_raw().hex()
    files = {}
    for path in payload.rglob('*'):
        if path.is_symlink():
            raise ValueError('Refusing symlink')
        if path.is_file():
            name = path.relative_to(payload).as_posix()
            if not name.startswith(('bin/', 'resources/', 'licenses/', 'lib/')):
                raise ValueError('Unexpected payload file')
            files[name] = path.read_bytes()
    item = package(meta, files, key.sign, output)
    with zipfile.ZipFile(output) as archive:
        key.public_key().verify(archive.read('manifest.sig'), archive.read('manifest.json'))
        if archive.testzip() is not None:
            raise ValueError('Bad test archive')
    print(item['SHA256'], output.name)


if __name__ == '__main__':
    build(*map(Path,sys.argv[1:]))
