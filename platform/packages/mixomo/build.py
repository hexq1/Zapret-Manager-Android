"""Build the Android MagiTrickle matcher and test the original Mixomo generators offline."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess as sp
import tempfile
import yaml
from prepare import extract

here=Path(__file__).resolve().parent
magi=here.parents[2]/'standalone/upstream/magitrickle'


def check(script,matcher):
    with tempfile.TemporaryDirectory() as work:
        d=Path(work)
        def run(action,data=''):
            return sp.check_output(['sh',script,action],cwd=d,input=data+'\n',text=True)
        def read(name):
            return yaml.safe_load((d/name).read_text())
        def routed():
            r=sp.check_output([matcher,'magitrickle.yaml'],input=b'[{"IP":"192.0.2.1"}]',cwd=d)
            return json.loads(r)[0]['Matched']
        run('new')
        base=read('config.yaml')
        tunnel=read('main.yml')
        assert base['mixed-port']==tunnel['socks5']['port']==7890
        assert tunnel['tunnel']['name']=='Mihomo' and tunnel['socks5']['address']=='127.0.0.1'
        assert not base['allow-lan'] and base['dns']['listen']=='127.0.0.1:7880'
        assert 'routing-mark' not in base and 'external-controller' not in base
        for mode in ('created','updated'):
            url='https://example.invalid/'+mode
            assert json.loads(run('subscription',url))['mode']==mode
            cfg=read('config.yaml')
            provider=cfg['proxy-providers']['Подписка']
            assert provider['url']==url and 'header' not in provider
            assert [g['name'] for g in cfg['proxy-groups']]==['GLOBAL','YouTube']
            assert 'RULE-SET,youtube,YouTube' in cfg['rules'] and cfg['rules'][-1]=='MATCH,GLOBAL'
            assert 'external-controller' not in cfg and cfg['allow-lan'] is False
        (d/'exclude').write_text('slow, old')
        (d/'hidden').write_text('Node X\n')
        run('filter')
        assert read('config.yaml')['proxy-providers']['Подписка']['exclude-filter']=='slow|old|^Node X$'
        (d/'magitrickle.yaml').write_text('groups: []\n')
        assert not routed()
        run('all_on')
        run('all_on')
        assert len(read('magitrickle.yaml')['groups'])==1 and routed()
        run('all_off')
        assert not routed()
        print('PASS Mixomo config, HEV port, subscription replacement, filters and full traffic toggle')


def build(out,upstream):
    if sp.check_output(['git','rev-parse','HEAD'],cwd=magi,text=True).strip()!='31369ee4d5101b76d2440b26830709feba3b297c':
        raise ValueError('Check MagiTrickle revision')
    sp.run(['git','diff','--quiet','HEAD','--','src/backend'],cwd=magi,check=True)
    out.mkdir(parents=True,exist_ok=True)
    script=out/'generate.sh'
    script.write_text(extract(upstream/'ZapretManager_LuCI.sh'))
    sp.run(['sh','-n',script],check=True)
    with tempfile.TemporaryDirectory() as tmp:
        src=Path(tmp)/'backend'
        shutil.copytree(here/'adapter',src)
        for path in ('models','rulesets','utils/intID'):
            shutil.copytree(magi/'src/backend'/path,src/path,ignore=shutil.ignore_patterns('*_test.go'))
        def go(*args,**env):
            sp.run(['go',*args],check=True,cwd=src,env=dict(os.environ,CGO_ENABLED='0',**env))
        flags=['-mod=readonly','-trimpath','-buildvcs=false']
        go('test',*flags,'-v','.')
        go('build',*flags,'-o',tmp+'/match','.')
        check(script,tmp+'/match')
        go('build',*flags,'-ldflags','-s -w','-o',str(out/'match'),'.',GOOS='android',GOARCH='arm64')
    shutil.copyfile(magi/'LICENSE',out/'MagiTrickle-LICENSE')
    for f in ('NOTICE','LICENSE'):
        shutil.copyfile(upstream/f,out/('StressOzz-'+f))


if __name__=='__main__':
    parser=argparse.ArgumentParser()
    parser.add_argument('--out',type=Path,required=True)
    parser.add_argument('--upstream',type=Path,default=Path.home()/'.cache/zm-upstream/Zapret-Manager')
    a=parser.parse_args()
    build(a.out.resolve(),a.upstream)
