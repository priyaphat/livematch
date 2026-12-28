import { chromium } from 'playwright';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs/promises';
import assert from 'node:assert/strict';
const db = (
  await fs.readFile(process.env.TEMP + '/livematch-realqa-db.txt', 'utf8')
).trim();
assert(/^livematch_realqa_\d+$/.test(db));
const session = 'session-f911a03519ee',
  base = 'http://localhost:5373',
  route = '/api/sessions/' + session;
const email = JSON.parse(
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
      "select to_json(a.email) from sessions s join admin_users a on a.id=s.admin_id where s.id='" +
        session +
        "'",
    ],
    { encoding: 'utf8' },
  ),
);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 390, height: 844 } });
page.setDefaultTimeout(15000);
const result = { checks: [], errors: [] };
page.on('pageerror', (e) => result.errors.push(e.message));
async function get() {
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
try {
  await page.goto(base);
  await page.getByPlaceholder('admin@example.com').fill(email);
  await page.locator('input[type=password]').fill('QaPass123!');
  await page.locator('input[type=password]').press('Enter');
  await page.locator('.match-page-admin-supervisor').waitFor();
  await page.goto(base + '/?session=' + session + '&tab=livematch');
  await page.locator('.match-page-live-match').waitFor();
  await page
    .getByRole('button', { name: 'คูปองระดับมือ', exact: true })
    .click();
  const modal = page.locator('.match-dialog-backdrop:visible').last(),
    search = modal.getByPlaceholder('ค้นหาชื่อหรือเลขสมาชิก');
  for (const group of ['21', '24', '27/29']) {
    await search.fill(group);
    const row = modal.getByText(group, { exact: true }).locator('..');
    await row.locator('select').selectOption('เบา');
    await page.waitForTimeout(450);
  }
  await modal.getByRole('button', { name: 'ปิด modal' }).click();
  const before = await get(),
    ids = [21, 24, 27, 29];
  for (const id of ids)
    assert(
      before.players.find((p) => p.id === id).coupon,
      'Coupon not saved ' + id,
    );
  const response = page.waitForResponse(
    (r) =>
      r.url().includes(route + '/random') && r.request().method() === 'POST',
  );
  await page.getByRole('button', { name: 'สุ่มคู่', exact: true }).click();
  assert((await response).ok());
  const after = await get();
  const newMatch = after.pending.find(
    (m) => !before.pending.some((old) => old.id === m.id),
  );
  assert(newMatch);
  assert.deepEqual(
    [newMatch.a1, newMatch.a2, newMatch.b1, newMatch.b2].sort((a, b) => a - b),
    ids,
  );
  assert(
    [newMatch.a1, newMatch.a2].every((id) => [27, 29].includes(id)) ||
      [newMatch.b1, newMatch.b2].every((id) => [27, 29].includes(id)),
  );
  result.checks.push(
    'real player coupons saved; four actual players randomly paired; existing couple kept together',
  );
  await menu('สมาชิก', 'players');
  if (after.session.allowMatchGuestEntry) {
    const entry = page.getByRole('combobox', {
      name: 'ชื่อขาจรหรือค้นหาสมาชิกด้วยชื่อหรือเบอร์โทร',
    });
    const name = 'QA Real Data Guest ' + Date.now();
    const add = page.waitForResponse(
      (r) =>
        r.url().includes(route + '/players') && r.request().method() === 'POST',
    );
    await entry.fill(name);
    await entry.press('Enter');
    assert((await add).ok());
    const row = page.getByTestId('player-row').filter({ hasText: name });
    await page.getByPlaceholder('ค้นหาชื่อหรือเลขสมาชิก').fill(name);
    await row.waitFor();
    const newPlayer = (await get()).players.find((p) => p.name === name);
    assert(newPlayer.active);
    page.on('dialog', async (d) => {
      await d.accept(d.type() === 'prompt' ? 'QA clone test' : undefined);
    });
    const withdraw = page.waitForResponse(
      (r) =>
        r.url().includes(route + '/players/' + newPlayer.id + '/withdraw') &&
        r.request().method() === 'POST',
    );
    await row.getByTestId('withdraw-player').click();
    assert((await withdraw).ok());
    const withdrawn = page
      .getByTestId('withdrawn-players')
      .filter({ hasText: name });
    await withdrawn.waitFor();
    const restore = page.waitForResponse(
      (r) =>
        r
          .url()
          .includes(
            route + '/players/' + newPlayer.id + '/restore-withdrawn',
          ) && r.request().method() === 'POST',
    );
    await withdrawn.getByRole('button', { name: 'คืนสถานะ' }).click();
    assert((await restore).ok());
    assert((await get()).players.find((p) => p.id === newPlayer.id).active);
    result.checks.push('guest added, withdrawn and restored');
  } else result.guestPolicy = 'disabled for this owner';
  assert.deepEqual(result.errors, []);
  await fs.writeFile(
    'artifacts/match-real-data/random-result.json',
    JSON.stringify(result, null, 2),
  );
  console.log(JSON.stringify(result, null, 2));
} finally {
  await browser.close();
}
