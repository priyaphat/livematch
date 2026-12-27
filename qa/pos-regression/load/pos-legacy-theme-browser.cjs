const playwright = require(process.env.POS_LEGACY_PLAYWRIGHT || process.env.TEMP + '/livematch-chrome106-qa/node_modules/playwright');
const executablePath = process.env.POS_LEGACY_CHROME || process.env.TEMP + '/livematch-chrome106-browsers/chromium-1024/chrome-win/chrome.exe';
const url = 'http://localhost:5275/';
const paletteNames = ['original', 'orange', 'blue', 'green', 'purple', 'monochrome'];
const colors = ['rgb(228, 0, 20)', 'rgb(194, 65, 12)', 'rgb(29, 78, 216)', 'rgb(4, 120, 87)', 'rgb(126, 34, 206)', 'rgb(71, 85, 105)'];
const checks = [['pos','#pos-product-grid'],['dashboard','h1:has-text("ภาพรวมการขาย")'],['bills','#tab-held-bills-btn'],['products','#add-product-btn'],['stock','#stock-in-batch-btn'],['reports','#report-today-filter-btn'],['settings','h1:has-text("ตั้งค่าระบบ LiveMatch POS")']];
(async () => {
  const browser = await playwright.chromium.launch({ executablePath, headless: true });
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
  const errors = [];
  page.on('pageerror', e => errors.push(e.stack || e.message));
  const dialog = page.locator('[role=dialog][aria-label="ตั้งค่าการแสดงผล"]');
  try {
    await page.goto(url);
    await page.locator('#nav-appearance-btn').click();
    for (let i = 0; i < paletteNames.length; i++) {
      await dialog.locator(`[data-palette=${paletteNames[i]}]`).click();
      await page.waitForTimeout(450);
      const css = await page.locator('button[type=submit]').evaluate(e => getComputedStyle(e).backgroundImage);
      if (!css.includes(colors[i])) throw Error('Login ' + paletteNames[i] + ' ' + css);
    }
    await dialog.locator('button[aria-label="ปิด"]').click();
    await page.locator('input[autocomplete=username]').fill('qa.owner.a@example.invalid');
    await page.locator('input[type=password]').fill('QaPass123!');
    await page.locator('button[type=submit]').click();
    await page.locator('#nav-tab-pos').waitFor();
    let tested = 0;
    for (const mode of ['light', 'dark']) {
      if (mode === 'dark') await page.locator('#nav-theme-toggle-btn').click();
      for (const name of paletteNames) {
        await page.locator('#nav-appearance-btn').click();
        await dialog.locator(`[data-palette=${name}]`).click();
        await dialog.locator('button[aria-label="ปิด"]').click();
        for (const [menu, selector] of checks) {
          await page.locator('#nav-tab-' + menu).click();
          await page.locator(selector).first().waitFor();
          tested++;
        }
      }
    }
    if (errors.length) throw Error(errors.join('\n'));
    console.log(JSON.stringify({ browser: browser.version(), loginPalettes: 6, menuVisits: tested, errors }));
  } finally {
    await browser.close();
  }
})().catch(e => { console.error(e); process.exitCode = 1; });
