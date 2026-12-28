import { chromium } from 'playwright';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';

const email = process.env.MATCH_UI_QA_EMAIL;
if (!/^qa-match-ui-[a-f0-9]+@example\.invalid$/.test(email || ''))
  throw Error('Specify a dedicated QA Match UI fixture');
const base = 'http://localhost:5273';
const output = path.resolve('qa/pos-regression/artifacts/match-workspace-v3');
await fs.mkdir(output, { recursive: true });
const browser = await chromium.launch();
const context = await browser.newContext({
  viewport: { width: 1440, height: 900 },
  serviceWorkers: 'block',
});
const page = await context.newPage();
page.setDefaultTimeout(12000);
const failures = [];
page.on('pageerror', (e) => failures.push(e.message));
page.on('response', (r) => {
  if (r.url().includes('/api/') && r.status() >= 500)
    failures.push(`${r.status()} ${r.url()}`);
});
const authHeader = async () => ({
  'x-csrf-token':
    (await context.cookies()).find((c) => c.name === 'livematch_csrf')?.value ||
    '',
});
const buttons = {
  dashboard: 'แดชบอร์ด',
  players: 'สมาชิก',
  livematch: 'จัดคู่',
  queue: 'รอคิว',
  liveboard: 'แข่งอยู่',
  history: 'ประวัติ',
  settings: 'ตั้งค่า',
  help: 'วิธีใช้',
  liveShareHours: 'ชั่วโมงเล่น',
};
const sections = {
  dashboard: 'dashboard',
  players: 'players',
  livematch: 'live-match',
  queue: 'queue',
  liveboard: 'live-board',
  history: 'history',
  settings: 'settings',
  help: 'help',
  liveShareHours: 'live-share-hours',
};
const nav = () =>
  page.locator(
    page.viewportSize().width >= 1024 ? '.match-sidebar' : '.match-mobile-nav',
  );
const gotoMenu = async (tab) => {
  await nav().getByRole('button', { name: buttons[tab], exact: true }).click();
  await page.locator('.match-page-' + sections[tab]).waitFor();
};
async function login(password) {
  await page.getByPlaceholder('admin@example.com').fill(email);
  await page.locator('input[type=password]').fill(password);
  await page.locator('input[type=password]').press('Enter');
  await page.locator('.match-page-admin-supervisor').waitFor();
}
async function getProfile() {
  const r = await page.request.get(base + '/api/admin/profile');
  assert(r.ok(), await r.text());
  return r.json();
}
async function openProfile() {
  await page.getByRole('button', { name: 'โปรไฟล์', exact: true }).click();
  const d = page.getByRole('dialog', { name: 'โปรไฟล์แอดมิน' });
  await d.locator('fieldset:not([disabled])').waitFor();
  return d;
}
const saveResponse = (suffix, method = 'PUT') =>
  page.waitForResponse(
    (r) => r.url().includes(suffix) && r.request().method() === method,
  );
async function ok(response) {
  assert(response.ok(), `${response.status()} ${await response.text()}`);
  return response.json();
}
async function assertFits(label) {
  assert(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth + 2,
    ),
    label + ' document overflows',
  );
}
async function setDark(dark) {
  const current = await page
    .locator('html')
    .evaluate((el) => el.classList.contains('dark'));
  if (current !== dark) {
    await page
      .getByTitle(dark ? 'Dark mode' : 'Light mode')
      .filter({ visible: true })
      .first()
      .click();
    await page.waitForFunction(
      (d) => document.documentElement.classList.contains('dark') === d,
      dark,
    );
  }
}
async function goAdmin() {
  await page.locator('[title="กลับ Admin dashboard"]:visible').first().click();
  await page.locator('.match-page-admin-supervisor').waitFor();
}
const opened = [];
try {
  await page.goto(base);
  await login('QaPass123!');
  let profile = await openProfile();
  const emailInput = profile.locator('input[type=email]');
  assert.equal(await emailInput.inputValue(), email);
  assert(await emailInput.evaluate((el) => el.readOnly));
  const rejected = await page.request.put(base + '/api/admin/profile', {
    headers: await authHeader(),
    data: {
      name: 'QA Match UI',
      email: email + '.changed',
      currentPassword: 'QaPass123!',
    },
  });
  assert.equal(rejected.status(), 400);
  assert.equal((await rejected.json()).code, 'owner_email_locked');
  await profile.getByLabel('ชื่อ', { exact: true }).fill('QA Profile Renew');
  await profile.getByLabel('เบอร์โทร', { exact: true }).fill('0812345678');
  const picture = Buffer.from(
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jp1sAAAAASUVORK5CYII=',
    'base64',
  );
  await profile
    .getByLabel('รูปโปรไฟล์', { exact: true })
    .setInputFiles({
      name: 'qa-profile.png',
      mimeType: 'image/png',
      buffer: picture,
    });
  await profile.getByAltText('รูปโปรไฟล์').waitFor();
  let saved = saveResponse('/api/admin/profile');
  await profile.getByRole('button', { name: 'บันทึก', exact: true }).click();
  await ok(await saved);
  await profile.waitFor({ state: 'hidden' });
  let data = await getProfile();
  assert.equal(data.name, 'QA Profile Renew');
  assert.equal(data.phone, '0812345678');
  assert.equal(data.email, email);
  assert(data.image.startsWith('data:image/png;base64,'));
  profile = await openProfile();
  await page.screenshot({
    path: path.join(output, 'profile-saved-desktop.png'),
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await assertFits('mobile profile');
  await profile.getByRole('button', { name: 'ยกเลิก', exact: true }).click();
  await setDark(true);
  profile = await openProfile();
  await page.screenshot({ path: path.join(output, 'profile-dark-mobile.png') });
  await profile.getByRole('button', { name: 'ยกเลิก', exact: true }).click();
  await setDark(false);
  profile = await openProfile();
  await profile.getByLabel('รหัสผ่านปัจจุบัน', { exact: true }).fill('wrong');
  await profile
    .getByLabel('รหัสผ่านใหม่', { exact: true })
    .fill('ChangedQA123!');
  saved = saveResponse('/api/admin/profile');
  await profile.getByRole('button', { name: 'บันทึก', exact: true }).click();
  assert.equal((await saved).status(), 403);
  await profile.getByRole('alert').waitFor();
  await profile
    .getByLabel('รหัสผ่านปัจจุบัน', { exact: true })
    .fill('QaPass123!');
  saved = saveResponse('/api/admin/profile');
  await profile.getByRole('button', { name: 'บันทึก', exact: true }).click();
  assert((await saved).ok());
  await page.getByPlaceholder('admin@example.com').waitFor();
  await login('ChangedQA123!');
  assert.equal((await getProfile()).email, email);
  console.log(
    'Profile: photo/name/phone, locked email API, wrong password, reauthentication passed',
  );
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.getByRole('button', { name: 'ค่าเริ่มต้น', exact: true }).click();
  let defaults = page.getByRole('dialog', { name: 'ค่าเริ่มต้น Session ใหม่' });
  await defaults.waitFor();
  const tabLabels = {
    system: 'ตั้งค่าระบบ',
    costs: 'ค่าใช้จ่ายและลูกแบด',
    courts: 'สนาม',
    match: 'LiveMatch',
    announcements: 'ประกาศ',
  };
  async function chooseTab(id) {
    await defaults
      .getByRole('navigation')
      .getByRole('button', { name: new RegExp('^' + tabLabels[id]) })
      .click();
    const content = defaults.locator(`[data-settings-section="${id}"]`);
    await content.waitFor();
    return content;
  }
  async function saveDefaults(suffix) {
    const pending = saveResponse(suffix);
    await defaults.getByRole('button', { name: 'บันทึก', exact: true }).click();
    const r = await pending;
    const value = await ok(r);
    await defaults
      .getByRole('button', { name: 'บันทึก', exact: true })
      .waitFor();
    return value;
  }
  let area = await chooseTab('system');
  await area.getByPlaceholder('LiveMatch').fill('QA Match Paper');
  await saveDefaults('/api/admin/profile-branding');
  area = await chooseTab('costs');
  await area.getByLabel(/ค่าสนามต่อชั่วโมง liveShare/).fill('140');
  const brand = area.getByPlaceholder('ชื่อยี่ห้อลูกแบด').last();
  await brand.fill('QA Shuttle');
  await area.getByLabel('ราคาเริ่มต้น').fill('72');
  await area.getByRole('button', { name: 'เพิ่ม', exact: true }).click();
  await saveDefaults('/api/admin/default-settings');
  await page.screenshot({
    path: path.join(output, 'defaults-costs-desktop.png'),
  });
  area = await chooseTab('courts');
  await area.getByPlaceholder('ชื่อสนามใหม่').fill('สนาม QA');
  await area.getByRole('button', { name: 'เพิ่มสนาม', exact: true }).click();
  await saveDefaults('/api/admin/default-settings');
  area = await chooseTab('match');
  const announcement = 'สนาม {court} {pause} คุณ {a} คุณ {b} คุณ {c} คุณ {d}';
  await area.locator('textarea').fill(announcement);
  await area.getByPlaceholder('ระดับใหม่').fill('QA Level');
  await area.getByRole('button', { name: 'เพิ่มระดับ', exact: true }).click();
  const guest = area.getByRole('checkbox').filter({ visible: true }).last(); // the sole guest policy checkbox in this section
  await guest.setChecked(false);
  await saveDefaults('/api/admin/default-settings');
  await guest.setChecked(true);
  await saveDefaults('/api/admin/default-settings');
  area = await chooseTab('announcements');
  await area.getByRole('button', { name: 'เพิ่มประกาศ' }).click();
  await area.getByPlaceholder('ข้อความประกาศที่ 1').fill('ประกาศทดสอบ QA');
  await saveDefaults('/api/admin/default-settings');
  await defaults.getByRole('button', { name: 'ยกเลิก', exact: true }).click();
  await page.reload();
  await page.locator('.match-page-admin-supervisor').waitFor();
  await page.getByRole('button', { name: 'ค่าเริ่มต้น', exact: true }).click();
  defaults = page.getByRole('dialog', { name: 'ค่าเริ่มต้น Session ใหม่' });
  area = await chooseTab('system');
  assert.equal(
    await area.getByPlaceholder('LiveMatch').inputValue(),
    'QA Match Paper',
  );
  area = await chooseTab('costs');
  assert.equal(
    await area.getByLabel(/ค่าสนามต่อชั่วโมง liveShare/).inputValue(),
    '140',
  );
  assert(
    (
      await area
        .locator('input')
        .evaluateAll((nodes) => nodes.map((n) => n.value))
    ).includes('QA Shuttle'),
  );
  area = await chooseTab('courts');
  assert(
    (
      await area
        .locator('input')
        .evaluateAll((nodes) => nodes.map((n) => n.value))
    ).includes('สนาม QA'),
  );
  area = await chooseTab('match');
  assert.equal(await area.locator('textarea').inputValue(), announcement);
  assert(
    (
      await area
        .locator('input')
        .evaluateAll((nodes) => nodes.map((n) => n.value))
    ).includes('QA Level'),
  );
  area = await chooseTab('announcements');
  assert.equal(
    await area.getByPlaceholder('ข้อความประกาศที่ 1').inputValue(),
    'ประกาศทดสอบ QA',
  );
  await page.setViewportSize({ width: 390, height: 844 });
  await assertFits('mobile defaults');
  await page.screenshot({
    path: path.join(output, 'defaults-announcements-mobile.png'),
  });
  await defaults.getByRole('button', { name: 'ยกเลิก', exact: true }).click();
  console.log('Five default tabs saved and persisted after reload');
  async function createSession(type) {
    await page
      .getByRole('button', { name: 'สร้าง session', exact: true })
      .click();
    const modal = page.getByRole('dialog', { name: 'สร้าง session' });
    await modal.getByPlaceholder('ชื่อ session').fill('QA Workspace ' + type);
    await modal
      .getByRole('button', { name: new RegExp('^' + type, 'i') })
      .click();
    const pending = saveResponse('/api/admin/sessions', 'POST');
    await modal.getByRole('button', { name: 'สร้าง', exact: true }).click();
    const record = await ok(await pending);
    await page.locator('.match-page-dashboard').waitFor();
    return record.state;
  }
  const match = await createSession('liveMatch');
  assert(match.settings.courtNames.includes('สนาม QA'));
  assert(match.settings.levels.includes('QA Level'));
  assert.equal(match.settings.announcementTemplate, announcement);
  await gotoMenu('players');
  const entry = page.getByRole('combobox', {
    name: 'ชื่อขาจรหรือค้นหาสมาชิกด้วยชื่อหรือเบอร์โทร',
  });
  async function addGuest(name) {
    await entry.fill(name);
    const saved = page.waitForResponse(
      (r) => r.url().includes('/players') && r.request().method() === 'POST',
    );
    await entry.press('Enter');
    await ok(await saved);
    await page.getByTestId('player-row').filter({ hasText: name }).waitFor();
  }
  await addGuest('QA Match Guest');
  await page.getByRole('button', { name: 'QR ลิงก์สมาชิก' }).click();
  await page.getByAltText('QR code', { exact: true }).waitFor();
  await page.getByRole('button', { name: 'กลับ', exact: true }).click();
  await gotoMenu('queue');
  await page.getByRole('button', { name: 'QR แสดงคิว' }).click();
  await page.getByAltText('QR code', { exact: true }).waitFor();
  await page.getByRole('button', { name: 'กลับ', exact: true }).click();
  await gotoMenu('settings');
  for (const label of [
    'ทั่วไป',
    'ค่าใช้จ่าย',
    'สนาม',
    'เวลารอเล่น',
    'ริโบโร่',
    'จัดคู่ / เสียง',
  ]) {
    await page
      .getByRole('navigation', { name: 'หมวดตั้งค่า Session' })
      .getByRole('button', { name: new RegExp('^' + label) })
      .click();
  }
  await goAdmin();
  const share = await createSession('liveShare');
  assert.equal(share.settings.courtFeePerHour, 140);
  assert(share.settings.courtNames.includes('สนาม QA'));
  await gotoMenu('players');
  await addGuest('QA Share A');
  await addGuest('QA Share B');
  await gotoMenu('liveShareHours');
  const matrices = page.locator('.match-hours-matrix');
  assert.equal(await matrices.count(), 3);
  await page.getByRole('button', { name: '+ ชั่วโมง', exact: true }).click();
  const court = matrices.nth(0).locator('tbody tr').first();
  await court.locator('input[type=checkbox]').nth(0).check();
  await court.locator('input[type=checkbox]').nth(4).check();
  await matrices.nth(1).locator('input[type=number]').first().fill('2');
  const playerA = matrices
      .nth(2)
      .locator('tbody tr')
      .filter({ hasText: 'QA Share A' }),
    playerB = matrices
      .nth(2)
      .locator('tbody tr')
      .filter({ hasText: 'QA Share B' });
  for (const player of [playerA, playerB]) {
    for (const i of [0, 4]) {
      const cell = player.locator('input[type=checkbox]').nth(i);
      await cell.evaluate((el) =>
        el.scrollIntoView({ block: 'center', inline: 'center' }),
      );
      await cell.check();
    }
  }
  const expected =
    Math.ceil(
      (140 +
        2 * Number(share.settings.shuttleFee || 0) +
        Number(share.settings.sessionFee || 0) / 2) /
        2,
    ) + Math.ceil((140 + Number(share.settings.sessionFee || 0) / 2) / 2);
  const costText = await playerA.locator('td').last().innerText();
  assert.equal(
    Number(costText.split('\n')[0].replace(/[^\d.]/g, '')),
    expected,
  );
  saved = saveResponse('/live-share-hours');
  await page.getByRole('button', { name: 'บันทึก', exact: true }).click();
  await ok(await saved);
  await page.reload();
  await page.locator('.match-page-live-share-hours').waitFor();
  assert(await court.locator('input[type=checkbox]').nth(4).isChecked());
  assert(await playerB.locator('input[type=checkbox]').nth(4).isChecked());
  assert.equal(
    await matrices.nth(1).locator('input[type=number]').first().inputValue(),
    '2',
  );
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.screenshot({
    path: path.join(output, 'after-live-share-desktop.png'),
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await assertFits('mobile LiveShare matrices');
  await page.screenshot({
    path: path.join(output, 'after-live-share-mobile.png'),
  });
  console.log(
    'LiveShare: added hour, checked court/players, 2 shuttles, saved/reloaded, calculated cost',
    expected,
  );
  await gotoMenu('players');
  const paidRow = page
    .getByTestId('player-row')
    .filter({ hasText: 'QA Share A' });
  await paidRow.getByRole('button', { name: 'ชำระเงิน', exact: true }).click();
  await page
    .getByRole('dialog', { name: 'รายละเอียดการชำระเงิน' })
    .getByRole('button', { name: 'ชำระ', exact: true })
    .click();
  await page
    .getByRole('alertdialog')
    .getByRole('button', { name: 'ใช่', exact: true })
    .click();
  await paidRow
    .getByRole('button', { name: 'ยกเลิกการชำระ', exact: true })
    .waitFor();
  await page.reload();
  await paidRow
    .getByRole('button', { name: 'ยกเลิกการชำระ', exact: true })
    .waitFor();
  console.log('LiveShare cash payment saved and persisted');
  for (const width of [1440, 768, 390]) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto(base + `/?session=${share.session.id}&tab=dashboard`);
    for (const dark of [false, true]) {
      await setDark(dark);
      for (const key of Object.keys(buttons)) {
        await gotoMenu(key);
        await assertFits(`${width} ${dark} ${key}`);
        opened.push({ width, dark, menu: key });
      }
    }
  }
  for (const id of [match.session.id, share.session.id])
    for (const view of ['players', 'queue'])
      for (const width of [390, 1920]) {
        await page.setViewportSize({
          width,
          height: width === 1920 ? 1080 : 844,
        });
        await page.goto(base + `/?session=${id}&view=${view}`);
        await page.locator('.match-page-shared-' + view).waitFor();
        await assertFits(`public ${view} ${width}`);
        await page.screenshot({
          path: path.join(
            output,
            `shared-${id === share.session.id ? 'share' : 'match'}-${view}-${width}.png`,
          ),
        });
      }
  assert.deepEqual(failures, []);
  const result = {
    profile: true,
    adminDefaults: 5,
    match: match.session.id,
    liveShare: share.session.id,
    liveSharePlayerCost: expected,
    menuVisits: opened.length,
    publicVisits: 8,
    failures,
  };
  await fs.writeFile(
    path.join(output, 'workspace-result.json'),
    JSON.stringify(result, null, 2),
  );
  console.log(JSON.stringify(result, null, 2));
} finally {
  await browser.close();
}
