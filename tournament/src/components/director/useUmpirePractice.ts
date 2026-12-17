import { useEffect, useRef, useState } from 'react';
import { ApiError, apiFetch, type QueuedScoreAction } from '../../services/api';
import type { MatchRecord, ScoringRules } from '../../types/tournament';

interface PracticeMatch {
  match: MatchRecord;
  scoringRules: ScoringRules;
}

interface PracticeSession {
  confirmed: MatchRecord;
  queue: QueuedScoreAction[];
  busy: boolean;
}

function sendPracticeEvent(action: QueuedScoreAction) {
  const { matchId, createdAt: _createdAt, ...event } = action;
  return apiFetch<{ match: MatchRecord }>(`/api/public-tournament/umpire-practice/${encodeURIComponent(matchId)}/event`, {
    method: 'POST',
    body: JSON.stringify(event),
  });
}

const isRetryable = (error: unknown) =>
  !(error instanceof ApiError) || error.status === 429 || error.status >= 500;

export function useUmpirePractice(online: boolean, notify: (type: 'warning', message: string) => void) {
  const session = useRef<PracticeSession | null>(null);
  const creating = useRef(false);
  const [data, setData] = useState<PracticeMatch | null>(null);
  const [starting, setStarting] = useState(false);
  const [error, setError] = useState('');
  const [pending, setPending] = useState(0);
  const [syncing, setSyncing] = useState(false);

  function showMatch(match: MatchRecord) {
    setData((current) => current ? { ...current, match } : current);
  }

  async function start(format: 'singles' | 'doubles', bestOfSets: 2 | 3) {
    if (creating.current) return false;
    creating.current = true;
    setStarting(true);
    setError('');
    try {
      const next = await apiFetch<PracticeMatch>('/api/public-tournament/umpire-practice', {
        method: 'POST',
        body: JSON.stringify({ format, bestOfSets }),
      });
      session.current = { confirmed: next.match, queue: [], busy: false };
      setPending(0);
      setSyncing(false);
      setData(next);
      return true;
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : 'เปิดแมตช์ฝึกไม่สำเร็จ');
      return false;
    } finally {
      creating.current = false;
      setStarting(false);
    }
  }

  function leave() {
    session.current = null;
    setData(null);
    setPending(0);
    setSyncing(false);
    setError('');
  }

  async function submit(action: QueuedScoreAction, optimistic?: MatchRecord) {
    const current = session.current;
    if (!current || current.busy || current.confirmed.id !== action.matchId) return false;

    const queueAction = () => {
      if (!optimistic || current.queue.length >= 64) {
        notify('warning', 'กรุณาเชื่อมต่อและซิงค์แมตช์ฝึกก่อนทำรายการต่อ');
        return false;
      }
      current.queue.push(action);
      showMatch({ ...optimistic, version: (action.expectedVersion ?? 0) + 1 });
      setPending(current.queue.length);
      return true;
    };

    if (!online || current.queue.length) return queueAction();
    current.busy = true;
    try {
      const result = await sendPracticeEvent(action);
      if (session.current !== current) return false;
      current.confirmed = result.match;
      showMatch(result.match);
      return true;
    } catch (failure) {
      if (session.current !== current) return false;
      if (optimistic && isRetryable(failure)) return queueAction();
      if (failure instanceof ApiError && failure.data.match) {
        current.confirmed = failure.data.match as MatchRecord;
        showMatch(current.confirmed);
      }
      notify('warning', failure instanceof Error ? failure.message : 'บันทึกแมตช์ฝึกไม่สำเร็จ');
      return false;
    } finally {
      current.busy = false;
    }
  }

  useEffect(() => {
    const current = session.current;
    if (!online || !current || !pending) return;

    const flush = async () => {
      if (current.busy || session.current !== current || !current.queue.length) return;
      current.busy = true;
      setSyncing(true);
      try {
        while (session.current === current && current.queue.length) {
          const result = await sendPracticeEvent(current.queue[0]);
          current.confirmed = result.match;
          current.queue.shift();
        }
        if (session.current === current) showMatch(current.confirmed);
      } catch (failure) {
        if (session.current !== current || isRetryable(failure)) return;
        if (failure instanceof ApiError && failure.data.match) current.confirmed = failure.data.match as MatchRecord;
        current.queue.length = 0;
        showMatch(current.confirmed);
        notify('warning', failure instanceof Error ? failure.message : 'ซิงค์แมตช์ฝึกไม่สำเร็จ');
      } finally {
        current.busy = false;
        if (session.current === current) {
          setPending(current.queue.length);
          setSyncing(false);
        }
      }
    };
    void flush();
    const retry = window.setInterval(() => void flush(), 2000);
    return () => window.clearInterval(retry);
  }, [notify, online, pending]);

  return { data, error, pending, starting, syncing, start, leave, submit };
}
