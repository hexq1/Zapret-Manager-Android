/* StressOzz Web 5.153 · Android bindings. Apache-2.0 */
/* COMMON */
export default async function mount(api){
    const view={extend:x=>x};
    const setTimeout=(fn,ms,...args)=>window.setTimeout(()=>{if(!api.signal.aborted)fn(...args)},ms);
    const call=async(method,arg='')=>{
        const result=await api.call(method,arg);
        if(result.error)throw Error(result.error);
        return result;
    };
    async function androidAction(action){
        if(action==='subs'){
            await call('update_subs');
            if(!api.snapshot().desired[api.id])return;
            action='restart';
        }
        await api.control(action==='apply'?'restart':action);
        await api.refresh();
    }
    const status=async()=>{
        const result=await call('status');
        return {...result,installed:true,enabled:result.running||result.desired,
            version:'0.9.17',singbox:api.meta.Core,warn:api.snapshot().warnings?.forkozz?['bytetube']:[]};
    };
    const zm={ask,dialog,swRow,toast,busyToast,dock,linksEditor,exclParse,exclHit,deadNodeDialog,
        svcIco,svcCard,svcGroup,svcGrid,svcPickToggle,isTchGroup,riNote,riCovers,routeCheck,routeWhere,hidePicker,subMeta,
        forkopConfigGet:()=>call('cfg'),forkopStatus:status,
        forkopConfigSet:payload=>api.call('set',payload),
        async forkopAction(method,arg=''){
            const result=await api.call(method,arg);
            if(!result.error&&['hide','secdel'].includes(method)&&api.snapshot().desired[api.id]){
                await androidAction('restart');
                result.started=true;
            }
            return result;
        }
    };
    api.signal.addEventListener('abort',()=>_dlgOpen.slice().forEach(x=>x.close(x.val)),{once:true});
    let catalog;
    function androidApps(host,running){
        if(host.dataset.running===String(running))return;
        host.dataset.running=running;
        host.replaceChildren(E('h3',{},['Приложения Android']),para('Правила всех секций действуют только для выбранных приложений основного профиля. Локальная сеть идёт напрямую.'));
        const rows=E('div'), query=E('input',{type:'search',placeholder:'Поиск по приложению'});
        const note=para('');
        host.append(query,note,rows);
        catalog??=call('apps');
        Promise.all([catalog,call('routing_get')]).then(([{apps},routing])=>{
            if(!host.contains(rows))return;
            const selected=new Set(routing.uids);
            const save=btn('Сохранить приложения',async()=>{
                try{
                    await call('routing_set',JSON.stringify({uids:[...selected]}));
                    toast('Выбор приложений сохранён','info');
                }catch(e){toast(e.message,'error')}
            },'positive');
            function draw(){
                note.textContent=running?'Чтобы изменить выбор, остановите Forkozz.':'Выбрано UID · '+selected.size;
                save.disabled=running||!selected.size;
                rows.replaceChildren(...apps.filter(a=>a.package.toLowerCase().includes(query.value.toLowerCase())).map(a=>
                    swRow(selected.has(a.uid),a.package,'UID '+a.uid,()=>{
                        if(selected.has(a.uid))selected.delete(a.uid);else selected.add(a.uid);
                        draw();
                    },running)));
            }
            query.oninput=draw;
            host.insertBefore(actions(save),rows);
            draw();
        }).catch(e=>{note.textContent=e.message;catalog=null});
    }
    function androidProfiles(host,selected,choose,running){
        const list=E('div',{class:'zm-actions'});
        const name=E('input',{placeholder:'Название профиля',maxlength:'15',autocomplete:'off'});
        const format=E('select',{},[['wg','WireGuard'],['warp-wg','WARP · WireGuard'],['warp-masque','WARP · MASQUE'],['uri','Ссылка на сервер'],['json','JSON sing-box']].map(([value,label])=>E('option',{value},[label])));
        const body=E('textarea',{rows:5,spellcheck:'false',autocomplete:'off',class:'zm-secret-in',placeholder:'Конфигурация WireGuard'});
        format.onchange=()=>{
            body.value='';
            body.placeholder=format.value.startsWith('warp-')?'JSON параметров WARP или {} для регистрации при первом запуске':
                format.value==='wg'?'Конфигурация WireGuard':format.value==='uri'?'Ссылка на сервер':'Один транспорт с тегом proxy';
        };
        async function draw(){
            const {profiles}=await call('profiles');
            list.replaceChildren(...profiles.map(p=>btn(p.id+' · '+p.type,()=>choose(p.id),selected===p.id?'positive':'')));
            if(!profiles.length)list.append(para('Сохранённых профилей пока нет.'));
        }
        draw().catch(e=>toast(e.message,'error'));
        host.append(list,para('Туннель действует в пределах секции. Профили хранятся на телефоне. Для WARP без учётных данных регистрация выполняется при запуске.'));
        if(running){host.append(para('Для импорта нового профиля остановите Forkozz.'));return}
        const save=btn('Импортировать профиль',async()=>{
            save.disabled=true;
            try{
                const r=await api.call('profile_import',name.value.trim(),format.value,body.value.trim());
                if(r.error)throw Error(r.error);
                body.value='';
                choose(r.id);
            }catch(e){toast(e.message,'error')}finally{save.disabled=false}
        },'positive');
        host.append(field('Название',name),field('Формат',format),body,actions(save));
    }
    function androidDiagnostics(host){
        async function read(){
            try{
                const r=await call('diagnostics');
                output.textContent=['Стек TUN · '+r.stack, r.pid?'PID · '+r.pid:'Остановлен',
                    'Правила приложений · '+(r.rules||[]).length,r.routes].join('\n');
            }catch(e){output.textContent=e.message}
        }
        const output=pre('');
        host.replaceChildren(E('h3',{},['Диагностика']),actions(btn('Проверить маршруты',read)),output);
    }
    const page=(function(){
/* VIEW */
    })();
    const loaded=await page.load();
    if(!loaded[1]||loaded[1].error)throw Error(loaded[1]?.error||'Не удалось прочитать настройки NetShift');
    return page.render(loaded);
}
