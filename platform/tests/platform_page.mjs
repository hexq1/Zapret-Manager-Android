/* Exercise the Android shell in an isolated Chromium page. RPC fixtures
 * have no access to the device, GitHub or the real package registry. */
import {chromium} from 'playwright-core';
import chrome from '@sparticuz/chromium';
import assert from 'node:assert/strict';

const [assets,section='libraries']=process.argv.slice(2);
const browser=await chromium.launch({executablePath:await chrome.executablePath(),args:chrome.args,headless:true});
try {
 for(const theme of ['light','dark']){
  const page=await browser.newPage({viewport:{width:393,height:860},isMobile:true,hasTouch:true,locale:'ru-RU'});
  const errors=[];
  page.setDefaultTimeout(4500);
  page.on('pageerror',e=>errors.push(e.message));
  page.on('console',m=>{if(m.type()==='error')errors.push(m.text().slice(0,160))});
  await page.route('**/*',r=>{
    const url=new URL(r.request().url()), name=url.pathname.slice(1);
    if(url.hostname!=='manager.android.local'||!/^[a-z]+\.(js|css|html)$/.test(name))return r.abort();
    return r.fulfill({path:assets+'/'+name});
  });
  const libs=[];
  let recovery=true;
  let unavailable=true;
  const inventory={Interfaces:{swlan0:'Wi-Fi',rndis0:'USB','bt-pan':'Bluetooth'},
    Clients:[{Interface:'swlan0',MAC:'02:00:00:00:00:01',Addresses:['192.0.2.2','2001:db8::2']}],
    Selected:[],Hardware:'on',BPF:'unknown'};
  await page.exposeFunction('backend',q=>{
    if(section==='recovery'){
      if(q.Op==='stop'){
        assert.equal(q.ID,'forkozz');recovery=false;return {result:true};
      }
      assert.equal(q.Op,'snapshot');
      return {result:{sdk:37,abi:'arm64-v8a',api:1,memory:'',load:'',errors:{},conflicts:{},desired:{},
        recovery:recovery?'TUN timeout':'',pending:recovery?['forkozz']:[],
        status:{forkozz:'needs_config'},config:{Settings:{forkozz:{Hour:-1,Auto:false}}},packages:{
          forkozz:{Hash:'a'.repeat(64),Meta:{Name:'Forkozz',Version:'test',Pages:[{Title:'Forkozz'}]}}}}};
    }
    if(section==='dashboard'&&q.Op==='catalog'){
      assert.equal(q.URL,'https://packages.invalid/releases/catalog.json');
      return {result:{Items:[{ID:'test',Name:'Пробный пакет',Description:'Описание',Revision:1,Version:'1.0',
        URL:'test.zip',SHA256:'e'.repeat(64)}],Source:q.URL,Channel:'dev',Sequence:1,Cached:false,Expired:false}};
    }
    if(section==='dashboard'&&q.Op==='snapshot')return {result:{
      sdk:37,abi:'arm64-v8a',api:1,memory:'MemTotal: 1048576 kB\nMemAvailable: 524288 kB',
      load:'0.3 0.1 0.5 2/512 399',time:'2026-12-30T10:00:00Z',timezone:'UTC',
      rollback:{},status:{zapret:'running',podkoplite:'stopped'},errors:{},desired:{zapret:true},conflicts:{},
      owners:{'nfqueue:23101':'zapret','firewall:ZM_PKG_Z1':'zapret'},
      config:{Settings:{zapret:{Hour:-1,Auto:true},podkoplite:{Hour:-1,Auto:false}}},
      packages:{
        zapret:{Hash:'c'.repeat(64),Meta:{Name:'Zapret',Version:'1.0.2-dev',Resources:['nfqueue:23101','firewall:ZM_PKG_Z1'],Pages:[{Title:'Zapret',Icon:'bolt'}]}},
        podkoplite:{Hash:'a'.repeat(64),Meta:{Name:'PodKapot',Version:'0.1.0-dev',EditorOnly:true,Pages:[{Title:'PodKapot',Icon:'layers'}]}}
      }}};
    if(q.Op==='snapshot')return {result:{sdk:37,abi:'arm64-v8a',api:1,memory:'MemTotal: 1048576\nMemAvailable: 524288',
      status:{zapret:'running'},errors:{},desired:{zapret:true},conflicts:{},config:{Settings:{zapret:{}}},packages:{
        zapret:{Hash:'c'.repeat(64),Meta:{Name:'Zapret',Version:'1.0.2-dev',Pages:[{Title:'Zapret',Icon:'bolt'}]}}}}};
    if(q.Op==='tether'){
      if(q.Method==='select')inventory.Selected=[q.Values];
      else if(q.Method==='remove')inventory.Selected=[];
      else assert.equal(q.Method,'inventory');
      inventory.Resolved=inventory.Clients.flatMap(c=>c.Addresses.filter(ip=>inventory.Selected.some(s=>
        s.Interface===c.Interface&&s.MAC===c.MAC&&(!s.IP||s.IP===ip))).map(IP=>({Interface:c.Interface,MAC:c.MAC,IP})));
      return {result:inventory};
    }
    if(q.Op==='library'){
      if(q.Method==='list')return {result:libs};
      if(q.Method==='selected'&&unavailable){
        unavailable=false;
        return {error:'Список стратегий временно недоступен'};
      }
      if(q.Method==='selected')return {result:libs.filter(l=>l.Selected&&l.Enabled).map(l=>l.ID+'/demo')};
      if(q.Method==='check'){
        assert.equal(q.Text,'demo');
        assert.equal(q.Hash,libs[0].Revision);
        return {result:{package:'Zapret',version:'1.0.2-dev'}};
      }
      if(q.Method==='changes')return {result:['+ стратегия demo']};
      if(q.Method==='add'){
        assert.equal(q.Mode,'heads');
        assert.equal(q.Values.ref,'main');
        libs.push({ID:q.ID,URL:q.Text,Revision:'a'.repeat(40),Kind:q.Mode,Ref:q.Values.ref,Enabled:true,Count:1,Last:1798676400,Error:'GitHub временно недоступен.'});
      }else if(q.Method==='select')libs[0].Selected=q.Auto;
      else if(q.Method==='remove')libs.pop();
      else throw Error('Unexpected method');
      return {result:true};
    }
    throw Error('Unexpected request '+q.Op);
  });
  await page.addInitScript(theme=>{
    window.ManagerRpc={call:(n,s)=>window.backend(JSON.parse(s)).then(r=>window.reply(n,r))};
    if(!localStorage.getItem('zmw.theme'))localStorage.setItem('zmw.theme',theme);
  },theme);
  const click=name=>page.getByRole('button',{name,exact:true}).first().click();
  const fit=async()=>assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
  if(section==='recovery'){
    await page.goto('https://manager.android.local/index.html#/dashboard');
    await page.getByText(/Восстановление не завершено: TUN timeout/).waitFor();
    await click('Остановить');
    await page.waitForFunction(()=>!document.body.innerText.includes('Восстановление не завершено'));
    assert.equal(await page.getByRole('button',{name:'Остановить',exact:true}).count(),0);
    await fit();assert.deepEqual(errors,[]);
    await page.close();continue;
  }
  if(section==='dashboard'){
    await page.goto('https://manager.android.local/index.html#/dashboard');
    const view=page.locator('.zm-wrap').last();
    await view.getByText('1 из 1',{exact:true}).waitFor();
    assert.equal(await page.locator('html').getAttribute('data-theme'),theme);
    await view.getByText('50%',{exact:true}).waitFor();
    await view.getByText('Редактор',{exact:true}).waitFor();
    assert.equal(await view.getByRole('button',{name:'Запустить',exact:true}).count(),0);
    assert.equal(await view.getByRole('button',{name:'Остановить',exact:true}).count(),1);
    await fit();
    await page.setViewportSize({width:320,height:680});
    await fit();
    await view.getByRole('link',{name:'Монитор'}).first().click();
    await page.locator('progress.zm-memory').waitFor();
    assert.equal(await page.locator('progress.zm-memory').getAttribute('value'),'50');
    await view.locator('.zm-row').filter({hasText:/Доступно512 МБ$/}).waitFor();
    await fit();
    await page.evaluate(()=>location.hash='/conflicts');
    await view.getByText('Очередь NFQUEUE · 23101',{exact:true}).first().waitFor();
    assert(!(await view.innerText()).includes('ZM_PKG_Z1'));
    await fit();
    await page.evaluate(()=>location.hash='/automation');
    await view.getByText(/Автозапуск не требуется/).waitFor();
    assert.deepEqual(errors,[]);
    const navigate=async id=>{
      await click('Меню');
      await page.locator('.zmw-nav-item[data-route="'+id+'"]').click();
      await page.waitForFunction(id=>location.hash==='#/'+id&&!document.body.classList.contains('zmw-drawer-open'),id);
    };
    await navigate('packages');
    await click('Каталог');
    assert.equal(await view.getByRole('button',{name:'Обновить каталог'}).count(),1);
    await navigate('settings');
    const url=page.getByLabel('Адрес каталога');
    await url.fill('https://packages.invalid/releases/catalog.json');
    await click('Сохранить');
    await url.fill('https://');
    await click('Сохранить');
    assert.equal(await page.evaluate(()=>localStorage.getItem('catalog')),'https://packages.invalid/releases/catalog.json');
    await page.emulateMedia({colorScheme:'dark'});
    await click('Как в системе');
    assert.equal(await page.locator('html').getAttribute('data-theme'),'dark');
    await page.locator('.zmw-theme-toggle').click();
    await page.getByRole('menuitemradio',{name:'Тёмная',exact:true}).click();
    assert.equal(await page.evaluate(()=>localStorage.getItem('zmw.theme')),'dark');
    await page.emulateMedia({colorScheme:'light'});
    await page.reload();
    await url.waitFor();
    assert.equal(await url.inputValue(),'https://packages.invalid/releases/catalog.json');
    assert.equal(await page.locator('html').getAttribute('data-theme'),'dark');
    await navigate('packages');
    await click('Каталог');
    await click('Обновить каталог');
    await view.getByText('Пробный пакет · 1.0',{exact:true}).waitFor();
    await click('Установить');
    await page.getByText('Загрузить из каталога?',{exact:true}).waitFor();
    await click('Отмена');
    await fit();
    await page.evaluate(()=>backPanel());
    await view.getByText('1 из 1',{exact:true}).waitFor();
    assert.deepEqual(errors,[]);
    await page.evaluate(()=>{
      const previous=catalog;
      const root={ID:'bundle',Revision:1,Dependencies:{left:1,right:1}};
      const common={ID:'common',Revision:1};
      catalog=[common,{ID:'left',Revision:1,Dependencies:{common:1}},
        {ID:'right',Revision:1,Dependencies:{common:2}}];
      try{
        let refused=false;
        try{resolve(root)}catch(e){refused=e.message==='Нужен пакет common ≥ 2'}
        if(!refused)throw Error('incompatible shared dependency accepted');
        common.Revision=2;
        const batch=resolve(root);
        if(batch.length!==4||batch[0]!==common||batch.at(-1)!==root)
          throw Error('dependency batch order changed');
        catalog[1].Dependencies={bundle:1};
        catalog.push(root);
        refused=false;
        try{resolve(root)}catch(e){refused=e.message.includes('Циклическая')}
        if(!refused)throw Error('cycle accepted');
      }finally{catalog=previous}
    });
    await navigate('packages');
    await click('Каталог');
    await page.evaluate(()=>{
      const previous=catalog;
      const base='https://packages.invalid/releases/catalog.json';
      const valid={ID:'fresh',Name:'Пробный пакет',Description:'Описание',Revision:1,Version:'1',URL:'fresh.zip',SHA256:'e'.repeat(64)};
      for(const Dependencies of [undefined,null,{}]){
        const rows=validatedCatalog([{...valid,Dependencies}],base);
        if(rows[0].URL!=='https://packages.invalid/releases/fresh.zip'||valid.URL!=='fresh.zip')throw Error('catalog normalization mutated source');
      }
      const invalid=[
        {...valid,Dependencies:[]},{...valid,Dependencies:'bad'},
        {...valid,Dependencies:{child:0}},{...valid,Dependencies:{child:-1}},
        {...valid,Dependencies:{child:1.5}},{...valid,Dependencies:{child:'2'}},
        {...valid,Dependencies:{child:2147483648}},{...valid,Dependencies:{fresh:1}},
        {...valid,Dependencies:{'bad id':1}},
        {...valid,Revision:2147483648},{...valid,Revision:Number.MAX_SAFE_INTEGER+1},
        {...valid,SHA256:['e'.repeat(64)]},{...valid,URL:{path:'fresh.zip'}}
      ];
      for(const item of invalid){
        let refused=false;
        try{validatedCatalog([item],base)}catch{refused=true}
        if(!refused)throw Error('invalid catalog entry accepted');
      }
      try{
        const special={...valid,ID:'constructor',Name:'Конструктор'};
        catalog=validatedCatalog([special],base);
        if(installedRelease('constructor')!==undefined)throw Error('inherited property treated as package');
        const batch=resolve({...valid,Dependencies:{constructor:1}});
        if(batch.length!==2||batch[0].ID!=='constructor')throw Error('inherited dependency lost');
        render();
        if(!document.getElementById('zmw-view').textContent.includes('Конструктор'))throw Error('valid special package failed to render');
      }finally{catalog=previous;render()}
    });
    assert.deepEqual(errors,[]);
    console.log(theme,'catalog schema, legacy dependencies and inherited property checks passed');
    console.log(theme,'dependency batch checks passed');
    console.log(theme,'dashboard, mobile navigation, settings persistence, theme, catalog and cancel passed at 393/320px');
  }else if(section==='tether'){
    await page.goto('https://manager.android.local/index.html#/tether');
    const select=page.getByLabel('Адрес клиента 02:00:00:00:00:01');
    await select.selectOption('2001:db8::2');
    await click('Выбрать');
    await page.getByText('Выбрано · 2001:db8::2',{exact:true}).waitFor();
    assert.equal(inventory.Selected[0].IP,'2001:db8::2');
    await fit();
    await page.setViewportSize({width:320,height:680});
    await page.getByText(/Ускорение может/).waitFor();
    await page.locator('.zm-row').filter({hasText:/IPv4 · 0\s+IPv6 · 1/}).waitFor();
    inventory.Clients[0].Addresses=['192.0.2.2'];
    await click('Обновить список');
    await page.getByText(/Ранее выбранный адрес недоступен/).waitFor();
    const change=page.getByRole('button',{name:'Изменить выбор',exact:true});
    assert(await change.isDisabled());
    assert.equal(inventory.Selected[0].IP,'2001:db8::2');
    assert.equal(inventory.Resolved.length,0);
    await fit();
    await select.selectOption('192.0.2.2');
    await change.click();
    await page.getByText('Выбрано · 192.0.2.2',{exact:true}).waitFor();
    await page.locator('.zm-row').filter({hasText:/IPv4 · 1\s+IPv6 · 0/}).waitFor();
    inventory.Clients=[];
    await click('Обновить список');
    await page.getByText('Нет подключения · 02:00:00:00:00:01',{exact:true}).waitFor();
    await click('Снять выбор');
    await page.getByText('Нет подключения · 02:00:00:00:00:01',{exact:true}).waitFor({state:'detached'});
    assert.deepEqual(inventory.Selected,[]);
    assert.deepEqual(errors,[]);
    console.log(theme,'tether dual-stack selection, disconnect and removal passed');
  }else if(section==='libraries'){
    await page.goto('https://manager.android.local/index.html#/libraries');
    await page.getByPlaceholder('my-library').fill('localtest');
    await page.getByPlaceholder('https://github.com/owner/repo').fill('https://github.com/org/list');
    await click('Добавить');
    await click('Выбрать для тестов');
    const selection=page.locator('.zm-row').filter({has:page.getByText('Для тестов',{exact:true})});
    await selection.filter({hasText:/Выбрана$/}).waitFor();
    assert.equal(libs[0].Selected,true);
    await page.getByText('Список стратегий временно недоступен',{exact:true}).waitFor();
    await page.getByText(/Используется сохранённая ревизия/).waitFor();
    assert(await page.getByRole('button',{name:'Удалить',exact:true}).isVisible());
    await page.setViewportSize({width:320,height:740});
    await fit();
    await click('Повторить');
    await click('Проверить параметры');
    await page.getByText('Zapret 1.0.2-dev · параметры приняты',{exact:true}).waitFor();
    await click('Изменения');
    await page.getByText('+ стратегия demo',{exact:true}).waitFor();
    await click('Закрыть');
    await fit();
    await click('Удалить');
    await click('Продолжить');
    await page.getByText('Подключённых библиотек пока нет.').waitFor();
    assert.equal(libs.length,0);
    assert.deepEqual(errors,[]);
    console.log(theme,'Git library form, selection, dry-run, changes and removal passed');
  }else throw Error('Unsupported section');
  await page.close();
 }
} finally {await browser.close()}
