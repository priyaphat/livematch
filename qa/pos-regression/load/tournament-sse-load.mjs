import { performance } from 'node:perf_hooks';
const base=process.env.TOURNAMENT_QA_URL||'http://127.0.0.1:8182';
if(!['127.0.0.1','localhost'].includes(new URL(base).hostname)) throw Error('QA localhost required');
const matchId='qa-score-match', tournament='qa-tournament-score', token='qa-score-public', epoch='qa-epoch';
function cookieHeader(res){return res.headers.getSetCookie().map(x=>x.split(';')[0]).join('; ');}
async function login(path,data){
 const res=await fetch(base+path,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(data)});
 if(!res.ok)throw Error(path+' '+res.status);
 return cookieHeader(res);
}
const owner=await login('/api/auth/login',{email:'qa.owner.a@example.invalid',password:'QaPass123!',remember:true});
const director=await login('/api/auth/tournament/director/login',{code:'987654321013'});
const authHeaders={cookie:director,'content-type':'application/json','x-csrf-token':decodeURIComponent(director.match(/(?:^|;\s*)livematch_csrf=([^;]+)/)?.[1]||'')};
const connections=[];
function connect(path,cookie){
 const controller=new AbortController();
 let resolveReady, rejectReady;
 const ready=new Promise((resolve,reject)=>{resolveReady=resolve;rejectReady=reject});
 const entry={controller,ready,received:[]};connections.push(entry);
 void (async()=>{
  const res=await fetch(base+path,{headers:{cookie},signal:controller.signal});
  if(!res.ok)throw Error('SSE '+res.status);
  const reader=res.body.getReader();const decoder=new TextDecoder();let buffer='';
  for(;;){
   const {done,value}=await reader.read();if(done)break;
   buffer+=decoder.decode(value,{stream:true});
   let end;
   while((end=buffer.indexOf('\n\n'))>=0){
    const raw=buffer.slice(0,end);buffer=buffer.slice(end+2);
    const type=raw.match(/^event: (.+)$/m)?.[1];
    if(type==='connected')resolveReady();
    if(type==='match_update'){
     const data=JSON.parse(raw.match(/^data: (.+)$/m)?.[1]||'{}');
     if(data.match?.id===matchId)entry.received.push({at:performance.now(),sets:data.match.sets});
    }
   }
  }
 })().catch(err=>{if(!controller.signal.aborted)rejectReady(err)});
 return entry;
}
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
const maxWait=async predicate=>{const deadline=Date.now()+10000;while(!predicate()){if(Date.now()>deadline)throw Error('Timed out waiting for score propagation');await delay(15);}};
try{
 for(let i=0;i<75;i++)connect('/api/public-tournament/events?view=summary&token='+token,'');
 for(let i=0;i<5;i++)connect('/api/tournament/events?tournamentId='+tournament+'&view=workspace',owner);
 for(let i=0;i<5;i++)connect('/api/auth/tournament/director/events',director);
 await Promise.race([Promise.all(connections.map(c=>c.ready)),delay(15000).then(()=>{throw Error('SSE connect timeout')})]);
 const forms=Array.from({length:15},()=>fetch(base+'/api/public-tournament/state?view=form&token='+token).then(async res=>{await res.arrayBuffer();return res.status}));
 const bootstrap=await fetch(base+'/api/auth/tournament/director/bootstrap',{headers:{cookie:director}}).then(r=>r.json());
 const initial=bootstrap.matches.find(m=>m.id===matchId);
 if(!initial)throw Error('missing QA match');
 async function score(type,eventId,version){
  const before=performance.now();
  const res=await fetch(base+'/api/auth/tournament/director/matches/'+matchId+'/event',{method:'POST',headers:authHeaders,body:JSON.stringify({eventId,type,expectedVersion:version,scoreEpoch:epoch,payload:{}})});
  const body=await res.json();if(!res.ok)throw Error(JSON.stringify(body));
  return {match:body.match,replayed:body.replayed,ms:performance.now()-before,before};
 }
 const a=await score('point_A','qa-sse-'+crypto.randomUUID(),initial.version);
 await maxWait(()=>connections.every(c=>c.received.length>=1));
 const eventB='qa-sse-'+crypto.randomUUID();
 const b=await score('point_B',eventB,a.match.version);
 await maxWait(()=>connections.every(c=>c.received.length>=2));
 const replay=await score('point_B',eventB,a.match.version);
 const expectedA=initial.sets[0].scoreA+1, expectedB=initial.sets[0].scoreB+1;
 if(b.match.sets[0].scoreA!==expectedA||b.match.sets[0].scoreB!==expectedB||replay.match.sets[0].scoreB!==expectedB||!replay.replayed)throw Error('wrong score/replay');
 const statuses=await Promise.all(forms);if(statuses.some(s=>s!==200))throw Error('form failures '+statuses);
 const latency=connections.flatMap(c=>[c.received[0].at-a.before,c.received[1].at-b.before]).sort((a,b)=>a-b);
 console.log(JSON.stringify({clients:100,streamClients:connections.length,formClients:15,eventsReceived:latency.length,p95:Math.round(latency[Math.ceil(latency.length*.95)-1]),max:Math.round(latency.at(-1)),scoreA:expectedA,scoreB:expectedB,scorePostMs:[Math.round(a.ms),Math.round(b.ms)],duplicateSuppressed:true},null,2));
}finally{connections.forEach(c=>c.controller.abort());}
