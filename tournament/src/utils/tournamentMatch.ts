import { MatchRecord } from '../types/tournament';

export function hasResolvedMatchParticipants(match: MatchRecord): boolean {
  if (match.participantsResolved === false || match.isBye) return false;
  const values = [match.teamAId, match.teamBId, match.teamAName, match.teamBName];
  if (values.some((value) => !String(value || '').trim())) return false;
  return ![match.teamAId, match.teamBId].some((id) => /^(tbd|bye)-/i.test(id)) &&
    ![match.teamAName, match.teamBName].some((name) => /รอผู้ชนะ|รอผล|^bye$/i.test(name));
}
