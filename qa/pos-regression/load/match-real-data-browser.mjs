import { chromium } from 'playwright';
import { execFileSync } from 'node:child_process';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import { createRequire } from 'node:module';
const require = createRequire(
  new URL('../../../frontend/package.json', import.meta.url),
);
const ExcelJS = require('exceljs');
const db = (
  await fs.readFile(process.env.TEMP + '/livematch-realqa-db.txt', 'utf8')
).trim();
assert(/^livematch_realqa_\d+$/.test(db));
const query = (sql) =>
  JSON.parse(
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
      { encoding: 'utf8', maxBuffer: 8 * 1024 * 1024 },
    ).trim(),
  );
const base = 'http://localhost:5373';
const browser = await chromium.launch();
const errors = [],
  visits = [],
  exports = [],
  summaries = [];
const selected = query(
  "select json_agg(json_build_object('id',s.id,'owner',s.admin_id,'email',a.email,'players',(select coalesce(json_agg(json_build_object('id',p.id,'name',p.name,'paid',p.paid) order by p.id),'[]') from players p where p.session_id=s.id and p.active),'history',(select count(*) from matches m where m.session_id=s.id and m.phase='history'),'pending',(select count(*) from matches m where m.session_id=s.id and m.phase='pending'),'live',(select count(*) from matches m where m.session_id=s.id and m.phase='live'),'queue',(select count(*) from matches m where m.session_id=s.id and m.phase='queue'))) from sessions s join admin_users a on a.id=s.admin_id where s.id in ('session-88472e1eb424','session-0e3b9e7b2f53','session-f911a03519ee')",
);
const menus = [
  ['แดชบอร์ด', 'dashboard'],
  ['สมาชิก', 'players'],
  ['จัดคู่', 'live-match'],
  ['รอคิว', 'queue'],
  ['แข่งอยู่', 'live-board'],
  ['ประวัติ', 'history'],
  ['ตั้งค่า', 'settings'],
  ['วิธีใช้', 'help'],
];
async function exportSheet(page, testId, s) {
  const [download] = await Promise.all([
    page.waitForEvent('download'),
    page.getByTestId(testId).click(),
  ]);
  const book = new ExcelJS.Workbook();
  await book.xlsx.readFile(await download.path());
  assert(book.worksheets.length > 0);
  const rows = book.worksheets.map((sheet) => ({
    name: sheet.name,
    rows: sheet.rowCount,
  }));
  exports.push({ session: s.id, testId, rows });
}
async function visit(page, width, t) {
  const nav = page.locator(
    width >= 1024 ? '.match-sidebar' : '.match-mobile-nav',
  );
  await nav.getByRole('button', { name: t[0], exact: true }).click();
  const section = page.locator('.match-page-' + t[1]);
  await section.waitFor();
  assert(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth + 2,
    ),
    'Overflow ' + t[1] + ' ' + width,
  );
  return section;
}
try {
  for (const s of selected) {
    const context = await browser.newContext({
      viewport: { width: 1440, height: 900 },
      acceptDownloads: true,
      serviceWorkers: 'block',
    });
    const page = await context.newPage();
    page.setDefaultTimeout(20000);
    page.on('pageerror', (e) => errors.push(e.message));
    page.on('response', (r) => {
      if (r.status() >= 500 && r.url().includes('/api/'))
        errors.push(r.status() + ' ' + new URL(r.url()).pathname);
    });
    await page.goto(base);
    await page.getByPlaceholder('admin@example.com').fill(s.email);
    await page.locator('input[type=password]').fill('QaPass123!');
    await page.locator('input[type=password]').press('Enter');
    await page.locator('.match-page-admin-supervisor').waitFor();
    for (const width of [1440, 390]) {
      await page.setViewportSize({ width, height: 900 });
      await page.goto(base + '/?session=' + s.id + '&tab=dashboard');
      await page.locator('.match-page-dashboard').waitFor();
      const opResponse = await page.request.get(
        base + '/api/sessions/' + s.id + '/operational',
        { headers: { 'X-LiveMatch-View': 'compact' } },
      );
      assert(opResponse.ok());
      const op = await opResponse.json();
      for (const dark of [false, true]) {
        const current = await page
          .locator('html')
          .evaluate((e) => e.classList.contains('dark'));
        if (current !== dark)
          await page
            .getByTitle(dark ? 'Dark mode' : 'Light mode')
            .filter({ visible: true })
            .first()
            .click();
        for (const t of menus) {
          const section = await visit(page, width, t);
          visits.push({ session: s.id, width, dark, menu: t[1] });
          if (t[1] === 'players') {
            const search = page.getByPlaceholder('ค้นหาชื่อหรือเลขสมาชิก');
            await search.fill(s.players[0].name);
            const row = page
              .getByTestId('player-row')
              .filter({
                has: page.getByText('#' + s.players[0].id, { exact: true }),
              })
              .first();
            await row.waitFor();
            const displayed = await row
              .locator('div')
              .first()
              .locator('span.text-right.font-black')
              .innerText();
            const parsed = Math.round(
              Number(displayed.replace(/[^0-9.]/g, '')) * 100,
            );
            assert.equal(
              parsed,
              op.playerCosts[s.players[0].id],
              'UI player cost differs from API',
            );
            await search.clear();
            if (width === 1440 && !dark && s.id === 'session-88472e1eb424') {
              await page
                .getByRole('button', { name: 'QR ลิงก์สมาชิก' })
                .click();
              await page.getByAltText('QR code', { exact: true }).waitFor();
              await page
                .getByRole('button', { name: 'กลับ', exact: true })
                .click();
              await exportSheet(page, 'export-members', s);
            }
          }
          if (
            t[1] === 'dashboard' &&
            width === 1440 &&
            !dark &&
            s.id === 'session-88472e1eb424'
          )
            await exportSheet(page, 'export-dashboard', s);
          if (t[1] === 'queue') {
            await section.locator('article').count();
            if (s.queue > 0) await section.locator('article').first().waitFor();
            if (width === 1440 && !dark && s.id === 'session-88472e1eb424') {
              await page.getByRole('button', { name: 'QR แสดงคิว' }).click();
              await page.getByAltText('QR code', { exact: true }).waitFor();
              await page
                .getByRole('button', { name: 'กลับ', exact: true })
                .click();
            }
          }
          if (t[1] === 'live-match' && s.pending > 0)
            await section.locator('article').first().waitFor();
          if (t[1] === 'live-board' && s.live > 0)
            await section.locator('article').first().waitFor();
          if (t[1] === 'history' && s.history > 0) {
            await page.getByTestId('match-history-item').first().waitFor();
            if (width === 1440 && !dark && s.id === 'session-88472e1eb424') {
              await exportSheet(page, 'export-history', s);
              const pagination = page.getByTestId('match-history-pagination');
              if (await pagination.isVisible()) {
                const next = pagination.getByRole('button', { name: /ถัดไป/ });
                if (await next.isEnabled()) {
                  await next.click();
                  await page
                    .getByTestId('match-history-item')
                    .first()
                    .waitFor();
                }
              }
              await page
                .getByRole('button', {
                  name: 'ประวัติการชำระเงิน',
                  exact: true,
                })
                .click();
              await page.getByTestId('payment-history-item').first().waitFor();
              await page
                .getByRole('button', { name: 'ประวัติการแข่งขัน', exact: true })
                .click();
            }
          }
          if (t[1] === 'settings' && width === 1440 && !dark) {
            for (const name of [
              'ทั่วไป',
              'ค่าใช้จ่าย',
              'สนาม',
              'เวลารอเล่น',
              'ริโบโร่',
              'จัดคู่ / เสียง',
            ])
              await page
                .getByRole('navigation', { name: 'หมวดตั้งค่า Session' })
                .getByRole('button', { name: new RegExp('^' + name) })
                .click();
          }
        }
      }
    }
    const publicPage = await browser.newPage({
      viewport: { width: 390, height: 844 },
    });
    for (const view of ['players', 'queue']) {
      await publicPage.goto(base + '/?session=' + s.id + '&view=' + view);
      await publicPage.locator('.match-page-shared-' + view).waitFor();
      assert(
        await publicPage.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth + 2,
        ),
      );
      visits.push({ session: s.id, menu: 'public-' + view, width: 390 });
    }
    await publicPage.close();
    summaries.push({
      session: s.id,
      players: s.players.length,
      history: s.history,
      queue: s.queue,
      live: s.live,
      pending: s.pending,
    });
    await context.close();
    console.log('Browser complete', s.id, s.players.length, 'players');
  }
  assert.deepEqual(errors, []);
  const result = {
    visits: visits.length,
    scenarios: summaries,
    exports,
    errors,
  };
  await fs.mkdir('artifacts/match-real-data', { recursive: true });
  await fs.writeFile(
    'artifacts/match-real-data/browser-result.json',
    JSON.stringify(result, null, 2),
  );
  console.log(JSON.stringify(result, null, 2));
} finally {
  await browser.close();
}
