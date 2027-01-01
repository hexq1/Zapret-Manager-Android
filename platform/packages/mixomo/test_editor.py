"""Private, network-free Mixomo editor transaction checks."""
import base64
import json
import os
from pathlib import Path
import subprocess as sp
import sys
import tempfile

groups="""groups:
- id: aa000001
  name: Video
  interface: Mihomo
  enable: true
  rules:
  - {id: ba000001, type: namespace, rule: example.org, enable: true}
  - {id: ba000002, type: subnet6, rule: "2001:db8::/32", enable: true}
"""


def test(payload,work):
    data=work/'mixomo.json'
    def rpc(method,*args,bad=False):
        before=data.read_bytes() if data.exists() else None
        proc=sp.run(['bin/control','rpc',method],cwd=payload,env={'PATH':'/usr/bin:/bin','ZM_DATA':str(work)},
                    capture_output=True,timeout=10,input=json.dumps({'args':args}).encode())
        assert not proc.returncode and not proc.stderr,method
        assert b'example.invalid' not in proc.stdout and b'private-key' not in proc.stdout
        result=json.loads(proc.stdout)
        if bad:
            assert 'error' in result and data.read_bytes()==before,method
        else:
            assert 'error' not in result,method
        return result
    assert rpc('config')['port']==7890 and not data.exists()
    assert rpc('subscription','https://example.invalid/a')['mode']=='created'
    assert rpc('filter','slow, old','Node X')['filter']=='slow|old|^Node X$'
    updated=rpc('subscription','https://example.invalid/b')
    assert updated['mode']=='updated' and updated['groups']==['GLOBAL','YouTube']
    assert updated['filter']=='slow|old|^Node X$'
    assert rpc('filter','new','Node Y')['filter']=='new|^Node Y$'
    assert rpc('filter','','')['filter']==''
    assert not rpc('rules',groups)['mt_all']
    assert rpc('preview','cdn.example.org')['Group']=='Video'
    assert rpc('preview','2001:db8::1')['Group']=='Video'
    assert not rpc('preview','192.0.2.44')['Matched']
    enabled=rpc('all_on')
    assert enabled['mt_all'] and rpc('preview','192.0.2.44')['Matched']
    assert rpc('rules',enabled['magitrickle'])['mt_all']
    rpc('rules',enabled['magitrickle'].replace('0.0.0.0/0','192.0.2.0/24'),bad=True)
    assert not rpc('all_off')['mt_all'] and not rpc('preview','192.0.2.44')['Matched']
    assert rpc('preview','cdn.example.org')['Group']=='Video'
    key=base64.b64encode(bytes(range(32))).decode()
    w=f'[Interface]\nPrivateKey = {key}\nAddress = 192.0.2.1/32\n[Peer]\nPublicKey = {key}\nEndpoint = 192.0.2.2:2408'
    rpc('warp_use',bad=True)
    for bad in [w.replace('192.0.2.1','999.0.2.1'),w.replace('192.0.2.2','999.0.2.2'),
                w+'\nAllowedIPs = 0.0.0.0/33',w+'\nPresharedKey = wrong']:
        rpc('warp',bad,bad=True)
    rpc('filter','slow','Node B')
    assert rpc('warp',w)['warp']
    previous=data.read_bytes()
    active=rpc('warp_use')
    assert active['subscription'] and active['using_warp'] and active['groups']==['GLOBAL']
    assert active['rules']==['MATCH,GLOBAL'] and rpc('config')['using_warp']
    state=json.loads(data.read_bytes())
    assert state['Config']==state['Warp'] and state['BeforeWarp']==json.loads(previous)['Config']
    rpc('warp_use',bad=True)
    rpc('clear',bad=True)
    rpc('subscription','https://example.invalid/blocked',bad=True)
    rpc('warp',w,bad=True)
    rpc('filter','other','other',bad=True)
    restored=rpc('warp_restore')
    assert not restored['using_warp'] and restored['filter']=='slow|^Node B$'
    assert data.read_bytes()==previous
    rpc('warp_restore',bad=True)
    assert rpc('config')['subscription']
    for method,arg in [('subscription','http://example.invalid'),('subscription','https://example.invalid/\nurl'),
                       ('warp','invalid'),('rules','invalid'),('rules',groups.replace('Mihomo','other')),
                       ('rules',groups.replace('aa000001','2a11c0de')),('rules',groups.replace('subnet6','subnet')),('rules',groups.replace('ba000002','ba000001')),
                       ('rules',groups+'---\ngroups: []'),('rules',groups+'"subscriptions": []')]:
        rpc(method,arg,bad=True)
    state=rpc('clear')
    assert not state['subscription'] and state['warp'] and state['mode']=='restored'
    assert data.stat().st_mode & 0o777==0o600 and list(work.iterdir())==[data]
    print('PASS Mixomo transactions, filters, group routing, IPv6, WARP activation and byte-exact rollback')


if __name__=='__main__':
    with tempfile.TemporaryDirectory() as work:
        test(sys.argv[1],Path(work))
