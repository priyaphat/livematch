import { chromium } from 'playwright';
import fs from 'node:fs/promises';
import assert from 'node:assert/strict';
const tag = process.argv[2] || 'after';
const dir = 'qa/pos-regression/artifacts/queue-vs/';
await fs.mkdir(dir, { recursive: true });
const browser = await chromium.launch();
const page = await browser.newPage({
  viewport: { width: 1920, height: 1080 },
  serviceWorkers: 'block',
  ...(tag === 'preview'
    ? { recordVideo: { dir, size: { width: 1280, height: 720 } } }
    : {}),
});
const errors = [];
let clipRequests = 0;
page.on('request', r => {
  // Vite's dev module (.webm?import) only returns the URL.
  if (r.resourceType() === 'fetch' && /queue-elements.*\.webm/.test(r.url())) clipRequests++;
});
page.on('pageerror', (e) => {
  errors.push(e.message);
  console.error(e.message);
});
let sequence = 0,
  court = 'สนาม 2',
  matchId = 21;
const names =
  tag === 'preview'
    ? ['วายุ', 'แพรว', 'ธันวา', 'นีน่า']
    : ['ประวัติ', 'Nina', 'Save', 'ธนกฤต'];
const players = names.map((name, i) => ({ id: i + 1, name, active: true }));
const queue = [
  { id: 21, court: '-', level: 'middle', a1: 1, a2: 2, b1: 3, b2: 4 },
  { id: 22, court: '-', level: 'middle', a1: 1, a2: 0, b1: 2, b2: 0 },
];
await page.route('**/api/**', async (route) => {
  const url = new URL(route.request().url());
  let data = {};
  if (url.pathname.endsWith('/state'))
    data = {
      session: { id: 'test-vs', name: 'VS Test' },
      players,
      queue,
      pending: [],
      history: [],
      live: [],
      settings: { courtNames: ['สนาม 2'], matchStartAnimationEnabled: true },
      queueAnnouncement: { sequence, matchId, court },
    };
  if (url.pathname.endsWith('/queue-announcement'))
    data = { queueAnnouncement: { sequence, matchId, court } };
  await route.fulfill({ json: data });
});
page.setDefaultTimeout(9000);
const intro = page.getByTestId('match-start-showcase');
const url =
  'http://localhost:' +
  (process.env.VS_PORT || (tag === 'before' ? '5373' : '5273')) +
  '/?view=queue&session=test-vs';
const results = [];
try {
  await page.addInitScript(() => {
    const fetch0 = window.fetch;
    window.fetch = async (...args) => {
      const res = await fetch0(...args);
      if (String(args[0]).includes('/queue-announcement'))
        window.received = performance.now();
      return res;
    };
  });
  await page.goto(url);
  await page.locator('.shared-next-fight-row').first().waitFor();
  if (tag === 'preview') {
    sequence++;
    await intro.waitFor();
    await page.waitForTimeout(2100);
    await page.screenshot({ path: dir + 'preview.png' });
    await intro.waitFor({ state: 'detached' });
    await page.waitForTimeout(500);
    const video = page.video();
    await page.close();
    await video.saveAs(dir + 'vs-demo.webm');
    await video.delete();
  } else {
    for (let i = 0; i < 3; i++) {
      await page.evaluate(() => {
        window.done = null;
        let readableMs = null;
        const times = [];
        const draw = (ts) => {
          if (
            !times.length &&
            document.querySelector('.match-showcase-nameplate')
          )
            window.delay = performance.now() - window.received;
          if (
            times.length ||
            document.querySelector('.match-showcase-nameplate')
          )
            times.push(ts);
          if (times.length && readableMs === null) {
            const names = [
              ...document.querySelectorAll('.match-showcase-nameplate strong'),
            ];
            if (
              names.length === 4 &&
              names.every((name) => {
                const rect = name.getBoundingClientRect();
                if (
                  rect.left < 0 ||
                  rect.right > innerWidth ||
                  rect.width === 0
                )
                  return false;
                for (let el = name; el; el = el.parentElement)
                  if (Number(getComputedStyle(el).opacity) < 0.95) return false;
                return true;
              })
            )
              readableMs = Math.round(performance.now() - window.received);
          }
          if (times.length && ts - times[0] >= 4900) {
            const gaps = times
              .slice(1)
              .map((v, i) => v - times[i])
              .sort((a, b) => a - b);
            window.done = {
              firstFrameMs: Math.round(window.delay),
              readableMs,
              frames: times.length,
              p95: Number(gaps[Math.floor(gaps.length * 0.95)].toFixed(1)),
              over25ms: gaps.filter((x) => x > 25).length,
            };
          } else requestAnimationFrame(draw);
        };
        requestAnimationFrame(draw);
      });
      sequence++;
      await intro.waitFor();
      await page.waitForFunction(() => window.done);
      results.push(await page.evaluate(() => window.done));
      await intro.waitFor({ state: 'detached' });
    }
    console.log(results);
    assert.ok(results.every((r) => Number.isFinite(r.readableMs)));
    await fs.writeFile(dir + tag + '.json', JSON.stringify(results, null, 2));
    if (tag !== 'before') {
      sequence++;
      await intro.waitFor();
      await page.waitForTimeout(1300);
      assert.ok(await intro.locator('video').evaluate(v =>
        v.muted && v.loop && !v.paused && v.currentTime > 0.3));
      assert.equal(clipRequests, 1, 'Reuse one loop across four games');
      await page.screenshot({ path: dir + 'doubles.png' });
      assert.match(await intro.innerText(), /ประวัติ/);
      assert.match(await intro.innerText(), /สนาม 2/);
      await intro.waitFor({ state: 'detached' });
      await page.evaluate(() =>
        localStorage.setItem('livematch.language', 'en'),
      );
      players[0].avatarUrl = '/broken-qa-image.png';
      await page.route('**/broken-qa-image.png', (r) =>
        r.fulfill({ status: 404 }),
      );
      await page.setViewportSize({ width: 800, height: 1000 });
      await page.reload();
      await page.locator('.shared-next-fight-row').first().waitFor();
      matchId = 22;
      sequence++;
      await intro.waitFor();
      await page.waitForTimeout(1200);
      await page.screenshot({ path: dir + 'singles-en.png' });
      assert.equal(await intro.locator('.match-showcase-player').count(), 2);
      assert.match(await intro.innerText(), /ประวัติ/);
      assert.match(await intro.innerText(), /COURT 2/i);
      assert.equal(await intro.locator('.avatar').count(), 2);
      assert.equal(await intro.locator('img').count(), 0);
      await page.setViewportSize({ width: 390, height: 840 });
      await intro.waitFor({ state: 'hidden' });
      await page.setViewportSize({ width: 1024, height: 768 });
      await page.emulateMedia({ reducedMotion: 'reduce' });
      const beforeReduced = clipRequests;
      players[0].name = 'ณัฐวุฒิ แบดมินตัน';
      players[0].avatarUrl =
        'data:image/svg+xml,<svg xmlns="http://www.w3.org/2000/svg" width="48" height="48"><rect width="48" height="48" fill="orange"/></svg>';
      await page.reload();
      await page.locator('.shared-next-fight-row').first().waitFor();
      matchId = 21;
      sequence++;
      await intro.waitFor();
      await intro.locator('.avatar.A1').waitFor({ state: 'detached' });
      assert.equal(await intro.locator('.avatar').count(), 3);
      assert.equal(await intro.locator('video').count(), 0);
      assert.equal(clipRequests, beforeReduced);
      assert.match(await intro.innerText(), /ณัฐวุฒิ แบดมินตัน/);
      assert.equal(
        await intro.evaluate(
          (el) => el.getAnimations({ subtree: true }).length,
        ),
        0,
      );
      assert.ok(
        await intro
          .locator('.match-showcase-nameplate')
          .evaluateAll((els) =>
            els.every(
              (el) =>
                el.scrollHeight <= el.clientHeight + 1 &&
                el.scrollWidth <= el.clientWidth + 1,
            ),
          ),
      );
      // Block just the effect. Keep the same portraits and poster through the call.
      await page.route('**/queue-elements*.webm*', route =>
        route.request().resourceType() === 'fetch' ? route.abort() : route.continue());
      await page.emulateMedia({ reducedMotion: 'no-preference' });
      await page.setViewportSize({ width: 800, height: 1000 });
      await page.reload();
      await page.locator('.shared-next-fight-row').first().waitFor();
      sequence++;
      await intro.waitFor();
      assert.equal(await intro.locator('video').count(), 0);
      assert.equal(await intro.locator('.match-showcase-player').count(), 4);
      await page.waitForTimeout(1200);
      assert.match(await intro.evaluate(el => getComputedStyle(el).backgroundImage), /queue-elements/);
      await page.screenshot({ path: dir + 'poster-tablet.png' });
      await intro.waitFor({ state: 'detached' });
    }
  }
  assert.deepEqual(errors, []);
} finally {
  await browser.close();
}
