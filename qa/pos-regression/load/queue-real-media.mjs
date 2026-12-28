import { chromium } from 'playwright';
import { execFileSync } from 'node:child_process';
import assert from 'node:assert/strict';
const db = process.env.REAL_QA_DB;
assert(/^livematch_realqa_\d+$/.test(db));
const base = 'http://localhost:5373';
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
const id = query(
  "select m.session_id from matches m join players p on p.session_id=m.session_id and p.id in(m.a1,m.a2,m.b1,m.b2) left join members u on u.id=p.member_id where m.phase='queue' group by 1 having count(distinct m.id)>=3 and count(*) filter(where avatar_version>0)>0 order by 1 limit 1",
);
assert(/^session-[a-z0-9]+$/.test(id));
const browser = await chromium.launch();
try {
  const a = await browser.newPage({
    serviceWorkers: 'block',
    viewport: { width: 1440, height: 900 },
  });
  const q = await browser.newPage({
    serviceWorkers: 'block',
    viewport: { width: 1920, height: 1080 },
  });
  for (const p of [a, q]) {
    p.setDefaultTimeout(12000);
    p.on('pageerror', (e) => console.error(e.name));
    p.on('response', (r) => {
      if (r.status() >= 400 && !r.url().includes('announcement-audio'))
        console.log(r.status(), new URL(r.url()).pathname.split('/').pop());
    });
  }
  const api = '/api/sessions/' + id;
  const login = await a.request.post(base + '/api/auth/login', {
    data: {
      email: query(
        "select email from admin_users where id=(select admin_id from sessions where id='" +
          id +
          "')",
      ),
      password: process.env.QA_PASSWORD,
    },
  });
  assert(login.ok(), 'QA sign-in ' + login.status());
  const state = await (
    await q.request.get(base + api + '/state?view=queue')
  ).json();
  const players = (m) =>
    [m.a1, m.a2, m.b1, m.b2]
      .map((id) => state.players.find((p) => p.id === id))
      .filter(Boolean);
  const withPhoto = state.queue.findIndex((m) =>
    players(m).some((p) => p.avatarUrl),
  );
  assert(withPhoto >= 0);
  const picks = [
    withPhoto,
    ...state.queue.map((_, i) => i).filter((i) => i !== withPhoto),
  ].slice(0, 3);
  const texts = [],
    posted = [];
  a.on('request', (r) => {
    if (r.url().endsWith('/announcement-audio'))
      texts.push(r.postDataJSON().text);
    if (r.url().endsWith('/announce')) posted.push(Date.now());
  });
  await a.addInitScript(() => {
    window.log = [];
    const mark = (event, data = '') =>
      window.log.push({ event, time: Date.now(), data });
    const proto = HTMLMediaElement.prototype;
    const play = proto.play;
    proto.play = function () {
      this.addEventListener('playing', () => mark('bell'), { once: true });
      return play.call(this);
    };
    let timers = [],
      end = 0;
    Object.defineProperty(window, 'speechSynthesis', {
      value: {
        getVoices: () => [{ lang: 'th-TH' }],
        resume() {},
        cancel() {
          timers.forEach(clearTimeout);
          timers = [];
          end = 0;
        },
        speak(u) {
          if (!u.volume) return;
          const start = Math.max(0, end - Date.now());
          const duration = 2500;
          timers.push(setTimeout(() => mark('speak', u.text), start));
          timers.push(
            setTimeout(() => {
              mark('end');
              u.onend?.();
            }, start + duration),
          );
          end = Date.now() + start + duration;
        },
      },
    });
    window.SpeechSynthesisUtterance = class {
      constructor(text) {
        this.text = text;
        this.volume = 1;
      }
    };
  });
  if (process.env.SLOW)
    await q.route('**/api/member-avatar/**', async (route) => {
      await new Promise((r) => setTimeout(r, 5500));
      await route.continue().catch(() => {});
    });
  if (process.env.BROKEN)
    await q.route('**/api/member-avatar/**', (route) => route.abort());
  await Promise.all([
    q.goto(base + '/?view=queue&session=' + id, {
      waitUntil: 'domcontentloaded',
    }),
    a.goto(base + '/?session=' + id + '&tab=queue'),
  ]);
  await q.locator('.shared-next-fight-row').first().waitFor();
  const sel = a.locator('.match-page-queue select:visible');
  await sel.first().waitFor();
  console.log('queued', await sel.count(), 'with photo', withPhoto);
  for (const [i, index] of picks.entries())
    await sel.nth(index).selectOption({ index: i + 1 });
  await q.evaluate(() => {
    window.log = [];
    let prev = null,
      frames = [];
    function tick(t) {
      const el = document.querySelector('.match-start-showcase');
      const last = window.log.at(-1);
      if (el !== prev) {
        if (prev) {
          const video = prev.querySelector('video');
          if (video) {
            const quality = video.getVideoPlaybackQuality();
            last.videoFrames = quality.totalVideoFrames;
            last.dropped = quality.droppedVideoFrames;
          }
          last.end = Date.now();
          last.fps = Math.round((1000 * frames.length) / (t - frames[0]));
          last.stalls = frames.filter(
            (f, i) => i && f - frames[i - 1] > 100,
          ).length;
        }
        if (el) {
          frames = [];
          window.log.push({
            court: el.querySelector('h2').textContent,
            time: Date.now(),
            names: [
              ...el.querySelectorAll('.match-showcase-nameplate strong'),
            ].map((s) => s.textContent),
            photos: [],
          });
        }
        prev = el;
      }
      if (el) {
        frames.push(t);
        const count = [...el.querySelectorAll('img')].filter(
          (i) => i.naturalWidth,
        ).length;
        const photos = window.log.at(-1).photos;
        if (photos.at(-1) !== count) photos.push(count);
      }
      requestAnimationFrame(tick);
    }
    requestAnimationFrame(tick);
  });
  const calls = a.getByRole('button', { name: 'ประกาศชื่อ', exact: true });
  const start = Date.now();
  for (const i of picks)
    await calls.nth([...picks].sort((a, b) => a - b).indexOf(i)).click();
  console.log('click burst ms', Date.now() - start);
  await q
    .waitForFunction(() => window.log.length >= 3 && window.log[2].end, null, {
      timeout: process.env.BASELINE ? 12500 : 45000,
    })
    .catch(() => {});
  const scenes = await q.evaluate(() => window.log),
    audio = await a.evaluate(() => window.log);
  const bells = audio.filter((e) => e.event === 'bell'),
    speeches = audio.filter((e) => e.event === 'speak');
  console.log(
    JSON.stringify({
      post: posted.map((t) => t - start),
      ttsRequests: texts.length,
      spokenParts: speeches.length,
      scenes: scenes.map(({ names, time, end, ...scene }, i) => ({
        ...scene,
        time: time - start,
        ms: end - time,
        bellOffset: bells[i]?.time - time,
        namesCorrect:
          names.join() ===
          players(state.queue[picks[i]])
            .map((p) => p.name)
            .join(),
        speechCorrect:
          names.every((n) => texts[i]?.includes(n)) &&
          texts[i]?.includes(scene.court),
      })),
    }),
  );
  if (!process.env.BASELINE) {
    assert.equal(scenes.length, 3);
    assert.equal(bells.length, 3);
    assert.equal(texts.length, 3);
    for (const [i, s] of scenes.entries()) {
      assert.equal(s.court, state.settings.courtNames[i]);
      if (process.env.EXPECT_CG) assert(s.videoFrames > 0);
      assert(s.end - s.time >= 4950);
      assert(Math.abs(bells[i].time - s.time) < 500);
      assert.deepEqual(
        s.names,
        players(state.queue[picks[i]]).map((p) => p.name),
      );
      assert(
        s.names.every((n) => texts[i].includes(n)) &&
          texts[i].includes(s.court),
      );
      assert.equal(
        speeches
          .slice(2 * i, 2 * i + 2)
          .map((e) => e.data)
          .join('\n'),
        texts[i],
      );
      assert(
        s.end >= audio.filter((e) => e.event === 'end')[i * 2 + 1].time - 40,
      );
    }
    if (process.env.SLOW)
      assert(scenes[0].time - start >= 1950 && scenes[0].time - start < 3000);
    if (process.env.SLOW || process.env.BROKEN)
      assert.deepEqual(scenes[0].photos, [0]);
    else
      assert.equal(
        scenes[0].photos.at(-1),
        players(state.queue[withPhoto]).filter((p) => p.avatarUrl).length,
      );
  }
} finally {
  await browser.close();
}
