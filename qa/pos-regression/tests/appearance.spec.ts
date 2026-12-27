import { expect, test } from '@playwright/test';

test('POS-APPEARANCE-001 remembers device accent and detects unsupported colors', async ({ page }) => {
  await page.addInitScript(() => {
    const supports = CSS.supports.bind(CSS);
    CSS.supports = (...args: [string, string] | [string]) => {
      if (args.some(value => /oklch|color-mix/.test(value))) return false;
      return args.length === 2 ? supports(args[0], args[1]) : supports(args[0]);
    };
  });
  await page.goto('/');
  await expect(page.locator('#pos-product-qa-product-coffee-a')).toBeVisible();
  await expect(page.locator('html')).toHaveClass(/pos-legacy/);
  await page.locator('#nav-appearance-btn').click();
  const dialog = page.getByRole('dialog', { name: 'ตั้งค่าการแสดงผล' });
  const colors = [
    ['orange', 'rgb(194, 65, 12)'],
    ['blue', 'rgb(29, 78, 216)'],
    ['green', 'rgb(4, 120, 87)'],
    ['purple', 'rgb(126, 34, 206)'],
    ['monochrome', 'rgb(71, 85, 105)'],
  ];
  for (const [palette, color] of colors) {
    await dialog.locator(`[data-palette=${palette}]`).click();
    await expect(page.locator('#nav-tab-pos')).toHaveCSS('background-color', color);
  }
  await dialog.locator('[data-palette=orange]').click();
  await dialog.getByRole('combobox').selectOption('standard');
  await expect(page.locator('html')).not.toHaveClass(/pos-legacy/);
  await dialog.getByRole('combobox').selectOption('legacy');
  await expect(page.locator('html')).toHaveClass(/pos-legacy/);
  await dialog.getByRole('combobox').selectOption('auto');
  await dialog.getByRole('button', { name: 'ปิด', exact: true }).click();
  await page.reload();
  await expect(page.locator('html')).toHaveAttribute('data-pos-palette', 'orange');
  await expect(page.locator('html')).toHaveClass(/pos-legacy/);
  await page.locator('#pos-product-qa-product-coffee-a').click();
  await expect(page.locator('#pos-pay-btn')).toHaveCSS('background-color', 'rgb(194, 65, 12)');
  await page.locator('#pos-pay-btn').click();
  await expect(page.locator('#payment-modal-container')).toBeVisible();
});

test('POS-APPEARANCE-002 direct Android print works without an iMin bridge', async ({ page }) => {
  await page.addInitScript(() => {
    Object.defineProperty(navigator, 'userAgent', { get: () => 'Mozilla/5.0 (Linux; Android 6.0.1; GC082) Chrome/106.0.0.0 Safari/537.36' });
    (window as any).__printCalls = 0;
    window.print = () => { (window as any).__printCalls += 1; };
  });
  await page.goto('/');
  await page.locator('#nav-tab-settings').click();
  await page.getByRole('button', { name: 'เครื่องพิมพ์' }).click();
  await page.locator('#test-android-printer-btn').click();
  await expect(page.locator('#printer-test-document')).toContainText('ทดสอบเครื่องพิมพ์ POS');
  await expect.poll(() => page.evaluate(() => (window as any).__printCalls)).toBe(1);
});

test('POS-APPEARANCE-003 compiled layout and all POS menus work in light and dark legacy mode', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('livematch_pos_appearance', JSON.stringify({ palette: 'orange', compatibility: 'legacy' }));
    localStorage.setItem('siampure_theme', 'light');
  });
  await page.goto('/');
  const pageChecks = [
    ['dashboard', 'h1:has-text("ภาพรวมการขาย")'],
    ['bills', '#tab-held-bills-btn'],
    ['products', '#add-product-btn'],
    ['stock', '#stock-in-batch-btn'],
    ['reports', '#report-today-filter-btn'],
    ['settings', 'h1:has-text("ตั้งค่าระบบ LiveMatch POS")'],
  ];

  for (const mode of ['light', 'dark']) {
    if (mode === 'dark') await page.locator('#nav-theme-toggle-btn').click();
    await page.locator('#nav-tab-pos').click();
    await page.mouse.move(0, 0);
    await expect(page.locator('#pos-product-grid')).toHaveCSS('display', 'grid');
    await expect(page.locator('#bottom-dock-navigation')).toHaveCSS('position', 'absolute');
    await expect(page.locator('#nav-tab-pos')).toHaveCSS('background-color', 'rgb(194, 65, 12)');
    await expect(page.locator('body')).toHaveCSS('background-color', mode === 'dark' ? 'rgb(2, 6, 23)' : 'rgb(248, 250, 252)');

    for (const [menu, selector] of pageChecks) {
      await page.locator(`#nav-tab-${menu}`).click();
      await expect(page.locator(selector).first()).toBeVisible();
    }
  }

  // Engines before Chromium 99 discard rules inside cascade layers.
  const hasCascadeLayer = await page.evaluate(() =>
    Array.from(document.styleSheets).some(sheet => {
      try {
        return Array.from(sheet.cssRules).some(rule => rule.cssText.trim().startsWith('@layer'));
      } catch {
        return false; // Cross-origin font stylesheets are not application CSS.
      }
    }),
  );
  expect(hasCascadeLayer).toBeFalsy();
});

