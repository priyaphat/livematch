import { chromium, request } from 'playwright';
const api=await request.newContext({baseURL:'http://localhost:5273'});
const response=await api.post('/api/auth/tournament/director/login',{data:{code:'987654321013'}});
if(!response.ok())throw Error('QA director login '+response.status());
const browser=await chromium.launch();
const context=await browser.newContext({storageState:await api.storageState(),viewport:{width:390,height:844},serviceWorkers:'block'});
const page=await context.newPage();
page.setDefaultTimeout(12000);
const errors=[];
page.on('pageerror',e=>errors.push(e.message));
page.on('response',async r=>{if(r.url().endsWith('/event')&&!r.ok())errors.push('Score HTTP '+r.status()+': '+await r.text());});
const getMatch=async()=>{
 const res=await api.get('/api/auth/tournament/director/bootstrap');
 if(!res.ok())throw Error('bootstrap '+res.status());
 return (await res.json()).matches.find(m=>m.id==='qa-score-match');
};
try{
 const initial=await getMatch();
 await page.goto('http://localhost:5281/?mode=umpire');
 await page.getByRole('button',{name:'กำลังแข่ง',exact:true}).click();
 await page.getByRole('button',{name:'เปิดหน้าบันทึกคะแนน',exact:true}).click();
 const toggle=page.getByTitle('สลับโหมด Online / ทดสอบ Offline');
 await toggle.click();
 await page.getByRole('button',{name:'ใช้โหมด Offline',exact:true}).click();
 const point=page.getByRole('button',{name:'+1 แต้ม · A',exact:true});
 await point.click();await page.waitForTimeout(270);await point.click();
 const stored=await page.evaluate(()=>Object.keys(localStorage).filter(k=>k.startsWith('lm_tournament_offline_score_queue:')).map(k=>JSON.parse(localStorage.getItem(k))).sort((a,b)=>a.expectedVersion-b.expectedVersion));
 if(stored.length!==2||stored[0].expectedVersion!==initial.version||stored[1].expectedVersion!==initial.version+1) throw Error('queued versions '+JSON.stringify(stored.map(i=>i.expectedVersion)));
 await toggle.click();await page.getByRole('button',{name:'เปิด Online',exact:true}).click();
 await page.waitForFunction(()=>!Object.keys(localStorage).some(k=>k.startsWith('lm_tournament_offline_score_queue:')),{},{timeout:15000});
 const rejected=await page.evaluate(()=>JSON.parse(localStorage.getItem('lm_tournament_offline_score_dead_letter')||'[]'));
 if(rejected.length)throw Error('Rejected score events: '+JSON.stringify(rejected));
 const final=await getMatch();
 if(final.sets[0].scoreA!==initial.sets[0].scoreA+2||final.version!==initial.version+2||errors.length)throw Error('offline score reconciliation failed '+JSON.stringify({initial:initial.version,final:final.version,errors}));
 console.log(JSON.stringify({offlineEvents:stored.length,versions:stored.map(i=>i.expectedVersion),scoreBefore:initial.sets[0].scoreA,scoreAfter:final.sets[0].scoreA,serverVersion:final.version,errors},null,2));
}finally{await browser.close();await api.dispose();}
