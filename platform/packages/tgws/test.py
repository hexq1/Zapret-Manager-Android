"""Loopback only. No Telegram requests, no real secrets or output of links."""
import json
import os
from pathlib import Path
import socket
import subprocess as sp
import sys
import tempfile


def test(payload,data):
    def call(*args,code=0,values=None):
        proc=sp.run(['bin/control',*args],cwd=payload,env={'PATH':'/usr/bin:/bin','ZM_DATA':data},
                    capture_output=True,timeout=10,input=json.dumps({'args':values or []}).encode())
        assert proc.returncode==code,(args,proc.returncode)
        assert not proc.stderr
        if args[0]!='rpc':
            assert b'secret' not in proc.stdout
            return
        return json.loads(proc.stdout)
    assert not call('rpc','links')['running']
    assert not call('rpc','lan')['active']
    assert 'error' in call('rpc','lan_on')
    prev=None
    for _ in range(2):
        try:
            call('start')
            call('status')
            with socket.create_connection(('127.0.0.1',1443),timeout=2):
                pass
            with socket.create_connection(('127.0.0.1',1080),timeout=2) as sock:
                sock.sendall(b'\x05\x01\x00')
                assert sock.recv(2,socket.MSG_WAITALL)==b'\x05\x00'
            assert 'error' in call('rpc','lan_on',values=['lo@127.0.0.1/24'])
            assert not call('rpc','lan_off')['active']
            assert not (Path(data)/'run/tgws_lan.pid').exists()
            links=call('rpc','links')
            assert links.get('running') and links['mt'].startswith('tg://proxy?server=127.0.0.1&port=1443&secret=')
            assert links['socks']=='socks5://127.0.0.1:1080'
            assert (Path(data)/'config/tgws/secret').stat().st_mode & 0o777==0o600
            assert prev is None or prev==links
            prev=links
        finally:
            call('stop')
        call('status',code=3)
        assert not call('rpc','links')['running']
        assert not (Path(data)/'run/tgws.pid').exists()
    print('Local MTProto listener, SOCKS5 handshake, link persistence and stop passed')


if __name__=='__main__':
    with tempfile.TemporaryDirectory() as work:
        test(sys.argv[1],work)
