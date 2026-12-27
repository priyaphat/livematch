import { describe, expect, it } from 'vitest';
import type { Tournament } from '../types/tournament';
import { reconcileTournamentDraft } from './tournamentDraft';

const base = { id:'event',version:1,name:'Original',venue:'Venue',maxParticipants:20 } as Tournament;
describe('tournament settings draft reconciliation',()=>{
  it('preserves unsaved edits through unrelated server updates',()=>{
    const local={...base,name:'New name'};
    const remote={...base,version:2,maxParticipants:40};
    expect(reconcileTournamentDraft(base,local,remote)).toEqual({draft:{...remote,name:'New name'},conflict:false});
  });
  it('preserves the draft and detects concurrent edits to the same field',()=>{
    const local={...base,name:'New name'};
    const remote={...base,version:2,name:'Other name'};
    expect(reconcileTournamentDraft(base,local,remote)).toEqual({draft:local,conflict:true});
  });
});
