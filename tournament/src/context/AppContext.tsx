import React, { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react';
import { createInitialSystemState } from '../data/mockData';
import { ApiError, apiFetch, setApiActor, getOfflineScoreQueue } from '../services/api';
import {
  DirectorUmpire,
  Language,
  MatchRecord,
  PermissionKey,
  PlayerRecord,
  SystemStatePayload,
  ThemeMode,
  Tournament,
  UserRole,
} from '../types/tournament';

export type WorkspaceView = 'home' | 'tournament' | 'member' | 'approval' | 'assessment' | 'report' | 'setting';
const workspaceViews: WorkspaceView[] = ['home', 'tournament', 'member', 'approval', 'assessment', 'report', 'setting'];

function workspaceViewFromUrl(): WorkspaceView {
  if (typeof window === 'undefined') return 'home';
  const value = new URLSearchParams(window.location.search).get('view') as WorkspaceView;
  return workspaceViews.includes(value) ? value : 'home';
}

interface TournamentBootstrap {
  user: { Role: UserRole; Name: string };
  permissions: SystemStatePayload['rolePermissions'][UserRole];
  coinBalance: number;
  pricing: SystemStatePayload['pricing'];
}

type TournamentWorkspace = Partial<Pick<SystemStatePayload, 'players' | 'umpires' | 'matches' | 'drawRevisions' | 'incidents'>> & {
  tournament: Tournament;
};

interface WorkspaceOverview {
  applicants: number;
  active: number;
  totalEntries: number;
  pendingPlayers: number;
  online: number;
  pendingPayments: number;
  pendingAmount: number;
  directors: number;
  pendingDirectors: number;
  divisionCounts: Record<string, number>;
}

export type AppPortalMode =
  | 'tournament_system'
  | 'director_portal'
  | 'public_live'
  | 'public_register'
  | 'public_director'
  | 'public_status'
  | 'assessment_public';

export interface ToastMessage {
  id: string;
  type: 'success' | 'error' | 'warning' | 'info';
  text: string;
}

export interface ConfirmOptions {
  title: string;
  description: string;
  confirmLabel?: string;
  cancelLabel?: string;
  destructive?: boolean;
  requireReason?: boolean;
  reasonPlaceholder?: string;
  impactLines?: string[];
  onConfirm: (reason?: string) => Promise<void> | void;
}

interface AppContextValue {
  state: SystemStatePayload;
  loading: boolean;
  error: string | null;
  authStatus: 'checking' | 'authenticated' | 'reconnecting' | 'unauthenticated';
  sseConnected: boolean;
  theme: ThemeMode;
  toggleTheme: () => void;
  lang: Language;
  setLang: (lang: Language) => void;
  portalMode: AppPortalMode;
  setPortalMode: (mode: AppPortalMode) => void;
  sidebarOpen: boolean;
  toggleSidebar: () => void;
  selectedTournamentId: string | null;
  setSelectedTournamentId: (id: string | null) => void;
  workspaceView: WorkspaceView;
  setWorkspaceView: (view: WorkspaceView) => void;
  workspaceLoading: boolean;
  workspaceError: string;
  workspaceOverview: WorkspaceOverview | null;
  assessmentRevision: number;
  reloadWorkspace: () => void;
  venueMatchIds: string[];
  setVenueMatchIds: (tournamentId: string, matchIds: string[]) => void;
  publicInitialTab: 'detail' | 'center' | 'live' | 'bracket' | 'venue' | 'players' | 'rules';
  setPublicInitialTab: (tab: 'detail' | 'center' | 'live' | 'bracket' | 'venue' | 'players' | 'rules') => void;
  publicFocusMatchId: string | null;
  setPublicFocusMatchId: (id: string | null) => void;
  isPublicKiosk: boolean;
  setIsPublicKiosk: (kiosk: boolean) => void;
  publicLookupCode: string;
  setPublicLookupCode: (code: string) => void;
  refreshState: () => Promise<void>;
  switchRole: (role: UserRole, name: string) => Promise<void>;
  hasPermission: (perm: PermissionKey) => boolean;
  notify: (type: ToastMessage['type'], text: string) => void;
  toasts: ToastMessage[];
  dismissToast: (id: string) => void;
  confirmState: ConfirmOptions | null;
  requestConfirm: (opts: ConfirmOptions) => void;
  closeConfirm: () => void;
  applyOptimisticMatch: (match: MatchRecord, options?: { local?: boolean; force?: boolean }) => void;
  replaceTournamentMatches: (tournamentId: string, divisionId: string, format: string, matches: MatchRecord[], knockoutOnly?: boolean) => void;
  upsertTournament: (tournament: Tournament) => void;
  patchTournament: (id: string, patch: Partial<Tournament>) => void;
  removeTournament: (id: string) => void;
  upsertPlayer: (player: PlayerRecord) => void;
  patchPlayer: (id: string, patch: Partial<PlayerRecord>) => void;
  upsertUmpire: (umpire: DirectorUmpire) => void;
  patchUmpire: (id: string, patch: Partial<DirectorUmpire>) => void;
  setCoinBalance: (balance: number) => void;
}

function newestMatch(current: MatchRecord, incoming: MatchRecord) {
  return (current.version ?? 0) > (incoming.version ?? 0) && current.scoreEpoch === incoming.scoreEpoch
    ? current : incoming;
}
function mergeMatchSnapshot(previous: MatchRecord[], incoming: MatchRecord[]) {
  const byId = new Map(previous.map(match => [match.id, match]));
  return incoming.map(match => {
    const existing = byId.get(match.id);
    return existing ? newestMatch(existing, match) : match;
  });
}

const AppContext = createContext<AppContextValue | null>(null);

export const AppProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [state, setState] = useState<SystemStatePayload>(() => createInitialSystemState());
  const [loading, setLoading] = useState<boolean>(true);
  const [error, setError] = useState<string | null>(null);
  const [authStatus, setAuthStatus] = useState<'checking' | 'authenticated' | 'reconnecting' | 'unauthenticated'>('checking');
  const [sseConnected, setSseConnected] = useState<boolean>(false);

  const [theme, setTheme] = useState<ThemeMode>(() => {
    if (typeof window !== 'undefined') {
      const saved = localStorage.getItem('lm_theme');
      if (saved === 'dark' || saved === 'light') return saved;
    }
    return 'light';
  });

  const [lang, setLang] = useState<Language>('th');
  const [portalMode, setPortalModeState] = useState<AppPortalMode>(() => {
    if (typeof window !== 'undefined') {
      const params = new URLSearchParams(window.location.search);
      const mode = params.get('mode');
      if (mode === 'umpire' || window.location.pathname === '/umpire') {
        return 'director_portal';
      }
      if (mode === 'public') return 'public_live';
      if (mode === 'public_register') return 'public_register';
      if (mode === 'public_director') return 'public_director';
      if (mode === 'assessment') return 'assessment_public';
      if (mode === 'public_status') return 'public_status';
    }
    return 'tournament_system';
  });
  const [selectedTournamentId, setSelectedTournamentIdState] = useState<string | null>(() => {
    if (typeof window !== 'undefined') {
      const params = new URLSearchParams(window.location.search);
      return params.get('mode') === 'public' ? null : params.get('tournament') || null;
    }
    return null;
  });
  const [workspaceView, setWorkspaceView] = useState(workspaceViewFromUrl);
  const eventView = ['member', 'approval', 'assessment', 'setting'].includes(workspaceView) ? 'registration' : 'workspace';
  const workspaceViewRef = useRef(workspaceView);
  workspaceViewRef.current = workspaceView;
  const [venueQueue, setVenueQueue] = useState<{ tournamentId: string; matchIds: string[] } | null>(null);
  const venueMatchIds = venueQueue?.tournamentId === selectedTournamentId ? venueQueue.matchIds : [];
  const setVenueMatchIds = useCallback((tournamentId: string, matchIds: string[]) => setVenueQueue({ tournamentId, matchIds }), []);
  const loadVenueQueue = useCallback((tournamentId: string, signal?: AbortSignal) => {
    return apiFetch<{ matchIds: string[] }>(`/api/venue-queue?tournamentId=${encodeURIComponent(tournamentId)}`, { signal })
      .then((data) => { if (!signal?.aborted) setVenueMatchIds(tournamentId, data.matchIds); })
      .catch(() => {});
  }, [setVenueMatchIds]);
  useEffect(() => {
    if (workspaceView !== 'tournament' || authStatus !== 'authenticated' || !selectedTournamentId) return;
    const controller = new AbortController();
    void loadVenueQueue(selectedTournamentId, controller.signal);
    return () => controller.abort();
  }, [authStatus, selectedTournamentId, workspaceView, loadVenueQueue]);
  const [workspaceRevision, setWorkspaceRevision] = useState(0);
  const [assessmentRevision, setAssessmentRevision] = useState(0);
  const [workspaceResult, setWorkspaceResult] = useState({ key: '', error: '', readyTarget: '' });
  const [overviewRevision, setOverviewRevision] = useState(0);
  const [overviewResult, setOverviewResult] = useState<{ id: string; data: WorkspaceOverview } | null>(null);
  const workspaceOverview = overviewResult?.id === selectedTournamentId ? overviewResult.data : null;
  const reloadWorkspace = useCallback(() => setWorkspaceRevision((value) => value + 1), []);
  const workspaceDataView = ['member', 'approval', 'assessment'].includes(workspaceView) ? 'member' : workspaceView;
  const workspaceTarget = selectedTournamentId ? `${selectedTournamentId}:${workspaceDataView}` : '';
  const workspaceKey = workspaceTarget ? `${workspaceTarget}:${workspaceRevision}` : '';
  const workspaceLoading = Boolean(workspaceKey && workspaceResult.key !== workspaceKey && workspaceResult.readyTarget !== workspaceTarget);
  const workspaceError = workspaceResult.key === workspaceKey ? workspaceResult.error : '';
  const setPortalMode = useCallback((mode: AppPortalMode) => {
    setPortalModeState(mode);
    if (typeof window === 'undefined') return;
    const params = new URLSearchParams(window.location.search);
    const fromPublic = params.get('mode') === 'public';
    if (mode === 'tournament_system' && fromPublic) {
      const returnRoute = window.history.state?.tournamentReturn;
      const search = returnRoute?.token === params.get('tournament') && typeof returnRoute?.search === 'string'
        ? returnRoute.search : '';
      window.history.replaceState(null, '', `${window.location.pathname}${search}`);
      setSelectedTournamentIdState(new URLSearchParams(search).get('tournament'));
      setWorkspaceView(workspaceViewFromUrl());
      return;
    }
    const modeParam: Partial<Record<AppPortalMode, string>> = {
      director_portal: 'umpire',
      public_live: 'public',
      public_register: 'public_register',
      public_director: 'public_director',
      public_status: 'public_status',
      assessment_public: 'assessment',
    };
    const value = modeParam[mode];
    if (value) params.set('mode', value);
    else params.delete('mode');
    if (mode === 'public_live' && !fromPublic) {
      const token = state.tournaments.find((item) => item.id === selectedTournamentId)?.publicToken || '';
      const publicParams = new URLSearchParams({ mode: 'public' });
      if (token) publicParams.set('tournament', token);
      window.history.replaceState(
        { tournamentReturn: { token: token || null, search: window.location.search } },
        '',
        `${window.location.pathname}?${publicParams}`,
      );
      return;
    }
    window.history.replaceState(null, '', `${window.location.pathname}${params.size ? `?${params}` : ''}`);
  }, [selectedTournamentId, state.tournaments]);
  const setSelectedTournamentId = useCallback((id: string | null) => {
    setSelectedTournamentIdState(id);
    if (typeof window === 'undefined') return;
    const params = new URLSearchParams(window.location.search);
    if (id) {
      params.set('tournament', id);
      if (!params.get('view')) params.set('view', 'home');
    } else {
      params.delete('tournament');
      params.delete('view');
      params.delete('settingSection');
    }
    window.history.replaceState(null, '', `${window.location.pathname}${params.size ? `?${params}` : ''}`);
    setWorkspaceView(workspaceViewFromUrl());
  }, []);
  const [sidebarOpen, setSidebarOpen] = useState<boolean>(true);
  const toggleSidebar = useCallback(() => setSidebarOpen((v) => !v), []);
  const [publicInitialTab, setPublicInitialTab] = useState<'detail' | 'center' | 'live' | 'bracket' | 'venue' | 'players' | 'rules'>(() => {
    if (typeof window !== 'undefined') {
      const tab = new URLSearchParams(window.location.search).get('tab');
      if (tab === 'detail' || tab === 'center' || tab === 'live' || tab === 'bracket' || tab === 'venue' || tab === 'players' || tab === 'rules') return tab;
    }
    return 'detail';
  });
  const [publicFocusMatchId, setPublicFocusMatchId] = useState<string | null>(null);
  const [isPublicKiosk, setIsPublicKiosk] = useState<boolean>(() => {
    if (typeof window !== 'undefined') {
      const params = new URLSearchParams(window.location.search);
      return params.get('kiosk') === '1' || params.get('pwa') === '1';
    }
    return false;
  });
  const [publicLookupCode, setPublicLookupCode] = useState<string>(() => {
    if (typeof window !== 'undefined') {
      return new URLSearchParams(window.location.search).get('code') || '';
    }
    return '';
  });
  const [toasts, setToasts] = useState<ToastMessage[]>([]);
  const [confirmState, setConfirmState] = useState<ConfirmOptions | null>(null);

  const bcRef = useRef<BroadcastChannel | null>(null);
  const refreshPromiseRef = useRef<Promise<void> | null>(null);

  useEffect(() => {
    document.documentElement.classList.toggle('dark', theme === 'dark');
    localStorage.setItem('lm_theme', theme);
  }, [theme]);

  const toggleTheme = useCallback(() => {
    setTheme((prev) => (prev === 'light' ? 'dark' : 'light'));
  }, []);

  const dismissToast = useCallback((id: string) => {
    setToasts((prev) => prev.filter((t) => t.id !== id));
  }, []);

  const notify = useCallback((type: ToastMessage['type'], text: string) => {
    const id = `toast-${Date.now()}-${Math.random().toString(36).slice(2, 5)}`;
    setToasts((prev) => [...prev.slice(-3), { id, type, text }]);
    setTimeout(() => {
      setToasts((prev) => prev.filter((t) => t.id !== id));
    }, 4200);
  }, []);

  const refreshState = useCallback(async () => {
    if (refreshPromiseRef.current) return refreshPromiseRef.current;
    const operation = (async () => {
      try {
        setError(null);
        if (portalMode === 'public_live' || portalMode === 'public_register' || portalMode === 'public_director' || portalMode === 'public_status' || portalMode === 'assessment_public') {
          setLoading(false);
          return;
        }
        if (portalMode === 'tournament_system') {
          let bootstrap: TournamentBootstrap;
          try {
            bootstrap = await apiFetch<TournamentBootstrap>('/api/bootstrap?view=summary');
          } catch (firstError) {
            if (!(firstError instanceof ApiError) || firstError.status !== 401) throw firstError;
            await new Promise((resolve) => window.setTimeout(resolve, 250));
            try {
              bootstrap = await apiFetch<TournamentBootstrap>('/api/bootstrap?view=summary');
            } catch (secondError) {
              if (secondError instanceof ApiError && secondError.status === 401) {
                setAuthStatus('unauthenticated');
              }
              throw secondError;
            }
          }
          const role = bootstrap.user.Role;
          const name = bootstrap.user.Name;
          setState((prev) => ({
            ...prev,
            liveMatchFeatureEnabled: true,
            activeUserRole: role,
            activeUserName: name,
            coinBalance: bootstrap.coinBalance,
            pricing: bootstrap.pricing,
            rolePermissions: { ...prev.rolePermissions, [role]: bootstrap.permissions },
          }));
          setApiActor(role, name);
          setAuthStatus('authenticated');
          reloadWorkspace();
          return;
        }
        const data = await apiFetch<SystemStatePayload>('/api/director/bootstrap');
        setState(previous => {
          const pending = new Set(getOfflineScoreQueue().map(item => item.matchId));
          return { ...data, matches: mergeMatchSnapshot(previous.matches.filter(match => pending.has(match.id)), data.matches) };
        });
        setApiActor(data.activeUserRole, data.activeUserName);
        setAuthStatus('authenticated');
      } catch (err) {
        const definitiveLogout = err instanceof ApiError && err.status === 401;
        if (!definitiveLogout) setAuthStatus('reconnecting');
        setError(err instanceof Error ? err.message : 'ไม่สามารถเชื่อมต่อเซิร์ฟเวอร์');
      } finally {
        setLoading(false);
      }
    })();
    refreshPromiseRef.current = operation;
    try {
      await operation;
    } finally {
      refreshPromiseRef.current = null;
    }
  }, [portalMode, reloadWorkspace]);

  useEffect(() => {
    if (portalMode !== 'tournament_system' || authStatus !== 'authenticated' || !selectedTournamentId) return;
    const controller = new AbortController();
    const params = new URLSearchParams({ tournamentId: selectedTournamentId, view: workspaceDataView, compact: 'true' });
    apiFetch<TournamentWorkspace>(`/api/workspace?${params}`, { signal: controller.signal }).then((data) => {
      if (controller.signal.aborted) return;
      const tournament = data.tournament;
      if (tournament?.id !== selectedTournamentId) throw new Error('ข้อมูลรายการแข่งขันไม่ตรงกัน');
      setState((prev) => ({
        ...prev,
        tournaments: [...prev.tournaments.filter((item) => item.id !== tournament.id), tournament],
        players: data.players ?? (prev.players.length === 0 ? prev.players : []),
        umpires: data.umpires ?? (prev.umpires.length === 0 ? prev.umpires : []),
        matches: data.matches ? mergeMatchSnapshot(prev.matches, data.matches) : (prev.matches.length === 0 ? prev.matches : []),
        drawRevisions: data.drawRevisions ?? (prev.drawRevisions.length === 0 ? prev.drawRevisions : []),
        incidents: data.incidents ?? (prev.incidents.length === 0 ? prev.incidents : []),
      }));
      setWorkspaceResult({ key: workspaceKey, readyTarget: workspaceTarget, error: '' });
    }).catch((error: unknown) => {
      if (!controller.signal.aborted) {
        setWorkspaceResult((prev) => ({ ...prev, key: workspaceKey, error: error instanceof Error ? error.message : 'โหลดรายการแข่งขันไม่สำเร็จ' }));
      }
    });
    return () => controller.abort();
  }, [authStatus, portalMode, selectedTournamentId, workspaceKey, workspaceTarget, workspaceDataView]);

  useEffect(() => {
    if (portalMode !== 'tournament_system' || authStatus !== 'authenticated' || !selectedTournamentId) return;
    const controller = new AbortController();
    const params = new URLSearchParams({ tournamentId: selectedTournamentId, view: 'member', summaryOnly: 'true' });
    const timer = window.setTimeout(() => {
      void apiFetch<WorkspaceOverview>(`/api/workspace?${params}`, { signal: controller.signal })
        .then((data) => {
          if (!controller.signal.aborted) setOverviewResult({ id: selectedTournamentId, data });
        })
        .catch(() => { /* Keep the previous totals until the next scoped refresh. */ });
    }, 250);
    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [authStatus, portalMode, selectedTournamentId, overviewRevision, workspaceRevision]);

  useEffect(() => {
    // DirectorPortal verifies the HttpOnly session with /director/me first and
    // then requests bootstrap. Avoid two concurrent bootstrap/me requests on F5,
    // which can race with rotating the director session cookie.
    if (portalMode === 'director_portal') {
      setLoading(false);
      return;
    }

    refreshState();
  }, [refreshState, portalMode]);

  useEffect(() => {
    if (portalMode !== 'tournament_system' || authStatus !== 'authenticated') {
      return;
    }

    // Staff realtime stream. Public and Director portals use their scoped streams.
    const eventParams = new URLSearchParams(selectedTournamentId
      ? { tournamentId: selectedTournamentId, view: eventView }
      : { view: 'summary' });
    const evtSource = new EventSource(`/api/tournament/events?${eventParams}`, { withCredentials: true });
    let wasConnected = false;
    evtSource.addEventListener('connected', () => {
      setSseConnected(true);
      if (wasConnected) {
        void refreshState();
        if (selectedTournamentId && workspaceViewRef.current === 'tournament') void loadVenueQueue(selectedTournamentId);
      }
      wasConnected = true;
    });
    evtSource.addEventListener('resync_required', () => void refreshState());
    evtSource.addEventListener('match_update', (e) => {
      try {
        const payload = JSON.parse((e as MessageEvent).data) as
          | MatchRecord
          | { match: MatchRecord };
        const updatedMatch = 'match' in payload ? payload.match : payload;
        if (!updatedMatch?.id) return;
        setState((prev) => ({
          ...prev,
          matches: prev.matches.some((m) => m.id === updatedMatch.id)
            ? prev.matches.map((m) => (m.id === updatedMatch.id ? newestMatch(m, updatedMatch) : m))
            : [...prev.matches, updatedMatch],
        }));
      } catch {
        // ignore
      }
    });
    const patchEntityEvent = (collection: 'players' | 'umpires' | 'tournaments') => (e: Event) => {
      try {
        const payload = JSON.parse((e as MessageEvent).data) as { entity?: PlayerRecord | DirectorUmpire | Tournament };
        const entity = payload.entity;
        if (!entity?.id) return;
        if (collection !== 'tournaments') setOverviewRevision(revision => revision + 1);
        setState((prev) => {
          const current = prev[collection] as Array<{ id: string }>;
          const next = current.some((item) => item.id === entity.id)
            ? current.map((item) => item.id === entity.id ? { ...item, ...entity } : item)
            : [entity, ...current];
          return { ...prev, [collection]: next } as SystemStatePayload;
        });
      } catch {
        // ignore malformed frame
      }
    };
    evtSource.addEventListener('entry_update', patchEntityEvent('players'));
    evtSource.addEventListener('assessment_update', () => setAssessmentRevision(revision => revision + 1));
    evtSource.addEventListener('venue_queue_update', (event) => {
      if (!selectedTournamentId) return;
      try {
        const data = JSON.parse((event as MessageEvent).data) as { matchIds?: string[] };
        if (Array.isArray(data.matchIds)) setVenueMatchIds(selectedTournamentId, data.matchIds);
      } catch {
        // A malformed event leaves the last rendered queue intact.
      }
    });
    evtSource.addEventListener('payment_update', patchEntityEvent('players'));
    evtSource.addEventListener('official_update', patchEntityEvent('umpires'));
    evtSource.addEventListener('tournament_update', patchEntityEvent('tournaments'));
    evtSource.addEventListener('summary_update', (e) => {
      try {
        const payload = JSON.parse((e as MessageEvent).data) as { coinBalance?: number };
        if (typeof payload.coinBalance === 'number') {
          setState((prev) => ({ ...prev, coinBalance: payload.coinBalance! }));
        }
      } catch {
        // ignore malformed frame
      }
    });
    evtSource.addEventListener('draw_published', (e) => {
      try {
        const payload = JSON.parse((e as MessageEvent).data) as {
          tournamentId?: string; divisionId?: string; format?: string; stageType?: string; matches?: MatchRecord[];
        };
        if (!Array.isArray(payload.matches) || !payload.tournamentId || !payload.divisionId) return;
        setState((prev) => {
          const existing = prev.matches.filter((match) =>
            match.tournamentId !== payload.tournamentId || match.divisionId !== payload.divisionId ||
            (payload.format && match.format !== payload.format) ||
            (payload.stageType === 'knockout' && match.stage === 'group'));
          return { ...prev, matches: [...existing, ...payload.matches!] };
        });
        reloadWorkspace();
        if (selectedTournamentId) void loadVenueQueue(selectedTournamentId);
      } catch {
        // ignore malformed frame; explicit manual reload remains available
      }
    });
    evtSource.addEventListener('draw_lock_changed', (e) => {
      try {
        const payload = JSON.parse((e as MessageEvent).data) as { divisionId?: string; locked?: boolean };
        if (!payload.divisionId || typeof payload.locked !== 'boolean') return;
        setState((prev) => ({
          ...prev,
          matches: prev.matches.map((match) => match.divisionId === payload.divisionId && !['live', 'finished', 'walkover', 'retired'].includes(match.status)
            ? { ...match, locked: payload.locked! }
            : match),
        }));
      } catch {
        // ignore malformed frame
      }
    });
    evtSource.onerror = () => {
      setSseConnected(false);
    };

    // Instant same-browser tab sync
    if ('BroadcastChannel' in window) {
      bcRef.current = new BroadcastChannel('lm_tournament_sync');
      bcRef.current.onmessage = (ev) => {
        if (ev.data?.type === 'match_update' && ev.data.match) {
          const m = ev.data.match as MatchRecord;
          setState((prev) => ({
            ...prev,
            matches: prev.matches.map((item) => (item.id === m.id ? newestMatch(item, m) : item)),
          }));
        }
      };
    }

    return () => {
      evtSource.close();
      bcRef.current?.close();
    };
  }, [refreshState, portalMode, authStatus, selectedTournamentId, eventView, reloadWorkspace, loadVenueQueue, setVenueMatchIds]);

  const switchRole = useCallback(
    async (role: UserRole, name: string) => {
		// Production roles are bound to the authenticated server session.
		notify('warning', `ไม่สามารถสลับเป็น ${name} โดยไม่เข้าสู่ระบบด้วยบัญชีนั้น`);
    },
    [notify]
  );

  const hasPermission = useCallback(
    (perm: PermissionKey) => {
      const rolePerms = state.rolePermissions[state.activeUserRole];
      return Boolean(rolePerms?.[perm]);
    },
    [state.rolePermissions, state.activeUserRole]
  );

  const applyOptimisticMatch = useCallback((match: MatchRecord, options?: { local?: boolean; force?: boolean }) => {
    setState((prev) => ({
      ...prev,
      matches: prev.matches.some((m) => m.id === match.id)
        ? prev.matches.map((m) => (m.id === match.id ? options?.force ? match : newestMatch(m, match) : m))
        : [...prev.matches, match],
    }));
    if (!options?.local) bcRef.current?.postMessage({ type: 'match_update', match });
  }, []);

  const replaceTournamentMatches = useCallback((tournamentId: string, divisionId: string, format: string, matches: MatchRecord[], knockoutOnly = false) => {
    setState((prev) => ({
      ...prev,
      matches: [
        ...prev.matches.filter((match) => !(match.tournamentId === tournamentId && match.divisionId === divisionId && (!format || match.format === format) && (!knockoutOnly || match.stage !== 'group'))),
        ...matches,
      ],
    }));
  }, []);

  const upsertTournament = useCallback((tournament: Tournament) => {
    setState((prev) => ({
      ...prev,
      tournaments: prev.tournaments.some((item) => item.id === tournament.id)
        ? prev.tournaments.map((item) => (item.id === tournament.id ? tournament : item))
        : [tournament, ...prev.tournaments],
    }));
  }, []);

  const patchTournament = useCallback((id: string, patch: Partial<Tournament>) => {
    setState((prev) => ({
      ...prev,
      tournaments: prev.tournaments.map((item) => item.id === id ? { ...item, ...patch } : item),
    }));
  }, []);

  const removeTournament = useCallback((id: string) => {
    setState((prev) => ({
      ...prev,
      tournaments: prev.tournaments.filter((item) => item.id !== id),
      players: prev.players.filter((item) => item.tournamentId !== id),
      umpires: prev.umpires.filter((item) => item.tournamentId !== id),
      matches: prev.matches.filter((item) => item.tournamentId !== id),
      drawRevisions: prev.drawRevisions.filter((item) => item.tournamentId !== id),
    }));
  }, []);

  const upsertPlayer = useCallback((player: PlayerRecord) => {
    setOverviewRevision(revision => revision + 1);
    setState((prev) => ({
      ...prev,
      players: prev.players.some((item) => item.id === player.id)
        ? prev.players.map((item) => item.id === player.id ? player : item)
        : [player, ...prev.players],
    }));
  }, []);

  const patchPlayer = useCallback((id: string, patch: Partial<PlayerRecord>) => {
    setOverviewRevision(revision => revision + 1);
    setState((prev) => ({
      ...prev,
      players: prev.players.map((item) => item.id === id ? { ...item, ...patch } : item),
    }));
  }, []);

  const upsertUmpire = useCallback((umpire: DirectorUmpire) => {
    setOverviewRevision(revision => revision + 1);
    setState((prev) => ({
      ...prev,
      umpires: prev.umpires.some((item) => item.id === umpire.id)
        ? prev.umpires.map((item) => item.id === umpire.id ? umpire : item)
        : [umpire, ...prev.umpires],
    }));
  }, []);

  const patchUmpire = useCallback((id: string, patch: Partial<DirectorUmpire>) => {
    setOverviewRevision(revision => revision + 1);
    setState((prev) => ({
      ...prev,
      umpires: prev.umpires.map((item) => item.id === id ? { ...item, ...patch } : item),
    }));
  }, []);

  const setCoinBalance = useCallback((balance: number) => {
    setState((prev) => ({ ...prev, coinBalance: balance }));
  }, []);

  const requestConfirm = useCallback((opts: ConfirmOptions) => {
    setConfirmState(opts);
  }, []);

  const closeConfirm = useCallback(() => {
    setConfirmState(null);
  }, []);

  return (
    <AppContext.Provider
      value={{
        state,
        loading,
        error,
        authStatus,
        sseConnected,
        theme,
        toggleTheme,
        lang,
        setLang,
        portalMode,
        setPortalMode,
        sidebarOpen,
        toggleSidebar,
        selectedTournamentId,
        setSelectedTournamentId,
        workspaceView,
        setWorkspaceView,
        workspaceLoading,
        workspaceError,
        workspaceOverview,
        assessmentRevision,
        reloadWorkspace,
        venueMatchIds,
        setVenueMatchIds,
        publicInitialTab,
        setPublicInitialTab,
        publicFocusMatchId,
        setPublicFocusMatchId,
        isPublicKiosk,
        setIsPublicKiosk,
        publicLookupCode,
        setPublicLookupCode,
        refreshState,
        switchRole,
        hasPermission,
        notify,
        toasts,
        dismissToast,
        confirmState,
        requestConfirm,
        closeConfirm,
        applyOptimisticMatch,
        replaceTournamentMatches,
        upsertTournament,
        patchTournament,
        removeTournament,
        upsertPlayer,
        patchPlayer,
        upsertUmpire,
        patchUmpire,
        setCoinBalance,
      }}
    >
      {children}
    </AppContext.Provider>
  );
};

export function useApp() {
  const ctx = useContext(AppContext);
  if (!ctx) throw new Error('useApp must be used inside AppProvider');
  return ctx;
}
