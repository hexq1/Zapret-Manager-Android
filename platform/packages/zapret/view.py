"""Reviewed line ranges in the pinned StressOzz installer, Web 5.153."""
def generate(take,here):
    common = take(55776,55783)+take(55910,56015)+take(56041,56063)+take(57559,57577)
    def view(a,b):
        return take(67574+a,67574+b)
    # Keep upstream interactions through the list editor. Replace LAN client
    # discovery and the secondary router instance with local Android controls.
    source = view(1,536)+"""                    'Пропускать пакеты интерфейсов tun, wg и ppp. Внешнее соединение VPN может идти через обычный интерфейс.',
                    function() { toggleVpnSkip(!vsOn); }, !!extraBusy));
"""+view(541,1691)+"""                    return api.saveText(L.join('\\r\\n')).then(function(){zm.toast('Результаты сохранены в файл','info');});
"""+view(1697,2205)+"""                scriptCard.appendChild(E('p',{'class':'zm-hint'},(on && on.hint ? on.hint+'. ' : '') + 'В Android применяется один дополнительный фильтр nfqws. Системный hosts не изменяется.'));
"""+view(2220,2259).rstrip()+""",
                { id: 'ips', title: 'Исключения IP', hint: 'Адрес IPv4, IPv6 или подсеть CIDR в каждой строке.' },
                { id: 'discord', title: 'IP-список Discord', hint: 'Адреса для профиля 50-discord.' }
"""+view(2260,2429)+"""                        E('div', { 'class': 'zm-list-path' }, 'Профиль Android · ' + L.title)
"""+view(2431,2508)+"""
        androidPanels(panels,tabHooks,refreshAll);
"""+view(3126,3135)
    for old,new in [
        ("'Исключение устройств'","'Исключение приложений'"),("'Доп. секция'","'Профили и диагностика'"),
        ("'click': function() { doZapretAction('update'); }","'click': api.install"),
        ("zActions.push(E('button', {\n\t\t\t\t\t\t'class': 'cbi-button cbi-button-remove',",
         """zActions.push(E('button', {'class':'cbi-button','click':api.install},'Обновить из ZIP'));
                    zActions.push(E('button', {
                        'class': 'cbi-button cbi-button-remove',"""),
        ("E('h3', {}, 'Zapret')","E('h3', {}, 'Zapret · '+d.zapret_version)"),
        ('Пакеты, стратегии и списки удалятся','Пакет удалится. Настройки и списки сохранятся'),
        ("'Обновить список'","'Перечитать из пакета'"),
        ("'Стратегия Flowseal полностью заменяет текущую. В ней уже есть основной блок, игровой, блоки для YouTube и Discord. «Без основного блока» оставляет из набора только YouTube, Discord и игры.'","'Набор Flowseal включает собственные блоки. Отдельно выбранные дополнения имеют приоритет. Обновляйте ресурсы через подписанный ZIP.'"),
        ('/etc/config/zapret','профиле Android'),('/opt/zapret/ipset/zapret-hosts-user.txt','в редакторе списков'),
        ('в /root/custom_test.txt — так же, как в консольном Zapret Manager','в выбранном профиле Android'),
        ('Скачиваем ', 'Загружаем '),('скрипт и перезапускаем','фильтр и перезапускаем'),
        ('роутером','Android'),('роутере','телефоне'),('роутера','телефона'),('роутер','телефон'),('Роутер','Телефон'),
        ('Проверка займёт 5–10 минут.', 'Проверка может занять несколько минут.'),
        ('Сохранено, Zapret перезапущен','Настройки применены'),
        ('Zapret перезапущен','настройки применены'),
        ('ta.focus();','ta.focus();ta.setSelectionRange(0,0);ta.scrollTop=0;'),
        ("'class': 'zm-config-editor zm-list-editor'", "'class': 'zm-config-editor zm-list-editor', 'rows': '10'"),
        ("'Профиль Android · ' + L.title","'Локальный профиль Android'"),
        ('Тест идёт в фоне','Сначала запустите Zapret. Тест идёт в фоне'),
        ("window.addEventListener('zm:zstatus', zsSync);","window.addEventListener('zm:zstatus', zsSync,{signal:api.signal});"),
        ("document.addEventListener('visibilitychange', zsVis);","document.addEventListener('visibilitychange', zsVis,{signal:api.signal});"),
    ]:
        source=source.replace(old,new)
    return (here/'page.js').read_text().replace('/* COMMON */',common).replace('/* VIEW */',source)
