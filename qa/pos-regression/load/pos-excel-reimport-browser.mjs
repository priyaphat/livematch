import { chromium, request } from 'playwright';
import ExcelJS from 'exceljs';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';

const email = process.env.POS_IMPORT_QA_EMAIL;
const file = process.env.POS_IMPORT_FILE;
if (!file || !/^qa-excel-[a-z0-9]+@example\.invalid$/.test(email || '')) {
  throw Error(
    'Use an isolated QA tenant already containing the imported workbook',
  );
}
const api = await request.newContext({ baseURL: 'http://localhost:5275' });
let browser;
const workbook = new ExcelJS.Workbook();
await workbook.xlsx.readFile(file);
const source = [];
workbook.worksheets[0].eachRow((row, n) => {
  if (n > 1 && row.getCell(1).text.trim() && row.getCell(2).text.trim()) {
    source.push({
      n,
      barcode: row.getCell(1).text.trim(),
      name: row.getCell(2).text.trim(),
      quantity: Number(row.getCell(4).text),
      unit: row.getCell(5).text.trim(),
      costSatang: Math.round(Number(row.getCell(6).text) * 100),
      priceSatang: Math.round(Number(row.getCell(7).text) * 100),
    });
  }
});
const byBarcode = (products) =>
  new Map(products.map((p) => [p.barcode.toLowerCase(), p]));
async function loadProducts() {
  const products = [];
  for (let page = 1; ; page++) {
    const response = await api.get(
      `/api/admin/pos/products?page=${page}&pageSize=100&status=all`,
    );
    assert(response.ok(), await response.text());
    const result = await response.json();
    products.push(...result.items);
    if (page >= result.totalPages) return products;
  }
}
const balance = (product) => [
  product.stockQuantity,
  product.secondaryStockQuantity,
  product.trackStock,
];
const totals = (products) => ({
  primary: products.reduce((sum, p) => sum + p.stockQuantity, 0),
  secondary: products.reduce((sum, p) => sum + p.secondaryStockQuantity, 0),
});
try {
  const login = await api.post('/api/auth/pos/login', {
    data: { email, password: 'QaPass123!', remember: true },
  });
  assert(login.ok(), await login.text());
  const state = await api.storageState();
  const headers = {
    'x-csrf-token':
      state.cookies.find((c) => c.name === 'livematch_csrf')?.value || '',
  };
  const original = await loadProducts();
  assert.equal(
    original.length,
    source.length,
    'QA catalogue must already contain all workbook items',
  );
  const originalByBarcode = byBarcode(original);
  for (const row of source)
    assert(
      originalByBarcode.has(row.barcode.toLowerCase()),
      `QA missing ${row.barcode}`,
    );
  // Give two QA products deliberately different current costs so the second import must
  // actually update cost, rather than merely confirm values identical to the workbook.
  const changedCosts = [
    { barcode: '1554440', costSatang: 1234 },
    { barcode: '8850999321004', costSatang: 250 },
  ];
  for (const sample of changedCosts) {
    const product = originalByBarcode.get(sample.barcode);
    const response = await api.patch(
      `/api/admin/pos/products/${encodeURIComponent(product.id)}`,
      {
        headers,
        data: {
          ...product,
          costSatang: sample.costSatang,
          costThb: Math.round(sample.costSatang / 100),
        },
      },
    );
    assert(response.ok(), await response.text());
  }
  const before = await loadProducts();
  const beforeByBarcode = byBarcode(before);
  for (const sample of changedCosts) {
    const product = beforeByBarcode.get(sample.barcode);
    assert.equal(product.costSatang, sample.costSatang);
    assert.deepEqual(
      balance(product),
      balance(originalByBarcode.get(sample.barcode)),
    );
  }
  browser = await chromium.launch();
  const context = await browser.newContext({
    storageState: state,
    viewport: { width: 1440, height: 900 },
    serviceWorkers: 'block',
  });
  await context.addInitScript(() =>
    localStorage.setItem(
      'livematch_pos_appearance',
      JSON.stringify({ palette: 'blue', compatibility: 'auto' }),
    ),
  );
  const page = await context.newPage();
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));
  await page.goto('http://localhost:5275/');
  await page.locator('#nav-tab-products').click();
  await page.getByRole('button', { name: 'Excel', exact: true }).click();
  const modal = page.getByRole('dialog', { name: 'Excel จัดการสินค้า' });
  await modal.getByRole('button', { name: 'Import', exact: true }).click();
  await modal.getByLabel('เลือกไฟล์ Import').setInputFiles(file);
  await modal
    .getByText(`${source.length} รายการ`, { exact: true })
    .waitFor({ timeout: 30000 });
  await modal
    .getByText(`ซ้ำ ${source.length} · รอยืนยัน ${source.length}`)
    .waitFor();
  const highlighted = await modal.locator('tbody tr').evaluateAll(
    (rows) =>
      rows.filter((row) => {
        const barcode = row.querySelector('input');
        return (
          row.classList.contains('pos-semantic') &&
          barcode.classList.contains('border-red-500') &&
          getComputedStyle(barcode).borderTopColor === 'rgb(251, 44, 54)'
        );
      }).length,
  );
  assert.equal(
    highlighted,
    source.length,
    'Every existing barcode must have a red border even in blue theme',
  );
  const negative = source.filter((row) => row.quantity < 0);
  const missingUnits = source.filter((row) => !row.unit);
  for (const row of negative) {
    const input = modal.getByLabel(`จำนวน แถว ${row.n}`, { exact: true });
    assert((await input.getAttribute('class')).includes('border-red-500'));
    await input.fill('0');
  }
  for (const row of missingUnits) {
    const input = modal.getByLabel(`หน่วย แถว ${row.n}`, { exact: true });
    assert((await input.getAttribute('class')).includes('border-red-500'));
    await input.fill('ชิ้น');
  }
  const screenshots = path.resolve('qa/pos-regression/artifacts/excel-samples');
  await fs.mkdir(screenshots, { recursive: true });
  let dialogs = 0,
    costComparisons = 0;
  for (const row of source) {
    const line = modal
      .getByLabel(`บาร์โค้ด แถว ${row.n}`, { exact: true })
      .locator('xpath=ancestor::tr');
    await line
      .getByRole('button', { name: 'ตรวจสอบ / อัปเดต', exact: true })
      .click();
    const review = page.getByRole('dialog', { name: 'ยืนยันอัปเดตสินค้าเดิม' });
    await review
      .getByRole('heading', {
        name: `พบบาร์โค้ดซ้ำ ${row.barcode}`,
        exact: true,
      })
      .waitFor();
    const border = await review.evaluate((el) => ({
      color: getComputedStyle(el).borderTopColor,
      width: getComputedStyle(el).borderTopWidth,
    }));
    assert.deepEqual(
      border,
      { color: 'rgb(251, 44, 54)', width: '2px' },
      `Incorrect modal border for row ${row.n}`,
    );
    await review.getByText(/จำนวนสต็อกเดิมทั้งสองคลัง/).waitFor();
    const beforeProduct = beforeByBarcode.get(row.barcode.toLowerCase());
    const costLine = review
      .getByRole('row')
      .filter({ has: page.getByRole('cell', { name: 'ต้นทุน', exact: true }) });
    assert.equal(
      await costLine.getByRole('cell').nth(1).innerText(),
      (beforeProduct.costSatang / 100).toFixed(2),
    );
    assert.equal(
      await costLine.getByRole('cell').nth(2).innerText(),
      (row.costSatang / 100).toFixed(2),
    );
    if (beforeProduct.costSatang !== row.costSatang) {
      assert(
        (
          await costLine.getByRole('cell').nth(2).getAttribute('class')
        ).includes('border-red-500'),
      );
      if (row.barcode === '1554440')
        await review.screenshot({
          path: path.join(screenshots, 'POS-reimport-duplicate-red-modal.png'),
        });
    }
    costComparisons++;
    await review
      .getByRole('button', { name: 'ยืนยันอัปเดต', exact: true })
      .click();
    await review.waitFor({ state: 'hidden' });
    dialogs++;
    if (dialogs % 50 === 0)
      console.log(`Verified ${dialogs}/${source.length} duplicate dialogs`);
  }
  await modal.getByText('ต้องแก้ไข 0', { exact: true }).waitFor();
  await modal.getByText(`ซ้ำ ${source.length} · รอยืนยัน 0`).waitFor();
  await modal
    .getByRole('button', {
      name: `ยืนยันนำเข้า ${source.length} รายการ`,
      exact: true,
    })
    .click();
  const confirmation = await modal
    .getByRole('status')
    .innerText({ timeout: 30000 });
  assert(
    confirmation.includes('สร้าง 0 รายการ') &&
      confirmation.includes(`อัปเดต ${source.length} รายการ`),
    confirmation,
  );
  const after = await loadProducts();
  const afterByBarcode = byBarcode(after);
  assert.equal(after.length, before.length);
  for (const row of source) {
    const old = beforeByBarcode.get(row.barcode.toLowerCase());
    const updated = afterByBarcode.get(row.barcode.toLowerCase());
    assert(updated, `Missing product ${row.barcode}`);
    assert.equal(updated.id, old.id, `Product replaced: ${row.barcode}`);
    assert.equal(updated.sku, old.sku, `SKU replaced: ${row.barcode}`);
    assert.deepEqual(
      balance(updated),
      balance(old),
      `Stock changed: ${row.barcode}`,
    );
    assert.equal(
      updated.costSatang,
      row.costSatang,
      `Cost incorrect: ${row.barcode}`,
    );
    assert.equal(
      updated.priceSatang,
      row.priceSatang,
      `Retail incorrect: ${row.barcode}`,
    );
  }
  assert.deepEqual(errors, []);
  const samples = changedCosts.map(({ barcode }) => {
    const old = beforeByBarcode.get(barcode),
      updated = afterByBarcode.get(barcode);
    return {
      name: updated.name,
      barcode,
      primaryBefore: old.stockQuantity,
      primaryAfter: updated.stockQuantity,
      secondaryBefore: old.secondaryStockQuantity,
      secondaryAfter: updated.secondaryStockQuantity,
      costBefore: old.costSatang / 100,
      costAfter: updated.costSatang / 100,
    };
  });
  const result = {
    products: after.length,
    highlighted,
    dialogs,
    costComparisons,
    negative: negative.length,
    missingUnits: missingUnits.length,
    created: 0,
    updated: after.length,
    before: totals(before),
    after: totals(after),
    samples,
    errors,
  };
  await fs.writeFile(
    path.join(screenshots, 'POS-reimport-result.json'),
    JSON.stringify(result, null, 2),
  );
  console.log(JSON.stringify(result, null, 2));
} finally {
  if (browser) await browser.close();
  await api.dispose();
}
