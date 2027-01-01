"""Pack a developer ZIP from local sources and an external Ed25519 signer."""
import argparse
import json
import os
from pathlib import Path
import subprocess as sp
import sys
import tempfile
from prepare import here, prepare
sys.path.insert(0,str(here.parents[1]/'tools'))
from package import package

parser = argparse.ArgumentParser()
for name in ('upstream','native','box','out','signer','publisher'):
    parser.add_argument('--'+name, type=Path, required=True)
parser.add_argument('--test-update',action='store_true')
args=parser.parse_args()
def run(*a, **kw):
    return sp.run(a,check=True,**kw)

files=prepare(args.upstream)
run('node','--input-type=module','--check',input=files['resources/page.js'])
for name in ('bin/netshift','bin/forkozz','bin/generator'):
    run('sh','-n',input=files[name])
manifest=json.loads((here/'manifest.json').read_text())
manifest['Publisher']=args.publisher.read_text().strip()
if len(bytes.fromhex(manifest['Publisher']))!=32:
    raise ValueError('Invalid publisher')
pin='e9c1af7515507aaed92385553fc7add38fbe5d2f'
if sp.check_output(['git','rev-parse','HEAD'],cwd=args.box).decode().strip()!=pin:
    raise ValueError('Check sing-box revision')
run('git','diff','--quiet','HEAD',cwd=args.box)
cc=Path(os.environ['NDK_ROOT'])/'toolchains/llvm/prebuilt/linux-x86_64/bin/aarch64-linux-android30-clang'
env=dict(os.environ,GOOS='android',GOARCH='arm64',CGO_ENABLED='1',CC=str(cc))
with tempfile.TemporaryDirectory() as work:
    for folder,name in [('adapter','control'),('importer','zm-import'),(args.box,'sing-box')]:
        flags=['-trimpath','-buildvcs=false','-mod=readonly','-o',work+'/'+name]
        if name=='sing-box':
            run('go','build',*flags,'-tags','with_quic,with_wireguard,with_gvisor,with_utls,with_masque,with_clash_api',
                '-ldflags','-s -w -X github.com/sagernet/sing-box/constant.Version='+manifest['Core'],'./cmd/sing-box',
                cwd=args.box,env=dict(env,CGO_ENABLED='0'))
        else:
            run('go','test','./...',cwd=here/folder)
            run('go','build',*flags,'-ldflags','-s -w','.',cwd=here/folder,env=env)
        files['bin/'+name]=Path(work,name).read_bytes()
for path in ('bin/ucode','bin/uci','bin/jq','lib/libucode.so','lib/fs.so','lib/uci.so','licenses/jq','licenses/json-c','licenses/ucode'):
    files[path]=(args.native/path).read_bytes()
for name,body in files.items():
    if name.startswith(('lib/','bin/')) and not body.startswith(b'#!/system/bin/sh'):
        if body[:5]!=b'\x7fELF\x02' or body[18:20]!=b'\xb7\x00':
            raise ValueError(name+' is not ARM64')
for name in ('LICENSE','NOTICE'):
    files['licenses/StressOzz-'+name]=(args.upstream/name).read_bytes()
files['licenses/NetShift']=(here/'upstream/netshift/LICENSE').read_bytes()
files['licenses/UCI']=(here/'licenses/UCI-LGPL-2.1').read_bytes()
files['licenses/sing-box']=(args.box/'LICENSE').read_bytes()
files['licenses/GPL-3.0']=(here.parents[2]/'LICENSE').read_bytes()
files['resources/REVISIONS']=(here/'upstream/REVISIONS').read_bytes()
def sign(raw):
    return sp.check_output([args.signer],input=raw)
args.out.mkdir(parents=True,exist_ok=True)
def emit():
    name='forkozz-'+manifest['Version']+'-arm64.zip'
    item=package(manifest,files,sign,args.out/name)
    run('unzip','-tq',args.out/name)
    print(item['SHA256'],name)
    return dict(item,URL=name)
item=emit()
if args.test_update:
    manifest.update(Version='0.1.5-test',Revision=6)
    emit()
(args.out/'catalog.json').write_text(json.dumps([item],ensure_ascii=False,indent=2)+'\n')
