import { expect, test } from '@playwright/test';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const frontendURL = process.env.MATCH_QA_BASE_URL || 'http://localhost:5273';
const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
test.use({ storageState: path.join(root, '.auth/match-owner-a.json') });

test('MATCH-RENEW-001 Match login, responsive menus, share views and LiveShare render', async ({ page }) => {
  test.setTimeout(120_000);
  const failures: string[] = [];
  page.on('response', response => {
    if (response.url().includes('/api/') && response.status() >= 500) failures.push(response.url());
  });
  await page.context().clearCookies();
  await page.goto(frontendURL);
  await expect(page.locator('.match-login-form')).toBeVisible();
  await page.screenshot({ path: test.info().outputPath('login-desktop.png'), fullPage: true });
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(page.locator('.match-login-form')).toBeVisible();
  await page.screenshot({ path: test.info().outputPath('login-mobile.png'), fullPage: true });
  await page.getByPlaceholder('admin@example.com').fill('qa.owner.a@example.invalid');
  await page.locator('input[type=password]').fill('QaPass123!');
  await page.locator('input[type=password]').press('Enter');
  await expect(page.locator('.match-page-admin-supervisor')).toBeVisible();

  const menus = [
    ['แดชบอร์ด', 'dashboard'], ['สมาชิก', 'players'], ['จัดคู่', 'live-match'],
    ['รอคิว', 'queue'], ['แข่งอยู่', 'live-board'], ['ประวัติ', 'history'],
    ['ตั้งค่า', 'settings'], ['วิธีใช้', 'help'],
  ];
  for (const width of [1440, 768, 390]) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto(frontendURL + '/?session=qa-session-a&tab=dashboard');
    const nav = page.locator(width >= 1024 ? '.match-sidebar' : '.match-mobile-nav');
    await expect(nav).toBeVisible();
    for (const [label, section] of menus) {
      await nav.getByRole('button', { name: label, exact: true }).click();
      await expect(page.locator('.match-page-' + section)).toBeVisible();
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 2), width + ' ' + section).toBeTruthy();
      if (section === 'dashboard') await page.screenshot({ path: test.info().outputPath('dashboard-' + width + '.png'), fullPage: true });
    }
    const mode = page.getByTitle('Dark mode');
    if (await mode.isVisible()) await mode.click();
    await expect(page.locator('html')).toHaveClass(/dark/);
    await nav.getByRole('button', { name: 'แดชบอร์ด', exact: true }).click();
    await page.screenshot({ path: test.info().outputPath('dashboard-dark-' + width + '.png'), fullPage: true });
    for (const [label, section] of menus) {
      await nav.getByRole('button', { name: label, exact: true }).click();
      await expect(page.locator('.match-page-' + section)).toBeVisible();
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 2), 'dark ' + width + ' ' + section).toBeTruthy();
    }
    await page.getByTitle('Light mode').click();
  }
  for (const view of ['players', 'queue']) {
    await page.goto(frontendURL + '/?session=qa-session-a&view=' + view);
    await expect(page.locator('.match-page-shared-' + view)).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 2)).toBeTruthy();
    await page.screenshot({ path: test.info().outputPath('shared-' + view + '.png'), fullPage: true });
  }
  await page.goto(frontendURL + '/?session=qa-renew-liveshare&tab=liveShareHours');
  await expect(page.locator('.match-page-live-share-hours')).toBeVisible();
  await page.screenshot({ path: test.info().outputPath('live-share-hours.png'), fullPage: true });
  const hours = page.locator('.match-page-live-share-hours');
  const courtHour = hours.locator('input[type=checkbox]').first();
  await expect(courtHour).toBeEnabled();
  const previous = await courtHour.isChecked();
  await courtHour.setChecked(!previous);
  const saveHours = page.waitForResponse(response => response.url().includes('/live-share-hours') && response.request().method() === 'PUT');
  await hours.getByRole('button', { name: 'Save', exact: true }).click();
  expect((await saveHours).ok()).toBeTruthy();
  await page.reload();
  await expect(courtHour).toHaveJSProperty('checked', !previous);
  await courtHour.setChecked(previous);
  const restoreHours = page.waitForResponse(response => response.url().includes('/live-share-hours') && response.request().method() === 'PUT');
  await hours.getByRole('button', { name: 'Save', exact: true }).click();
  expect((await restoreHours).ok()).toBeTruthy();
  expect(failures).toEqual([]);
});

test('MATCH-RENEW-002 Match pairing, queue, active match and history mutation workflow', async ({ page }) => {
  test.setTimeout(60_000);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(frontendURL + '/?session=qa-renew-match&tab=livematch');
  const nav = page.locator('.match-mobile-nav');
  const pairing = page.locator('.match-page-live-match');
  await expect(pairing).toBeVisible();
  await pairing.getByRole('button', { name: 'Random', exact: true }).click();
  await pairing.getByRole('button', { name: 'ยืนยัน', exact: true }).first().click();
  await nav.getByRole('button', { name: 'รอคิว', exact: true }).click();
  const queue = page.locator('.match-page-queue');
  await expect(queue.locator('article')).toHaveCount(1);
  await page.screenshot({ path: test.info().outputPath('queue-mobile.png'), fullPage: true });
  await queue.locator('article select').selectOption({ index: 1 });
  await queue.getByRole('button', { name: 'เริ่ม', exact: true }).click();
  const start = page.getByRole('button', { name: 'เริ่มเกม', exact: true });
  if (await start.isVisible()) await start.click();
  await nav.getByRole('button', { name: 'แข่งอยู่', exact: true }).click();
  const live = page.locator('.match-page-live-board');
  await page.screenshot({ path: test.info().outputPath('liveboard-mobile.png'), fullPage: true });
  const shared = await page.context().newPage();
  await shared.setViewportSize({ width: 1920, height: 1080 });
  await shared.goto(frontendURL + '/?session=qa-renew-match&view=queue');
  await expect(shared.locator('.shared-flight-row--live')).toBeVisible();
  await shared.screenshot({ path: test.info().outputPath('liveboard-tv.png') });
  await shared.close();
  await live.getByRole('button', { name: 'จบ', exact: true }).click();
  await page.getByPlaceholder('หมายเหตุหลังจบเกม').fill('QA renew workflow');
  await page.getByRole('button', { name: 'บันทึกผล', exact: true }).click();
  await nav.getByRole('button', { name: 'ประวัติ', exact: true }).click();
  await expect(page.getByTestId('match-history-item').first()).toContainText('QA renew workflow');
});
