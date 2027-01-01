"""Integration with the real local nfqws2, UCI and package RPC."""
import json
import os
from pathlib import Path
import subprocess as sp
import sys
import tempfile


def test(payload, data):
    def rpc(method,*args):
        return json.loads(sp.check_output(['bin/control','rpc',method],cwd=payload,
                          env=dict(os.environ,ZM_DATA=str(data)),timeout=12,
                          input=json.dumps(dict(args=args)).encode()))

    state=data/'strategy.json'
    profiles=rpc('profiles')
    assert profiles['active']=='flowseal' and len(profiles['names'])==63
    assert not state.exists()
    for name in profiles['names']:
        result=rpc('select',name)
        assert result.get('active')==name,(name,result)
    print('63 rendered profiles accepted by the packaged dry-run path')
    assert rpc('select','flowseal')['ok']
    original=state.read_bytes()
    items=rpc('z2_strat_get')['items']
    order=[x['name']+' 1' for x in reversed(items)]
    order[0]=order[0][:-1]+'0'
    assert rpc('z2_strat_set','\n'.join(order)).get('ok')
    assert rpc('z2_strat_get')['items'][0]==dict(name=items[-1]['name'],on=False)
    first=items[0]['name']
    text=rpc('z2_strat_block_get',first)['text']
    edited=text.replace('udp=443,','udp=8443,')
    assert edited!=text
    result=rpc('z2_strat_block_set',first,edited)
    assert result.get('ok'),result
    assert rpc('z2_strat_block_get',first)['text']==edited
    saved=state.read_bytes()
    for method,args in [('select',['../flowseal']),('z2_strat_set',['\n'.join(order+order)]),
                        ('z2_strat_set',['\n'.join(x['name']+' 0' for x in items)])]+[
        ('z2_strat_block_set',[first,edited+'\n'+line]) for line in [
             "list arg '--lua-init=@outside'","list arg '--hostlist=/outside'",
             "list arg '--new'","list arg '", "config strategy 'more'"]]:
        assert rpc(method,*args).get('error'),method
        assert state.read_bytes()==saved
    assert rpc('restore')['ok']
    assert state.read_bytes()==original and list(data.iterdir())==[state]
    print('order, block changes, invalid input rollback and restore passed')


if __name__=='__main__':
    with tempfile.TemporaryDirectory() as tmp:
        test(Path(sys.argv[1]),Path(tmp))
