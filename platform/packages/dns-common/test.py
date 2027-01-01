"""Local config round trips with synthetic stamps, no upstream DNS requests."""
import base64
import json
import os
from pathlib import Path
import subprocess as sp
import sys
import tempfile
import tomllib


def check(payload,data):
    def call(method,*args):
        return json.loads(sp.check_output(['bin/control','rpc',method],cwd=payload,
                env={'PATH':'/usr/bin:/bin','ZM_DATA':str(data)},timeout=5,
                input=json.dumps(dict(args=args)).encode()))
    path=data/'config/dnscrypt/config.toml'
    assert call('config')==dict(configured=False)
    if payload.name=='doh':
        port=5053
        providers=json.loads((payload/'resources/providers.json').read_text())
        for name,url in providers.items():
            state=call('save',name,'192.0.2.1')
            assert state.get('url')==url,(name,state)
            assert call('config')==state
        assert call('save','google','2001:db8::1')['ip']=='2001:db8::1'
        assert len(providers)==28 and all('yandex' not in (k+' '+v).lower() for k,v in providers.items())
        page=(payload/'resources/page.js').read_text().lower()
        assert 'yandex' not in page and 'яндекс' not in page and '77.88.' not in page
        wire=bytes([2])+bytes(8)+bytes([13])+b'192.0.2.2:443'+bytes([0,15])+b'example.invalid'+bytes([10])+b'/dns-query'
        custom='sdns://'+base64.urlsafe_b64encode(wire).decode().rstrip('=')
        assert call('save',custom).get('url')=='https://example.invalid/dns-query'
        assert tomllib.loads(path.read_text())['static']['custom']['stamp']==custom
        invalid=[('unknown','192.0.2.1'),('google',''),('google','127.0.0.1'),('google','invalid'),('sdns://bad',)]
    else:
        port=5354
        def lp(b):
            return bytes([len(b)])+b
        def stamp(proto,body):
            b=bytes([proto])+bytes(8)+lp(b'192.0.2.2:443')+body
            return 'sdns://'+base64.urlsafe_b64encode(b).decode().rstrip('=')
        for value in (stamp(1,lp(bytes(range(32)))+lp(b'2.dnscrypt-cert.example.invalid')),
                      stamp(2,b'\0'+lp(b'example.invalid')+lp(b'/dns-query'))):
            state=call('save',value)
            assert state.get('configured') and state==call('config')
            assert 'sdns://' not in json.dumps(state)
            assert tomllib.loads(path.read_text())['static']['custom']['stamp']==value
        invalid=[('sdns://',),('sdns://bad',),("sdns://a'\n",),(stamp(0,b''),),('sdns://'+'x'*5000,)]
    saved=path.read_bytes()
    parsed=tomllib.loads(saved.decode())
    assert parsed['listen_addresses']==[f'127.0.0.1:{port}',f'[::1]:{port}']
    assert parsed['dnscrypt_servers']==(port==5354)
    assert path.stat().st_mode & 0o777==0o600
    for args in invalid:
        assert 'error' in call('save',*args)
        assert path.read_bytes()==saved
    print(payload.name,'TOML, loopback ports, private permissions and failed-save rollback passed')


if __name__=='__main__':
    for name in ('doh','dnscrypt'):
        with tempfile.TemporaryDirectory() as work:
            check(Path(sys.argv[1])/name,Path(work))
