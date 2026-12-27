import { UserRole, type MatchRecord } from '../types/tournament';
import { optimizeTournamentImage } from '../utils/imageUpload';

// Kept for compatibility with older components. Identity and permissions are
// intentionally resolved from the HttpOnly server session, never these values.
export function setApiActor(_role: UserRole, _name: string) {}

export class ApiError extends Error {
  status: number;
  data: Record<string, unknown>;
  constructor(message: string, status: number, data: Record<string, unknown> = {}) {
    super(message);
    this.status = status;
    this.data = data;
  }
}

function csrfToken() {
  const item = document.cookie.split('; ').find((cookie) => cookie.startsWith('livematch_csrf='));
  return item ? decodeURIComponent(item.split('=').slice(1).join('=')) : '';
}

function scopedUrl(url: string) {
  if (!url.startsWith('/api/')) return url;
  if (url.startsWith('/api/auth/') || url.startsWith('/api/tournament/') || url.startsWith('/api/public-tournament/') || url.startsWith('/api/media/')) return url;
  if (url.startsWith('/api/public/')) {
    const mapped = `/api/public-tournament/${url.slice('/api/public/'.length)}`;
    const token = new URLSearchParams(window.location.search).get('tournament');
    if (!token || mapped.includes('token=')) return mapped;
    return `${mapped}${mapped.includes('?') ? '&' : '?'}token=${encodeURIComponent(token)}`;
  }
  if (url.startsWith('/api/director/')) return `/api/auth/tournament/director/${url.slice('/api/director/'.length)}`;
  return `/api/tournament/${url.slice('/api/'.length)}`;
}

const inFlightMutations = new Map<string, Promise<unknown>>();

export function apiFetch<T>(url: string, options: RequestInit = {}): Promise<T> {
  const resolvedUrl = scopedUrl(url);
  const method = String(options.method || 'GET').toUpperCase();
  const mutationKey = method === 'GET' || method === 'HEAD' || options.body instanceof FormData
    ? ''
    : `${method}:${resolvedUrl}:${typeof options.body === 'string' ? options.body : options.body instanceof FormData ? 'multipart' : ''}`;
  if (mutationKey && inFlightMutations.has(mutationKey)) return inFlightMutations.get(mutationKey) as Promise<T>;
  const operation = (async () => {
	const token = csrfToken();
	const hasBody = options.body !== undefined && !(options.body instanceof FormData);
	const idempotencyKey = mutationKey ? crypto.randomUUID() : '';
	const res = await fetch(resolvedUrl, {
    ...options,
		cache: options.cache ?? 'no-store',
		credentials: 'include',
    headers: {
			...(hasBody ? { 'Content-Type': 'application/json' } : {}),
			...(token ? { 'X-CSRF-Token': token } : {}),
      ...(idempotencyKey ? { 'Idempotency-Key': idempotencyKey } : {}),
      ...(options.headers || {}),
    },
  });

  const data = await res.json().catch(() => null);
  if (res.ok && data === null) throw new ApiError('เซิร์ฟเวอร์ส่งข้อมูลไม่สมบูรณ์', 502);
  if (!res.ok) {
    throw new ApiError(data?.error || `HTTP ${res.status}`, res.status, data ?? {});
  }
  return data as T;
  })();
  if (mutationKey) {
    inFlightMutations.set(mutationKey, operation);
    void operation.then(
      () => inFlightMutations.delete(mutationKey),
      () => inFlightMutations.delete(mutationKey),
    );
  }
  return operation;
}

export async function apiFetchBlob(url: string, options: RequestInit = {}): Promise<Blob> {
	const token = csrfToken();
	const hasBody = options.body !== undefined && !(options.body instanceof FormData);
	const res = await fetch(scopedUrl(url), {
		...options,
		cache: options.cache ?? 'no-store',
		credentials: 'include',
		headers: {
			...(hasBody ? { 'Content-Type': 'application/json' } : {}),
			Accept: 'audio/mpeg, application/json',
			...(token ? { 'X-CSRF-Token': token } : {}),
			...(options.headers || {}),
		},
	});
	if (!res.ok) {
		const data = await res.json().catch(() => ({})) as Record<string, unknown>;
		throw new ApiError(typeof data.error === 'string' ? data.error : `HTTP ${res.status}`, res.status, data);
	}
	const blob = await res.blob();
	if (!blob.size) throw new ApiError('ไฟล์เสียงประกาศว่างเปล่า', 502);
	return blob;
}

export async function stageTournamentFile(url: string, file: Blob, kind: string) {
  const optimized = file instanceof File && file.type.startsWith('image/')
    ? await optimizeTournamentImage(file)
    : null;
  const upload = optimized?.file || file;
  const body = new FormData();
  body.append('file', upload, upload instanceof File ? upload.name : `${kind}.bin`);
  body.append('kind', kind);
  const staged = await apiFetch<{ fileId: string; sha256: string; sizeBytes: number }>(url, { method: 'POST', body });
  return { ...staged, originalSizeBytes: optimized?.originalSizeBytes ?? file.size, width: optimized?.width, height: optimized?.height };
}

export function dataUrlToBlob(dataUrl: string) {
  const [meta, encoded] = dataUrl.split(',', 2);
  const mime = /data:([^;]+)/.exec(meta)?.[1] || 'application/octet-stream';
  const bytes = atob(encoded || '');
  const array = new Uint8Array(bytes.length);
  for (let i = 0; i < bytes.length; i += 1) array[i] = bytes.charCodeAt(i);
  return new Blob([array], { type: mime });
}

export async function stageTournamentImageReference(url: string, value: string | undefined, kind: string) {
  if (!value?.startsWith('data:image/')) return value;
  const staged = await stageTournamentFile(url, dataUrlToBlob(value), kind);
  return `/api/tournament/files/${encodeURIComponent(staged.fileId)}`;
}

export async function stageCoinSlip(file: Blob) {
  const body = new FormData();
  body.append('file', file, 'slip');
  const staged = await apiFetch<{ url: string }>('/api/media/stage?kind=coin_slip', { method: 'POST', body });
  return staged.url;
}

export interface QueuedScoreAction {
  scoreEpoch?: string;
  directorId?: string;
  matchId: string;
  eventId: string;
  type: string;
  payload?: Record<string, unknown>;
  createdAt: string;
  expectedVersion?: number;
}

const OFFLINE_QUEUE_KEY = 'lm_tournament_offline_score_queue';
const OFFLINE_ITEM_PREFIX = OFFLINE_QUEUE_KEY + ':';
const OFFLINE_DEAD_LETTER_KEY = 'lm_tournament_offline_score_dead_letter';

function readJsonArray<T>(key: string): T[] {
  try {
    const parsed = JSON.parse(localStorage.getItem(key) || '[]');
    return Array.isArray(parsed) ? parsed : [];
  } catch {
    return [];
  }
}

export function getOfflineScoreQueue(): QueuedScoreAction[] {
  const items = new Map<string, QueuedScoreAction>();
  for (const item of readJsonArray<QueuedScoreAction>(OFFLINE_QUEUE_KEY)) {
    if (item?.eventId) items.set(item.eventId, item);
  }
  // Each newly queued action has its own key. Completing a request never
  // overwrites the array concurrently appended by another tab or scoring tap.
  for (let index = 0; index < localStorage.length; index++) {
    const key = localStorage.key(index);
    if (!key?.startsWith(OFFLINE_ITEM_PREFIX)) continue;
    try {
      const item = JSON.parse(localStorage.getItem(key) || 'null') as QueuedScoreAction | null;
      if (item?.eventId) items.set(item.eventId, item);
    } catch { /* Preserve unreadable storage for manual recovery. */ }
  }
  return [...items.values()].sort((a,b) => a.createdAt.localeCompare(b.createdAt));
}

export function pushOfflineScoreAction(action: QueuedScoreAction) {
  localStorage.setItem(OFFLINE_ITEM_PREFIX + action.eventId, JSON.stringify(action));
}

function removeOfflineAction(eventId: string) {
  localStorage.removeItem(OFFLINE_ITEM_PREFIX + eventId);
  const legacy = readJsonArray<QueuedScoreAction>(OFFLINE_QUEUE_KEY);
  if (legacy.some(item => item.eventId === eventId)) {
    localStorage.setItem(OFFLINE_QUEUE_KEY, JSON.stringify(legacy.filter(item => item.eventId !== eventId)));
  }
}

export function clearOfflineScoreQueue() {
  for (const item of getOfflineScoreQueue()) removeOfflineAction(item.eventId);
}

type DeadScoreAction = QueuedScoreAction & { reason: string; status: number };

export function getOfflineScoreDeadLetters(): DeadScoreAction[] {
  return readJsonArray<DeadScoreAction>(OFFLINE_DEAD_LETTER_KEY);
}

export function acknowledgeOfflineScoreDeadLetters(directorId: string, assignedIds: readonly string[]) {
  localStorage.setItem(OFFLINE_DEAD_LETTER_KEY, JSON.stringify(getOfflineScoreDeadLetters().filter(item =>
    !belongsToDirector(item, directorId, assignedIds))));
}

export function belongsToDirector(item: QueuedScoreAction, directorId: string, assignedIds: readonly string[]) {
  return item.directorId ? item.directorId === directorId : assignedIds.includes(item.matchId);
}

function storeDeadLetter(item: QueuedScoreAction, reason: string, status: number, directorId: string) {
  const dead = getOfflineScoreDeadLetters();
  if (!dead.some(previous => previous.eventId === item.eventId)) {
    localStorage.setItem(OFFLINE_DEAD_LETTER_KEY, JSON.stringify([...dead, { ...item, directorId, reason, status }]));
  }
  removeOfflineAction(item.eventId);
}

type FlushResult = { flushed: number; rejected: number; transientFailure: boolean };
const activeFlushes = new Map<string, Promise<FlushResult>>();

export function flushOfflineScoreQueue(
  directorId: string, assignedIds: readonly string[],
  onMatch?: (match: MatchRecord, rejected: boolean) => void,
): Promise<FlushResult> {
  const current = activeFlushes.get(directorId);
  if (current) return current;
  const run = async (): Promise<FlushResult> => {
    const result: FlushResult = { flushed: 0, rejected: 0, transientFailure: false };
    for (;;) {
      const item = getOfflineScoreQueue().find(entry => belongsToDirector(entry, directorId, assignedIds));
      if (!item) return result;
      try {
        const controller = new AbortController();
        const timeout = setTimeout(() => controller.abort(), 12000);
        const response = await apiFetch<{ match: MatchRecord }>(`/api/director/matches/${encodeURIComponent(item.matchId)}/event`, {
          method: 'POST', signal: controller.signal,
          body: JSON.stringify({
            eventId: item.eventId, type: item.type, payload: item.payload,
            expectedVersion: item.expectedVersion, scoreEpoch: item.scoreEpoch,
          }),
        }).finally(() => clearTimeout(timeout));
        if (!response.match?.id) throw new ApiError('เซิร์ฟเวอร์ยังไม่ยืนยันคะแนน', 502);
        removeOfflineAction(item.eventId);
        result.flushed++;
        if (response.match) onMatch?.(response.match, false);
      } catch (error) {
        if (!(error instanceof ApiError) || error.status >= 500 || [401, 408, 425, 429].includes(error.status)) {
          // A timeout may have committed. Retain its event ID and stop at the
          // predecessor so the following score cannot overtake it.
          result.transientFailure = true;
          return result;
        }
        const affected = getOfflineScoreQueue().filter(entry => entry.matchId === item.matchId && belongsToDirector(entry, directorId, assignedIds));
        for (const entry of affected) {
          storeDeadLetter(entry, entry.eventId === item.eventId ? error.message : 'รายการก่อนหน้าขัดแย้ง กรุณาตรวจสอบคะแนน', error.status, directorId);
          result.rejected++;
        }
        if (error.data.match) onMatch?.(error.data.match as MatchRecord, true);
      }
    }
  };
  const operation = typeof navigator !== 'undefined' && typeof navigator.locks?.request === 'function'
    ? navigator.locks.request('lm-tournament-score-' + directorId, run)
    : run();
  activeFlushes.set(directorId, operation);
  void operation.then(() => activeFlushes.delete(directorId), () => activeFlushes.delete(directorId));
  return operation;
}
