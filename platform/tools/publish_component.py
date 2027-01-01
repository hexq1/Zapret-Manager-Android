"""Publish one pre-tested signed Dev component. Signing remains an external local tool.

Never run from the working project: --checkout must be the clean public repository.
A dry-run verifies inputs and produces a plan without signing, writing or networking.
"""
import argparse
import base64
import hashlib
import json
from pathlib import Path
import re
import subprocess as sp
import time
import zipfile
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PublicKey

REPO='hexq1/Zapret-Manager-Android-Packages'
REMOTE='https://github.com/'+REPO+'.git'

def signed_package(path,public):
    with zipfile.ZipFile(path) as z:
        names=z.namelist()
        if len(names)>1024 or len(names)!=len(set(names)):raise ValueError('ZIP entry limit or duplicates')
        raw=z.read('manifest.json');meta=json.loads(raw)
        if meta['Publisher']!=public.hex():raise ValueError('Publisher is not the trusted repository publisher')
        Ed25519PublicKey.from_public_bytes(public).verify(z.read('manifest.sig'),raw)
        if set(names)!=set(meta['Files'])|{'manifest.json','manifest.sig'}:raise ValueError('Undeclared ZIP entries')
        for name,sha in meta['Files'].items():
            if not re.fullmatch(r'[A-Za-z0-9._/-]{1,160}',name) or '..' in Path(name).parts or name.startswith('/'):raise ValueError('Unsafe ZIP path')
            info=z.getinfo(name)
            if info.file_size>64<<20 or hashlib.sha256(z.read(name)).hexdigest()!=sha:raise ValueError('Invalid member hash or size')
        if not re.fullmatch(r'[a-z][a-z0-9_-]{0,47}',meta['ID']) or not 1<=meta['Revision']<=2147483647:raise ValueError('Invalid ID or revision')
        if not re.fullmatch(r'[A-Za-z0-9._+-]{1,64}',meta['Version']):raise ValueError('Invalid version')
    return meta

def verified_catalog(path,public):
    env=json.loads(path.read_bytes());raw=base64.b64decode(env['Payload'],validate=True)
    if env['Schema']!=1 or env['Key']!=public.hex():raise ValueError('Wrong catalog publisher')
    Ed25519PublicKey.from_public_bytes(public).verify(base64.b64decode(env['Signature'],validate=True),raw)
    body=json.loads(raw)
    if body['Schema']!=1 or body['Channel']!='dev':raise ValueError('Dev channel required')
    return body

def merged_items(previous,item):
    old=next((x for x in previous if x['ID']==item['ID']),None)
    if old and item['Revision']<=old['Revision']:raise ValueError('Published revision must increase')
    return sorted([x for x in previous if x['ID']!=item['ID']]+[item],key=lambda x:x['ID'])

def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--checkout',type=Path,required=True);p.add_argument('--zip',type=Path,required=True)
    p.add_argument('--source',type=Path);p.add_argument('--notes',type=Path);p.add_argument('--signer',type=Path)
    p.add_argument('--dry-run',action='store_true');a=p.parse_args()
    root=a.checkout.resolve();artifact=a.zip.resolve();source=a.source.resolve() if a.source else None
    if sp.check_output(['git','remote','get-url','origin'],cwd=root,text=True).strip()!=REMOTE:raise ValueError('Only the authorized clean package repository is accepted')
    if sp.check_output(['git','status','--porcelain'],cwd=root,text=True).strip():raise ValueError('Clean publication checkout required')
    public=bytes.fromhex((root/'publisher.hex').read_text().strip());meta=signed_package(artifact,public)
    if 'GPL' in meta['License'] and source is None:raise ValueError('Corresponding source archive required for this component')
    if source and (not source.is_file() or source.stat().st_size>128<<20):raise ValueError('Invalid source archive')
    channel=root/'channels/dev.json';previous=verified_catalog(channel,public)
    tag='dev-'+meta['ID']+'-'+meta['Version']+'-r'+str(meta['Revision'])
    url='https://github.com/'+REPO+'/releases/download/'+tag+'/'
    item={k:meta[k] for k in ['ID','Name','Version','Revision','Description','Dependencies']}
    item.update(URL=url+artifact.name,SHA256=hashlib.sha256(artifact.read_bytes()).hexdigest(),InstallConflicts=meta.get('InstallConflicts',[]))
    if source:item.update(SourceURL=url+source.name,SourceSHA256=hashlib.sha256(source.read_bytes()).hexdigest())
    items=merged_items(previous['Items'],item);now=int(time.time())
    body={'Schema':1,'Channel':'dev','Sequence':max(now,previous['Sequence']+1),'Created':now,'Expires':now+14*86400,'Items':items}
    print(json.dumps({'ID':meta['ID'],'Revision':meta['Revision'],'tag':tag,'catalogItems':len(items),'dryRun':a.dry_run}))
    if a.dry_run:return
    if a.signer is None or a.notes is None:raise ValueError('--signer and reviewed --notes required')
    payload=json.dumps(body,sort_keys=True,ensure_ascii=False,separators=(',',':')).encode()
    signature=sp.check_output([str(a.signer.resolve())],input=payload)
    Ed25519PublicKey.from_public_bytes(public).verify(signature,payload)
    env={'Schema':1,'Key':public.hex(),'Payload':base64.b64encode(payload).decode(),'Signature':base64.b64encode(signature).decode()}
    # Upload first. If upload fails, no catalog points at absent assets.
    assets=[str(artifact)]+([str(source)] if source else [])
    sp.run(['gh','release','create',tag,*assets,'--repo',REPO,'--target','main','--prerelease','--title',meta['Name']+' '+meta['Version'],'--notes-file',str(a.notes.resolve())],check=True)
    channel.write_text(json.dumps(env,sort_keys=True,separators=(',',':'))+'\n')
    sp.run(['git','add','channels/dev.json'],cwd=root,check=True)
    sp.run(['git','commit','-m','Publish Dev '+meta['ID']+' revision '+str(meta['Revision'])],cwd=root,check=True)
    sp.run(['git','-c','credential.helper=!gh auth git-credential','push','origin','main'],cwd=root,check=True)

if __name__=='__main__':main()
