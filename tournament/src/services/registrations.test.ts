import { afterEach, describe, expect, it, vi } from 'vitest';
import type { PlayerRecord } from '../types/tournament';
import { loadRegistrationDetail, registrationPage, normalizeRegistrationRow } from './registrations';

afterEach(() => vi.unstubAllGlobals());

describe('registration requests', () => {
  it('requests compact payment pages and keeps a specific filter', async () => {
    vi.stubGlobal('document', { cookie: '' });
    const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify({
      items: [{ id: 'entry-1' }, null], counts: { awaiting_slip: 1 },
      pagination: { page: 1, pageSize: 10, total: 1, totalPages: 1 },
    })));
    vi.stubGlobal('fetch', fetchMock);
    const signal = new AbortController().signal;
    const result = await registrationPage(new URLSearchParams({
      kind: 'payments', payment: 'awaiting_slip', tournamentId: 'event-1',
    }), signal);
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/tournament/registrations?kind=payments&payment=awaiting_slip&tournamentId=event-1&view=summary',
      expect.objectContaining({ signal }),
    );
    expect(result.items).toEqual([{ id: 'entry-1' }]);
  });

  it('loads full images and slip only on the scoped detail request', async () => {
    vi.stubGlobal('document', { cookie: '' });
    const photoUrl = 'data:image/png;base64,AA==';
    const slipImageUrl = '/api/tournament/files/slip';
    const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify({ id: 'entry-1', photoUrl, slipImageUrl })));
    vi.stubGlobal('fetch', fetchMock);
    const data = await loadRegistrationDetail('event-1', 'entry-1');
    expect(fetchMock).toHaveBeenCalledWith('/api/tournament/players/entry-1?tournamentId=event-1', expect.anything());
    expect(data).toMatchObject({ photoUrl, slipImageUrl, amountDue: 0, teamName: 'ทีมไม่ระบุชื่อ' });
  });

  it('handles legacy rows with missing names and amounts', () => {
    const legacy = { teamName: null, amountPaid: null, amountDue: NaN } as unknown as PlayerRecord;
    expect(normalizeRegistrationRow(legacy)).toMatchObject({ teamName: 'ทีมไม่ระบุชื่อ', amountPaid: 0, amountDue: 0 });
  });

  it('rejects malformed pages so the view can show a retry', async () => {
    vi.stubGlobal('document', { cookie: '' });
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({ items: null }))));
    await expect(registrationPage(new URLSearchParams(), new AbortController().signal))
      .rejects.toThrow('ข้อมูลรายชื่อจากเซิร์ฟเวอร์ไม่สมบูรณ์');
  });
});
