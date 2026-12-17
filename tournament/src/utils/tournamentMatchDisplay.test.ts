import { describe, expect, it } from 'vitest';
import type { MatchRecord } from '../types/tournament';
import { showTournamentMatchCode, tournamentMatchLabel, tournamentTeamLabel } from './tournamentMatchDisplay';

describe('tournament match display', () => {
  it('preserves legacy defaults and uses round labels when codes are hidden', () => {
    const match = { matchCode: 'WB-SF-01', stage: 'SF' };
    expect(showTournamentMatchCode({})).toBe(true);
    expect(showTournamentMatchCode({ publicViewConfig: { showMatchCode: false } })).toBe(false);
    expect(tournamentMatchLabel(match, true)).toBe('WB-SF-01');
    expect(tournamentMatchLabel(match, false)).toBe('รอบรองชนะเลิศ');
  });

  it('hides codes in unresolved bracket slots and preserves resolved names', () => {
    const match = { teamAId: '', teamAName: 'ผู้ชนะ WB-QF-01', teamBId: 'entry', teamBName: 'ผู้ชนะ ทีมสอง' } as MatchRecord;
    expect(tournamentTeamLabel(match, 'A', false)).toBe('รอผู้ชนะ');
    expect(tournamentTeamLabel(match, 'A', true)).toBe('ผู้ชนะ WB-QF-01');
    expect(tournamentTeamLabel(match, 'B', false)).toBe('ผู้ชนะ ทีมสอง');
  });
});
