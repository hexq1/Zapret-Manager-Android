"""Reproduce the StressOzz PodKapot handlers without executing the installer."""
from pathlib import Path
import hashlib


def extract(installer):
    raw = Path(installer).read_bytes()
    blob = hashlib.sha1(b'blob '+str(len(raw)).encode()+b'\0'+raw).hexdigest()
    if blob != '0435e4d3b6e27c27f855cb211fd148aa26638ac7':
        raise ValueError('Expected StressOzz 5.153')
    lines = raw.decode().splitlines(True)

    def take(*ranges):
        return ''.join(''.join(lines[first-1:last]) for first, last in ranges)

    # Keep pl_save, _apply_members, pl_get, DNS, built-in services and the
    # upstream JSON reader. No ubus, installer, /etc/init.d or background jobs.
    shell = """#!/system/bin/sh
set -f
umask 077
export LC_ALL=C
STATE=$ZM_STAGE
CONF=$STATE/podkop
uci() {
    "$ZM_UCI" -c "$STATE" -C "$STATE/override" -t "$STATE/delta" "$@"
}
""" + take((86150,86150),(86153,86156),(86210,86220),(86239,86490),
           (86497,86506),(86536,86555),(86742,86744),(86752,86857),
           (86954,87089),(87112,87155))
    shell = shell.replace('st=$(_sub_state "$src")', "st=null")
    shell = ''.join(line for line in shell.splitlines(True) if 'pgrep -f' not in line)
    shell += """
case "$1" in
    pl_get|pl_save|pl_services) "$1" ;;
    *) exit 2 ;;
esac
"""
    return shell, take


def page(take):
    shared = take((54923,54926),(55785,55849),(55910,55913),(57248,57296),(57301,57345))
    # Keep upstream server tiles, group policy, subscription editor, service
    # catalogue and settings. The Android package manager owns installation.
    body = take((85018,85084),(85105,85161),(85377,85411),(85413,85563))
    body += 'function pinnedSel(){return srvData.pin||"";}\n'
    body += take((85580,85911))
    body += take((85912,86131))
    body = body.replace('callPrx().catch(function() { return {}; })','Promise.resolve({})')
    body = body.replace("jparse(pr.proxies)", "jparse(r.proxies)").replace('timeout: 12000','timeout: 5000').replace('12 с','5 с')
    body = body.replace("srvData.sec = r.sec", "srvData.pin=r.pin; srvData.sec = r.sec")
    body = body.replace('var t = take(nm);','var t = s.tag;')
    body = body.replace("link: (s && s.link) || ''", "protocol:s.protocol")
    body = body.replace("protoLine(n) ||", "n.protocol ||")
    body = body.replace('Сейчас работает','Закреплён вручную')
    body = body.replace('Применяем настройки','Проверяем настройки').replace('podkop перестраивает маршруты','Проверка конфигурации sing-box')
    body = body.replace('Применено:', 'Сохранено:').replace('Подписка обновляется…','Подписка обновлена')
    body = body.replace('Роутер не ответил','PodKapot не ответил').replace('роутер не ответил','PodKapot не ответил')
    body = body.replace("preset: 'happ'", "preset: 'podkop'").replace("g.sub.preset) || 'happ'", "g.sub.preset) || 'podkop'")
    body = body.replace('placeholder\': \'https:', 'autocomplete\': \'off\', \'type\': \'password\', \'placeholder\': \'https:')
    body = body.replace('При смене Podkop перезапускается.', 'Выбор сохраняется в конфигурации.')
    body = body.replace('Как часто podkop скачивает список серверов заново.', 'Интервал в конфигурации. В этой сборке обновление доступно вручную.')
    # Extend the original tab bar. Enumerate owner apps only on explicit access.
    body = body.replace("{ id: 'ctl', label: 'Настройки' }", "{ id: 'apps', label: 'Приложения' }, { id: 'ctl', label: 'Настройки' }")
    body = body.replace("if (t.id === 'srv') loadSrv();", "if (t.id === 'srv') loadSrv(); if(t.id==='apps') picker.load();")
    body = body.replace('panes = { sub: subPane,', 'var picker = appPicker(); panes = { apps: picker.pane, sub: subPane,')
    body = body.replace('svcPane, ctlPane ]', 'svcPane, picker.pane, ctlPane ]')
    return Path(__file__).with_name('page.js').read_text().replace('/* SHARED */',shared).replace('/* UPSTREAM */',body)
