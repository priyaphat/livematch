import type { MatchRecord } from '../types/tournament';

type MatchDisplaySettings = { publicViewConfig?: { showMatchCode?: boolean } };

export function showTournamentMatchCode(tournament?: MatchDisplaySettings): boolean {
  return tournament?.publicViewConfig?.showMatchCode !== false;
}

export function tournamentMatchLabel(
  match: { matchCode?: string; stage?: string; groupName?: string },
  showCode: boolean,
): string {
  if (showCode && match.matchCode) return match.matchCode;
  if (match.groupName) return `กลุ่ม ${match.groupName}`;
  const rounds: Record<string, string> = {
    group: 'รอบแบ่งกลุ่ม', R64: 'รอบ 64 ทีม', R32: 'รอบ 32 ทีม',
    R16: 'รอบ 16 ทีม', QF: 'รอบ 8 ทีม', SF: 'รอบรองชนะเลิศ',
    F: 'รอบชิงชนะเลิศ', P3: 'ชิงอันดับ 3', GF: 'รอบชิงรวม', GF_RESET: 'รอบชิงรวมตัดสิน',
  };
  return rounds[match.stage || ''] || (match.stage?.startsWith('LB') ? 'สายแพ้' : 'คู่แข่งขัน');
}

export function tournamentTeamLabel(match: MatchRecord, side: 'A' | 'B', showCode: boolean): string {
  const name = match[`team${side}Name`];
  const teamId = match[`team${side}Id`];
  if (showCode || (teamId && !/^(tbd|bye)-/i.test(teamId))) return name;
  if (name?.startsWith('ผู้แพ้ ')) return 'รอผู้แพ้';
  if (name?.startsWith('ผู้ชนะ ')) return 'รอผู้ชนะ';
  return name;
}
