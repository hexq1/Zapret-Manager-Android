"""Private HTTP server and a real ByeDPI SOCKS5 handshake on loopback only."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import socket
import struct
import subprocess as sp
import sys
import tempfile
import threading


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(204)
        self.end_headers()

    def log_message(self,*args):
        pass


def request(port):
    with socket.create_connection(('127.0.0.1',1088),timeout=3) as sock:
        sock.sendall(b'\x05\x01\x00')
        assert sock.recv(2,socket.MSG_WAITALL)==b'\x05\x00'
        sock.sendall(b'\x05\x01\x00\x01'+socket.inet_aton('127.0.0.1')+struct.pack('!H',port))
        reply=sock.recv(4,socket.MSG_WAITALL)
        assert reply[:2]==b'\x05\x00',reply
        sock.recv({1:6,4:18}[reply[3]],socket.MSG_WAITALL)
        sock.sendall(b'GET / HTTP/1.0\r\nHost: localhost\r\n\r\n')
        line=sock.makefile('rb').readline()
        assert b' 204 ' in line,line


def test(payload,data,port):
    def call(*args,params=(),code=0):
        proc=sp.run(['bin/control',*args],cwd=payload,env=dict(os.environ,ZM_DATA=data),
                    input=json.dumps({'args':params}),text=True,capture_output=True,timeout=10)
        assert proc.returncode==code,(args,proc.returncode,proc.stderr)
        if proc.stdout:
            return json.loads(proc.stdout)
    def select(p):
        return call('rpc','strategy',params=[p])
    assert call('rpc','config')['id']=='p1'
    assert len(call('rpc','domains')['domains'])==211
    def domains(*args):
        return call('rpc','test_list',params=args)
    original=domains()
    assert original['count']==32 and not original['custom']
    saved=domains('set','# Test\r\n*.Example.org, https://EXAMPLE.org/watch; a.Example.org # duplicate')
    assert saved['count']==2 and saved['custom'] and saved['text']=='# Test\nexample.org\na.example.org\n'
    for invalid in ['', '# comments', 'bad', 'test.org, invalid', 'abc.org\x00', 'x'*32769]:
        assert 'error' in domains('set',invalid)
        assert domains()['text']==saved['text']
    assert len(call('rpc','domains')['domains'])==211
    assert domains('reset')['text']==original['text']
    assert domains()==original
    assert 'error' in select('../p1')
    call('status',code=3)
    with socket.socket() as other:
        other.bind(('127.0.0.1',1088))
        other.listen()
        call('start',code=1)
        call('status',code=3)
    for i in range(1,7):
        name='p'+str(i)
        assert select(name)['id']==name
        try:
            call('start')
            call('status')
            assert 'error' in select('p1')
            assert call('rpc','config')['id']==name
            request(port)
            print(name,'SOCKS5 HTTP 204',flush=True)
        finally:
            call('stop')
        call('status',code=3)
        assert not (Path(data)/'run/byetube.pid').exists()


if __name__=='__main__':
    with tempfile.TemporaryDirectory() as work, ThreadingHTTPServer(('127.0.0.1',0),Handler) as server:
        threading.Thread(target=server.serve_forever,daemon=True).start()
        try:
            test(sys.argv[1],work,server.server_port)
        finally:
            server.shutdown()
