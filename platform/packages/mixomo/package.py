"""Reproduce the local Mixomo configuration package without router services."""
import os
from pathlib import Path
import tempfile
import shutil
import subprocess as sp
import sys
from prepare import extract

here=Path(__file__).resolve().parent
repo=here.parents[2]
magi=repo/'standalone/upstream/magitrickle'
up=Path.home()/'.cache/zm-upstream/Zapret-Manager'


def assets(out):
    installer=up/'ZapretManager_LuCI.sh'
    # extract checks the pinned installer before we use any line numbers.
    script=extract(installer)
    lines=installer.read_text().splitlines(True)
    def take(*ranges):
        return ''.join(''.join(lines[a-1:b]) for a,b in ranges)
    shared=take((55910,55913),(55920,56015),(66819,66824))
    ui=take((66836,66857),(66862,66862),(67088,67096))
    ui+="""'Будут удалены ссылка и фильтры серверов. Вернётся исходная конфигурация Mihomo. Отдельный профиль WARP сохранится.'
"""
    ui+=take((67101,67108),(67112,67113),(67116,67127))
    ui+="subCard.appendChild(hint('Вставьте HTTPS-ссылку на подписку. При замене обновляется только адрес. Загрузка серверов требует работающего Mihomo.'));\n"
    ui+=take((67129,67138),(67140,67151),(67154,67160),(67347,67349),(67354,67355))
    ui+="""? 'В конфигурации есть группа IPv4 с правилом 0.0.0.0/0.'
        : 'Добавить в конфигурацию группу IPv4 с правилом 0.0.0.0/0.', function() {
"""
    ui+=take((67358,67366),(67368,67368),(67370,67372),(67532,67532))
    ui+="warpConfCard.appendChild(hint('Вставьте один профиль WireGuard. После импорта содержимое здесь не показывается.'));\n"
    ui+=take((67534,67534))
    # The local RPC commits synchronously. Keep the upstream button and
    # busy/error handling, replacing only the OpenWrt job poll.
    ui+='var warpIntegrateBusy=false; const integrateButton='
    ui+=take((67481,67484),(67486,67489),(67491,67491))
    ui+="zm.toast('Профиль WARP выбран в конфигурации Mihomo', 'info');\n"
    ui+=take((67495,67497))+';\n'
    ui=ui.replace("'type': 'text'", "'type': 'password', 'autocomplete':'off'")
    ui=ui.replace('Роутер не ответил','Нет ответа от Mixomo').replace('Пустить весь трафик через Mixomo','Правило для всего IPv4')
    ui=ui.replace('https?:','https:').replace('http:// или https://','https://').replace('Применить подписку','Сохранить подписку')
    ui=ui.replace('Применяем подписку','Сохраняем подписку').replace('Подписка применена','Подписка сохранена')
    ui=ui.replace('Будет готовая конфигурация: YouTube и остальной трафик через серверы подписки','Будет создана конфигурация для YouTube и остальных сервисов')
    page=(here/'page.js').read_text().replace('/* COMMON */',shared).replace('/* UPSTREAM */',ui)
    sp.run(['node','--input-type=module','--check'],input=page,text=True,check=True)
    sp.run(['sh','-n'],input=script,text=True,check=True)
    (out/'page.js').write_text(page)
    (out/'generate.sh').write_text(script)


def build(out):
    if sp.check_output(['git','rev-parse','HEAD'],cwd=magi,text=True).strip()!='31369ee4d5101b76d2440b26830709feba3b297c':
        raise ValueError('Check MagiTrickle source')
    sp.run(['git','diff','--quiet','HEAD','--','src/backend'],cwd=magi,check=True)
    linux=out/'linux'
    arm=out/'arm64'
    for name in ('resources','bin','licenses'):
        (linux/name).mkdir(parents=True)
    assets(linux/'resources')
    shutil.copyfile(magi/'LICENSE',linux/'licenses/MagiTrickle-LICENSE')
    for f in ('NOTICE','LICENSE'):
        shutil.copyfile(up/f,linux/'licenses'/('StressOzz-'+f))
    with tempfile.TemporaryDirectory() as work:
        src=Path(work)/'src'
        shutil.copytree(here/'adapter',src)
        for path in ('models','rulesets','utils/intID'):
            shutil.copytree(magi/'src/backend'/path,src/path,ignore=shutil.ignore_patterns('*_test.go'))
        for mod in ('github.com/dlclark/regexp2','go.yaml.in/yaml/v3'):
            dep=Path(sp.check_output(['go','list','-m','-f','{{.Dir}}',mod],cwd=src,text=True).strip())
            shutil.copyfile(dep/'LICENSE',linux/'licenses'/(dep.name.split('@')[0]+'-LICENSE'))
        shutil.copytree(linux,arm)
        for target in (linux,arm):
            env=dict(os.environ,CGO_ENABLED='0',GOPROXY='off')
            if target==arm:
                env.update(GOOS='android',GOARCH='arm64')
            sp.run(['go','build','-trimpath','-buildvcs=false','-mod=readonly','-ldflags=-s -w',
                '-o',target/'bin/control','.'],cwd=src,env=env,check=True)


if __name__=='__main__':
    build(Path(sys.argv[1]).resolve())
