"""Isolated package lifecycle with a synthetic DNS peer. Never ship this fixture."""
import base64
import json
from pathlib import Path
import shutil
import subprocess as sp
import sys
import tempfile

here = Path(__file__).resolve().parent


def exercise(src, work):
    data = work/'data'
    data.mkdir()
    package = work/'package'
    shutil.copytree(src, package)
    assert not (package/'bin/dnscrypt-proxy').exists()
    sp.run(['go', 'build', '-mod=readonly', '-o', package/'bin/dnscrypt-proxy',
            './testdata/responder.go'], cwd=here, check=True)
    sp.run(['cc', here.parents[2]/'standalone/native/launcher/main.c',
            '-o', package/'bin/zm-launch'], check=True)
    multi = package/'bin/multi'
    multi.write_text('#!/bin/sh\nexec "$@"\n')
    multi.chmod(0o700)
    (package/'lib/root-compat.sh').write_text('root_compat_detect(){ BB="$MODDIR/bin/multi"; }\n')

    def call(*args, values=(), code=0):
        proc = sp.run(['bin/control', *args], cwd=package, capture_output=True,
                      input=json.dumps({'args': values}).encode(), timeout=7,
                      env={'PATH': '/usr/bin:/bin', 'ZM_DATA': str(data)})
        assert proc.returncode == code, (args, proc.returncode)
        if args[0] == 'rpc':
            return json.loads(proc.stdout)

    def verify(expected):
        rows = call('rpc', 'probe')['checks']
        assert {r['Network'] for r in rows} == {f'IPv{v} · {p}' for v in [4, 6] for p in ['UDP', 'TCP']}
        assert len(rows) == 4 and all(expected in r['Status'] for r in rows), rows

    server = b'192.0.2.2:443'
    name = b'2.dnscrypt-cert.example.invalid'
    stamp = bytes([1])+bytes(8)+bytes([len(server)])+server+bytes([32])+bytes(range(32))+bytes([len(name)])+name
    values = ['google', '192.0.2.1'] if src.name == 'doh' else ['sdns://'+base64.urlsafe_b64encode(stamp).decode().rstrip('=')]
    assert call('rpc', 'save', values=values)['configured']
    config = data/'config/dnscrypt/config.toml'
    before = config.read_bytes()
    assert 'error' in call('rpc', 'probe')
    mode = data/'fixture'
    try:
        call('start')
        verify('Получен')
        assert 'error' in call('rpc', 'save', values=values)
        mode.write_text('refuse')
        verify('SERVFAIL')
        call('status')
        mode.write_text('wrong')
        verify('Некорректный')
        mode.write_text('drop')
        verify('Нет ответа')
        call('stop')
        call('status', code=3)
        assert not (data/'run/dnscrypt.pid').exists()
        mode.unlink()
        call('start')
        verify('Получен')
    finally:
        call('stop')
    call('status', code=3)
    assert config.read_bytes() == before
    print(src.name, 'fixture: IPv4/IPv6 TCP/UDP, SERVFAIL, bad ID, timeout, restart and cleanup passed')


if __name__ == '__main__':
    for tool in ('doh', 'dnscrypt'):
        with tempfile.TemporaryDirectory() as work:
            exercise(Path(sys.argv[1]).resolve()/tool, Path(work))
