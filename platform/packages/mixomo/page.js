/* Mixomo · StressOzz 5.153 · Android bindings */
/* COMMON */
export default async function mount(api){
    const invoke=async(method,...args)=>{
        try{return await api.call(method,...args)}
        catch(e){return {error:'Нет ответа от Mixomo'}}
    };
    const hint=t=>E('p',{'class':'zm-hint'},t);
    let data=await invoke('config');
    if(data.error)return card('Mixomo',hint(data.error));
    const zm={toast,dialog,swRow,badge:(on,a,b)=>upstream_badge(on?'zm-ok':'zm-off',on?a:b),
        mixomoWarpIntegrateAction:()=>update('warp_use'),
        mixomoClearSubscription:()=>update('clear'),
        mixomoApplySubscription:url=>update('subscription',url),
        mixomoMagitrickleListSet:mode=>update(mode)};
    api.signal.addEventListener('abort',()=>_dlgOpen.slice().forEach(x=>x.close(x.val)),{once:true});
    const summary=E('div'),allCard=E('div',{'class':'zm-card'}),warpInfo=hint('');
    const excluded=E('input',{placeholder:'slow, old','aria-label':'Части названий'});
    const hidden=E('textarea',{rows:3,'aria-label':'Имена серверов'});
    const rules=E('textarea',{'class':'zm-config-editor',rows:12,spellcheck:'false','aria-label':'Группы MagiTrickle'});
    const address=E('input',{placeholder:'example.org','aria-label':'Домен или IP'});
    const note=hint('');
    const warpConfigEl=E('textarea',{rows:7,spellcheck:'false',autocomplete:'off','aria-label':'WARP.conf','class':'zm-config-editor zm-secret-in'});
    const warpConfCard=E('div',{'class':'zm-card'});
    let allBusy=false,presetBusy=false;
    /* UPSTREAM */
    function refreshAll(){
        renderSub(data);
        renderAll(data);
        summary.replaceChildren(card('Mihomo и hev-socks5-tunnel',
            row('Локальный SOCKS5','127.0.0.1 · '+data.port),
            row('Группы',data.groups.join(', ')||'Нет групп'),
            row('WARP',data.using_warp?'Выбран в Mihomo':data.warp?'Отдельный профиль сохранён':'Нет профиля'),
            hint('Правила Mihomo'),pre(data.rules.join('\n'))));
        warpInfo.textContent=data.using_warp?'В Mihomo выбран WARP. Туннель не запущен.':
            data.warp?'При интеграции WARP заменит текущую конфигурацию Mihomo. Её можно будет вернуть.':'Профиль ещё не добавлен.';
        integrateButton.hidden=!data.warp||data.using_warp;
        restoreButton.hidden=warpNotice.hidden=!data.using_warp;
        warpConfCard.hidden=subscriptionPane.hidden=data.using_warp;
        excluded.disabled=hidden.disabled=saveFilter.disabled=!data.subscription;
    }
    async function update(method,...args){
        if(busy)return {error:'Дождитесь завершения операции'};
        if((method==='all_on'||method==='all_off')&&rules.value!==data.magitrickle){
            return {error:'Сначала сохраните или отмените правки групп.'};
        }
        busy=true;
        try{
            const r=await invoke(method,...args);
            if(!r.error){
                data=r;
                if(['all_on','all_off','rules'].includes(method)){rules.value=r.magitrickle;note.textContent=''}
                if(['clear','filter'].includes(method)){excluded.value=r.exclude;hidden.value=r.hidden}
                if(method==='subscription')subInput.value='';
                refreshAll();
            }
            return r;
        }finally{busy=false}
    }
    function feedback(r){toast(r.error||'Изменения сохранены',r.error?'error':'info')}
    const saveFilter=btn('Сохранить исключения',async()=>feedback(await update('filter',excluded.value,hidden.value)),'positive');
    excluded.value=data.exclude;
    hidden.value=data.hidden;
    rules.value=data.magitrickle;
    panels.main.append(card('Mixomo',hint('Редактор конфигураций. Пакет не запускает туннель и не меняет трафик телефона.')),summary);
    const warpNotice=card('В Mihomo выбран WARP',hint('Чтобы изменить подписку, верните предыдущую конфигурацию на вкладке WARP.'));
    const subscriptionPane=E('div');
    panels.config.append(warpNotice,subscriptionPane);
    subscriptionPane.append(subCard,card('Исключённые серверы',hint('После добавления подписки можно исключить серверы по названию.'),
        field('Части названий через запятую',excluded),field('Точные названия по одному в строке',hidden),saveFilter));
    panels.magitrickle.append(allCard,card('Группы MagiTrickle',
        hint('YAML для интерфейса Mihomo. Поддерживаются domain, namespace, subnet и subnet6.'),rules,
        actions(btn('Сохранить группы',async()=>feedback(await update('rules',rules.value)),'positive'),
            btn('Отменить правки',()=>{rules.value=data.magitrickle}))),
        card('Проверка сохранённых правил',field('Домен или IP',address),
        btn('Проверить маршрут',async()=>{
            const r=await invoke('preview',address.value);
            note.textContent=r.error||(r.Matched?'Mihomo · '+r.Group:'Совпадений нет · напрямую');
        }),note));
    warpConfCard.append(actions(btn('Импортировать профиль',async()=>{
        const r=await update('warp',warpConfigEl.value);
        if(!r.error)warpConfigEl.value='';
        if(r.skipped)toast('Сохранено без I2, RandomTrailers и DisableCookies','warning');
        else feedback(r);
    },'positive')));
    const restoreButton=btn('Вернуть предыдущую конфигурацию',async()=>feedback(await update('warp_restore')));
    panels.warp.append(card('WARP в Mihomo',warpInfo,actions(integrateButton,restoreButton)),warpConfCard);
    refreshAll();renderTabBar();
    return E('div',{},[tabBar,...TABS.map(t=>panels[t.id])]);
}
