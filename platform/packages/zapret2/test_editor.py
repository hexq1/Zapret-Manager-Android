"""No interception. Exercise the original config editor with signed resources."""
import json
import os
from pathlib import Path
import subprocess as sp
import sys
import tempfile


def test(payload, data):
    state=data/'strategy.json'
    def rpc(method,*args,bad=False):
        before=state.read_bytes() if state.exists() else None
        raw=sp.check_output(['bin/control','rpc',method],cwd=payload,
             env=dict(os.environ,ZM_DATA=str(data)),timeout=12,
             input=json.dumps({'args':args}).encode())
        obj=json.loads(raw)
        if bad:
            assert obj.get('error') and state.read_bytes()==before,method
        else:
            assert 'error' not in obj,(method,obj.get('error'))
        return obj
    read=lambda:rpc('z2_conf_get')['content']
    original=read()
    assert not state.exists()
    changed=original.replace('udp=443,','udp=8443,',1)
    assert changed!=original
    assert rpc('z2_conf_set','\ufeff'+changed.replace('\n','\r\n'),original)['ok']
    assert read()==changed
    items=rpc('z2_strat_get')['items']
    assert 'udp=8443,' in rpc('z2_strat_block_get',items[0]['name'])['text']
    rpc('z2_conf_set',original,original,bad=True)
    rpc('z2_conf_restore',original,bad=True)
    for invalid in [changed.replace("enabled '1'", "enabled '0'"),
                    changed.replace('config strategy','  config strategy',1),
                    changed.replace('UDP_01','bogus',1),changed+'\nlist arg '+chr(39),
                    changed+"\n list arg '--lua-init=@outside'\n",changed+'\x00',changed*30]:
        rpc('z2_conf_set',invalid,changed,bad=True)
    order='\n'.join(x['name']+' 1' for x in reversed(items))
    assert rpc('z2_strat_set',order)['ok']
    rpc('z2_conf_set',original,changed,bad=True)
    assert rpc('z2_conf_restore',read())['ok']
    assert read()==original and list(data.iterdir())==[state]
    print('PASS Zapret2 original UCI editor, dry-run, stale text rejection, bad inputs and local restore')


if __name__=='__main__':
    with tempfile.TemporaryDirectory() as work:
        test(Path(sys.argv[1]),Path(work))
