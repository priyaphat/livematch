export type AssessmentFormat = 'singles' | 'doubles';
export type AssessmentLimits = Record<string, Partial<Record<AssessmentFormat, number>>>;
export type AssessmentDivision = { id: string; name: string; formats: AssessmentFormat[] };
export const assessmentFormatLabel = { singles: 'เดี่ยว', doubles: 'คู่' };
export const defaultMultiDivisionMultiplier = 0.6;

export type AssessmentPlayer = {
  entryId: string;
  slot: number;
  format?: AssessmentFormat;
  divisionId?: string;
  withdrawn?: boolean;
  multipleDivisions?: boolean;
  average: string;
};

export type AssessmentRosterPlayer = AssessmentPlayer & {
  name: string; nickname: string; team: string; divisionName?: string;
};

export function getAssessmentResults<Player extends AssessmentPlayer>(
  rows: readonly Player[], levels: readonly { id: string }[],
  levelPoints: Record<string, number> = {}, limits: AssessmentLimits = {},
  multiDivisionMultiplier = defaultMultiDivisionMultiplier,
) {
  const pointsByLevel = new Map(levels.map((level, index) => [level.id, levelPoints[level.id] ?? index + 1]));
  const percent = Math.round(multiDivisionMultiplier * 100);
  const entries = new Map<string, [Player?, Player?]>();
  for (const row of rows) {
    if (row.withdrawn || (row.slot !== 1 && row.slot !== 2)) continue;
    const pair = entries.get(row.entryId) ?? [];
    pair[row.slot - 1] = row;
    entries.set(row.entryId, pair);
  }

  return [...entries.values()].flatMap(([first, second]) => {
    if (!first) return [];
    const format = first.format ?? 'doubles';
    const members = format === 'singles' ? [first] : second ? [first, second] : [];
    if (!members.length) return [];
    const players = members.map(player => {
      const originalPoints = pointsByLevel.get(player.average);
      // Work in whole percentages so a value such as 50 × 0.14 is exactly 7.
      const points = originalPoints === undefined || !player.multipleDivisions
        ? originalPoints
        : Math.floor(originalPoints / 100) * percent + Math.ceil((originalPoints % 100) * percent / 100);
      return { player, points, originalPoints };
    });
    const total = players.every(player => player.points !== undefined)
      ? players.reduce((sum, player) => sum + (player.points ?? 0), 0)
      : undefined;
    const limit = first.divisionId ? limits[first.divisionId]?.[format] : undefined;
    const status = total === undefined ? 'pending' : limit === undefined ? 'no_limit' : total <= limit ? 'pass' : 'above';
    return [{ first, players, format, total, limit, status }];
  });
}
