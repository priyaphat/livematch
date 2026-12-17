import { describe, expect, it } from 'vitest';
import { getAssessmentResults, type AssessmentFormat } from './assessmentResults';

const levels = [{ id: 'N' }, { id: 'N+' }, { id: 'S' }];

function player(entryId: string, slot: number, average = '', withdrawn = false, format: AssessmentFormat = 'doubles') {
  return { entryId, slot, average, withdrawn, format, divisionId: 'bg', team: 'ทีมชื่อซ้ำ', name: entryId + slot, nickname: '' };
}

describe('assessment division limits', () => {
  const limits = { bg: { singles: 2, doubles: 3 } };
  it.each([
    ['N', 'N', 2, 'pass'],
    ['N', 'N+', 3, 'pass'],
    ['S', 'N', 4, 'above'],
    ['', 'N+', undefined, 'pending'],
    ['unknown', 'N+', undefined, 'pending'],
  ])('adds %s and %s to %s and reports %s', (first, second, total, status) => {
    const result = getAssessmentResults([player('pair', 2, second), player('pair', 1, first)], levels, {}, limits);
    expect(result).toHaveLength(1);
    expect(result[0].players.map(({ player }) => player.slot)).toEqual([1, 2]);
    expect(result[0]).toMatchObject({ total, status, limit: 3 });
  });

  it('keeps teams with the same name separate and requires both eligible slots for doubles', () => {
    const rows = [
      player('pair-a', 1, 'N'), player('pair-b', 1, 'S'),
      player('single', 1, 'S', false, 'singles'), player('hidden-partner', 2, 'N'), player('hidden-primary', 1, 'N'),
      player('withdrawn', 1, 'N'), player('withdrawn', 2, 'S', true),
      player('pair-b', 2, 'S'), player('pair-a', 2, 'N+'),
    ];
    expect(getAssessmentResults(rows, levels, {}, limits).map(({ first, total, limit, status }) => [first.entryId, total, limit, status]))
      .toEqual([['pair-a', 3, 3, 'pass'], ['pair-b', 6, 3, 'above'], ['single', 3, 2, 'above']]);
  });

  it('uses customized points and handles a missing limit independently from a missing evaluation', () => {
    const rows = [player('solo', 1, 'N+', false, 'singles')];
    expect(getAssessmentResults(rows, levels, { 'N+': 5, S: 7 })[0]).toMatchObject({ total: 5, status: 'no_limit' });
    expect(getAssessmentResults(rows, levels, { 'N+': 5, S: 7 }, { bg: { singles: 5, doubles: 9 } })[0])
      .toMatchObject({ total: 5, limit: 5, status: 'pass' });
  });

  it('rounds each multi-division player before adding their points and comparing with the limit', () => {
    const rows = [
      { ...player('pair', 1, 'N+'), multipleDivisions: true },
      { ...player('pair', 2, 'N+'), multipleDivisions: true },
    ];
    const result = getAssessmentResults(rows, levels, {}, { bg: { doubles: 3 } })[0];
    expect(result.players.map(({ points }) => points)).toEqual([2, 2]);
    expect(result).toMatchObject({ total: 4, status: 'above' });
    rows[1].multipleDivisions = false;
    expect(getAssessmentResults(rows, levels, {}, { bg: { doubles: 3 } }, 0.5)[0]).toMatchObject({ total: 3, status: 'pass' });
  });

  it('keeps exact whole scores when applying a custom multiplier and still waits for missing scores', () => {
    const rows = [{ ...player('solo', 1, 'N+', false, 'singles'), multipleDivisions: true }];
    expect(getAssessmentResults(rows, levels, { 'N+': 50, S: 60 }, {}, 0.14)[0]).toMatchObject({ total: 7 });
    rows[0].average = '';
    expect(getAssessmentResults(rows, levels)[0]).toMatchObject({ status: 'pending', total: undefined });
  });
});
