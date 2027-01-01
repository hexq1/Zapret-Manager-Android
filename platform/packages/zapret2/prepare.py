"""Generate the signed resources from the fixed Android templates and upstream LuCI."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess as sp
import tempfile

here = Path(__file__).resolve().parent
repo = here.parents[2]
module = repo/'standalone/module'


def bindings(out, installer):
    raw = installer.read_bytes()
    if hashlib.sha1(b'blob '+str(len(raw)).encode()+b'\0'+raw).hexdigest() != '0435e4d3b6e27c27f855cb211fd148aa26638ac7':
        raise ValueError('Expected StressOzz 5.153')
    lines = raw.decode().splitlines(True)
    def take(*ranges):
        return ''.join(''.join(lines[a-1:b]) for a,b in ranges)
    handlers = take((698,700),(1737,1737),(24873,24885),(25064,25083),(25101,25178))
    # Toybox tr interprets '-' in octal ranges as a literal, stripping
    # every option prefix. Enumerate the same C0 bytes except TAB/LF/CR.
    octets=''.join('\\%03o'%n for n in range(32) if n not in (9,10,13))
    handlers = handlers.replace(r'\000-\010\013\014\016-\037',octets)
    handlers = handlers.replace('/tmp/zm-z2c.$$', '$ZM_STATE_DIR/check')
    (out/'handlers.sh').write_text("""
set -f
Z2_CONF=$ZM_STATE_DIR/zapret2
uci(){ bin/uci -t "$ZM_STATE_DIR/delta" -C "$ZM_STATE_DIR/override" "$@"; }
_z2c_put(){ cp "$1" "$Z2_CONF" && printf '%s\\n' '{"ok":true}'; }
""" + handlers + """
case "$1" in
    z2_conf_get|z2_conf_set|z2_strat_get|z2_strat_set|z2_strat_block_get|z2_strat_block_set) "$@" ;;
    *) exit 2 ;;
esac
""")
    js = take((70733,70964)) + (here/'replace.js').read_text() + take((70994,71006))
    js = js.replace('Сохранить и применить','Сохранить').replace('Роутер не ответил','Нет ответа от пакета')
    js = js.replace('Загружено из /etc/config/zapret2','В шаблоне').replace(' Zapret2 остановлен — запустите его кнопкой выше',' Проверка пройдена.')
    js = js.replace("zm.changed({ svc: 'zapret2' });","").replace("res.running ? 'info' : 'warning'","'info'")
    js = js.replace('Параметры стратегии: option и list.', 'Используйте list arg из текущего шаблона. Разрешена правка портов TCP и UDP.')
    js = js.replace('defB.disabled =', 'select.disabled = defB.disabled =')
    js=js.replace('view.z2StratLoad = function()',"""view.z2Pending = function(){return busy||settling||drag||isDirty()||editName!==null;};
            view.z2StratLoad = function()""")
    # Keep the original text editor, stale-change warning and save bar.
    # No router restart, unbound file chooser or download link in WebView.
    editor=take((71900,71924),(71926,71932))
    editor+="zm.toast(start + '…', 'info');\n"
    editor+=take((71934,71936))
    editor+="""say(msg + '. Проверка пройдена.');
          zm.toast(msg + '. Проверка пройдена.', 'info');
          if (view.z2StratLoad) view.z2StratLoad();
          return load(true).then(function(){return true;});
"""
    editor+=take((71951,71953))
    editor+="""var q='Восстановить исходные блоки выбранного шаблона?';
"""
    editor+=take((71956,71957))
    editor+="return saveText(true);\n"
    editor+=take((71959,71960),(71982,71985),(71987,71987),(71990,71992))
    editor+="""E('p',{'class':'zm-hint'},'Конфигурация выбранного шаблона. Разрешены исходные блоки и параметры, порядок, включение и порты TCP и UDP. Перед записью выполняется проверка nfqws2.'),
                E('div',{'class':'zm-actions'},[btn.reload,btn.restore]),staleEl,ta,bar,note
            ]);
            function saveText(restore){
                if(busy||view.z2Pending()){
                    zm.toast('Сначала завершите редактирование блоков и сохраните порядок.', 'warning');
                    return false;
                }
                return restore?z2Write(zm.z2ConfRestore(loadedText),'Восстановлено','Восстанавливаем шаблон'):
                    z2Write(zm.z2ConfSet(ta.value,loadedText),'Сохранено','Проверяем конфигурацию');
            }
"""
    editor+=take((71997,71997),(72001,72010))
    editor=editor.replace("z2Write(zm.z2ConfSet(v), 'Сохранено', 'Сохраняем конфиг')","saveText(false)")
    editor=editor.replace("function sync() { Object.keys(btn)","function sync() { ta.readOnly=busy; Object.keys(btn)")
    editor=editor.replace('Роутер не ответил','Нет ответа от пакета').replace('Сохранить и применить','Сохранить конфигурацию')
    editor=editor.replace('Загружено из /etc/config/zapret2','В шаблоне')
    editor=editor.replace(" + ', блобов ' + (cc.match(/^config blob /gm) || []).length","")
    js+=editor
    shared = take((55910,55913),(55920,56015),(56041,56063))
    (out/'page.js').write_text((here/'page.js').read_text().replace('/* DIALOG */',shared).replace('/* STRATEGIES */',js))


def catalog(out, module):
    profiles = {}
    files = set()
    for path in sorted((module/'strategies/nfqws2').glob('*.txt')):
        with tempfile.TemporaryDirectory() as work:
            args = sp.check_output(['sh',here/'render.sh',module,work,path.stem],text=True)
        args = args.replace(str(module)+'/strategic/', 'resources/')
        if '/' in re.sub(r'resources/[a-zA-Z0-9_./-]+','',args) or "'" in args:
            raise ValueError(path.name)
        files.update(re.findall(r'resources/[a-zA-Z0-9_./-]+',args))
        head,blocks = [],[[]]
        for arg in args.splitlines():
            if arg.startswith(('--lua-init=','--blob=','--ctrack-timeouts=','--lua-gc=')):
                head.append(arg)
            elif arg=='--new':
                blocks.append([])
            else:
                blocks[-1].append(arg)
        text = "config zapret2 'main'\n"
        trailing = not blocks[-1]
        if trailing:
            blocks.pop()
        for i,block in enumerate(blocks,1):
            proto = next((a[9:12].upper() for a in block if a.startswith(('--filter-tcp=', '--filter-udp='))), 'L7')
            text += f"\nconfig strategy '{proto}_{i:02}'\n\toption enabled '1'\n"
            text += ''.join(f"\tlist arg '{arg}'\n" for arg in block)
        profiles[path.stem] = dict(head=head,uci=text,trailing=trailing)
    if len(profiles)!=63:
        raise ValueError('Unexpected template set')
    for name in sorted(files):
        rel = Path(name).relative_to('resources')
        if '..' in rel.parts:
            raise ValueError(name)
        (out/rel).parent.mkdir(exist_ok=True,parents=True)
        shutil.copyfile(module/'strategic'/rel,out/rel)
    (out/'profiles.json').write_text(json.dumps(profiles,sort_keys=True))


def build(out, nfq, uci, android):
    out.mkdir(parents=True)
    for folder in ('bin','resources','licenses'):
        (out/folder).mkdir()
    # Export only versioned resources. Never read a user's lists or runtime state.
    with tempfile.TemporaryDirectory() as work:
        source=Path(work)/'standalone/module'
        tar=sp.check_output(['git','-C',repo,'archive','63ab4dd','standalone/module/strategic',
              'standalone/module/strategies/nfqws2','standalone/module/lib'])
        sp.run(['tar','-x','-C',work],input=tar,check=True)
        catalog(out/'resources',source)
    if android and hashlib.sha256(nfq.read_bytes()).hexdigest()!='474d99fe6a05a8e3ab79df3d8e28e29452557481f1cde140c067e5ef7aa4dc97':
        raise ValueError('Unexpected Android binary')
    for name in ('StressOzz-LICENSE','StressOzz-NOTICE','Zapret2-LICENSE'):
        shutil.copyfile(module/'licenses'/name,out/'licenses'/name)
    shutil.copyfile(here.parent/'forkozz/licenses/UCI-LGPL-2.1',out/'licenses/uci')
    bindings(out/'resources',Path.home()/'.cache/zm-upstream/Zapret-Manager/ZapretManager_LuCI.sh')
    shutil.copy(nfq,out/'bin/nfqws2')
    shutil.copy(uci,out/'bin/uci')
    env = dict(os.environ,CGO_ENABLED='0')
    if android:
        env.update(GOOS='android',GOARCH='arm64')
    sp.run(['go','build','-buildvcs=false','-trimpath','-ldflags=-s -w','-o',out/'bin/control',here/'control.go'],env=env,check=True)


if __name__=='__main__':
    p=argparse.ArgumentParser()
    p.add_argument('--host-nfq',type=Path)
    p.add_argument('--uci',type=Path,required=True)
    p.add_argument('out',type=Path)
    a=p.parse_args()
    build(a.out.resolve(),a.host_nfq or module/'bin/nfqws2',a.uci,not a.host_nfq)
