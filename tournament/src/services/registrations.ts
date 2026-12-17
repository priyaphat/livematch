import { useEffect, useState } from 'react';
import type { PlayerRecord } from '../types/tournament';
import type { AssessmentLimits, AssessmentPlayer } from '../utils/assessmentResults';
import { apiFetch } from './api';

export interface RegistrationPage<T> {
  items: T[];
  counts: Record<string, number>;
  pagination: { page: number; pageSize: number; total: number; totalPages: number };
  assessment?: {
    rows: AssessmentPlayer[];
    levels: { id: string }[];
    levelPoints: Record<string, number> | null;
    divisionLimits: AssessmentLimits | null;
    multiDivisionMultiplier: number | null;
  };
}

export function registrationPage<T>(
  params: URLSearchParams, signal: AbortSignal
): Promise<RegistrationPage<T>> {
  params.set('view', 'summary');
  return apiFetch<RegistrationPage<T>>(`/api/registrations?${params}`, { signal }).then((page) => {
    if (!Array.isArray(page?.items) || !Number.isInteger(page.pagination?.page) ||
        !Number.isInteger(page.pagination?.total)) {
      throw new Error('ข้อมูลรายชื่อจากเซิร์ฟเวอร์ไม่สมบูรณ์');
    }
    return {
      ...page,
      items: page.items.filter((item) =>
        item !== null && typeof item === 'object' && 'id' in item && typeof item.id === 'string'
      ),
    };
  });
}

export function normalizeRegistrationRow(player: PlayerRecord): PlayerRecord {
  const amount = (value: unknown) => typeof value === 'number' && Number.isFinite(value) ? value : 0;
  return {
    ...player,
    teamName: typeof player.teamName === 'string' && player.teamName.trim() ? player.teamName : 'ทีมไม่ระบุชื่อ',
    firstName: typeof player.firstName === 'string' ? player.firstName : '',
    lastName: typeof player.lastName === 'string' ? player.lastName : '',
    amountPaid: amount(player.amountPaid),
    amountDue: amount(player.amountDue),
  };
}

export function loadRegistrationDetail(tournamentId: string, id: string, signal?: AbortSignal) {
  return apiFetch<PlayerRecord>(
    `/api/players/${encodeURIComponent(id)}?tournamentId=${encodeURIComponent(tournamentId)}`,
    { signal },
  ).then(normalizeRegistrationRow);
}

export function useRegistrationPage<T>(query: string | null, refreshKey: unknown, revision = 0) {
  const [result, setResult] = useState<{ query: string; page: RegistrationPage<T> | null; error: string }>({
    query: '', page: null, error: '',
  });
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    if (!query) return;
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      registrationPage<T>(new URLSearchParams(query), controller.signal).then((page) => {
        if (!controller.signal.aborted) setResult({ query, page, error: '' });
      }).catch((error: unknown) => {
        if (!controller.signal.aborted) {
          setResult({ query, page: null, error: error instanceof Error ? error.message : 'โหลดข้อมูลไม่สำเร็จ' });
        }
      });
    }, 150);
    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [query, refreshKey, revision, attempt]);
  const current = result.query === query ? result : null;
  return {
    page: current?.page ?? null,
    error: current?.error ?? '',
    loading: Boolean(query && !current),
    retry: () => {
      setResult({ query: '', page: null, error: '' });
      setAttempt((value) => value + 1);
    },
  };
}
