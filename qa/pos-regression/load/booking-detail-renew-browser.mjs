import { chromium } from 'playwright';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs/promises';
const browser = await chromium.launch();
const output = 'artifacts/booking-detail-renew';
await fs.mkdir(output, { recursive: true });
const base = 'http://localhost:5273';
const date = new Date().toLocaleDateString('en-CA', {
  timeZone: 'Asia/Bangkok',
});
const tag = 'qa-detail-' + Date.now(),
  court = tag + '-court';
const slipPage = await browser.newPage({
  viewport: { width: 340, height: 440 },
  deviceScaleFactor: 1,
});
await slipPage.setContent(
  '<body style="margin:0;background:white;font:15px Arial;color:#23352c"><div style="padding:24px;border-top:12px solid #269d86"><h2 style="color:#238570">QA PAYMENT SLIP</h2><p>Test evidence only</p><hr><p>Transfer completed</p><p style="font-size:33px;font-weight:bold">THB 200.00</p><hr><p>From: QA Member</p><p>To: QA Court</p><p>Date: ' +
    date +
    '</p><p>Reference: QA-REVIEW-TEST</p><p style="margin-top:34px;color:#73827b">Synthetic test fixture</p></div></body>',
);
const slip =
  'data:image/png;base64,' + (await slipPage.screenshot()).toString('base64');
await slipPage.close();
const sql = `insert into booking_courts(id,admin_id,name,price_per_interval,sort_order,active) values('${court}','qa-admin-a','สนาม QA ลายสถานะ',100,99,true);
insert into bookings(id,admin_id,court_id,member_id,booked_by,booker_name,start_at,end_at,interval_minutes,unit_price_thb,total_price_thb,status,payment_status,hold_expires_at,booking_batch_id)
values ('${tag}-a1','qa-admin-a','${court}','qa-member-a-1','member','QA Sunday Smash','${date} 16:00+07','${date} 17:00+07',60,100,100,'pending_review','pending',null,'${tag}-a'),
('${tag}-a2','qa-admin-a','${court}','qa-member-a-1','member','QA Sunday Smash','${date} 17:00+07','${date} 18:00+07',60,100,100,'pending_review','pending',null,'${tag}-a'),
('${tag}-busy','qa-admin-a','${court}',null,'admin','Sunday Smash','${date} 18:00+07','${date} 19:00+07',60,100,100,'confirmed','paid',null,'${tag}-busy'),
('${tag}-hold','qa-admin-a','${court}',null,'admin','QA Hold','${date} 19:00+07','${date} 20:00+07',60,100,100,'hold','unpaid',now()+interval '30 minutes','${tag}-hold'),
('${tag}-r','qa-admin-a','qa-booking-court-a',null,'admin','QA Reject Slip','${date} 16:00+07','${date} 17:00+07',60,100,100,'pending_review','pending',null,'${tag}-r');
insert into booking_occupancies(admin_id,court_id,booking_id,kind,occupied_range) select admin_id,court_id,id,'booking',tstzrange(start_at,end_at,'[)') from bookings where id like '${tag}-%';
insert into booking_occupancies(admin_id,court_id,kind,occupied_range,note) values('qa-admin-a','${court}','closure',tstzrange('${date} 20:00+07','${date} 21:00+07','[)'),'QA Closed');
insert into booking_payments(id,admin_id,booking_id,member_id,amount_thb,slip_data,status) values('${tag}-pay','qa-admin-a','${tag}-a1','qa-member-a-1',200,'${slip}','pending');`;
execFileSync(
  'docker',
  [
    'exec',
    '-i',
    'livematch-pos-qa-postgres-1',
    'psql',
    '-U',
    'livematch_qa',
    '-d',
    'livematch_qa',
    '-v',
    'ON_ERROR_STOP=1',
  ],
  { input: 'begin;' + sql + 'commit;', encoding: 'utf8' },
);
const context = await browser.newContext({
    viewport: { width: 1440, height: 900 },
  }),
  page = await context.newPage();
page.setDefaultTimeout(15000);
const errors = [],
  checks = [];
page.on('pageerror', (e) => errors.push(e.message));
page.on('response', (r) => {
  if (r.status() >= 500 && r.url().includes('/api/'))
    errors.push(r.status() + ' ' + new URL(r.url()).pathname);
});
async function verifyColors(page, selector, mode) {
  const colors =
    mode === 'dark'
      ? {
          free: 'rgb(255, 255, 255)',
          busy: 'rgb(22, 101, 52)',
          pending: 'rgb(112, 72, 10)',
          hold: 'rgb(83, 51, 126)',
          closed: 'rgb(153, 27, 27)',
        }
      : {
          free: 'rgb(255, 255, 255)',
          busy: 'rgb(187, 247, 208)',
          pending: 'rgb(255, 240, 194)',
          hold: 'rgb(235, 221, 251)',
          closed: 'rgb(254, 202, 202)',
        };
  for (const [status, color] of Object.entries(colors)) {
    const slot = page.locator(selector + status).first();
    await slot.waitFor();
    const style = await slot.evaluate((el) => ({
      color: getComputedStyle(el).backgroundColor,
      image: getComputedStyle(el).backgroundImage,
    }));
    assert.equal(style.color, color, status + ' ' + mode);
    assert.equal(
      style.image.includes('repeating-linear-gradient'),
      status !== 'free',
    );
  }
}
async function modalFits(dialog) {
  assert(
    await dialog.evaluate((el) => {
      const r = el
        .querySelector('.booking-detail-modal')
        .getBoundingClientRect();
      return (
        r.left >= 0 &&
        r.right <= innerWidth + 1 &&
        r.top >= 0 &&
        r.bottom <= innerHeight + 1
      );
    }),
  );
}
try {
  await page.goto(base + '/admin/booking');
  await page
    .getByPlaceholder('admin@example.com')
    .fill('qa.owner.a@example.invalid');
  await page.locator('input[type=password]').fill('QaPass123!');
  await page.locator('input[type=password]').press('Enter');
  await page.locator('.booking-renew').waitFor();
  const pending = page
    .locator('.booking-pending-row')
    .filter({ hasText: 'QA Sunday Smash' });
  await pending.waitFor();
  await verifyColors(page, '.booking-slot.booking-state--', 'light');
  await page.screenshot({ path: output + '/schedule-desktop.png' });
  await pending.getByRole('button', { name: 'ดูรายละเอียด' }).click();
  let modal = page.getByRole('dialog', { name: 'รายละเอียดการจอง' });
  await modal.waitFor();
  assert.equal(await modal.locator('.booking-detail-slot').count(), 2);
  assert(
    (await modal
      .locator('img')
      .evaluate((img) => img.complete && img.naturalWidth > 0)) ||
      (await modal.locator('img').evaluate(
        (img) =>
          new Promise((r) => {
            img.onload = () => r(true);
            img.onerror = () => r(false);
          }),
      )),
  );
  await modalFits(modal);
  await page.screenshot({ path: output + '/slip-review-desktop.png' });
  await modal.getByRole('button', { name: 'กลับ', exact: true }).click();
  await page.getByRole('button', { name: 'โหมดมืด' }).click();
  await verifyColors(page, '.booking-slot.booking-state--', 'dark');
  await page.setViewportSize({ width: 390, height: 844 });
  await pending.getByRole('button', { name: 'ดูรายละเอียด' }).click();
  await modalFits(modal);
  assert(
    await modal.getByRole('button', { name: 'ยืนยันอนุมัติ' }).isVisible(),
  );
  await page.screenshot({ path: output + '/slip-review-mobile-dark.png' });
  const confirm = page.waitForResponse(
    (r) => r.url().includes('/review') && r.request().method() === 'POST',
  );
  await modal.getByRole('button', { name: 'ยืนยันอนุมัติ' }).click();
  assert((await confirm).ok());
  await modal.waitFor({ state: 'hidden' });
  checks.push('two-slot approval');
  const reject = page
    .locator('.booking-pending-row')
    .filter({ hasText: 'QA Reject Slip' });
  await reject.getByRole('button', { name: 'ดูรายละเอียด' }).click();
  await modal.getByRole('button', { name: 'ไม่อนุมัติ', exact: true }).click();
  assert(await modal.getByText('ไม่พบรูปสลิปในรายการนี้').isVisible());
  assert(await modal.locator('textarea').evaluate((el) => el.required));
  await modal.locator('textarea').fill('QA review reject');
  const response = page.waitForResponse(
    (r) => r.url().includes('/review') && r.request().method() === 'POST',
  );
  await modal.getByRole('button', { name: 'ยืนยันไม่อนุมัติ' }).click();
  assert((await response).ok());
  await modal.waitFor({ state: 'hidden' });
  checks.push('rejection with mandatory reason');
  await page.getByRole('button', { name: 'เปิดเมนู' }).click();
  await page
    .getByRole('button', { name: 'ประวัติการจอง', exact: true })
    .click();
  const historyRow = page.locator('tr').filter({ hasText: 'QA Sunday Smash' });
  await historyRow.getByRole('button', { name: 'ดูรายการ' }).click();
  const history = page.getByRole('dialog', { name: 'รายละเอียดชุดการจอง' });
  await history.waitFor();
  await modalFits(history);
  assert.equal(await history.locator('.booking-detail-slot').count(), 2);
  assert((await history.innerText()).includes('฿200'));
  await page.screenshot({ path: output + '/history-mobile-dark.png' });
  await history.getByRole('button', { name: 'บันทึกการคืนเงินจริง' }).click();
  await history.getByRole('button', { name: 'ยกเลิก', exact: true }).click();
  assert(
    await history
      .getByRole('button', { name: 'บันทึกการคืนเงินจริง' })
      .isVisible(),
  );
  await history.getByRole('button', { name: 'ปิด', exact: true }).click();
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.getByRole('button', { name: 'โหมดสว่าง' }).click();
  await historyRow.getByRole('button', { name: 'ดูรายการ' }).click();
  await modalFits(history);
  await page.screenshot({ path: output + '/history-desktop.png' });
  await history.getByRole('button', { name: 'ปิด', exact: true }).click();
  checks.push('history group, refund form open/cancel');
  const guest = await browser.newPage({
    viewport: { width: 390, height: 844 },
  });
  await guest.goto(base + '/booking/qa-booking-a');
  await guest.locator('.public-renew .public-slot--busy').first().waitFor();
  for (const status of ['busy', 'hold', 'closed', 'free']) {
    const slot = guest.locator('.public-slot--' + status).first();
    await slot.waitFor();
    assert.equal(
      await slot.evaluate((el) =>
        getComputedStyle(el).backgroundImage.includes(
          'repeating-linear-gradient',
        ),
      ),
      status !== 'free',
    );
  }
  await guest.screenshot({
    path: output + '/public-mobile.png',
    fullPage: true,
  });
  await guest.close();
  checks.push('public status patterns');
  assert.deepEqual(errors, []);
  const result = { checks, errors };
  await fs.writeFile(output + '/result.json', JSON.stringify(result, null, 2));
  console.log(JSON.stringify(result, null, 2));
} finally {
  await browser.close();
  const cleanup = `begin;
    delete from member_booking_refunds where admin_id='qa-admin-a' and booking_group_id like '${tag}-%';
    delete from booking_payments where admin_id='qa-admin-a' and id like '${tag}-%';
    delete from booking_occupancies where admin_id='qa-admin-a' and (booking_id like '${tag}-%' or court_id='${court}');
    delete from bookings where admin_id='qa-admin-a' and id like '${tag}-%';
    delete from booking_courts where admin_id='qa-admin-a' and id='${court}';
    commit;`;
  execFileSync(
    'docker',
    [
      'exec',
      '-i',
      'livematch-pos-qa-postgres-1',
      'psql',
      '-U',
      'livematch_qa',
      '-d',
      'livematch_qa',
      '-v',
      'ON_ERROR_STOP=1',
    ],
    { input: cleanup, encoding: 'utf8' },
  );
}
