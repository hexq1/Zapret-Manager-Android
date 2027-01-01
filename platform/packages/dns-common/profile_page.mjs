import {chromium} from 'playwright-core';
import chrome from '@sparticuz/chromium';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
const [assets,modulePath,manifestPath]=process.argv.slice(2);
const manifest=JSON.parse(await fs.readFile(manifestPath,'utf8')),moduleText=await fs.readFile(modulePath,'utf8');
const records=[['quad9','DNSCrypt'],['cloudflare','DoH'],['odoh-cloudflare','oDoH target'],['odoh-relay','oDoH relay']].map(([name,proto])=>({name,proto,description:'Описание '+name+' <b>текст</b>',ipv6:false,nolog:true,nofilter:true}));
const browser=await chromium.launch({executablePath:await chrome.executablePath(),args:chrome.args,headless:true});
try{for(const theme of ['light','dark']){
 const page=await browser.newPage({viewport:{width:393,height:860},isMobile:true,hasTouch:true,locale:'ru-RU'});page.setDefaultTimeout(5000);
 const errors=[];page.on('pageerror',e=>errors.push(e.message));let saved;
 await page.route('**/*',route=>{
  const u=new URL(route.request().url()),name=u.pathname.slice(1);
  if(u.hostname!=='manager.android.local')return route.abort();
  if(name.startsWith('page/'))return route.fulfill({body:moduleText,contentType:'text/javascript'});
  if(!/^[a-z]+\.(js|css|html)$/.test(name))return route.abort();return route.fulfill({path:assets+'/'+name});
 });
 await page.exposeFunction('backend',q=>{
  if(q.Op==='snapshot')return {result:{sdk:37,abi:'arm64-v8a',api:1,memory:'',status:{dnscrypt:'stopped'},errors:{},desired:{},conflicts:{},config:{Settings:{dnscrypt:{Mode:'',Values:{},Hour:-1,Auto:false}}},packages:{dnscrypt:{Hash:'a'.repeat(64),Meta:manifest}}}};
  assert.equal(q.Op,'rpc');assert.equal(q.ID,'dnscrypt');let r;
  if(q.Method==='profile')r={configured:true,custom:true};
  else if(q.Method==='catalog'){
   const [query,proto,index]=q.Args;const found=records.filter(r=>(!proto||r.proto===proto)&&r.name.includes(query));r={servers:found,total:found.length,page:Number(index),pageSize:40,protocols:{}};
  }else if(q.Method==='profile_save'){saved=JSON.parse(q.Args[0]);r={configured:true,profile:saved};}
  else if(q.Method==='profile_rollback')r={error:'Предыдущий профиль отсутствует'};
  else if(q.Method==='probe')r={error:'Сначала запустите пакет'};
  else throw Error('Unexpected '+q.Method);
  return {result:JSON.stringify(r)};
 });
 await page.addInitScript(theme=>{
  const answer=(n,q)=>Promise.resolve(window.backend(q)).then(r=>window.reply(n,r));
  window.ManagerRpc={call:(n,s)=>answer(n,JSON.parse(s))};localStorage.setItem('zmw.theme',theme);
 },theme);
 await page.goto('https://manager.android.local/index.html#/pkg_dnscrypt_0');
 await page.getByRole('checkbox',{name:'quad9',exact:true}).check();
 await page.getByRole('combobox',{name:'Категория каталога',exact:true}).selectOption('oDoH target');
 await page.getByRole('checkbox',{name:'odoh-cloudflare',exact:true}).check();
 await page.getByRole('combobox',{name:'Категория каталога',exact:true}).selectOption('oDoH relay');
 await page.getByRole('checkbox',{name:'odoh-relay',exact:true}).check();
 await page.getByRole('button',{name:'Сохранить профиль',exact:true}).click();
 await page.getByText('Профиль проверен движком и сохранён.',{exact:false}).waitFor();
 assert.deepEqual(saved.servers,['quad9','odoh-cloudflare']);assert.deepEqual(saved.relays,['odoh-relay']);assert.equal(saved.strategy,'p2');
 await page.getByRole('button',{name:'Автоматический подбор',exact:true}).click();
 await page.getByRole('button',{name:'Сохранить профиль',exact:true}).click();await page.waitForTimeout(100);
 assert.deepEqual(saved.servers,[]);assert.deepEqual(saved.relays,['odoh-relay']);
 await page.getByRole('combobox',{name:'Категория каталога',exact:true}).selectOption('');
 await page.getByRole('searchbox',{name:'Поиск DNS-серверов',exact:true}).fill('cloudflare');
 await page.getByText('Найдено: 2',{exact:false}).waitFor();
 await page.getByRole('button',{name:'Откатить профиль',exact:true}).click();await page.getByText('Предыдущий профиль отсутствует',{exact:true}).waitFor();
 for(const width of [393,320]){await page.setViewportSize({width,height:860});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),'horizontal overflow')}
 assert.deepEqual(errors,[]);console.log('PASS DNSCrypt catalogue/profile',theme,'393/320: filters, search, hidden selection, native strategy payload, rollback errors');await page.close();
}}finally{await browser.close()}
