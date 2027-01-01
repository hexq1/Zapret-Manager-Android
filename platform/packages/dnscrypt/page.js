/* StressOzz DoH: cards, field rows, native service controls and DNS diagnostics. */
export default async function mount(api){
    /* DNS CHECK */
    const hint=t=>E('p',{'class':'zm-hint'},t);
    const state=await api.call('profile');
    const p=state.profile||{servers:[],relays:[],protocol:'all',strategy:'p2',ipv6:false,nolog:true,nofilter:true,dnssec:false};
    const servers=new Set(p.servers||[]),relays=new Set(p.relays||[]);
    const note=hint(state.error||(state.custom?'Сохранён собственный DNS Stamp. Каталожный профиль заменит его с возможностью отката.':'Выберите серверы или оставьте автоматический подбор движком.'));
    note.setAttribute('role','status');
    const chosen=E('div'),list=E('div',{style:'max-height:55vh;overflow:auto;overflow-wrap:anywhere'}),total=hint('');
    const search=E('input',{type:'search',placeholder:'Название или описание','aria-label':'Поиск DNS-серверов'});
    const protocols=['all','DNSCrypt','DoH','oDoH target'];
    const labels={'all':'Все протоколы','DNSCrypt':'DNSCrypt','DoH':'DNS over HTTPS','oDoH target':'Oblivious DoH','DNSCrypt relay':'Ретрансляторы DNSCrypt','oDoH relay':'Ретрансляторы ODoH'};
    const select=(name,options,value)=>{const s=E('select',{'aria-label':name},options.map(([k,t])=>E('option',{value:k},t)));s.value=value;return s};
    const protocol=select('Протокол профиля',protocols.map(k=>[k,labels[k]]),p.protocol);
    const filter=select('Категория каталога',[['','Все категории'],...Object.entries(labels).filter(([k])=>k!=='all')],'');
    const strategy=select('Выбор серверов',[['p2','Автоматически · два быстрых'],['fastest','Самый быстрый'],['first','Первый доступный'],['random','Случайный']],p.strategy);
    const checks={};
    for(const [key,title] of [['nolog','Без журналирования'],['nofilter','Без фильтрации'],['dnssec','Только DNSSEC'],['ipv6','Серверы IPv6']]){
        const box=E('input',{type:'checkbox','aria-label':title});box.checked=!!p[key];checks[key]=E('label',{},[box,' '+title]);checks[key].input=box;
    }
    let page=0,busy=false,timer,queued=false;
    api.signal.addEventListener('abort',()=>clearTimeout(timer),{once:true});
    function drawSelection(){
        chosen.replaceChildren(hint(servers.size?'Выбрано серверов: '+servers.size:'Автоматический подбор из каталога · dnscrypt-proxy'),hint('Ретрансляторов: '+relays.size));
        for(const [set,title] of [[servers,'Сервер'],[relays,'Ретранслятор']])for(const name of set){
            chosen.append(E('button',{class:'cbi-button',click:()=>{set.delete(name);drawSelection();render();}},title+' · '+name+' ×'));
        }
    }
    let records=[];
    function render(){
        list.replaceChildren(...records.map(r=>{
            const set=r.proto.endsWith('relay')?relays:servers;
            const box=E('input',{type:'checkbox','aria-label':r.name});box.checked=set.has(r.name);
            box.onchange=()=>{box.checked?set.add(r.name):set.delete(r.name);drawSelection()};
            return E('div',{'class':'cbi-value'},[E('label',{},[box,' '+r.name+' · '+labels[r.proto]]),hint(r.description),hint([r.ipv6?'IPv6':'IPv4',r.nolog?'без логов':'',r.nofilter?'без фильтрации':''].filter(Boolean).join(' · '))]);
        }));
        if(!records.length)list.append(hint('Серверы не найдены'));
    }
    const prev=E('button',{class:'cbi-button',click:()=>load(-1)},'Назад'),next=E('button',{class:'cbi-button',click:()=>load(1)},'Далее');
    async function load(delta=0){
        if(api.signal.aborted)return;if(busy){queued=true;return}busy=true;prev.disabled=next.disabled=true;
        const wanted=Math.max(0,page+delta);
        try{
            const r=await api.call('catalog',search.value.trim(),filter.value,String(wanted));
            if(r.error){note.textContent=r.error;return}
            page=r.page;records=r.servers;total.textContent='Найдено: '+r.total+' · страница '+(page+1);render();
            prev.disabled=page===0;next.disabled=(page+1)*r.pageSize>=r.total;
        }catch{note.textContent='Не удалось загрузить каталог'}finally{busy=false;if(queued){queued=false;load()}}
    }
    search.oninput=()=>{clearTimeout(timer);timer=setTimeout(()=>{page=0;load()},250)};
    filter.onchange=()=>{page=0;load()};
    const save=E('button',{class:'cbi-button cbi-button-positive',click:async()=>{
        save.disabled=true;
        try{
            const options={servers:[...servers],relays:[...relays],protocol:protocol.value,strategy:strategy.value};
            for(const [key,label] of Object.entries(checks))options[key]=label.input.checked;
            const r=await api.call('profile_save',JSON.stringify(options));note.textContent=r.error||'Профиль проверен движком и сохранён. Предыдущий конфиг доступен для отката.';
        }catch{note.textContent='Не удалось сохранить профиль'}finally{save.disabled=false}
    }},'Сохранить профиль');
    const rollback=E('button',{class:'cbi-button',click:async()=>{
        rollback.disabled=true;
        try{const r=await api.call('profile_rollback');note.textContent=r.error||'Предыдущий профиль восстановлен. Откройте страницу заново перед правкой.'}
        catch{note.textContent='Не удалось восстановить профиль'}finally{rollback.disabled=false}
    }},'Откатить профиль');
    const automatic=E('button',{class:'cbi-button',click:()=>{servers.clear();drawSelection();render()}},'Автоматический подбор');
    const stamp=E('input',{type:'password','aria-label':'DNS stamp',placeholder:'sdns://',autocomplete:'off'});
    const custom=E('button',{class:'cbi-button',click:async()=>{
        custom.disabled=true;
        try{const r=await api.call('save',stamp.value);if(!r.error)stamp.value='';note.textContent=r.error||'Собственный DNS Stamp сохранён'}finally{custom.disabled=false}
    }},'Сохранить DNS Stamp');
    drawSelection();await load();
    return card('DNSCrypt Proxy',hint('Официальные подписанные библиотеки DNSCrypt. Локальный порт 5354. Для правки остановите пакет. Применение системного DNS и DNS раздачи пока отдельно не включено.'),
        row('Протокол',protocol),row('Алгоритм',strategy),...Object.values(checks),note,chosen,automatic,save,rollback,
        E('details',{},[E('summary',{},'Собственный сервер'),stamp,custom]),
        E('section',{},[row('Категория',filter),row('Поиск',search),total,list,prev,next]),diagnostics());
}
