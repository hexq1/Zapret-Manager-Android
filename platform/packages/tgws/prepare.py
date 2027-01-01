"""Build the tgws package from the existing Android integration and LuCI."""
import hashlib
import os
from pathlib import Path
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
    page=(here/'page.js').read_text().replace('/* COMMON */',take((54898,54922),(57418,57558)))
    links=take((79132,79188)).replace('Наведите камеру телефона — Telegram предложит подключить прокси',
                'Этот адрес работает только на устройстве с запущенным прокси.')
    (out/'resources/page.js').write_text(page.replace('/* LINKS */',links))
    for name in ('StressOzz-LICENSE','StressOzz-NOTICE','TG-WS-Proxy-Rust-LICENSE'):
        shutil.copyfile(module/'licenses'/name,out/'licenses'/name)
    # Redistribution notices are reviewed against the pinned native core and
    # linked Go modules; never silently omit copyleft or dependency licenses.
    import json
    redist=here/'redist'
    notices=json.loads((redist/'SOURCE.json').read_text())
    if notices['NativeSHA256']!='1e4b6189fda803ba2d7d616f19ed478be6be2ce18cedd15611eae8c2f8b66e98':
        raise ValueError('Review redistribution provenance')
    for name,digest in notices['Files'].items():
        source=redist/name
        if source.is_symlink() or hashlib.sha256(source.read_bytes()).hexdigest()!=digest:
            raise ValueError('Redistribution notice changed: '+name)
        target=out/'licenses'/name;target.parent.mkdir(parents=True,exist_ok=True)
        shutil.copyfile(source,target)
    def original(name):
        return sp.check_output(['git','-C',repo,'show','63ab4dd:standalone/module/lib/'+name],text=True)
    for name in ('process.sh','root-compat.sh'):
        (out/'lib'/name).write_text(original(name))
    src=original('tgws.sh')
    # Installation replaces the old component-manager gate. Only the manager
    # starts or restarts services. Never warm up external connections at idle.
    src=src[:src.index('    . "$MODDIR/lib/component-manager.sh"')]+src[src.index('    mode=$1'):]
    defaults=take((5044,5044)).strip()
    prefix='TG_ARGS_DEF_RS="'
    if not defaults.startswith(prefix) or not defaults.endswith('"'):
        raise ValueError('Review original Telegram defaults')
    defaults=defaults[len(prefix):-1]
    if defaults!='--default-domains --cf-balance --cf-priority --cf-disable-tls':
        raise ValueError('Review original Telegram transports')
    src=src[:src.index('tgws_recovery_tick()')]
    if src.count('--quiet || exit 1')!=2:
        raise ValueError('Review Telegram startup sites')
    src=src.replace('--quiet || exit 1',defaults+' --quiet || exit 1')
    src=src.replace('--quiet','--pool-size 0 --quiet')
    (out/'lib/tgws.sh').write_text(src)
    env = dict(os.environ, CGO_ENABLED='0', GO111MODULE='on')
    if not linux:
        env.update(GOOS='android', GOARCH='arm64')
    sp.run(['go','build','-trimpath','-ldflags=-s -w','-o',out.resolve()/'bin/tg-lan','.'],
           cwd=here/'lan',env=env,check=True)
    sp.run(['go','build','-mod=readonly','-trimpath','-ldflags=-s -w','-o',out.resolve()/'bin/tg-worker','./cmd/worker'],cwd=here/'tests',env=env,check=True)
    script=(here/'control.sh').read_text()
    if linux:
        (out/'lib/root-compat.sh').write_text('root_compat_detect(){ BB="$MODDIR/bin/multi"; }\n')
        (out/'bin/multi').write_text('#!/bin/sh\nexec "$@"\n')
        (out/'bin/multi').chmod(0o700)
        shutil.copy(linux,out/'bin/tg-ws-proxy')
        sp.run(['cc','-O2',repo/'standalone/native/launcher/main.c','-o',out/'bin/zm-launch'],check=True)
        script=script.replace('#!/system/bin/sh','#!/bin/sh')
    else:
        for name,expected in [('tg-ws-proxy','1e4b6189fda803ba2d7d616f19ed478be6be2ce18cedd15611eae8c2f8b66e98'),
                              ('zm-launch','2e77ad50f6282cda419948132c5b9a2d9f8570a32ae69e37d9fcca4e4ebb01e0')]:
            src=module/'bin'/name
            if hashlib.sha256(src.read_bytes()).hexdigest()!=expected:
                raise ValueError(name)
            shutil.copy(src,out/'bin'/name)
    (out/'bin/control').write_text(script)
    (out/'bin/control').chmod(0o700)


if __name__=='__main__':
    build(Path(sys.argv[1]).resolve(),*sys.argv[2:])
