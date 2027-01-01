/* StressOzz Web 5.153, Apache-2.0. Android package bindings by hexq1. */
/* COMMON */
export default async function mount(api){
    const invoke=async(method,...args)=>{
        try{return await api.call(method,...args.map(String))}
        catch(error){toast(error.message,'error');throw error}
    };
    const call=method=>(...args)=>invoke(method,...args);
    const select=key=>value=>invoke('select',key,value);
    const option=key=>value=>invoke('option',key+':'+value);
    const status=call('status');
    async function zapretAction(action){
        try{
            if(action==='remove'){
                await api.control('stop');
                await api.control('remove');
                await api.refresh();
                location.hash='/packages';
                return;
            }
            if(action==='boot_on'||action==='boot_off'){
                await api.control('automation',{Auto:action==='boot_on',Hour:api.settings().Hour});
            }else await api.control(action);
            await api.refresh();
            return await status();
        }catch(e){return {error:e.message.replace(/^(?:java\.io\.IOException: )?(?:\w+ zapret: exit status \d+ )?/,'')}}
    }
    function pollJob(_,log,done,step){
        const poll=async()=>{
            if(api.signal.aborted)return;
            try{
                const r=await invoke('test_status');
                if(api.signal.aborted)return;
                log.textContent=r.log;
                log.scrollTop=log.scrollHeight;
                step?.(r.log);
                if(!r.running){await api.refresh();done(r.ok);return}
            }catch(e){toast(e.message,'error')}
            setTimeout(poll,1800);
        };
        poll();
    }
    function testAction(action,arg=''){
        if(action==='start'||action==='auto_run')return invoke('test',action==='start'?arg:'auto');
        if(action==='stop')return invoke('cancel');
        if(action==='ts_check')return invoke('ts',arg);
        return invoke('test_config',action,arg);
    }
    const seen=k=>localStorage.getItem('zm.zapret.'+k)==='1';
    const mark=k=>localStorage.setItem('zm.zapret.'+k,'1');
    const zm={
        ask,dialog,settle,changed,toast,swRow,saveBar,editorBar,busyToast,notifyStrategyResult,
        badge:(on,yes,no)=>upstream_badge(on?'zm-ok':'zm-off',on?yes:no),
        status,zapretAction,pollJob,testAction,testStatus:call('test_status'),testResults:call('results'),
        warnSeen:k=>Promise.resolve(seen(k)),uiFlagSet:mark,
        warnOnce:async(k,fn)=>{if(seen(k))return true;const ok=await fn();if(ok)mark(k);return ok},
        tsWarn:o=>ask((o.title||'В стратегии есть метка ts')+'\n\n'+(o.lead||'')+' На Android настройка Windows не нужна. '+(o.note||''),{okText:o.okText||'Продолжить'}),
        strategyListV:()=>invoke('catalog','v'),strategyListFlowseal:()=>invoke('catalog','general'),
        strategyListYoutube:()=>invoke('catalog','Yv'),
        strategySetV:select('main'),strategySetFlowseal:select('main'),strategySetYoutube:select('youtube'),
        gameStatus:call('game'),gameSet:n=>select('game')(n==='off'?n:'Gv'+n),
        gameSetFake:option('gfake'),gameToggleXtreme:()=>invoke('option','xtreme:toggle'),
        discordStatus:call('discord'),discordSetDv:n=>select('discord_id')(n==='off'?n:'Dv'+n),
        discordSetFake:option('dfake'),youtubeQuicSet:option('quic'),
        nfqwsOptGet:call('parameters'),nfqwsOptSet:call('save_parameters'),
        zapretOptSet:call('option'),zapretPending:call('pending'),zapretPortsGet:call('ports'),zapretPortsSet:call('save_ports'),
        zapretListGet:call('list'),zapretListSet:call('save_list'),zapretListRestore:call('restore'),zapretListsStatus:call('lists'),
        systemStatus:status,systemInfo:async()=>({model:'Android',version:api.meta.Version}),
        pageHref:()=> '#/automation',exclusionsStatus:status,injectCss:()=>document.styleSheets
    };
    function androidPanels(panels,hooks,refresh){
        const action=async(method,...args)=>{
            const r=await invoke(method,...args);
            if(r.error){toast(r.error,'error');return}
            toast('Настройки применены','info');
            refresh();
            await draw();
        };
        const draw=async()=>{
            const s=await status();
            const uids=E('textarea',{rows:5,placeholder:'10001\n10002'});
            uids.value=s.uids;
            const mode=E('select',{},['Все приложения','Исключить UID','Только выбранные UID'].map((t,i)=>E('option',{value:['all','exclude','only'][i]},[t])));
            mode.value=s.uidMode||'all';
            const list=pre('');
            panels.exclusions.replaceChildren(card('Исключение приложений',
                para('По одному UID приложения в строке. Правило распространяется на все приложения с этим UID.'),
                mode,uids,actions(btn('Сохранить и применить',()=>action('uids',mode.value,uids.value),'positive'),
                btn('Показать приложения и UID',async()=>{const r=await invoke('apps');list.textContent=r.text||r.error})),list));
            const log=pre('');
            panels.section2.replaceChildren(card('Профиль сети',
                para('У каждого профиля свои стратегии, порты и списки. При автоопределении проверяем интерфейсы раз в минуту. Если доступны оба, предпочитаем Wi-Fi.'),
                actions(...[['wifi','Wi-Fi'],['mobile','Мобильная сеть']].map(([key,title])=>btn(title,()=>action('profile',key,'off'),s.profile===key?'positive':''))),
                swRow(s.automatic,'Выбирать профиль автоматически','При ручном выборе автоопределение выключится.',()=>action('profile',s.profile,s.automatic?'off':'on')),
                swRow(s.quic_blocked,'Блокировать QUIC приложений','Отклоняет UDP на портах 80 и 443 для выбранных приложений.',()=>action('option','block:'+(s.quic_blocked?'0':'1')))),
                card('Диагностика и журнал',para('Состояние ядра, очередь, правила, счётчики и параметры работающего процесса.'),
                actions(btn('Обновить',async()=>{const r=await invoke('diagnostics');log.textContent=r.text||r.error}),
                btn('Проверить файлы',async()=>{try{await api.control('diagnose');toast('Подпись и файлы проверены','info')}catch(e){toast(e.message,'error')}})),log));
        };
        hooks.section2=hooks.exclusions=draw;
    }
    const view={extend:x=>x};
    const page=(function(){
/* VIEW */
    })();
    return page.render(await page.load());
}
