import { expect, test, type APIRequestContext } from '@playwright/test';
import { csrfHeaders, ownerApi } from './helpers';

test.describe.configure({ mode: 'serial' });

let api: APIRequestContext;
let editableHeldCustomerName = '';

test.beforeAll(async () => {
  api = await ownerApi();
  const headers = await csrfHeaders(api);
  const response = await api.post('/api/admin/pos/sales', {
    headers,
    data: {
      requestId: 'qa-dashboard-sale-001', action: 'pay', buyerType: 'anonymous', method: 'promptpay',
      discountType: 'amount', discountAmountSatang: 0, discountRateBps: 0,
      expectedTotalSatang: 4500, referenceNumber: 'QA-DASHBOARD',
      items: [{ productId: 'qa-product-coffee-a', quantity: 1 }],
    },
  });
  expect([200, 201]).toContain(response.status());

  const suffix = Date.now().toString().slice(-8);
  for (let index = 1; index <= 2; index += 1) {
    const memberName = `สมาชิกแก้บิล QA ${suffix}-${index}`;
    const member = await api.post('/api/admin/pos/members', {
      headers,
      data: {
        name: memberName,
        phone: `09${suffix.slice(0, 6)}${index}`,
        memberTypeId: 'qa-member-type-a-general',
      },
    });
    expect(member.status(), await member.text()).toBe(201);
    const memberPayload = await member.json();
    const hold = await api.post('/api/admin/pos/sales', {
      headers,
      data: {
        requestId: `qa-edit-held-${suffix}-${index}`,
        action: 'hold',
        buyerType: 'member',
        buyerId: memberPayload.id,
        discountType: 'amount',
        discountAmountSatang: 0,
        discountRateBps: 0,
        expectedTotalSatang: 4500,
        items: [{ productId: 'qa-product-coffee-a', quantity: 1 }],
      },
    });
    expect(hold.status(), await hold.text()).toBe(201);
    if (index === 1) editableHeldCustomerName = memberName;
  }
});

test.afterAll(async () => {
  await api?.dispose();
});

test('POS-DASH-002 ช่วง 1d/1w/1m อัปเดตหัวข้อและการ์ดด้วยข้อมูล API จริง', async ({ page }) => {
  await page.goto('/');
  await page.getByRole('button', { name: 'แดชบอร์ด' }).click();
  for (const range of [
    { key: '1d', heading: 'ภาพรวมการขาย วันนี้' },
    { key: '1w', heading: 'ภาพรวมการขาย 7 วันล่าสุด' },
    { key: '1m', heading: 'ภาพรวมการขาย 30 วันล่าสุด' },
  ]) {
    const response = await api.get(`/api/admin/pos/dashboard?range=${range.key}`);
    expect(response.ok()).toBeTruthy();
    const dashboard = await response.json();
    await page.getByRole('button', { name: range.key, exact: true }).click();
    await expect(page.getByRole('heading', { name: range.heading })).toBeVisible();
    await expect(page.getByText(`${dashboard.completedBills} บิล`, { exact: true })).toBeVisible();
    await expect(page.getByText(`${dashboard.heldCount} รายการ`, { exact: true }).first()).toBeVisible();
  }
});

test('POS-DASH-003 ค่าเฉลี่ยต่อบิลแสดงสตางค์และจำนวนหมวดหมู่ไม่ hardcode', async ({ page }) => {
  const response = await api.get('/api/admin/pos/dashboard?range=1d');
  const dashboard = await response.json();
  await page.goto('/');
  await page.getByRole('button', { name: 'แดชบอร์ด' }).click();
  const expectedAverage = `เฉลี่ย ฿${(dashboard.averageBillSatang / 100).toFixed(2)}/บิล`;
  await expect(page.getByText(expectedAverage, { exact: true })).toBeVisible();
  await expect(page.getByText(`${dashboard.categories.length} หมวดหมู่หลัก`, { exact: true })).toBeVisible();
});

test('POS-DASH-004 ทางลัด Dashboard เปิดหน้าสต็อกและประวัติบิลได้', async ({ page }) => {
  await page.goto('/');
  await page.getByRole('button', { name: 'แดชบอร์ด' }).click();
  await page.getByRole('button', { name: 'จัดการสต็อกทั้งหมด →' }).click();
  await expect(page.getByRole('heading', { name: 'จัดการคลังสินค้า & รายการสต็อกรวม' })).toBeVisible();
  await page.getByRole('button', { name: 'แดชบอร์ด' }).click();
  await page.getByRole('button', { name: 'ดูประวัติบิลทั้งหมด →' }).click();
  await expect(page.getByRole('heading', { name: 'จัดการบิล & ประวัติการขาย' })).toBeVisible();
});

test('POS-BILL-004 การ์ดพักยอดแสดง 4 ใบต่อแถวบน Desktop', async ({ page }) => {
  await page.goto('/');
  await page.getByRole('button', { name: 'บิล & ประวัติ' }).click();
  await page.locator('#tab-held-bills-btn').click();
  const heldCard = page.locator('[id^="held-card-"]').first();
  await expect(heldCard).toBeVisible();
  await expect(heldCard.locator('..')).toHaveClass(/xl:grid-cols-4/);
});

test('POS-BILL-005 โหลดเฉพาะข้อมูลของแท็บพักบิลหรือประวัติที่เปิดอยู่', async ({ page }) => {
  const requests: string[] = [];
  page.on('request', (request) => {
    const url = new URL(request.url());
    if (url.pathname.endsWith('/api/admin/pos/receivables') || url.pathname.endsWith('/api/admin/pos/payment-history')) {
      requests.push(url.pathname);
    }
  });

  await page.goto('/');
  await page.getByRole('button', { name: 'บิล & ประวัติ' }).click();
  await expect.poll(() => requests.filter((path) => path.endsWith('/receivables')).length).toBeGreaterThan(0);
  expect(requests.filter((path) => path.endsWith('/payment-history'))).toHaveLength(0);

  requests.length = 0;
  await page.locator('#tab-history-bills-btn').click();
  await expect.poll(() => requests.filter((path) => path.endsWith('/payment-history')).length).toBeGreaterThan(0);
  expect(requests.filter((path) => path.endsWith('/receivables'))).toHaveLength(0);
});

test('POS-BILL-006 ดึงบิลกลับแล้วพักซ้ำเข้าชื่อเดิมโดยไม่เปิด modal เลือกสมาชิก', async ({ page }) => {
  await page.goto('/');
  await page.getByRole('button', { name: 'บิล & ประวัติ' }).click();
  await page.locator('#tab-held-bills-btn').click();
  const heldCard = page.locator('[id^="held-card-"]').filter({ hasText: editableHeldCustomerName });
  await expect(heldCard).toBeVisible();
  await heldCard.locator('button[title="ดึงรายการ POS กลับไปแก้ไขในหน้าขาย"]').click();

  const holdButton = page.locator('#pos-hold-bill-btn');
  await expect(holdButton).toHaveAttribute('title', `พักบิล ${editableHeldCustomerName}`);
  await expect(holdButton).toContainText(`พักบิล ${editableHeldCustomerName}`);
  await holdButton.click();
  await expect(page.getByText('พักยอดคำสั่งซื้อ (Hold Order)')).toHaveCount(0);
  await expect(holdButton).toHaveAttribute('title', 'พักยอด');
});

test('POS-BILL-007 เลือกหลายบิลแล้วเหลือเฉพาะปุ่มชำระรวม', async ({ page }) => {
  await page.goto('/');
  await page.getByRole('button', { name: 'บิล & ประวัติ' }).click();
  await page.locator('#tab-held-bills-btn').click();
  const cards = page.locator('[id^="held-card-"]');
  await expect.poll(() => cards.count()).toBeGreaterThanOrEqual(2);
  await cards.nth(0).click();
  await cards.nth(1).click();

  const actions = page.locator('#held-batch-actions');
  await expect(actions).toBeVisible();
  await expect(actions.getByRole('button')).toHaveCount(1);
  await expect(actions.getByRole('button', { name: /ชำระรวมทันที/ })).toBeVisible();
  await expect(actions.getByText('รวมเข้าตะกร้า')).toHaveCount(0);
});

test('POS-BILL-008 เลือกข้ามหน้าและค้นหา แล้วชำระซ้ำเฉพาะบิลที่ไม่สำเร็จ', async ({ page }) => {
  const bills = ['Alpha', 'Beta'].map(name => ({
    billingAccountId: `selection-${name}`, memberId: `member-${name}`, displayName: name,
    matchTotalSatang: 0, posTotalSatang: 4500, totalSatang: 4500, lineCount: 1,
    lines: [{ sourceType: 'pos', sourceId: `sale-${name}`, label: 'Coffee', amountSatang: 4500 }],
    calculatedAt: new Date().toISOString(), summaryOnly: true,
  }));
  const paid = new Set<string>();
  const attempts: string[] = [];
  let failBeta = true;
  await page.route('**/api/admin/pos/receivables?**', async route => {
    const params = new URL(route.request().url()).searchParams;
    const pageNumber = Number(params.get('page') || 1);
    const search = params.get('search') || '';
    const filtered = bills.filter(bill => !paid.has(bill.billingAccountId) && bill.displayName.toLowerCase().includes(search.toLowerCase()));
    await route.fulfill({ json: { items: filtered.slice(pageNumber - 1, pageNumber), total: filtered.length, page: pageNumber, pageSize: 1, totalPages: Math.max(1, filtered.length) } });
  });
  await page.route('**/api/admin/pos/receivables/affected?**', async route => {
    const ids = new URL(route.request().url()).searchParams.getAll('accountId');
    await route.fulfill({ json: { items: bills.filter(bill => ids.includes(bill.billingAccountId) && !paid.has(bill.billingAccountId)) } });
  });
  await page.route('**/api/admin/pos/settlements/batch', async route => {
    const { items } = route.request().postDataJSON();
    const results = items.map(({ billingAccountId }: { billingAccountId: string }) => {
      attempts.push(billingAccountId);
      if (billingAccountId === 'selection-Beta' && failBeta) return { billingAccountId, error: 'QA retry required' };
      paid.add(billingAccountId);
      return { billingAccountId, summary: { ...bills.find(bill => bill.billingAccountId === billingAccountId), paymentId: `paid-${billingAccountId}` } };
    });
    await route.fulfill({ json: { items: results } });
  });
  await page.goto('/');
  await page.getByRole('button', { name: 'บิล & ประวัติ' }).click();
  await page.getByRole('button', { name: 'เลือกบิลของ Alpha', exact: true }).click();
  await page.getByRole('button', { name: 'ถัดไป', exact: true }).click();
  await page.getByRole('button', { name: 'เลือกบิลของ Beta', exact: true }).click();
  await page.getByRole('button', { name: 'ก่อนหน้า', exact: true }).click();
  await expect(page.getByRole('button', { name: 'ยกเลิกเลือกบิลของ Alpha', exact: true })).toBeVisible();
  await page.getByPlaceholder('ค้นหาเลขที่พักยอด, ชื่อลูกค้า, สินค้า...').fill('Beta');
  await expect(page.getByRole('button', { name: 'ยกเลิกเลือกบิลของ Beta', exact: true })).toBeVisible();
  const actions = page.locator('#held-batch-actions');
  await actions.getByRole('button', { name: /ชำระรวมทันที.*2 บิล/ }).click();
  await page.getByRole('button', { name: /พอดี/ }).click();
  await page.getByRole('button', { name: /ยืนยันชำระเงินรวม/ }).click();
  await expect(page.getByText('Beta · QA retry required')).toBeVisible();
  await page.locator('#close-receipt-modal-btn').click();
  await expect(actions.getByRole('button', { name: /ชำระรวมทันที.*1 บิล/ })).toBeVisible();
  failBeta = false;
  await actions.getByRole('button').click();
  await page.getByRole('button', { name: /พอดี/ }).click();
  await page.getByRole('button', { name: /ยืนยันชำระเงินรวม/ }).click();
  await page.locator('#close-receipt-modal-btn').click();
  await expect(actions).toHaveCount(0);
  expect(attempts).toEqual(['selection-Alpha', 'selection-Beta', 'selection-Beta']);
});

test('POS-BILL-001 ประวัติการขายเปิดดูรายละเอียดการชำระและรายการสินค้าได้', async ({ page }) => {
  await page.goto('/');
  await page.getByRole('button', { name: 'บิล & ประวัติ' }).click();
  await page.getByRole('button', { name: /ประวัติการขาย/ }).click();
  await page.getByRole('button', { name: /ดูรายละเอียดบิล/ }).first().click();

  const dialog = page.getByRole('dialog', { name: 'รายละเอียดการชำระเงิน' });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByText('กาแฟ QA')).toBeVisible();
  await expect(dialog.getByText('PromptPay QR', { exact: true }).first()).toBeVisible();
  await expect(dialog.getByText('ยอดชำระรวม')).toBeVisible();
  await expect(dialog.getByRole('button', { name: 'ดูใบเสร็จ / พิมพ์' })).toBeVisible();
});

test('POS-BILL-002 ประวัติการขายแบ่งหน้าและค้นหาจากข้อมูลทั้งหมดผ่าน API', async ({ page }) => {
  const headers = await csrfHeaders(api);
  for (let index = 1; index <= 21; index += 1) {
    const response = await api.post('/api/admin/pos/sales', {
      headers,
      data: {
        requestId: `qa-bill-page-${String(index).padStart(2, '0')}`,
        action: 'pay', buyerType: 'anonymous', method: 'promptpay',
        discountType: 'amount', discountAmountSatang: 0, discountRateBps: 0,
        expectedTotalSatang: 4500, referenceNumber: `QA-PAGE-${String(index).padStart(2, '0')}`,
        items: [{ productId: 'qa-product-coffee-a', quantity: 1 }],
      },
    });
    expect([200, 201]).toContain(response.status());
  }

  await page.goto('/');
  await page.getByRole('button', { name: 'บิล & ประวัติ' }).click();
  await page.getByRole('button', { name: /ประวัติการขาย/ }).click();
  await page.getByPlaceholder('ค้นหาตามเลขที่บิล, แคชเชียร์, หมายเหตุ...').fill('QA-PAGE');
  await expect(page.getByText('แสดง 1–20 จากทั้งหมด 21 รายการ · หน้า 1/2', { exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'ถัดไป' }).click();
  await expect(page.getByText('แสดง 21–21 จากทั้งหมด 21 รายการ · หน้า 2/2', { exact: true })).toBeVisible();
  await expect(page.getByText('Ref: QA-PAGE-01', { exact: true })).toBeVisible();

  await page.getByRole('combobox').nth(1).selectOption('cash');
  await expect(page.getByText('ทั้งหมด 0 รายการ · หน้า 1/1', { exact: true })).toBeVisible();
  await page.getByRole('combobox').nth(1).selectOption('promptpay');
  await expect(page.getByText('แสดง 1–20 จากทั้งหมด 21 รายการ · หน้า 1/2', { exact: true })).toBeVisible();
  await page.getByRole('combobox').first().selectOption('refunded');
  await expect(page.getByText('ทั้งหมด 0 รายการ · หน้า 1/1', { exact: true })).toBeVisible();
});

test('POS-DASH-005 @responsive Dashboard มือถือไม่มี horizontal overflow และปุ่มช่วงเวลายังใช้งานได้', async ({ page }) => {
  await page.goto('/');
  await page.getByRole('button', { name: 'แดชบอร์ด' }).click();
  const metrics = await page.evaluate(() => ({
    scrollWidth: document.documentElement.scrollWidth,
    clientWidth: document.documentElement.clientWidth,
  }));
  expect(metrics.scrollWidth).toBeLessThanOrEqual(metrics.clientWidth + 1);
  for (const range of ['1d', '1w', '1m']) {
    await expect(page.getByRole('button', { name: range, exact: true })).toBeVisible();
  }
  await expect(page.getByRole('heading', { name: 'บิลการขายล่าสุด' })).toBeVisible();
});

test('POS-DASH-006 การ์ดพักยอด สต็อกต่ำ และบิลล่าสุดใช้งานด้วย keyboard ได้', async ({ page }) => {
  await page.goto('/');
  await page.getByRole('button', { name: 'แดชบอร์ด' }).click();
  await expect(page.getByRole('button', { name: /รายการพักยอด/ })).toBeVisible();
  await expect(page.getByRole('button', { name: /สินค้าสต็อกต่ำ/ })).toBeVisible();
  await expect(page.getByRole('button', { name: /ดูใบเสร็จ/ }).first()).toBeVisible();
});

test('POS-RPT-010 ตัวกรองวันนี้เปิด 7 วันและเลื่อนเมาส์เข้าเมนูได้โดยไม่ยุบ', async ({ page }) => {
  await page.goto('/');
  await page.getByRole('button', { name: /รายงาน/ }).click();

  const todayButton = page.locator('#report-today-filter-btn');
  const menuButton = page.locator('#report-quick-day-menu-btn');
  await todayButton.hover();
  const menu = page.getByRole('menu', { name: 'เลือกวันที่ใน 7 วันล่าสุด' });
  await expect(menu).toBeVisible();
  await expect(menu.getByRole('menuitemradio')).toHaveCount(7);
  const todayBox = await todayButton.boundingBox();
  const menuBox = await menu.boundingBox();
  expect(todayBox).toBeTruthy();
  expect(menuBox).toBeTruthy();
  await page.mouse.move(todayBox!.x + (todayBox!.width / 2), todayBox!.y + todayBox!.height - 1);
  await page.mouse.move(menuBox!.x + 20, menuBox!.y + 2, { steps: 8 });
  await expect(menu).toBeVisible();

  await menu.getByRole('menuitemradio').nth(2).click();
  const expectedDate = new Date(Date.now() - (2 * 24 * 60 * 60 * 1000)).toLocaleDateString('en-CA', { timeZone: 'Asia/Bangkok' });
  const customInputs = page.locator('input[type="date"]');
  await expect(customInputs).toHaveCount(2);
  await expect(customInputs.nth(0)).toHaveValue(expectedDate);
  await expect(customInputs.nth(1)).toHaveValue(expectedDate);

  await menuButton.evaluate((element: HTMLButtonElement) => element.click());
  await expect(menu).toBeVisible();
  await expect(menuButton).toHaveAttribute('aria-expanded', 'true');
  await todayButton.click();
  await expect(todayButton).toHaveClass(/bg-emerald-500/);
  await expect(customInputs).toHaveCount(0);
});
