"""Pack a directory. Signing is delegated to the caller, no key files in the tree."""
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import zipfile

def package(manifest, files, sign, destination):
    if 'bin/control' not in files:
        raise ValueError('bin/control missing')
    manifest = dict(manifest, Files={name:hashlib.sha256(data).hexdigest() for name,data in files.items()})
    raw = json.dumps(manifest, sort_keys=True, ensure_ascii=False, separators=(',',':')).encode()
    sig = sign(raw)
    if len(sig) != 64:
        raise ValueError('expected a raw Ed25519 signature')
    with zipfile.ZipFile(destination, 'x', zipfile.ZIP_DEFLATED) as z:
        z.writestr('manifest.json',raw)
        z.writestr('manifest.sig',sig)
        for name,data in files.items():
            z.writestr(name,data)
    return dict(ID=manifest['ID'], Name=manifest['Name'], Version=manifest['Version'],
                Revision=manifest['Revision'],Description=manifest['Description'],
                Dependencies=manifest.get('Dependencies',{}), SHA256=hashlib.sha256(destination.read_bytes()).hexdigest())

if __name__ == '__main__':
    folder,output,signer=sys.argv[1:]
    root=Path(folder)
    files={}
    for path in sorted((root/'payload').rglob('*')):
        if path.is_symlink():
            raise ValueError(path)
        if path.is_file():
            files[path.relative_to(root/'payload').as_posix()]=path.read_bytes()
    item=package(json.loads((root/'manifest.json').read_text()), files,
                 lambda b:subprocess.run([signer],input=b,stdout=subprocess.PIPE,check=True).stdout,Path(output))
    print(json.dumps(item,ensure_ascii=False))
