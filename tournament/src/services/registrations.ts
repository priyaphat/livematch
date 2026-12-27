import { useEffect, useRef, useState } from 'react';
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
  const previousQuery = useRef<string | null>(null);
  const scopeRef = useRef<{ query: string; refresh: () => void } | null>(null);
  const previousRefresh = useRef({ query, refreshKey, revision, attempt });
  useEffect(() => {
    if (!query) { scopeRef.current = null; return; }
    const controller = new AbortController();
    const previous = previousQuery.current;
    previousQuery.current = query;
    const searchChanged = previous !== null &&
      new URLSearchParams(previous).get('search') !== new URLSearchParams(query).get('search');
    let timer: number | undefined;
    let inFlight = false;
    let dirty = false;
    const load = () => {
      timer = undefined;
      if (controller.signal.aborted) return;
      inFlight = true;
      dirty = false;
      void registrationPage<T>(new URLSearchParams(query), controller.signal).then(page => {
        if (!controller.signal.aborted) setResult({ query, page, error: '' });
      }).catch((error: unknown) => {
        if (!controller.signal.aborted) setResult({ query, page: null, error: error instanceof Error ? error.message : 'โหลดข้อมูลไม่สำเร็จ' });
      }).finally(() => {
        inFlight = false;
        if (dirty && !controller.signal.aborted) scheduleRefresh();
      });
    };
    const scheduleRefresh = () => {
      if (controller.signal.aborted) return;
      // Do not abort or postpone an active request on every SSE event.
      // One trailing refresh incorporates all mutations that occurred in flight.
      if (inFlight) { dirty = true; return; }
      if (timer === undefined) timer = window.setTimeout(load, 100);
    };
    scopeRef.current = { query, refresh: scheduleRefresh };
    timer = window.setTimeout(load, searchChanged ? 150 : 0);
    return () => {
      window.clearTimeout(timer);
      controller.abort();
      scopeRef.current = null;
    };
  }, [query, attempt]);
  useEffect(() => {
    const previous = previousRefresh.current;
    previousRefresh.current = { query, refreshKey, revision, attempt };
    if (previous.query === query && previous.attempt === attempt &&
      (previous.refreshKey !== refreshKey || previous.revision !== revision)) {
      scopeRef.current?.refresh();
    }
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
