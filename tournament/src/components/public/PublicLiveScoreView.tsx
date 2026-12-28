import { ListImage } from '../../ListImage';
import { showTournamentMatchCode, tournamentMatchLabel, tournamentTeamLabel } from '../../utils/tournamentMatchDisplay';
import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Activity,
  BookOpen,
  CalendarDays,
  Copy,
  ExternalLink,
  GitBranch,
  Megaphone,
  MapPin,
  Monitor,
  QrCode,
  Search,
  ShieldCheck,
  Tv,
  Users,
  X,
} from 'lucide-react';
import { useApp } from '../../context/AppContext';
import { PWAInstallButton } from '../../hooks/usePWAInstall';
import { ApiError, apiFetch } from '../../services/api';
import { MatchRecord, Tournament } from '../../types/tournament';
import { PlacementAwareKnockoutBrackets } from '../common/KnockoutBracketCanvas';
import {
  buildTeamLogoMap,
  EmergencyPauseBanner,
  EmptyStateCard,
  PaginationBar,
  QRCodeMatrix,
  StatusIndicator,
  TeamLogoBadge,
} from '../common/UIPrimitives';

interface PublicTeamSummary {
  id: string;
  teamName: string;
  teamLogoUrl?: string;
  divisionId: string;
  format: 'singles' | 'doubles';
  waitingList?: boolean;
  publicStatus?: 'pending_assessment' | 'waiting_list' | 'pending_payment' | 'pending_payment_review' | 'payment_rejected' | 'passed' | 'withdrawn';
  players: Array<{
    firstName: string;
    lastName: string;
    nickname?: string;
    photoUrl?: string;
    age?: number;
    club?: string;
    province?: string;
  }>;
}

type PublicPlayerSummary = PublicTeamSummary['players'][number];

const publicPlayerName = (player: PublicPlayerSummary) =>
  `${player.firstName} ${player.lastName}`.trim();

const playerInitials = (name: string) => {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  if (!parts.length) return 'P';
  return parts.slice(0, 2).map((part) => Array.from(part)[0] || '').join('').toUpperCase();
};

const VenuePlayerPortraits: React.FC<{
  players: PublicPlayerSummary[];
  fallbackNames: string[];
}> = ({ players, fallbackNames }) => {
  const people = players.length > 0
    ? players.map((player) => ({ name: publicPlayerName(player), photoUrl: player.photoUrl }))
    : fallbackNames.filter(Boolean).map((name) => ({ name, photoUrl: undefined }));

  if (people.length === 0) return null;

  return (
    <div className="hidden min-w-0 items-center md:flex" aria-label="รายชื่อนักกีฬา">
      <div className="flex -space-x-2 lg:-space-x-2.5">
        {people.slice(0, 2).map((person, index) => (
          person.photoUrl ? (
            <ListImage
              key={`${person.name}-${index}`}
              src={person.photoUrl}
              alt={person.name}
              title={person.name}
              className="h-9 w-9 rounded-full border-2 border-[#0D1826] bg-white object-cover shadow-md lg:h-11 lg:w-11"
            />
          ) : (
            <span
              key={`${person.name}-${index}`}
              title={person.name}
              className="flex h-9 w-9 items-center justify-center rounded-full border-2 border-[#0D1826] bg-[#243750] text-[10px] font-extrabold text-white shadow-md lg:h-11 lg:w-11 lg:text-xs"
            >
              {playerInitials(person.name)}
            </span>
          )
        ))}
      </div>
      <div className="ml-2 min-w-0 text-[10px] leading-4 text-white/55 lg:text-xs">
        {people.slice(0, 2).map((person, index) => (
          <div key={`${person.name}-label-${index}`} className="truncate">{person.name}</div>
        ))}
      </div>
    </div>
  );
};

type PublicScoreTab = 'detail' | 'center' | 'live' | 'bracket' | 'venue' | 'players' | 'rules';

interface PublicStateResponse {
  tournaments: Tournament[];
  teams?: PublicTeamSummary[];
  rosterComplete?: boolean;
  statusSummary?: { assessmentRejected: number; withdrawn: number };
  matches: MatchRecord[];
  serverTime: string;
  streamCursor?: number;
  venueMatchIds?: string[];
  assessmentPublic?: boolean;
}

function tabLabelsForManifest(tab: PublicScoreTab) {
  return ({ detail: 'LM Tournament Detail', center: 'LM Match Center', live: 'LM Live Score', bracket: 'LM Bracket', venue: 'LM Venue TV', players: 'LM Players', rules: 'LM Rules' } as const)[tab];
}

const isPublicCompletedMatch = (match: MatchRecord) =>
  ['finished', 'walkover', 'retired', 'disqualified'].includes(match.status);

export const PublicLiveScoreView: React.FC = () => {
  const {
    publicInitialTab,
    setPublicInitialTab,
    publicFocusMatchId,
    isPublicKiosk,
    notify,
  } = useApp();

  const [tab, setTab] = useState<PublicScoreTab>(publicInitialTab);
  const [focusMatchId, setFocusMatchId] = useState<string | null>(publicFocusMatchId);
  const [publicData, setPublicData] = useState<PublicStateResponse | null>(null);
  const [publicLoadError, setPublicLoadError] = useState('');
  const [publicLoadAttempt, setPublicLoadAttempt] = useState(0);
  const [publicStreamStart, setPublicStreamStart] = useState<{ token: string; cursor: number } | null>(null);
  const [publicSseConnected, setPublicSseConnected] = useState(false);
  const [showTabPwaModal, setShowTabPwaModal] = useState(false);
  const [rosterImagePreview, setRosterImagePreview] = useState<{ url: string; alt: string } | null>(null);

  const [search, setSearch] = useState('');
  const [filterDiv, setFilterDiv] = useState('all');
  const [rosterPage, setRosterPage] = useState(1);
  const [rosterPageSize, setRosterPageSize] = useState(10);
  const rosterTableRef = useRef<HTMLDivElement>(null);
  const [bracketDivisionId, setBracketDivisionId] = useState(() =>
    typeof window !== 'undefined'
      ? new URLSearchParams(window.location.search).get('division') || ''
      : ''
  );
  const [filterCourt, setFilterCourt] = useState('all');

  // Venue Display TV auto-rotate
  const [tvSlide, setTvSlide] = useState<'courts' | 'queue'>('courts');
  const [tvCourtPage, setTvCourtPage] = useState(0);
  const [tvQueuePage, setTvQueuePage] = useState(0);
  const [tvPageSize, setTvPageSize] = useState(4);

  useEffect(() => {
    setTab(publicInitialTab);
  }, [publicInitialTab]);

  useEffect(() => {
    if (publicFocusMatchId) setFocusMatchId(publicFocusMatchId);
  }, [publicFocusMatchId]);

  const publicTabRef = useRef(tab);
  publicTabRef.current = tab;
  const [rosterLoadError, setRosterLoadError] = useState('');
  const [rosterLoadAttempt, setRosterLoadAttempt] = useState(0);
  const publicToken = typeof window !== 'undefined'
    ? new URLSearchParams(window.location.search).get('tournament') || ''
    : '';

  useEffect(() => {
    setRosterPage(1);
  }, [filterDiv, publicToken]);

  // Initial scrubbed bootstrap; subsequent score changes arrive as small SSE deltas.
  useEffect(() => {
    setPublicLoadError('');
    if (!publicToken) {
      setPublicLoadError('ลิงก์นี้ไม่มีรหัสรายการแข่งขัน');
      return;
    }
    const controller = new AbortController();
    apiFetch<PublicStateResponse>('/api/public/bootstrap?view=summary', { signal: controller.signal })
      .then((res) => {
        if (controller.signal.aborted) return;
        if (!res.tournaments?.length) {
          setPublicLoadError('ไม่พบรายการแข่งขันสำหรับลิงก์นี้');
          return;
        }
        setPublicData(res);
        setPublicStreamStart({ token: publicToken, cursor: res.streamCursor || 0 });
      })
      .catch((error: unknown) => {
        if (controller.signal.aborted) return;
        if (error instanceof ApiError && (error.status === 403 || error.status === 404)) {
          setPublicLoadError(error.message);
        } else {
          setPublicLoadError('เชื่อมต่อคะแนนสดไม่สำเร็จ กรุณาลองใหม่');
        }
      });
    return () => controller.abort();
  }, [publicToken, publicLoadAttempt]);

  useEffect(() => {
    if (!publicToken || publicStreamStart?.token !== publicToken) return;
    const stream = new EventSource(`/api/public-tournament/events?view=summary&token=${encodeURIComponent(publicToken)}&cursor=${publicStreamStart.cursor}`);
    let connectedOnce = false;
    let rosterTimer: number | undefined;
    let rosterRequest: AbortController | undefined;
    let disposed = false;
    let reloadTimer: number | undefined;
    let reloadRequest: AbortController | undefined;
    let reloadAgain = false;
    let rosterCursor = 0;
    const pendingMatches = new Map<string, {id: number; match: MatchRecord}>();
    let pendingVenue: {id: number; matchIds: string[]} | undefined;
    const reload = () => {
      if (disposed) return;
      if (reloadRequest) {
        reloadAgain = true;
        return;
      }
      if (reloadTimer !== undefined) return;
      reloadTimer = window.setTimeout(() => {
        reloadTimer = undefined;
        const controller = new AbortController();
        reloadRequest = controller;
        void apiFetch<PublicStateResponse>('/api/public/bootstrap?view=summary', { signal: controller.signal })
          .then(snapshot => {
            if (disposed || controller.signal.aborted) return;
            const cursor = snapshot.streamCursor || 0;
            const byId = new Map(snapshot.matches.map(match => [match.id, match]));
            for (const entry of pendingMatches.values()) {
              if (entry.id > cursor) byId.set(entry.match.id, entry.match);
            }
            const venue = pendingVenue && pendingVenue.id > cursor ? pendingVenue.matchIds : snapshot.venueMatchIds;
            setPublicData(previous => ({
              ...snapshot,
              matches: [...byId.values()],
              venueMatchIds: venue,
              ...(previous && rosterCursor > cursor ? {
                teams: previous.teams, rosterComplete: previous.rosterComplete, statusSummary: previous.statusSummary,
                tournaments: snapshot.tournaments.map(tournament => ({
                  ...tournament,
                  registrationAvailability: previous.tournaments.find(item => item.id === tournament.id)?.registrationAvailability ?? tournament.registrationAvailability,
                })),
              } : {}),
            }));
          })
          .catch(() => {})
          .finally(() => {
            reloadRequest = undefined;
            pendingMatches.clear();
            pendingVenue = undefined;
            if (reloadAgain && !disposed) { reloadAgain = false; reload(); }
          });
      }, 50);
    };
    stream.addEventListener('roster_update', event => {
      const eventId = Number((event as MessageEvent).lastEventId) || 0;
      window.clearTimeout(rosterTimer);
      rosterRequest?.abort();
      rosterTimer = window.setTimeout(() => {
        const request = new AbortController();
        rosterRequest = request;
        void apiFetch<Pick<PublicStateResponse, 'teams' | 'statusSummary' | 'rosterComplete'> & {
          registrationAvailability: Tournament['registrationAvailability'];
        }>(publicTabRef.current === 'players' ? '/api/public/roster' : '/api/public/roster?view=matches', { signal: request.signal })
          .then(({ teams, rosterComplete, statusSummary, registrationAvailability }) => {
            if (request.signal.aborted || disposed) return;
            rosterCursor = Math.max(rosterCursor, eventId);
            setPublicData((previous) => previous ? {
              ...previous,
              teams,
              rosterComplete,
              statusSummary,
              tournaments: previous.tournaments.map((tournament) => ({ ...tournament, registrationAvailability })),
            } : previous);
          })
          .catch(() => {});
      }, 250);
    });
    stream.addEventListener('connected', () => {
      if (connectedOnce) reload();
      connectedOnce = true;
      setPublicSseConnected(true);
    });
    stream.addEventListener('tournament_update', reload);
    stream.addEventListener('venue_queue_update', (event) => {
      try {
        const { matchIds } = JSON.parse((event as MessageEvent).data) as { matchIds: string[] };
        if (Array.isArray(matchIds)) {
          if (reloadRequest) pendingVenue = { id: Number((event as MessageEvent).lastEventId) || 0, matchIds };
          setPublicData((previous) => previous ? { ...previous, venueMatchIds: matchIds } : previous);
        }
      } catch {
        reload();
      }
    });
    stream.addEventListener('match_update', (event) => {
      try {
        const payload = JSON.parse((event as MessageEvent).data) as { match: MatchRecord };
        if (payload.match?.id && reloadRequest) pendingMatches.set(payload.match.id, {id: Number((event as MessageEvent).lastEventId) || 0, match: payload.match});
        setPublicData((previous) => previous ? {
          ...previous,
          matches: previous.matches.some((match) => match.id === payload.match.id)
            ? previous.matches.map((match) => match.id === payload.match.id ? payload.match : match)
            : [...previous.matches, payload.match],
          serverTime: new Date().toISOString(),
        } : previous);
      } catch {
        // Ignore malformed frames; EventSource will continue with the next event.
      }
    });
    stream.addEventListener('draw_published', reload);
    stream.addEventListener('resync_required', reload);
    stream.onerror = () => setPublicSseConnected(false);
    return () => {
      disposed = true;
      stream.close();
      window.clearTimeout(rosterTimer);
      window.clearTimeout(reloadTimer);
      reloadRequest?.abort();
      rosterRequest?.abort();
    };
  }, [publicToken, publicStreamStart]);

  useEffect(() => {
    if (!publicToken || tab !== 'players' || !publicData || publicData.rosterComplete !== false) return;
    const controller = new AbortController();
    setRosterLoadError('');
    void apiFetch<Pick<PublicStateResponse, 'teams' | 'statusSummary' | 'rosterComplete'> & {
      registrationAvailability: Tournament['registrationAvailability'];
    }>('/api/public/roster', { signal: controller.signal }).then(({ teams, statusSummary, registrationAvailability }) => {
      if (controller.signal.aborted) return;
      setPublicData(previous => previous ? { ...previous, teams, statusSummary, rosterComplete: true,
        tournaments: previous.tournaments.map(tournament => ({ ...tournament, registrationAvailability })) } : previous);
    }).catch(error => {
      if (!controller.signal.aborted) setRosterLoadError(error instanceof Error ? error.message : 'โหลดรายชื่อไม่สำเร็จ');
    });
    return () => controller.abort();
  }, [publicToken, tab, publicData?.rosterComplete, rosterLoadAttempt]);

  useEffect(() => {
    if (!publicToken) return;
    const params = new URLSearchParams(window.location.search);
    if (params.get('tab') !== tab) {
      params.set('tab', tab);
      window.history.replaceState(window.history.state, '', `${window.location.pathname}?${params}`);
    }
    let manifest = document.querySelector<HTMLLinkElement>('link[rel="manifest"]');
    if (!manifest) {
      manifest = document.createElement('link');
      manifest.rel = 'manifest';
      document.head.appendChild(manifest);
    }
    manifest.href = `/api/public-tournament/manifest.webmanifest?token=${encodeURIComponent(publicToken)}&app=${tab}`;
    document.title = `${tabLabelsForManifest(tab)} · LiveMatch`;
    const appleTitle = document.querySelector<HTMLMetaElement>('meta[name="apple-mobile-web-app-title"]');
    if (appleTitle) appleTitle.content = tabLabelsForManifest(tab);
  }, [publicToken, tab]);

  const activeTournament = publicData?.tournaments[0];
  const showCode = showTournamentMatchCode(activeTournament);
  const tvAutoRotate = activeTournament?.publicViewConfig?.venueAutoRotate !== false;
  const venueMatchesById = new Map((publicData?.matches || []).map((match) => [match.id, match]));
  const venueQueue = (publicData?.venueMatchIds || [])
    .map((id) => venueMatchesById.get(id))
    .filter((match): match is MatchRecord => Boolean(match && match.tournamentId === activeTournament?.id &&
      ['scheduled', 'calling', 'live', 'interval', 'suspended', 'awaiting_confirmation'].includes(match.status)));
  const [tvQueuePageSize, setTvQueuePageSize] = useState(4);
  const tvQueuePageCount = Math.max(1, Math.ceil(venueQueue.length / tvQueuePageSize));
  const visibleVenueQueue = venueQueue.slice(tvQueuePage * tvQueuePageSize, (tvQueuePage + 1) * tvQueuePageSize);
  const enabledDivisions = useMemo(
    () => activeTournament?.divisions.filter((division) => division.enabled) || [],
    [activeTournament?.divisions]
  );
  const tvCourtPageCount = Math.max(1, Math.ceil((activeTournament?.courts.length || 0) / tvPageSize));
  const visibleTvCourts = activeTournament?.courts.slice(tvCourtPage * tvPageSize, (tvCourtPage + 1) * tvPageSize) || [];

  useEffect(() => {
    const updatePageSize = () => {
      setTvPageSize(window.innerWidth < 640 || window.innerHeight < 650 ? 2 : 4);
      setTvQueuePageSize(Math.max(1, Math.min(8, Math.floor((window.innerHeight - 160) / 72))));
    };
    updatePageSize();
    window.addEventListener('resize', updatePageSize);
    return () => window.removeEventListener('resize', updatePageSize);
  }, []);

  useEffect(() => {
    setTvCourtPage((page) => Math.min(page, tvCourtPageCount - 1));
    setTvQueuePage((page) => Math.min(page, tvQueuePageCount - 1));
  }, [tvCourtPageCount, tvQueuePageCount]);

  useEffect(() => {
    if (!tvAutoRotate || tab !== 'venue') return;
    const timer = window.setTimeout(() => {
      if (tvSlide === 'courts' && tvCourtPage + 1 < tvCourtPageCount) {
        setTvCourtPage(tvCourtPage + 1);
      } else if (tvSlide === 'courts') {
        // The empty queue is also a slide, including when the last match finishes.
        setTvQueuePage(0);
        setTvSlide('queue');
      } else if (tvSlide === 'queue' && tvQueuePage + 1 < tvQueuePageCount) {
        setTvQueuePage(tvQueuePage + 1);
      } else {
        setTvCourtPage(0);
        setTvSlide('courts');
      }
    }, 8000);
    return () => window.clearTimeout(timer);
  }, [tvAutoRotate, tab, tvSlide, tvCourtPage, tvCourtPageCount, tvQueuePage, tvQueuePageCount]);

  function renderVenueControls() {
    const page = tvSlide === 'courts' ? tvCourtPage : tvQueuePage;
    const count = tvSlide === 'courts' ? tvCourtPageCount : tvQueuePageCount;
    const setPage = tvSlide === 'courts' ? setTvCourtPage : setTvQueuePage;
    return (
      <div className="flex shrink-0 items-center gap-2 text-xs">
        <button type="button" onClick={() => setTvSlide(tvSlide === 'courts' ? 'queue' : 'courts')} className="rounded border border-current px-2 py-1">
          {tvSlide === 'courts' ? 'ดูคิว' : 'ดูสนาม'}
        </button>
        {count > 1 && <>
          <button type="button" aria-label="หน้าก่อนหน้า" disabled={page === 0} onClick={() => setPage(page - 1)} className="px-2 py-1 disabled:opacity-30">‹</button>
          <span>{page + 1} / {count}</span>
          <button type="button" aria-label="หน้าถัดไป" disabled={page + 1 >= count} onClick={() => setPage(page + 1)} className="px-2 py-1 disabled:opacity-30">›</button>
        </>}
      </div>
    );
  }

  useEffect(() => {
    if (filterDiv !== 'all' && !enabledDivisions.some((division) => division.id === filterDiv)) {
      setFilterDiv('all');
    }
  }, [enabledDivisions, filterDiv]);

  useEffect(() => {
    if (!enabledDivisions.length) return;
    if (!enabledDivisions.some((division) => division.id === bracketDivisionId)) {
      setBracketDivisionId(enabledDivisions[0].id);
    }
  }, [enabledDivisions, bracketDivisionId]);

  const selectBracketDivision = (divisionId: string) => {
    setBracketDivisionId(divisionId);
    const params = new URLSearchParams(window.location.search);
    params.set('division', divisionId);
    window.history.replaceState(window.history.state, '', `${window.location.pathname}?${params.toString()}`);
  };

  const allMatches = useMemo(() => {
    const src = publicData?.matches || [];
    return src.filter((m) => m.tournamentId === activeTournament?.id);
  }, [publicData?.matches, activeTournament?.id]);

  const publicTeams = useMemo(() => publicData?.teams || [], [publicData?.teams]);
  const filteredPublicTeams = useMemo(
    () => publicTeams.filter((team) => team.publicStatus !== 'withdrawn' && (filterDiv === 'all' || team.divisionId === filterDiv)),
    [publicTeams, filterDiv]
  );
  const rosterRows = useMemo(() => filteredPublicTeams.flatMap((team) =>
    team.players.map((player, playerIndex) => ({ team, player, playerIndex }))
  ), [filteredPublicTeams]);
  const rosterLastPage = Math.max(1, Math.ceil(rosterRows.length / rosterPageSize));
  const safeRosterPage = Math.min(rosterPage, rosterLastPage);
  const rosterOffset = (safeRosterPage - 1) * rosterPageSize;
  const visibleRosterRows = rosterRows.slice(rosterOffset, rosterOffset + rosterPageSize);
  useEffect(() => {
    setRosterPage((page) => Math.min(page, rosterLastPage));
  }, [rosterLastPage]);
  const publicRegistrationRows = useMemo(
    () => enabledDivisions.flatMap((division) =>
      division.formats
        .filter((format) => {
          const quota = format === 'doubles' ? division.quotaDoubles : division.quotaSingles;
          return quota === 'unlimited' || Number(quota) > 0;
        })
        .map((format) => {
          const key = `${division.id}|${format}`;
          const apiAvailability = activeTournament?.registrationAvailability?.[key];
          const fallbackRegistered = publicTeams.filter(
            (team) => team.divisionId === division.id && team.format === format && !team.waitingList && team.publicStatus !== 'withdrawn'
          ).length;
          const rawQuota = format === 'doubles' ? division.quotaDoubles : division.quotaSingles;
          const unlimited = apiAvailability?.unlimited ?? rawQuota === 'unlimited';
          const quota = apiAvailability?.quota ?? (unlimited ? 0 : Number(rawQuota) || 0);
          const registered = apiAvailability?.registered ?? fallbackRegistered;
          const remaining = apiAvailability?.remaining ?? (unlimited ? -1 : Math.max(0, quota - registered));
          return {
            key,
            divisionName: division.nameTh,
            format,
            registered,
            quota,
            remaining,
            unlimited,
            full: apiAvailability?.full ?? (!unlimited && remaining === 0),
          };
        })
    ),
    [activeTournament?.registrationAvailability, enabledDivisions, publicTeams]
  );

  const teamLogos = useMemo(() => buildTeamLogoMap(publicTeams), [publicTeams]);

  const getTeamLogo = (teamId: string, teamName: string) =>
    teamLogos[teamId] || teamLogos[teamName];

  const getTeamPlayers = (teamId: string, teamName: string) =>
    (teamId ? publicTeams.find((team) => team.id === teamId) : publicTeams.find((team) => team.teamName === teamName))?.players || [];

  const filteredMatches = useMemo(() => {
    return allMatches.filter((m) => {
      if (filterDiv !== 'all' && m.divisionId !== filterDiv) return false;
      if (filterCourt !== 'all' && m.courtId !== filterCourt) return false;
      if (search.trim()) {
        const q = search.toLowerCase();
        const hit =
          m.teamAName.toLowerCase().includes(q) ||
          m.teamBName.toLowerCase().includes(q) ||
          tournamentMatchLabel(m, showCode).toLowerCase().includes(q) ||
          m.teamAPlayers.some((p) => p.toLowerCase().includes(q)) ||
          m.teamBPlayers.some((p) => p.toLowerCase().includes(q));
        if (!hit) return false;
      }
      return true;
    });
  }, [allMatches, filterDiv, filterCourt, search, showCode]);

  const liveMatches = useMemo(
    () => filteredMatches.filter((m) => m.status === 'live' || m.status === 'interval'),
    [filteredMatches]
  );

  const nextLimit = activeTournament?.publicViewConfig.nextMatchesCount || 4;
  const upcomingMatches = useMemo(
    () =>
      filteredMatches
        .filter((m) => m.status === 'scheduled' || m.status === 'calling')
        .slice(0, nextLimit),
    [filteredMatches, nextLimit]
  );

  const finishedMatches = useMemo(
    () => filteredMatches.filter(isPublicCompletedMatch),
    [filteredMatches]
  );

  const focusedMatch =
    allMatches.find((m) => m.id === focusMatchId) || liveMatches[0] || allMatches[0];

  const bracketDivId = bracketDivisionId || enabledDivisions[0]?.id || '';
  const bracketMatches = useMemo(
    () => allMatches.filter((m) => m.divisionId === bracketDivId),
    [allMatches, bracketDivId]
  );

  if (!activeTournament) {
    return (
      <div className="max-w-4xl mx-auto p-6 text-sm" role={publicLoadError ? 'alert' : 'status'}>
        {publicLoadError || 'กำลังโหลดคะแนนสด...'}
        {publicLoadError && publicToken && (
          <button type="button" className="ml-3 underline" onClick={() => setPublicLoadAttempt((attempt) => attempt + 1)}>ลองใหม่</button>
        )}
      </div>
    );
  }

  const tabLabels: Record<PublicScoreTab, string> = {
    detail: 'รายละเอียดรายการ',
    center: 'Match Center',
    live: 'Live Match View',
    bracket: 'Bracket View',
    venue: 'Venue Display (TV)',
    players: 'รายชื่อนักกีฬา',
    rules: 'กติกา & กรณีต่างๆ',
  };

  const publicStatusMeta = (status: PublicTeamSummary['publicStatus']) => ({
    pending_assessment: { label: 'รอประเมินมือ', tone: 'neutral' as const },
    waiting_list: { label: 'Waiting List', tone: 'info' as const },
    pending_payment: { label: 'รอชำระเงิน', tone: 'warning' as const },
    pending_payment_review: { label: 'รอตรวจสอบการชำระเงิน', tone: 'review' as const },
    payment_rejected: { label: 'ชำระเงินไม่ผ่าน', tone: 'danger' as const },
    passed: { label: 'ผ่าน', tone: 'success' as const },
    withdrawn: { label: 'ถอนตัว', tone: 'danger' as const },
  }[status || 'pending_assessment']);

  const renderPublicDetail = (kiosk = false) => (
    <div className={`grid gap-5 lg:grid-cols-[minmax(0,2fr)_minmax(0,3fr)] ${kiosk ? 'relative z-10 flex-1 w-full max-w-7xl mx-auto p-4 sm:p-6 text-white' : ''}`}>
      <div className={`overflow-hidden rounded-2xl border-2 p-2 shadow-sm ${kiosk ? 'border-white/25 bg-[#0D1826]/90' : 'border-[#C9C3B5] bg-white dark:border-[#3A4B63] dark:bg-[#131E2E]'}`}>
        {activeTournament.publicViewConfig.posterUrl ? (
          <img src={activeTournament.publicViewConfig.posterUrl} alt={`โปสเตอร์ ${activeTournament.name}`} className={`aspect-[4/5] h-full max-h-[72dvh] w-full rounded-xl border object-contain ${kiosk ? 'border-white/10' : 'border-[#E2DFD5] dark:border-[#25354C]'}`} />
        ) : (
          <img src={activeTournament.bannerUrl} alt={activeTournament.name} className={`aspect-[4/5] h-full max-h-[72dvh] w-full rounded-xl border object-cover ${kiosk ? 'border-white/10' : 'border-[#E2DFD5] dark:border-[#25354C]'}`} />
        )}
      </div>
      <section className={`rounded-2xl border p-5 sm:p-7 ${kiosk ? 'border-white/10 bg-[#0D1826]/90' : 'border-[#E2DFD5] bg-white dark:border-[#25354C] dark:bg-[#131E2E]'}`}>
        <div className="flex items-start gap-3">
          <TeamLogoBadge teamName={activeTournament.name} logoUrl={activeTournament.emblemUrl} size="lg" />
          <div><div className={`text-xs font-bold uppercase tracking-wider ${kiosk ? 'text-[#4ADE80]' : 'text-[#156143]'}`}>Tournament detail</div><h2 className="mt-1 text-xl font-bold sm:text-2xl">{activeTournament.name}</h2></div>
        </div>
        <div className={`mt-5 grid gap-3 rounded-xl p-4 text-sm sm:grid-cols-2 ${kiosk ? 'bg-white/5 text-white/75' : 'bg-[#F7F6F2] text-[#334155] dark:bg-[#0B121C] dark:text-[#C7D2E3]'}`}>
          <div className="flex gap-2"><CalendarDays className="h-4 w-4 shrink-0" /><span>{activeTournament.startDate} – {activeTournament.endDate}<br />{activeTournament.startTime} – {activeTournament.endTime} น.</span></div>
          <div className="flex gap-2"><MapPin className="h-4 w-4 shrink-0" /><span>{activeTournament.venue || '-'}</span></div>
          <div><strong>ผู้จัด:</strong> {activeTournament.organizer || '-'}</div>
          <div className="whitespace-pre-wrap"><strong>ติดต่อ:</strong>{activeTournament.contact ? `\n${activeTournament.contact}` : ' -'}</div>
        </div>
        <div className={`mt-5 whitespace-pre-wrap text-sm leading-7 ${kiosk ? 'text-white/80' : 'text-[#334155] dark:text-[#C7D2E3]'}`}>{activeTournament.publicViewConfig.detailText?.trim() || activeTournament.description || 'ผู้จัดยังไม่ได้ระบุรายละเอียดเพิ่มเติม'}</div>
      </section>
    </div>
  );

  const tabKioskUrl =
    typeof window !== 'undefined'
      ? `${window.location.origin}/?mode=public&tournament=${encodeURIComponent(
          publicToken
        )}&tab=${tab}&kiosk=1${tab === 'bracket' && bracketDivId ? `&division=${encodeURIComponent(bracketDivId)}` : ''}`
      : `/?mode=public&tournament=${publicToken}&tab=${tab}&kiosk=1`;

  const renderRosterStatus = () => <div role="status" className="rounded-lg border p-4 text-sm">
    {rosterLoadError ? <>{rosterLoadError} <button className="underline" onClick={() => setRosterLoadAttempt(value => value + 1)}>ลองใหม่</button></> : 'กำลังโหลดรายชื่อนักกีฬา...'}
  </div>;
  const renderPublicPlayers = (kiosk = false) => (
    <div className={`space-y-4 ${kiosk ? 'relative z-10 flex-1 w-full max-w-7xl mx-auto p-4 sm:p-6 text-white' : ''}`}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-base font-bold">รายชื่อนักกีฬา ({filteredPublicTeams.length} ทีม)</h2>
          <p className={`mt-1 text-xs ${kiosk ? 'text-white/60' : 'text-[#667085] dark:text-[#9AA8BC]'}`}>แสดงตามระดับมือและประเภทที่ลงสมัคร โดยไม่เปิดเผยข้อมูลติดต่อ</p>
        </div>
        <select aria-label="กรองระดับมือ" value={filterDiv} onChange={(event) => setFilterDiv(event.target.value)} className={`min-h-[42px] rounded-lg border px-3 text-xs font-semibold ${kiosk ? 'border-white/15 bg-[#0D1826] text-white' : 'border-[#E2DFD5] bg-white dark:border-[#25354C] dark:bg-[#131E2E]'}`}>
          <option value="all">ทุกระดับมือ</option>
          {enabledDivisions.map((division) => <option key={division.id} value={division.id}>{division.nameTh}</option>)}
        </select>
      </div>
      {(publicData?.statusSummary?.assessmentRejected || publicData?.statusSummary?.withdrawn) ? (
        <div className={`grid grid-cols-2 gap-3 text-xs ${kiosk ? 'text-white' : ''}`}>
          <div className={`rounded-xl border p-3 ${kiosk ? 'border-white/10 bg-[#0D1826]/90' : 'border-[#FECACA] bg-[#FEF2F2] dark:border-[#7F1D1D] dark:bg-[#361215]'}`}><div className="font-semibold">ไม่ผ่านประเมินมือ</div><div className="mt-1 text-xl font-bold font-mono">{publicData?.statusSummary?.assessmentRejected || 0} ทีม</div></div>
          <div className={`rounded-xl border p-3 ${kiosk ? 'border-white/10 bg-[#0D1826]/90' : 'border-[#E2DFD5] bg-[#F7F6F2] dark:border-[#25354C] dark:bg-[#0B121C]'}`}><div className="font-semibold">ถอนตัว</div><div className="mt-1 text-xl font-bold font-mono">{publicData?.statusSummary?.withdrawn || 0} ทีม</div></div>
        </div>
      ) : null}
      <div className={`overflow-x-auto rounded-xl border ${kiosk ? 'border-white/10 bg-[#0D1826]/90' : 'border-[#E2DFD5] bg-white dark:border-[#25354C] dark:bg-[#131E2E]'}`}>
        <div className={`border-b px-4 py-3 text-sm font-bold ${kiosk ? 'border-white/10' : 'border-[#E2DFD5] dark:border-[#25354C]'}`}>สรุประดับมือที่เปิดรับสมัคร</div>
        <table className="w-full min-w-[650px] border-collapse text-left text-xs">
          <thead className={kiosk ? 'bg-white/5 text-white/65' : 'bg-[#F7F6F2] text-[#525C6B] dark:bg-[#0B121C] dark:text-[#9AA8BC]'}>
            <tr className="border-b border-current/10">
              <th className="px-4 py-3">ระดับมือ</th>
              <th className="px-4 py-3">ประเภท</th>
              <th className="px-4 py-3 text-right">สมัครแล้ว / เต็ม</th>
              <th className="px-4 py-3 text-right">คงเหลือ</th>
              <th className="px-4 py-3 text-center">สถานะ</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-current/10">
            {publicRegistrationRows.map((row) => (
              <tr key={row.key}>
                <td className="px-4 py-3 font-semibold">{row.divisionName}</td>
                <td className="px-4 py-3">{row.format === 'doubles' ? 'คู่' : 'เดี่ยว'}</td>
                <td className="px-4 py-3 text-right font-mono font-bold tabular-nums">{row.registered} / {row.unlimited ? 'ไม่จำกัด' : row.quota}</td>
                <td className="px-4 py-3 text-right font-mono tabular-nums">{row.unlimited ? 'ไม่จำกัด' : row.remaining}</td>
                <td className="px-4 py-3 text-center">
                  <span className={`inline-flex rounded-full px-2.5 py-1 text-[10px] font-bold ${row.full ? 'bg-[#FEE2E2] text-[#B91C1C] dark:bg-[#3A1518] dark:text-[#FCA5A5]' : 'bg-[#DCFCE7] text-[#166534] dark:bg-[#123321] dark:text-[#86EFAC]'}`}>
                    {row.full ? 'เต็ม' : 'เปิดรับสมัคร'}
                  </span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {rosterRows.length > 0 && <div ref={rosterTableRef} className="scroll-mt-4">
        <PaginationBar
          page={safeRosterPage}
          pageSize={rosterPageSize}
          totalItems={rosterRows.length}
          itemLabel="คน"
          onPageChange={setRosterPage}
          onPageSizeChange={setRosterPageSize}
        />
      </div>}
      {rosterRows.length === 0 ? (
        <EmptyStateCard title="ยังไม่มีรายชื่อนักกีฬาในระดับนี้" description="รายชื่อจะแสดงหลังผู้จัดอนุมัติใบสมัคร" />
      ) : (
        <div className={`overflow-x-auto rounded-xl border ${kiosk ? 'border-white/10 bg-[#0D1826]/90' : 'border-[#E2DFD5] bg-white dark:border-[#25354C] dark:bg-[#131E2E]'}`}>
          <table className="w-full min-w-[1160px] border-collapse text-left text-xs">
            <thead className={kiosk ? 'bg-white/5 text-white/65' : 'bg-[#F7F6F2] text-[#525C6B] dark:bg-[#0B121C] dark:text-[#9AA8BC]'}>
              <tr className="border-b border-current/10">
                <th className="w-12 px-3 py-3 text-center">#</th>
                <th className="w-20 px-3 py-3">รูป</th>
                <th className="px-3 py-3">ชื่อ–นามสกุล</th>
                <th className="px-3 py-3">ชื่อเล่น</th>
                <th className="px-3 py-3">ทีม</th>
                <th className="px-3 py-3">ระดับมือ / ประเภท</th>
                <th className="px-3 py-3 text-center">อายุ</th>
                <th className="px-3 py-3">สโมสร</th>
                <th className="px-3 py-3">จังหวัด</th>
                <th className="px-3 py-3">สถานะ</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-current/10">
              {visibleRosterRows.map(({ team, player, playerIndex }, rowIndex) => {
                const division = activeTournament.divisions.find((item) => item.id === team.divisionId);
                const athleteName = `${player.firstName} ${player.lastName}`.trim();
                return (
                  <tr key={`${team.id}-${playerIndex}`} className={kiosk ? 'hover:bg-white/5' : 'hover:bg-[#FAF9F6] dark:hover:bg-[#172235]'}>
                    <td className="px-3 py-3 text-center font-mono tabular-nums">{rosterOffset + rowIndex + 1}</td>
                    <td className="px-3 py-3">
                      {player.photoUrl ? (
                        <button type="button" onClick={() => setRosterImagePreview({ url: player.photoUrl!, alt: athleteName })} className="group relative block" title="กดดูรูปขนาดใหญ่">
                          <ListImage src={player.photoUrl} alt={athleteName} loading="lazy" className="h-12 w-12 rounded-lg border border-current/15 object-cover transition group-hover:scale-105" />
                          <span className="sr-only">ดูรูป {athleteName}</span>
                        </button>
                      ) : (
                        <div className="flex h-12 w-12 items-center justify-center rounded-lg border border-dashed border-current/25"><Users className="h-4 w-4 opacity-60" /></div>
                      )}
                    </td>
                    <td className="px-3 py-3 font-bold">{athleteName || '-'}</td>
                    <td className="px-3 py-3">{player.nickname || '-'}</td>
                    <td className="px-3 py-3">
                      <div className="flex min-w-[150px] items-center gap-2">
                        {team.teamLogoUrl ? (
                          <button type="button" onClick={() => setRosterImagePreview({ url: team.teamLogoUrl!, alt: `โลโก้ ${team.teamName}` })} title="กดดูโลโก้ขนาดใหญ่">
                            <ListImage src={team.teamLogoUrl} alt={`โลโก้ ${team.teamName}`} loading="lazy" className="h-8 w-8 rounded-lg border border-current/15 object-cover" />
                          </button>
                        ) : <TeamLogoBadge teamName={team.teamName} size="xs" />}
                        <div><div className="font-semibold">{team.teamName}</div>{team.waitingList && <span className="text-[10px] font-bold text-[#B7791F]">Waiting List</span>}</div>
                      </div>
                    </td>
                    <td className="px-3 py-3">{division?.nameTh || team.divisionId}<div className={kiosk ? 'text-white/55' : 'text-[#667085] dark:text-[#9AA8BC]'}>{team.format === 'doubles' ? 'ประเภทคู่' : 'ประเภทเดี่ยว'}</div></td>
                    <td className="px-3 py-3 text-center font-mono">{player.age ?? '-'}</td>
                    <td className="px-3 py-3">{player.club || '-'}</td>
                    <td className="px-3 py-3">{player.province || '-'}</td>
                    <td className="px-3 py-3"><StatusIndicator {...publicStatusMeta(team.publicStatus)} compact /></td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
      {rosterLastPage > 1 && <PaginationBar
        page={safeRosterPage}
        pageSize={rosterPageSize}
        totalItems={rosterRows.length}
        itemLabel="คน"
        onPageChange={(page) => {
          setRosterPage(page);
          rosterTableRef.current?.scrollIntoView({ block: 'start' });
        }}
      />}
      {rosterImagePreview && (
        <div className="fixed inset-0 z-[80] flex items-center justify-center bg-black/80 p-4" role="dialog" aria-modal="true" aria-label={rosterImagePreview.alt} onClick={() => setRosterImagePreview(null)}>
          <div className="relative max-h-[92vh] max-w-4xl" onClick={(event) => event.stopPropagation()}>
            <img src={rosterImagePreview.url} alt={rosterImagePreview.alt} className="max-h-[86vh] max-w-full rounded-2xl bg-white object-contain shadow-2xl" />
            <button type="button" onClick={() => setRosterImagePreview(null)} aria-label="ปิดรูป" className="absolute -right-2 -top-2 flex h-10 w-10 items-center justify-center rounded-full bg-white text-[#141D2B] shadow-lg"><X className="h-5 w-5" /></button>
            <div className="mt-2 text-center text-sm font-semibold text-white">{rosterImagePreview.alt}</div>
          </div>
        </div>
      )}
    </div>
  );

  const renderPublicRules = (kiosk = false) => (
    <div className={`space-y-4 ${kiosk ? 'relative z-10 flex-1 w-full max-w-5xl mx-auto p-4 sm:p-6 text-white' : ''}`}>
      <div><h2 className="text-base font-bold">กติกาและกรณีต่างๆ</h2><p className={`mt-1 text-xs ${kiosk ? 'text-white/60' : 'text-[#667085] dark:text-[#9AA8BC]'}`}>ประกาศจากผู้จัดรายการ กรุณาตรวจสอบก่อนลงแข่งขัน</p></div>
      <section className={`rounded-xl border p-5 ${kiosk ? 'border-white/10 bg-[#0D1826]/90' : 'border-[#E2DFD5] bg-white dark:border-[#25354C] dark:bg-[#131E2E]'}`}><h3 className="font-bold">ระเบียบการแข่งขัน</h3><div className={`mt-3 whitespace-pre-wrap text-sm leading-7 ${kiosk ? 'text-white/75' : 'text-[#334155] dark:text-[#C7D2E3]'}`}>{activeTournament.rulesText?.trim() || 'ผู้จัดยังไม่ได้ระบุกติกาเพิ่มเติม'}</div></section>
      <section className={`rounded-xl border p-5 ${kiosk ? 'border-white/10 bg-[#0D1826]/90' : 'border-[#E2DFD5] bg-white dark:border-[#25354C] dark:bg-[#131E2E]'}`}><h3 className="font-bold">กรณีพิเศษและแนวทางตัดสิน</h3><div className={`mt-3 whitespace-pre-wrap text-sm leading-7 ${kiosk ? 'text-white/75' : 'text-[#334155] dark:text-[#C7D2E3]'}`}>{activeTournament.competitionCasesText?.trim() || 'ผู้จัดยังไม่ได้ระบุกรณีพิเศษเพิ่มเติม'}</div></section>
    </div>
  );

  // =========================================================================
  // STANDALONE CHROMELESS PWA KIOSK MODE (Zero logos, zero checkboxes/filters)
  // =========================================================================
  if (isPublicKiosk) {
    const kioskLiveMatches = allMatches.filter((m) => m.status === 'live' || m.status === 'interval');
    const kioskUpcomingMatches = allMatches
      .filter((m) => m.status === 'scheduled' || m.status === 'calling')
      .slice(0, Math.max(nextLimit, 6));
    const kioskFinishedMatches = allMatches
      .filter(isPublicCompletedMatch)
      .slice(0, 6);
    const kioskFocusedMatch =
      allMatches.find((m) => m.id === focusMatchId) || kioskLiveMatches[0] || allMatches[0];
    const kioskBracketDivId = bracketDivId;
    const kioskBracketMatches = allMatches.filter((m) => m.divisionId === kioskBracketDivId);

    const renderSetsPips = (m: MatchRecord, side: 'A' | 'B') => {
      const won = m.sets.filter((s) => s.winner === side).length;
      const totalNeeded = 2;
      return (
        <span className="inline-flex items-center gap-1" aria-label={`ชนะ ${won} เซต`}>
          {Array.from({ length: totalNeeded }).map((_, i) => (
            <span
              key={i}
              className={`w-2.5 h-2.5 rounded-xs transition-colors duration-300 ${
                i < won ? 'bg-[#229A6B]' : 'bg-white/15'
              }`}
            />
          ))}
        </span>
      );
    };

    return (
      <div className={`relative w-full bg-[#070E17] text-[#F3F5F8] overflow-x-hidden flex flex-col pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)] ${tab === 'venue' ? 'h-[100dvh] overflow-y-hidden' : 'min-h-[100dvh]'}`}>
        {/* Subtle Architectural Court Lines Backdrop */}
        <svg
          aria-hidden="true"
          className="pointer-events-none fixed inset-0 w-full h-full opacity-[0.04]"
          viewBox="0 0 1200 720"
          preserveAspectRatio="xMidYMid slice"
        >
          <rect x="80" y="60" width="1040" height="600" fill="none" stroke="currentColor" strokeWidth="2" />
          <line x1="600" y1="60" x2="600" y2="660" stroke="currentColor" strokeWidth="2" strokeDasharray="8 8" />
          <line x1="410" y1="60" x2="410" y2="660" stroke="currentColor" strokeWidth="1.5" />
          <line x1="790" y1="60" x2="790" y2="660" stroke="currentColor" strokeWidth="1.5" />
          <line x1="80" y1="115" x2="1120" y2="115" stroke="currentColor" strokeWidth="1.5" />
          <line x1="80" y1="605" x2="1120" y2="605" stroke="currentColor" strokeWidth="1.5" />
          <line x1="150" y1="60" x2="150" y2="660" stroke="currentColor" strokeWidth="1.5" />
          <line x1="1050" y1="60" x2="1050" y2="660" stroke="currentColor" strokeWidth="1.5" />
          <line x1="80" y1="360" x2="410" y2="360" stroke="currentColor" strokeWidth="1.5" />
          <line x1="790" y1="360" x2="1120" y2="360" stroke="currentColor" strokeWidth="1.5" />
        </svg>

        {activeTournament.emergencyPaused && (
          <div className="relative z-10 px-4 pt-4">
            <EmergencyPauseBanner reason={activeTournament.emergencyReason} />
          </div>
        )}

        {tab === 'detail' && renderPublicDetail(true)}

        {/* KIOSK 1: MATCH CENTER */}
        {tab === 'center' && (
          <div className="relative z-10 flex-1 w-full max-w-7xl mx-auto p-4 sm:p-6 lg:p-8 flex flex-col gap-6">
            {/* Live Matches Broadcast Grid */}
            <section className="space-y-3.5">
              <div className="flex items-center justify-between border-b border-white/10 pb-2.5">
                <h2 className="text-base sm:text-lg font-bold tracking-tight text-white">
                  กำลังแข่งขันสด ({kioskLiveMatches.length})
                </h2>
                <span className="text-xs font-mono text-white/60 tabular-nums">
                  {publicSseConnected ? 'LIVE SYNC' : 'RECONNECTING'}
                </span>
              </div>

              {kioskLiveMatches.length === 0 ? (
                <div className="rounded-2xl border border-white/10 bg-[#0D1826]/90 p-10 text-center text-sm text-white/60 lm-card-enter">
                  ขณะนี้ยังไม่มีคู่ที่กำลังแข่งขัน
                </div>
              ) : (
                <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
                  {kioskLiveMatches.map((m, idx) => {
                    const activeSet = m.sets[m.currentSet - 1] || { scoreA: 0, scoreB: 0 };
                    const courtName =
                      activeTournament.courts.find((c) => c.id === m.courtId)?.name || m.courtId || '';
                    const divName =
                      activeTournament.divisions.find((d) => d.id === m.divisionId)?.nameTh || '';
                    return (
                      <button
                        key={m.id}
                        type="button"
                        onClick={() => {
                          setFocusMatchId(m.id);
                          setTab('live');
                        }}
                        style={{ animationDelay: `${idx * 65}ms` }}
                        className="lm-card-enter text-left rounded-2xl bg-[#0D1826]/95 border border-white/10 hover:border-[#229A6B]/70 transition-colors overflow-hidden flex flex-col justify-between"
                      >
                        <div className="h-[2px] w-full bg-[#229A6B] lm-serve-breath" />
                        <div className="p-5 space-y-4">
                          <div className="flex items-center justify-between gap-2 text-xs text-white/65">
                            <span className="truncate font-medium">
                              {courtName} · {tournamentMatchLabel(m, showCode)} · {divName}
                            </span>
                            <span className="font-mono font-semibold text-[#4ADE80] shrink-0">
                              เซต {m.currentSet}
                            </span>
                          </div>

                          <div className="space-y-3">
                            <div
                              className={`flex items-center justify-between gap-3 px-3 py-2 rounded-xl transition-colors duration-300 ${
                                m.servingTeam === 'A' ? 'bg-white/[0.05]' : ''
                              }`}
                            >
                              <div className="min-w-0 flex items-center gap-2.5">
                                <span
                                  className={`w-1 h-5 rounded-full transition-opacity duration-300 ${
                                    m.servingTeam === 'A' ? 'bg-[#EAB308] opacity-100' : 'opacity-0'
                                  }`}
                                />
                                <TeamLogoBadge
                                  teamName={tournamentTeamLabel(m, 'A', showCode)}
                                  logoUrl={getTeamLogo(m.teamAId, m.teamAName)}
                                  size="md"
                                  highlight={m.servingTeam === 'A'}
                                />
                                <div className="min-w-0">
                                  <div className="text-base font-bold text-white truncate">
                                    {tournamentTeamLabel(m, 'A', showCode)}
                                  </div>
                                  <div className="mt-0.5 flex items-center gap-2">
                                    {renderSetsPips(m, 'A')}
                                    {m.servingTeam === 'A' && (
                                      <span className="text-[11px] font-semibold text-[#FACC15]">
                                        เสิร์ฟ
                                      </span>
                                    )}
                                  </div>
                                </div>
                              </div>
                              <span
                                key={`c-a-${m.id}-${activeSet.scoreA}`}
                                className="lm-score-pop text-4xl font-extrabold font-mono tabular-nums text-[#4ADE80] shrink-0"
                              >
                                {activeSet.scoreA}
                              </span>
                            </div>

                            <div
                              className={`flex items-center justify-between gap-3 px-3 py-2 rounded-xl transition-colors duration-300 ${
                                m.servingTeam === 'B' ? 'bg-white/[0.05]' : ''
                              }`}
                            >
                              <div className="min-w-0 flex items-center gap-2.5">
                                <span
                                  className={`w-1 h-5 rounded-full transition-opacity duration-300 ${
                                    m.servingTeam === 'B' ? 'bg-[#EAB308] opacity-100' : 'opacity-0'
                                  }`}
                                />
                                <TeamLogoBadge
                                  teamName={tournamentTeamLabel(m, 'B', showCode)}
                                  logoUrl={getTeamLogo(m.teamBId, m.teamBName)}
                                  size="md"
                                  highlight={m.servingTeam === 'B'}
                                />
                                <div className="min-w-0">
                                  <div className="text-base font-bold text-white truncate">
                                    {tournamentTeamLabel(m, 'B', showCode)}
                                  </div>
                                  <div className="mt-0.5 flex items-center gap-2">
                                    {renderSetsPips(m, 'B')}
                                    {m.servingTeam === 'B' && (
                                      <span className="text-[11px] font-semibold text-[#FACC15]">
                                        เสิร์ฟ
                                      </span>
                                    )}
                                  </div>
                                </div>
                              </div>
                              <span
                                key={`c-b-${m.id}-${activeSet.scoreB}`}
                                className="lm-score-pop text-4xl font-extrabold font-mono tabular-nums text-white shrink-0"
                              >
                                {activeSet.scoreB}
                              </span>
                            </div>
                          </div>

                          <div className="pt-2 border-t border-white/10 flex items-center gap-3 text-[11px] font-mono text-white/55 tabular-nums">
                            {m.sets.map((s) => (
                              <span key={s.setNumber}>
                                S{s.setNumber}: {s.scoreA}-{s.scoreB}
                              </span>
                            ))}
                          </div>
                        </div>
                      </button>
                    );
                  })}
                </div>
              )}
            </section>

            {/* Bottom Architectural Panels: Upcoming & Finished */}
            <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
              <div className="lm-card-enter rounded-2xl border border-white/10 bg-[#0D1826]/90 p-5 space-y-3">
                <h3 className="text-sm font-bold text-white border-b border-white/10 pb-2.5">
                  คู่ถัดไป & เรียกนักกีฬา ({kioskUpcomingMatches.length})
                </h3>
                {kioskUpcomingMatches.length === 0 ? (
                  <p className="text-xs text-white/55 py-4 text-center">ไม่มีคู่รอแข่งขัน</p>
                ) : (
                  <div className="divide-y divide-white/10 text-xs">
                    {kioskUpcomingMatches.map((m) => (
                      <div key={m.id} className="py-3 flex items-center justify-between gap-3">
                        <div className="min-w-0 flex items-center gap-2.5">
                          <div className="flex -space-x-2 shrink-0">
                            <TeamLogoBadge
                              teamName={tournamentTeamLabel(m, 'A', showCode)}
                              logoUrl={getTeamLogo(m.teamAId, m.teamAName)}
                              size="sm"
                            />
                            <TeamLogoBadge
                              teamName={tournamentTeamLabel(m, 'B', showCode)}
                              logoUrl={getTeamLogo(m.teamBId, m.teamBName)}
                              size="sm"
                            />
                          </div>
                          <div className="min-w-0">
                            <div className="font-semibold text-sm text-white truncate">
                              {tournamentMatchLabel(m, showCode)} · {tournamentTeamLabel(m, 'A', showCode)} vs {tournamentTeamLabel(m, 'B', showCode)}
                            </div>
                            <div className="text-white/55 mt-0.5">
                              {activeTournament.courts.find((c) => c.id === m.courtId)?.name || 'รอจัดสนาม'} ·{' '}
                              {m.estimatedStart}
                            </div>
                          </div>
                        </div>
                        <span
                          className={`text-xs font-bold shrink-0 ${
                            m.status === 'calling' ? 'text-[#FACC15]' : 'text-white/65'
                          }`}
                        >
                          {m.status === 'calling' ? 'เรียกนักกีฬา' : 'รอแข่ง'}
                        </span>
                      </div>
                    ))}
                  </div>
                )}
              </div>

              <div className="lm-card-enter rounded-2xl border border-white/10 bg-[#0D1826]/90 p-5 space-y-3">
                <h3 className="text-sm font-bold text-white border-b border-white/10 pb-2.5">
                  ผลการแข่งขันล่าสุด ({kioskFinishedMatches.length})
                </h3>
                {kioskFinishedMatches.length === 0 ? (
                  <p className="text-xs text-white/55 py-4 text-center">ยังไม่มีคู่ที่แข่งจบ</p>
                ) : (
                  <div className="divide-y divide-white/10 text-xs">
                    {kioskFinishedMatches.map((m) => (
                      <div key={m.id} className="py-3 flex items-center justify-between gap-3">
                        <div className="min-w-0 flex items-center gap-2.5">
                          <div className="flex -space-x-2 shrink-0">
                            <TeamLogoBadge
                              teamName={tournamentTeamLabel(m, 'A', showCode)}
                              logoUrl={getTeamLogo(m.teamAId, m.teamAName)}
                              size="sm"
                            />
                            <TeamLogoBadge
                              teamName={tournamentTeamLabel(m, 'B', showCode)}
                              logoUrl={getTeamLogo(m.teamBId, m.teamBName)}
                              size="sm"
                            />
                          </div>
                          <div className="min-w-0">
                            <div className="font-semibold text-sm text-white truncate">
                              {tournamentMatchLabel(m, showCode)} · {tournamentTeamLabel(m, 'A', showCode)} vs {tournamentTeamLabel(m, 'B', showCode)}
                            </div>
                            <div className="text-[#4ADE80] mt-0.5 font-medium truncate">
                              {m.winner === 'draw'
                                ? 'ผลการแข่งขัน: เสมอ'
                                : `ชนะ: ${m.winner === 'A' ? m.teamAName : m.teamBName}`}
                            </div>
                          </div>
                        </div>
                        <span className="font-mono font-bold text-sm text-white tabular-nums shrink-0">
                          {m.sets.map((s) => `${s.scoreA}-${s.scoreB}`).join(' · ') || 'WO'}
                        </span>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </div>
          </div>
        )}

        {/* KIOSK 2: LIVE MATCH VIEW (Full-Viewport Broadcast Scoreboard) */}
        {tab === 'live' && kioskFocusedMatch && (() => {
          const curSet = kioskFocusedMatch.sets[kioskFocusedMatch.currentSet - 1] || {
            setNumber: kioskFocusedMatch.currentSet || 1,
            scoreA: 0,
            scoreB: 0,
          };
          const courtName =
            activeTournament.courts.find((c) => c.id === kioskFocusedMatch.courtId)?.name ||
            kioskFocusedMatch.courtId ||
            'สนามหลัก';
          const divName =
            activeTournament.divisions.find((d) => d.id === kioskFocusedMatch.divisionId)?.nameTh ||
            '';

          return (
            <div className="relative z-10 flex-1 w-full max-w-6xl mx-auto p-4 sm:p-8 lg:p-10 flex flex-col justify-between gap-6 lm-card-enter">
              {/* Top Quiet Metadata Line */}
              <div className="flex flex-wrap items-center justify-between gap-3 border-b border-white/10 pb-3 text-xs sm:text-sm text-white/75">
                <div className="font-medium truncate">
                  {courtName} · {tournamentMatchLabel(kioskFocusedMatch, showCode)} · {divName}
                </div>
                <div className="flex items-center gap-3 font-mono shrink-0">
                  <span className="text-[#4ADE80] font-semibold lm-serve-breath">
                    {kioskFocusedMatch.status === 'live' ? 'LIVE' : kioskFocusedMatch.status.toUpperCase()}
                  </span>
                  <span className="text-white/30">|</span>
                  <span>เซตที่ {kioskFocusedMatch.currentSet}</span>
                </div>
              </div>

              {/* Monumental Arena Scoreboard */}
              <div className="rounded-3xl bg-[#0C1725]/95 border border-white/10 p-6 sm:p-10 lg:p-12 shadow-2xl space-y-8">
                <div className="grid grid-cols-1 md:grid-cols-[1fr_auto_1fr] items-center gap-8 text-center">
                  {/* Team A */}
                  <div className="space-y-3 min-w-0 flex flex-col items-center">
                    <TeamLogoBadge
                      teamName={tournamentTeamLabel(kioskFocusedMatch, 'A', showCode)}
                      logoUrl={getTeamLogo(kioskFocusedMatch.teamAId, kioskFocusedMatch.teamAName)}
                      size="xl"
                      highlight={kioskFocusedMatch.servingTeam === 'A'}
                    />
                    <div className="flex justify-center">{renderSetsPips(kioskFocusedMatch, 'A')}</div>
                    <h2 className="w-full text-2xl sm:text-3xl lg:text-4xl font-bold text-white tracking-tight truncate">
                      {tournamentTeamLabel(kioskFocusedMatch, 'A', showCode)}
                    </h2>
                    <div className="w-full text-xs sm:text-sm text-white/60 truncate">
                      {kioskFocusedMatch.teamAPlayers.join(' / ')}
                    </div>
                    <div
                      className={`h-0.5 w-20 mx-auto rounded-full transition-all duration-300 ${
                        kioskFocusedMatch.servingTeam === 'A'
                          ? 'bg-[#EAB308] opacity-100 scale-x-100'
                          : 'bg-white/10 opacity-0 scale-x-50'
                      }`}
                    />
                    <div className="h-5 text-xs font-bold text-[#FACC15]">
                      {kioskFocusedMatch.servingTeam === 'A' ? 'กำลังเสิร์ฟ' : ''}
                    </div>
                  </div>

                  {/* Center Giant Tabular Score */}
                  <div className="flex items-center justify-center gap-5 sm:gap-8">
                    <div
                      key={`live-a-${curSet.scoreA}`}
                      className="lm-score-pop text-7xl sm:text-8xl lg:text-[9.5rem] font-extrabold font-mono tabular-nums leading-none text-[#FACC15]"
                    >
                      {curSet.scoreA}
                    </div>
                    <div className="text-3xl sm:text-5xl font-mono text-white/25 select-none">:</div>
                    <div
                      key={`live-b-${curSet.scoreB}`}
                      className="lm-score-pop text-7xl sm:text-8xl lg:text-[9.5rem] font-extrabold font-mono tabular-nums leading-none text-white"
                    >
                      {curSet.scoreB}
                    </div>
                  </div>

                  {/* Team B */}
                  <div className="space-y-3 min-w-0 flex flex-col items-center">
                    <TeamLogoBadge
                      teamName={tournamentTeamLabel(kioskFocusedMatch, 'B', showCode)}
                      logoUrl={getTeamLogo(kioskFocusedMatch.teamBId, kioskFocusedMatch.teamBName)}
                      size="xl"
                      highlight={kioskFocusedMatch.servingTeam === 'B'}
                    />
                    <div className="flex justify-center">{renderSetsPips(kioskFocusedMatch, 'B')}</div>
                    <h2 className="w-full text-2xl sm:text-3xl lg:text-4xl font-bold text-white tracking-tight truncate">
                      {tournamentTeamLabel(kioskFocusedMatch, 'B', showCode)}
                    </h2>
                    <div className="w-full text-xs sm:text-sm text-white/60 truncate">
                      {kioskFocusedMatch.teamBPlayers.join(' / ')}
                    </div>
                    <div
                      className={`h-0.5 w-20 mx-auto rounded-full transition-all duration-300 ${
                        kioskFocusedMatch.servingTeam === 'B'
                          ? 'bg-[#EAB308] opacity-100 scale-x-100'
                          : 'bg-white/10 opacity-0 scale-x-50'
                      }`}
                    />
                    <div className="h-5 text-xs font-bold text-[#FACC15]">
                      {kioskFocusedMatch.servingTeam === 'B' ? 'กำลังเสิร์ฟ' : ''}
                    </div>
                  </div>
                </div>

                {/* Set-by-Set Ledger Strip */}
                <div className="pt-5 border-t border-white/10 flex flex-wrap items-center justify-center gap-6 sm:gap-10 text-xs sm:text-sm font-mono tabular-nums text-white/75">
                  {kioskFocusedMatch.sets.map((s) => (
                    <div key={s.setNumber} className="flex items-center gap-2">
                      <span className="text-white/45">SET {s.setNumber}</span>
                      <span className="font-bold text-white">
                        {s.scoreA} – {s.scoreB}
                      </span>
                    </div>
                  ))}
                </div>
              </div>

              {/* Quiet Recent Momentum Strip */}
              <div className="rounded-2xl border border-white/10 bg-[#0D1826]/85 px-5 py-3.5 space-y-2">
                <div className="text-xs font-semibold text-white/55">เหตุการณ์ล่าสุด</div>
                {kioskFocusedMatch.timeline.length === 0 ? (
                  <div className="text-xs text-white/45">รออัปเดตคะแนนจากสนาม...</div>
                ) : (
                  <div className="divide-y divide-white/10 text-xs">
                    {kioskFocusedMatch.timeline.slice(0, 4).map((ev) => (
                      <div key={ev.id} className="py-2 flex items-center justify-between gap-3">
                        <span className="truncate text-white/90">
                          <strong className="font-mono text-[#4ADE80] mr-2">S{ev.setNumber}</strong>
                          {ev.detail || ev.type}
                        </span>
                        <span className="font-mono tabular-nums text-white/55 shrink-0">
                          {ev.scoreSnapshot} · {ev.timestamp}
                        </span>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </div>
          );
        })()}
        {tab === 'live' && !kioskFocusedMatch && (
          <div className="relative z-10 flex-1 w-full max-w-4xl mx-auto p-6 flex items-center justify-center">
            <div className="lm-card-enter w-full rounded-3xl border border-white/10 bg-[#0D1826]/90 p-12 text-center space-y-2">
              <div className="text-lg font-bold text-white">ยังไม่มีแมตช์ในระบบ</div>
              <div className="text-sm text-white/60">หน้าจอจะอัปเดตคะแนนสดให้อัตโนมัติเมื่อเริ่มการแข่งขัน</div>
            </div>
          </div>
        )}

        {tab === 'players' && (publicData?.rosterComplete === false ? renderRosterStatus() : renderPublicPlayers(true))}
        {tab === 'rules' && renderPublicRules(true)}

        {/* KIOSK 3: BRACKET VIEW (Zero filters, full-viewport pan/zoom canvas) */}
        {tab === 'bracket' && (
          <div className="relative z-10 flex-1 w-full p-3 sm:p-5 flex flex-col gap-3">
            <div className="flex justify-end">
              <label className="flex items-center gap-2 text-xs font-semibold text-white/70">
                <span>ระดับมือ</span>
                <select
                  value={kioskBracketDivId}
                  onChange={(event) => selectBracketDivision(event.target.value)}
                  className="min-h-[42px] max-w-[240px] rounded-lg border border-white/15 bg-[#0D1826] px-3 text-sm font-semibold text-white"
                >
                  {enabledDivisions.map((division) => (
                    <option key={division.id} value={division.id}>{division.nameTh}</option>
                  ))}
                </select>
              </label>
            </div>
            <PlacementAwareKnockoutBrackets showMatchCode={showCode}
              kioskMode
              matches={kioskBracketMatches}
              teamLogos={teamLogos}
              title={`สายการแข่งขัน — ${
                activeTournament.divisions.find((d) => d.id === kioskBracketDivId)?.nameTh || ''
              }`}
            />
          </div>
        )}

        {/* KIOSK 4: VENUE DISPLAY (TV / Big Screen — Zero checkboxes, smooth auto-rotate) */}
        {tab === 'venue' && (
          <div className="relative z-10 mx-auto flex min-h-0 w-full max-w-[1920px] flex-1 flex-col gap-3 overflow-hidden p-3 sm:p-4 lg:p-5">
            {/* Subtle top 8-second cycle sweep bar */}
            <div className="space-y-2">
              {tvAutoRotate && <div className="h-[2px] w-full bg-white/10 overflow-hidden rounded-full">
                <div
                  key={`sweep-${tvSlide}-${tvCourtPage}-${tvQueuePage}`}
                  className="lm-progress-sweep h-full w-full bg-[#229A6B]"
                />
              </div>}
              <div className="flex items-center justify-between text-xs sm:text-sm text-white/70">
                <span className="font-semibold text-white">
                  {tvSlide === 'courts' ? 'คะแนนสดทุกสนาม' : 'คิวคู่ถัดไป & เรียกนักกีฬา'}
                </span>
                {renderVenueControls()}
              </div>
            </div>

            {tvSlide === 'courts' ? (
              <div
                key="slide-courts"
                className="lm-slide-crossfade grid min-h-0 flex-1 auto-rows-fr grid-cols-1 gap-3 overflow-hidden sm:grid-cols-2 lg:gap-4"
              >
                {visibleTvCourts.map((c, idx) => {
                  const m = allMatches.find(
                    (item) =>
                      item.courtId === c.id && (item.status === 'live' || item.status === 'interval')
                  );
                  const nextForCourt = venueQueue.find(
                    (item) =>
                      item.courtId === c.id &&
                      (item.status === 'calling' || item.status === 'scheduled')
                  );
                  const activeSet = m?.sets[m.currentSet - 1];
                  return (
                    <div
                      key={c.id}
                      style={{ animationDelay: `${idx * 55}ms` }}
                      className="lm-card-enter flex min-h-0 flex-col gap-2 overflow-hidden rounded-2xl border border-white/10 bg-[#0D1826]/95 p-3 sm:p-4 lg:p-5"
                    >
                      <div className="flex shrink-0 items-center justify-between gap-2 border-b border-white/10 pb-2.5 lg:pb-3">
                        <span className="text-lg font-bold text-[#FACC15] sm:text-xl lg:text-2xl">
                          {c.name}
                        </span>
                        <span className="text-xs font-mono text-white/70 lg:text-sm">
                          {m ? `${tournamentMatchLabel(m, showCode)} · เซต ${m.currentSet}` : 'สนามว่าง'}
                        </span>
                      </div>

                      {m ? (
                        <div className="flex min-h-0 flex-1 flex-col justify-center gap-2.5 md:gap-3 lg:gap-4">
                          <div className={`flex min-h-0 items-center justify-between gap-3 rounded-xl px-2 py-2 transition-colors md:px-3 lg:px-4 lg:py-3 ${m.servingTeam === 'A' ? 'bg-[#EAB308]/[0.07]' : 'bg-white/[0.025]'}`}>
                            <div className="flex min-w-0 flex-1 items-center gap-2.5 md:gap-3">
                              <span
                                className={`h-8 w-1.5 shrink-0 rounded-full lg:h-10 ${
                                  m.servingTeam === 'A' ? 'bg-[#EAB308]' : 'bg-transparent'
                                }`}
                              />
                              <TeamLogoBadge
                                teamName={tournamentTeamLabel(m, 'A', showCode)}
                                logoUrl={getTeamLogo(m.teamAId, m.teamAName)}
                                size="md"
                                highlight={m.servingTeam === 'A'}
                                className="md:h-14 md:w-14 lg:h-16 lg:w-16 lg:rounded-2xl"
                              />
                              <div className="min-w-0 flex-1">
                                <div className="truncate text-lg font-bold text-white sm:text-xl lg:text-2xl">{tournamentTeamLabel(m, 'A', showCode)}</div>
                                <VenuePlayerPortraits
                                  players={getTeamPlayers(m.teamAId, m.teamAName)}
                                  fallbackNames={m.teamAPlayers}
                                />
                              </div>
                            </div>
                            <span
                              key={`tv-a-${m.id}-${activeSet?.scoreA ?? 0}`}
                              className="lm-score-pop shrink-0 font-mono text-4xl font-extrabold tabular-nums text-[#4ADE80] sm:text-5xl lg:text-6xl"
                            >
                              {activeSet?.scoreA ?? 0}
                            </span>
                          </div>

                          <div className={`flex min-h-0 items-center justify-between gap-3 rounded-xl px-2 py-2 transition-colors md:px-3 lg:px-4 lg:py-3 ${m.servingTeam === 'B' ? 'bg-[#EAB308]/[0.07]' : 'bg-white/[0.025]'}`}>
                            <div className="flex min-w-0 flex-1 items-center gap-2.5 md:gap-3">
                              <span
                                className={`h-8 w-1.5 shrink-0 rounded-full lg:h-10 ${
                                  m.servingTeam === 'B' ? 'bg-[#EAB308]' : 'bg-transparent'
                                }`}
                              />
                              <TeamLogoBadge
                                teamName={tournamentTeamLabel(m, 'B', showCode)}
                                logoUrl={getTeamLogo(m.teamBId, m.teamBName)}
                                size="md"
                                highlight={m.servingTeam === 'B'}
                                className="md:h-14 md:w-14 lg:h-16 lg:w-16 lg:rounded-2xl"
                              />
                              <div className="min-w-0 flex-1">
                                <div className="truncate text-lg font-bold text-white sm:text-xl lg:text-2xl">{tournamentTeamLabel(m, 'B', showCode)}</div>
                                <VenuePlayerPortraits
                                  players={getTeamPlayers(m.teamBId, m.teamBName)}
                                  fallbackNames={m.teamBPlayers}
                                />
                              </div>
                            </div>
                            <span
                              key={`tv-b-${m.id}-${activeSet?.scoreB ?? 0}`}
                              className="lm-score-pop shrink-0 font-mono text-4xl font-extrabold tabular-nums text-white sm:text-5xl lg:text-6xl"
                            >
                              {activeSet?.scoreB ?? 0}
                            </span>
                          </div>
                        </div>
                      ) : nextForCourt ? (
                        <div className="flex min-h-0 flex-1 flex-col items-center justify-center gap-2 text-center md:gap-3">
                          <div className="text-xs font-semibold text-[#FACC15] lg:text-sm">คู่ถัดไปในสนามนี้</div>
                          <div className="flex items-center justify-center gap-2 md:gap-4">
                            <TeamLogoBadge
                              teamName={tournamentTeamLabel(nextForCourt, 'A', showCode)}
                              logoUrl={getTeamLogo(nextForCourt.teamAId, nextForCourt.teamAName)}
                              size="sm"
                              className="md:h-14 md:w-14 lg:h-16 lg:w-16"
                            />
                            <span className="text-xs text-white/45">VS</span>
                            <TeamLogoBadge
                              teamName={tournamentTeamLabel(nextForCourt, 'B', showCode)}
                              logoUrl={getTeamLogo(nextForCourt.teamBId, nextForCourt.teamBName)}
                              size="sm"
                              className="md:h-14 md:w-14 lg:h-16 lg:w-16"
                            />
                          </div>
                          <div className="text-base font-bold text-white md:text-lg lg:text-xl">
                            {tournamentTeamLabel(nextForCourt, 'A', showCode)} vs {tournamentTeamLabel(nextForCourt, 'B', showCode)}
                          </div>
                          <div className="text-xs font-mono text-white/55">
                            {tournamentMatchLabel(nextForCourt, showCode)} · {nextForCourt.estimatedStart}
                          </div>
                        </div>
                      ) : (
                        <div className="flex min-h-0 flex-1 flex-col items-center justify-center gap-2 text-center text-sm text-white/45">
                          <Activity className="h-8 w-8 text-white/20 lg:h-10 lg:w-10" />
                          <span className="lg:text-base">เตรียมความพร้อมคู่ถัดไป</span>
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            ) : (
              <div
                key="slide-queue"
                className="lm-slide-crossfade min-h-0 flex-1 overflow-hidden rounded-2xl bg-[#0D1826]/95 border border-white/10 p-4 sm:p-5 space-y-3"
              >
                <div className="flex items-center gap-2.5 text-lg sm:text-xl font-bold text-[#FACC15] border-b border-white/10 pb-3">
                  <Megaphone className="w-5 h-5" />
                  <span>ประกาศเรียกนักกีฬา & คู่ถัดไป ({venueQueue.length} คู่)</span>
                </div>
                {venueQueue.length === 0 ? (
                  <div className="py-12 text-center text-sm text-white/55">
                    ยังไม่มีคู่ในคิวขึ้นจอ
                  </div>
                ) : (
                  <div className="divide-y divide-white/10">
                    {visibleVenueQueue.map((m, idx) => (
                      <div
                        key={m.id}
                        style={{ animationDelay: `${idx * 45}ms` }}
                        className="lm-card-enter py-2 flex items-center justify-between gap-4"
                      >
                        <div className="min-w-0 flex items-center gap-3">
                          <div className="flex -space-x-2 shrink-0">
                            <TeamLogoBadge
                              teamName={tournamentTeamLabel(m, 'A', showCode)}
                              logoUrl={getTeamLogo(m.teamAId, m.teamAName)}
                              size="sm"
                            />
                            <TeamLogoBadge
                              teamName={tournamentTeamLabel(m, 'B', showCode)}
                              logoUrl={getTeamLogo(m.teamBId, m.teamBName)}
                              size="sm"
                            />
                          </div>
                          <div className="min-w-0">
                            <div className="text-base sm:text-lg font-bold text-white truncate">
                              {tvQueuePage * tvQueuePageSize + idx + 1}. {tournamentMatchLabel(m, showCode)} · {tournamentTeamLabel(m, 'A', showCode)} vs {tournamentTeamLabel(m, 'B', showCode)}
                            </div>
                            <div className="text-xs sm:text-sm text-white/60 mt-0.5">
                              {activeTournament.courts.find((c) => c.id === m.courtId)?.name || 'รอจัดสนาม'} ·{' '}
                              เวลาคาดการณ์ {m.estimatedStart}
                            </div>
                          </div>
                        </div>
                        <span
                          className={`px-3.5 py-1.5 rounded-lg text-xs font-bold shrink-0 ${
                            m.status === 'calling'
                              ? 'bg-[#EAB308] text-[#142642]'
                              : 'bg-white/10 text-white'
                          }`}
                        >
                          {m.status === 'calling' ? 'ขอเชิญลงสนามด่วน' : ['live', 'interval', 'suspended', 'awaiting_confirmation'].includes(m.status) ? 'กำลังแข่งขัน' : 'เตรียมตัว'}
                        </span>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            )}
          </div>
        )}
      </div>
    );
  }

  return (
    <div className="w-full px-4 sm:px-6 lg:px-8 py-5 space-y-5">
      {/* Public Banner & Tabs (Embedded Portal View) */}
      <div className="rounded-xl overflow-hidden border border-[#E2DFD5] dark:border-[#25354C] bg-white dark:bg-[#131E2E]">
        <div className="relative h-36 sm:h-44 w-full overflow-hidden bg-[#142642]">
          <img
            src={activeTournament.bannerUrl}
            alt={activeTournament.name}
            referrerPolicy="no-referrer"
            className="w-full h-full object-cover opacity-55"
          />
          <div className="absolute inset-0 bg-gradient-to-t from-black/85 via-black/40 to-transparent" />
          <div className="absolute bottom-4 left-4 right-4 flex flex-col sm:flex-row sm:items-end justify-between gap-2 text-white">
            <div className="flex items-center gap-3">
              <img
                src={activeTournament.emblemUrl}
                alt="โลโก้รายการ"
                referrerPolicy="no-referrer"
                className="w-12 h-12 rounded-xl object-cover border border-white/30 shrink-0"
              />
              <div>
                <div className="text-xs opacity-90">
                  Public Live Score · {activeTournament.venue}
                </div>
                <h1 className="text-lg sm:text-xl font-bold">{activeTournament.name}</h1>
              </div>
            </div>
            <div className="flex items-center gap-2 text-xs">
              <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-black/50 border border-white/20">
                <span
                  className={`w-2 h-2 rounded-full ${
                    publicSseConnected ? 'bg-[#4ADE80]' : 'bg-[#FACC15]'
                  }`}
                />
                <span>{publicSseConnected ? 'ซิงค์คะแนนสดอัตโนมัติ' : 'กำลังเชื่อมต่อ'}</span>
              </span>
            </div>
          </div>
        </div>

        {/* Navigation Tabs + Per-Tab Standalone PWA Button */}
        <div className="px-4 py-2.5 flex flex-col items-stretch gap-3 border-t border-[#E2DFD5] dark:border-[#25354C] xl:flex-row xl:items-center xl:justify-between">
          <div className="public-tab-scroll flex max-w-full flex-nowrap gap-1.5 overflow-x-auto pb-2">
            {[
              { id: 'detail' as const, label: 'รายละเอียดรายการ', icon: <BookOpen className="w-4 h-4" /> },
              { id: 'center' as const, label: 'Match Center', icon: <Activity className="w-4 h-4" /> },
              { id: 'live' as const, label: 'Live Match View', icon: <Monitor className="w-4 h-4" /> },
              { id: 'bracket' as const, label: 'Bracket View', icon: <GitBranch className="w-4 h-4" /> },
              { id: 'venue' as const, label: 'Venue Display (TV)', icon: <Tv className="w-4 h-4" /> },
              { id: 'players' as const, label: 'รายชื่อนักกีฬา', icon: <Users className="w-4 h-4" /> },
              { id: 'rules' as const, label: 'กติกา & กรณีต่างๆ', icon: <BookOpen className="w-4 h-4" /> },
            ].map((t) => (
              <button
                key={t.id}
                onClick={() => {
                  setTab(t.id);
                  setPublicInitialTab(t.id);
                }}
                className={`min-h-[40px] shrink-0 px-3.5 py-2 rounded-lg text-xs font-semibold inline-flex items-center gap-1.5 ${
                  tab === t.id
                    ? 'bg-[#156143] text-white'
                    : 'bg-[#F7F6F2] dark:bg-[#0B121C] text-[#141D2B] dark:text-[#F3F5F8] hover:bg-[#EFECE4] dark:hover:bg-[#1B293D]'
                }`}
              >
                {t.icon}
                <span>{t.label}</span>
              </button>
            ))}
            {publicData?.assessmentPublic && (
              <a href={`?mode=assessment&tournament=${encodeURIComponent(new URLSearchParams(window.location.search).get('tournament') || activeTournament.publicToken || '')}`}
                target="_blank" rel="noopener noreferrer"
                className="inline-flex min-h-[40px] shrink-0 items-center gap-1.5 rounded-lg bg-[#F7F6F2] px-3.5 py-2 text-xs font-semibold dark:bg-[#0B121C]">
                <ShieldCheck className="h-4 w-4" /> ประเมินมือ
              </a>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => setShowTabPwaModal(true)}
              className="min-h-[38px] px-3 rounded-lg bg-[#142642] hover:bg-[#1E355C] text-white text-xs font-semibold inline-flex items-center gap-1.5"
            >
              <QrCode className="w-3.5 h-3.5 text-[#FACC15]" />
              <span>เปิด PWA หน้านี้ (เต็มจอไร้โลโก้)</span>
            </button>
            <div className="hidden xl:flex items-center gap-1.5 text-[11px] text-[#525C6B] dark:text-[#9AA8BC]">
              <ShieldCheck className="w-4 h-4 text-[#156143]" />
              <span>ซ่อนข้อมูลส่วนบุคคลตาม PDPA</span>
            </div>
          </div>
        </div>
      </div>

      {activeTournament.emergencyPaused && (
        <EmergencyPauseBanner reason={activeTournament.emergencyReason} />
      )}

      {tab === 'detail' && renderPublicDetail()}

      {/* 1. MATCH CENTER */}
      {tab === 'center' && (
        <div className="space-y-5">
          <div className="rounded-xl border border-[#E2DFD5] dark:border-[#25354C] bg-white dark:bg-[#131E2E] p-3.5 grid grid-cols-1 sm:grid-cols-3 gap-2.5">
            <div className="relative">
              <Search className="w-4 h-4 text-[#525C6B] absolute left-3 top-1/2 -translate-y-1/2" />
              <input
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="ค้นหาชื่อทีม หรือชื่อนักกีฬา..."
                className="w-full min-h-[42px] pl-9 pr-3 rounded-lg border border-[#E2DFD5] dark:border-[#25354C] bg-[#F7F6F2] dark:bg-[#0B121C] text-xs"
              />
            </div>
            <select
              value={filterDiv}
              onChange={(e) => setFilterDiv(e.target.value)}
              className="min-h-[42px] px-3 rounded-lg border border-[#E2DFD5] dark:border-[#25354C] bg-[#F7F6F2] dark:bg-[#0B121C] text-xs"
            >
              <option value="all">ทุกระดับมือ</option>
              {enabledDivisions.map((d) => (
                <option key={d.id} value={d.id}>
                  {d.nameTh}
                </option>
              ))}
            </select>
            <select
              value={filterCourt}
              onChange={(e) => setFilterCourt(e.target.value)}
              className="min-h-[42px] px-3 rounded-lg border border-[#E2DFD5] dark:border-[#25354C] bg-[#F7F6F2] dark:bg-[#0B121C] text-xs"
            >
              <option value="all">ทุกสนาม</option>
              {activeTournament.courts.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </select>
          </div>

          {/* Live Section */}
          <section className="space-y-3">
            <h2 className="text-base font-bold">กำลังแข่งขัน ({liveMatches.length})</h2>
            {liveMatches.length === 0 ? (
              <EmptyStateCard title="ไม่มีคู่ที่กำลังแข่งขันตามตัวกรอง" description="ลองเลือกตัวกรองทั้งหมด" />
            ) : (
              <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
                {liveMatches.map((m) => {
                  const activeSet = m.sets[m.currentSet - 1] || { scoreA: 0, scoreB: 0 };
                  const courtName = activeTournament.courts.find((c) => c.id === m.courtId)?.name || '';
                  return (
                    <button
                      key={m.id}
                      onClick={() => {
                        setFocusMatchId(m.id);
                        setTab('live');
                      }}
                      className="text-left rounded-xl border-2 border-[#156143] dark:border-[#229A6B] bg-white dark:bg-[#131E2E] p-4 space-y-2.5 hover:shadow-md transition-shadow"
                    >
                      <div className="flex items-center justify-between text-xs">
                        <span className="font-bold">
                          {courtName} · {tournamentMatchLabel(m, showCode)}
                        </span>
                        <StatusIndicator tone="live" label={`เซต ${m.currentSet}`} compact />
                      </div>
                      <div className="space-y-2">
                        <div className="flex justify-between items-center gap-2">
                          <div className="flex items-center gap-2 min-w-0">
                            <TeamLogoBadge
                              teamName={tournamentTeamLabel(m, 'A', showCode)}
                              logoUrl={getTeamLogo(m.teamAId, m.teamAName)}
                              size="sm"
                              highlight={m.servingTeam === 'A'}
                            />
                            <span className="font-semibold text-sm truncate">
                              {m.servingTeam === 'A' ? '● ' : ''}
                              {tournamentTeamLabel(m, 'A', showCode)}
                            </span>
                          </div>
                          <span className="text-2xl font-bold font-mono tabular-nums text-[#156143] dark:text-[#229A6B]">
                            {activeSet.scoreA}
                          </span>
                        </div>
                        <div className="flex justify-between items-center gap-2">
                          <div className="flex items-center gap-2 min-w-0">
                            <TeamLogoBadge
                              teamName={tournamentTeamLabel(m, 'B', showCode)}
                              logoUrl={getTeamLogo(m.teamBId, m.teamBName)}
                              size="sm"
                              highlight={m.servingTeam === 'B'}
                            />
                            <span className="font-semibold text-sm truncate">
                              {m.servingTeam === 'B' ? '● ' : ''}
                              {tournamentTeamLabel(m, 'B', showCode)}
                            </span>
                          </div>
                          <span className="text-2xl font-bold font-mono tabular-nums">
                            {activeSet.scoreB}
                          </span>
                        </div>
                      </div>
                    </button>
                  );
                })}
              </div>
            )}
          </section>

          {/* Upcoming & Finished */}
          <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
            <div className="rounded-xl border border-[#E2DFD5] dark:border-[#25354C] bg-white dark:bg-[#131E2E] p-4 space-y-3">
              <h3 className="text-sm font-bold">คู่ถัดไป (แสดงล่วงหน้า {nextLimit} คู่)</h3>
              <div className="divide-y divide-[#E2DFD5] dark:divide-[#25354C] text-xs">
                {upcomingMatches.map((m) => (
                  <div key={m.id} className="py-2.5 flex items-center justify-between gap-2">
                    <div>
                      <div className="font-semibold">
                        {tournamentMatchLabel(m, showCode)}: {tournamentTeamLabel(m, 'A', showCode)} vs {tournamentTeamLabel(m, 'B', showCode)}
                      </div>
                      <div className="text-[#525C6B]">
                        {activeTournament.courts.find((c) => c.id === m.courtId)?.name} · เวลา{' '}
                        {m.estimatedStart}
                      </div>
                    </div>
                    <StatusIndicator
                      tone={m.status === 'calling' ? 'warning' : 'neutral'}
                      label={m.status === 'calling' ? 'เรียกนักกีฬา' : 'รอแข่ง'}
                      compact
                    />
                  </div>
                ))}
              </div>
            </div>

            <div className="rounded-xl border border-[#E2DFD5] dark:border-[#25354C] bg-white dark:bg-[#131E2E] p-4 space-y-3">
              <h3 className="text-sm font-bold">ผลการแข่งขันล่าสุด ({finishedMatches.length})</h3>
              <div className="divide-y divide-[#E2DFD5] dark:divide-[#25354C] text-xs">
                {finishedMatches.slice(0, 6).map((m) => (
                  <div key={m.id} className="py-2.5 flex items-center justify-between gap-2">
                    <div>
                      <div className="font-semibold">
                        {tournamentMatchLabel(m, showCode)}: {tournamentTeamLabel(m, 'A', showCode)} vs {tournamentTeamLabel(m, 'B', showCode)}
                      </div>
                      <div className="text-[#525C6B]">
                        {m.winner === 'draw'
                          ? 'ผลการแข่งขัน: เสมอ'
                          : `ผู้ชนะ: ${m.winner === 'A' ? m.teamAName : m.teamBName}`}
                      </div>
                    </div>
                    <span className="font-mono font-bold tabular-nums">
                      {m.sets.map((s) => `${s.scoreA}-${s.scoreB}`).join(', ') || 'WO'}
                    </span>
                  </div>
                ))}
              </div>
            </div>
          </div>
        </div>
      )}

      {/* 2. LIVE MATCH VIEW */}
      {tab === 'live' && focusedMatch && (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <select
              value={focusedMatch.id}
              onChange={(e) => setFocusMatchId(e.target.value)}
              className="min-h-[42px] px-3 rounded-lg border border-[#E2DFD5] dark:border-[#25354C] bg-white dark:bg-[#131E2E] text-xs font-semibold"
            >
              {allMatches.map((m) => (
                <option key={m.id} value={m.id}>
                  {tournamentMatchLabel(m, showCode)}: {tournamentTeamLabel(m, 'A', showCode)} vs {tournamentTeamLabel(m, 'B', showCode)} ({m.status})
                </option>
              ))}
            </select>
          </div>

          <div className="rounded-2xl bg-[#142642] text-white p-5 sm:p-8 space-y-6">
            <div className="flex flex-wrap items-center justify-between gap-2 text-xs opacity-90">
              <span>
                {activeTournament.courts.find((c) => c.id === focusedMatch.courtId)?.name} ·{' '}
                {tournamentMatchLabel(focusedMatch, showCode)} ·{' '}
                {activeTournament.divisions.find((d) => d.id === focusedMatch.divisionId)?.nameTh}
              </span>
              <span>เซตที่ {focusedMatch.currentSet}</span>
            </div>

            <div className="grid grid-cols-1 md:grid-cols-3 items-center gap-6 text-center">
              <div className="space-y-2 flex flex-col items-center">
                <TeamLogoBadge
                  teamName={tournamentTeamLabel(focusedMatch, 'A', showCode)}
                  logoUrl={getTeamLogo(focusedMatch.teamAId, focusedMatch.teamAName)}
                  size="lg"
                  highlight={focusedMatch.servingTeam === 'A'}
                />
                <div className="text-lg sm:text-2xl font-bold">{tournamentTeamLabel(focusedMatch, 'A', showCode)}</div>
                <div className="text-xs opacity-75">{focusedMatch.teamAPlayers.join(' / ')}</div>
                {focusedMatch.servingTeam === 'A' && (
                  <span className="inline-block px-2.5 py-0.5 rounded bg-[#EAB308] text-[#142642] text-xs font-bold">
                    กำลังเสิร์ฟ
                  </span>
                )}
              </div>

              <div className="flex items-center justify-center gap-6">
                <div className="text-6xl sm:text-7xl font-bold font-mono tabular-nums text-[#FACC15]">
                  {focusedMatch.sets[focusedMatch.currentSet - 1]?.scoreA ?? 0}
                </div>
                <div className="text-3xl opacity-50">:</div>
                <div className="text-6xl sm:text-7xl font-bold font-mono tabular-nums">
                  {focusedMatch.sets[focusedMatch.currentSet - 1]?.scoreB ?? 0}
                </div>
              </div>

              <div className="space-y-2 flex flex-col items-center">
                <TeamLogoBadge
                  teamName={tournamentTeamLabel(focusedMatch, 'B', showCode)}
                  logoUrl={getTeamLogo(focusedMatch.teamBId, focusedMatch.teamBName)}
                  size="lg"
                  highlight={focusedMatch.servingTeam === 'B'}
                />
                <div className="text-lg sm:text-2xl font-bold">{tournamentTeamLabel(focusedMatch, 'B', showCode)}</div>
                <div className="text-xs opacity-75">{focusedMatch.teamBPlayers.join(' / ')}</div>
                {focusedMatch.servingTeam === 'B' && (
                  <span className="inline-block px-2.5 py-0.5 rounded bg-[#EAB308] text-[#142642] text-xs font-bold">
                    กำลังเสิร์ฟ
                  </span>
                )}
              </div>
            </div>

            <div className="flex justify-center gap-4 text-xs font-mono border-t border-white/15 pt-4">
              {focusedMatch.sets.map((s) => (
                <span key={s.setNumber}>
                  เซต {s.setNumber}: {s.scoreA}-{s.scoreB}
                </span>
              ))}
            </div>
          </div>

          {/* Live Event Timeline */}
          <div className="rounded-xl border border-[#E2DFD5] dark:border-[#25354C] bg-white dark:bg-[#131E2E] p-4 space-y-2">
            <h3 className="text-sm font-bold">เหตุการณ์ล่าสุด (Live Timeline)</h3>
            {focusedMatch.timeline.length === 0 ? (
              <p className="text-xs text-[#525C6B]">รออัปเดตคะแนนจากกรรมการสนาม...</p>
            ) : (
              <div className="divide-y divide-[#E2DFD5] dark:divide-[#25354C] text-xs">
                {focusedMatch.timeline.slice(0, 10).map((ev) => (
                  <div key={ev.id} className="py-2 flex justify-between">
                    <span>
                      <strong>S{ev.setNumber}</strong> · {ev.detail || ev.type}
                    </span>
                    <span className="font-mono text-[#525C6B]">
                      {ev.scoreSnapshot} ({ev.timestamp})
                    </span>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}

      {/* 3. BRACKET VIEW */}
      {tab === 'bracket' && (
        <div className="space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <select
              value={bracketDivId}
              onChange={(e) => selectBracketDivision(e.target.value)}
              className="min-h-[42px] px-3 rounded-lg border border-[#E2DFD5] dark:border-[#25354C] bg-white dark:bg-[#131E2E] text-xs font-semibold"
            >
              {enabledDivisions.map((d) => (
                <option key={d.id} value={d.id}>
                  {d.nameTh}
                </option>
              ))}
            </select>
            <button
              onClick={() => {
                navigator.clipboard?.writeText(window.location.href);
                notify('success', 'คัดลอกลิงก์สายการแข่งขันแล้ว');
              }}
              className="min-h-[40px] px-3 rounded-lg border border-[#E2DFD5] dark:border-[#25354C] text-xs font-medium inline-flex items-center gap-1.5"
            >
              <QrCode className="w-4 h-4" />
              <span>แชร์ลิงก์สาย</span>
            </button>
          </div>
          <PlacementAwareKnockoutBrackets showMatchCode={showCode}
            matches={bracketMatches}
            teamLogos={teamLogos}
            title={`สายการแข่งขันสาธารณะ — ${
              activeTournament.divisions.find((d) => d.id === bracketDivId)?.nameTh || ''
            }`}
          />
        </div>
      )}

      {tab === 'players' && (publicData?.rosterComplete === false ? renderRosterStatus() : renderPublicPlayers())}
      {tab === 'rules' && renderPublicRules()}

      {/* 4. VENUE DISPLAY (TV / Big Screen) */}
      {tab === 'venue' && (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="text-sm font-bold">
              จอแสดงผลในสนาม (Venue TV Display) — {tvSlide === 'courts' ? 'คะแนนสดทุกสนาม' : 'คิวคู่ถัดไป & เรียกนักกีฬา'}
            </div>
            {renderVenueControls()}
          </div>

          {tvSlide === 'courts' ? (
            <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
              {visibleTvCourts.map((c) => {
                const m = allMatches.find(
                  (item) => item.courtId === c.id && (item.status === 'live' || item.status === 'interval')
                );
                const activeSet = m?.sets[m.currentSet - 1];
                return (
                  <div
                    key={c.id}
                    className="flex flex-col gap-4 rounded-2xl border border-[#25354C] bg-[#142642] p-5 text-white md:min-h-[260px]"
                  >
                    <div className="flex shrink-0 items-center justify-between border-b border-white/10 pb-3">
                      <span className="text-lg font-bold text-[#FACC15]">{c.name}</span>
                      <span className="text-xs font-mono opacity-80">
                        {m ? `${tournamentMatchLabel(m, showCode)} · เซต ${m.currentSet}` : 'สนามว่าง'}
                      </span>
                    </div>
                    {m ? (
                      <div className="flex min-h-0 flex-1 flex-col justify-center gap-3">
                        <div className={`flex items-center justify-between gap-3 rounded-xl px-3 py-2.5 text-lg font-bold ${m.servingTeam === 'A' ? 'bg-[#EAB308]/10' : 'bg-white/[0.03]'}`}>
                          <div className="flex min-w-0 flex-1 items-center gap-3">
                            <TeamLogoBadge
                              teamName={tournamentTeamLabel(m, 'A', showCode)}
                              logoUrl={getTeamLogo(m.teamAId, m.teamAName)}
                              size="md"
                              highlight={m.servingTeam === 'A'}
                              className="md:h-14 md:w-14 lg:h-16 lg:w-16"
                            />
                            <div className="min-w-0 flex-1">
                              <div className="truncate">{m.servingTeam === 'A' ? '▶ ' : ''}{tournamentTeamLabel(m, 'A', showCode)}</div>
                              <VenuePlayerPortraits players={getTeamPlayers(m.teamAId, m.teamAName)} fallbackNames={m.teamAPlayers} />
                            </div>
                          </div>
                          <span className="shrink-0 font-mono text-4xl tabular-nums text-[#4ADE80] md:text-5xl">
                            {activeSet?.scoreA ?? 0}
                          </span>
                        </div>
                        <div className={`flex items-center justify-between gap-3 rounded-xl px-3 py-2.5 text-lg font-bold ${m.servingTeam === 'B' ? 'bg-[#EAB308]/10' : 'bg-white/[0.03]'}`}>
                          <div className="flex min-w-0 flex-1 items-center gap-3">
                            <TeamLogoBadge
                              teamName={tournamentTeamLabel(m, 'B', showCode)}
                              logoUrl={getTeamLogo(m.teamBId, m.teamBName)}
                              size="md"
                              highlight={m.servingTeam === 'B'}
                              className="md:h-14 md:w-14 lg:h-16 lg:w-16"
                            />
                            <div className="min-w-0 flex-1">
                              <div className="truncate">{m.servingTeam === 'B' ? '▶ ' : ''}{tournamentTeamLabel(m, 'B', showCode)}</div>
                              <VenuePlayerPortraits players={getTeamPlayers(m.teamBId, m.teamBName)} fallbackNames={m.teamBPlayers} />
                            </div>
                          </div>
                          <span className="shrink-0 font-mono text-4xl tabular-nums md:text-5xl">
                            {activeSet?.scoreB ?? 0}
                          </span>
                        </div>
                      </div>
                    ) : (
                      <div className="flex min-h-0 flex-1 flex-col items-center justify-center gap-2 text-center text-sm opacity-60">
                        <Activity className="h-8 w-8 opacity-40" />
                        <span>เตรียมความพร้อมคู่ถัดไป</span>
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          ) : (
            <div className="rounded-2xl bg-[#142642] text-white p-6 space-y-4">
              <div className="flex items-center gap-2 text-lg font-bold text-[#FACC15]">
                <Megaphone className="w-5 h-5" />
                <span>ประกาศเรียกนักกีฬา & คู่ถัดไป ({venueQueue.length} คู่)</span>
              </div>
              {venueQueue.length === 0 && (
                <p className="py-6 text-center text-sm text-white/70">ยังไม่มีคู่ในคิวขึ้นจอ</p>
              )}
              <div className="divide-y divide-white/15">
                {visibleVenueQueue.map((m, idx) => (
                  <div key={m.id} className="py-3 flex items-center justify-between gap-4">
                    <div>
                      <div className="text-base font-bold">
                        {tvQueuePage * tvQueuePageSize + idx + 1}. {tournamentMatchLabel(m, showCode)}: {tournamentTeamLabel(m, 'A', showCode)} vs {tournamentTeamLabel(m, 'B', showCode)}
                      </div>
                      <div className="text-xs opacity-75">
                        {activeTournament.courts.find((c) => c.id === m.courtId)?.name} · เวลาคาดการณ์{' '}
                        {m.estimatedStart}
                      </div>
                    </div>
                    <span
                      className={`px-3 py-1 rounded text-xs font-bold ${
                        m.status === 'calling'
                          ? 'bg-[#EAB308] text-[#142642]'
                          : 'bg-white/15 text-white'
                      }`}
                    >
                      {m.status === 'calling' ? 'ขอเชิญลงสนามด่วน' : ['live', 'interval', 'suspended', 'awaiting_confirmation'].includes(m.status) ? 'กำลังแข่งขัน' : 'เตรียมตัว'}
                    </span>
                  </div>
                ))}
              </div>
            </div>
          )}

          {/* Sponsors & QR Footer */}
          {activeTournament.publicViewConfig.showSponsors && (
            <div className="rounded-xl border border-[#E2DFD5] dark:border-[#25354C] bg-white dark:bg-[#131E2E] p-4 flex flex-wrap items-center justify-between gap-4">
              <div className="text-xs text-[#525C6B] dark:text-[#9AA8BC]">
                ผู้สนับสนุนการแข่งขัน:{' '}
                <strong className="text-[#141D2B] dark:text-[#F3F5F8]">
                  {activeTournament.sponsors.join(' · ')}
                </strong>
              </div>
              <div className="flex items-center gap-2 text-xs">
                <QRCodeMatrix value={tabKioskUrl} size={48} fileName={`public-${tab}-qr.png`} />
                <span>สแกนดูหน้าจอนี้</span>
              </div>
            </div>
          )}
        </div>
      )}

      {/* Standalone Fullscreen Chromeless PWA Modal for Active Tab */}
      {showTabPwaModal && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4"
          role="dialog"
          aria-modal="true"
        >
          <div className="w-full max-w-md rounded-2xl bg-white dark:bg-[#131E2E] border border-[#E2DFD5] dark:border-[#25354C] shadow-xl p-6 space-y-4 text-center">
            <div className="flex items-center justify-between">
              <h3 className="text-base font-bold">
                PWA หน้าจอแยก: {tabLabels[tab]}
              </h3>
              <button
                type="button"
                onClick={() => setShowTabPwaModal(false)}
                aria-label="ปิด"
                className="min-h-[36px] min-w-[36px] rounded-lg hover:bg-[#EFECE4] dark:hover:bg-[#1B293D] flex items-center justify-center"
              >
                <X className="w-4 h-4" />
              </button>
            </div>
            <p className="text-xs text-[#525C6B] dark:text-[#9AA8BC]">
              เปิดหรือสแกน QR เพื่อแสดงผลหน้า <strong>{tabLabels[tab]}</strong> แบบสาธารณะเต็มจอ (ไม่มีโลโก้ แถบเมนู ฟิลเตอร์ หรือ checkbox เอาเฉพาะเนื้อหาสำหรับจอทีวีหรือมือถือ)
            </p>
            <div className="flex justify-center">
              <QRCodeMatrix value={tabKioskUrl} size={168} fileName={`public-${tab}-qr.png`} />
            </div>
            <div className="p-2.5 rounded-lg bg-[#F7F6F2] dark:bg-[#0B121C] border border-[#E2DFD5] dark:border-[#25354C] text-[11px] font-mono truncate">
              {tabKioskUrl}
            </div>
            <div className="flex flex-wrap gap-2">
              <button
                type="button"
                onClick={() => {
                  navigator.clipboard?.writeText(tabKioskUrl);
                  notify('success', `คัดลอกลิงก์ ${tabLabels[tab]} แล้ว`);
                }}
                className="flex-1 min-h-[44px] rounded-xl border border-[#E2DFD5] dark:border-[#25354C] text-xs font-semibold inline-flex items-center justify-center gap-1.5"
              >
                <Copy className="w-4 h-4" />
                <span>คัดลอกลิงก์</span>
              </button>
              <a
                href={tabKioskUrl}
                target="_blank"
                rel="noopener noreferrer"
                onClick={() => setShowTabPwaModal(false)}
                className="flex-1 min-h-[44px] rounded-xl bg-[#156143] hover:bg-[#104D35] text-white text-xs font-semibold inline-flex items-center justify-center gap-1.5"
              >
                <ExternalLink className="w-4 h-4" />
                <span>เปิดเต็มจอไร้โลโก้</span>
              </a>
            </div>
            <div className="pt-1 flex justify-center">
              <PWAInstallButton appName={tabLabelsForManifest(tab)} />
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
