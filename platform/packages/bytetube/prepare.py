"""Build the isolated ByeTube proxy. No side effects on the network."""
import hashlib
import os
from pathlib import Path
import re
import shutil
import subprocess as sp
import sys

here=Path(__file__).resolve().parent
repo=here.parents[2]
module=repo/'standalone/module'


def build(out,linux=None):
    raw=(Path.home()/'.cache/zm-upstream/Zapret-Manager/ZapretManager_LuCI.sh').read_bytes()
    if hashlib.sha1(b'blob '+str(len(raw)).encode()+b'\0'+raw).hexdigest()!='0435e4d3b6e27c27f855cb211fd148aa26638ac7':
        raise ValueError('Expected StressOzz 5.153')
    lines=raw.decode().splitlines(True)
    def take(*ranges):
        return ''.join(''.join(lines[a-1:b]) for a,b in ranges)
    out.mkdir(parents=True)
    for name in ('resources','bin','lib','licenses'):
        (out/name).mkdir()
    res=out/'resources'
    presets=take((83720,83788)).replace('return baseclass.extend({','const presets=({')
    opts=re.findall(r"opts: '([^']+)'",presets)
    if len(opts)!=6 or opts[0] not in lines[33423]:
        raise ValueError('Unexpected presets')
    for n,opt in enumerate(opts,1):
        (res/f'p{n}').write_text(opt+'\n')
    (res/'domains.list').write_text(take((34519,34729)))
    (res/'original.sh').write_text(take((33888,33890)))
    domains=take((34797,34829))
    if len(domains.split())!=32:
        raise ValueError('Unexpected test domains')
    (res/'test-domains.txt').write_text(domains)
    # Keep upstream validation and atomic rename, propagate filesystem failures.
    handler=take((34033,34088),(34101,34155))
    for op in ('mv "$tmp" "$USER_DIR/$nm"', 'rm -f "$USER_DIR/$nm"'):
        if handler.count(op)!=1:
            raise ValueError('Check list handler')
        handler=handler.replace(op,op+' || return 1')
    (res/'lists.sh').write_text(handler)
    shutil.copyfile(here/'engine.sh',res/'engine.sh')
    strategy=take((84474,84489),(84499,84512),(84514,84515))
    for src,dst in [('Роутер не ответил','Нет ответа от пакета'),('Применяем','Сохраняем'),
                    ('применена','сохранена'),('Сейчас применено','Сохранено')]:
        strategy=strategy.replace(src,dst)
    page=(here/'page.js').read_text().replace('/* PRESETS */',presets)
    page=page.replace('/* HELPERS */',take((84179,84214))).replace('/* STRATEGY */',strategy)
    editor=take((84541,84616),(84625,84631))
    (res/'page.js').write_text(page.replace('/* EDITOR */',editor))
    for name in ('StressOzz-LICENSE','StressOzz-NOTICE','ByeDPI-LICENSE'):
        shutil.copyfile(module/'licenses'/name,out/'licenses'/name)
    for name in ('process.sh','root-compat.sh'):
        (out/'lib'/name).write_bytes(sp.check_output(['git','-C',repo,'show','63ab4dd:standalone/module/lib/'+name]))
    env=dict(os.environ,CGO_ENABLED='0')
    if linux:
        # Only the Linux fixture uses host coreutils in place of APatch BusyBox.
        (out/'lib/root-compat.sh').write_text('root_compat_detect(){ BB="$MODDIR/bin/multi"; }\n')
        (out/'bin/multi').write_text('#!/bin/sh\nexec "$@"\n')
        (out/'bin/multi').chmod(0o700)
        shutil.copy(linux,out/'bin/byedpi')
        sp.run(['cc','-O2',repo/'standalone/native/launcher/main.c','-o',out/'bin/zm-launch'],check=True)
    else:
        env.update(GOOS='android',GOARCH='arm64')
        for name,expected in [('byedpi','54cb4625f659d242e29e6479650283d5949d87fb08a488b92229859182634549'),
                              ('zm-launch','2e77ad50f6282cda419948132c5b9a2d9f8570a32ae69e37d9fcca4e4ebb01e0')]:
            src=module/'bin'/name
            if hashlib.sha256(src.read_bytes()).hexdigest()!=expected:
                raise ValueError(name)
            shutil.copy(src,out/'bin'/name)
    sp.run(['go','build','-buildvcs=false','-trimpath','-ldflags=-s -w','-o',out/'bin/control',here/'control.go'],env=env,check=True)


if __name__=='__main__':
    build(Path(sys.argv[1]).resolve(),*sys.argv[2:])
