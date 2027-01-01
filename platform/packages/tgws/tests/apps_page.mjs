// Chromium models Android inventory; no device or real proxy links are used.
import {chromium} from 'playwright-core';
import chrome from '@sparticuz/chromium';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
const [assets,modulePath,manifestPath]=process.argv.slice(2);
const manifest=JSON.parse(await fs.readFile(manifestPath,'utf8'));
const moduleText=await fs.readFile(modulePath,'utf8');
const catalog=[{package:'org.alpha',uid:10001,title:'Альфа',system:false,version:1},
 {package:'org.beta',uid:10002,title:'Бета',system:false,version:1},
 {package:'org.system',uid:11000,title:'Система',system:true,version:1}];
const pairs=rows=>rows.map(({package:name,uid})=>({package:name,uid}));
const browser=await chromium.launch({executablePath:await chrome.executablePath(),args:chrome.args,headless:true});
try {
 for(const theme of ['light','dark']){
  while(catalog.length>3)catalog.pop();
  const page=await browser.newPage({viewport:{width:393,height:860},isMobile:true,hasTouch:true,locale:'ru-RU'});
  page.setDefaultTimeout(5000);
  const errors=[];page.on('pageerror',e=>errors.push(e.message));
  let saved=pairs([catalog[2]]),saves=0;
  await page.route('**/*',route=>{
   const url=new URL(route.request().url()),name=url.pathname.slice(1);
   if(url.hostname!=='manager.android.local')return route.abort();
   if(name.startsWith('page/tgws/'))return route.fulfill({body:moduleText,contentType:'text/javascript'});
   if(name.startsWith('icon/'))return route.fulfill({body:'<svg xmlns="http://www.w3.org/2000/svg" width="34" height="34"/>',contentType:'image/svg+xml'});
   if(!/^[a-z]+\.(js|css|html)$/.test(name))return route.abort();
   return route.fulfill({path:assets+'/'+name});
  });
  await page.exposeFunction('backend',q=>{
   if(q.Op==='snapshot')return {result:{sdk:37,abi:'arm64-v8a',api:1,memory:'',status:{tgws:'stopped'},errors:{},desired:{},conflicts:{},
    config:{Settings:{tgws:{Mode:'',Values:{},Hour:-1,Auto:false}}},packages:{tgws:{Hash:'a'.repeat(64),Meta:manifest}}}};
   assert.equal(q.Op,'rpc');assert.equal(q.ID,'tgws');
   if(q.Method==='links')return {result:JSON.stringify({running:false})};
   if(q.Method==='apps')return {result:JSON.stringify({apps:pairs(catalog),selected:saved,stale:false})};
   if(q.Method==='apps_save'){
    const chosen=JSON.parse(q.Args[0]);
    assert(chosen.every(a=>catalog.some(b=>a.package===b.package&&a.uid===b.uid)));
    saved=chosen;saves++;return {result:'{"ok":true}'};
   }
   if(q.Method==='apps_add'){assert.equal(q.Args[0],'org.manual');catalog.push({package:'org.manual',uid:10003,title:'Новый клиент',system:false,version:1});return {result:'{"ok":true}'};}
   if(q.Method==='apps_clear'){saved=[];return {result:'{"ok":true}'};}
   throw Error('Unexpected request '+q.Method);
  });
  await page.exposeFunction('appDescriptions',rows=>{
   assert.deepEqual(rows,pairs(catalog));return catalog;
  });
  await page.addInitScript(theme=>{
   window.ManagerRpc={call:(n,s)=>window.backend(JSON.parse(s)).then(r=>window.reply(n,r)),
    applications:(n,s)=>window.appDescriptions(JSON.parse(s)).then(r=>window.reply(n,{result:r}))};
   if(!localStorage.getItem('zmw.theme'))localStorage.setItem('zmw.theme',theme);
  },theme);
  await page.goto('https://manager.android.local/index.html#/pkg_tgws_0');
  const picker=page.locator('.app-picker');
  await picker.getByRole('switch',{name:'Альфа',exact:true}).waitFor();
  assert.equal(await picker.getByRole('switch').count(),2);
  await page.getByText('Основной режим «Приложения Telegram · IPv4»',{exact:false}).waitFor();
  await picker.getByRole('searchbox').fill('org.alpha');
  await picker.getByRole('button',{name:'Выбрать найденные',exact:true}).click();
  await page.getByRole('textbox',{name:'Имя пакета клиента'}).fill('org.manual');
  await page.getByRole('button',{name:'Добавить клиента',exact:true}).click();
  await page.getByText('Клиент добавлен',{exact:true}).waitFor();
  assert(await picker.getByRole('switch',{name:'Альфа',exact:true}).isChecked());
  await picker.getByRole('button',{name:'Сохранить выбор',exact:true}).click();
  await picker.getByText('Выбор сохранён.',{exact:true}).waitFor();
  assert.deepEqual(new Set(saved.map(a=>a.package)),new Set(['org.alpha','org.system']));
  await picker.getByRole('searchbox').fill('');
  await picker.getByRole('combobox',{name:'Фильтр приложений',exact:true}).selectOption('all');
  await picker.getByRole('combobox',{name:'Сортировка приложений',exact:true}).selectOption('chosen');
  await page.reload();
  await picker.getByRole('switch',{name:'Система',exact:true}).waitFor();
  assert.equal(await picker.getByRole('combobox',{name:'Фильтр приложений'}).inputValue(),'all');
  assert.equal(await picker.getByRole('combobox',{name:'Сортировка приложений'}).inputValue(),'chosen');
  assert(await picker.getByRole('switch',{name:'Альфа',exact:true}).isChecked());
  assert(await picker.getByRole('switch',{name:'Система',exact:true}).isChecked());
  await picker.getByRole('combobox',{name:'Фильтр приложений'}).selectOption('system');
  await picker.getByRole('button',{name:'Снять у найденных',exact:true}).click();
  await picker.getByRole('button',{name:'Сохранить выбор',exact:true}).click();
  await picker.getByText('Выбор сохранён.',{exact:true}).waitFor();
  assert.deepEqual(saved,pairs([catalog[0]]));assert.equal(saves,2);
  for(const width of [393,320]){
   await page.setViewportSize({width,height:860});
   assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),'horizontal overflow');
  }
  assert.deepEqual(errors,[]);
  console.log('PASS Telegram applications',theme,'393/320: stopped proxy, hidden selection, search, bulk, persistence');
  await page.close();
 }
}finally{await browser.close()}
