import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushOfflineScoreQueue, getOfflineScoreQueue, getOfflineScoreDeadLetters, pushOfflineScoreAction, type QueuedScoreAction } from './api';

function action(id: string, version: number, directorId = 'director-a'): QueuedScoreAction {
  return { eventId:id, matchId:'match-1', type:'point_A', expectedVersion:version, scoreEpoch:'epoch', directorId,
    createdAt: new Date(2026,0,1,0,0,version).toISOString() };
}
const ok = (version:number) => new Response(JSON.stringify({match:{id:'match-1',version,scoreEpoch:'epoch'}}),{status:200});

beforeEach(() => {
  const storage = new Map<string,string>();
  vi.stubGlobal('localStorage',{
    get length(){return storage.size},
    key:(i:number)=>[...storage.keys()][i]??null,
    getItem:(k:string)=>storage.get(k)??null,
    setItem:(k:string,v:string)=>storage.set(k,v),
    removeItem:(k:string)=>storage.delete(k),
  });
  vi.stubGlobal('document',{cookie:''});
  vi.stubGlobal('navigator',{});
});
afterEach(()=>vi.unstubAllGlobals());

describe('persistent director scoring queue',()=>{
  it('retains an action appended while the first was being sent and serializes the expected versions',async()=>{
    let release: (value:Response)=>void = ()=>{};
    const fetchMock=vi.fn().mockImplementationOnce(()=>new Promise<Response>(resolve=>{release=resolve})).mockResolvedValueOnce(ok(12));
    vi.stubGlobal('fetch',fetchMock);
    pushOfflineScoreAction(action('first',10));
    const sync=flushOfflineScoreQueue('director-a',['match-1']);
    pushOfflineScoreAction(action('second',11));
    const overlapping=flushOfflineScoreQueue('director-a',['match-1']);
    expect(overlapping).toBe(sync);
    release(ok(11));
    expect(await sync).toMatchObject({flushed:2,rejected:0});
    expect(getOfflineScoreQueue()).toEqual([]);
    expect(fetchMock.mock.calls.map(call=>JSON.parse(call[1].body).expectedVersion)).toEqual([10,11]);
  });
  it.each([401,429,503])('keeps both events in order after transient HTTP %s and retries the same IDs',async status=>{
    const mock=vi.fn().mockResolvedValueOnce(new Response(JSON.stringify({error:'temporary'}),{status})).mockResolvedValueOnce(ok(11)).mockResolvedValueOnce(ok(12));
    vi.stubGlobal('fetch',mock);
    pushOfflineScoreAction(action('one',10));
    pushOfflineScoreAction(action('two',11));
    expect(await flushOfflineScoreQueue('director-a',['match-1'])).toMatchObject({flushed:0,transientFailure:true});
    expect(getOfflineScoreQueue().map(item=>item.eventId)).toEqual(['one','two']);
    expect(mock).toHaveBeenCalledTimes(1);
    expect(await flushOfflineScoreQueue('director-a',['match-1'])).toMatchObject({flushed:2});
    expect(mock.mock.calls.map(call=>JSON.parse(call[1].body).eventId)).toEqual(['one','one','two']);
  });
  it('exposes the rejected chain for reconciliation and does not send another director’s queue',async()=>{
    const mock=vi.fn().mockResolvedValueOnce(new Response(JSON.stringify({error:'conflict',match:{id:'match-1',version:12}}),{status:409}));
    vi.stubGlobal('fetch',mock);
    pushOfflineScoreAction(action('one',10));
    pushOfflineScoreAction(action('two',11));
    pushOfflineScoreAction(action('other',10,'director-b'));
    const onMatch=vi.fn();
    expect(await flushOfflineScoreQueue('director-a',['match-1'],onMatch)).toMatchObject({rejected:2});
    expect(mock).toHaveBeenCalledTimes(1);
    expect(getOfflineScoreQueue().map(item=>item.eventId)).toEqual(['other']);
    expect(getOfflineScoreDeadLetters().map(item=>item.eventId)).toEqual(['one','two']);
    expect(onMatch).toHaveBeenCalledWith(expect.objectContaining({version:12}),true);
  });
});
