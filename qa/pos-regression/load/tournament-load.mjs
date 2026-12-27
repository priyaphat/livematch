import { writeFileSync } from 'node:fs';
import { performance } from 'node:perf_hooks';

const base = process.env.TOURNAMENT_QA_URL || 'http://127.0.0.1:8182';
if (!['127.0.0.1', 'localhost'].includes(new URL(base).hostname)) throw Error('QA must use localhost');
const mode = process.env.BENCH_PHASE || 'before';
const tournamentId = process.env.TOURNAMENT_QA_ID || 'qa-tournament-perf';
const publicQuery = 'token='+encodeURIComponent(process.env.TOURNAMENT_QA_TOKEN || 'qa-perf-public');
const samples = [];
const pause = ms => new Promise(resolve => setTimeout(resolve, ms));
async function login(route, data) {
  const res = await fetch(base + route, { method:'POST', headers:{'content-type':'application/json'}, body: JSON.stringify(data) });
  if (!res.ok) throw Error(route+' '+res.status);
  await res.arrayBuffer();
  return res.headers.getSetCookie().map(v=>v.split(';')[0]).join('; ');
}
const ownerCookie = await login('/api/auth/login', {email:'qa.owner.a@example.invalid',password:'QaPass123!',remember:true});
const directorCookie = await login('/api/auth/tournament/director/login', {code:'987654321012'});
async function measure(name, url, cookie='') {
  const started=performance.now();
  let status, bytes=0;
  try {
    const res=await fetch(base+url,{headers:{cookie},signal:AbortSignal.timeout(25000)});
    status=res.status; bytes=(await res.arrayBuffer()).byteLength;
  } catch (error) {status=error.name}
  samples.push({name,status,bytes,ms:Math.round((performance.now()-started)*10)/10});
}
const workspace = view => '/api/tournament/workspace?tournamentId='+tournamentId+'&view='+view+(mode==='after'?'&compact=true':'');
const views=['home','tournament','member','approval','assessment','report','setting'];
const registration='/api/tournament/registrations?kind=players&view=summary&pageSize=20&withAssessment=true&tournamentId='+tournamentId;
const livePath = '/api/public-tournament/bootstrap?'+(mode==='after'?'view=summary&':'')+publicQuery;
const formPath = mode==='before' ? '/api/public-tournament/state?' : '/api/public-tournament/state?view=form&';
for(const view of views) for(let n=0;n<4;n++) await measure('single-'+view,workspace(view),ownerCookie);
for(let n=0;n<4;n++){await measure('single-approval-list',registration,ownerCookie);await measure('single-public-form',formPath+publicQuery);await measure('single-public-live',livePath);}
for(let round=0;round<Number(process.env.BENCH_ROUNDS || 3);round++){
  const workers=Array.from({length:100},(_,i)=> {
    if(i<75) return measure('100-public-score',livePath);
    if(i<90) return measure('100-public-form',formPath+publicQuery);
    if(i<95) return measure('100-director','/api/auth/tournament/director/bootstrap',directorCookie);
    return measure('100-admin',round===1?registration:workspace(views[(i+round)%views.length]),ownerCookie);
  });
  await Promise.all(workers); await pause(350);
}
const groups=Object.groupBy(samples,s=>s.name);
const summary=Object.entries(groups).map(([name, items])=>{
 const times=items.map(x=>x.ms).sort((a,b)=>a-b);
 const quantile=p=>times[Math.ceil(times.length*p)-1];
 return {name,n:items.length,p50:quantile(.5),p95:quantile(.95),bytes:Math.round(items.reduce((a,x)=>a+x.bytes,0)/items.length),errors:items.filter(x=>x.status!==200).length};
});
console.table(summary);
if(process.env.RESULT_FILE)writeFileSync(process.env.RESULT_FILE,JSON.stringify({mode,summary,samples},null,2));

if(summary.some(row=>row.errors>0))process.exitCode=1;
