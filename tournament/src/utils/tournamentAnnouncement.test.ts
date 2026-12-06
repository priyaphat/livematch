import { describe, expect, it } from 'vitest';
import type { MatchRecord } from '../types/tournament';
import { buildTournamentAnnouncementText } from './tournamentAnnouncement';

const match = {
  matchCode: 'MD-G1-01',
  teamAName: 'ทีมเหนือ',
  teamBName: 'ทีมใต้',
  teamAPlayers: ['สมชาย ใจดี', 'อนันต์ แสงทอง'],
  teamBPlayers: ['วีระ ชนะดี', 'กิตติ พรชัย'],
} as MatchRecord;

describe('buildTournamentAnnouncementText', () => {
  it('announces every athlete and the assigned court', () => {
    const text = buildTournamentAnnouncementText(match, 'สนาม 3');
    for (const name of [...match.teamAPlayers, ...match.teamBPlayers]) expect(text).toContain(name);
    expect(text).toContain('MD-G1-01');
    expect(text).toContain('สนาม 3');
  });

  it('uses the call point when a court is not assigned', () => {
    expect(buildTournamentAnnouncementText(match, 'รอจัดสนาม')).toContain('จุดเรียกตัวนักกีฬา');
  });
});
