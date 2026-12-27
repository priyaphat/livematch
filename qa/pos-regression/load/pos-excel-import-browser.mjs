import { chromium, request } from 'playwright';
import ExcelJS from 'exceljs';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
const file = process.env.POS_IMPORT_FILE;
const email = process.env.POS_IMPORT_QA_EMAIL;
if (!file || !/^qa-excel-[a-z0-9]+@example\.invalid$/.test(email || ''))
  throw Error('Specify isolated QA fixture and input file');
const api = await request.newContext({ baseURL: 'http://localhost:5275' });
const login = await api.post('/api/auth/pos/login', {
  data: { email, password: 'QaPass123!', remember: true },
});
assert(login.ok(), await login.text());
const state = await api.storageState();
const csrf = state.cookies.find((c) => c.name === 'livematch_csrf')?.value;
const headers = { 'x-csrf-token': csrf || '' };
const wb = new ExcelJS.Workbook();
await wb.xlsx.readFile(file);
const sheet = wb.worksheets[0];
const source = [];
sheet.eachRow((row, n) => {
  if (n > 1 && row.getCell(1).text.trim() && row.getCell(2).text.trim())
    source.push({
      n,
      barcode: row.getCell(1).text.trim(),
      quantity: Number(row.getCell(4).text),
      unit: row.getCell(5).text.trim(),
      category: row.getCell(3).text.trim(),
    });
});
const first = source[0];
const create = await api.post('/api/admin/pos/products', {
  headers,
  data: {
    sku: 'EXCEL-DUP',
    barcode: first.barcode,
    name: 'QA previous name',
    category: 'QA previous category',
    unit: 'ขวด',
    priceSatang: 1234,
    costSatang: 567,
    stockQuantity: 7,
    secondaryStockQuantity: 3,
    trackStock: true,
    active: true,
  },
});
assert(create.ok(), await create.text());
const duplicate = await create.json();
const browser = await chromium.launch();
const context = await browser.newContext({
  storageState: state,
  viewport: { width: 1440, height: 900 },
  acceptDownloads: true,
  serviceWorkers: 'block',
});
const page = await context.newPage();
const errors = [];
page.on('pageerror', (e) => errors.push(e.message));
async function list() {
  const all = [];
  for (let n = 1; ; n++) {
    const r = await api.get(
      `/api/admin/pos/products?page=${n}&pageSize=100&status=all`,
    );
    assert(r.ok());
    const p = await r.json();
    all.push(...p.items);
    if (n >= p.totalPages) return all;
  }
}
try {
  await page.goto('http://localhost:5275/');
  await page.locator('#nav-tab-products').click();
  await page.getByRole('button', { name: 'Excel', exact: true }).click();
  const modal = page.getByRole('dialog', { name: 'Excel จัดการสินค้า' });
  const template = page.waitForEvent('download');
  await modal.getByRole('button', { name: 'ดาวน์โหลดแบบฟอร์ม' }).click();
  const templateFile = await template;
  const blank = new ExcelJS.Workbook();
  await blank.xlsx.readFile(await templateFile.path());
  assert.equal(blank.worksheets[0].getRow(1).getCell(1).text, 'บาร์โค้ด');
  await modal.getByRole('button', { name: 'Import', exact: true }).click();
  await modal.getByLabel('เลือกไฟล์ Import').setInputFiles(file);
  await modal
    .getByText(`${source.length} รายการ`, { exact: true })
    .waitFor({ timeout: 30000 });
  const negative = source.filter((x) => x.quantity < 0),
    missing = source.filter((x) => !x.unit);
  assert.equal(negative.length, 12);
  assert.equal(missing.length, 1);
  for (const row of negative) {
    const input = modal.getByLabel(`จำนวน แถว ${row.n}`, { exact: true });
    assert((await input.getAttribute('class')).includes('border-red-500'));
    await input.fill('0');
  }
  for (const row of missing) {
    const input = modal.getByLabel(`หน่วย แถว ${row.n}`, { exact: true });
    assert((await input.getAttribute('class')).includes('border-red-500'));
    await input.fill('ชิ้น');
  }
  await modal
    .getByRole('button', { name: 'ตรวจสอบ / อัปเดต', exact: true })
    .click();
  const review = page.getByRole('dialog', { name: 'ยืนยันอัปเดตสินค้าเดิม' });
  await review.getByText(/จำนวนสต็อกเดิมทั้งสองคลัง/).waitFor();
  await review
    .getByRole('button', { name: 'ยืนยันอัปเดต', exact: true })
    .click();
  await modal.getByText('ต้องแก้ไข 0', { exact: true }).waitFor();
  await modal
    .getByRole('button', { name: `ยืนยันนำเข้า ${source.length} รายการ` })
    .click();
  await modal
    .getByRole('status')
    .getByText(/นำเข้าสำเร็จ/)
    .waitFor({ timeout: 30000 });
  const products = await list();
  assert.equal(products.length, source.length);
  const existing = products.find((p) => p.id === duplicate.id);
  assert.equal(existing.stockQuantity, 7);
  assert.equal(existing.secondaryStockQuantity, 3);
  assert.notEqual(existing.name, 'QA previous name');
  const leading = products.find((p) => p.barcode === '024364');
  assert(leading);
  const services = source.filter((x) => x.category === 'ค่าบริการ');
  for (const service of services) {
    const p = products.find((p) => p.barcode === service.barcode);
    assert.equal(p.trackStock, false);
    assert.equal(p.stockQuantity, 0);
  }
  await modal.getByRole('button', { name: 'Export', exact: true }).click();
  for (const [location, qty] of [
    ['primary', 7],
    ['secondary', 3],
    ['all', 10],
  ]) {
    await modal.getByLabel('คลังสำหรับ Export').selectOption(location);
    const pending = page.waitForEvent('download');
    await modal.getByRole('button', { name: 'ดาวน์โหลด Excel' }).click();
    const download = await pending;
    const book = new ExcelJS.Workbook();
    await book.xlsx.readFile(await download.path());
    const output = book.worksheets[0];
    assert.equal(output.rowCount, source.length + 1);
    let found;
    output.eachRow((row) => {
      if (row.getCell(1).text === first.barcode) found = row.getCell(4).value;
    });
    assert.equal(found, qty);
  }
  assert.deepEqual(errors, []);
  console.log(
    JSON.stringify(
      {
        imported: products.length,
        created: products.length - 1,
        updated: 1,
        negative: negative.length,
        missingUnit: missing.length,
        services: services.length,
        leadingBarcode: leading.barcode,
        stockBeforeAfter: [7, 3],
        exports: 3,
        errors,
      },
      null,
      2,
    ),
  );
} finally {
  await browser.close();
  await api.dispose();
}
