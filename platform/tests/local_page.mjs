/* Local, isolated Chromium integration. Provide a Linux payload with bin/control, plus the Android assets directory and manifest.json. */
import { chromium } from 'playwright-core';
import chrome from '@sparticuz/chromium';
import { readFileSync, mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { execFileSync } from 'node:child_process';
import assert from 'node:assert/strict';

const [payload,assets,manifest]=process.argv.slice(2);
const meta=JSON.parse(readFileSync(manifest));
const browser=await chromium.launch({executablePath:await chrome.executablePath(),args:chrome.args,headless:true});
const errors=[];
try {
 for(const theme of ['light','dark']){
  const data=mkdtempSync(tmpdir()+'/zm-page-');
  const page=await browser.newPage({viewport:{width:393,height:860},isMobile:true,hasTouch:true,locale:'ru-RU'});
  try {
   page.setDefaultTimeout(5000);
   const env={...process.env,ZM_DATA:data};
   const rpc=(method,args=[])=>execFileSync(payload+'/bin/control',['rpc',method],
     {env,cwd:payload,input:JSON.stringify({args})}).toString();
   page.on('pageerror',e=>errors.push(e.message));
   page.on('console',m=>{if(m.type()==='error')errors.push(m.text().slice(0,160))});
   await page.route('**/*',r=>{
     const url=new URL(r.request().url()), name=url.pathname.slice(1);
     if(url.hostname!=='manager.android.local')return r.abort();
     if(name.startsWith('page/'))return r.fulfill({contentType:'application/javascript',path:payload+'/resources/page.js'});
     if(!/^[a-z]+\.(js|css|html)$/.test(name))return r.abort();
     return r.fulfill({path:assets+'/'+name});
   });
   let lan='',queries=0;
   await page.exposeFunction('backend',q=>{
     if(q.Op==='snapshot')return {result:{sdk:37,abi:'arm64-v8a',api:1,memory:'MemTotal: 1048576\nMemAvailable: 524288',
      status:{[meta.ID]:'stopped'},errors:{},desired:{},conflicts:{},config:{Settings:{[meta.ID]:{Hour:-1,Auto:false}}},
      packages:{[meta.ID]:{Hash:'a'.repeat(64),Meta:meta}}}};
     if(q.Op==='rpc'&&meta.RPC.includes(q.Method)){
      // Browser tests for tgws use a deliberately invalid, non-secret fixture.
      // Real link generation is exercised separately, in a private Linux tempdir.
      if(meta.ID==='tgws'&&q.Method==='links')return {result:JSON.stringify({running:true,
         mt:'tg://proxy?server=127.0.0.1&port=1443&secret=fixture',socks:'socks5://127.0.0.1:1080'})};
      if(meta.ID==='tgws'&&q.Method.startsWith('lan')){
        if(q.Method==='lan_on'){
          assert.deepEqual(q.Args,['wlan0@192.168.3.2/24']);
          lan=q.Args[0];
        }
        if(q.Method==='lan_off')lan='';
        return {result:JSON.stringify({choices:[{name:'wlan0',prefix:'192.168.3.2/24'}],active:lan})};
      }
      if(['doh','dnscrypt'].includes(meta.ID)&&q.Method==='probe'){
        if(!queries++)return {result:rpc('probe')}; // The Linux config fixture is stopped.
        return {result:JSON.stringify({checks:[
          {Network:'IPv4 · UDP',Status:'Ошибка сервера (SERVFAIL)'},
          {Network:'IPv6 · TCP',Status:'Получен IPv4-адрес'}
        ]})};
      }
      const result=rpc(q.Method,q.Args);
      assert(!JSON.parse(result).error,q.Method);
      return {result};
     }
     throw Error('Unexpected request '+q.Op);
   });
   await page.addInitScript(theme=>{
     window.ManagerRpc={call:(n,s)=>window.backend(JSON.parse(s)).then(r=>window.reply(n,r))};
     localStorage.setItem('zmw.theme',theme);
   },theme);
   await page.goto('https://manager.android.local/index.html#/pkg_'+meta.ID+'_0');
   if(meta.ID==='zapret2'){
   const editor=page.locator('.zm-z2-editor textarea');
   await page.waitForFunction(()=>document.querySelector('.zm-z2-editor textarea')?.value.includes('udp=443,'));
   const original=await editor.inputValue();
   const changed=original.replace('udp=443,','udp=8443,');
   await editor.fill(changed);
   const cb=page.locator('.zm-z2-cb').first();
   await cb.click();
   await page.locator('.zm-z2-save').click();
   await page.getByText(/Порядок сохранён/).first().waitFor();
   assert.equal(JSON.parse(rpc('z2_strat_get')).items[0].on,false);
   await page.locator('.zm-z2-stale').waitFor();
   assert.equal(await editor.inputValue(),changed);
   await page.locator('.zm-z2-stale button').click();
   await page.locator('.zm-z2-stale').waitFor({state:'hidden'});
   await page.locator('.zm-z2-ed').first().click();
   await page.locator('.zm-z2-edit textarea').first().waitFor();
   await page.getByRole('button',{name:'Отмена',exact:true}).first().click();
   await page.getByRole('button',{name:'Восстановить стратегию по умолчанию'}).click();
   await page.locator('.zm-dlg-actions .cbi-button-positive').click();
   await page.waitForFunction(()=>document.querySelector('.zm-z2-cb')?.checked);
   assert.equal(JSON.parse(rpc('z2_strat_get')).items[0].on,true);
   await page.waitForFunction(orig=>document.querySelector('.zm-z2-editor textarea').value===orig,original);
   await page.locator('.zm-toast-show').evaluateAll(nodes=>nodes.forEach(n=>n.click()));
   await editor.fill(changed);
   await page.getByRole('button',{name:'Сохранить конфигурацию',exact:true}).click();
   await page.getByText('Сохранено. Проверка пройдена.',{exact:true}).first().waitFor();
   assert.equal(JSON.parse(rpc('z2_conf_get')).content,changed);
   await page.locator('.zm-toast-show').evaluateAll(nodes=>nodes.forEach(n=>n.click()));
   await page.getByRole('button',{name:'Восстановить файл',exact:true}).click();
   await page.locator('.zm-dlg-actions .cbi-button-positive').click();
   await page.waitForFunction(orig=>document.querySelector('.zm-z2-editor textarea').value===orig,original);
   assert.equal(JSON.parse(rpc('z2_conf_get')).content,original);
   assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
   assert.deepEqual(errors,[]);
   console.log(theme,'block editor, stale text warning, full UCI save and restore passed');
   }else if(meta.ID==='bytetube'){
     await page.locator('.zm-tile').filter({hasText:'Стратегия 2'}).first().click();
     await page.locator('.zm-tile.zm-active').filter({hasText:'Стратегия 2'}).waitFor();
     assert.equal(JSON.parse(rpc('config')).id,'p2');
     await page.locator('summary').filter({hasText:'Стандартные домены'}).click();
     assert((await page.locator('details pre').textContent()).includes('ytimg.com'));
     assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
     assert.deepEqual(errors,[]);
     const editor=page.locator('textarea.zm-config-editor');
     const original=await editor.inputValue();
     assert.equal(original.trim().split(/\s+/).length,32);
     await editor.fill('EXAMPLE.org, https://example.org/a; example.net');
     await page.locator('.zm-savebar-btns .cbi-button-positive').click();
     await page.getByText('Свой список · 2 доменов',{exact:true}).waitFor();
     assert.equal(await editor.inputValue(),'example.org\nexample.net\n');
     await page.setViewportSize({width:320,height:740});
     await page.getByText('Сбросить к встроенному',{exact:true}).click();
     await page.getByText('Сбросить',{exact:true}).click();
     await page.getByText('Встроенный список · 32 доменов',{exact:true}).waitFor();
     assert.equal(await editor.inputValue(),original);
     assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
     assert.deepEqual(errors,[]);
     console.log(theme,'preset saved, test domains normalized and reset independently');
   }else if(meta.ID==='tgws'){
     await page.locator('.zm-tg-qr-btn').first().waitFor();
     assert.equal(await page.locator('.zm-secret:not(.zm-secret-open)').count(),3);
     await page.locator('.zm-secret').first().click();
     assert.equal(await page.locator('.zm-secret-open').count(),1);
     for(const btn of await page.locator('.zm-tg-qr-btn').all())await btn.click();
     assert.equal(await page.locator('.zm-tg-qr-pic svg:visible').count(),3);
     assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
     assert.deepEqual(errors,[]);
     await page.getByText('Доступ из локальной сети',{exact:true}).click();
     const open=page.getByRole('button',{name:'Открыть доступ',exact:true});
     await open.waitFor();
     assert(await open.isDisabled());
     await page.getByLabel('Адрес локальной сети').selectOption({index:1});
     await open.click();
     await page.getByText('Доступ открыт',{exact:true}).waitFor();
     assert.equal(await page.locator('.zm-secret').count(),4);
     assert((await page.locator('details .zm-secret').last().textContent()).includes('server=192.168.3.2&port=1443'));
     await page.getByRole('button',{name:'Закрыть доступ'}).click();
     await open.waitFor();
     assert.equal(lan,'');
     assert.equal(await page.locator('.zm-secret').count(),3);
     assert.deepEqual(errors,[]);
     console.log(theme,'three hidden links, QR codes, explicit LAN address and close passed');
   }else if(['doh','dnscrypt'].includes(meta.ID)){
     if(meta.ID==='doh'){
       const select=page.getByLabel('Сервер DoH');
       await select.selectOption('google');
       assert.equal(await select.locator('option').count(),28);
       assert(!/yandex|яндекс|77\.88\./i.test(await page.content()));
       assert.equal(await page.getByLabel('IP-адрес сервера').inputValue(),'8.8.8.8');
     }else{
       const bytes=Buffer.concat([Buffer.from([2]),Buffer.alloc(8),Buffer.from('\x09192.0.2.1\0\x0fexample.invalid\x0a/dns-query')]);
       await page.getByLabel('DNS stamp').fill('sdns://'+bytes.toString('base64url'));
     }
     await page.getByRole('button',{name:'Сохранить',exact:true}).first().click();
     await page.getByText(/^Сохран(ено|ён сервер)/).first().waitFor();
     assert(JSON.parse(rpc('config')).configured);
     if(meta.ID==='doh'){
       const addr=Buffer.from('192.0.2.1:443'),host=Buffer.from('example.invalid'),path=Buffer.from('/dns-query');
       const bytes=Buffer.concat([Buffer.from([2]),Buffer.alloc(8),Buffer.from([addr.length]),addr,Buffer.from([0,host.length]),host,Buffer.from([path.length]),path]);
       await page.getByLabel('Свой DNS stamp').fill('sdns://'+bytes.toString('base64url'));
       await page.getByRole('button',{name:'Сохранить',exact:true}).first().click();
       await page.waitForFunction(()=>document.body.innerText.includes('Сохранено. Адрес сервера — 192.0.2.1'));
       assert.equal(JSON.parse(rpc('config')).url,'https://example.invalid/dns-query');
     }
     assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
     assert.deepEqual(errors,[]);
     assert.equal(queries,0);
     const test=page.getByRole('button',{name:'Проверить DNS',exact:true});
     await test.click();
     await page.getByText('Сначала запустите пакет',{exact:true}).waitFor();
     await page.setViewportSize({width:320,height:740});
     await test.click();
     await page.locator('.zm-row').filter({hasText:'IPv4 · UDPОшибка сервера (SERVFAIL)'}).waitFor();
     await page.locator('.zm-row').filter({hasText:'IPv6 · TCPПолучен IPv4-адрес'}).waitFor();
     assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
     assert.deepEqual(errors,[]);
     console.log(theme,meta.ID,'save, reread, stopped and mixed DNS results passed');
   }else if(meta.ID==='mixomo'){
     const click=async name=>{
       // The original notifications can cover buttons on narrow screens.
       await page.locator('.zm-toast-show').evaluateAll(nodes=>nodes.forEach(n=>n.click()));
       await page.getByRole('button',{name,exact:true}).first().click();
     };
     await click('Конфигурация Mihomo');
     await page.getByPlaceholder('https://...',{exact:true}).fill('https://example.invalid/feed');
     await click('Сохранить подписку');
     await page.locator('.zm-dlg-actions .cbi-button-positive').click();
     await page.getByRole('button',{name:'Очистить подписку'}).waitFor();
     assert.equal(await page.getByPlaceholder('https://...',{exact:true}).inputValue(),'');
     await click('MagiTrickle');
     await page.getByLabel('Домен или IP').fill('192.0.2.1');
     await page.getByText('Правило для всего IPv4',{exact:true}).click();
     await page.waitForFunction(()=>document.querySelector('[aria-label="Группы MagiTrickle"]').value.includes('0.0.0.0/0'));
     await click('Проверить маршрут');
     await page.getByText(/Mihomo · Весь трафик через Mixomo/).waitFor();
     assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
     await click('WARP');
     const warp=page.getByLabel('WARP.conf');
     const key=n=>Buffer.alloc(32,n).toString('base64');
     await warp.fill(`[Interface]\nAddress=192.0.2.1/32\nPrivateKey=${key(1)}\n[Peer]\nPublicKey=${key(2)}\nEndpoint=192.0.2.2:2408`);
     await click('Импортировать профиль');
     await click('Интегрировать в Mihomo');
     await page.getByText('В Mihomo выбран WARP. Туннель не запущен.',{exact:true}).waitFor();
     assert.equal(await warp.inputValue(),'');
     assert.equal(JSON.parse(rpc('config')).using_warp,true);
     await click('Конфигурация Mihomo');
     await page.getByText('В Mihomo выбран WARP',{exact:true}).waitFor();
     assert(!await page.getByRole('button',{name:'Очистить подписку'}).isVisible());
     await click('WARP');
     await click('Вернуть предыдущую конфигурацию');
     await warp.waitFor();
     const restored=JSON.parse(rpc('config'));
     assert(!restored.using_warp&&restored.subscription&&restored.mt_all);
     assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
     assert.deepEqual(errors,[]);
     console.log(theme,meta.ID,'subscription dialog, route preview, WARP integration and restore passed');
   }else throw Error('Unsupported package');
  } finally {await page.close();rmSync(data,{recursive:true,force:true})}
 }
} finally {await browser.close();if(errors.length)console.error(errors)}
