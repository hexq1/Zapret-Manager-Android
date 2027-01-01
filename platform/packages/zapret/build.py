"""Build API 1 ZIPs. Use an external Ed25519 signer, never an APK signing key."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

here = Path(__file__).resolve().parent
platform = here.parents[1]
sys.path.insert(0,str(platform/'tools'))
from package import package

def run(*cmd,**kwargs):
    return subprocess.run(cmd,check=True,**kwargs)

def sha(b):
    return hashlib.sha256(b).hexdigest()

def verified(folder, pin):
    for path, digest in pin['files'].items():
        p = folder/path
        if not p.exists() or sha(p.read_bytes()) != digest:
            raise ValueError(f'Check {p} against {pin["repo"]}@{pin["commit"]}')

parser=argparse.ArgumentParser()
for option in ['stressozz','flow','signer','out']:
    parser.add_argument('--'+option,required=True,type=Path)
parser.add_argument('--publisher', required=True)
parser.add_argument('--update-test',action='store_true')
args=parser.parse_args()
pins=json.loads((here/'sources.json').read_text())
for source,pin in pins.items():
    verified(getattr(args,source),pin)
manifest=json.loads((here/'manifest.json').read_text())
manifest['Publisher']=args.publisher
if len(bytes.fromhex(args.publisher))!=32:
    raise ValueError('Ed25519 public key required')
args.out.mkdir(parents=True,exist_ok=False)
with tempfile.TemporaryDirectory() as work:
    root=Path(work)/'payload'
    run(sys.executable,here/'prepare.py',args.stressozz,args.flow,root)
    run('node','--input-type=module','--check',input=(root/'resources/page.js').read_bytes())
    for source in root.rglob('*.sh'):
        run('sh','-n',source)
    run('go','test','-count=1','./...',cwd=here/'adapter',env=dict(os.environ,PAYLOAD=str(root)))
    cc=Path(os.environ['NDK_ROOT'])/'toolchains/llvm/prebuilt/linux-x86_64/bin/aarch64-linux-android30-clang'
    run('go','build','-trimpath','-buildvcs=false','-ldflags','-s -w','-o',root/'bin/control','.',
        cwd=here/'adapter',env=dict(os.environ,GOOS='android',GOARCH='arm64',CGO_ENABLED='1',CC=str(cc)))
    files={str(p.relative_to(root)):p.read_bytes() for p in sorted(root.rglob('*')) if p.is_file()}
    files['resources/sources.json']=(here/'sources.json').read_bytes()
    for name in ['nfqws','control','zm-launch']:
        elf=files['bin/'+name]
        if elf[:5]!=b'\x7fELF\x02' or elf[18:20]!=b'\xb7\x00':
            raise ValueError(name+' is not ARM64')
    def sign(raw):
        return run(args.signer,input=raw,stdout=subprocess.PIPE).stdout
    def emit():
        name='zapret-'+manifest['Version']+'-arm64.zip'
        item=package(manifest,files,sign,args.out/name)
        item['URL']=name
        print(name,item['SHA256'])
        return item
    item=emit()
    if args.update_test:
        manifest.update(Version='1.0.3-test',Revision=manifest['Revision']+1)
        manifest['Pages'][0]['Title']='Zapret · 1.0.3'
        manifest['Pages'][0].pop('Translations')
        files['resources/page.js']=files['resources/page.js'].replace('Профили и диагностика'.encode(),'Диагностика и профили'.encode())
        emit()
    (args.out/'catalog.json').write_text(json.dumps([item],ensure_ascii=False,indent=2)+'\n')
    (args.out/'PUBLISHER').write_text(args.publisher+'\n')
    sums=''.join(f'{sha(p.read_bytes())}  {p.name}\n' for p in sorted(args.out.iterdir()))
    (args.out/'SHA256SUMS').write_text(sums)
