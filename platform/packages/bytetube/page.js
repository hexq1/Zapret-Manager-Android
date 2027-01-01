/* ByeTube, StressOzz 5.153 · Android bindings */
/* PRESETS */
/* HELPERS */
export default async function mount(api){
    let cfg=await api.call('config'), busy=false;
    if(cfg.error)return hint(cfg.error);
    const bannerEl=E('div'),presetsCard=E('div',{'class':'zm-card'});
    function guard(){return busy}
    function refreshState(){renderStrategy()}
    const bt={toast,async setStrategy(opts){
        const preset=presets.find(opts);
        const res=await api.call('strategy',preset.id);
        if(!res.error)cfg=res;
        return res;
    }};
    async function domainEditor(){
        let data=await api.call('test_list');
        if(data.error)return hint(data.error);
        const tst={domains:data.count,domains_custom:data.custom};
        const texts={domains:data.text},editors={};
        const zm={saveBar,ask:text=>new Promise(resolve=>{
            function finish(ok){ui.hideModal();resolve(ok)}
            ui.showModal('Домены для проверки',[hint(text),E('div',{class:'zm-actions'},[
                btn('Отмена','',()=>finish(false)),
                btn('Сбросить','cbi-button-negative',()=>finish(true))
            ])]);
        })};
        async function change(...args){
            try{
                const r=await api.call('test_list',...args);
                if(!r.error)data=r;
                return r;
            }catch{return {error:'Не удалось сохранить список'}}
        }
        bt.listGet=async()=>data.text;
        bt.listSet=(_,value)=>change('set',value);
        bt.listReset=()=>change('reset');
        /* EDITOR */
        editors.domains.sync();
        return editors.domains.node;
    }
    /* STRATEGY */
    renderStrategy();
    const res=await api.call('domains');
    const domains=E('details',{'class':'zm-card'},[
        E('summary',{},'Стандартные домены ByeTube'),
        hint('Справочный список для будущего перехвата. Локальный прокси принимает все запросы подключённого клиента.'),
        E('pre',{style:'white-space:pre-wrap;overflow-wrap:anywhere'},res.error||res.domains.join('\n'))
    ]);
    return E('div',{},[
        card('ByeTube',hint('Для теста настройте SOCKS5 в приложении на 127.0.0.1, порт 1088. Прокси доступен локально без пароля. Остановите его перед сменой стратегии.')),
        bannerEl,presetsCard,await domainEditor(),domains
    ]);
}
