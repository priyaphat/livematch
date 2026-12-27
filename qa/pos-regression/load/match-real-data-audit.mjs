import { execFileSync } from 'node:child_process';
import { request, chromium } from 'playwright';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';

const db = (
  await fs.readFile(process.env.TEMP + '/livematch-realqa-db.txt', 'utf8')
).trim();
if (!/^livematch_realqa_\d+$/.test(db))
  throw new Error('Require isolated real-data clone');
const base = 'http://localhost:5373';
function query(sql) {
  return JSON.parse(
    execFileSync(
      'docker',
      [
        'exec',
        'livematch-pos-qa-postgres-1',
        'psql',
        '-U',
        'livematch_qa',
        '-d',
        db,
        '-Atc',
        sql,
      ],
      { encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 },
    ).trim(),
  );
}
const sessions = query(
  "select json_agg(json_build_object('id',s.id,'owner',s.admin_id,'email',a.email,'created',s.created_at,'settings',to_jsonb(ss),'players',(select coalesce(json_agg(to_jsonb(p) order by p.id),'[]') from players p where p.session_id=s.id),'matches',(select coalesce(json_agg(to_jsonb(m) order by m.id),'[]') from matches m where m.session_id=s.id)) order by s.created_at desc) from sessions s join admin_users a on a.id=s.admin_id join session_settings ss on ss.session_id=s.id where s.session_type='liveMatch'",
);
const byOwner = Map.groupBy(sessions, (s) => s.owner);
const errors = [],
  durations = [],
  rawDifferences = [];
let audited = 0,
  playerCount = 0,
  details = 0,
  dashboardChecks = 0,
  splitMatches = 0,
  legacyMatches = 0,
  returned = 0,
  totalSatang = 0,
  actualPaid = 0,
  costCases = { singles: 0, doubles: 0, other: 0 };
const headers = { 'X-LiveMatch-View': 'compact', Origin: base };
const amount = (value) => Math.round(Number(value) * 100);
const check = (cond, reason, data = {}) => {
  if (!cond) errors.push({ reason, ...data });
};
function brandPrice(brands, id, fallback) {
  const brand = (brands || []).find((b) => (b.id?.trim() || 'default') === id);
  return brand
    ? Math.max(0, Number(brand.priceSatang || Number(brand.price || 0) * 100))
    : Math.max(0, Number(fallback || 0) * 100);
}
function shuttleTotal(m, settings) {
  if (m.status === 'cancelled' && m.shuttle_returned) return 0;
  const items = (m.shuttle_sequence_items || []).filter(
    (item) => item.number > 0,
  );
  if (!items.length)
    for (const seq of (m.shuttle_sequence || '').split(',')) {
      const bounds = seq.trim().split('-').map(Number);
      if (!seq.trim() || !bounds.every(Number.isInteger)) continue;
      for (let i = Math.min(...bounds); i <= Math.max(...bounds); i++)
        items.push({ brandId: 'default', number: i });
    }
  if (!items.length)
    return (
      m.shuttles *
      100 *
      (m.shuttle_pricing_mode !== 'split_per_match' && m.legacy_shuttle_fee > 0
        ? m.legacy_shuttle_fee
        : settings.shuttleFee)
    );
  return items.reduce((sum, item) => {
    if (item.priceSource) return sum + Math.max(0, item.unitPriceSatang || 0);
    const id = item.brandId?.trim() || 'default';
    const snapshot =
      m.shuttle_pricing_mode === 'split_per_match'
        ? 0
        : brandPrice(m.shuttle_price_snapshot, id, m.legacy_shuttle_fee);
    return (
      sum +
      (snapshot > 0
        ? snapshot
        : brandPrice(settings.shuttleBrands, id, settings.shuttleFee))
    );
  }, 0);
}
function calc(s, settings, track = false) {
  const costs = new Map(),
    active = s.players.filter((p) => p.active);
  const feeShare = active.length
    ? Math.ceil(Math.max(0, settings.sessionFee) / active.length)
    : 0;
  for (const p of s.players) {
    const entry = Object.hasOwn(
      settings.memberEntryFees || {},
      p.member_type_id,
    )
      ? settings.memberEntryFees[p.member_type_id]
      : p.club_member
        ? settings.clubEntryFee
        : settings.entryFee;
    costs.set(p.id, 100 * (Math.max(0, entry) + feeShare));
  }
  for (const m of s.matches.filter((m) =>
    ['history', 'live'].includes(m.phase),
  )) {
    const ids = [...new Set([m.a1, m.a2, m.b1, m.b2].filter((id) => id > 0))];
    const total = shuttleTotal(m, settings);
    const split = m.shuttle_pricing_mode === 'split_per_match';
    if (track) {
      if (split) splitMatches++;
      else legacyMatches++;
      if (m.status === 'cancelled' && m.shuttle_returned) returned++;
      if (ids.length === 2) costCases.singles++;
      else if (ids.length === 4) costCases.doubles++;
      else costCases.other++;
    }
    ids.forEach((id, index) => {
      if (costs.has(id))
        costs.set(
          id,
          costs.get(id) +
            (split
              ? Math.floor(total / ids.length) +
                (index < total % ids.length ? 1 : 0)
              : total),
        );
    });
  }
  return costs;
}
const rawSettings = (ss) => ({
  entryFee: ss.entry_fee,
  clubEntryFee: ss.club_entry_fee,
  memberEntryFees: ss.member_entry_fees,
  sessionFee: ss.session_fee,
  shuttleFee: ss.shuttle_fee,
  shuttleBrands: ss.shuttle_brands,
});
async function api(ctx, url) {
  const start = performance.now();
  const response = await ctx.get(url, { timeout: 30000 });
  durations.push(performance.now() - start);
  if (!response.ok()) throw new Error(url + ' status ' + response.status());
  return response.json();
}
async function login(ctx, email) {
  const response = await ctx.post('/api/auth/login', {
    data: { email, password: 'QaPass123!' },
  });
  assert(response.ok(), 'Clone login failed ' + response.status());
}
const scenarios = [];
for (const [owner, owned] of byOwner) {
  const ctx = await request.newContext({
    baseURL: base,
    extraHTTPHeaders: headers,
  });
  await login(ctx, owned[0].email);
  for (let offset = 0; offset < owned.length; offset += 4) {
    await Promise.all(
      owned.slice(offset, offset + 4).map(async (s) => {
        try {
          const route = '/api/sessions/' + s.id;
          const [op, dash] = await Promise.all([
            api(ctx, route + '/operational'),
            api(ctx, route + '/dashboard?view=summary'),
          ]);
          const expected = calc(s, op.settings, true);
          const original = calc(s, rawSettings(s.settings));
          const active = s.players.filter((p) => p.active);
          let sum = 0,
            paid = 0;
          for (const p of active) {
            const full = expected.get(p.id);
            check(full === op.playerCosts[p.id], 'player cost mismatch', {
              session: s.id,
              player: p.id,
              expected: full,
              actual: op.playerCosts[p.id],
            });
            if (full !== original.get(p.id))
              rawDifferences.push({
                session: s.id,
                player: p.id,
                stored: original.get(p.id),
                effective: full,
              });
            sum += full;
            paid += Math.min(
              full,
              p.settled_amount_satang || (p.paid ? full : 0),
            );
            playerCount++;
          }
          check(sum === amount(dash.summary.totalRevenue), 'dashboard gross', {
            session: s.id,
            expected: sum,
            actual: amount(dash.summary.totalRevenue),
          });
          check(
            paid === amount(dash.summary.paidRevenue),
            'dashboard settled',
            {
              session: s.id,
              expected: paid,
              actual: amount(dash.summary.paidRevenue),
            },
          );
          check(
            sum - paid === amount(dash.summary.unpaidRevenue),
            'dashboard outstanding',
            {
              session: s.id,
              expected: sum - paid,
              actual: amount(dash.summary.unpaidRevenue),
            },
          );
          check(
            active.length === dash.summary.activePlayers,
            'dashboard active players',
            { session: s.id },
          );
          check(
            s.matches.filter(
              (m) =>
                (m.phase === 'history' && m.status !== 'cancelled') ||
                m.phase === 'live',
            ).length === dash.summary.recordedMatches,
            'dashboard matches',
            { session: s.id },
          );
          audited++;
          dashboardChecks++;
          totalSatang += sum;
          actualPaid += paid;
          const sampled =
            s === owned[0]
              ? active
              : active.length
                ? [active.find((p) => !p.paid) || active[0]]
                : [];
          for (const p of sampled) {
            const pay = await api(
              ctx,
              route + '/players/' + p.id + '/payment-summary',
            );
            details++;
            check(
              pay.fullTotalSatang === expected.get(p.id),
              'payment detail gross',
              {
                session: s.id,
                player: p.id,
                expected: expected.get(p.id),
                actual: pay.fullTotalSatang,
              },
            );
            check(
              pay.totalSatang ===
                (pay.matchTotalSatang ?? pay.totalSatang) +
                  (pay.posTotalSatang ?? 0),
              'combined bill total',
              { session: s.id, player: p.id },
            );
          }
          if (
            s === owned[0] ||
            s.id === 'session-14156bf7eee4' ||
            s.id === 'session-0e3b9e7b2f53'
          )
            scenarios.push({ s, op, dash });
        } catch (error) {
          errors.push({ reason: error.message, session: s.id });
        }
      }),
    );
  }
  await ctx.dispose();
  console.log('Owner audited', owned.length, 'sessions');
}
const sorted = durations.sort((a, b) => a - b);
const result = {
  sessions: audited,
  players: playerCount,
  details,
  dashboardChecks,
  splitMatches,
  legacyMatches,
  returned,
  costCases,
  totalSatang,
  paidSatang: actualPaid,
  rawDifferences: rawDifferences.length,
  rawExample: rawDifferences.slice(0, 5),
  errors,
  apiRequests: sorted.length,
  p50Ms: Math.round(sorted[Math.floor(sorted.length * 0.5)] || 0),
  p95Ms: Math.round(sorted[Math.floor(sorted.length * 0.95)] || 0),
};
const output = 'artifacts/match-real-data';
await fs.mkdir(output, { recursive: true });
await fs.writeFile(
  output + '/audit-result.json',
  JSON.stringify(result, null, 2),
);
console.log(
  JSON.stringify({ ...result, errors: errors.slice(0, 12) }, null, 2),
);
