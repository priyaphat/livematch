import { chromium, request } from 'playwright';
import { writeFileSync } from 'node:fs';
import { performance } from 'node:perf_hooks';
const base=process.env.TOURNAMENT_PREVIEW_URL||'http://localhost:5281';
const phase=process.env.BENCH_PHASE||'before';
const api=await request.newContext({baseURL:'http://localhost:5273'});
const login=await api.post('/api/auth/login',{data:{email:'qa.owner.a@example.invalid',password:'QaPass123!',remember:true}});
if(!login.ok()) throw Error('QA login HTTP '+login.status());
const browser=await chromium.launch({headless:true});
const context=await browser.newContext({storageState:await api.storageState(),viewport:{width:1440,height:900},serviceWorkers:'block'});
const page=await context.newPage();
page.setDefaultTimeout(5000);
const result=[], errors=[], requests=[];
const active=new Set();
page.on('pageerror',error=>errors.push({url:page.url(),message:error.message}));
const measured=r=>r.url().includes('/api/')&&!new URL(r.url()).pathname.endsWith('/events');
page.on('request',r=>{if(measured(r)){active.add(r);requests.push(r)}});
page.on('requestfinished',r=>active.delete(r));
page.on('requestfailed',r=>active.delete(r));
page.on('response',r=>{if(r.url().includes('/api/')&&r.status()>=500)errors.push({url:r.url(),message:String(r.status())})});
async function idle(){
 await page.waitForTimeout(350);
 const until=Date.now()+12000;
 while(active.size&&Date.now()<until)await page.waitForTimeout(60);
}
async function check(name, action){
 const started=performance.now(), count=requests.length, errorCount=errors.length;
 try{
  await action();await idle();
  result.push({name,ms:Math.round(performance.now()-started),requests:requests.length-count,error:errors.slice(errorCount)});
 }catch(e){result.push({name,error:[{message:e.message.split('\n')[0]}]});}
 console.log(name,result.at(-1).ms??'error',result.at(-1).error.length);
}
const sidebar=page.locator('aside nav');
async function menu(label){await sidebar.getByRole('button',{name:new RegExp('^'+label)}).click();}
async function tab(label){await page.locator('main').getByRole('button',{name:new RegExp(label)}).first().click({timeout:5000});}
try{
 await check('home',async()=>{await page.goto(base+'/?tournament=qa-tournament-perf&view=home');await sidebar.getByRole('button',{name:/หน้าหลัก/}).waitFor()});
 await check('draw',()=>menu('สายแข่งขัน'));
 for(const label of ['รายชื่อ & No.','สร้าง / สุ่มสาย','แมตช์วนแข่ง','ตารางคะแนน','สาย Knockout','กรรมการ Knockout','แชร์ & พิมพ์']) await check('draw: '+label,()=>tab(label));
 await check('member',()=>menu('สมาชิก'));
 for(const label of ['นักกีฬา / ทีม','กรรมการ / Director']) await check('member: '+label,()=>tab(label));
 await check('approval',()=>menu('อนุมัติ &'));
 for(const label of ['อนุมัติ Player','อนุมัติ Director','ตรวจชำระเงิน']) await check('approval: '+label,()=>tab(label));
 await check('assessment',()=>menu('ประเมินมือ'));
 for(const label of ['ประเมินรายคน','ผลคะแนนทีม']) await check('assessment: '+label,()=>page.getByRole('tab',{name:label}).click());
 await check('report',()=>menu('รายงาน'));
 for(let n=1;n<=5;n++) await check('report: '+n,()=>page.getByRole('tab',{name:new RegExp('^'+n+'\\.')}).click());
 await check('setting',()=>menu('ตั้งค่า'));
 for(let n=1;n<=10;n++) await check('setting: '+n,async()=>{const button=page.getByRole('navigation',{name:'หมวดการตั้งค่ารายการ'}).getByRole('button').nth(n-1);await button.click();await page.waitForFunction(n=>new URLSearchParams(location.search).get('settingSection')===String(n),n);});
 for(const label of ['detail','center','live','bracket','venue','players','rules']) await check('public: '+label,()=>page.goto(base+'/?mode=public&tournament=qa-perf-public&tab='+label));
 for(const mode of ['public_register','public_director','public_status','assessment','umpire']) await check('portal: '+mode,()=>page.goto(base+'/?mode='+mode+'&tournament=qa-perf-public'));
}finally{
 console.table(result.map(r=>({name:r.name,ms:r.ms,requests:r.requests,issues:r.error.length})));
 console.log('Issues',result.filter(r=>r.error.length).map(r=>({name:r.name,error:r.error})));
 if(process.env.RESULT_FILE)writeFileSync(process.env.RESULT_FILE,JSON.stringify({phase,result,errors},null,2));
 await browser.close();await api.dispose();
 if(result.some(r=>r.error.length)||errors.length)process.exitCode=1;
}
