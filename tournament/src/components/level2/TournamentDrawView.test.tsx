import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import { INITIAL_MATCHES, INITIAL_TOURNAMENTS } from '../../data/mockData';
import type { MatchRecord, Tournament } from '../../types/tournament';
import { TournamentDrawView } from './TournamentDrawView';

const { context } = vi.hoisted(() => ({ context: vi.fn() }));
vi.mock('../../context/AppContext', () => ({ useApp: context }));

const tournament: Tournament = {
  ...INITIAL_TOURNAMENTS[0],
  drawSystem: 'group_then_knockout',
  divisions: [
    { ...INITIAL_TOURNAMENTS[0].divisions[0], id: 'bg', nameTh: 'BG', enabled: true, formats: ['doubles'] },
    { ...INITIAL_TOURNAMENTS[0].divisions[0], id: 'bg-plus', nameTh: 'BG+', enabled: true, formats: ['doubles'] },
  ],
};

function renderKnockoutStep(matches: MatchRecord[]) {
  context.mockReturnValue({
    state: { matches, players: [], umpires: [], drawRevisions: [] },
    venueMatchIds: [],
    hasPermission: () => true,
  });
  const html = renderToStaticMarkup(<TournamentDrawView tournament={tournament} />);
  const label = html.indexOf('>สาย Knockout</div>');
  expect(label).toBeGreaterThan(-1);
  return html.slice(html.lastIndexOf('<button', label), html.indexOf('</button>', label));
}

describe('Knockout timeline step', () => {
  const knockoutMatch: MatchRecord = {
    ...INITIAL_MATCHES[0],
    tournamentId: tournament.id,
    divisionId: 'bg',
    format: 'doubles',
    stage: 'SF',
    status: 'scheduled',
  };

  it('opens the published BG bracket with no group-stage matches', () => {
    const step = renderKnockoutStep([knockoutMatch]);
    expect(step).not.toContain('disabled=""');
    expect(step).toContain('1 คู่');
  });

  it('keeps the step locked when only another division has Knockout matches', () => {
    const step = renderKnockoutStep([
      { ...knockoutMatch, divisionId: 'bg-plus' },
      { ...knockoutMatch, stage: 'group', status: 'scheduled' },
    ]);
    expect(step).toContain('disabled=""');
    expect(step).toContain('รอรอบวนแข่ง (0/1)');
  });
});
