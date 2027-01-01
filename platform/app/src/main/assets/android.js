'use strict';
root=document.getElementById('zmw-root');
const base=ROUTES.slice(), pending=new Map(), busyBar=E('div',{id:'progress',hidden:''});
document.body.appendChild(busyBar);
const DEFAULT_CATALOG='https://raw.githubusercontent.com/hexq1/Zapret-Manager-Android-Packages/main/channels/dev.json';
const selectedCatalog=()=>sget('catalog')||DEFAULT_CATALOG;
let catalogInfo;
let n=0, state, catalog=[], busy=false, tab='installed', structure='';
const labels={editor:'Редактор',busy:'Фоновая операция',running:'Работает',stopped:'Остановлен',needs_config:'Требуется настройка',
  conflict:'Конфликт',error:'Ошибка',installed:'Установлен',missing:'Не установлен'};
const phases={start:'Запускается',stop:'Останавливается',restart:'Перезапускается',switch:'Переключение',
  rollback:'Откат версии',remove:'Удаление',remote:'Обновляется',rpc:'Вызов RPC',snapshot:'Проверка состояния'};
function themeEffective(){return themePref()==='auto'?(mqDark?.matches?'dark':'micro'):themePref()}
function themeBase(){return themeEffective()}
function setTheme(id){sset(K_THEME,id==='auto'?null:id,true);applyTheme()}
mqDark?.addEventListener('change',applyTheme);
function reply(n,data){
  const job=pending.get(n); if(!job)return;
  pending.delete(n);
  if(data.error)job.reject(Error(data.error.replace(/^java\.io\.IOException: /,'')));else job.resolve(data.result);
}
function rpc(q){
  return new Promise((resolve,reject)=>{
    pending.set(++n,{resolve,reject});
    if(q.applications)ManagerRpc.applications(n,JSON.stringify(q.applications));
    else if(q.report!=null)ManagerRpc.saveText(n,q.report); else if(q.pick) ManagerRpc.choose(n,q.pick); else ManagerRpc.call(n,JSON.stringify(q));
  });
}
function progress(text){
  busyBar.hidden=!text;
  busyBar.replaceChildren(E('span',{},[text]),E('progress'));
}
function card(title,...body){return upstream_card(title,body)}
function para(value,cls=''){return E('p',{class:cls},[value])}
function pre(value){return E('pre',{},[value])}
function btn(label,click,kind=''){return upstream_btn(label,kind?'cbi-button-'+kind:'',click)}
function actions(...items){return E('div',{class:'zm-actions'},items)}
function field(name,input){return E('label',{},[name,input])}
function link(id,label,ico){return E('a',{href:'#/'+id},[ico?icon(ico):null,label])}
function popup(title,body){ui.showModal(title,[body,actions(btn('Закрыть',ui.hideModal))])}
function confirmOp(title,text,q){
  ui.showModal(title,[para(text),actions(btn('Отмена',ui.hideModal),btn('Продолжить',()=>{ui.hideModal();perform(q)},'positive'))]);
}
function badge(status){
  const c={running:'ok',conflict:'warn',needs_config:'warn',error:'bad'}[status]||'off';
  return upstream_badge('zm-'+c,labels[status]);
}
function packageIds(){return Object.keys(state.packages).sort()}
function installedRelease(id){return Object.hasOwn(state.packages,id)?state.packages[id]:undefined}
function meta(id){return installedRelease(id).Meta}
function path(id,i=0){return 'pkg_'+id+'_'+i}
function localized(page,key){
  const tr=page.Translations||{};
  return tr[navigator.language]?.[key]||tr[navigator.language.split('-')[0]]?.[key]||page[key];
}
function build(){
  const pages=packageIds().flatMap(id=>meta(id).Pages.map((p,i)=>({
    id:path(id,i),title:localized(p,'Title'),sub:meta(id).Name+' · '+meta(id).Version,
    icon:Object.hasOwn(ICONS,p.Icon)?p.Icon:'layers',group:'Инструменты',dot:path(id,i),owner:id,index:i
  })));
  const next=JSON.stringify(pages);
  if(next!==structure){
    structure=next;
    const service=(id,title,sub,icon)=>({id,title,sub,icon,group:'Сервис'});
    ROUTES=[base[0],{...service('packages','Пакеты','Каталог, установка и обновления','layers'),group:'Обзор'},
      ...pages,base[2],service('logs','Журналы','История действий менеджера','list'),
      service('diagnostics','Диагностика','Целостность и состояние компонентов','info'),
      service('automation','Автоматизация','Автозапуск и расписание','clock'),
      service('conflicts','Конфликты','Владельцы сетевых ресурсов','alert'),
      service('tether','Раздача интернета','Wi-Fi, USB и Bluetooth','layers'),
      service('libraries','Библиотеки стратегий','Репозитории GitHub и ревизии','layers'),
      service('lists','Списки','Общие записи для инструментов','list'),base[1],
      service('settings','Настройки','Оформление и источник пакетов','gear')];
    ROUTE_BY_ID=Object.fromEntries(ROUTES.map(r=>[r.id,r]));
    navLinks={};navDots={};memRows={};root.replaceChildren();buildShell();document.body.classList.add('zmw-ready');
  }
  for(const r of ROUTES.filter(r=>r.owner)){
    const status=state.status[r.owner];
    navDots[r.dot].className='zmw-nav-dot '+({running:'zmw-on',error:'zmw-stop',conflict:'zmw-part'}[status]||'zmw-idle');
  }
  deviceEl.lastChild.textContent='SDK '+state.sdk+' · '+state.abi;
  const ram=memoryStats();
  if(ram)memRow('ram','Память',ram.used,ram.total);
  if(memRows.ram)memRows.ram.el.hidden=!ram;
  root.querySelector('.zmw-foot').textContent='Zapret Manager Android · hexq1 · Web UI StressOzz 5.153';
}
function controls(id){
  if(meta(id).EditorOnly)return null;
  if(state.status[id]==='busy')return para('Дождитесь завершения операции или отмените её на странице пакета.');
  const send=Op=>perform({Op,ID:id});
  if(state.status[id]==='running')return actions(btn('Остановить',()=>send('stop'),'negative'),btn('Перезапустить',()=>send('restart')));
  if(state.conflicts[id])return actions(btn('Переключить',()=>confirmOp('Переключить компонент?', 'Остановятся конфликтующие компоненты '+state.conflicts[id],{Op:'switch',ID:id}),'positive'),state.desired[id]||state.pending?.includes(id)?btn('Остановить',()=>send('stop')):null);
  if(state.status[id]==='needs_config'&&!state.pending?.includes(id))return currentRoute()===path(id)?para('Заполните обязательные поля.'):link(path(id),'Настроить','gear');
  return actions(btn('Запустить',()=>send('start'),'positive'),state.desired[id]||state.pending?.includes(id)?btn('Остановить',()=>send('stop')):null);
}
function summary(id){
  return [row(link(path(id),meta(id).Name,ROUTE_BY_ID[path(id)].icon),badge(meta(id).EditorOnly&&state.status[id]==='stopped'?'editor':state.status[id])),
    state.warnings?.[id]?para(state.warnings[id]):null,state.conflicts[id]?para(state.conflicts[id],'fault'):null,state.errors[id]?para(state.errors[id],'fault'):null];
}
function empty(){return card('Компоненты',para('Инструменты пока не установлены. Выберите пакет в каталоге или откройте ZIP.'),
  actions(btn('Открыть пакеты',()=>location.hash='/packages','positive'),btn('Установить ZIP',()=>perform({pick:11}))))}
function editor(id){
  const p=meta(id),pref=state.config.Settings[id],inputs=new Map(),mode=E('select');
  const modes=Object.keys(p.Modes||{});
  if(!modes.length&&!Object.keys(p.Settings||{}).length)return null;
  for(const k of modes)mode.append(E('option',{value:k},[p.ModeLabels?.[k]||k]));
  mode.value=pref.Mode;mode.disabled=state.status[id]==='running';
  for(const k of Object.keys(p.Settings||{})){
    const input=E('textarea',{rows:2,disabled:state.status[id]==='running'?'':null});input.value=pref.Values[k];inputs.set(k,input);
  }
  return card('Настройки',modes.length?field('Режим',mode):null,
    [...inputs].map(([k,input])=>field(k+(p.Required?.includes(k)?' *':''),input)),
    state.status[id]==='running'?para('Остановите компонент перед изменением настроек.'):
    actions(btn('Сохранить',()=>perform({Op:'configure',ID:id,Mode:mode.value,Values:Object.fromEntries([...inputs].map(([k,v])=>[k,v.value]))}),'positive')));
}
// The package owns routing state. Only the display preferences live in WebView.
function applicationPicker(api,methods){
  const pref='zm.apps.'+api.id+'.';
  const search=E('input',{type:'search',placeholder:'Название или пакет','aria-label':'Поиск приложения'});
  function select(key,label,values){
    const el=E('select',{'aria-label':label},Object.entries(values).map(([value,text])=>E('option',{value},text)));
    let last;
    try{last=localStorage.getItem(pref+key)}catch{}
    if(Object.hasOwn(values,last))el.value=last;
    el.onchange=()=>{
      try{localStorage.setItem(pref+key,el.value)}catch{}
      paint();
    };
    return el;
  }
  const filter=select('filter','Фильтр приложений',{user:'Пользовательские',all:'Все',system:'Системные',yes:'Выбранные',no:'Невыбранные'});
  const sort=select('sort','Сортировка приложений',{title:'По названию',chosen:'Сначала выбранные',other:'Сначала невыбранные'});
  const list=E('div',{class:'app-list'}),count=E('small'),note=E('div',{role:'status'});
  const all=btn('Выбрать найденные',()=>bulk(true)),none=btn('Снять у найденных',()=>bulk(false));
  const refresh=btn('Обновить список',()=>load(true));
  const save=btn('Сохранить выбор',()=>apply(chosen.size?methods.save:methods.clear),'positive');
  const check=btn('Проверить план',()=>apply(methods.check));
  const controls=E('div',{class:'app-controls'},[search,filter,sort,count,all,none]);
  const pane=card('Приложения',para('Основной профиль · только приложения с отдельным UID.'),
    controls,list,note,actions(save,methods.check?check:null,refresh));
  pane.classList.add('app-picker');
  const key=a=>a.package+'#'+a.uid;
  const collator=new Intl.Collator('ru',{sensitivity:'base',numeric:true});
  let catalog=[],visible=[],chosen=new Set(),saved=new Set(),loaded=false,pending=false,stale=false;
  const picked=a=>chosen.has(key(a));
  function sync(){
    const dirty=stale||saved.size!==chosen.size||[...saved].some(k=>!chosen.has(k));
    count.textContent='Выбрано '+chosen.size+' из '+catalog.length+' · найдено '+visible.length;
    refresh.disabled=pending;
    save.textContent=chosen.size?'Сохранить выбор':'Сбросить выбор';
    save.disabled=pending||!loaded||!dirty||chosen.size>1024;
    check.disabled=pending||dirty||!saved.size||!loaded;
    all.disabled=pending||!visible.some(a=>!picked(a));
    none.disabled=pending||!visible.some(picked);
  }
  function toggle(a,on){
    if(on)chosen.add(key(a));else chosen.delete(key(a));
    a.input.checked=on;
    note.textContent=chosen.size>1024?'Можно выбрать до 1024 приложений.':'';
  }
  function bulk(on){
    if(pending)return;
    for(const a of visible)toggle(a,on);
    paint();
  }
  const observer=new IntersectionObserver(entries=>{
    for(const entry of entries){
      const img=entry.target;
      if(!entry.isIntersecting||!list.contains(img))continue;
      observer.unobserve(img);
      img.src=img.dataset.icon;
    }
  },{root:list,rootMargin:'90px'});
  api.signal.addEventListener('abort',()=>observer.disconnect(),{once:true});
  function row(a){
    const input=a.input=E('input',{type:'checkbox',role:'switch','aria-label':a.title});
    input.checked=picked(a);
    input.onchange=()=>{
      toggle(a,input.checked);
      if(sort.value==='title'&&!['yes','no'].includes(filter.value))sync();else paint();
    };
    const icon=E('img',{alt:'',width:34,height:34,loading:'lazy',decoding:'async',
      'data-icon':'icon/'+a.uid+'/'+a.version+'/'+a.package});
    icon.onerror=()=>{icon.style.visibility='hidden'};
    return E('label',{class:'app-row'},[icon,E('span',{},[E('strong',{},a.title),E('small',{},a.package)]),input]);
  }
  function paint(){
    const q=search.value.trim().toLowerCase();
    visible=catalog.filter(a=>{
      switch(filter.value){
        case 'user':if(a.system)return false;break;
        case 'system':if(!a.system)return false;break;
        case 'yes':if(!picked(a))return false;break;
        case 'no':if(picked(a))return false;break;
      }
      return a.title.toLowerCase().includes(q)||a.package.toLowerCase().includes(q);
    });
    const direction=sort.value==='title'?0:sort.value==='chosen'?1:-1;
    visible.sort((a,b)=>direction*(picked(b)-picked(a))||collator.compare(a.title,b.title)||a.package.localeCompare(b.package));
    observer.disconnect();
    list.replaceChildren(...visible.map(a=>a.row??=row(a)));
    list.querySelectorAll('img:not([src])').forEach(img=>observer.observe(img));
    if(loaded&&!visible.length)list.append(para('Ничего не найдено'));
    sync();
  }
  async function run(task){
    if(pending||api.signal.aborted)return;
    pending=true;list.inert=true;sync();
    try{await task()}catch{note.textContent='Не удалось проверить приложения. Обновите список.'}
    finally{pending=false;list.inert=!loaded;sync()}
  }
  function load(force=false,preserveChoice=false){
    if(loaded&&!force)return;
    return run(async()=>{
      const previousChoice=new Set(chosen);
      loaded=false;
      note.textContent='Получаем список приложений…';
      const r=await api.call(methods.list);
      if(r.error){note.textContent=r.error;return}
      const records=await rpc({applications:r.apps});
      if(records.length!==r.apps.length||records.some((a,i)=>key(a)!==key(r.apps[i])))throw Error();
      catalog=records;
      saved=new Set((r.selected||[]).map(key));
      chosen=new Set(catalog.map(key).filter(k=>(preserveChoice?previousChoice:saved).has(k)));
      stale=r.stale||catalog.filter(a=>saved.has(key(a))).length!==saved.size;
      loaded=true;
      note.textContent=stale?'Состав приложений изменился. Проверьте выбор перед сохранением.':'';
      paint();
    });
  }
  function apply(method){
    return run(async()=>{
      const pairs=catalog.filter(picked).map(({package:name,uid})=>({package:name,uid}));
      const args=method===methods.save?[JSON.stringify(pairs)]:[];
      const r=await api.call(method,...args);
      if(!r.ok){note.textContent=r.error||'Ошибка проверки приложений';return}
      if(method===methods.check){
        note.textContent='План проверен · '+(r.ipv6?'IPv4 и IPv6':'IPv4')+' · приложений '+r.applications+'. Туннель не запущен.';
      }else{
        saved=new Set(chosen);stale=false;
        note.textContent=chosen.size?'Выбор сохранён.':'Выбор сброшен.';
      }
    });
  }
  search.oninput=paint;
  sync();
  return {pane,load};
}
let pageSession;
async function loadModule(host,id,index){
  const hash=metaHash(id), session=pageSession=new AbortController();
  let installing=false;
  const api={
    signal:session.signal,meta:meta(id),id,
    applicationPicker:typeof ManagerRpc.applications==='function'?methods=>applicationPicker(api,methods):undefined,
    call:async(Method,...Args)=>{
      // Returning from DocumentsUI can trigger a visibility poll for the
      // previous release while the native installer is changing its hash.
      if(session.signal.aborted||installing)return {error:'Страница обновляется'};
      try{return JSON.parse(await rpc({Op:'rpc',ID:id,Hash:hash,Method,Args}))}
      catch(e){
        if(session.signal.aborted||installing)return {error:'Страница обновляется'};
        throw e;
      }
    },
    control:(Op,options={})=>rpc({...options,Op,ID:id}),
    install:async()=>{
      if(installing||session.signal.aborted)return;
      installing=true;
      try{return await perform({pick:11})}finally{installing=false}
    },
    saveText:report=>rpc({report}),
    refresh:async()=>{state=await rpc({Op:'snapshot'});build()},
    settings:()=>state.config.Settings[id],snapshot:()=>state
  };
  try{
    const page=await import('./page/'+id+'/'+hash+'/'+index+'.js');
    if(!session.signal.aborted)host.replaceChildren(await page.default(api));
  }catch(e){
    console.error(e.stack||e.message);
    host.replaceChildren(card('Не удалось открыть страницу',para(e.message,'fault'),btn('Обновить',()=>route(true))));
  }
}
function telegramActions(){
  const hash=metaHash('tgws');
  async function connect(Protocol){
    if(mt.disabled)return;
    mt.disabled=socks.disabled=true;
    try{await rpc({Op:'telegram',Hash:hash,Protocol})}
    catch(e){toast(e.message,'error')}
    finally{mt.disabled=socks.disabled=false}
  }
  const mt=btn('Подключить в Telegram',()=>connect('mt'),'positive');
  const socks=btn('Открыть SOCKS5 в Telegram',()=>connect('socks'));
  return card('Подключение на этом устройстве',
    para('Основная кнопка открывает MTProto. Подтвердите подключение в Telegram.'),actions(mt,socks));
}
function packagePage(r){
  const id=r.owner,p=meta(id),pg=p.Pages[r.index];
  if(pg.Module){
    const host=E('div',{},['Открываем '+pg.Title+'…']);
    loadModule(host,id,r.index);
    if(id==='tgws'&&state.status[id]==='running')return [telegramActions(),host];
    return [host];
  }
  return [card(p.Name,summary(id),para(localized(pg,'Body')||p.Description),controls(id),
    actions(...Object.entries(pg.Actions||{}).map(([Method,label])=>btn(localized(pg,Method)||label,()=>perform({Op:'rpc',ID:id,Method})))),
    p.Pages.length>1?actions(...p.Pages.map((v,i)=>link(path(id,i),localized(v,'Title')))):null),editor(id)];
}
function installed(id){
  const p=meta(id);
  return card(p.Name+' · '+p.Version,summary(id),para(p.Description),
    row('Ядро',p.Core||'—'),row('Лицензия',p.License),row('Зависимости',Object.keys(p.Dependencies||{}).map(k=>installedRelease(k)?.Meta.Name||k).join(', ')||'—'),
    actions(link(path(id),'Открыть','arrow'),state.rollback[id]?btn('Откат к '+state.rollback[id],()=>confirmOp('Откатить пакет?',meta(id).Name,{Op:'rollback',ID:id})):null,
    btn('Удалить',()=>confirmOp('Удалить '+p.Name+'?','Настройки сохранятся.',{Op:'remove',ID:id}),'negative')));
}
function resolve(item){
  const plan=new Map(),stack=new Set();
  function add(p){
    if(plan.has(p.ID))return;
    if(stack.has(p.ID))throw Error('Циклическая зависимость '+p.ID);
    stack.add(p.ID);
    for(const [id,rev] of Object.entries(p.Dependencies||{})){
      if(installedRelease(id)?.Meta.Revision>=rev)continue;
      const dep=catalog.find(x=>x.ID===id&&x.Revision>=rev);
      if(!dep)throw Error('Нужен пакет '+id+' ≥ '+rev);
      add(dep);
    }
    stack.delete(p.ID);plan.set(p.ID,p);
  }
  add(item);
  // A later branch may require a newer revision of an already planned package.
  // Validate the final batch before presenting it for confirmation.
  for(const p of plan.values())for(const [id,rev] of Object.entries(p.Dependencies||{})){
    const selected=plan.get(id)||installedRelease(id)?.Meta;
    if(!selected||selected.Revision<rev)throw Error('Нужен пакет '+id+' ≥ '+rev);
  }
  return [...plan.values()];
}
function remote(item){
  try{if(catalogInfo?.Expired)throw Error('Каталог устарел. Сначала обновите его.');const Items=resolve(item);
    confirmOp('Загрузить из каталога?',Items.map(p=>p.ID+' · '+p.Version).join('\n'),{Op:'remote',Source:selectedCatalog(),Items});
  }catch(e){toast(e.message,'error')}
}
function catalogAddress(value,base){
  let address;
  try{address=new URL(value,base)}catch{throw Error('Проверьте адрес каталога или пакета')}
  if(address.protocol!=='https:'||address.username||address.password)
    throw Error('Укажите HTTPS-адрес без данных входа');
  return address.href;
}
function validatedCatalog(entries,base){
  const validID=id=>typeof id==='string'&&/^[a-z][a-z0-9_-]{0,47}$/.test(id);
  const validRevision=rev=>Number.isSafeInteger(rev)&&rev>=1&&rev<=2147483647;
  if(!Array.isArray(entries)||entries.length>512)throw Error('Некорректный каталог');
  const ids=new Set();
  return entries.map(entry=>{
    if(!entry||!validID(entry.ID)||typeof entry.Name!=='string'||typeof entry.Description!=='string')throw Error('Некорректный каталог');
    if(ids.has(entry.ID)||!validRevision(entry.Revision)||typeof entry.Version!=='string'||typeof entry.URL!=='string'||!entry.URL||typeof entry.SHA256!=='string'||!/^[a-f0-9]{64}$/.test(entry.SHA256))throw Error('Проверьте запись '+entry.ID);
    const deps=entry.Dependencies;
    if(deps!=null){
      if(typeof deps!=='object'||Array.isArray(deps))throw Error('Проверьте зависимости '+entry.Name);
      for(const [id,rev] of Object.entries(deps)){
        if(!validID(id)||id===entry.ID||!validRevision(rev))throw Error('Проверьте зависимости '+entry.Name);
      }
    }
    ids.add(entry.ID);
    return {...entry,URL:catalogAddress(entry.URL,base)};
  });
}
function packages(){
  const address=selectedCatalog();
  let source;
  if(address)try{source=catalogAddress(address)}catch{}
  const installedTab=tab==='installed';
  const tabs=E('div',{class:'zm-seg'},[['installed','Установленные'],['catalog','Каталог'],['updates','Обновления']].map(([k,title])=>
    E('button',{class:'zm-seg-item'+(tab===k?' zm-active':''),click:()=>{tab=k;render()}},[title])));
  const rows=catalog.filter(p=>tab==='catalog'||installedRelease(p.ID)&&p.Revision>meta(p.ID).Revision);
  const provenance=catalogInfo?para((catalogInfo.Channel==='dev'?'Dev · экспериментальные компоненты. ':'')+(catalogInfo.Cached?'Проверенная офлайн-копия. ':'Подпись каталога проверена. ')+(catalogInfo.Expired?'Срок истёк: обновите каталог.':'')):null;
  return [card('Управление пакетами',tabs,actions(btn('Установить ZIP',()=>perform({pick:11}),'positive'),
    installedTab||!source?null:btn('Обновить каталог',()=>perform({Op:'catalog',URL:source}))),
    provenance,installedTab?para('Можно выбрать несколько ZIP вместе с зависимостями.'):link('settings',source?new URL(source).hostname:'Указать HTTPS-адрес каталога','gear')),
    installedTab?(packageIds().length?packageIds().map(installed):card('Установленные',para('Нет установленных пакетов.'))):
    rows.length?rows.map(p=>card(p.Name+' · '+p.Version,para(p.Description),badge(installedRelease(p.ID)?'installed':'missing'),
      installedRelease(p.ID)&&p.Revision<meta(p.ID).Revision?para('Установлена более новая версия.'):actions(btn(!installedRelease(p.ID)?'Установить':p.Revision===meta(p.ID).Revision?'Переустановить':'Обновить',()=>remote(p),'positive')))):
      para(!source?'Укажите адрес каталога в настройках.':catalog.length?'Нет подходящих пакетов.':'Загрузите каталог по указанному адресу.')];
}
function automation(id){
  if(meta(id).EditorOnly)return card(meta(id).Name,para('Доступен только редактор. Автозапуск не требуется.'));
  const pref=state.config.Settings[id],hour=E('select');
  let enabled=pref.Auto;
  const auto=swRow(enabled,'Автозапуск','При загрузке Android',()=>{
    enabled=!enabled;auto.querySelector('.zm-switch').classList.toggle('zm-switch-on',enabled);
  });
  for(let i=-1;i<24;i++)hour.append(E('option',{value:i},[i<0?'Отключено':String(i).padStart(2,'0')+':00']));
  hour.value=pref.Hour;
  return card(meta(id).Name,auto,field('Ежедневный запуск · '+state.timezone,hour),
    btn('Сохранить',()=>perform({Op:'automation',ID:id,Auto:enabled,Hour:Number(hour.value)}),'positive'));
}
function tetherPage(){
  const area=E('div'),devices=E('div'),notice=para('');
  let pending=false;
  const refresh=btn('Обновить список',()=>request('inventory'));
  area.append(card('Раздача интернета',
    para('Выберите клиентов для будущих правил. Сейчас их трафик обрабатывает Android. Маршруты и DNS не меняются.'),
    actions(refresh),notice),devices);
  const mark=x=>({on:'Включено',off:'Выключено'}[x]||'Нет данных');
  const same=(a,b)=>a.Interface===b.Interface&&a.MAC===b.MAC;
  function show(data){
    const rows=Object.entries(data.Interfaces);
    const resolved=data.Resolved;
    const accelerated=data.Hardware==='on'||data.BPF==='on';
    const offload=accelerated?'Ускорение может проводить трафик в обход правил. Настройки Android сохранены.':
      data.Hardware==='off'&&data.BPF==='off'?'':'Нет полных данных об ускорении трафика.';
    const ipv6=resolved?.filter(a=>a.IP.includes(':')).length;
    devices.replaceChildren(card('Интерфейсы',
      rows.length?rows.map(([name,kind])=>row(kind,name)):para(data.Warning?'Состояние не определено':'Активная раздача не обнаружена'),
      row('Аппаратное ускорение',mark(data.Hardware)),row('Ускорение BPF',mark(data.BPF)),
      offload?para(offload):null,
      resolved?row('Подтверждённые адреса в выборе','IPv4 · '+(resolved.length-ipv6)+'   IPv6 · '+ipv6):null,
      data.Warning?para(data.Warning,'fault'):null));
    for(const c of data.Clients){
      const selected=data.Selected.find(s=>same(c,s));
      const current=selected&&(!selected.IP||c.Addresses.includes(selected.IP));
      const addresses=E('select',{'aria-label':'Адрес клиента '+c.MAC,style:'max-width:100%'},
        [E('option',{value:''},'Все адреса этого клиента'),
        ...c.Addresses.map(ip=>E('option',{value:ip},ip))]);
      if(selected&&!current)addresses.prepend(E('option',{value:'stale',disabled:''},'Выберите новый адрес'));
      addresses.value=current?selected.IP:selected?'stale':'';
      const choose=btn(selected?'Изменить выбор':'Выбрать',()=>request('select',{Interface:c.Interface,MAC:c.MAC,IP:addresses.value}),'positive');
      function sync(){choose.disabled=addresses.value==='stale'||(!!current&&addresses.value===selected.IP)}
      addresses.onchange=sync;
      sync();
      devices.append(card(data.Interfaces[c.Interface]+' · '+c.MAC,
        para(c.Addresses.join(' · ')),
        current?para('Выбрано · '+(selected.IP||'все адреса')):selected?para('Ранее выбранный адрес недоступен · '+selected.IP):null,
        field('Учитывать',addresses),actions(choose,selected?btn('Снять выбор',()=>request('remove',selected)):null)));
    }
    if(!data.Clients.length)devices.append(para('Нет клиентов с подтверждённым адресом.'));
    for(const key of data.Selected){
      if(data.Clients.some(c=>same(c,key)))continue;
      devices.append(card('Нет подключения · '+key.MAC,para(key.Interface+' · '+(key.IP||'все адреса')),
        btn('Снять выбор',()=>request('remove',key))));
    }
  }
  async function request(Method,Values){
    if(pending)return;
    pending=refresh.disabled=true;
    notice.textContent='Чтение состояния…';
    try{
      const data=await rpc({Op:'tether',Method,Values});
      if(!area.isConnected)return;
      show(data);
      notice.textContent='Клиентов · '+data.Clients.length+'   Выбрано · '+data.Selected.length;
    }catch(e){notice.textContent=e.message}
    finally{pending=refresh.disabled=false}
  }
  request('inventory');
  return [area];
}
function libraryPage(){
  const area=E('div'),form=E('div'),list=E('div');
  const source=E('input',{type:'url',placeholder:'https://github.com/owner/repo'});
  const name=E('input',{placeholder:'my-library',maxlength:'48'});
  const kind=E('select',{},[E('option',{value:'heads'},'Ветка'),E('option',{value:'tags'},'Тег')]);
  const ref=E('input',{placeholder:'main'}),folder=E('input',{placeholder:'Корень репозитория'});
  ref.value='main';
  const query=(Method,ID,extra={})=>({Op:'library',Method,ID,...extra});
  const update=(method,id,value)=>perform(query(method,id,{Auto:value}));
  form.append(card('Добавить библиотеку',
    para('Публичный GitHub-репозиторий с файлом strategies.json. Загружаются только данные. Встроенные стратегии остаются доступными.'),
    field('Название латиницей',name),field('Репозиторий',source),field('Источник',kind),field('Ветка или тег',ref),field('Подкаталог',folder),
    btn('Добавить',()=>perform(query('add',name.value.trim(),{Text:source.value.trim(),Mode:kind.value,
      Values:{ref:ref.value.trim(),folder:folder.value.trim()}})),'positive')));
  async function changes(id){
    try{
      const lines=await rpc(query('changes',id));
      popup('Изменения · '+id,pre(lines?.join('\n')||'Состав не изменился'));
    }catch(e){popup('Ошибка',para(e.message,'fault'))}
  }
  function entry(l){
    const id=l.ID;
    const source=l.URL.replace('https://github.com/','')+' · '+(l.Kind==='heads'?'ветка ':'тег ')+l.Ref+(l.Folder?' · '+l.Folder:'');
    return card(id,para(source),row('Ревизия',l.Revision.slice(0,12)),row('Стратегий',String(l.Count)),
      row('Состояние',l.Enabled?'Включена':'Отключена'),row('Автообновление',!l.Auto?'Выключено':l.Enabled?'Раз в сутки':'Приостановлено'),
      row('Для тестов',l.Selected?(l.Enabled?'Выбрана':'Приостановлено'):'Не выбрана'),
      l.Last?row('Последняя проверка',localTime(l.Last*1000)):null,
      l.Error?para(l.Error+' Используется сохранённая ревизия.','fault'):null,
      actions(btn(l.Enabled?'Отключить':'Включить',()=>update('enable',id,!l.Enabled)),
        btn('Обновить',()=>update('update',id,false)),btn('Изменения',()=>changes(id)),
        btn(l.Auto?'Отключить автообновление':'Обновлять ежедневно',()=>update('auto',id,!l.Auto)),
        btn(l.Selected?'Исключить из тестов':'Выбрать для тестов',()=>update('select',id,!l.Selected)),
        l.Rollback?btn('Откатить',()=>confirmOp('Откатить '+id+'?','Вернётся предыдущая ревизия. Автообновление отключится.',query('rollback',id))):null,
        btn('Удалить',()=>confirmOp('Удалить '+id+'?','Локальные копии обеих ревизий будут удалены.',query('remove',id)),'negative')));
  }
  async function checks(rows){
    if(!rows.some(l=>l.Enabled&&l.Selected))return;
    const available=['zapret','zapret2'].filter(id=>state.packages[id]);
    if(!available.length){
      list.append(para('Для проверки нужен установленный Zapret или Zapret2.'));
      return;
    }
    const items=[];
    for(const id of available){
      const selected=await rpc(query('selected','',{Mode:id}));
      for(const path of selected||[]){
        const [library,strategy]=path.split('/');
        const source=rows.find(l=>l.ID===library&&l.Selected&&l.Enabled);
        if(source)items.push({id,source,strategy});
      }
    }
    if(!items.length){
      list.append(para('Для установленного ядра в выбранных библиотеках нет стратегий.'));
      return;
    }
    const picker=E('select',{'aria-label':'Стратегия для проверки',style:'max-width:100%'},
      items.map(({id,source,strategy},i)=>E('option',{value:String(i)},meta(id).Name+' · '+source.ID+' / '+strategy)));
    const note=para('');
    picker.onchange=()=>{note.textContent=''};
    const check=btn('Проверить параметры',async()=>{
      const {source,strategy}=items[picker.selectedIndex];
      picker.disabled=check.disabled=true;
      note.textContent='Проверка…';
      try{
        const result=await rpc(query('check',source.ID,{Text:strategy,Hash:source.Revision}));
        note.textContent=result.package+' '+result.version+' · параметры приняты';
      }catch(e){note.textContent=e.message}
      finally{picker.disabled=check.disabled=false}
    },'positive');
    list.append(card('Проверка ядром',para('Проверяет параметры и списки без изменения работающей стратегии. Доступность сайтов не проверяется.'),
      picker,actions(check),note));
  }
  area.append(list,form);
  list.append(para('Чтение локального кеша…'));
  rpc(query('list','')).then(rows=>{
    list.replaceChildren(...rows.map(entry));
    if(!rows.length)list.append(para('Подключённых библиотек пока нет.'));
    else return checks(rows).catch(e=>list.append(card('Проверка ядром',para(e.message,'fault'),
      btn('Повторить',()=>route(false)))));
  }).catch(e=>list.replaceChildren(para(e.message,'fault')));
  return [area];
}
function settings(){
  const url=E('input',{type:'url',placeholder:'https://…/catalog.json','aria-label':'Адрес каталога'});url.value=selectedCatalog();
  const channel=E('select',{'aria-label':'Канал компонентов'},['dev','beta','stable'].map(v=>E('option',{value:v},v==='dev'?'Dev · экспериментальные':v==='beta'?'Beta':'Stable')));
  channel.value=url.value.endsWith('/beta.json')?'beta':url.value.endsWith('/stable.json')?'stable':'dev';
  channel.onchange=()=>{url.value=DEFAULT_CATALOG.replace('/dev.json','/'+channel.value+'.json')};
  const key=E('input',{type:'text','aria-label':'Открытый ключ каталога',placeholder:'Ed25519 · 64 hex-символа',spellcheck:'false'});
  return [card('Источник пакетов',field('Канал',channel),field('Адрес каталога',url),E('details',{},[E('summary',{},'Дополнительный доверенный источник'),para('Только открытый ключ Ed25519. Приватный ключ не вводите. Для стандартного каталога ключ уже встроен.'),key]),btn('Сохранить',async()=>{
    let address=url.value.trim();
    if(address)try{address=catalogAddress(address)}catch(e){toast(e.message,'error');return}
    if(key.value.trim()){
      try{await rpc({Op:'catalog_trust',URL:address,Mode:channel.value,Text:key.value.trim().toLowerCase()});key.value=''}
      catch(e){toast(e.message,'error');return}
    }
    sset('catalog',address||null,true);
    if((sget('catalog')||'')!==address)return toast('Не удалось сохранить адрес','error');
    url.value=selectedCatalog();catalog=[];catalogInfo=null;toast(address?'Адрес сохранён':'Стандартный адрес восстановлен');
  },'positive')),card('Оформление',actions(btn('Тема оформления',toggleTheme),btn('Как в системе',()=>setTheme('auto')))),
  card('О приложении',para('Zapret Manager Android · 1.0-dev\nAndroid — hexq1\nWeb UI 5.153 — StressOzz'),btn('Лицензия и авторство',()=>perform({Op:'about'})))];
}
function resourceName(key){
  const [type,detail]=key.split(':');
  const label={dpi:'Обработка DPI',dns:'Системный DNS',tun:'Туннель TUN',firewall:'Межсетевой экран',
    routes:'Таблица маршрутов',tcp:'Порт TCP',udp:'Порт UDP',nfqueue:'Очередь NFQUEUE'}[type]||'Сетевой ресурс';
  return detail&&type!=='firewall'?label+' · '+detail:label;
}
function memoryValue(name){
  const m=String(state.memory||'').match(new RegExp('^'+name+':\\s+(\\d+)\\s+kB','m'));
  return m?Number(m[1])*1024:null;
}
function memoryStats(){
  const total=memoryValue('MemTotal'),free=memoryValue('MemAvailable');
  if(!total||free===null||free>total)return null;
  const used=total-free;
  return {total,free,used,percent:Math.round(100*used/total)};
}
function overview(ids){
  const services=ids.filter(id=>!meta(id).EditorOnly);
  const started=services.filter(id=>state.status[id]==='running').length;
  const issues=ids.filter(id=>state.errors[id]||['error','needs_config','conflict'].includes(state.status[id]));
  const ram=memoryStats();
  const stat=(title,value)=>E('div',{class:'zm-overview-stat'},[E('span',{},title),E('b',{},value)]);
  return [card('Состояние',E('div',{class:'zm-overview'},[
    stat('Службы запущены',started+' из '+services.length),
    stat('Редакторы',String(ids.length-services.length)),
    stat('Занято памяти',ram?ram.percent+'%':'Нет данных')]),
    state.recovery?para('Восстановление не завершено: '+state.recovery+'. Остановите проблемный компонент, чтобы отменить незавершённое восстановление.','fault'):null,
    row('Android','SDK '+state.sdk+' · '+state.abi),
    row('Планировщик',state.scheduler?'Последний запуск · '+localTime(state.scheduler):'Нет свежих данных'),
    actions(btn('Обновить',()=>route(true)),link('monitor','Монитор','activity'))),
    ...(issues.length?[card('Требуют внимания',issues.map(id=>[summary(id),controls(id)]))]:[]),
    ...(!ids.length?[empty()]:ids.filter(id=>!issues.includes(id)).map(id=>card(meta(id).Name+' · '+meta(id).Version,
      badge(meta(id).EditorOnly?'editor':state.status[id]),state.warnings?.[id]?para(state.warnings[id]):null,
      actions(link(path(id),'Открыть','arrow')),controls(id)))),
    card('Управление',actions(link('packages','Пакеты','layers'),link('tether','Раздача интернета','layers'),
      link('conflicts','Конфликты','alert'),link('logs','Журналы','list'),link('settings','Настройки','gear')))];
}
function localTime(value){
  const d=new Date(value);
  return Number.isNaN(d.getTime())?'Нет данных':d.toLocaleString('ru-RU',{dateStyle:'short',timeStyle:'medium'});
}
function monitor(ids){
  const ram=memoryStats(),swap=memoryValue('SwapTotal'),freeSwap=memoryValue('SwapFree');
  const load=(state.load||'').trim().split(/\s+/).slice(0,3);
  const averages=load.length===3&&load.every(x=>/^\d+(\.\d+)?$/.test(x))?load.join(' · '):'Нет данных';
  return [card('Нагрузка',row('Обновлено',localTime(state.time)),row('За 1, 5 и 15 минут',averages),
    para('Среднее число задач, готовых к выполнению или ожидающих ввода-вывода. Обновляется каждые 5 секунд.')),
    card('Оперативная память',ram?[
      E('progress',{class:'zm-memory',max:'100',value:String(ram.percent),'aria-label':'Занято памяти'}),
      row('Занято',fmtSize(ram.used)+' · '+ram.percent+'%'),row('Доступно',fmtSize(ram.free)),row('Всего',fmtSize(ram.total))]:para('Нет данных'),
      swap&&freeSwap!==null&&freeSwap<=swap?row('Подкачка',fmtSize(swap-freeSwap)+' из '+fmtSize(swap)):null),
    card('Состояние компонентов',ids.length?ids.map(summary):para('Нет установленных пакетов.'))];
}
function capabilityPanel(){
  const body=E('div'),status=para('Проверка читает возможности текущего устройства. Отдельная недоступная функция не отключает менеджер.');
  const button=btn('Проверить возможности',async()=>{
    button.disabled=true;status.textContent='Проверяем устройство…';
    try{
      const r=await rpc({Op:'capabilities'});
      body.replaceChildren(row('Root-менеджер',r.RootManager),row('SELinux',r.SELinux),
        ...Object.values(r.Features).map(f=>row(f.Title,({available:'Доступно',unavailable:'Недоступно',unknown:'Не подтверждено'}[f.State]||'Не подтверждено')+' · '+f.Detail)));
      status.textContent='Проверка завершена. Наличие возможности не заменяет проверку реального трафика.';
    }catch{status.textContent='Не удалось проверить возможности. Остальные страницы доступны.'}
    finally{button.disabled=false}
  });
  return card('Совместимость устройства',status,button,body);
}
function content(r){
  const ids=packageIds();
  if(r.owner)return packagePage(r);
  switch(r.id){
    case 'dashboard':return overview(ids);
    case 'packages':return packages();
    case 'settings':return settings();
    case 'backup':return [card(r.title,para('В JSON сохранятся настройки инструментов, расписания и общие списки. Храните файл в надёжном месте.'),
      actions(btn('Создать копию',()=>perform({pick:12}),'positive'),btn('Восстановить',()=>confirmOp('Восстановить настройки?','Остановите компоненты. Текущие настройки будут заменены данными выбранного файла.',{pick:13}))))];
    case 'monitor':return monitor(ids);
    case 'logs':{
      const log=E('div',{class:'zm-log'});
      renderLog(log,state.logs||'Журнал пуст');
      requestAnimationFrame(()=>log.scrollTop=log.scrollHeight);
      return [card('События',log)];
    }
    case 'diagnostics':return [capabilityPanel(),card('Системная информация',row('API',state.api),row('SDK',state.sdk),row('Архитектура',state.abi)),
      ids.map(id=>card(meta(id).Name,summary(id),row('SHA-256',metaHash(id)),btn('Проверить файлы и подпись',()=>perform({Op:'diagnose',ID:id}))))];
    case 'conflicts':return [card('Занятые ресурсы',Object.keys(state.owners).length?Object.entries(state.owners).map(([k,v])=>row(resourceName(k),meta(v).Name)):para('Нет занятых ресурсов платформы.')),
      ids.map(id=>card(meta(id).Name,summary(id),meta(id).EditorOnly?para('Редактор не занимает сетевые ресурсы.'):row('Ресурсы',[...(meta(id).Resources||[]),...(meta(id).Modes?.[state.config.Settings[id].Mode]||[])].map(resourceName).join(', ')||'—'),controls(id)))];
    case 'automation':return [card('Планировщик',para(state.scheduler?'Последняя проверка · '+localTime(state.scheduler):'Нет недавних проверок. Планировщик запускается при загрузке Android.')), ...(ids.length?ids.map(automation):[empty()])];
    case 'tether':return tetherPage();
    case 'libraries':return libraryPage();
    case 'lists':{
      const input=E('textarea',{rows:14,spellcheck:'false'});input.value=state.config.Lists;
      const bar=editorBar(input,{saveLabel:'Сохранить',onSave:Text=>perform({Op:'lists',Text})});
      return [card('Общий список',field('По одной записи в строке',input),bar)];
    }
  }
}
function metaHash(id){return state.packages[id].Hash}
function render(){
  pageSession?.abort();
  const id=currentRoute(),r=ROUTE_BY_ID[id];
  titleEl.textContent=r.title;subEl.textContent=r.sub;
  for(const [key,a] of Object.entries(navLinks))a.classList.toggle('zmw-active',key===id);
  navFoldPaint();
  viewEl.replaceChildren(E('div',{class:'zm-wrap'},content(r)));
}
async function perform(q){
  if(busy)return false;
  busy=true;progress(phases[q.Op]||'Выполнение операции');
  try{
    const result=await rpc(q);
    if(q.Op==='catalog'){
      if(!result||!Array.isArray(result.Items))throw Error('Требуется подписанный каталог');
      const validated=validatedCatalog(result.Items,q.URL);
      if(q.URL!==catalogAddress(selectedCatalog()))return;
      catalog=validated;catalogInfo=result;render();toast((result.Cached?'Проверенная офлайн-копия · ':'Проверенная подпись · ')+validated.length+' пакетов');return;
    }
    if(['about','rpc','diagnose'].includes(q.Op)){
      popup(q.Method||q.ID||'StressOzz',pre(q.Op==='diagnose'?'Подпись и файлы проверены · '+labels[result]:result));return;
    }
    state=q.Op==='snapshot'?result:await rpc({Op:'snapshot'});
    if(q.pick===11||q.Op==='remote')tab='installed';
    build();render();
    if(q.Op!=='snapshot')toast('Готово','info',2200);
    return true;
  }catch(e){
    console.error(e.stack||e.message);
    if(!state)root.replaceChildren(card('Нет подключения к платформе',para(e.message),btn('Повторить',()=>route(true))));
    else popup('Ошибка',para(e.message,'fault'));
    return false;
  }finally{busy=false;progress('')}
}
function route(refresh){
  if(refresh||!state)return perform({Op:'snapshot'});
  render();window.scrollTo(0,0);
}
function backPanel(){
  if(document.querySelector('.zm-dlg-wrap'))document.dispatchEvent(new KeyboardEvent('keydown',{key:'Escape'}));
  else if(modalEl)ui.hideModal();
  else if(themeMenuEl)closeThemeMenu();
  else if(document.body.classList.contains('zmw-drawer-open'))closeDrawer();
  else if(currentRoute()!=='dashboard')location.hash='/dashboard';
  else return false;
  return true;
}
window.addEventListener('hashchange',()=>route(false));
window.addEventListener('error',e=>toast(e.message,'error'));
setInterval(()=>{if(!document.hidden&&!busy&&!modalEl&&state&&currentRoute()==='monitor')route(true)},5000);
route(true);
