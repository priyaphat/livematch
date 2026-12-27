import { expect, test } from '@playwright/test';
import ExcelJS from 'exceljs';

test('POS-STOCK-022 recalculates the automatic receipt total as quantity changes', async ({ page }) => {
  await page.goto('/');
  await page.locator('#nav-tab-stock').click();
  await page.locator('#stock-in-batch-btn').click();
  const search = page.locator('#stock-batch-product-search');
  await search.fill('8850000000001');
  await search.press('Enter');
  const quantity = page.getByLabel('จำนวน กาแฟ QA', { exact: true });
  const total = page.getByLabel('มูลค่ารวม กาแฟ QA', { exact: true });
  await expect(quantity).toHaveValue('10');
  const unitCost = Number(await total.inputValue()) / 10;
  expect(unitCost).toBeGreaterThan(0);
  await quantity.fill('180');
  await expect.poll(async () => Number(await total.inputValue())).toBeCloseTo(unitCost * 180, 2);
  await total.fill('1400.50');
  await quantity.fill('200');
  await expect.poll(async () => Number(await total.inputValue())).toBe(1400.5);
});

test('POS-RPT-011 special report Excel contains numeric actual prices, profits and LiveMatch details', async ({ page }) => {
  await page.addInitScript(() => { Reflect.deleteProperty(window, 'showSaveFilePicker'); });
  await page.goto('/');
  await page.locator('#nav-tab-reports').click();
  await page.getByRole('button', { name: 'POS + LiveMatch', exact:true }).click();
  await page.getByRole('button', { name: 'เดือนนี้', exact:true }).click();
  await expect(page.getByText('รายละเอียด LiveMatch', { exact:true })).toBeVisible();
  await expect(page.locator('p').filter({hasText: /^สินค้าที่ขายในช่วงที่เลือก$/})).toBeVisible();
  await expect(page.getByRole('columnheader', {name:'ราคาขาย / หน่วย'})).toBeVisible();
  await expect(page.getByRole('columnheader', {name:'กำไร'})).toBeVisible();
  const downloadPromise = page.waitForEvent('download');
  await page.getByRole('button', {name:'ส่งออกแท็บนี้ Excel'}).click();
  const download = await downloadPromise;
  const file = await download.path();
  expect(file).toBeTruthy();
  const workbook = new ExcelJS.Workbook();
  await workbook.xlsx.readFile(file!);
  const sheet = workbook.worksheets[0];
  expect(sheet.getCell(5,5).value).toBe('ราคาขายต่อหน่วย (บาท)');
  expect(sheet.getCell(5,7).value).toBe('กำไร (บาท)');
  const rows = Array.from({length: Math.max(0,sheet.rowCount-5)},(_,i)=>sheet.getRow(i+6));
  expect(rows.some(row=>row.getCell(1).value==='LiveMatch ค่าเข้าสนาม')).toBe(true);
  expect(rows.some(row=>row.getCell(1).value==='LiveMatch ลูกแบด')).toBe(true);
  const sold = rows.filter(row=>row.getCell(1).value==='POS');
  expect(sold.length).toBeGreaterThan(0);
  for (const row of sold) {
    expect(typeof row.getCell(5).value).toBe('number');
    expect(row.getCell(5).numFmt).toBe('#,##0.00');
    expect(row.getCell(7).numFmt).toBe('#,##0.00');
  }
});

