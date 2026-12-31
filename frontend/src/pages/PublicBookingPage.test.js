import { flushPromises, mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import PublicBookingPage from "./PublicBookingPage.vue";

function availability() {
  return {
    date: "2026-07-22",
    settings: {
      openTime: "16:00",
      closeTime: "19:00",
      intervalMinutes: 60,
      allowOvernight: false,
      promptPayReceiverName: "สนามแบด QA",
      logoUrl: "/api/public-booking/tenant-token/logo?v=qa-logo",
    },
    courts: [
      { id: "court-1", name: "สนาม 1", pricePerInterval: 100 },
      { id: "court-2", name: "สนาม 2", pricePerInterval: 120 },
      { id: "court-3", name: "สนาม 3", pricePerInterval: 100 },
    ],
    bookings: [
      {
        id: "hold-1",
        courtId: "court-2",
        startAt: "2026-07-22T16:00:00+07:00",
        endAt: "2026-07-22T17:00:00+07:00",
        status: "hold",
        holdExpiresAt: "2026-07-22T23:59:00+07",
      },
      {
        id: "pending-1",
        courtId: "court-2",
        startAt: "2026-07-22T17:00:00+07:00",
        endAt: "2026-07-22T18:00:00+07:00",
        status: "pending_review",
      },
    ],
    closures: [],
  };
}

function apiMock({ holdError = false, queues = [], canCreateBooking, blockedReason = "" } = {}) {
  return vi.fn((url) => {
    if (url.includes("/availability")) return Promise.resolve(availability());
    if (url.includes("/mine")) return Promise.resolve({ items: queues, canCreateBooking, blockedReason });
    if (url.includes("/public-auth/me"))
      return Promise.resolve({
        user: { name: "User" },
        member: {
          name: "สมาชิก",
          phone: "0882250419",
          profileToken: "profile-token",
        },
      });
    if (url.includes("/hold") && holdError)
      return Promise.reject(new Error("ช่วงเวลานี้ถูกล็อกไปแล้ว"));
    if (url.includes("/hold"))
      return Promise.resolve({
        batchId: "batch-1",
        bookings: [{ id: "booking-1", totalPriceThb: 100, status: "hold" }],
        totalPriceThb: 100,
        promptPayPayload: "",
      });
    return Promise.resolve({});
  });
}

describe("PublicBookingPage", () => {
  it("prefills Google for a new claim and reloads the venue member after linking", async () => {
    let linked = false
    const apiRequest = vi.fn(async (url) => {
      if (url.includes("/public-auth/me")) return {user: {name: "Google Name"}, member: linked ? {name: "ปุ้ย BPPS", phone: "0812345678"} : null}
      if (url.endsWith("/public-auth/claim")) { linked = true; return {status: "ok"} }
      return apiMock()(url)
    })
    const wrapper = mount(PublicBookingPage, {props: {apiRequest, token: "tenant-token"}})
    await vi.waitFor(() => expect(wrapper.get('input[autocomplete="name"]').element.value).toBe("Google Name"))
    expect(wrapper.text()).toContain("ชื่อเดิมของสนามนี้")
    await wrapper.get('input[autocomplete="tel"]').setValue("0812345678")
    await wrapper.get("form").trigger("submit")
    await vi.waitFor(() => expect(wrapper.text()).toContain("ปุ้ย BPPS"))
    expect(wrapper.text()).not.toContain("Google Name")
    wrapper.unmount()
  })
  it("disables a past slot unless the venue explicitly allows it", async () => {
    const locked = availability();
    locked.serverNow = "2026-07-22T18:04:00+07:00";
    locked.settings.allowPastBooking = false;
    const lockedApi = vi.fn((url) => url.includes('/availability') ? Promise.resolve(locked) : apiMock()(url));
    const lockedWrapper = mount(PublicBookingPage, { props: { apiRequest: lockedApi, token: 'tenant-token' } });
    await vi.waitFor(() => expect(lockedWrapper.get('[data-testid="slot-court-1-960"]').text()).toBe('เวลาผ่านแล้ว'));
    lockedWrapper.unmount();

    const allowed = availability();
    allowed.serverNow = "2026-07-22T18:04:00+07:00";
    allowed.settings.allowPastBooking = true;
    const allowedApi = vi.fn((url) => url.includes('/availability') ? Promise.resolve(allowed) : apiMock()(url));
    const allowedWrapper = mount(PublicBookingPage, { props: { apiRequest: allowedApi, token: 'tenant-token' } });
    await vi.waitFor(() => expect(allowedWrapper.get('[data-testid="slot-court-1-960"]').text()).toBe('ว่าง'));
    allowedWrapper.unmount();
  });

  it("shows only the booker name for a confirmed slot", async () => {
    const confirmedAvailability = availability();
    confirmedAvailability.bookings.push({
      id: "confirmed-1",
      courtId: "court-1",
      startAt: "2026-07-22T18:00:00+07:00",
      endAt: "2026-07-22T19:00:00+07:00",
      status: "confirmed",
      bookerName: "คุณปุ้ย",
    });
    const baseApi = apiMock();
    const apiRequest = vi.fn((url, options) =>
      url.includes("/availability") ? Promise.resolve(confirmedAvailability) : baseApi(url, options),
    );
    const wrapper = mount(PublicBookingPage, { props: { apiRequest, token: "tenant-token" } });
    await vi.waitFor(() => expect(wrapper.get('[data-testid="slot-court-1-1080"]').text()).toBe("คุณปุ้ย"));
    expect(wrapper.get('[data-testid="slot-court-1-1080"]').text()).not.toContain("จองแล้ว");
    wrapper.unmount();
  });

  it("locks the booking action while saving to prevent double submission", async () => {
    let resolveHold
    const pendingHold = new Promise((resolve) => { resolveHold = resolve })
    const baseApi = apiMock()
    const apiRequest = vi.fn((url, options) => url.includes('/hold') ? pendingHold : baseApi(url, options))
    const wrapper = mount(PublicBookingPage, { props: { apiRequest, token: 'tenant-token' } })
    await vi.waitFor(() => expect(wrapper.text()).toContain('สนาม 1'))
    await wrapper.get('[data-testid="slot-court-1-960"]').trigger('click')
    const payButton = wrapper.findAll('button').find((button) => button.text().includes('ดำเนินการชำระเงิน'))
    await payButton.trigger('click')
    await payButton.trigger('click')
    expect(apiRequest.mock.calls.filter(([url]) => url.includes('/hold'))).toHaveLength(1)
    expect(payButton.attributes('disabled')).toBeDefined()
    expect(payButton.text()).toContain('กำลังล็อกช่วงเวลา')
    resolveHold({ batchId: 'batch-1', bookings: [{ holdExpiresAt: new Date(Date.now() + 300000).toISOString() }], totalPriceThb: 100, promptPayPayload: '' })
    await flushPromises()
    expect(wrapper.get('[data-testid="booking-toast"]').text()).toContain('ล็อกช่วงเวลาจองแล้ว')
    wrapper.unmount()
  })

  it("shows the full read-only booking table before member login", async () => {
    const apiRequest = vi.fn((url) => {
      if (url.includes("/availability")) return Promise.resolve(availability());
      if (url.includes("/public-auth/me")) {
        const error = new Error("unauthorized");
        error.status = 401;
        return Promise.reject(error);
      }
      return Promise.resolve({});
    });
    const wrapper = mount(PublicBookingPage, {
      props: { apiRequest, token: "tenant-token" },
    });

    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="guest-availability-summary"]').text()).toContain("สนาม 1"),
    );
    const summary = wrapper.get('[data-testid="guest-availability-summary"]');
    expect(wrapper.get('img[alt="โลโก้สนาม"]').attributes('src')).toBe('/api/public-booking/tenant-token/logo?v=qa-logo');
    expect(summary.text()).toContain("ว่าง 7 ช่วง");
    expect(summary.text()).toContain("16:00");
    expect(summary.text()).toContain("กำลังจอง");
    expect(summary.text()).toContain("รอตรวจสอบ");
    expect(summary.text()).toContain("เข้าสู่ระบบเพื่อเลือกช่วงเวลา");
    const table = wrapper.get('[data-testid="guest-booking-table"]');
    expect(table.findAll("tbody tr")).toHaveLength(3);
    expect(table.findAll("button")).toHaveLength(9);
    expect(table.findAll("button").every((button) => button.attributes("disabled") !== undefined)).toBe(true);
    wrapper.unmount();
  });

  it("keeps the guest booking table stable during auto-refresh", async () => {
    vi.useFakeTimers();
    let availabilityCalls = 0;
    let resolveRefresh;
    const refreshResponse = new Promise((resolve) => {
      resolveRefresh = resolve;
    });
    const apiRequest = vi.fn((url) => {
      if (url.includes("/availability")) {
        availabilityCalls += 1;
        return availabilityCalls === 1 ? Promise.resolve(availability()) : refreshResponse;
      }
      if (url.includes("/public-auth/me")) {
        const error = new Error("unauthorized");
        error.status = 401;
        return Promise.reject(error);
      }
      return Promise.resolve({});
    });
    const wrapper = mount(PublicBookingPage, {
      props: { apiRequest, token: "tenant-token" },
    });

    await flushPromises();
    expect(wrapper.get('[data-testid="guest-availability-summary"]').text()).toContain("สนาม 1");
    await vi.advanceTimersByTimeAsync(18000);
    await flushPromises();
    expect(availabilityCalls).toBe(2);
    expect(apiRequest.mock.calls.filter(([url]) => url.includes('/public-auth/me'))).toHaveLength(1);
    expect(apiRequest.mock.calls.filter(([url]) => url.includes('/availability'))[1][0]).toContain('includeConfiguration=false');
    expect(wrapper.get('[data-testid="guest-availability-summary"]').text()).toContain("สนาม 1");
    expect(wrapper.get('[data-testid="guest-booking-table"]').exists()).toBe(true);
    expect(wrapper.text()).not.toContain("กำลังโหลดตารางจองสนาม");

    resolveRefresh(availability());
    await flushPromises();
    wrapper.unmount();
    vi.useRealTimers();
  });

  it("shows a real booker name only when the availability API includes it", async () => {
    const namedAvailability = availability();
    namedAvailability.bookings[1].bookerName = "คุณปุ้ย";
    namedAvailability.settings.showBookerName = true;
    const apiRequest = vi.fn((url) => {
      if (url.includes("/availability")) return Promise.resolve(namedAvailability);
      if (url.includes("/public-auth/me")) return Promise.reject(Object.assign(new Error("unauthorized"), { status: 401 }));
      return Promise.resolve({});
    });
    const wrapper = mount(PublicBookingPage, { props: { apiRequest, token: "tenant-token" } });

    await vi.waitFor(() => expect(wrapper.text()).toContain("คุณปุ้ย"));
    expect(wrapper.find('.public-slot--pending').text()).toBe("รอตรวจสอบ · คุณปุ้ย");
    wrapper.unmount();
  });

  it("shows the closure reason directly without the closed prefix", async () => {
    const payload = availability();
    payload.closures = [{
      id: "closure-repair",
      courtId: "court-1",
      startAt: "2026-07-22T16:00:00+07:00",
      endAt: "2026-07-22T17:00:00+07:00",
      note: "ซ่อมพื้นสนาม",
    }];
    const apiRequest = vi.fn((url) => {
      if (url.includes("/availability")) return Promise.resolve(payload);
      if (url.includes("/public-auth/me")) {
        const error = new Error("unauthorized");
        error.status = 401;
        return Promise.reject(error);
      }
      return Promise.resolve({});
    });
    const wrapper = mount(PublicBookingPage, {
      props: { apiRequest, token: "tenant-token" },
    });

    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="guest-booking-table"]').text()).toContain("ซ่อมพื้นสนาม"),
    );
    const closedSlot = wrapper.get('[data-testid="guest-booking-table"]').find(".public-slot--closed");
    expect(closedSlot.text()).toBe("ซ่อมพื้นสนาม");
    expect(closedSlot.text()).not.toContain("ปิด");
    wrapper.unmount();
  });

  it("lists an active booking before the schedule and reopens its payment QR", async () => {
    const blockedReason = "มีรายการจองที่รอชำระเงิน กรุณาชำระรายการเดิมก่อนจองใหม่";
    const apiRequest = apiMock({
      canCreateBooking: false,
      blockedReason,
      queues: [
        {
          id: "batch-active",
          status: "hold",
          holdExpiresAt: new Date(Date.now() + 5 * 60 * 1000).toISOString(),
          totalPriceThb: 200,
          startAt: "2026-07-22T18:00:00+07:00",
          endAt: "2026-07-22T20:00:00+07:00",
          courtNames: ["สนาม 2"],
          promptPayPayload: "00020101021253037645406200.00",
        },
        {
          id: "batch-pending",
          status: "pending_review",
          totalPriceThb: 100,
          startAt: "2026-07-22T20:00:00+07:00",
          endAt: "2026-07-22T21:00:00+07:00",
          courtNames: ["สนาม 3"],
        },
      ],
    });
    const wrapper = mount(PublicBookingPage, {
      props: { apiRequest, token: "tenant-token" },
    });
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="active-booking-queues"]').text()).toContain(
        "รายการจองที่กำลังดำเนินการ",
      ),
    );
    expect(wrapper.get('[data-testid="active-booking-queues"]').text()).toContain("สนาม 2");
    expect(wrapper.get('[data-testid="active-booking-queues"]').text()).toContain("สนาม 3");
    expect(wrapper.get('[data-testid="active-booking-queues"]').text()).toContain("รอตรวจสอบการชำระเงิน");
    expect(wrapper.get('[data-testid="booking-blocked-reason"]').text()).toContain(blockedReason);
    await wrapper.get('[data-testid="slot-court-1-960"]').trigger("click");
    expect(wrapper.find('[data-testid="booking-summary"]').exists()).toBe(false);
    const reopenButton = wrapper
      .get('[data-testid="active-booking-queues"]')
      .findAll("button")
      .find((button) => button.text().includes("แสดง QR"));
    await reopenButton.trigger("click");
    await vi.waitFor(() => expect(wrapper.find('img[alt="QR PromptPay"]').exists()).toBe(true));
    expect(wrapper.text()).toContain("ชำระ ฿200");
    wrapper.unmount();
  });

  it("allows viewing another date while keeping it read-only when advance booking is off", async () => {
    const currentDate = new Date().toLocaleDateString("en-CA", {
      timeZone: "Asia/Bangkok",
    });
    let availabilityCalls = 0;
    const apiRequest = vi.fn((url) => {
      if (url.includes("/availability")) {
        availabilityCalls += 1;
        const payload = availability();
        payload.date = availabilityCalls === 1 ? currentDate : new Date(Date.now() + 86400000).toLocaleDateString("en-CA", { timeZone: "Asia/Bangkok" });
        payload.settings.allowOvernight = false;
        payload.bookingDateAllowed = availabilityCalls === 1;
        payload.bookingAcceptanceOpen = true;
        return Promise.resolve(payload);
      }
      if (url.includes("/public-auth/me"))
        return Promise.resolve({
          user: { name: "User" },
          member: { name: "สมาชิก", phone: "0882250419" },
        });
      return Promise.resolve({});
    });
    const wrapper = mount(PublicBookingPage, {
      props: { apiRequest, token: "tenant-token" },
    });
    await vi.waitFor(() =>
      expect(wrapper.get('input[type="date"]').attributes("disabled")).toBeUndefined(),
    );
    await wrapper.get('[data-testid="slot-court-1-960"]').trigger('click');
    expect(wrapper.find('[data-testid="booking-summary"]').exists()).toBe(true);
    await wrapper.get('button[aria-label="วันถัดไป"]').trigger("click");
    await vi.waitFor(() => expect(wrapper.text()).toContain("สามารถดูตารางได้อย่างเดียว"));
    expect(wrapper.find('[data-testid="booking-summary"]').exists()).toBe(false);
    expect(wrapper.find('input[type="date"]').exists()).toBe(true);
    await wrapper.get('[data-testid="slot-court-1-960"]').trigger('click');
    expect(wrapper.find('.public-slot--selected').exists()).toBe(false);
    wrapper.unmount();
  });

  it("keeps every public date control visible when advance booking is off", async () => {
    const apiRequest = apiMock();
    const wrapper = mount(PublicBookingPage, {
      props: { apiRequest, token: "tenant-token" },
    });
    await vi.waitFor(() => expect(wrapper.text()).toContain("เลือกวันและช่วงเวลา"));
    expect(wrapper.find('input[type="date"]').exists()).toBe(true);
    expect(wrapper.findAll(".booking-date-arrow").length).toBeGreaterThan(0);
    expect(wrapper.find(".booking-today-button").exists()).toBe(true);
    expect(wrapper.get("#public-booking-date-title").text()).toBeTruthy();
    wrapper.unmount();
  });

  it("separates statuses and supports independent multi-court slot selection", async () => {
    const wrapper = mount(PublicBookingPage, {
      props: { apiRequest: apiMock(), token: "tenant-token" },
    });
    await vi.waitFor(() => expect(wrapper.text()).toContain("สนาม 1"));

    expect(wrapper.text()).toContain("กำลังจอง");
    expect(wrapper.text()).toContain("รอตรวจสอบ");
    expect(wrapper.find(".public-slot--hold").exists()).toBe(true);
    expect(wrapper.text()).not.toContain("NaN");
    expect(wrapper.find(".public-slot--pending").exists()).toBe(true);
    expect(wrapper.get('[data-testid="slot-court-1-960"]').text()).toBe("ว่าง");
    expect(wrapper.get('[data-testid="slot-court-1-960"]').text()).not.toContain("฿");

    const firstSlot = wrapper.get('[data-testid="slot-court-1-960"]');
    await firstSlot.trigger("click");
    expect(wrapper.find('[data-testid="booking-summary"]').exists()).toBe(true);
    expect(firstSlot.attributes("aria-pressed")).toBe("true");

    await wrapper.get('[data-testid="slot-court-1-1020"]').trigger("click");
    expect(wrapper.get('[data-testid="booking-summary"]').text()).toContain(
      "120 นาที",
    );
    expect(wrapper.get('[data-testid="booking-summary"]').text()).toContain(
      "฿200",
    );

    await firstSlot.trigger("click");
    expect(firstSlot.attributes("aria-pressed")).toBe("false");
    expect(wrapper.get('[data-testid="booking-summary"]').text()).toContain(
      "60 นาที",
    );
    await wrapper.get('[data-testid="slot-court-1-1020"]').trigger("click");
    expect(wrapper.find('[data-testid="booking-summary"]').exists()).toBe(
      false,
    );

    await firstSlot.trigger("click");
    const otherCourtSlot = wrapper.get('[data-testid="slot-court-3-1020"]');
    await otherCourtSlot.trigger("click");
    expect(firstSlot.attributes("aria-pressed")).toBe("true");
    expect(otherCourtSlot.attributes("aria-pressed")).toBe("true");
    expect(wrapper.get('[data-testid="booking-summary"]').text()).toContain(
      "2 ช่วง",
    );
    expect(wrapper.get('[data-testid="booking-summary"]').text()).toContain("฿200");
    wrapper.unmount();
  });

  it("keeps only one selected interval when single-slot purchase is enabled", async () => {
    const apiRequest = apiMock();
    apiRequest.mockImplementation((url) => {
      if (url.includes('/availability')) { const data = availability(); data.settings.singleSlotPurchaseEnabled = true; return Promise.resolve(data); }
      if (url.includes('/public-auth/me')) return Promise.resolve({ user: { name: 'User' }, member: { name: 'สมาชิก', phone: '0882250419' } });
      if (url.includes('/mine')) return Promise.resolve({ items: [] });
      return Promise.resolve({});
    });
    const wrapper = mount(PublicBookingPage, { props: { apiRequest, token: 'tenant-token' } });
    await vi.waitFor(() => expect(wrapper.text()).toContain('สนาม 1'));
    await wrapper.get('[data-testid="slot-court-1-960"]').trigger('click');
    await wrapper.get('[data-testid="slot-court-1-1020"]').trigger('click');
    expect(wrapper.findAll('.public-slot--selected')).toHaveLength(1);
    expect(wrapper.get('[data-testid="slot-court-1-1020"]').classes()).toContain('public-slot--selected');
    wrapper.unmount();
  });

  it("keeps selections across dates and submits their own dates and prices in one batch", async () => {
    const baseApi = apiMock();
    const apiRequest = vi.fn((url, options) => {
      if (!url.includes('/availability')) return baseApi(url, options);
      const data = availability();
      data.date = new URL(url, 'https://example.test').searchParams.get('date');
      data.settings.allowOvernight = true;
      data.settings.useSamePrice = false;
      data.courts[0].slotPrices = Object.fromEntries(Array.from({ length: 7 }, (_, day) => [`${day}:960`, 100 + day * 10]));
      data.bookings = [];
      return Promise.resolve(data);
    });
    const wrapper = mount(PublicBookingPage, { props: { apiRequest, token: 'tenant-token' } });
    await vi.waitFor(() => expect(wrapper.get('[data-testid="slot-court-1-960"]').exists()).toBe(true));
    const today = wrapper.get('input[type="date"]').element.value;
    const tomorrow = new Date(Date.parse(`${today}T00:00:00Z`) + 86400000).toISOString().slice(0, 10);
    await wrapper.get('[data-testid="slot-court-1-960"]').trigger('click');
    await wrapper.get('[data-testid="slot-court-1-1020"]').trigger('click');
    await wrapper.get('button[aria-label="วันถัดไป"]').trigger('click');
    await flushPromises();
    expect(wrapper.get('[data-testid="booking-summary"]').text()).toContain('2 ช่วง');
    expect(wrapper.get('[data-testid="slot-court-1-960"]').attributes('aria-pressed')).toBe('false');
    await wrapper.get('[data-testid="slot-court-1-960"]').trigger('click');
    await wrapper.get('button[aria-label="วันก่อนหน้า"]').trigger('click');
    await flushPromises();
    expect(wrapper.get('[data-testid="slot-court-1-960"]').attributes('aria-pressed')).toBe('true');
    expect(wrapper.get('[data-testid="booking-summary"]').text()).toContain('3 ช่วง');
    await wrapper.findAll('button').find(button => button.text().includes('ดำเนินการชำระเงิน')).trigger('click');
    const [, options] = apiRequest.mock.calls.find(([url]) => url.includes('/hold'));
    const body = JSON.parse(options.body);
    const firstPrice = 100 + new Date(`${today}T00:00:00Z`).getUTCDay() * 10;
    const secondPrice = 100 + new Date(`${tomorrow}T00:00:00Z`).getUTCDay() * 10;
    expect(body.expectedTotal).toBe(firstPrice + 100 + secondPrice);
    expect(body.items.map(item => item.startAt)).toEqual(firstPrice === 100
      ? [`${today}T16:00`, `${tomorrow}T16:00`]
      : [`${today}T16:00`, `${today}T17:00`, `${tomorrow}T16:00`]);
    wrapper.unmount();
  });

  it("uses the uploaded bank payment QR when that mode is selected", async () => {
    const data = availability();
    data.settings.paymentQrMode = "uploaded";
    data.settings.paymentQrImageUrl = "/api/public-booking/tenant-token/payment-qr-image?v=qr1";
    const apiRequest = vi.fn((url) => {
      if (url.includes("/availability")) return Promise.resolve(data);
      if (url.includes("/mine")) return Promise.resolve({ items: [{
        id: "uploaded-qr-booking",
        status: "hold",
        holdExpiresAt: new Date(Date.now() + 5 * 60 * 1000).toISOString(),
        totalPriceThb: 100,
        promptPayPayload: "",
        courtNames: ["สนาม 1"],
        startAt: "2026-07-22T16:00:00+07:00",
        endAt: "2026-07-22T17:00:00+07:00",
      }] });
      if (url.includes("/public-auth/me")) return Promise.resolve({ user: { name: "User" }, member: { name: "สมาชิก", phone: "0882250419" } });
      return Promise.resolve({});
    });
    const wrapper = mount(PublicBookingPage, { props: { apiRequest, token: "tenant-token" } });
    await vi.waitFor(() => expect(wrapper.text()).toContain("รายการจองที่กำลังดำเนินการ"));
    const button = wrapper.get('[data-testid="active-booking-queues"]').findAll('button').find((item) => item.text().includes('แสดง QR'));
    await button.trigger('click');
    expect(wrapper.get('img[alt="QR PromptPay"]').attributes('src')).toBe('/api/public-booking/tenant-token/payment-qr-image?v=qr1');
    wrapper.unmount();
  });

  it("shows a toast and refreshes availability when hold creation loses the race", async () => {
    const baseApi = apiMock();
    let otherPlayerBooked = false;
    const apiRequest = vi.fn((url, options) => {
      if (url.includes('/availability')) {
        const data = availability();
        if (otherPlayerBooked) data.bookings.push({ courtId: 'court-1', startAt: `${data.date}T16:00:00+07:00`, endAt: `${data.date}T17:00:00+07:00`, status: 'confirmed' });
        return Promise.resolve(data);
      }
      if (url.includes('/hold')) return Promise.reject(Object.assign(new Error('ช่วงเวลานี้ถูกล็อกไปแล้ว'), { status: 409 }));
      return baseApi(url, options);
    });
    const wrapper = mount(PublicBookingPage, {
      props: { apiRequest, token: "tenant-token" },
    });
    await vi.waitFor(() => expect(wrapper.text()).toContain("สนาม 1"));
    await wrapper.get('[data-testid="slot-court-1-960"]').trigger("click");
    otherPlayerBooked = true;
    await wrapper
      .findAll("button")
      .find((button) => button.text().includes("ดำเนินการชำระเงิน"))
      .trigger("click");
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="booking-toast"]').text()).toContain(
        "ช่วงเวลานี้ถูกล็อกไปแล้ว",
      ),
    );
    expect(wrapper.find('[data-testid="booking-summary"]').exists()).toBe(
      false,
    );
    expect(
      apiRequest.mock.calls.filter(([url]) => url.includes("/availability"))
        .length,
    ).toBeGreaterThan(1);
    await vi.waitFor(() => expect(wrapper.get('[data-testid="slot-court-1-960"]').text()).toBe('จองแล้ว'));
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false);
    wrapper.unmount();
  });

  it("shows the cancellation reason as a toast when slip upload loses to admin cancel", async () => {
    const baseApi = apiMock({
      queues: [{
        id: "batch-cancelled",
        status: "hold",
        holdExpiresAt: new Date(Date.now() + 5 * 60 * 1000).toISOString(),
        totalPriceThb: 100,
        startAt: "2026-07-22T18:00:00+07:00",
        endAt: "2026-07-22T19:00:00+07:00",
        courtNames: ["สนาม 1"],
        promptPayPayload: "",
      }],
    });
    const apiRequest = vi.fn((url, options) => {
      if (url.includes("/slip/")) {
        return Promise.reject(new Error("รายการจองนี้ถูกผู้ดูแลยกเลิกแล้ว กรุณาเลือกเวลาใหม่"));
      }
      return baseApi(url, options);
    });
    vi.stubGlobal("FileReader", class {
      readAsDataURL() {
        this.result = "data:image/png;base64,iVBORw0KGgo=";
        queueMicrotask(() => this.onload?.());
      }
    });
    vi.stubGlobal("createImageBitmap", vi.fn(async () => ({ width: 640, height: 960, close: vi.fn() })));
    const wrapper = mount(PublicBookingPage, {
      props: { apiRequest, token: "tenant-token" },
    });
    await vi.waitFor(() => expect(wrapper.find('[data-testid="active-booking-queues"]').exists()).toBe(true));
    const reopenButton = wrapper
      .get('[data-testid="active-booking-queues"]')
      .findAll("button")
      .find((button) => button.text().includes("แสดง QR"));
    await reopenButton.trigger("click");
    const input = wrapper.get('input[type="file"]');
    Object.defineProperty(input.element, "files", {
      configurable: true,
      value: [new File(["slip"], "slip.png", { type: "image/png" })],
    });
    await input.trigger("change");
    await vi.waitFor(() =>
      expect(wrapper.get('[data-testid="booking-toast"]').text()).toContain("ถูกผู้ดูแลยกเลิกแล้ว"),
    );
    expect(wrapper.find(".public-payment-sheet").exists()).toBe(false);
    wrapper.unmount();
    vi.unstubAllGlobals();
  });

	 it("explains that an SCB SlipOK 1010 response will be retried automatically", async () => {
		 const baseApi = apiMock({
			 queues: [{
				 id: "batch-scb-retry",
				 status: "hold",
				 holdExpiresAt: new Date(Date.now() + 5 * 60 * 1000).toISOString(),
				 totalPriceThb: 100,
				 startAt: "2026-07-22T18:00:00+07:00",
				 endAt: "2026-07-22T19:00:00+07:00",
				 courtNames: ["สนาม 1"],
				 promptPayPayload: "",
			 }],
		 });
		 const apiRequest = vi.fn((url, options) => {
			 if (url.includes("/slip/")) return Promise.resolve({ status: "pending_review", verificationStatus: "pending_retry" });
			 return baseApi(url, options);
		 });
		 vi.stubGlobal("createImageBitmap", vi.fn(async () => ({ width: 640, height: 960, close: vi.fn() })));
		 const wrapper = mount(PublicBookingPage, { props: { apiRequest, token: "tenant-token" } });
		 await vi.waitFor(() => expect(wrapper.find('[data-testid="active-booking-queues"]').exists()).toBe(true));
		 const reopenButton = wrapper.get('[data-testid="active-booking-queues"]').findAll("button").find((button) => button.text().includes("แสดง QR"));
		 await reopenButton.trigger("click");
		 const input = wrapper.get('input[type="file"]');
		 Object.defineProperty(input.element, "files", { configurable: true, value: [new File(["slip"], "slip.png", { type: "image/png" })] });
		 await input.trigger("change");
		 await vi.waitFor(() => expect(wrapper.get('[data-testid="booking-toast"]').text()).toContain("ตรวจซ้ำอัตโนมัติประมาณ 2 นาที"));
		 wrapper.unmount();
		 vi.unstubAllGlobals();
	 });
});
