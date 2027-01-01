/* StressOzz PodKapot Android bindings. Apache-2.0. */
/* SHARED */
function warnSeen(key){return Promise.resolve(sessionStorage.getItem('podkoplite.'+key)==='1')}
function uiFlagSet(key){sessionStorage.setItem('podkoplite.'+key,'1')}
export default async function mount(api){
    const zm={toast,busyToast,secretIn,fmtSize,torrentWarn,torrentWarnAuto,svcCard};
    const setTimeout=(fn,ms)=>window.setTimeout(()=>{if(!api.signal.aborted)fn()},ms);
    const rpc=method=>(...args)=>api.call(method,...args);
    const callGet=rpc('pl_get'), callSave=rpc('pl_save'), callSrv=rpc('pl_srv');
    const callServices=rpc('pl_services'), callAction=rpc('pl_action'), callPing=rpc('pl_ping');
    api.signal.addEventListener('abort',()=>_dlgOpen.slice().forEach(x=>x.close(x.val)),{once:true});
    function appPicker(){
        if(api.applicationPicker)return api.applicationPicker({
            list:'pl_apps',save:'pl_apps_save',clear:'pl_apps_clear',check:'pl_apps_check'
        });
        const search=E('input',{type:'search',placeholder:'Поиск по пакету','aria-label':'Поиск приложения'});
        const list=E('div'),count=hint(''),note=hint('');
        note.setAttribute('role','status');
        let catalog=[],saved=[],chosen=new Map(),loaded=false,pending=false,stale=false;
        const refresh=btn('Обновить список','',()=>load(true));
        const save=btn('Сохранить выбор','cbi-button-positive',()=>apply('pl_apps_save'));
        const clear=btn('Сбросить выбор','cbi-button-remove',()=>apply('pl_apps_clear'));
        const check=btn('Проверить план','',()=>apply('pl_apps_check'));
        const key=a=>a.package+'#'+a.uid;
        function sync(){
            const dirty=stale||saved.length!==chosen.size||saved.some(a=>!chosen.has(key(a)));
            count.textContent='Выбрано приложений: '+chosen.size+' из '+catalog.length;
            save.disabled=pending||!dirty||!chosen.size||chosen.size>1024;
            clear.disabled=pending||(!saved.length&&!chosen.size);
            check.disabled=pending||dirty||!saved.length;
            refresh.disabled=search.disabled=pending;
        }
        function paint(){
            const q=search.value.toLowerCase().trim();
            const visible=catalog.filter(a=>a.package.toLowerCase().includes(q));
            list.replaceChildren(...visible.map(a=>{
                const toggle=()=>{
                    if(pending)return;
                    if(chosen.has(key(a)))chosen.delete(key(a));else chosen.set(key(a),a);
                    note.textContent='';paint();
                };
                const row=swRow(chosen.has(key(a)),a.package,'UID '+a.uid,toggle,pending);
                row.style.overflowWrap='anywhere';
                return row;
            }));
            if(!visible.length)list.append(hint(q?'Ничего не найдено':'Нет доступных приложений.'));
            sync();
        }
        async function load(force=false){
            if(pending||(loaded&&!force))return;
            pending=true;sync();note.textContent='Получаем список приложений…';
            try{
                const r=await api.call('pl_apps');
                if(r.error){note.textContent=r.error;return}
                catalog=r.apps;saved=r.selected||[];stale=r.stale;loaded=true;
                const current=new Set(catalog.map(key));
                chosen=new Map(saved.filter(a=>current.has(key(a))).map(a=>[key(a),a]));
                note.textContent=stale?'Состав приложений изменился. Проверьте выбор и сохраните его заново.':'';
            }catch(e){note.textContent='Не удалось прочитать список приложений.'}
            finally{pending=false;paint()}
        }
        async function apply(method){
            if(pending)return;
            pending=true;paint();note.textContent='Проверяем…';
            try{
                const args=method==='pl_apps_save'?[JSON.stringify([...chosen.values()])]:[];
                const r=await api.call(method,...args);
                if(!r.ok){note.textContent=r.error||'Нет ответа от PodKapot';return}
                if(method==='pl_apps_check'){
                    note.textContent='План проверен · '+(r.ipv6?'IPv4 и IPv6':'IPv4')+' · приложений: '+r.applications+'. Туннель не запущен.';
                }else{
                    if(method==='pl_apps_clear')chosen.clear();
                    saved=[...chosen.values()];stale=false;
                    note.textContent=saved.length?'Выбор сохранён.':'Выбор сброшен. Перехват отключён.';
                }
            }catch(e){note.textContent='Нет ответа от PodKapot.'}
            finally{pending=false;paint()}
        }
        search.addEventListener('input',paint);
        sync();
        return {load,pane:card('Приложения',[
            hint('Приложения основного профиля с отдельным UID. Пустой выбор отключает перехват.'),
            search,count,E('div',{'class':'zm-actions'},[save,check,refresh,clear]),note,list
        ])};
    }
    /* UPSTREAM */
    return E('div',{},[
        card('PodKapot',[hint('Редактор конфигурации. Доступны импорт подписки, проверка серверов и сохранение правил. Перехват трафика приложений пока недоступен.')]),
        mainCard()
    ]);
}
