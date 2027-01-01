import {chromium} from 'playwright-core';
import chrome from '@sparticuz/chromium';
import fs from 'node:fs';
import {execFileSync} from 'node:child_process';
// Run from the project root with ZAPRET_UI_WORK set to a prepared, private test directory.
// The bridge invokes a host build. It has no Android privileges or device transport.
const d=process.env.ZAPRET_UI_WORK, p=process.cwd()+'/platform', assets=p+'/app/src/main/assets/';
if(!d)throw Error('Set ZAPRET_UI_WORK to the test directory');
const temp=fs.mkdtempSync(d+'/profile-');
const meta=JSON.parse(fs.readFileSync(p+'/packages/zapret/manifest.json'));
const browser=await chromium.launch({executablePath:await chrome.executablePath(),args:chrome.args,headless:true});
const page=await browser.newPage({viewport:{width:393,height:860},isMobile:true,hasTouch:true,locale:'ru-RU'});
page.setDefaultTimeout(8000);
const faults=[];
page.on('pageerror',e=>{console.log('error',e.stack);faults.push(e.message)});
page.on('console',m=>{if(m.type()==='error')console.log(m.text())});
let original=process.argv.includes('original');
if(original){
 const signed=fs.readFileSync(d+'/payload/resources/page.js','utf8');
 const installer=fs.readFileSync(process.env.STRESSOZZ+'/ZapretManager_LuCI.sh','utf8');
 const source=installer.split("cat > '/www/luci-static/resources/view/zapret-manager/strategy.js' << 'ZM_INSTALLER_EOF'\n")[1].split('\nZM_INSTALLER_EOF')[0];
 fs.writeFileSync(d+'/reference.js',signed.split('    const page=(function(){')[0]+
 '    const page=(function(){\n'+source+'\n    })();\n    return page.render(await page.load());\n}\n');
}
await page.route('**/*',r=>{
 const name=new URL(r.request().url()).pathname.slice(1);
 if(name.startsWith('page/'))return r.fulfill({contentType:'application/javascript',path:d+(original?'/reference.js':'/payload/resources/page.js')});
 if(!/^[a-z]+\.(js|css|html)$/.test(name))return r.abort();
 return r.fulfill({path:assets+name});
});
await page.exposeFunction('backend',q=>{
 if(q.Op==='snapshot')return {result:{sdk:37,abi:'arm64-v8a',api:1,memory:'MemTotal: 1048576\nMemAvailable: 524288',status:{zapret:'stopped'},errors:{},desired:{},conflicts:{},config:{Settings:{zapret:{Hour:-1,Auto:false}}},packages:{zapret:{Hash:'a'.repeat(64),Meta:meta}}}};
 if(q.Op==='rpc'){
 const result=execFileSync(d+'/host',['rpc',q.Method],{cwd:d+'/payload',input:JSON.stringify({args:q.Args}),env:{...process.env,ZM_DATA:temp}}).toString();
 if(result.includes('"error"'))console.log(q.Method,result.substring(0,200));
 return {result};
 }
 return {error:'Android only'};
});
await page.addInitScript(dark=>{
 window.ManagerRpc={call:(n,s)=>window.backend(JSON.parse(s)).then(r=>window.reply(n,r))};
 if(dark)localStorage.setItem('zmw.theme','dark');
},process.argv.includes('dark'));
try{
 await page.goto('https://manager.android.local/index.html#/pkg_zapret_0');
 await page.waitForTimeout(500);
 console.log((await page.locator('body').innerText()).slice(-400));
 const shot=async n=>{
 await page.waitForTimeout(180);
 const info=await page.evaluate(()=>[document.documentElement.scrollWidth,innerWidth,document.querySelectorAll('.zm-tile').length,document.querySelector('#zmw-view')?.scrollWidth]);
 console.log(n,info);if(info[0]>info[1]||info[3]>info[1])throw Error('Horizontal overflow');
 await page.screenshot({path:d+'/'+(original?'original-':process.argv.includes('dark')?'dark-':'')+n+'.png'});
 };
 const tabs=['Стратегии','Тест стратегий','YouTube','Игры','Discord','Редактор списков','Исключение приложений','Профили и диагностика'];
 for(const [i,t] of tabs.entries()){
 if(original&&i>5)break;
 const button=page.getByRole('button',{name:t,exact:true}).first();
 await button.evaluate(el=>el.scrollIntoView({block:'center'}));await button.click();await page.evaluate(()=>scrollTo(0,0));await shot('tab'+i);
 await page.evaluate(()=>{const b=document.querySelector('.zm-zc').parentElement.parentElement.children;const el=Array.from(b).find((v,i)=>i>3&&v.style.display!=='none'&&v.clientHeight>120);if(el){el.scrollIntoView();window.scrollBy(0,-65)}});
 await shot('panel'+i);
 if(i===5){await page.locator('.zm-list-title').first().click();await shot('editor')}
 }
 if(!original){
 await page.evaluate(()=>scrollTo(0,0));await page.getByRole('button',{name:'Стратегии',exact:true}).click();
 await page.locator('.zm-tile').getByText('v8',{exact:true}).first().click({timeout:300}).catch(()=>page.getByText('v8',{exact:true}).first().click());
 await page.locator('.zm-dlg-wrap').getByRole('button',{name:'Продолжить'}).click();
 await page.waitForTimeout(500);await shot('v8');
 await page.getByRole('button',{name:'Удалить',exact:true}).first().click();
 await shot('dialog');
 await page.locator('.zm-dlg-wrap').getByRole('button',{name:'Отмена'}).click();
 const click=async title=>{const node=page.getByText(title,{exact:true}).filter({visible:true}).first();await node.evaluate(el=>el.scrollIntoView({block:'center'}));await node.click({timeout:8000});await page.waitForTimeout(300)};
 const state=()=>JSON.parse(fs.readFileSync(temp+'/config.json','utf8'));
 const verify=(key,v)=>{if(state().Profiles.wifi[key]!==v)throw Error(key+' != '+v)};
 verify('main','v8');await click('v3');verify('main','v3');
 await click('Открыть редактор стратегии');await shot('strategy-editor');
 await click('YouTube');await click('Yv08');verify('youtube','Yv08');
 await click('Игры');await click('Gv2');verify('game','Gv2');
 await click('Discord');await click('Dv2');verify('discord_id','Dv2');
 await click('Стратегии');await click('general (ALT)');verify('main','general (ALT)');
 await click('Без основного блока');verify('main','');verify('discord_id','Dv2');
 await click('Профили и диагностика');await click('Мобильная сеть');
 if(state().Profile!=='mobile')throw Error('profile switch');
 await click('Wi-Fi');
 await click('Редактор списков');
 await page.locator('.zm-list-title').nth(1).click();
 await page.waitForTimeout(300);
 const user=page.locator('textarea.zm-list-editor').nth(1);
 await user.fill('example.org');await page.waitForTimeout(500);await shot('list-save');
 await page.getByRole('button',{name:'Сохранить и применить',exact:true}).filter({visible:true}).first().click();
 await page.waitForTimeout(500);verify('user','example.org\n');
 console.log('Persisted UI selections OK');
 }
}catch(e){console.log(e.stack);process.exitCode=1;await page.screenshot({path:d+'/fault.png'})}
finally{await browser.close()}
if(faults.length)process.exitCode=1;
