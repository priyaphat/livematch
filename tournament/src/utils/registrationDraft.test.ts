import { afterEach, expect, it, vi } from 'vitest';
import {
  clearRegistrationDraft, readRegistrationDraft, readRegistrationDraftImages,
  writeRegistrationDraft,
} from './registrationDraft';
import { insertTournamentTeamName, limitTournamentTeamName } from './registration';

function tabStorage() {
  const data = new Map<string, string>();
  return {
    getItem: (key: string) => data.get(key) ?? null,
    setItem: (key: string, value: string) => data.set(key, value),
    removeItem: (key: string) => data.delete(key),
  };
}

afterEach(() => vi.unstubAllGlobals());

it('restores text after refresh only in the originating tab and tournament', async () => {
  const originalTab = tabStorage();
  vi.stubGlobal('sessionStorage', originalTab);
  writeRegistrationDraft('tournament-a', 'division', { teamName: 'ทีมไทย', firstName: 'ชื่อ' });
  expect(readRegistrationDraft('tournament-a')).toEqual({
    divisionId: 'division', fields: { teamName: 'ทีมไทย', firstName: 'ชื่อ' },
  });
  expect(readRegistrationDraft('tournament-b')).toBeNull();

  vi.stubGlobal('sessionStorage', tabStorage());
  expect(readRegistrationDraft('tournament-a')).toBeNull();
  expect(await readRegistrationDraftImages('tournament-a')).toBeNull();

  vi.stubGlobal('sessionStorage', originalTab);
  await clearRegistrationDraft('tournament-a');
  expect(readRegistrationDraft('tournament-a')).toBeNull();
});

it('caps team names without cutting an emoji surrogate pair', () => {
  const name = 'ก'.repeat(29) + '🏸';
  expect(limitTournamentTeamName(name)).toBe(name);
  expect(limitTournamentTeamName(name + 'ข')).toBe(name);
});

it('rejects an insertion at 30 characters without removing the end of the name', () => {
  const name = 'ก'.repeat(29) + '🏸';
  expect(insertTournamentTeamName(name, 2, 2, 'ข')).toEqual({ value: name, cursor: 2, truncated: true });
});

it('uses only the space freed by selection when pasting into a full team name', () => {
  const result = insertTournamentTeamName('ก'.repeat(28) + 'XY', 28, 29, '🏸\nAB');
  expect(result).toEqual({ value: 'ก'.repeat(28) + '🏸Y', cursor: 30, truncated: true });
  expect(Array.from(result.value)).toHaveLength(30);
});
