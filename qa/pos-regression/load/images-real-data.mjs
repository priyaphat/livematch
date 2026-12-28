import { chromium } from 'playwright';
import { execFileSync } from 'node:child_process';
import assert from 'node:assert/strict';
const db = process.env.REAL_QA_DB;
assert(/^livematch_realqa_\d+$/.test(db));
const query = (sql) =>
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
  ).trim();
const browser = await chromium.launch();
const password = process.env.QA_PASSWORD;
const results = [];
try {
  for (const [app, port] of [
    ['Tournament', 5381],
    ['POS', 5375],
    ['Match', 5373],
  ]) {
    const page = await browser.newPage({
      serviceWorkers: 'block',
      viewport: { width: 1440, height: 900 },
    });
    const base = 'http://localhost:' + port;
    page.setDefaultTimeout(14000);
    const urls = new Set();
    let inFlight = 0,
      peak = 0;
    let release;
    const hold = new Promise((r) => {
      release = r;
    });
    const slow =
      /\/api\/(?:public-tournament\/files\/|media\/|member-avatar\/|admin\/pos\/products\/[^/]+\/image)/;
    await page.route(slow, async (route) => {
      urls.add(route.request().url());
      inFlight++;
      peak = Math.max(peak, inFlight);
      await hold;
      inFlight--;
      await route.continue().catch(() => {});
    });
    try {
      let action;
      if (app === 'Tournament') {
        const tid = query(
          "select tournament_id from tournament_files where id like 'tfile-5b64%' limit 1",
        );
        const email = query(
          "select email from admin_users where id=(select admin_id from tournaments where id='" +
            tid +
            "')",
        );
        const login = await page.request.post(base + '/api/auth/login', {
          data: { email, password },
        });
        assert(login.ok(), 'Tournament login ' + login.status());
        const data = await (
          await page.request.get(base + '/api/tournament/dashboard')
        ).json();
        const token = data.items.find((t) => t.id === tid).publicToken;
        assert(token);
        await page.goto(
          base + '/?mode=public&tournament=' + encodeURIComponent(token),
          { waitUntil: 'domcontentloaded' },
        );
        await page
          .getByRole('button', { name: 'รายชื่อนักกีฬา', exact: true })
          .first()
          .click();
        action = async () => {
          await page
            .getByRole('button', { name: 'Match Center', exact: true })
            .first()
            .click();
          await page
            .getByPlaceholder(/ค้นหาชื่อทีม/)
            .first()
            .waitFor();
        };
      } else if (app === 'POS') {
        const email = query(
          "select email from admin_users where id=(select admin_id from pos_products where image_data<>'' and active and deleted_at is null group by admin_id order by count(*) desc limit 1)",
        );
        const login = await page.request.post(base + '/api/auth/pos/login', {
          data: { email, password, remember: false },
        });
        assert(login.ok(), 'POS login ' + login.status());
        await page.goto(base, { waitUntil: 'domcontentloaded' });
        const search = page.getByPlaceholder(/ค้นหาสินค้า หรือยิง/);
        await search.waitFor();
        action = async () => {
          await search.fill('zzno-results');
          await page.waitForFunction(
            () => !document.querySelector('img[src*="/products/"]'),
          );
        };
      } else {
        const id = query(
          'select p.session_id from players p join members m on m.id=p.member_id where p.active and m.avatar_version>0 group by 1 order by count(*) desc limit 1',
        );
        await page.goto(base + '/?view=players&session=' + id, {
          waitUntil: 'domcontentloaded',
        });
        action = async () => {
          await page.getByPlaceholder(/ค้นหาชื่อหรือเลข/).fill('zzno-results');
          await page.waitForFunction(
            () => !document.querySelector('img[src*="/member-avatar/"]'),
          );
        };
      }
      for (let i = 0; i < 60 && !inFlight; i++) await page.waitForTimeout(125);
      await page.waitForTimeout(650);
      assert(inFlight, 'no images');
      const pending = inFlight,
        started = Date.now();
      await action();
      const ms = Date.now() - started;
      release();
      let bytes = 0,
        original = 0,
        count = 0;
      const samples =
        app === 'Tournament'
          ? query(
              "select id from tournament_files where id like 'tfile-5b64%' or id like 'tfile-31d%' or id like 'tfile-5983%' or id like 'tfile-5d6%'",
            )
              .split('\n')
              .map(
                (id) =>
                  base +
                  '/api/public-tournament/files/' +
                  id +
                  '?token=' +
                  new URL(page.url()).searchParams.get('tournament') +
                  (process.env.BASELINE ? '' : '&thumb=1'),
              )
          : [...urls].slice(0, 4);
      for (const url of samples) {
        const orig = new URL(url);
        orig.searchParams.delete('thumb');
        const r = await page.request.get(url);
        const o = await page.request.get(orig.href);
        if (r.ok() && o.ok()) {
          bytes += (await r.body()).length;
          original += (await o.body()).length;
          count++;
        }
      }
      results.push({ app, peak, pending, ms, count, bytes, original });
      console.log(results.at(-1));
      if (!process.env.BASELINE) {
        assert(ms < 1500);
        assert(count && bytes < original);
        assert(peak <= 4);
      }
    } catch (e) {
      console.error(app, e.name, e.message.split('\n')[0].split('?')[0], {
        images: urls.size,
        buttons: await page.locator('button').count(),
      });
      process.exitCode = 1;
    } finally {
      release();
      await page.close();
    }
  }
} finally {
  await browser.close();
}
