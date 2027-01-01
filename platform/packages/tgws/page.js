/* Telegram WS Proxy · StressOzz 5.153 · Android bindings */
export default async function mount(api){
    const _zmRevealed=Object.create(null),privShown=()=>false;
    /* COMMON */
    const zm={secret,toast,qrSvg};
    /* LINKS */
    const state=await api.call('links');
    const hint=t=>E('p',{'class':'zm-hint'},t);
    const picker=api.applicationPicker?.({list:'apps',save:'apps_save',clear:'apps_clear'});
    const applications=picker?E('section',{},[
        hint('Основной режим «Приложения Telegram · IPv4»: выберите клиентов, сохраните выбор и запустите пакет. Отключите встроенный прокси в Telegram. Изменение выбора требует перезапуска.'),picker.pane
    ]):hint('Для выбора приложений обновите менеджер.');
    if(picker){
        const name=E('input',{type:'text',placeholder:'Имя пакета неизвестного клиента','aria-label':'Имя пакета клиента'});
        const status=hint('');status.setAttribute('role','status');
        let adding=false;
        const add=E('button',{class:'cbi-button',click:async()=>{
            if(adding)return;adding=true;add.disabled=true;
            try{const r=await api.call('apps_add',name.value.trim());
                if(r.error){status.textContent=r.error;return}
                await picker.load(true,true);status.textContent='Клиент добавлен';name.value='';
            }catch{status.textContent='Не удалось добавить клиента'}
            finally{adding=false;add.disabled=false}
        }},'Добавить клиента');
        applications.append(hint('Показаны клиенты Telegram и браузеры. Telegram Web пока не поддерживает прозрачный транспорт: браузеры не выбирайте. IPv6 и устройства раздачи в этом режиме ещё не перехватываются.'),name,add,status);
        await picker.load();
    }
    const wrap=(...body)=>E('div',{},[card('Telegram WS Proxy',...body),applications]);
    if(state.error)return wrap(hint(state.error));
    if(!state.running)return wrap(hint('Запустите пакет и откройте страницу для получения ссылок MTProto и SOCKS5.'));
    const socks=state.socks.replace('socks5://','').split(':');
    const link='tg://socks?server='+socks[0]+'&port='+socks[1];
    const lan=E('div'),message=hint('');
    let pending=false;
    async function update(method,...args){
        if(pending)return;
        pending=true;
        lan.inert=true;
        message.textContent='Проверяем доступ…';
        try{
            const r=await api.call(method,...args);
            if(r.error){message.textContent=r.error;return}
            const options=E('select',{'aria-label':'Адрес локальной сети'},[
                E('option',{value:''},'Выберите адрес'),
                ...r.choices.map(c=>E('option',{value:c.name+'@'+c.prefix},c.name+' · '+c.prefix))
            ]);
            const enable=E('button',{class:'cbi-button cbi-button-positive',disabled:'',
                click:()=>update('lan_on',options.value)},'Открыть доступ');
            options.onchange=()=>enable.disabled=!options.value;
            const close=E('button',{class:'cbi-button cbi-button-remove',click:()=>update('lan_off')},'Закрыть доступ');
            const reload=E('button',{class:'cbi-button',click:()=>update('lan')},'Обновить сети');
            const items=[hint('Только MTProto в выбранной доверенной подсети Wi-Fi до остановки прокси. SOCKS5 остаётся на телефоне.')];
            if(r.active){
                items.push(close);
                const active=r.choices.find(c=>c.name+'@'+c.prefix===r.active);
                if(active){
                    const ip=active.prefix.split('/')[0];
                    items.push(linkBlock(state.mt.replace('server=127.0.0.1&','server='+ip+'&'),'MTProto · '+active.prefix));
                }else items.push(hint('Сеть изменилась. Закройте доступ.'));
            }else if(r.choices.length)items.push(options,enable);
            else items.push(hint('Нет доступных частных сетей Wi-Fi с префиксом от /24 до /30.'));
            lan.replaceChildren(...items,reload);
            message.textContent=r.active?'Доступ открыт':'Доступ из сети выключен';
        }catch{message.textContent='Не удалось проверить доступ. Обновите страницу.'}
        finally{pending=false;lan.inert=false}
    }
    const panel=E('details',{},[E('summary',{},'MTProto через Wi-Fi · отдельно от перехвата'),message,lan]);
    panel.ontoggle=()=>{if(panel.open)update('lan')};
    return wrap(
        hint('Дополнительное ручное подключение. В прозрачном режиме встроенный прокси клиента должен быть выключен. Адрес 127.0.0.1 работает только на телефоне. Не передавайте ссылку и QR-код другим людям.'),
        linkBlock(state.mt,'MTProto'),linkBlock(link,'SOCKS5 для Telegram'),linkBlock(state.socks,'SOCKS5'),panel);
}
