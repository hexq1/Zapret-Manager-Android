/* StressOzz 5.153 · выбор локального DoH */
/* PROVIDERS */
export default async function mount(api){
    /* DNS CHECK */
    const state=await api.call('config');
    const name=E('select',{style:'max-width:100%','aria-label':'Сервер DoH'});
    for(const g of GROUPS){
        const group=E('optgroup',{label:g.title});
        for(const id of groupIds(g)){
            const p=prov(id);
            if(p)group.appendChild(E('option',{value:id},p.label));
        }
        name.appendChild(group);
    }
    const ip=E('input',{placeholder:'IP-адрес сервера','aria-label':'IP-адрес сервера',spellcheck:'false'});
    const url=E('p',{'class':'zm-hint',style:'overflow-wrap:anywhere'});
    const note=E('p',{'class':'zm-hint'});
    const manual=E('textarea',{'aria-label':'Свой DNS stamp',placeholder:'sdns://…',spellcheck:'false'});
    function draw(){
        const p=prov(name.value);
        url.textContent=p.url;
        const addresses=bootAuto(p.url).split(',').map(s=>s.trim()).filter(Boolean);
        ip.value=state.url===p.url?state.ip:addresses[0]||'';
        note.textContent=addresses.length?'Адреса из каталога — '+bootFmt(p.boot):'Укажите IP сервера для подключения без системного DNS.';
    }
    const current=PROVIDERS.find(x=>x.url===state.url);
    name.value=current?.id||'cloudflare';
    name.onchange=draw;
    draw();
    if(state.error)note.textContent=state.error;
    const save=E('button',{'class':'cbi-button cbi-button-positive',click:async()=>{
        save.disabled=name.disabled=ip.disabled=true;
        try{
            const r=manual.value.trim()?await api.call('save',manual.value.trim()):await api.call('save',name.value,ip.value.trim());
            if(!r.error)Object.assign(state,r);
            note.textContent=r.error||'Сохранено. Адрес сервера — '+r.ip;
        }finally{save.disabled=name.disabled=ip.disabled=false}
    }},'Сохранить');
    return card('DNS over HTTPS',E('p',{'class':'zm-hint'},'Локальный порт 5053. Системный DNS не меняется. Для правки остановите пакет.'),
        row('Провайдер',name),url,row('IP',ip),note,
        row('Свой DNS stamp',manual),E('p',{'class':'zm-hint'},'Необязательно: DoH stamp для пользовательского сервера. Если поле заполнено, используется он.'),save,diagnostics());
}
