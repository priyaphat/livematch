import { flushPromises, mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import PublicProfilePage from "./PublicProfilePage.vue";

describe("PublicProfilePage", () => {
  it("shows logout for an authenticated member", async () => {
    const apiRequest = vi.fn().mockResolvedValue({
      member: { name: "ผู้ทดสอบ", email: "user@example.com", active: true },
      bookingToken: "tenant-token",
      bookings: [],
      payments: [],
      matches: [],
      serverNow: new Date().toISOString(),
    });
    const wrapper = mount(PublicProfilePage, {
      props: { apiRequest, token: "profile-token", theme: "light" },
    });
    await flushPromises();
    expect(wrapper.get("button.signout").text()).toContain("ออกจากระบบ");
    wrapper.unmount();
  });

  it("loads profile history one page at a time", async () => {
    const apiRequest = vi.fn((url) => {
      const page = Number(
        new URL(url, "http://localhost").searchParams.get("bookingPage") || 1,
      );
      return Promise.resolve({
        member: { name: "ผู้ทดสอบ", email: "user@example.com", active: true },
        bookingToken: "tenant-token",
        bookings: [
          {
            id: `booking-${page}`,
            courtName: `สนามหน้า ${page}`,
            startAt: "2026-07-23T18:00:00+07:00",
            endAt: "2026-07-23T19:00:00+07:00",
            status: "confirmed",
            totalPriceThb: 100,
          },
        ],
        payments: [],
        matches: [],
        pagination: {
          bookings: { page, pageSize: 10, total: 11 },
          payments: { page: 1, pageSize: 10, total: 0 },
          matches: { page: 1, pageSize: 10, total: 0 },
        },
        serverNow: new Date().toISOString(),
      });
    });
    const wrapper = mount(PublicProfilePage, {
      props: { apiRequest, token: "profile-token", theme: "light" },
    });
    await flushPromises();
    expect(wrapper.text()).toContain("สนามหน้า 1");
    const next = wrapper
      .find(".historyPager")
      .findAll("button")
      .find((button) => button.text() === "ถัดไป");
    await next.trigger("click");
    await flushPromises();
    expect(apiRequest.mock.calls.at(-1)[0]).toContain("bookingPage=2");
    expect(wrapper.text()).toContain("สนามหน้า 2");
    wrapper.unmount();
  });

  it("keeps an existing long Google name while saving another field and limits a changed name", async () => {
    const legacyName =
      "ชื่อสมาชิกจาก Google ที่ยาวเกินสามสิบตัวอักษรและต้องเก็บไว้";
    const apiRequest = vi.fn((url, options = {}) => {
      if (options.method === "PATCH") return Promise.resolve({ status: "ok" });
      return Promise.resolve({
        member: {
          name: legacyName,
          phone: "0812345678",
          email: "user@example.com",
          active: true,
        },
        bookings: [],
        payments: [],
        matches: [],
        pagination: {},
        serverNow: new Date().toISOString(),
      });
    });
    const wrapper = mount(PublicProfilePage, {
      props: { apiRequest, token: "profile-token", theme: "light" },
    });
    await flushPromises();
    await wrapper.get(".edit").trigger("click");
    const fields = wrapper.findAll(".memberField input");
    await fields[1].setValue("0899999999");
    await wrapper.get("form.memberEdit").trigger("submit");
    await flushPromises();
    const patchCall = apiRequest.mock.calls.find(
      ([, options]) => options?.method === "PATCH",
    );
    expect(JSON.parse(patchCall[1].body).name).toBe(legacyName);

    await wrapper.get(".edit").trigger("click");
    await wrapper.get(".memberField input").setValue("ก".repeat(31));
    expect(wrapper.text()).toContain("ชื่อสมาชิกต้องไม่เกิน 30 ตัวอักษร");
    expect(
      wrapper.find("button[form=profileEdit]").attributes("disabled"),
    ).toBeDefined();
    wrapper.unmount();
  });

  it("keeps an unsaved profile edit when changing history pages", async () => {
    const apiRequest = vi.fn().mockResolvedValue({
      member: {
        id: "member-1",
        name: "ชื่อเดิม",
        phone: "0812345678",
        email: "user@example.com",
      },
      bookings: [],
      payments: [],
      matches: [],
      pagination: { bookings: { total: 11, pageSize: 10 } },
    });
    const wrapper = mount(PublicProfilePage, {
      props: { apiRequest, token: "profile-token", theme: "light" },
    });
    await flushPromises();
    await wrapper.get(".edit").trigger("click");
    const name = wrapper.findAll(".memberField input")[0];
    await name.setValue("กำลังแก้ไข");
    await wrapper.find(".historyPager").findAll("button")[1].trigger("click");
    await flushPromises();
    expect(name.element.value).toBe("กำลังแก้ไข");
    await wrapper.find(".bottom button").trigger("click");
    await wrapper.get(".edit").trigger("click");
    expect(wrapper.get(".memberField input").element.value).toBe("ชื่อเดิม");
    wrapper.unmount();
  });

  it("uploads a booking slip using the same multipart request as public booking", async () => {
    vi.stubGlobal(
      "createImageBitmap",
      vi.fn(async () => ({ width: 320, height: 420, close: vi.fn() })),
    );
    const apiRequest = vi.fn((url, options = {}) => {
      if (options.method === "POST")
        return Promise.resolve({ status: "pending_review" });
      return Promise.resolve({
        member: {
          id: "member-1",
          name: "ผู้ทดสอบ",
          phone: "0812345678",
          email: "user@example.com",
        },
        bookingToken: "tenant-token",
        bookings: [],
        slipHolds: [
          {
            paymentStatus: "unpaid",
            id: "booking-1",
            courtName: "สนาม 1",
            status: "hold",
            totalPriceThb: 120,
            holdExpiresAt: new Date(Date.now() + 300000).toISOString(),
          },
        ],
        payments: [],
        matches: [],
      });
    });
    const wrapper = mount(PublicProfilePage, {
      props: { apiRequest, token: "profile-token", theme: "light" },
    });
    await flushPromises();
    await wrapper.get(".slip button").trigger("click");
    const input = wrapper.get("dialog input[type=file]");
    const file = new File([new Uint8Array([1, 2, 3])], "slip.png", {
      type: "image/png",
    });
    Object.defineProperty(input.element, "files", {
      value: [file],
      configurable: true,
    });
    await input.trigger("change");
    const submit = wrapper.get(".bottom .upload");
    await Promise.all([submit.trigger("click"), submit.trigger("click")]);
    await flushPromises();
    const [url, options] = apiRequest.mock.calls.find(
      ([, opts]) => opts?.method === "POST",
    );
    expect(
      apiRequest.mock.calls.filter(([, opts]) => opts?.method === "POST"),
    ).toHaveLength(1);
    expect(url).toBe("/api/public-booking/tenant-token/slip/booking-1");
    expect(options.body).toBeInstanceOf(FormData);
    expect(options.body.get("slip").name).toBe("slip.png");
    wrapper.unmount();
    vi.unstubAllGlobals();
  });
});

describe("Member editorial profile", () => {
  const hold = (id, extra = {}) => ({
    id,
    status: "hold",
    paymentStatus: "unpaid",
    courtName: "สนาม " + id,
    holdExpiresAt: new Date(Date.now() + 60000).toISOString(),
    totalPriceThb: 100,
    ...extra,
  });
  async function page(data = {}, api) {
    const apiRequest =
      api ||
      vi.fn().mockResolvedValue({
        member: { name: "พิม", active: true },
        bookingToken: "venue",
        bookings: [],
        payments: [],
        matches: [],
        ...data,
      });
    const w = mount(PublicProfilePage, {
      attachTo: document.body,
      props: { apiRequest, token: "test", theme: "light" },
    });
    await flushPromises();
    return w;
  }
  it.each([
    ["", "", 0, "ยังไม่มีแรงค์", "อีก 10 คะแนนถึง Bronze"],
    ["bronze", "bronze", 10, "Bronze", "อีก 40 คะแนนถึง Silver"],
    ["silver", "silver", 73.25, "Silver", "อีก 26.75 คะแนนถึง Gold"],
    ["gold", "gold", 100, "Gold", "อีก 100 คะแนนถึง Platinum"],
    ["platinum", "platinum", 200, "Platinum", "ถึงระดับคะแนนสูงสุดแล้ว"],
    ["vip", "silver", 70, "VIP", "อีก 30 คะแนนถึง Gold"],
    ["vip", "platinum", 210, "VIP", "ถึงระดับคะแนนสูงสุดแล้ว"],
  ])(
    "shows %s with snapshot %s at %s",
    async (frame, tier, points, label, progress) => {
      const w = await page({
        rank: { frame, tier, points, tiers: [10, 50, 100, 200] },
      });
      expect(w.get(".rankBar strong").text()).toBe(label);
      expect(w.get(".progress").text()).toContain(progress);
      w.unmount();
    },
  );
  it("hides disabled rank and confirmed bookings do not enable upload", async () => {
    const w = await page({
      rank: null,
      upcomingCount: 12,
      bookings: [hold("1", { status: "confirmed" })],
    });
    expect(w.find(".rankBar").exists()).toBe(false);
    expect(w.find(".slip").exists()).toBe(false);
    await w.get(".inspectRow").trigger("click");
    expect(w.find(".upload").exists()).toBe(false);
    w.unmount();
  });
  it("opens all rows and restores row focus; multiple holds are grouped by batch", async () => {
    const list = [
      hold("a", { batchId: "A" }),
      hold("b", { batchId: "A" }),
      hold("c"),
    ];
    const w = await page({ bookings: list, slipHolds: list });
    expect(w.get(".slip").text()).toContain("฿200");
    await w.get(".slip button").trigger("click");
    expect(w.findAll(".expand")).toHaveLength(2);
    await w.findAll(".expand")[1].trigger("click");
    expect(w.get(".body").text()).toContain("สนาม c");
    await w.get(".bottom button").trigger("click");
    for (const b of w.findAll(".inspectRow")) {
      await b.trigger("click");
      expect(w.get(".bottom .upload").text()).toContain("ไปส่งสลิป");
      await w.get(".bottom button").trigger("click");
      await flushPromises();
      expect(document.activeElement).toBe(b.element);
    }
    w.unmount();
  });
  it("rejects invalid file and expires while open without submission", async () => {
    vi.useFakeTimers({ toFake: ["Date", "setInterval", "clearInterval"] });
    try {
      const w = await page({ slipHolds: [hold("1")] });
      await w.get(".slip button").trigger("click");
      const input = w.get("dialog input");
      Object.defineProperty(input.element, "files", {
        value: [new File(["x"], "bad.txt")],
      });
      await input.trigger("change");
      expect(w.get("dialog [role=alert]").text()).toContain("JPEG");
      await vi.advanceTimersByTimeAsync(61000);
      expect(w.find(".upload").exists()).toBe(false);
      expect(w.get(".body").text()).toContain("หมดเวลา");
      w.unmount();
    } finally {
      vi.useRealTimers();
    }
  });
  it("shows initials before a slow load, on error and in the editor", async () => {
    const w = await page({ member: { name: "พิม", avatarUrl: "/missing" } });
    expect(w.get(".figure .initial").text()).toBe("พ");
    await w.get(".figure img").trigger("load");
    expect(w.find(".figure .initial").exists()).toBe(false);
    await w.get(".figure img").trigger("error");
    await w.get(".edit").trigger("click");
    expect(w.get(".big .initial").text()).toBe("พ");
    w.unmount();
  });
  it("clears bill on session end", async () => {
    const w = await page({
      payments: [
        {
          id: "p",
          kind: "pos",
          detailItems: [
            { label: "รายการทดสอบ", quantity: 1, amountSatang: 200 },
          ],
        },
      ],
    });
    await w.findAll("nav button")[1].trigger("click");
    await w.get(".inspectRow").trigger("click");
    expect(w.text()).toContain("รายการทดสอบ");
    window.dispatchEvent(new CustomEvent("livematch:session-ended"));
    await flushPromises();
    expect(w.text()).not.toContain("รายการทดสอบ");
    w.unmount();
  });
});
