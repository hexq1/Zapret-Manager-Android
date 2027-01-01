"""Run only on a test device already set up with fixture.json and UID 2000.
Pass crash to verify scheduled recovery. Never imports or overwrites profiles.
"""
import json,subprocess as sp,sys,time
from pathlib import Path
cli="/data/adb/modules/zm-platform/bin/zm-platform"
def adb(cmd,input=None,check=True):
 return sp.run(['adb','shell','-T',cmd],input=input,stdout=sp.PIPE,timeout=60,check=check).stdout
def call(op,ID='forkozz',payload=b'',**kw):
 q=dict(Op=op,ID=ID,**kw)
 r=json.loads(adb("su -c "+cli,json.dumps(q,separators=(',',':')).encode()+b'\n'+payload,False))
 if 'error' in r:raise RuntimeError(r['error'])
 return r['result']
def rpc(method,arg=''):
 r=json.loads(call('rpc',Method=method,Args=[arg]))
 if 'error' in r:raise RuntimeError(r['error'])
 return r
def snap():
 s=call('snapshot','')
 assert s['status']['zapret']=='running'
 return s

import socketserver,threading,socket,secrets
class Echo(socketserver.StreamRequestHandler):
 def handle(self):
  self.connection.settimeout(4)
  h=self.rfile.read(2)
  if len(h)!=2 or h[0]!=5:return
  self.rfile.read(h[1])
  self.wfile.write(bytes([5,0]))
  h=self.rfile.read(4)
  if len(h)!=4:return
  if h[3]==1:addr=socket.inet_ntoa(self.rfile.read(4))
  elif h[3]==3:addr=self.rfile.read(self.rfile.read(1)[0]).decode()
  else:return
  port=int.from_bytes(self.rfile.read(2),'big')
  if addr!='192.0.2.77' or port!=8095:
   self.wfile.write(bytes([5,2,0,1,0,0,0,0,0,0]))
   return
  self.wfile.write(bytes([5,0,0,1,127,0,0,1,0,0]))
  req=self.rfile.readline(512).split()
  if not req or req[0]!=b'GET':return
  while self.rfile.readline(4096).strip():pass
  body=self.server.label.encode()+req[1]
  self.wfile.write(b'HTTP/1.1 200 OK\r\nConnection: close\r\nContent-Length: '+str(len(body)).encode()+b'\r\n\r\n'+body)
class Server(socketserver.ThreadingTCPServer):
 daemon_threads=True
 allow_reuse_address=True
def testNode(n):
 tag='main-'+str(n)+'-out'
 print('manual',n,rpc('select','main|'+tag),flush=True)
 r=rpc('servers','main')
 print('selector',r.get('now'),list(r.get('nodes',{})),flush=True)
 nonce=secrets.token_hex(16)
 result=adb('curl --noproxy "*" -sS --max-time 7 http://192.0.2.77:8095/'+nonce)
 assert result==(str(n)+'/'+nonce).encode(),len(result)
 print('HTTP payload via SOCKS5 node',n,'verified',flush=True)
def start():
 call('start')
 print('started',snap()['status'],rpc('diagnostics'),flush=True)
 ctl=rpc('status')
 assert ctl['running'] and ctl['route_journal']
 print('secstate',rpc('secstate')['sections'][0]['state'],flush=True)
def run():
 if not __debug__:raise SystemExit("Assertions required")
 if not rpc("cfg")["g"]["kill"] or rpc("profiles")["profiles"]:
  raise SystemExit("Use an isolated installation with only the test fixture")
 sv=[]
 assert snap()['status']['forkozz']=='stopped'
 assert rpc('routing_get')['uids']==[2000]
 assert rpc('cfg')['links']==json.loads(Path(__file__).with_name("fixture.json").read_text())["links"].splitlines()
 try:
  for i in (1,2):
   server=Server(('127.0.0.1',0),Echo)
   server.label=str(i)
   threading.Thread(target=server.serve_forever,daemon=True).start()
   p='tcp:'+str(24167+i)
   sp.run(['adb','reverse','--no-rebind',p,'tcp:'+str(server.server_address[1])],check=True)
   sv.append((p,server))
  start()
  testNode(1)
  testNode(2)
  if 'crash' in sys.argv:
   pid=rpc('status')['pid']
   h=snap()['packages']['forkozz']['Hash']
   assert adb(f"su -c 'readlink /proc/{pid}/exe'").strip().decode()==f'/data/adb/zm-platform/objects/{h}/bin/sing-box'
   adb(f"su -c 'kill -KILL {pid}'")
   time.sleep(.25)
   routes=rpc("diagnostics")["routes"];print("guard retained", "unreachable default" in routes,flush=True);assert "unreachable default" in routes
   for _ in range(40):
    time.sleep(2)
    s=rpc('status')
    if s['pid'] and s['pid']!=pid and s['route_journal']:break
   assert s['pid'] and s['pid']!=pid and s['route_journal']
   print('recovered by tick',pid,s['pid'],flush=True)
   testNode(1)
 finally:
  try:
   call('stop')
   diag=rpc('diagnostics')
   print('after stop',diag,snap()['status'])
   assert not (diag['rules'] or diag['routes'] or diag['pid'] or rpc('status')['route_journal'])
  finally:
   for p,server in sv:
    sp.run(['adb','reverse','--remove',p],check=True)
    server.shutdown()
    server.server_close()
if __name__=='__main__':run()
