"""ADB integration checks for an isolated development install of zm-platform."""
import hashlib
import io
import json
from pathlib import Path
import subprocess
import sys
import zipfile

fixtures=Path(sys.argv[1])
exe='for p in /data/adb/modules/zm-platform /data/adb/modules_update/zm-platform; do if [ -x $p/bin/zm-platform ]; then exec $p/bin/zm-platform; fi; done; exit 127'
def call(op,ID='',payload=b'',error=None,**args):
    message=json.dumps(dict(Op=op,ID=ID,**args),separators=(',',':')).encode()+b'\n'+payload
    result=subprocess.run(['adb','shell','-T',"su -c '"+exe+"'"],input=message,stdout=subprocess.PIPE,timeout=40)
    reply=json.loads(result.stdout)
    if error:
        assert error in reply.get('error',''),reply.get('error','unexpected success')
    else:
        assert 'result' in reply,reply.get('error')
    print(op,ID,error or 'OK',flush=True)
    return reply.get('result')
def install(*names):
    batch=b''
    archives=[]
    approvals={}
    for name in names:
        b=(fixtures/(name+'.zip')).read_bytes()
        manifest=json.loads(zipfile.ZipFile(io.BytesIO(b)).read('manifest.json'))
        sha=hashlib.sha256(b).hexdigest()
        archives.append(dict(Size=len(b),SHA256=sha,ID=manifest['ID']))
        approvals[sha]=manifest['Publisher']
        batch+=b
    call('install',payload=batch,Archives=archives,Approve=approvals)
a,b,c='test_probe','test_child','test_rival'
def snapshot():return call('snapshot')
s=snapshot()
assert set(s['packages'])<={a,b,c},'Use only with test fixtures'
assert not any(k not in [a,b,c] for k in s['config']['Settings']),'Non-test settings found'
if sys.argv[2]=='exercise':
    if a not in s['packages']: install('probe-1')
    assert snapshot()['status'][a]=='stopped'
    call('configure',a,Mode='exclusive',Values={'note':'проверка'})
    call('rpc',a,Method='start',error='RPC denied')
    install('child-1','rival-1')
    call('configure',c,Mode='exclusive')
    call('remove',a,error='requires')
    call('start',b)
    s=snapshot()
    assert s['status'][a]==s['status'][b]=='running' and s['owners']['dns']==a
    call('stop',a,error='requires')
    call('stop',b)
    call('restart',a)
    call('start',c,error='Конфликт запуска')
    call('configure',c,Mode='broken')
    call('switch',c,error='intentional failure')
    assert snapshot()['status'][a]=='running'
    call('configure',c,Mode='exclusive')
    call('switch',c)
    assert snapshot()['owners']['dns']==c
    call('stop',c)
    call('configure',c,Mode='local')
    call('start',c)
    call('start',a)
    call('stop',a)
    call('stop',c)
    call('automation',a,Auto=True,Hour=-1)
    call('boot')
    assert snapshot()['status'][a]=='running'
    call('stop',a)
    call('automation',a,Auto=False,Hour=-1)
    saved=call('backup')
    call('configure',a,Mode='local',Values={'note':'temp'})
    call('restore',Backup=saved)
    assert 'проверка' in call('rpc',a,Method='inspect')
    call('remove',b)
    call('remove',c)
    install('probe-2')
    install('probe-2')
    corrupt=(fixtures/'probe-1.zip').read_bytes()[:-32]
    call('install',Archives=[dict(Size=len(corrupt))],payload=corrupt,error='zip')
    s=snapshot()
    assert s['rollback'][a]=='1.0' and len(s['packages'][a]['Meta']['Pages'])==2
    assert s['config']['Settings'][a]['Values']['note']=='проверка'
elif sys.argv[2]=='finish':
    if s['packages'][a]['Meta']['Revision']==2:call('rollback',a)
    assert snapshot()['packages'][a]['Meta']['Revision']==1
    call('remove',a)
    assert not snapshot()['packages']
    install('probe-1')
    assert 'проверка' in call('rpc',a,Method='inspect')
    call('remove',a)
    assert not snapshot()['packages']
else: raise ValueError('exercise or finish')
