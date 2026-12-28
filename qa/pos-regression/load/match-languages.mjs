import { chromium } from 'playwright';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
const base = 'http://localhost:5273';
const email = process.env.MATCH_UI_QA_EMAIL;
const pass = process.env.MATCH_UI_QA_PASSWORD;
const sessions = [process.env.MATCH_UI_QA_MATCH, process.env.MATCH_UI_QA_SHARE];
assert(
  /^qa-match-ui-[a-f0-9]+@example\.invalid$/.test(email) &&
    pass &&
    sessions.every((s) => /^session-[\da-f]+$/.test(s)),
  'Use dedicated QA Match UI fixtures',
);
const browser = await chromium.launch();
const page = await browser.newPage({
  serviceWorkers: 'block',
  viewport: { width: 1440, height: 900 },
});
const output = 'qa/pos-regression/artifacts/queue-vs/';
await fs.mkdir(output, { recursive: true });
page.setDefaultTimeout(9000);
const checks = [],
  errors = [];
page.on('pageerror', (err) => errors.push(err.message));
let language = 'th';
async function inspect(name) {
  await page.waitForTimeout(110);
  const r = await page.evaluate(() => {
    const text = document.body.innerText;
    const extra = [
      ...document.querySelectorAll('[aria-label],[placeholder],[title]'),
    ]
      .filter((el) => el.getClientRects().length)
      .map((el) =>
        ['aria-label', 'title', 'placeholder']
          .map((k) => el.getAttribute(k))
          .join(' '),
      )
      .join('\n');
    return {
      lang: document.documentElement.lang,
      overflow: document.documentElement.scrollWidth - innerWidth,
      thai: [
        ...new Set(
          (text + '\n' + extra)
            .split('\n')
            .filter((v) => /[ก-๙]/.test(v) && !v.includes('เปลี่ยนเป็นภาษาไทย'))
            .map((v) => v.trim()),
        ),
      ],
    };
  });
  assert.equal(r.lang, language);
  if (r.overflow > 2) errors.push([name, 'overflow', r.overflow]);
  // The fixture includes custom court names. They must stay as entered.
  const remaining = r.thai.filter((s) => s !== 'สนาม QA');
  if (language === 'en' && remaining.length)
    errors.push([name, remaining.slice(0, 14)]);
  checks.push({ name, language, ...r });
}
try {
  await page.goto(base);
  await page.locator('input[type=password]').waitFor();
  await inspect('login');
  await page.locator('.match-login-preferences button').first().click();
  language = 'en';
  await inspect('login');
  await page.getByPlaceholder('admin@example.com').fill(email);
  await page.locator('input[type=password]').fill(pass);
  await page.locator('input[type=password]').press('Enter');
  await page.locator('.match-page-admin-supervisor').waitFor();
  await inspect('admin');
  const button = (name) =>
    page.getByRole('button', { name, exact: true }).first();
  await button('Profile').click();
  await page.getByRole('dialog').locator('fieldset:not([disabled])').waitFor();
  await inspect('profile');
  await button('Close profile').click();
  await button('Defaults').click();
  const tabs = page.locator('.match-defaults-navigation button');
  await tabs.first().waitFor();
  for (let i = 0; i < (await tabs.count()); i++) {
    await tabs.nth(i).click();
    await inspect('defaults-' + i);
  }
  await button('Close dialog').click();
  for (const lang of ['en', 'th']) {
    language = lang;
    await page.evaluate(
      (l) => localStorage.setItem('livematch.language', l),
      lang,
    );
    for (const [index, session] of sessions.entries()) {
      await page.goto(base + '/?session=' + session + '&tab=dashboard');
      await page.locator('.match-page-dashboard').waitFor();
      for (const [width, dark] of [
        [1440, false],
        [390, true],
      ]) {
        await page.setViewportSize({ width, height: 900 });
        if (
          (await page.evaluate(() =>
            document.documentElement.classList.contains('dark'),
          )) !== dark
        )
          await page
            .getByTitle(dark ? 'Dark mode' : 'Light mode')
            .filter({ visible: true })
            .first()
            .click();
        const nav = page.locator(
          width > 1024 ? '.match-sidebar' : '.match-mobile-nav',
        );
        const sections = [
          'dashboard',
          'players',
          'live-match',
          'queue',
          'live-board',
          'history',
          'settings',
          ...(index ? ['live-share-hours'] : []),
          'help',
        ];
        for (const [i, section] of sections.entries()) {
          await nav.getByRole('button').nth(i).click();
          const panel = page.locator('.match-page-' + section);
          await panel.waitFor();
          await inspect([index, width, section].join('-'));
          if (section === 'live-match' && language === 'en' && index === 0) {
            for (const [label, close] of [
              ['Create team', 'Close'],
              ['Pair', 'Close dialog'],
              ['Skill coupon', 'Close dialog'],
            ]) {
              const opener = panel.getByRole('button', {
                name: label,
                exact: true,
              });
              if (await opener.isDisabled()) continue;
              await opener.click();
              await inspect('dialog-' + label + '-' + width);
              await page
                .locator('.match-dialog-backdrop')
                .getByRole('button', { name: close, exact: true })
                .first()
                .click();
            }
          }
          if (section === 'players' && language === 'en') {
            await button('Member link QR').click();
            await page.getByAltText('QR code', { exact: true }).waitFor();
            await inspect('players-qr');
            await button('Back').click();
          }
          if (section === 'settings') {
            const tabs = panel.locator('nav button');
            for (let i = 1; i < (await tabs.count()); i++) {
              await tabs.nth(i).click();
              await inspect(['settings', i, index, width].join('-'));
            }
          }
        }
      }
      await page.setViewportSize({ width: 1440, height: 900 });
      for (const view of ['queue', 'players']) {
        await page.goto(base + '/?view=' + view + '&session=' + session);
        await page.locator('.match-page-shared-' + view).waitFor();
        await inspect('shared-' + view);
        const switcher = page
          .locator('.match-page-shared-' + view + ' button[aria-label]:visible')
          .first();
        await switcher.click();
        language = lang === 'en' ? 'th' : 'en';
        await inspect('switched-' + view);
        await switcher.click();
        language = lang;
      }
    }
  }
  assert.deepEqual(errors, []);
  console.log('Checks', checks.length);
} catch (e) {
  console.log((await page.locator('body').innerText()).slice(0, 380));
  throw e;
} finally {
  await fs.writeFile(
    output + 'languages.json',
    JSON.stringify({ checks, errors }, null, 2),
  );
  await browser.close();
}
