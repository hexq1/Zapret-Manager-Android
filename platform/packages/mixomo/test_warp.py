"""Check only the WARP conversion in a new, isolated output directory."""
import base64
from pathlib import Path
import subprocess as sp
import sys
import tempfile
import yaml
from prepare import extract


def test(script):
    key=lambda n: base64.b64encode(bytes([n])*32).decode()
    source=f"""[Interface]
PrivateKey = {key(1)}
Address = 192.0.2.1/32, 2001:db8::1/128
MTU = 1280
Jc = 4
S3 = 9
I2 = unsupported
[Peer]
PublicKey = {key(2)}
Endpoint = [2001:db8::2]:2408
PersistentKeepalive = 25
AllowedIPs = 0.0.0.0/0, ::/0
"""
    with tempfile.TemporaryDirectory() as work:
        d=Path(work)
        def run(text):
            return sp.run(['sh',script,'warp'],cwd=d,input=text,text=True,capture_output=True,timeout=4)
        current=d/'config.yaml'
        current.write_text('mode: rule\n')
        p=run(source)
        assert p.returncode==0 and 'I2' in p.stdout and key(1) not in p.stdout+p.stderr
        out=d/'warp.yaml'
        saved=out.read_bytes()
        doc=yaml.safe_load(saved)
        proxy=doc['proxies'][0]
        assert proxy['server']=='2001:db8::2' and proxy['port']==2408
        assert proxy['ip']=='192.0.2.1' and proxy['ipv6']=='2001:db8::1'
        assert proxy['amnezia-wg-option']=={'jc':4,'s3':9}
        assert doc['proxy-groups'][0]['proxies']==['WARP','DIRECT']
        assert not doc['allow-lan'] and 'external-controller' not in doc and 'tun' not in doc
        assert out.stat().st_mode & 0o777==0o600
        for bad in (source.replace('2408','99999'),source+'\n[Peer]\n',source.replace(key(1),''),
                    source.replace('1280','invalid'),source+'x'*65536):
            assert run(bad).returncode and out.read_bytes()==saved
        assert current.read_text()=='mode: rule\n' and set(d.iterdir())=={current,out}
    print('Mixomo WARP conversion, unsupported options, isolation and rollback passed')


if __name__=='__main__':
    dest=Path(sys.argv[1]).resolve()
    src=extract(Path.home()/'.cache/zm-upstream/Zapret-Manager/ZapretManager_LuCI.sh')
    with tempfile.TemporaryDirectory() as work:
        script=Path(work)/'generate.sh'
        script.write_text(src)
        sp.run(['sh','-n',script],check=True)
        test(script)
    dest.write_text(src)
