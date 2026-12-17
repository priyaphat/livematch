import { useEffect, useRef, useState } from 'react';
import { assessmentFormatLabel, getAssessmentResults, type AssessmentFormat, type AssessmentRosterPlayer } from '../../utils/assessmentResults';
import { PaginationBar } from '../common/UIPrimitives';

type Props = {
  results: ReturnType<typeof getAssessmentResults<AssessmentRosterPlayer>>;
  levelName: (id: string) => string;
};

const field = 'min-h-9 min-w-0 rounded-lg border border-[#D9D5CB] bg-white px-2 py-1 text-sm dark:border-[#2C3B50] dark:bg-[#0D1521]';

export function AssessmentResults({ results, levelName }: Props) {
  const [search, setSearch] = useState('');
  const [division, setDivision] = useState('');
  const [format, setFormat] = useState<AssessmentFormat | ''>('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const table = useRef<HTMLDivElement>(null);
  const query = search.trim().toLocaleLowerCase();
  const divisions = new Map<string, string>();
  for (const { first } of results) {
    if (first.divisionId) divisions.set(first.divisionId, first.divisionName || first.divisionId);
  }
  const hasUnassigned = results.some(({ first }) => !first.divisionId);
  const selectedDivision = divisions.has(division) || (hasUnassigned && division === 'unassigned') ? division : '';
  const filteredResults = results.filter(result =>
    (!format || result.format === format) &&
    (!selectedDivision || (selectedDivision === 'unassigned' ? !result.first.divisionId : result.first.divisionId === selectedDivision)) &&
    (!query || result.first.team.toLocaleLowerCase().includes(query) ||
      result.players.some(({ player }) => [player.name, player.nickname].some(value => value.toLocaleLowerCase().includes(query)))));
  const currentPage = Math.min(page, Math.max(1, Math.ceil(filteredResults.length / pageSize)));
  const start = (currentPage - 1) * pageSize;

  useEffect(() => {
    table.current?.scrollTo({ top: 0, left: 0 });
  }, [currentPage, pageSize, query, selectedDivision, format]);

  return <div className="space-y-3">
    <div className="flex flex-wrap gap-2">
      <input type="search" className={field + ' w-full sm:w-auto sm:min-w-52'} aria-label="ค้นหาทีมหรือนักกีฬา"
        placeholder="ค้นหาทีมหรือนักกีฬา" value={search} onChange={event => { setSearch(event.target.value); setPage(1); }} />
      <select className={field} aria-label="กรองตามประเภทการแข่งขัน" value={format}
        onChange={event => { setFormat(event.target.value as AssessmentFormat | ''); setPage(1); }}>
        <option value="">ทุกประเภท</option><option value="singles">เดี่ยว</option><option value="doubles">คู่</option>
      </select>
      <select className={field} aria-label="กรองตามระดับมือที่สมัคร" value={selectedDivision}
        onChange={event => { setDivision(event.target.value); setPage(1); }}>
        <option value="">ทุกระดับมือที่สมัคร</option>
        {[...divisions].sort((a, b) => a[1].localeCompare(b[1], 'th', { numeric: true })).map(([id, name]) =>
          <option key={id} value={id}>{name}</option>)}
        {hasUnassigned && <option value="unassigned">ยังไม่ระบุระดับมือ</option>}
      </select>
    </div>
    {filteredResults.length ? (
      <div ref={table} className="assessment-table-scroll max-h-[65dvh] overflow-auto rounded-xl border border-[#D9D5CB] dark:border-[#2C3B50]"
        role="region" aria-label="ตารางผลคะแนนทีม" tabIndex={0}>
        <table className="w-full table-fixed border-separate border-spacing-0 text-left text-xs sm:text-sm">
          <thead>
            <tr>
              <th scope="col" className="sticky left-0 top-0 z-20 w-24 bg-[#EFECE4] p-2 dark:bg-[#182437] sm:w-48">ทีม / ระดับมือที่สมัคร</th>
              <th scope="col" className="sticky top-0 z-10 bg-[#EFECE4] p-2 dark:bg-[#182437]">คะแนนนักกีฬา</th>
              <th scope="col" className="sticky top-0 z-10 w-24 bg-[#EFECE4] p-2 dark:bg-[#182437] sm:w-40">คะแนนรวม / เพดาน</th>
            </tr>
          </thead>
          <tbody className="[&_td]:border-t [&_th]:border-t [&_td]:border-[#D9D5CB] [&_th]:border-[#D9D5CB] dark:[&_td]:border-[#2C3B50] dark:[&_th]:border-[#2C3B50]">
            {filteredResults.slice(start, start + pageSize).map(({ first, players, format, total, limit, status }) => (
              <tr key={first.entryId}>
                <th scope="row" className="sticky left-0 max-w-48 bg-white p-2 [overflow-wrap:anywhere] dark:bg-[#131E2E]">
                  {first.team}
                  <span className="block text-xs font-normal opacity-75">{first.divisionName || 'ยังไม่ระบุระดับมือ'} · {assessmentFormatLabel[format]}</span>
                </th>
                <td className="space-y-1 p-2 [overflow-wrap:anywhere]">
                  {players.map(({ player, points, originalPoints }) => (
                    <div key={player.slot}>
                      {player.name || 'นักกีฬาคนที่ ' + player.slot}{player.nickname && ' (' + player.nickname + ')'}
                      <span className="block text-xs opacity-75">
                        {levelName(player.average)}{points !== undefined && ' · ' + (points !== originalPoints ? originalPoints + ' → ' : '') + points + ' คะแนน'}
                        {player.multipleDivisions && ' · ลงหลายมือ'}
                      </span>
                    </div>
                  ))}
                </td>
                <td className="p-2">
                  <span className="block text-xs tabular-nums">{total ?? '—'}{limit !== undefined && ' / ' + limit}</span>
                  {status === 'pass' && <strong className="text-emerald-700 dark:text-emerald-300">ผ่าน</strong>}
                  {status === 'above' && <strong className="text-red-700 dark:text-red-300">มือสูงเกิน</strong>}
                  {status === 'pending' && <span className="text-xs opacity-75">รอผลประเมิน</span>}
                  {status === 'no_limit' && <span className="text-xs opacity-75">ยังไม่ได้ตั้งเกณฑ์</span>}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    ) : (
      <p className="rounded-xl border border-[#D9D5CB] p-4 text-sm dark:border-[#2C3B50]">
        {results.length ? 'ไม่พบทีมที่ตรงกับตัวกรอง' : 'ยังไม่มีรายชื่อที่ประเมินได้'}
      </p>
    )}
    <PaginationBar page={currentPage} pageSize={pageSize} totalItems={filteredResults.length}
      onPageChange={setPage} onPageSizeChange={setPageSize} pageSizeOptions={[10, 20, 50]} itemLabel="ทีม" />
  </div>;
}
