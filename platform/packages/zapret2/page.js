/* Zapret2 StressOzz 5.153 · Android bindings */
/* DIALOG */
export default async function mount(api){
    const hint=text=>E('p',{'class':'zm-hint'},text);
    const rpc=method=>(...args)=>api.call(method,...args);
    const view={z2Shown:true};
    const zm={ask,toast,editorBar,z2ConfGet:rpc('z2_conf_get'),z2ConfSet:rpc('z2_conf_set'),z2ConfRestore:rpc('z2_conf_restore'),z2StratGet:rpc('z2_strat_get'),z2StratSet:rpc('z2_strat_set'),
        z2StratBlockGet:rpc('z2_strat_block_get'),z2StratBlockSet:rpc('z2_strat_block_set')};
    api.signal.addEventListener('abort',()=>_dlgOpen.slice().forEach(x=>x.close(x.val)),{once:true});
    const {names,active,error}=await api.call('profiles');
    if(error)return hint(error);
    const select=E('select',{style:'max-width:100%', 'aria-label':'Шаблон стратегии'},
        names.map(n=>E('option',{value:n},n)));
    select.value=active;
    /* STRATEGIES */
    return E('div',{},[
        card('Шаблон nfqws2',[hint('Сохранение проверяет параметры без запуска перехвата. При замене шаблона текущие правки будут потеряны.'),select]),
        z2StratCard(view),z2ConfCard(view)
    ]);
}
