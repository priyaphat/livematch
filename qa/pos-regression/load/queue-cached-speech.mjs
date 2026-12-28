// Use a local copy of the database with test-only passwords, never a live account.
// Serve only the exact saved Thai MP3 for the text requested, with no cloud calls.
import { chromium } from 'playwright';
import { createHash } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import assert from 'node:assert/strict';
const db = process.env.REAL_QA_DB;
assert(/^livematch_realqa_\d+$/.test(db));
const base = 'http://localhost:5373';
const browser = await chromium.launch();
try {
  for (const id of process.argv.slice(2)) {
    assert(/^session-[a-z0-9]+$/.test(id));
    const email = execFileSync(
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
        "select email from admin_users where id=(select admin_id from sessions where id='" +
          id +
          "')",
      ],
      { encoding: 'utf8' },
    ).trim();
    const admin = await browser.newPage({
      serviceWorkers: 'block',
      viewport: { width: 1440, height: 900 },
    });
    const display = await browser.newPage({
      serviceWorkers: 'block',
      viewport: { width: 1440, height: 900 },
    });
    const login = await admin.request.post(base + '/api/auth/login', {
      data: { email, password: process.env.QA_PASSWORD },
    });
    assert(login.ok(), 'QA sign-in ' + login.status());
    let text = '',
      bytes = 0;
    await admin.route('**/announcement-audio', async (route) => {
      text = route.request().postDataJSON().text;
      const key = createHash('sha256')
        .update(['v2', 'th-TH-Standard-A', '0.820', text].join('\x00'))
        .digest('hex');
      const body = execFileSync('docker', [
        'exec',
        'livematch-backend-1',
        'cat',
        '/var/cache/livematch-tts/' + key + '.mp3',
      ]);
      bytes = body.length;
      await route.fulfill({ contentType: 'audio/mpeg', body });
    });
    await admin.addInitScript(() => {
      window.events = [];
      const play = HTMLMediaElement.prototype.play;
      HTMLMediaElement.prototype.play = function () {
        const source = this.src.startsWith('blob:') ? 'speech' : 'bell';
        for (const name of ['playing', 'ended'])
          this.addEventListener(
            name,
            () =>
              window.events.push({
                source,
                name,
                time: Date.now(),
                duration: this.duration,
              }),
            { once: true },
          );
        return play.call(this);
      };
    });
    await Promise.all([
      admin.goto(base + '/?session=' + id + '&tab=queue'),
      display.goto(base + '/?view=queue&session=' + id),
    ]);
    const select = admin.locator('.match-page-queue select:visible').first();
    await select.selectOption({ index: 1 }, { timeout: 9000 });
    await display.locator('.shared-next-fight-row').first().waitFor();
    // Timestamp the rendered frame in the browser, independently of how
    // frequently Playwright polls its locator on a busy machine.
    await display.evaluate(() => {
      function sample() {
        const scene = document.querySelector('.match-start-showcase');
        if (scene) window.shown ??= Date.now();
        else if (window.shown) {
          window.hiddenAt = Date.now();
          return;
        }
        requestAnimationFrame(sample);
      }
      requestAnimationFrame(sample);
    });
    await admin
      .getByRole('button', { name: 'ประกาศชื่อ', exact: true })
      .click();
    const scene = display.getByTestId('match-start-showcase');
    await scene.waitFor({ timeout: 6500 });
    await display.waitForFunction(() => window.shown);
    const shown = await display.evaluate(() => window.shown);
    const court = await scene.locator('h2').textContent();
    const names = await scene
      .locator('.match-showcase-nameplate strong')
      .allTextContents();
    await admin.waitForFunction(
      () =>
        window.events.some((e) => e.source === 'speech' && e.name === 'ended'),
      null,
      { timeout: 24000 },
    );
    const events = await admin.evaluate(() => window.events);
    const end = events.find((e) => e.source === 'speech' && e.name === 'ended');
    const photos = await scene.locator('img').count();
    await scene.waitFor({ state: 'detached', timeout: 6000 });
    await display.waitForFunction(() => window.hiddenAt);
    const hidden = await display.evaluate(() => window.hiddenAt);
    console.log({
      court,
      players: names.length,
      photos,
      bytes,
      voiceMs: Math.round(end.duration * 1000),
      startDelta: events[0].time - shown,
      heldMs: hidden - shown,
      afterEnd: hidden - end.time,
    });
    assert(text.includes(court) && names.every((name) => text.includes(name)));
    assert(bytes > 0 && hidden >= end.time && shown < end.time);
    assert(Math.abs(events[0].time - shown) < 500);
    await admin.close();
    await display.close();
  }
} finally {
  await browser.close();
}
