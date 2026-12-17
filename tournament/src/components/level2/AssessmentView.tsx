import { useCallback, useEffect, useId, useRef, useState } from 'react';
import { PaginationBar, QRCodeMatrix } from '../common/UIPrimitives';
import { apiFetch } from '../../services/api';
import { assessmentFormatLabel, defaultMultiDivisionMultiplier, getAssessmentResults, type AssessmentDivision, type AssessmentFormat, type AssessmentLimits } from '../../utils/assessmentResults';
import { AssessmentResults } from './AssessmentResults';

type Option = { id: string; name: string; inactive?: boolean; key?: string };
type Config = {
  public: boolean; anonymous: boolean; levels: Option[] | null; evaluators: Option[] | null;
  levelPoints?: Record<string, number>; divisionLimits?: AssessmentLimits; multiDivisionMultiplier?: number;
};
type Row = {
  entryId: string; slot: number; format?: AssessmentFormat; name: string; nickname: string; team: string;
  divisionId?: string; divisionName?: string; hasPhoto?: boolean; withdrawn: boolean; multipleDivisions?: boolean; scores: Record<string, string>; average: string;
};
type Assessment = { config: Config; version: number; rows: Row[]; canManage: boolean; publicToken: string; editorId: string; divisions?: AssessmentDivision[] | null };
type ScoreChange = { entryId: string; slot: number; evaluatorId: string; levelId: string };
const assessmentTabs = [
  { id: 'individual', label: 'ประเมินรายคน' },
  { id: 'results', label: 'ผลคะแนนทีม' },
] as const;

const field = 'min-h-9 rounded-lg border border-[#D9D5CB] bg-white px-2 py-1 text-sm dark:border-[#2C3B50] dark:bg-[#0D1521]';
const button = 'rounded-lg border border-[#D9D5CB] px-3 py-2 text-sm font-semibold hover:bg-[#EFECE4] disabled:opacity-50 dark:border-[#2C3B50] dark:hover:bg-[#1B293D]';
const dialogClass = 'm-auto max-h-[90dvh] w-11/12 max-w-2xl overflow-y-auto rounded-2xl border border-[#D9D5CB] bg-white p-4 text-[#141D2B] shadow-xl backdrop:bg-black/50 dark:border-[#2C3B50] dark:bg-[#131E2E] dark:text-[#F3F5F8] sm:p-6';

export function AssessmentView({ endpoint, publicMode = false, editKey = '' }: { endpoint: string; publicMode?: boolean; editKey?: string }) {
  const tabId = useId();
  const [tab, setTab] = useState<(typeof assessmentTabs)[number]['id']>('individual');
  const [data, setData] = useState<Assessment>();
  const [draft, setDraft] = useState<{ config: Config; version: number }>();
  const [search, setSearch] = useState('');
  const [division, setDivision] = useState('');
  const [average, setAverage] = useState('');
  const [evaluator, setEvaluator] = useState<string | null>(null);
  const [pendingOnly, setPendingOnly] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');
  const [shareFeedback, setShareFeedback] = useState<{ text: string; error?: boolean }>();
  const [pendingScore, setPendingScore] = useState<ScoreChange>();
  const [failedScore, setFailedScore] = useState<{ change: ScoreChange; error: string }>();
  const [refreshing, setRefreshing] = useState(false);
  const [photo, setPhoto] = useState<{ src: string; name: string; status: 'loading' | 'loaded' | 'error' }>();
  const saving = useRef(false);
  const settingsDialog = useRef<HTMLDialogElement>(null);
  const shareDialog = useRef<HTMLDialogElement>(null);
  const photoDialog = useRef<HTMLDialogElement>(null);
  const scoreTable = useRef<HTMLDivElement>(null);
  const settingsOpen = !!draft;

  useEffect(() => {
    const dialog = settingsDialog.current;
    if (settingsOpen && dialog && !dialog.open) dialog.showModal();
    if (!settingsOpen && dialog?.open) dialog.close();
  }, [settingsOpen]);
  const request = useRef<AbortController | undefined>(undefined);
  const load = useCallback(async () => {
    request.current?.abort();
    const controller = new AbortController();
    request.current = controller;
    setRefreshing(true);
    try {
      const next = await apiFetch<Assessment>(endpoint, { headers: editKey ? { 'X-Assessment-Key': editKey } : {}, signal: controller.signal });
      if (!controller.signal.aborted) setData(next);
    } catch (problem) {
      if (!controller.signal.aborted) setError(problem instanceof Error ? problem.message : 'โหลดตารางไม่สำเร็จ');
    } finally {
      if (request.current === controller) setRefreshing(false);
    }
  }, [editKey, endpoint]);

  useEffect(() => {
    setData(undefined);
    setTab('individual');
    setDraft(undefined);
    setError('');
    setMessage('');
    setDivision('');
    setAverage('');
    setEvaluator(null);
    setPendingOnly(false);
    setFailedScore(undefined);
    setPage(1);
    setSearch('');
    void load();
    return () => request.current?.abort();
  }, [load]);

  function openPhoto(row: Row) {
    const url = new URL(endpoint, window.location.origin);
    url.searchParams.set('photoEntryId', row.entryId);
    url.searchParams.set('photoSlot', String(row.slot));
    setPhoto({ src: url.toString(), name: row.name || 'นักกีฬาคนที่ ' + row.slot, status: 'loading' });
    photoDialog.current?.showModal();
  }

  useEffect(() => {
    if (draft || publicMode) return;
    const refresh = () => {
      if (!document.hidden && !saving.current) void load();
    };
    window.addEventListener('focus', refresh);
    return () => window.removeEventListener('focus', refresh);
  }, [draft, load, publicMode]);

  async function saveSettings(body: { config: Config; version: number }) {
    if (saving.current) return;
    saving.current = true;
    setBusy(true);
    setError('');
    setMessage('');
    try {
      const config = { ...body.config, multiDivisionMultiplier: body.config.multiDivisionMultiplier ?? defaultMultiDivisionMultiplier };
      await apiFetch(endpoint, { method: 'PUT', body: JSON.stringify({ ...body, config }) });
      setDraft(undefined);
      setMessage('บันทึกการตั้งค่าแล้ว');
      await load();
    } catch (problem) {
      setError(problem instanceof Error ? problem.message : 'บันทึกไม่สำเร็จ');
    } finally {
      saving.current = false;
      setBusy(false);
    }
  }

  function updateLevelPoints(id: string, value: string) {
    setDraft(current => {
      if (!current) return current;
      const levelPoints = { ...current.config.levelPoints };
      if (value === '') delete levelPoints[id];
      else levelPoints[id] = Number(value);
      return { ...current, config: { ...current.config, levelPoints } };
    });
  }

  function updateDivisionLimit(id: string, format: AssessmentFormat, value: string) {
    setDraft(current => {
      if (!current) return current;
      const divisionLimits = { ...current.config.divisionLimits };
      const limits = { ...divisionLimits[id] };
      if (value === '') delete limits[format];
      else limits[format] = Number(value);
      if (Object.keys(limits).length) divisionLimits[id] = limits;
      else delete divisionLimits[id];
      return { ...current, config: { ...current.config, divisionLimits } };
    });
  }

  async function saveScore(change: ScoreChange) {
    if (saving.current) return;
    saving.current = true;
    request.current?.abort();
    setPendingScore(change);
    setFailedScore(undefined);
    setMessage('');
    try {
      const result = await apiFetch<Partial<Pick<Row, 'scores' | 'average'>>>(endpoint, {
        method: 'PATCH', body: JSON.stringify(change), headers: editKey ? { 'X-Assessment-Key': editKey } : {},
      });
      const { scores, average: updatedAverage } = result;
      if (scores && updatedAverage !== undefined) {
        setData(current => current && {
          ...current, rows: current.rows.map(row => row.entryId === change.entryId && row.slot === change.slot
            ? { ...row, scores, average: updatedAverage } : row),
        });
      } else {
        await load();
      }
      setMessage(change.levelId ? 'บันทึกคะแนนแล้ว' : 'ล้างคะแนนแล้ว');
    } catch (problem) {
      setFailedScore({ change, error: problem instanceof Error ? problem.message : 'บันทึกคะแนนไม่สำเร็จ' });
    } finally {
      saving.current = false;
      setPendingScore(undefined);
    }
  }

  function shareUrl(key?: string) {
    const url = new URL(window.location.pathname, window.location.origin);
    url.searchParams.set('mode', 'assessment');
    url.searchParams.set('tournament', data?.publicToken ?? '');
    if (key) url.hash = new URLSearchParams({ edit: key }).toString();
    return url.toString();
  }

  async function copyLink(key?: string) {
    try {
      await navigator.clipboard.writeText(shareUrl(key));
      setShareFeedback({ text: key ? 'คัดลอกลิงก์ลงคะแนนแล้ว' : 'คัดลอกลิงก์ดูตารางแล้ว' });
    } catch {
      setShareFeedback({ text: 'คัดลอกไม่ได้ กรุณาเปิดลิงก์แล้วคัดลอกจากแถบที่อยู่', error: true });
    }
  }

  const levels = data?.config.levels ?? [];
  const evaluators = data?.config.evaluators ?? [];
  const activeEvaluators = evaluators.filter(option => !option.inactive);
  const editableEvaluators = publicMode ? activeEvaluators.filter(option => option.id === data?.editorId) : activeEvaluators;
  const defaultEvaluator = data?.editorId || (window.matchMedia('(max-width: 639px)').matches ? editableEvaluators[0]?.id : '') || '';
  const focusedEvaluator = evaluator ?? defaultEvaluator;
  const selectedEvaluator = evaluators.some(option => option.id === focusedEvaluator) ? focusedEvaluator : '';
  const visibleEvaluators = selectedEvaluator ? evaluators.filter(option => option.id === selectedEvaluator) : evaluators;
  const progressEvaluators = activeEvaluators.filter(option => !selectedEvaluator || option.id === selectedEvaluator);
  const query = search.trim().toLocaleLowerCase();
  const allRows = data?.rows.filter(row => !row.withdrawn) ?? [];
  const divisions = new Map<string, string>();
  for (const row of allRows) {
    if (row.divisionId) divisions.set(row.divisionId, row.divisionName || row.divisionId);
  }
  const selectedDivision = division === 'unassigned' || divisions.has(division) ? division : '';
  const filteredRows = allRows.filter(row =>
    (!query || [row.name, row.nickname, row.team].some(value => value.toLocaleLowerCase().includes(query))) &&
    (!selectedDivision || (selectedDivision === 'unassigned' ? !row.divisionId : row.divisionId === selectedDivision)) &&
    (!average || (average === 'unrated' ? !row.average : row.average === average)));
  const waitingRows = progressEvaluators.length ? filteredRows.filter(row => progressEvaluators.some(option => !row.scores[option.id])) : [];
  const rows = pendingOnly && progressEvaluators.length ? waitingRows : filteredRows;
  const currentPage = Math.min(page, Math.max(1, Math.ceil(rows.length / pageSize)));
  const pageOffset = (currentPage - 1) * pageSize;
  const visibleRows = rows.slice(pageOffset, pageOffset + pageSize);
  const levelName = (id?: string) => levels.find(level => level.id === id)?.name ?? '—';
  const publicShareUrl = data?.canManage && data.config.public && data.publicToken ? shareUrl() : '';
  const filtersApplied = !!(search || selectedDivision || average || pendingOnly);
  const resetFilters = () => { setSearch(''); setDivision(''); setAverage(''); setPendingOnly(false); setPage(1); };

  useEffect(() => {
    scoreTable.current?.scrollTo({ top: 0, left: 0 });
  }, [currentPage, pageSize, query, selectedDivision, average, selectedEvaluator, pendingOnly]);

  return (
    <section className="mx-auto max-w-[1600px] space-y-4" aria-labelledby="assessment-title">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <h1 id="assessment-title" className="text-xl font-bold">ประเมินมือ</h1>
        <div className="flex flex-wrap gap-2">
          {publicShareUrl && <button type="button" className={button} onClick={() => { setShareFeedback(undefined); shareDialog.current?.showModal(); }}>แชร์ตาราง</button>}
          {data?.canManage && <button type="button" className={button} disabled={busy || !!pendingScore} onClick={() => { setError(''); setDraft({ config: data.config, version: data.version }); }}>ตั้งค่าประเมินมือ</button>}
          <button type="button" className={button} disabled={refreshing || busy || !!pendingScore} onClick={() => { setError(''); void load(); }}>{refreshing ? 'กำลังโหลด…' : 'โหลดใหม่'}</button>
        </div>
      </div>

      {!draft && error && <p role="alert" className="rounded-lg bg-red-100 p-3 text-sm text-red-800 dark:bg-red-950 dark:text-red-200">{error}</p>}
      {!data && !error && <p role="status">กำลังโหลดตารางประเมินมือ…</p>}
      {failedScore && (
        <div className="flex flex-wrap items-center gap-2 rounded-lg bg-red-100 p-3 text-sm text-red-800 dark:bg-red-950 dark:text-red-200">
          <p role="alert">{failedScore.error} · {allRows.find(row => row.entryId === failedScore.change.entryId && row.slot === failedScore.change.slot)?.name}</p>
          <button type="button" className={button} onClick={() => void saveScore(failedScore.change)}>ลองบันทึกอีกครั้ง</button>
          <button type="button" className={button} onClick={() => setFailedScore(undefined)}>ปิด</button>
        </div>
      )}

      <dialog
        ref={settingsDialog}
        aria-labelledby="assessment-settings-title"
        className={dialogClass}
        onCancel={event => { event.preventDefault(); if (!saving.current) setDraft(undefined); }}
      >
        {draft && (
          <form className="space-y-4" onSubmit={event => { event.preventDefault(); void saveSettings(draft); }}>
            <h2 id="assessment-settings-title" className="text-lg font-bold">ตั้งค่าประเมินมือ</h2>
            {error && <p role="alert" className="rounded-lg bg-red-100 p-3 text-sm text-red-800 dark:bg-red-950 dark:text-red-200">{error}</p>}
            <fieldset disabled={busy} className="space-y-4">
              <label className="flex items-center gap-2"><input type="checkbox" checked={draft.config.public} onChange={event => setDraft({ ...draft, config: { ...draft.config, public: event.target.checked, anonymous: event.target.checked && draft.config.anonymous } })} /> แสดงตารางแบบสาธารณะ</label>
              <label className="flex items-center gap-2"><input type="checkbox" disabled={!draft.config.public} checked={draft.config.anonymous} onChange={event => setDraft({ ...draft, config: { ...draft.config, anonymous: event.target.checked } })} /> อนุญาตให้ผู้ถือเฉพาะลิงก์ผู้ประเมินลงคะแนนโดยไม่เข้าสู่ระบบ</label>
              {(['levels', 'evaluators'] as const).map(kind => {
                const options = draft.config[kind] ?? [];
                const label = kind === 'levels' ? 'ระดับมือ' : 'ผู้ประเมิน';
                const update = (items: Option[]) => {
                  const config = { ...draft.config, [kind]: items };
                  if (kind === 'levels' && config.levelPoints) {
                    const ids = new Set(items.map(item => item.id));
                    config.levelPoints = Object.fromEntries(Object.entries(config.levelPoints).filter(([id]) => ids.has(id)));
                  }
                  setDraft({ ...draft, config });
                };
                const move = (index: number, next: number) => {
                  const items = [...options];
                  [items[index], items[next]] = [items[next], items[index]];
                  update(items);
                };
                return (
                  <div key={kind} className="space-y-2">
                    <h2 className="font-bold">{label}{kind === 'levels' ? ' (จากต่ำไปสูง)' : ''}</h2>
                    {kind === 'levels' && <p className="text-sm opacity-75">คะแนนเริ่มต้นเท่ากับลำดับระดับมือ กรอกคะแนนเองได้โดยให้คะแนนสูงขึ้นตามลำดับ</p>}
                    {options.map((option, index) => (
                      <div key={option.id} className="flex flex-wrap items-center gap-2">
                        <input className={field} required maxLength={60} aria-label={label + ' ' + (index + 1)} value={option.name} onChange={event => update(options.map(item => item.id === option.id ? { ...item, name: event.target.value } : item))} />
                        {kind === 'levels' && <>
                          <label className="flex items-center gap-1.5 text-sm">คะแนน
                            <input type="number" min="1" step="1" className={field + ' w-24'} aria-label={'คะแนนระดับมือ ' + (option.name || index + 1)}
                              placeholder={String(index + 1)} value={draft.config.levelPoints?.[option.id] ?? ''}
                              onChange={event => updateLevelPoints(option.id, event.target.value)} />
                          </label>
                          <button type="button" className={button} disabled={index === 0} aria-label={'เลื่อน ' + option.name + ' ขึ้น'} onClick={() => move(index, index - 1)}>↑</button>
                          <button type="button" className={button} disabled={index === options.length - 1} aria-label={'เลื่อน ' + option.name + ' ลง'} onClick={() => move(index, index + 1)}>↓</button>
                        </>}
                        <label className="flex items-center gap-1 text-sm"><input type="checkbox" checked={!!option.inactive} onChange={event => update(options.map(item => item.id === option.id ? { ...item, inactive: event.target.checked } : item))} /> ปิดใช้งาน</label>
                        <button type="button" className={button} aria-label={'เอา ' + option.name + ' ออก'} onClick={() => update(options.filter(item => item.id !== option.id))}>เอาออก</button>
                      </div>
                    ))}
                    <button type="button" className={button} disabled={options.length >= 40} onClick={() => update([...options, { id: crypto.randomUUID(), name: '' }])}>เพิ่ม{label}</button>
                  </div>
                );
              })}
              <fieldset className="space-y-2">
                <legend className="font-bold">นักกีฬาที่ลงหลายระดับมือ</legend>
                <label className="flex flex-wrap items-center gap-2 text-sm">ตัวคูณคะแนนลงหลายมือ
                  <input type="number" min="0.01" max="1" step="0.01" className={field + ' w-24'}
                    placeholder={String(defaultMultiDivisionMultiplier)} value={draft.config.multiDivisionMultiplier ?? ''}
                    onChange={event => setDraft({ ...draft, config: { ...draft.config, multiDivisionMultiplier: event.target.value === '' ? undefined : Number(event.target.value) } })} />
                </label>
                <p className="text-sm opacity-75">ค่าเริ่มต้น 0.6 ระบบจับคู่จากเบอร์โทรในรายการเดียวกัน แล้วปัดคะแนนของคนที่ลงหลายระดับมือขึ้นก่อนรวมคะแนน</p>
              </fieldset>
              <fieldset className="space-y-2">
                <legend className="font-bold">เพดานคะแนนตามระดับมือที่สมัคร</legend>
                <p className="text-sm opacity-75">เดี่ยวใช้คะแนนนักกีฬาหนึ่งคน คู่ใช้คะแนนรวมสองคน เว้นว่างได้หากยังไม่มีเกณฑ์</p>
                {(data?.divisions ?? []).map(division => (
                  <div key={division.id} className="flex flex-wrap items-center gap-2">
                    <span className="w-full text-sm font-bold sm:w-32">{division.name}</span>
                    {division.formats.map(format => (
                      <label key={format} className="flex items-center gap-1.5 text-sm">{assessmentFormatLabel[format]} ≤
                        <input type="number" min="1" step="1" className={field + ' w-24'} aria-label={'เพดาน ' + division.name + ' ' + assessmentFormatLabel[format]}
                          value={draft.config.divisionLimits?.[division.id]?.[format] ?? ''}
                          onChange={event => updateDivisionLimit(division.id, format, event.target.value)} />
                      </label>
                    ))}
                  </div>
                ))}
                {!data?.divisions?.length && <p className="text-sm opacity-75">ยังไม่มีระดับมือที่เปิดรับสมัคร</p>}
              </fieldset>
              <div className="flex gap-2">
                <button type="submit" className="rounded-lg bg-emerald-800 px-3 py-2 text-sm font-bold text-white disabled:opacity-60">{busy ? 'กำลังบันทึก…' : 'บันทึกการตั้งค่า'}</button>
                <button type="button" className={button} onClick={() => setDraft(undefined)}>ยกเลิก</button>
              </div>
            </fieldset>
          </form>
        )}
      </dialog>

      <dialog ref={photoDialog} aria-labelledby="assessment-photo-title" className={dialogClass + ' space-y-3'} onClose={() => setPhoto(undefined)}>
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0">
            <h2 id="assessment-photo-title" className="font-bold">รูปนักกีฬา</h2>
            <p className="break-words text-sm">{photo?.name}</p>
          </div>
          <form method="dialog"><button type="submit" className={button}>ปิด</button></form>
        </div>
        {photo && <>
          {photo.status === 'loading' && <p role="status">กำลังโหลดรูป…</p>}
          {photo.status === 'error' ? <p role="alert">เปิดรูปนักกีฬาคนนี้ไม่สำเร็จ</p> : (
            <img
              src={photo.src} alt={photo.name} referrerPolicy="no-referrer"
              className="mx-auto max-h-[65dvh] max-w-full rounded-lg object-contain"
              onLoad={() => setPhoto(current => current && { ...current, status: 'loaded' })}
              onError={() => setPhoto(current => current && { ...current, status: 'error' })}
            />
          )}
        </>}
      </dialog>

      {publicShareUrl && (
        <dialog ref={shareDialog} aria-labelledby="assessment-share-title" className={dialogClass + ' space-y-4'}>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 id="assessment-share-title" className="text-lg font-bold">แชร์ตารางประเมินมือ</h2>
            <form method="dialog"><button type="submit" className={button}>ปิด</button></form>
          </div>
          <div className="flex flex-wrap items-center gap-4">
            <QRCodeMatrix value={publicShareUrl} size={144} fileName="tournament-assessment-qr.png" />
            <div className="min-w-0 flex-1 basis-52 space-y-2">
              <h3 className="font-bold">ลิงก์สาธารณะสำหรับดูคะแนน</h3>
              <a className="block break-all text-sm text-emerald-800 underline dark:text-emerald-300" href={publicShareUrl} target="_blank" rel="noopener noreferrer" aria-label="เปิดตารางสาธารณะ">
                {publicShareUrl}
              </a>
              <button type="button" className={button} onClick={() => void copyLink()}>คัดลอกลิงก์ดูตาราง</button>
            </div>
          </div>
          {data?.config.anonymous && (
            <div className="space-y-2 border-t border-[#D9D5CB] pt-3 dark:border-[#2C3B50]">
              <h3 className="font-bold">ลิงก์ลงคะแนนส่วนตัวของผู้ประเมิน</h3>
              <div className="flex flex-wrap gap-2">
                {activeEvaluators.filter(option => option.key).map(option => (
                  <div key={option.id} className="flex gap-1">
                    <button type="button" className={button} onClick={() => void copyLink(option.key)}>คัดลอกลิงก์ลงคะแนน · {option.name}</button>
                    <a className={button} href={shareUrl(option.key)} target="_blank" rel="noopener noreferrer" aria-label={'เปิดลิงก์ลงคะแนนของ ' + option.name}>เปิด</a>
                  </div>
                ))}
              </div>
            </div>
          )}
          {shareFeedback && <p role={shareFeedback.error ? 'alert' : 'status'} className="text-sm">{shareFeedback.text}</p>}
        </dialog>
      )}

      {data && <>
        <div role="tablist" aria-label="มุมมองการประเมินมือ" className="flex flex-wrap gap-2">
          {assessmentTabs.map(({ id, label }) => (
            <button type="button" key={id} id={tabId + '-tab-' + id} role="tab" aria-selected={tab === id}
              aria-controls={tabId + '-panel-' + id} tabIndex={tab === id ? 0 : -1}
              className={button + ' aria-selected:border-emerald-700 aria-selected:bg-emerald-800 aria-selected:text-white'}
              onClick={() => setTab(id)} onKeyDown={event => {
                if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return;
                event.preventDefault();
                const next = event.key === 'Home' ? 'individual' : event.key === 'End' ? 'results' : id === 'individual' ? 'results' : 'individual';
                setTab(next);
                document.getElementById(tabId + '-tab-' + next)?.focus();
              }}>
              {label}
            </button>
          ))}
        </div>
        <div role="tabpanel" id={tabId + '-panel-results'} aria-labelledby={tabId + '-tab-results'} hidden={tab !== 'results'}>
          <AssessmentResults results={getAssessmentResults(allRows, levels, data.config.levelPoints, data.config.divisionLimits, data.config.multiDivisionMultiplier)} levelName={levelName} />
        </div>
        <div role="tabpanel" id={tabId + '-panel-individual'} aria-labelledby={tabId + '-tab-individual'} hidden={tab !== 'individual'} className="space-y-4">
          {publicMode && editKey && !data.editorId && <p role="status" className="text-sm">ลิงก์ลงคะแนนนี้ใช้งานไม่ได้ ตารางเปิดให้ดูได้อย่างเดียว</p>}
          {data.editorId && <p className="text-sm">ลงคะแนนในคอลัมน์ของ <strong>{evaluators.find(option => option.id === data.editorId)?.name}</strong></p>}
          {!publicMode && (!levels.length || !evaluators.length) && <p className="text-sm opacity-75">ต้องตั้งค่าระดับมือและผู้ประเมินก่อนเริ่มลงคะแนน</p>}
          <div className="space-y-3">
            <div className="grid grid-cols-2 gap-2 sm:flex sm:flex-wrap">
              <input type="search" className={field + ' col-span-2 min-w-0 sm:min-w-52'} aria-label="ค้นหานักกีฬาหรือทีม" placeholder="ค้นหานักกีฬาหรือทีม" value={search} onChange={event => { setSearch(event.target.value); setPage(1); }} />
              <select className={field + ' min-w-0'} aria-label="กรองตามระดับมือจริง" value={selectedDivision} onChange={event => { setDivision(event.target.value); setPage(1); }}>
                <option value="">ทุกระดับมือจริง</option>
                {[...divisions].sort((a, b) => a[1].localeCompare(b[1], 'th', { numeric: true })).map(([id, name]) => <option key={id} value={id}>{name}</option>)}
                {allRows.some(row => !row.divisionId) && <option value="unassigned">ยังไม่ระบุระดับมือ</option>}
              </select>
              <select className={field + ' min-w-0'} aria-label="กรองตามระดับมือเฉลี่ย" value={average} onChange={event => { setAverage(event.target.value); setPage(1); }}>
                <option value="">ทุกระดับมือเฉลี่ย</option><option value="unrated">ยังไม่ประเมิน</option>
                {levels.map(level => <option key={level.id} value={level.id}>{level.name}</option>)}
              </select>
              {evaluators.length > 1 && (
                <select className={field + ' col-span-2 min-w-0'} aria-label="เลือกคอลัมน์ผู้ประเมิน" value={selectedEvaluator}
                  onChange={event => { setEvaluator(event.target.value); setPage(1); }}>
                  <option value="">ทุกคอลัมน์ผู้ประเมิน</option>
                  {evaluators.map(option => <option key={option.id} value={option.id}>{option.name}{option.inactive ? ' (ปิด)' : ''}</option>)}
                </select>
              )}
            </div>
            <div className="flex flex-wrap items-center gap-2">
              {progressEvaluators.length > 0 && (
                <div role="group" aria-label="สถานะการลงคะแนน" className="flex flex-wrap gap-1.5">
                  <button type="button" className={button + ' aria-pressed:border-emerald-700 aria-pressed:text-emerald-800 dark:aria-pressed:text-emerald-300'} aria-pressed={!pendingOnly}
                    onClick={() => { setPendingOnly(false); setPage(1); }}>รายชื่อทั้งหมด ({filteredRows.length})</button>
                  <button type="button" className={button + ' aria-pressed:border-emerald-700 aria-pressed:text-emerald-800 dark:aria-pressed:text-emerald-300'} aria-pressed={pendingOnly}
                    onClick={() => { setPendingOnly(true); setPage(1); }}>ยังลงคะแนนไม่ครบ ({waitingRows.length})</button>
                </div>
              )}
              {filtersApplied && <button type="button" className={button} onClick={resetFilters}>ล้างตัวกรอง</button>}
            </div>
            <p role="status" className="min-h-5 text-sm text-[#525C6B] dark:text-[#9AA8BC]">{pendingScore ? 'กำลังบันทึกคะแนน…' : message}</p>
          </div>
          {rows.length > 0 ? <div ref={scoreTable} className="assessment-table-scroll max-h-[65dvh] overflow-auto rounded-xl border border-[#D9D5CB] dark:border-[#2C3B50]" role="region" aria-label="ตารางประเมินมือ" tabIndex={0}>
            <table className="w-full border-separate border-spacing-0 text-left text-sm">
              <thead className="bg-[#EFECE4] dark:bg-[#182437]">
                <tr>
                  <th scope="col" className="sticky left-0 top-0 z-20 min-w-28 bg-[#EFECE4] p-2 dark:bg-[#182437] sm:min-w-52 sm:p-3">นักกีฬา</th>
                  <th scope="col" className="sticky top-0 z-10 w-16 min-w-16 bg-[#EFECE4] p-2 dark:bg-[#182437]" title="ผลเฉลี่ยใช้ประกอบการอนุมัติของผู้จัด">เฉลี่ยมือ</th>
                  {visibleEvaluators.map(option => (
                    <th scope="col" key={option.id} className="sticky top-0 z-10 w-24 min-w-24 max-w-24 bg-[#EFECE4] px-2 py-1.5 [overflow-wrap:anywhere] dark:bg-[#182437]">
                      {option.name}{option.inactive && ' (ปิด)'}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody className="[&_td]:border-t [&_th]:border-t [&_td]:border-[#D9D5CB] [&_th]:border-[#D9D5CB] dark:[&_td]:border-[#2C3B50] dark:[&_th]:border-[#2C3B50]">
                {visibleRows.map((row, index) => {
                  const name = (row.name || 'นักกีฬาคนที่ ' + row.slot) + (row.nickname ? ' (' + row.nickname + ')' : '');
                  return <tr key={row.entryId + ':' + row.slot}>
                    <th scope="row" className="sticky left-0 z-0 max-w-56 bg-white px-2 py-1.5 dark:bg-[#131E2E] sm:px-3">
                      <span className="break-words">
                        {pageOffset + index + 1}.{' '}
                        {row.hasPhoto ? (
                          <button type="button" className="inline max-w-full break-words text-left text-emerald-800 underline underline-offset-2 dark:text-emerald-300"
                            aria-label={'ดูรูป ' + name} aria-haspopup="dialog" onClick={() => openPhoto(row)}>{name}</button>
                        ) : name}
                      </span>
                      <span className="block text-xs font-normal opacity-75">{row.team}{row.divisionName && ' · ' + row.divisionName}</span>
                    </th>
                    <td className="px-2 py-1 font-bold text-emerald-700 dark:text-emerald-300">{levelName(row.average)}</td>
                    {visibleEvaluators.map(option => {
                      const score = row.scores[option.id] ?? '';
                      const canEdit = levels.some(level => !level.inactive) && editableEvaluators.includes(option);
                      const thisCellPending = pendingScore && pendingScore.entryId === row.entryId && pendingScore.slot === row.slot && pendingScore.evaluatorId === option.id;
                      return <td key={option.id} className="px-2 py-1" aria-busy={!!thisCellPending}>{canEdit ? (
                        <select className="h-8 w-20 rounded-md border border-[#D9D5CB] bg-white px-1.5 text-xs dark:border-[#2C3B50] dark:bg-[#0D1521]" disabled={busy || !!pendingScore} aria-label={option.name + ' · ' + (row.name || row.team) + ' · คนที่ ' + row.slot} value={thisCellPending ? pendingScore.levelId : score}
                          onChange={event => void saveScore({ entryId: row.entryId, slot: row.slot, evaluatorId: option.id, levelId: event.target.value })}>
                          <option value="">{thisCellPending ? 'กำลังล้าง…' : 'ยังไม่ลง'}</option>
                          {levels.filter(level => !level.inactive || level.id === score).map(level => <option key={level.id} value={level.id} disabled={level.inactive}>{level.name}</option>)}
                        </select>
                      ) : levelName(score)}</td>;
                    })}
                  </tr>;
                })}
              </tbody>
            </table>
          </div> : <p className="rounded-xl border border-[#D9D5CB] p-4 text-sm dark:border-[#2C3B50]">
            {pendingOnly && filteredRows.length ? 'ลงคะแนนครบแล้วสำหรับรายชื่อที่กรองไว้' : allRows.length ? 'ไม่พบนักกีฬาที่ตรงกับตัวกรอง' : 'ยังไม่มีรายชื่อนักกีฬาที่ประเมินได้'}
          </p>}
          <PaginationBar
            page={currentPage}
            pageSize={pageSize}
            totalItems={rows.length}
            onPageChange={setPage}
            onPageSizeChange={setPageSize}
            pageSizeOptions={[10, 20, 50]}
            itemLabel="คน"
          />
        </div>
      </>}
    </section>
  );
}
