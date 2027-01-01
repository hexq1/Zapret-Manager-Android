/* Local, isolated Chromium integration. Provide a Linux payload with bin/uci
 * and bin/control, plus the Android assets directory and manifest.json. */
import { chromium } from 'playwright-core';
import chrome from '@sparticuz/chromium';
import { readFileSync, mkdtempSync, writeFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { execFileSync } from 'node:child_process';
import assert from 'node:assert/strict';

const [payload,assets,manifest]=process.argv.slice(2);
const picker=process.argv.includes('--picker');
const meta=JSON.parse(readFileSync(manifest));
const browser=await chromium.launch({executablePath:await chrome.executablePath(),args:chrome.args,headless:true});
const errors=[];
try {
 for(const theme of ['light','dark']){
  const data=mkdtempSync(tmpdir()+'/pl-browser-');
  const page=await browser.newPage({viewport:{width:393,height:860},isMobile:true,hasTouch:true,locale:'ru-RU'});
  try {
   page.setDefaultTimeout(5000);
   const env={...process.env,ZM_DATA:data};
   const uci=readFileSync(manifest.replace(/manifest[.]json$/,'tests/fixture.uci'),'utf8');
   const list='socks5://127.0.0.1:31001#First\nsocks5://127.0.0.1:31002#Second\n';
   const b64=text=>Buffer.from(text).toString('base64');
   writeFileSync(data+'/state.json', JSON.stringify({UCI:b64(uci),Feed:b64(list)}));
   const rpc=(method,args=[])=>execFileSync(payload+'/bin/control',['rpc',method],
     {env,cwd:payload,input:JSON.stringify({args})}).toString();
   page.on('pageerror',e=>errors.push(e.message));
   page.on('console',m=>{if(m.type()==='error')errors.push(m.text().slice(0,160))});
   await page.route('**/*',r=>{
     const url=new URL(r.request().url()), name=url.pathname.slice(1);
     if(url.hostname!=='manager.android.local')return r.abort();
     if(name.startsWith('icon/')){
       icons.add(name);
       return r.fulfill({contentType:'image/svg+xml',body:'<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32"/>'});
     }
     if(name.startsWith('page/'))return r.fulfill({contentType:'application/javascript',path:payload+'/resources/page.js'});
     if(!/^[a-z]+\.(js|css|html)$/.test(name))return r.abort();
     return r.fulfill({path:assets+'/'+name});
   });
   let groupCalls=0, singles=0, selected=[], reads=0;
   // Android package discovery is unavailable on the host. The Go tests
   // exercise the same save/clear/check sequence against a local UCI state.
   const catalog=[{package:'org.example.music',uid:10009},{package:'org.example.reader',uid:10010}];
   const icons=new Set();
   if(picker)catalog.push({package:'org.system.hidden',uid:11000},
     ...Array.from({length:100},(_,i)=>({package:'org.system.item'+i,uid:12000+i})));
   await page.exposeFunction('backend',q=>{
     if(q.Op==='rpc'&&q.Method.startsWith('pl_apps')){
       assert(meta.RPC.includes(q.Method));
       let result={ok:true};
       if(q.Method==='pl_apps'){
         reads++;
         result={apps:catalog,selected,stale:false};
       }else if(q.Method==='pl_apps_save'){
         selected=JSON.parse(q.Args[0]);
         if(!picker)assert.deepEqual(selected,[catalog[1]]);
       }else if(q.Method==='pl_apps_check'){
         assert.equal(selected.length,1);
         result={ok:true,applications:1,ipv6:true};
       }else if(q.Method==='pl_apps_clear')selected=[];
       else throw Error('Unknown application method');
       return {result:JSON.stringify(result)};
     }
     if(q.Op==='rpc'&&q.Method==='pl_ping'){
       const arg=JSON.parse(q.Args[0]);
       if(arg.group){
         assert.equal(arg.group,'PodKapot-out');
         groupCalls++;
         return {result:JSON.stringify({res:{'node-1':31}})};
       }
       assert.deepEqual(arg.tags,['node-2']);
       singles++;
       return {result:JSON.stringify({res:{'node-2':47}})};
     }
     if(q.Op==='snapshot')return {result:{sdk:37,abi:'arm64-v8a',api:1,memory:'MemTotal: 1048576\nMemAvailable: 524288',
      status:{podkoplite:'stopped'},errors:{},desired:{},conflicts:{},config:{Settings:{podkoplite:{Hour:-1,Auto:false}}},
      packages:{podkoplite:{Hash:'a'.repeat(64),Meta:meta}}}};
     if(q.Op==='rpc'&&['pl_get','pl_srv','pl_services','pl_save'].includes(q.Method)){
      if(q.Method==='pl_save'){
       const arg=JSON.parse(q.Args[0]);
       assert.equal(arg.url,'https://example.invalid/list');
       assert.notEqual(arg.load,'1');
      }
      const result=rpc(q.Method,q.Args);
      assert(!JSON.parse(result).error,q.Method);
      return {result};
     }
     throw Error('Unexpected request '+q.Op);
   });
   await page.addInitScript(({theme,picker})=>{
     window.ManagerRpc={call:(n,s)=>window.backend(JSON.parse(s)).then(r=>window.reply(n,r))};
     if(picker)window.ManagerRpc.applications=(n,pairs)=>window.reply(n,{result:JSON.parse(pairs).map(a=>({
       ...a,system:a.uid>=11000,version:45,title:({'10009':'Музыка','10010':'Книги','11000':'Часы'})[a.uid]||a.package
     }))});
     localStorage.setItem('zmw.theme',theme);
   },{theme,picker});
   await page.goto('https://manager.android.local/index.html#/pkg_podkoplite_0');
   if(!picker)for(const name of ['Подписка','Серверы','Сервисы','Настройки']){
     await page.getByRole('button',{name,exact:true}).first().click();
     if(name==='Серверы'){
      await page.getByText('First',{exact:true}).first().waitFor();
      await page.getByRole('button',{name:'Проверить задержку'}).first().click();
      await page.getByText(/47\s*мс/).first().waitFor();
      assert.equal(groupCalls,1);
      assert.equal(singles,1);
      await page.locator('.zm-tile').filter({hasText:'Баланс'}).first().click();
      await page.waitForTimeout(500);
      assert.equal(JSON.parse(rpc('pl_get')).mode,'balance');
     }
     if(name==='Сервисы'){
       await page.locator('.zm-svc').filter({hasText:'Discord'}).first().click();
       await page.waitForTimeout(500);
       assert(JSON.parse(rpc('pl_get')).services.includes('discord'));
     }
     assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),name);
   }
   assert.equal(reads,0);
   await page.getByRole('button',{name:'Приложения',exact:true}).click();
   await page.getByText('org.example.music',{exact:true}).waitFor();
   const button=name=>page.getByRole('button',{name,exact:true});
   if(picker){
     const rows=page.locator('.app-row'),filter=page.getByLabel('Фильтр приложений'),sort=page.getByLabel('Сортировка приложений');
     const search=page.getByLabel('Поиск приложения');
     const size=async width=>{
       await page.setViewportSize({width,height:780});
       assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),'overflow '+width);
     };
     await size(393);
     assert.equal(await filter.inputValue(),'user');
     assert.equal(await rows.count(),2);
     assert.equal(await rows.first().locator('strong').innerText(),'Книги');
     await rows.first().locator('img[src]').evaluate(i=>i.decode());
     await search.fill('МУЗ');
     await button('Выбрать найденные').click();
     await search.fill('');
     await sort.selectOption('chosen');
     assert.equal(await rows.first().locator('strong').innerText(),'Музыка');
     await filter.selectOption('system');
     await size(320);
     assert.equal(await rows.count(),101);
     assert(icons.size<50,'eager loading');
     const top=await filter.boundingBox();
     await page.locator('.app-list').evaluate(e=>e.scrollTop=e.scrollHeight);
     assert.equal((await filter.boundingBox()).y,top.y);
     await search.fill('SYSTEM.hidden');
     await button('Выбрать найденные').click();
     await search.fill('');
     await filter.selectOption('user');
     await button('Снять у найденных').click();
     await filter.selectOption('no');
     assert.equal(await rows.count(),102);
     await filter.selectOption('yes');
     assert.equal(await rows.count(),1);
     assert.equal(selected.length,0);
     await button('Сохранить выбор').click();
     await page.getByText('Выбор сохранён.',{exact:true}).waitFor();
     assert.deepEqual(selected,[catalog[2]]);
     await page.reload();
     await page.getByRole('button',{name:'Приложения',exact:true}).click();
     await rows.first().waitFor();
     assert.equal(await filter.inputValue(),'yes');
     assert.equal(await sort.inputValue(),'chosen');
     assert.equal(await rows.first().locator('strong').innerText(),'Часы');
     await filter.selectOption('all');
     assert.equal(await rows.count(),103);
     await rows.first().click();
     await button('Сбросить выбор').click();
     await page.getByText(/Выбор сброшен/).waitFor();
     assert.deepEqual(selected,[]);
     assert.deepEqual(errors,[]);
     console.log(theme,'picker filters, icons, hidden selection, sort, reload, clear, 320/393 passed');
     continue;
   }
   const check=button('Проверить план');
   assert(await check.isDisabled());
   await page.getByLabel('Поиск приложения').fill('reader');
   assert.equal(await page.getByText('org.example.music',{exact:true}).count(),0);
   await page.getByText('org.example.reader',{exact:true}).click();
   await button('Сохранить выбор').click();
   await page.getByText('Выбор сохранён.',{exact:true}).waitFor();
   await button('Обновить список').click();
   await check.click();
   await page.getByText(/План проверен · IPv4 и IPv6/).waitFor();
   assert.equal(reads,2);
   await page.setViewportSize({width:320,height:740});
   assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),'apps');
   await button('Сбросить выбор').click();
   await page.getByText(/Выбор сброшен/).waitFor();
   assert.equal(selected.length,0);
   assert(await check.isDisabled());
   assert.deepEqual(errors,[]);
   console.log(theme,'group latency, missing node retry, balance, services and fixture app picker passed');
  } finally {await page.close();rmSync(data,{recursive:true,force:true})}
 }
} finally {await browser.close();if(errors.length)console.error(errors)}
