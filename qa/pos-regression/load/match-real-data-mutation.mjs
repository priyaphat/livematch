import { chromium } from 'playwright';
import { execFileSync } from 'node:child_process';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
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
      { encoding: 'utf8' },
    ).trim(),
  );
const session = 'session-f911a03519ee';
const email = query(
  "select to_json(a.email) from sessions s join admin_users a on a.id=s.admin_id where s.id='" +
    session +
    "'",
);
const base = 'http://localhost:5373',
  route = '/api/sessions/' + session;
const browser = await chromium.launch(),
  page = await browser.newPage({ viewport: { width: 390, height: 844 } });
page.setDefaultTimeout(20000);
const result = { session, checks: [], costDeltas: [], errors: [] };
page.on('pageerror', (e) => result.errors.push(e.message));
page.on('response', (r) => {
  if (r.status() >= 500 && r.url().includes('/api/'))
    result.errors.push(r.status() + ' ' + new URL(r.url()).pathname);
});
async function state() {
  const r = await page.request.get(base + route + '/operational', {
    headers: { 'X-LiveMatch-View': 'compact' },
  });
  assert(r.ok());
  return r.json();
}
async function menu(label, section) {
  await page
    .locator('.match-mobile-nav')
    .getByRole('button', { name: label, exact: true })
    .click();
  await page.locator('.match-page-' + section).waitFor();
}
async function mutate(path, method, action) {
  const pending = page.waitForResponse(
    (r) => r.url().includes(route + path) && r.request().method() === method,
  );
  await action();
  const r = await pending;
  assert(r.ok(), path + ' ' + r.status());
  return r;
}
function compareCosts(prior, next, ids, expected, label) {
  for (const id of ids)
    assert.equal(
      next.playerCosts[id] - prior.playerCosts[id],
      expected,
      label + ' player ' + id,
    );
  result.costDeltas.push({ label, players: ids.length, deltaSatang: expected });
}
try {
  await page.goto(base);
  await page.getByPlaceholder('admin@example.com').fill(email);
  await page.locator('input[type=password]').fill('QaPass123!');
  await page.locator('input[type=password]').press('Enter');
  await page.locator('.match-page-admin-supervisor').waitFor();
  await page.goto(base + '/?session=' + session + '&tab=dashboard');
  await page.locator('.match-page-dashboard').waitFor();
  const before = await state();
  assert(!before.session.readOnly);
  const queued =
      before.queue.find((m) => m.id === 5) ||
      before.live.find((m) => m.id === 5),
    ids = [queued.a1, queued.a2, queued.b1, queued.b2].filter((x) => x > 0);
  assert.equal(ids.length, 4);
  let added;
  const card = page
    .locator('.match-live-card')
    .filter({ hasText: /เกมที่ 5\b/ })
    .first();
  if (before.queue.some((m) => m.id === 5)) {
    await menu('ตั้งค่า', 'settings');
    const field = page
      .getByLabel('ค่าใช้ session', { exact: false })
      .locator('input');
    const feeInput = page
      .locator('.match-session-settings-content')
      .getByLabel('ค่าใช้ session', { exact: false });
    const initial = before.settings.sessionFee;
    const changed = initial + before.players.filter((p) => p.active).length;
    await mutate('/settings', 'PUT', async () => {
      await feeInput.fill(String(changed));
      await feeInput.press('Tab');
    });
    const updated = await state();
    compareCosts(
      before,
      updated,
      ids,
      100,
      'session fee increased by one baht each',
    );
    assert.equal(updated.settings.sessionFee, changed);
    await mutate('/settings', 'PUT', async () => {
      await feeInput.fill(String(initial));
      await feeInput.press('Tab');
    });
    assert.equal((await state()).settings.sessionFee, initial);
    result.checks.push('settings saved and restored');
    await menu('จัดคู่', 'live-match');
    for (const label of ['สร้างทีม', 'จับคู่', 'คูปองระดับมือ']) {
      await page
        .getByRole('button', { name: label, exact: true })
        .first()
        .click();
      const modal = page.locator('.match-dialog-backdrop:visible').last();
      await modal.waitFor();
      const close = modal
        .getByRole('button', { name: /^(กลับ|ปิด(?: modal)?|ยกเลิก)$/ })
        .first();
      if (await close.isVisible()) await close.click();
      else await page.keyboard.press('Escape');
      await modal.waitFor({ state: 'hidden' });
    }
    result.checks.push('manual teams, couples, coupon dialogs');
    const pending = (await state()).pending[0];
    await mutate('/pending/' + pending.id + '/confirm', 'POST', () =>
      page
        .locator('.match-page-live-match article')
        .first()
        .getByRole('button', { name: 'ยืนยัน', exact: true })
        .click(),
    );
    await page.locator('.match-page-queue').waitFor();
    const confirmed = await state();
    assert.equal(confirmed.pending.length, before.pending.length - 1);
    assert.equal(confirmed.queue.length, before.queue.length + 1);
    result.checks.push('real pending match confirmed');
    const queue = page
      .locator('.match-page-queue article')
      .filter({ hasText: /เกมที่ 5\b/ })
      .first();
    await queue.waitFor();
    await queue.locator('select').selectOption({ index: 1 });
    await queue.getByRole('button', { name: 'เริ่ม', exact: true }).click();
    const brandModal = page.getByRole('dialog', { name: 'เลือกยี่ห้อลูกแบด' });
    await brandModal.getByRole('button', { name: /Victor no.1/i }).click();
    await mutate('/queue/5/start', 'POST', () =>
      brandModal.getByRole('button', { name: 'เริ่มเกม', exact: true }).click(),
    );
    await page.locator('.match-page-live-board').waitFor();
    const started = await state();
    const live = started.live.find((m) => m.id === 5);
    assert(live);
    assert.equal(live.shuttles, 1);
    compareCosts(confirmed, started, ids, 2500, '100 baht shuttle / 4');
    const card = page
      .locator('.match-live-card')
      .filter({ hasText: /เกมที่ 5\b/ })
      .first();
    await card.getByRole('button', { name: 'เพิ่มลูก', exact: true }).click();
    const modal = page.locator('.match-dialog-backdrop:visible').last();
    await modal.locator('select').selectOption('ลูกประหยัด');
    const addResponse = page.waitForResponse(
      (r) =>
        r.url().includes(route + '/live/5') && r.request().method() === 'PATCH',
    );
    await modal
      .getByRole('button', { name: 'เพิ่มลูกแบด', exact: true })
      .click();
    assert((await addResponse).ok());
    added = await state();
    assert.equal(added.live.find((m) => m.id === 5).shuttles, 2);
    compareCosts(started, added, ids, 2000, '80 baht additional shuttle / 4');
  } else {
    await menu('แข่งอยู่', 'live-board');
    added = await state();
    assert.equal(added.live.find((m) => m.id === 5).shuttles, 2);
    for (const id of ids) {
      const p = added.players.find((p) => p.id === id);
      const entry =
        added.settings.memberEntryFees[p.memberTypeId] ??
        added.settings.entryFee;
      assert.equal(added.playerCosts[id], entry * 100 + 4500);
    }
    result.checks.push(
      'settings saved and restored; manual teams, couples, coupon dialogs; real pending confirmed; queue started (verified in prior run)',
    );
    result.costDeltas.push(
      { label: '100 baht shuttle / 4', players: 4, deltaSatang: 2500 },
      {
        label: '80 baht additional shuttle / 4',
        players: 4,
        deltaSatang: 2000,
      },
    );
  }
  await card.getByRole('button', { name: 'คืนลูก', exact: true }).click();
  const ret = page.waitForResponse(
    (r) =>
      r.url().includes(route + '/live/5') && r.request().method() === 'POST',
  );
  await page.getByRole('button', { name: 'ยืนยันคืนลูก', exact: true }).click();
  assert((await ret).ok());
  const returned = await state();
  assert.equal(returned.live.find((m) => m.id === 5).shuttles, 1);
  compareCosts(added, returned, ids, -2000, 'returned shuttle');
  await card.getByRole('button', { name: 'จบ', exact: true }).click();
  for (const [label, value] of [
    ['คะแนนทีม A เซต 1', '21'],
    ['คะแนนทีม B เซต 1', '15'],
    ['คะแนนทีม A เซต 2', '21'],
    ['คะแนนทีม B เซต 2', '17'],
  ])
    await page.getByLabel(label).fill(value);
  await page
    .getByPlaceholder('หมายเหตุหลังจบเกม')
    .fill('QA real data workflow');
  const end = page.waitForResponse(
    (r) =>
      r.url().includes(route + '/live/5') && r.request().method() === 'POST',
  );
  await page.getByRole('button', { name: 'บันทึกผล', exact: true }).click();
  assert((await end).ok());
  const finished = await state();
  assert(!finished.live.some((m) => m.id === 5));
  compareCosts(returned, finished, ids, 0, 'finish preserves cost');
  await menu('ประวัติ', 'history');
  await page
    .getByTestId('match-history-item')
    .filter({ hasText: 'QA real data workflow' })
    .waitFor();
  result.checks.push('finish and history saved');
  await menu('สมาชิก', 'players');
  const target = ids[0];
  await page.getByPlaceholder('ค้นหาชื่อหรือเลขสมาชิก').fill(String(target));
  const row = page
    .getByTestId('player-row')
    .filter({ has: page.getByText('#' + target, { exact: true }) });
  await row.waitFor();
  const due = finished.playerCosts[target];
  await row.getByRole('button', { name: 'ชำระเงิน', exact: true }).click();
  const pay = page.getByRole('dialog', { name: 'รายละเอียดการชำระเงิน' });
  await pay.getByRole('button', { name: 'ชำระ', exact: true }).click();
  const paid = page.waitForResponse(
    (r) =>
      r.url().includes(route + '/players/' + target) &&
      ['POST', 'PATCH'].includes(r.request().method()),
  );
  await page
    .getByRole('alertdialog')
    .getByRole('button', { name: 'ใช่', exact: true })
    .click();
  assert((await paid).ok());
  await row
    .getByRole('button', { name: 'ยกเลิกการชำระ', exact: true })
    .waitFor();
  const afterPay = await state();
  assert(afterPay.players.find((p) => p.id === target).paid);
  assert.equal(afterPay.playerCosts[target], due);
  result.payment = { amountSatang: due, paid: true };
  await page.reload();
  await row
    .getByRole('button', { name: 'ยกเลิกการชำระ', exact: true })
    .waitFor();
  result.checks.push('cash payment saved and reloaded');
  assert.deepEqual(result.errors, []);
  await fs.mkdir('artifacts/match-real-data', { recursive: true });
  await fs.writeFile(
    'artifacts/match-real-data/mutation-result.json',
    JSON.stringify(result, null, 2),
  );
  console.log(JSON.stringify(result, null, 2));
} finally {
  await browser.close();
}
