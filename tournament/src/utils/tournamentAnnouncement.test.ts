import { afterEach, expect, it, vi } from 'vitest';
import { apiFetchBlob } from '../services/api';
import { playTournamentAnnouncement } from './tournamentAnnouncement';

vi.mock('../services/api', () => ({ apiFetchBlob: vi.fn() }));

afterEach(() => {
  vi.unstubAllGlobals();
});

it('requests the server announcement for the match without supplying spoken text', async () => {
  class TestAudio extends EventTarget {
    play() {
      queueMicrotask(() => this.dispatchEvent(new Event('ended')));
      return Promise.resolve();
    }
  }
  vi.stubGlobal('window', {});
  vi.stubGlobal('Audio', TestAudio);
  vi.mocked(apiFetchBlob).mockResolvedValueOnce(new Blob([], { type: 'audio/mpeg' }));

  await expect(playTournamentAnnouncement('match-1')).resolves.toBe('google');
  expect(apiFetchBlob).toHaveBeenCalledWith('/api/announcement-audio', {
    method: 'POST',
    body: JSON.stringify({ matchId: 'match-1' }),
  });
});
