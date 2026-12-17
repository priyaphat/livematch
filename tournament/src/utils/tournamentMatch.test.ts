import { describe, expect, it } from 'vitest';
import { MatchRecord } from '../types/tournament';
import { hasResolvedMatchParticipants } from './tournamentMatch';

const match = (patch: Partial<MatchRecord> = {}) => ({
  teamAId: 'a', teamAName: 'ทีม A', teamBId: 'b', teamBName: 'ทีม B',
  ...patch,
} as MatchRecord);

describe('hasResolvedMatchParticipants', () => {
  it('accepts a match with both real participants', () => {
    expect(hasResolvedMatchParticipants(match())).toBe(true);
  });

  it('rejects future bracket placeholders and byes', () => {
    expect(hasResolvedMatchParticipants(match({ teamBId: '', teamBName: 'รอผู้ชนะรอบก่อนหน้า' }))).toBe(false);
    expect(hasResolvedMatchParticipants(match({ isBye: true }))).toBe(false);
    expect(hasResolvedMatchParticipants(match({ participantsResolved: false }))).toBe(false);
  });
});
