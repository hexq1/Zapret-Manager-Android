"""Line ranges refer to the unmodified StressOzz 5.153 snapshot."""
from pathlib import Path

def generate(installer, view):
    common = installer.splitlines(True)
    lines = view.splitlines(True)
    def take(a,b):
        return ''.join(lines[a-1:b])
    shared = ''.join(''.join(common[a-1:b]) for a,b in (
        (55785,55902),(55910,56063),(56182,56193),(56241,56241),
        (56435,56447),(56759,57206)))
    source = (take(1,498) + take(500,631) + '''
        async function act(action) {
            if (busy || saving) return;
            busy = true;
            renderMain();
            try {
                await androidAction(action);
                servers = null;
                secProbed = false;
                await reload();
            } catch(e) { zm.toast(e.message,'error'); }
            finally { busy = false; renderAll(); }
        }
''' + take(669,893) + """
                ? 'Исключения и настройки действуют для всех секций. Выберите секцию, чтобы изменить подключение и сервисы.'
                : 'У каждой секции своё подключение и сервисы. Выбор приложений общий для всех секций.'));
""" + take(896,1155) + """
                    info('Перехват', 'Выбранные приложения · IPv4 и IPv6'),
""" + take(1157,1192) + take(1194,1236) + take(1244,1253) + '''
            b.push(E('button', {class:'cbi-button',click:api.install}, 'Обновить из ZIP'));
''' + take(1259,1261) + take(1310,1471) + """
            if (draft.mode === 'sub') {
""" + take(1479,1482) + "\n}\n" + take(1505,1509) +
         take(1510,1532) + '\n}\n}\n' +
         take(1561,1587) + """
                androidProfiles(connCard,draft.iface, id=>set('iface',id),st.running);
            }
            if (draft.mode !== 'iface')
""" + take(1601,1605) + take(1606,1953) + take(1965,1985) +
         take(2309,2326) + take(2329,2342) + take(2349,2378) +
         take(2396,2463) + '''
        function renderDev() { androidApps(allCard, st.running); }
''' + take(2545,2644) + "var PM=[];\n" + take(2646,2729) + '''
        }
        function renderSet() {
            renderDns();
            miscCard.replaceChildren(E('h3',{},'Трафик приложений'),
                sw(draft.kill,'Kill Switch','При потере туннеля блокировать внешний трафик выбранных приложений до восстановления. При ручной остановке доступ возобновится.',
                    function(){set('kill',!draft.kill);}),
                sw(draft.quic_off,'Блокировать QUIC в туннеле','Отклонять UDP на порт 443 для выбранных сервисов.',
                    function(){set('quic_off',!draft.quic_off);}));
        }
        function renderCheck() {
            renderRoute();
            androidDiagnostics(checkCard);
        }
''' + take(3071,3199))
    source = source.replace("vless|vmess|trojan|ss|","profile|vless|vmess|trojan|ss|",1)
    source = source.replace('connCard.appendChild(linksEd);', """connCard.appendChild(linksEd);
        const saved = E('div',{class:'zm-actions'});
        connCard.appendChild(saved);
        call('profiles').then(({profiles})=>{
            if (!saved.isConnected) return;
            for (const p of profiles) {
                if (['wireguard','warp','masque'].includes(p.type)) continue;
                const uri='profile://'+p.id+'#'+p.id;
                if (textLines(draft.links).some(v=>v.split('#')[0]===uri.split('#')[0])) continue;
                saved.appendChild(btn('Добавить '+p.id,()=>{
                    draft.links=[...textLines(draft.links),uri].join(String.fromCharCode(10));
                    linksEd.set(draft.links); taLinks.value=draft.links; touch(); renderPanes();
                }));
            }
        }).catch(e=>zm.toast(e.message,'error'));""")
    source = source.replace("label: 'Устройства'", "label: 'Приложения'")
    source = source.replace("var show = st.installed && configured() && st.enabled", "var show = st.installed && configured() && st.running")
    source = source.replace("Для серверов с XHTTP и VMess Forkozz сам поставит расширенный sing-box","Расширенный sing-box входит в пакет")
    source = source.replace("domKeep(s, ", "(").replace("domIcon(s)", "null")
    source = source.replace("zm.injectCss();","").replace("hostsWarn, ", "").replace("follow();","reload();").replace("d.pool || ''","d.pool || 'fallback'")
    source = source.replace("установлен вручную","в составе пакета").replace("выбор устройств","выбор приложений")
    source = source.replace("каждые 20 секунд","раз в минуту").replace("Роутер не ответил","Forkozz не ответил").replace("роутере","телефоне").replace("роутера","телефона").replace("роутер","телефон")
    source = source.replace("else bootLoad(!!st.running,", "else bootLoad(false,").replace("bootLoad(st.running && !secProbed,", "bootLoad(false,")
    source = source.replace("if (st.busy) { lastAct = ''; follow(); }", "if (st.busy) { busy = true; }")
    for pos in ('fullCard','exclCard','netCard','sbCard','panelCard'):
        source = ''.join(line for line in source.splitlines(True) if 'appendChild('+pos+');' not in line)
    return Path(__file__).with_name('page.js').read_text().replace('/* COMMON */',shared).replace('/* VIEW */',source)
