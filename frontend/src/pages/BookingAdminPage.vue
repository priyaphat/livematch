<script setup>
import { computed, onMounted, onUnmounted, reactive, ref } from "vue";
import QRCode from "qrcode";
import BookingPricingEditor from "../components/BookingPricingEditor.vue";
import { bookingSlotPrice, bookingDateTimePrice } from "../bookingPricing";
import {
  ArrowLeft,
  BarChart3,
  CalendarDays,
  CheckCircle2,
  Clock3,
  ClipboardList,
  Copy,
  Coins,
  Download,
  Eye,
  History,
  Plus,
  QrCode,
  RefreshCw,
  Save,
  Settings,
  ShieldCheck,
  UserRound,
  Users,
  X,
  XCircle,
} from "@lucide/vue";
import { exportBookingAdminExcel } from "../adminExcelExport";
import AdminWorkspace from "../components/AdminWorkspace.vue";

const props = defineProps(["apiRequest", "auth", "theme"]);
const emit = defineEmits(["toggle-theme"]);
const AUTO_REFRESH_MS = 10000;
const today = new Date().toLocaleDateString("en-CA", {
  timeZone: "Asia/Bangkok",
});
const state = reactive({
  bookings: [],
  pendingReviews: [],
  closures: [],
  date: today,
  loading: false,
  error: "",
});
const settings = reactive({});
const savedScheduleSettings = reactive({});
const settingsBaseline = ref({});
const settingsFormError = ref("");
const settingsUploadBusy = reactive(new Set());
const slipQuotaLoading = ref(false);
const courts = ref([]);
const activeTab = ref("pending");
const settingsTab = ref("booking");
const editor = ref(null);
const review = ref(null);
const reschedule = ref(null);
const historyDetail = ref(null);
const bookingRefund = ref(null);
const refundBusy = ref(false);
const qrModal = ref(false);
const qrDataUrl = ref("");
const qrStatus = ref("");
const settingsStatus = ref("");
const paymentTestQr = ref("");
const paymentTestError = ref("");
const paymentTestLoading = ref(false);
const telegramCheckLoading = ref(false);
const telegramCheckResult = ref(null);
const telegramCheckError = ref("");
const lastUpdated = ref(null);
const scheduleScroll = ref(null);
const newCourt = reactive({ name: "", pricePerInterval: 100 });
const courtEditor = ref(null);
const courtDeleteTarget = ref(null);
const sharedCourtPrice = computed(() => courts.value.find(court => !court.deleted)?.pricePerInterval ?? null);
const courtEditorBusy = computed(() => courtEditor.value?.id ? courtBusy.has(courtEditor.value.id) : actionBusy.addCourt);
const courtEditorUsesSharedPrice = computed(() => !!savedScheduleSettings.useSamePrice && sharedCourtPrice.value !== null);
const historyItems = ref([]);
const historyLoading = ref(false);
const historyPage = ref(1);
const historyPageSize = ref(20);
const historyTotal = ref(0);
const dashboardPeriod = ref("day");
const dashboardCustomRange = reactive({
  startDate: addDateDays(today, -6),
  endDate: today,
});
const dashboardLoading = ref(false);
const dashboardError = ref("");
const dashboard = reactive({
  period: "day",
  startAt: "",
  endAt: "",
  summary: { confirmedBookings: 0, paidRevenueThb: 0, outstandingRevenueThb: 0, newCustomers: 0, returningCustomers: 0, maxRepeatBookings: 0 },
  courts: [],
  trend: [],
});
const pendingPage = ref(1);
const pendingPageSize = 10;
const pendingTotal = ref(0);
const pendingIsServerPaginated = ref(false);
const historyFilters = reactive({
  startDate: addDateDays(today, -30),
  endDate: addDateDays(today, 30),
  courtId: "",
  phone: "",
});
const exportFilters = reactive({
  startDate: today,
  endDate: today,
  status: "all",
});
const exportLoading = ref(false);
const exportStatus = ref("");
const incidents = reactive({ items: [], page: 1, pageSize: 20, total: 0, totalPages: 1, search: "", type: "", loading: false });
const slipOKQuota = reactive({ month: "", used: 0, remaining: null, limit: 0, limitEnabled: false, capReached: false, error: "" });
const actionBusy = reactive({ entry: false, reopen: false, review: false, reschedule: false, settings: false, addCourt: false });
const courtBusy = reactive(new Set());
const blockBusy = reactive(new Set());
const adminToast = reactive({ message: "", tone: "success" });
let timer;
let adminToastTimer;
let settingsReady = false;
let fullSettingsReady = false;
let overviewRequest = 0;
let memberSearchRequest = 0;

const tabs = computed(() => [
  {
    id: "pending",
    label: "รอตรวจสอบ · จอง",
    icon: ClipboardList,
    count: pendingTotal.value,
  },
  { id: "dashboard", label: "Dashboard", icon: BarChart3 },
  { id: "history", label: "ประวัติการจอง", icon: History },
  { id: "blacklist", label: "Blacklist", icon: ShieldCheck, count: incidents.total },
  { id: "export", label: "รายงาน", icon: Download },
  { id: "settings", label: "ตั้งค่า", icon: Settings },
]);

function showAdminToast(message, tone = "success") {
  adminToast.message = message;
  adminToast.tone = tone;
  clearTimeout(adminToastTimer);
  adminToastTimer = setTimeout(() => { adminToast.message = ""; }, 3500);
}

function setCourtBusy(id, busy) {
  if (busy) courtBusy.add(id);
  else courtBusy.delete(id);
}
const settingsTabs = [
  { id: "booking", label: "ตารางและกติกา", description: "ตั้งเวลาเปิดสนาม เวลารับจอง และเงื่อนไขการจองของลูกค้า", icon: CalendarDays },
  { id: "payment", label: "การรับชำระ", description: "กำหนด QR รับเงินและการแจ้งเตือนผ่าน Telegram", icon: Coins },
  { id: "slipok", label: "Auto Slip", description: "ตั้งค่าตรวจสลิปอัตโนมัติและโควตาการใช้งาน", icon: CheckCircle2 },
  { id: "security", label: "Blacklist และความปลอดภัย", description: "กำหนดนโยบายบล็อกบัญชีที่ส่งสลิปผิดปกติ", icon: ShieldCheck },
  { id: "display", label: "การแสดงผล", description: "ปรับโลโก้ ข้อความแจ้งเตือน และข้อมูลบนหน้าจองลูกค้า", icon: Eye },
  { id: "courts", label: "จัดการสนาม" },
];
const selectedSettingsTab = computed(() => settingsTabs.find(item => item.id === settingsTab.value));
const telegramGroups = [
  { label: "รายการรอตรวจ", options: [
    { key: "pending", label: "แจ้งพร้อมปุ่มอนุมัติและปฏิเสธ", initial: true },
  ] },
  { label: "ผลจาก Auto Slip", options: [
    { key: "autoApproved", label: "อนุมัติอัตโนมัติ", initial: true },
    { key: "autoRejected", label: "ปฏิเสธอัตโนมัติ", initial: true },
  ] },
  { label: "ผลจากแอดมิน", options: [
    { key: "adminApproved", label: "อนุมัติแล้ว", initial: false },
    { key: "adminRejected", label: "ปฏิเสธแล้ว", initial: false },
  ] },
];
const telegramOptions = telegramGroups.flatMap(group => group.options);
const editableSettingsKeys = [
  ...telegramOptions.map(({ key }) => "telegram_" + key),
  "openTime", "closeTime", "intervalMinutes", "allowOvernight", "bookingPaused",
  "bookingAcceptanceEnabled", "bookingAcceptanceOpenTime", "bookingAcceptanceCloseTime",
  "allowPastBooking", "singleSlotPurchaseEnabled", "paymentQrMode", "promptPayType",
  "promptPayId", "paymentQrImage", "promptPayReceiverName", "telegramBotToken", "telegramChatId", "telegramSource", "telegramEnabled",
  "slipOKEnabled", "slipOKBranchId", "slipOKApiKey", "slipOKLimitEnabled", "slipOKMonthlyCap",
  "blockAccountEnabled", "blockDurationMinutes", "showBookerName", "logoData", "popupEnabled", "popupImage",
];
const changedSettingsKeys = computed(() => editableSettingsKeys.filter(key => settings[key] !== settingsBaseline.value[key]));
const settingsDirty = computed(() => changedSettingsKeys.value.length > 0);
function paymentSettingsDraft(value = {}) {
  const draft = {
    logoData: "",
    popupImage: "",
    paymentQrImage: "",
    ...value,
    telegramBotToken: "",
    telegramSource: value.telegramLink?.source || "",
    telegramEnabled: value.telegramLink?.bookingOn ?? true,
    ...Object.fromEntries(telegramOptions.map(({ key, initial }) =>
      ["telegram_" + key, value.telegramLink?.bookingEvents?.[key] ?? initial])),
    slipOKApiKey: "",
  };
  if (!["mobile", "national_id", "ewallet"].includes(draft.promptPayType)) {
    draft.promptPayType = "mobile";
    draft.promptPayId = "";
  }
  return draft;
}

function changePaymentQRType(event) {
  settings.promptPayType = event.target.value;
  settings.promptPayId = "";
  clearPaymentTest();
}

function clearPaymentTest() {
  paymentTestQr.value = "";
  paymentTestError.value = "";
}

function resetSettingsDraft() {
  Object.assign(settings, settingsBaseline.value);
  settingsStatus.value = "";
  settingsFormError.value = "";
  clearPaymentTest();
}

function currentPaymentTarget() {
  const type = settings.promptPayType || "mobile";
  const id = String(settings.promptPayId || "").replace(/\D/g, "");
  if (!id) throw new Error("กรุณากรอกเลขสำหรับรับชำระ");
  return { promptPayType: type, promptPayId: id };
}

async function testPaymentQR() {
  if (paymentTestLoading.value) return;
  paymentTestLoading.value = true;
  paymentTestQr.value = "";
  paymentTestError.value = "";
  try {
    const target = currentPaymentTarget();
    const result = await props.apiRequest("/api/admin/booking/payment-qr-test", {
      method: "POST",
      body: JSON.stringify({ ...target, amountThb: 1 }),
    });
    paymentTestQr.value = await QRCode.toDataURL(result.promptPayPayload, {
      width: 300,
      margin: 1,
      errorCorrectionLevel: "M",
    });
  } catch (error) {
    paymentTestError.value = error.message || "สร้าง QR ทดสอบไม่สำเร็จ";
  } finally {
    paymentTestLoading.value = false;
  }
}
const pendingBookings = computed(() => {
  const groups = new Map();
  for (const booking of state.pendingReviews) {
    const key = booking.batchId || booking.id;
    if (!groups.has(key)) {
      groups.set(key, {
        ...booking,
        items: [booking],
        totalPriceThb: Number(booking.totalPriceThb || 0),
      });
      continue;
    }
    const group = groups.get(key);
    group.items.push(booking);
    group.totalPriceThb += Number(booking.totalPriceThb || 0);
		if (!group.slipUrl && booking.slipUrl) group.slipUrl = booking.slipUrl;
		if (!group.slipData && booking.slipData) group.slipData = booking.slipData;
  }
  return [...groups.values()].map((group) => ({
    ...group,
    courtCount: new Set(group.items.map((item) => item.courtId)).size,
  }));
});
const activeCourts = computed(() => courts.value.filter((court) => court.active));
const pendingTotalPages = computed(() =>
  Math.max(1, Math.ceil(pendingTotal.value / pendingPageSize)),
);
const calendarWeekdays = ["อา", "จ", "อ", "พ", "พฤ", "ศ", "ส"];
const calendarMonthLabel = computed(() => new Intl.DateTimeFormat("th-TH", { month: "long", year: "numeric", timeZone: "Asia/Bangkok" }).format(new Date(`${state.date}T12:00:00+07:00`)));
const calendarDays = computed(() => {
  const [year, month] = state.date.split("-").map(Number);
  const first = new Date(Date.UTC(year, month - 1, 1));
  const count = new Date(Date.UTC(year, month, 0)).getUTCDate();
  const days = Array.from({ length: first.getUTCDay() }, (_, index) => ({ key: `blank-${index}` }));
  for (let day = 1; day <= count; day++) days.push({ key: day, day, date: new Date(Date.UTC(year, month - 1, day)).toISOString().slice(0,10) });
  return days;
});
const dailySlots = computed(() => {
  const result = { total: 0, free: 0, busy: 0, pending: 0, hold: 0, closed: 0 };
  for (const court of activeCourts.value) for (const minute of slots.value) {
    result.total++;
    const info = cell(court, minute);
    const status = info.kind === "free" ? "free" : info.kind === "closure" ? "closed" : info.item.status === "pending_review" ? "pending" : info.item.status === "hold" ? "hold" : "busy";
    result[status]++;
  }
  return result;
});
const availabilityRing = computed(() => {
  const { total, busy, free, pending, hold } = dailySlots.value;
  if (!total) return { background: "var(--ws-soft)" };
  const bookedEnd = busy / total * 100;
  const freeEnd = (busy + free) / total * 100;
  const pendingEnd = (busy + free + pending + hold) / total * 100;
  return { background: `conic-gradient(var(--booking-ring-busy) 0 ${bookedEnd}%, var(--booking-ring-free) ${bookedEnd}% ${freeEnd}%, var(--booking-ring-pending) ${freeEnd}% ${pendingEnd}%, var(--booking-ring-closed) ${pendingEnd}% 100%)` };
});
const pagedPendingBookings = computed(() => {
  if (pendingIsServerPaginated.value) return pendingBookings.value;
  const start = (pendingPage.value - 1) * pendingPageSize;
  return pendingBookings.value.slice(start, start + pendingPageSize);
});
const historyTotalPages = computed(() =>
  Math.max(1, Math.ceil(historyTotal.value / historyPageSize.value)),
);
const dashboardVisibleTrend = computed(() => {
  const trend = dashboard.trend || [];
  if (dashboardPeriod.value !== "day") return trend;

  const activeIndexes = trend
    .map((item, index) => Number(item.bookings || 0) > 0 || Number(item.revenueThb || 0) > 0 ? index : -1)
    .filter((index) => index >= 0);
  if (!activeIndexes.length) return trend.slice(16, 22);

  const first = Math.max(0, activeIndexes[0] - 1);
  const last = Math.min(trend.length, activeIndexes[activeIndexes.length - 1] + 2);
  return trend.slice(first, last);
});
const dashboardMaxRevenue = computed(() => Math.max(1, ...dashboardVisibleTrend.value.map((item) => Number(item.revenueThb || 0))));
const dashboardCourtTotal = computed(() => (dashboard.courts || []).reduce((sum, item) => sum + Number(item.slots || 0), 0));
const dashboardCustomerTotal = computed(() => Number(dashboard.summary.newCustomers || 0) + Number(dashboard.summary.returningCustomers || 0));
const dashboardReturnRate = computed(() => dashboardCustomerTotal.value ? Math.round(Number(dashboard.summary.returningCustomers || 0) / dashboardCustomerTotal.value * 100) : 0);
const dashboardNewRate = computed(() => dashboardCustomerTotal.value ? 100 - dashboardReturnRate.value : 0);
const dashboardRangeLabel = computed(() => {
  if (!dashboard.startAt || !dashboard.endAt) return "";
  const dateOptions = { day: "numeric", month: "short", year: "numeric", timeZone: "Asia/Bangkok" };
  const start = new Date(dashboard.startAt).toLocaleDateString("th-TH", dateOptions);
  const end = new Date(new Date(dashboard.endAt).getTime() - 1).toLocaleDateString("th-TH", dateOptions);
  return start === end ? start : `${start} – ${end}`;
});
const displayDate = computed(() =>
  new Intl.DateTimeFormat("th-TH", {
    weekday: "long",
    day: "numeric",
    month: "long",
    year: "numeric",
  }).format(new Date(`${state.date}T12:00:00+07:00`)),
);
const selectedEditorCourt = computed(() =>
  courts.value.find((court) => court.id === editor.value?.courtId),
);
const editorSlots = computed(() => editor.value?.slots || []);
const selectedEditorCourts = computed(() => {
  const selectedIds = new Set(editor.value?.selectedCourtIds || []);
  for (const slot of editorSlots.value) selectedIds.add(slot.courtId);
  if (!selectedIds.size && editor.value?.courtId) selectedIds.add(editor.value.courtId);
  return courts.value.filter((court) => selectedIds.has(court.id));
});
const editorItems = computed(() => {
  const interval = Number(savedScheduleSettings.intervalMinutes || 60);
  const result = [];
  for (const court of activeCourts.value) {
    const minutes = editorSlots.value
      .filter((slot) => slot.courtId === court.id)
      .map((slot) => slot.minute)
      .sort((a, b) => a - b);
    for (const minute of minutes) {
      result.push({
        courtId: court.id,
        courtName: court.name,
        startMinute: minute,
        endMinute: minute + interval,
        startAt: localDateTime(minute),
        endAt: localDateTime(minute + interval),
      });
    }
  }
  return result;
});
const repeatDayCount = computed(() => {
  const start = editor.value?.repeatStartDate || state.date;
  const end = editor.value?.repeatEndDate || start;
  const startTime = new Date(`${start}T12:00:00Z`).getTime();
  const endTime = new Date(`${end}T12:00:00Z`).getTime();
  if (!Number.isFinite(startTime) || !Number.isFinite(endTime) || endTime < startTime)
    return 0;
  return Math.floor((endTime - startTime) / 86400000) + 1;
});
const editorDailyTotal = computed(() =>
  editorSlots.value.reduce((sum, slot) => {
    const court = courts.value.find((item) => item.id === slot.courtId);
    return sum + bookingSlotPrice(court,savedScheduleSettings,state.date,slot.minute);
  }, 0),
);
const repeatedEditorItems = computed(() => {
  const result = [];
  const startDate = editor.value?.repeatStartDate || state.date;
  for (let day = 0; day < repeatDayCount.value; day += 1) {
    const targetDate = addDateDays(startDate, day);
    for (const item of editorItems.value) {
      result.push({
        courtId: item.courtId,
        startAt: repeatDateTime(item.startAt, targetDate),
        endAt: repeatDateTime(item.endAt, targetDate),
      });
    }
  }
  return result;
});
const editorTotal = computed(() => repeatedEditorItems.value.reduce((sum,item)=>sum+bookingDateTimePrice(courts.value.find(c=>c.id===item.courtId),savedScheduleSettings,item.startAt),0));
const publicLink = computed(() =>
  savedScheduleSettings.publicToken
    ? `${window.location.origin}/booking/${savedScheduleSettings.publicToken}`
    : "",
);
const slots = computed(() => {
  const [openHour, openMinute] = String(
    savedScheduleSettings.openTime || "16:00",
  )
    .split(":")
    .map(Number);
  const [closeHour, closeMinute] = String(
    savedScheduleSettings.closeTime || "22:00",
  )
    .split(":")
    .map(Number);
  const start = openHour * 60 + openMinute;
  let end = closeHour * 60 + closeMinute;
  if (end <= start && savedScheduleSettings.allowOvernight) end += 1440;
  const result = [];
  for (
    let minute = start;
    minute < end;
    minute += Number(savedScheduleSettings.intervalMinutes || 60)
  )
    result.push(minute);
  return result;
});

function goBack() {
  sessionStorage.setItem("livematch_admin_return_loading", "1");
  window.location.assign("/");
}

function changeDate(days) {
  const [year, month, day] = state.date.split("-").map(Number);
  const date = new Date(Date.UTC(year, month - 1, day));
  date.setUTCDate(date.getUTCDate() + days);
  state.date = date.toISOString().slice(0, 10);
  editor.value = null;
  review.value = null;
  if (scheduleScroll.value) scheduleScroll.value.scrollLeft = 0;
  loadOverview();
}

function goToday() {
  state.date = today;
  editor.value = null;
  review.value = null;
  if (scheduleScroll.value) scheduleScroll.value.scrollLeft = 0;
  loadOverview();
}

function selectCalendarDate(date) {
  if (!date || date === state.date) return;
  state.date = date;
  editor.value = null;
  review.value = null;
  if (scheduleScroll.value) scheduleScroll.value.scrollLeft = 0;
  loadOverview();
}

function changeCalendarMonth(delta) {
  const [year, month] = state.date.split("-").map(Number);
  selectCalendarDate(new Date(Date.UTC(year, month - 1 + delta, 1)).toISOString().slice(0,10));
}

function openNewBooking() {
  activeTab.value = "pending";
  const court = activeCourts.value[0];
  const minute = slots.value[0];
  if (court && minute !== undefined) openCell(court, minute);
}

function localDateTime(minute) {
  const date = new Date(`${state.date}T00:00:00+07:00`);
  date.setMinutes(minute);
  return new Intl.DateTimeFormat("sv-SE", {
    timeZone: "Asia/Bangkok",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  })
    .format(date)
    .replace(" ", "T");
}

function addDateDays(value, days) {
  const [year, month, day] = String(value).split("-").map(Number);
  const date = new Date(Date.UTC(year, month - 1, day));
  date.setUTCDate(date.getUTCDate() + days);
  return date.toISOString().slice(0, 10);
}

function repeatDateTime(value, targetDate) {
  const sourceDate = String(value).slice(0, 10);
  const sourceTime = String(value).slice(11, 16);
  const sourceDay = new Date(`${sourceDate}T12:00:00Z`).getTime();
  const scheduleDay = new Date(`${state.date}T12:00:00Z`).getTime();
  const offsetDays = Math.round((sourceDay - scheduleDay) / 86400000);
  return `${addDateDays(targetDate, offsetDays)}T${sourceTime}`;
}

function timeLabel(minute) {
  return `${String(Math.floor((minute % 1440) / 60)).padStart(2, "0")}:${String(minute % 60).padStart(2, "0")}`;
}

function cell(court, minute) {
  const start = new Date(`${localDateTime(minute)}:00+07:00`).getTime();
  const end =
    start + Number(savedScheduleSettings.intervalMinutes || 60) * 60000;
  const booking = state.bookings.find(
    (item) =>
      ["hold", "pending_review", "confirmed"].includes(item.status) &&
      item.courtId === court.id &&
      new Date(item.startAt).getTime() < end &&
      new Date(item.endAt).getTime() > start,
  );
  if (booking)
    return {
      kind: "booking",
      item: booking,
      label: `${bookingStatusLabel(booking.status)}\n${booking.bookerName || "Admin"}`,
    };
  const closure = state.closures.find(
    (item) =>
      item.courtId === court.id &&
      new Date(item.startAt).getTime() < end &&
      new Date(item.endAt).getTime() > start,
  );
  if (closure)
    return {
      kind: "closure",
      item: closure,
      label: closure.note ? `ปิดสนาม\n${closure.note}` : "ปิดสนาม",
    };
  return { kind: "free", label: `ว่าง ฿${bookingSlotPrice(court,savedScheduleSettings,state.date,minute)}` };
}

function isEditorSlot(court, minute) {
  return editorSlots.value.some(
    (slot) => slot.courtId === court.id && slot.minute === minute,
  );
}

function cellClass(info, court, minute) {
  if (info.kind === "free" && isEditorSlot(court, minute))
    return "booking-state--selected";
  if (info.kind === "closure") return "booking-state--closed";
  if (info.item?.status === "pending_review")
    return "booking-state--pending";
  if (info.item?.status === "hold") return "booking-state--hold";
  if (info.kind === "booking") return "booking-state--busy";
  return "booking-state--free";
}

function applyOverview(
  data,
  includeConfiguration = false,
  replaceSettingsDraft = false,
) {
  state.bookings = data.bookings || [];
  state.pendingReviews = data.pendingReviews || state.bookings.filter(
    (booking) => booking.status === "pending_review",
  );
  state.closures = data.closures || [];
  pendingIsServerPaginated.value = Boolean(data.pendingPagination);
  pendingTotal.value = Number(data.pendingPagination?.total ?? pendingBookings.value.length);
  pendingPage.value = Number(data.pendingPagination?.page || pendingPage.value);
  pendingPage.value = Math.min(pendingPage.value, pendingTotalPages.value);
  if (includeConfiguration || !settingsReady) {
    Object.assign(savedScheduleSettings, data.settings || {});
    if (replaceSettingsDraft || !settingsReady) {
      const draft = paymentSettingsDraft(data.settings);
      Object.assign(settings, draft);
      settingsBaseline.value = { ...draft };
    }
    courts.value = (data.courts || []).map((court) => ({ ...court }));
    settingsReady = true;
  }
}

async function loadOverview(
  silent = false,
  includeConfiguration = false,
  replaceSettingsDraft = false,
) {
  const request = ++overviewRequest;
  const requestedDate = state.date;
  const previousScroll = scheduleScroll.value?.scrollLeft || 0;
  if (!silent) state.loading = true;
  state.error = "";
  try {
    const params = new URLSearchParams({
      date: state.date,
      includeConfiguration: String(includeConfiguration || !settingsReady),
      configurationScope: replaceSettingsDraft ? "full" : "light",
      pendingPage: String(pendingPage.value),
      pendingPageSize: String(pendingPageSize),
    });
    const data = await props.apiRequest(
      `/api/admin/booking/overview?${params.toString()}`,
    );
    if (request !== overviewRequest) return;
    applyOverview(data, includeConfiguration, replaceSettingsDraft);
    requestAnimationFrame(() => {
      if (scheduleScroll.value && state.date === requestedDate)
        scheduleScroll.value.scrollLeft = previousScroll;
    });
    lastUpdated.value = new Date();
  } catch (error) {
    if (request === overviewRequest) state.error = error.message;
  } finally {
    if (!silent && request === overviewRequest) state.loading = false;
  }
}

async function loadHistory(page = historyPage.value) {
  historyPage.value = Math.max(1, Number(page) || 1);
  historyLoading.value = true;
  state.error = "";
  try {
    const params = new URLSearchParams({
      startDate: historyFilters.startDate,
      endDate: historyFilters.endDate,
      page: String(historyPage.value),
      pageSize: String(historyPageSize.value),
    });
    if (historyFilters.courtId) params.set("courtId", historyFilters.courtId);
    if (historyFilters.phone.trim())
      params.set("phone", historyFilters.phone.trim());
    const data = await props.apiRequest(
      `/api/admin/booking/history?${params.toString()}`,
    );
    historyItems.value = data.items || [];
    historyPage.value = data.page || historyPage.value;
    historyPageSize.value = data.pageSize || historyPageSize.value;
    historyTotal.value = data.total || 0;
  } catch (error) {
    state.error = error.message;
  } finally {
    historyLoading.value = false;
  }
}

async function loadBookingDashboard(period = dashboardPeriod.value) {
  dashboardPeriod.value = ["day", "week", "month", "custom"].includes(period) ? period : "day";
  if (dashboardPeriod.value === "custom" && (
    !dashboardCustomRange.startDate ||
    !dashboardCustomRange.endDate ||
    dashboardCustomRange.endDate < dashboardCustomRange.startDate
  )) {
    dashboardError.value = "กรุณาเลือกช่วงวันที่ให้ถูกต้อง";
    return;
  }
  dashboardLoading.value = true;
  dashboardError.value = "";
  try {
    const params = new URLSearchParams({ period: dashboardPeriod.value });
    if (dashboardPeriod.value === "custom") {
      params.set("startDate", dashboardCustomRange.startDate);
      params.set("endDate", dashboardCustomRange.endDate);
    }
    const data = await props.apiRequest(`/api/admin/booking/dashboard?${params.toString()}`);
    dashboard.period = data.period || dashboardPeriod.value;
    dashboard.startAt = data.startAt || "";
    dashboard.endAt = data.endAt || "";
    Object.assign(dashboard.summary, data.summary || {});
    dashboard.courts = data.courts || [];
    dashboard.trend = data.trend || [];
  } catch (error) {
    dashboardError.value = error.message || "โหลด Dashboard ไม่สำเร็จ";
  } finally {
    dashboardLoading.value = false;
  }
}

function changeTab(tab) {
  activeTab.value = tab;
  editor.value = null;
  review.value = null;
  historyDetail.value = null;
  if (tab === "pending") loadOverview(false, false);
  if (tab === "dashboard") loadBookingDashboard();
  if (tab === "history") loadHistory();
  if (tab === "blacklist") loadIncidents(1);
  if (tab === "settings") {
    const tasks = [loadSlipOKQuota()];
    if (!fullSettingsReady) {
      tasks.push(loadOverview(false, true, true).then(() => { fullSettingsReady = true; }));
    }
    Promise.all(tasks);
  }
}

function loadPendingPage(page) {
  pendingPage.value = Math.max(1, Number(page) || 1);
  return loadOverview(false, false);
}

function resetHistoryFilters() {
  Object.assign(historyFilters, {
    startDate: addDateDays(today, -30),
    endDate: addDateDays(today, 30),
    courtId: "",
    phone: "",
  });
  loadHistory(1);
}

async function downloadBookingExport() {
  state.error = "";
  exportStatus.value = "";
  if (
    !exportFilters.startDate ||
    !exportFilters.endDate ||
    exportFilters.endDate < exportFilters.startDate
  ) {
    state.error = "กรุณาเลือกช่วงวันที่ให้ถูกต้อง";
    return;
  }
  exportLoading.value = true;
  try {
    await exportBookingAdminExcel(props.apiRequest, exportFilters);
    exportStatus.value = "สร้างไฟล์ Excel สำเร็จ";
  } catch (error) {
    state.error = error.message;
  } finally {
    exportLoading.value = false;
  }
}

function bookingStatusLabel(status) {
  return (
    {
      hold: "กำลังจอง",
      pending_review: "รอตรวจสอบ",
      confirmed: "ยืนยันแล้ว",
      rejected: "ไม่อนุมัติ",
      cancelled: "ยกเลิก",
      expired: "หมดเวลา",
    }[status] || status
  );
}

function historyStatusClass(status) {
  if (status === "confirmed")
    return "bg-green-100 text-green-800 dark:bg-green-950/30 dark:text-green-200";
  if (status === "pending_review" || status === "hold")
    return "bg-amber-100 text-amber-800 dark:bg-amber-950/30 dark:text-amber-200";
  return "bg-stone-200 text-stone-700 dark:bg-stone-800 dark:text-stone-300";
}

async function openQrModal() {
  if (!publicLink.value) return;
  qrStatus.value = "";
  qrDataUrl.value = await QRCode.toDataURL(publicLink.value, {
    width: 320,
    margin: 2,
    color: { dark: "#191b18", light: "#ffffff" },
  });
  qrModal.value = true;
}

async function copyLink() {
  if (!publicLink.value) return;
  try {
    await navigator.clipboard.writeText(publicLink.value);
    qrStatus.value = "คัดลอกลิงก์แล้ว";
  } catch {
    qrStatus.value = "คัดลอกอัตโนมัติไม่ได้ กรุณาคัดลอกจากช่องลิงก์";
  }
}

async function openCell(court, minute) {
  const info = cell(court, minute);
  if (info.kind === "booking") {
    review.value = {
      ...info.item,
      action: info.item.status === "pending_review" ? "approve" : "cancel",
      note: "",
    };
    return;
  }
  if (info.kind === "closure") {
    editor.value = { ...info.item, kind: "reopen" };
    return;
  }
  if (editor.value && editor.value.kind !== "reopen" && Array.isArray(editor.value.slots)) {
    const index = editor.value.slots.findIndex(
      (slot) => slot.courtId === court.id && slot.minute === minute,
    );
    if (index >= 0) editor.value.slots.splice(index, 1);
    else editor.value.slots.push({ courtId: court.id, minute });
    editor.value.selectedCourtIds = [
      ...new Set(editor.value.slots.map((slot) => slot.courtId)),
    ];
    if (!editor.value.slots.length) editor.value = null;
    return;
  }
  editor.value = {
    courtId: court.id,
    startAt: localDateTime(minute),
    endAt: localDateTime(
      minute + Number(savedScheduleSettings.intervalMinutes || 60),
    ),
    kind: "booking",
    memberId: "",
    memberQuery: "จองโดย Admin",
    memberComboOpen: false,
    memberOptions: [],
    slots: [{ courtId: court.id, minute }],
    selectedCourtIds: [court.id],
    repeatStartDate: state.date,
    repeatEndDate: state.date,
  };
}

function openHistoryDetail(booking) {
  historyDetail.value = booking;
  bookingRefund.value = null;
}

function openBookingRefund() {
  bookingRefund.value = { amount: '', refundedAt: localDateTimeInput(new Date()), note: '', requestId: crypto.randomUUID() };
}

async function submitBookingRefund() {
  if (refundBusy.value || !bookingRefund.value || !historyDetail.value) return;
  const form = bookingRefund.value;
  refundBusy.value = true;
  try {
    await props.apiRequest(`/api/admin/booking/bookings/${historyDetail.value.id}/refund`, {
      method: 'POST', body: JSON.stringify({ requestId: form.requestId, amountSatang: Math.round(Number(form.amount) * 100), refundedAt: form.refundedAt, note: form.note })
    });
    bookingRefund.value = null;
    showAdminToast('บันทึกการคืนเงินจริงแล้ว');
  } catch (error) { showAdminToast(error.message || 'บันทึกการคืนเงินไม่สำเร็จ', 'error'); }
  finally { refundBusy.value = false; }
}

function localDateTimeInput(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  const parts = new Intl.DateTimeFormat("en-CA", {
    timeZone: "Asia/Bangkok", year: "numeric", month: "2-digit", day: "2-digit",
    hour: "2-digit", minute: "2-digit", hourCycle: "h23",
  }).formatToParts(date).reduce((result, part) => ({ ...result, [part.type]: part.value }), {});
  return `${parts.year}-${parts.month}-${parts.day}T${parts.hour}:${parts.minute}`;
}

function openReschedule(booking) {
  reschedule.value = {
    id: booking.id,
    bookerName: booking.bookerName || "Admin",
    oldCourtName: booking.courtName,
    oldStartAt: booking.startAt,
    oldEndAt: booking.endAt,
    courtId: booking.courtId,
    startAt: localDateTimeInput(booking.startAt),
  };
  review.value = null;
}

async function submitReschedule() {
  if (!reschedule.value || actionBusy.reschedule) return;
  actionBusy.reschedule = true;
  try {
    await props.apiRequest(`/api/admin/booking/bookings/${reschedule.value.id}/reschedule`, {
      method: "PATCH",
      body: JSON.stringify({ courtId: reschedule.value.courtId, startAt: reschedule.value.startAt }),
    });
    reschedule.value = null;
    await loadOverview();
    if (activeTab.value === "history") await loadHistory(historyPage.value);
    showAdminToast("ย้ายเวลาและสนามเรียบร้อยแล้ว");
  } catch (error) {
    state.error = error.message;
    showAdminToast(error.message || "ย้ายการจองไม่สำเร็จ", "error");
  } finally {
    actionBusy.reschedule = false;
  }
}

async function searchMember() {
  const currentEditor = editor.value;
  const query = String(currentEditor?.memberQuery || "").trim();
  const request = ++memberSearchRequest;
  if (!currentEditor || query === "" || query === "จองโดย Admin") {
    if (currentEditor) currentEditor.memberOptions = [];
    return;
  }
  currentEditor.memberId = "";
  currentEditor.memberComboOpen = true;
  try {
    const data = await props.apiRequest(
      `/api/admin/members/search?q=${encodeURIComponent(query)}`,
    );
    if (request === memberSearchRequest && editor.value === currentEditor)
      currentEditor.memberOptions = data.items || [];
  } catch (error) {
    if (request === memberSearchRequest) state.error = error.message;
  }
}

function selectBookingMember(member = null) {
  if (!editor.value) return;
  editor.value.memberId = member?.id || "";
  editor.value.memberQuery = member
    ? `${member.phone} · ${member.name}`
    : "จองโดย Admin";
  editor.value.memberComboOpen = false;
}

async function createEntry() {
  if (actionBusy.entry) return;
  actionBusy.entry = true;
  try {
    if (!repeatDayCount.value)
      throw new Error("วันสิ้นสุดต้องไม่น้อยกว่าวันเริ่มทำซ้ำ");
    if (repeatedEditorItems.value.length > 1000)
      throw new Error("รายการที่ทำซ้ำมากเกินไป กรุณาลดจำนวนวันหรือช่องเวลา");
    const payload = { ...editor.value, items: repeatedEditorItems.value };
    delete payload.slots;
    delete payload.selectedCourtIds;
    delete payload.repeatStartDate;
    delete payload.repeatEndDate;
    delete payload.memberQuery;
    delete payload.memberComboOpen;
    delete payload.memberOptions;
    if (editor.value.kind === "closure") {
      await props.apiRequest("/api/admin/booking/closures", {
        method: "POST",
        body: JSON.stringify(payload),
      });
    } else {
      await props.apiRequest("/api/admin/booking/bookings", {
        method: "POST",
        body: JSON.stringify(payload),
      });
    }
    historyFilters.startDate = editor.value.repeatStartDate || state.date;
    historyFilters.endDate = editor.value.repeatEndDate || state.date;
    editor.value = null;
    await loadOverview();
    showAdminToast(payload.kind === "closure" ? "บันทึกการปิดสนามแล้ว" : "บันทึกการจองแล้ว");
  } catch (error) {
    state.error = error.message;
    showAdminToast(error.message || "บันทึกรายการไม่สำเร็จ", "error");
  } finally {
    actionBusy.entry = false;
  }
}

async function reopenClosure() {
  if (actionBusy.reopen) return;
  actionBusy.reopen = true;
  try {
    await props.apiRequest(`/api/admin/booking/closures/${editor.value.id}`, {
      method: "DELETE",
    });
    editor.value = null;
    await loadOverview();
    showAdminToast("เปิดช่วงเวลาสนามแล้ว");
  } catch (error) {
    state.error = error.message;
    showAdminToast(error.message || "เปิดช่วงเวลาไม่สำเร็จ", "error");
  } finally {
    actionBusy.reopen = false;
  }
}

async function submitReview() {
  if (actionBusy.review) return;
  actionBusy.review = true;
  const action = review.value?.action;
  try {
    await props.apiRequest(
      `/api/admin/booking/bookings/${review.value.id}/review`,
      {
        method: "POST",
        body: JSON.stringify({
          action: review.value.action,
          note: review.value.note || "",
        }),
      },
    );
    review.value = null;
    await loadOverview();
    showAdminToast(action === "approve" ? "อนุมัติการจองแล้ว" : action === "cancel" ? "ยกเลิกการจองแล้ว" : "ปฏิเสธการจองแล้ว");
  } catch (error) {
    state.error = error.message;
    showAdminToast(error.message || "บันทึกผลตรวจสอบไม่สำเร็จ", "error");
  } finally {
    actionBusy.review = false;
  }
}

async function saveSettings() {
  if (actionBusy.settings || settingsUploadBusy.size) return;
  actionBusy.settings = true;
  settingsStatus.value = "";
  settingsFormError.value = "";
  try {
    const payload = { ...settings };
    if (changedSettingsKeys.value.some(key => key.startsWith("telegram"))) {
      payload.telegramUpdate = {
        source: settings.telegramSource,
        revision: settings.telegramLink?.revision || 0,
        enabled: settings.telegramEnabled,
        bookingEvents: Object.fromEntries(telegramOptions.map(({ key }) => [key, settings["telegram_" + key]])),
        botToken: settings.telegramSource === "pos" ? "" : settings.telegramBotToken,
        chatId: settings.telegramChatId || "",
      };
    }
    for (const { key } of telegramOptions) delete payload["telegram_" + key];
    delete payload.telegramLink;
    delete payload.telegramBotToken;
    delete payload.telegramChatId;
    // Automatic incidents are account-scoped. IP blocking remains an explicit
    // action from an individual Blacklist incident only.
    payload.blockIPEnabled = false;
    if (payload.paymentQrMode !== "uploaded" && payload.promptPayId)
      Object.assign(payload, currentPaymentTarget());
    if (payload.logoData === settingsBaseline.value.logoData)
      delete payload.logoData;
    if (payload.popupImage === settingsBaseline.value.popupImage)
      delete payload.popupImage;
    if (payload.paymentQrImage === settingsBaseline.value.paymentQrImage)
      delete payload.paymentQrImage;
    await props.apiRequest("/api/admin/booking/settings", {
      method: "PUT",
      body: JSON.stringify(payload),
    });
    settingsStatus.value = "บันทึกการตั้งค่าแล้ว";
    await loadOverview(false, true, true);
    await loadSlipOKQuota();
    showAdminToast("บันทึกการตั้งค่าแล้ว");
  } catch (error) {
    settingsFormError.value = error.message || "บันทึกการตั้งค่าไม่สำเร็จ";
    showAdminToast(error.message || "บันทึกการตั้งค่าไม่สำเร็จ", "error");
  } finally {
    actionBusy.settings = false;
  }
}

async function refreshAfterPricingSave() {
  const unsaved = Object.fromEntries(changedSettingsKeys.value.map(key => [key, settings[key]]));
  await loadOverview(false, true, true);
  Object.assign(settings, unsaved);
  showAdminToast("บันทึกราคาแล้ว");
}

async function loadSlipOKQuota() {
  if (slipQuotaLoading.value) return;
  slipQuotaLoading.value = true;
  try { Object.assign(slipOKQuota, { error: "" }, await props.apiRequest('/api/admin/booking/slipok-quota')); }
  catch (error) { slipOKQuota.error = error.message || 'ตรวจสอบโควตาไม่สำเร็จ'; }
  finally { slipQuotaLoading.value = false; }
}

const bookingBotReady = computed(() => settings.telegramSource === "pos"
  ? settings.telegramLink?.posConfigured : settings.telegramConfigured);

async function checkTelegramConnection() {
  telegramCheckLoading.value = true;
  telegramCheckError.value = "";
  telegramCheckResult.value = null;
  try {
    telegramCheckResult.value = await props.apiRequest('/api/admin/booking/telegram-check', {
      method: 'POST',
      body: JSON.stringify({ botToken: settings.telegramBotToken || '' }),
    });
  } catch (error) {
    telegramCheckError.value = error.message || 'ตรวจสอบ Telegram ไม่สำเร็จ';
  } finally {
    telegramCheckLoading.value = false;
  }
}

async function loadIncidents(page = incidents.page) {
  incidents.loading = true;
  try {
    const params = new URLSearchParams({ page, pageSize: incidents.pageSize, search: incidents.search, type: incidents.type });
		Object.assign(incidents, await props.apiRequest(`/api/admin/booking/blacklist?${params}`));
		for (const item of incidents.items || []) {
			item.blockAccount ??= true;
			item.blockIp ??= false;
			item.durationMinutes ??= Number(incidents.policy?.blockDurationMinutes || 10);
			for (const block of item.blocks || []) block.editUntil = toDateTimeLocal(block.blockedUntil);
		}
  } catch (error) { state.error = error.message; }
  finally { incidents.loading = false; }
}

function toDateTimeLocal(value) {
	const date = new Date(value);
	if (Number.isNaN(date.getTime())) return "";
	const offset = date.getTimezoneOffset() * 60000;
	return new Date(date.getTime() - offset).toISOString().slice(0, 16);
}

async function createIncidentBlock(item) {
	if (blockBusy.has(`incident-${item.id}`)) return;
	blockBusy.add(`incident-${item.id}`);
	try {
		await props.apiRequest(`/api/admin/booking/blacklist/${item.id}/block`, { method: "POST", body: JSON.stringify({ blockAccount: item.blockAccount, blockIp: item.blockIp, durationMinutes: Number(item.durationMinutes || 10) }) });
		await loadIncidents(incidents.page);
		showAdminToast("เพิ่มการบล็อกแล้ว");
	} catch (error) { showAdminToast(error.message || "เพิ่มการบล็อกไม่สำเร็จ", "error"); }
	finally { blockBusy.delete(`incident-${item.id}`); }
}

async function updateBlock(block) {
	if (blockBusy.has(block.id)) return;
	blockBusy.add(block.id);
	try {
		await props.apiRequest(`/api/admin/booking/blocks/${block.id}`, { method: "PATCH", body: JSON.stringify({ expiresAt: new Date(block.editUntil).toISOString() }) });
		await loadIncidents(incidents.page);
		showAdminToast("ปรับเวลาบล็อกแล้ว");
	} catch (error) { showAdminToast(error.message || "ปรับเวลาบล็อกไม่สำเร็จ", "error"); }
	finally { blockBusy.delete(block.id); }
}

async function revokeBlock(block) {
	if (blockBusy.has(block.id)) return;
	blockBusy.add(block.id);
	try {
		await props.apiRequest(`/api/admin/booking/blocks/${block.id}`, { method: "DELETE" });
		await loadIncidents(incidents.page);
		showAdminToast("ปลดบล็อกแล้ว");
	} catch (error) { showAdminToast(error.message || "ปลดบล็อกไม่สำเร็จ", "error"); }
	finally { blockBusy.delete(block.id); }
}

async function addCourt() {
  if (actionBusy.addCourt) return false;
  actionBusy.addCourt = true;
  try {
    await props.apiRequest("/api/admin/booking/courts", {
      method: "POST",
      body: JSON.stringify(newCourt),
    });
    newCourt.name = "";
    await loadOverview(false, true);
    showAdminToast("เพิ่มสนามแล้ว");
    return true;
  } catch (error) {
    state.error = error.message;
    showAdminToast(error.message || "เพิ่มสนามไม่สำเร็จ", "error");
    return false;
  } finally {
    actionBusy.addCourt = false;
  }
}

async function updateCourt(court) {
  if (courtBusy.has(court.id)) return false;
  setCourtBusy(court.id, true);
  try {
    await props.apiRequest(`/api/admin/booking/courts/${court.id}`, {
      method: "PATCH",
      body: JSON.stringify({
        name: court.name,
        pricePerInterval: savedScheduleSettings.useSamePrice && sharedCourtPrice.value !== null ? sharedCourtPrice.value : court.pricePerInterval,
        active: court.active,
      }),
    });
    await loadOverview(false, true);
    showAdminToast(`บันทึก ${court.name} แล้ว`);
    return true;
  } catch (error) {
    state.error = error.message;
    await loadOverview(false, true);
    showAdminToast(error.message || "บันทึกสนามไม่สำเร็จ", "error");
    return false;
  } finally {
    setCourtBusy(court.id, false);
  }
}

async function deleteCourt(court) {
  if (courtBusy.has(court.id)) return false;
  setCourtBusy(court.id, true);
  try {
    const result = await props.apiRequest(`/api/admin/booking/courts/${court.id}`, {
      method: "DELETE",
    });
    settingsStatus.value = result.hardDeleted
      ? `ลบ ${court.name} แล้ว`
      : `สนาม ${court.name} มีประวัติใช้งาน จึงปิดใช้งานแทน`;
    await loadOverview(false, true);
    showAdminToast(settingsStatus.value);
    return true;
  } catch (error) {
    state.error = error.message;
    showAdminToast(error.message || "ลบสนามไม่สำเร็จ", "error");
    return false;
  } finally {
    setCourtBusy(court.id, false);
  }
}

function openCourtEditor(court = null) {
  courtEditor.value = court
    ? { id: court.id, name: court.name, pricePerInterval: court.pricePerInterval, active: court.active }
    : { id: "", name: "", pricePerInterval: sharedCourtPrice.value ?? newCourt.pricePerInterval, active: true };
}

async function saveCourtEditor() {
  const draft = courtEditor.value;
  if (!draft || courtEditorBusy.value) return;
  const price = courtEditorUsesSharedPrice.value ? sharedCourtPrice.value : Number(draft.pricePerInterval);
  if (!draft.name.trim() || draft.pricePerInterval === "" || !Number.isInteger(price) || price < 0 || price > 1000000) {
    showAdminToast("กรุณาระบุชื่อสนามและราคาจำนวนเต็ม 0–1,000,000 บาท", "error");
    return;
  }
  let saved;
  if (draft.id) saved = await updateCourt({ ...draft, pricePerInterval: price });
  else {
    Object.assign(newCourt, { name: draft.name.trim(), pricePerInterval: price });
    saved = await addCourt();
  }
  if (saved) courtEditor.value = null;
}

async function confirmCourtDelete() {
  if (courtDeleteTarget.value && await deleteCourt(courtDeleteTarget.value)) courtDeleteTarget.value = null;
}

async function fileData(event, key, maxSize) {
  const file = event.target.files?.[0];
  event.target.value = "";
  if (!file || settingsUploadBusy.has(key)) return;
  if (!["image/png", "image/jpeg", "image/webp"].includes(file.type) || file.size > maxSize) {
    settingsFormError.value = "รองรับ PNG, JPEG และ WebP ขนาดไม่เกิน 2 MB";
    return;
  }
  settingsUploadBusy.add(key);
  settingsFormError.value = "";
  const body = new FormData();
  body.append("file", file);
  try {
    const uploaded = await props.apiRequest("/api/media/stage?kind=booking_branding", { method: "POST", body });
    settings[key] = uploaded.url;
  } catch (error) {
    settingsFormError.value = error.message || "บันทึกรูปไม่สำเร็จ";
  } finally {
    settingsUploadBusy.delete(key);
  }
}

const refreshOnFocus = () => {
  if (activeTab.value === "pending" && document.visibilityState === "visible") loadOverview(true, false);
};
onMounted(async () => {
  await loadOverview(false, true, false);
  timer = window.setInterval(() => {
    if (activeTab.value === "pending" && document.visibilityState === "visible") loadOverview(true, false);
  }, AUTO_REFRESH_MS);
  window.addEventListener("focus", refreshOnFocus);
});
onUnmounted(() => {
  window.clearInterval(timer);
  window.clearTimeout(adminToastTimer);
  memberSearchRequest += 1;
  window.removeEventListener("focus", refreshOnFocus);
});
</script>

<template>
  <AdminWorkspace :auth="auth" title="ระบบจองสนาม" navigation-label="เมนูระบบจองสนาม" :current-view="activeTab" :theme="theme" @back="goBack" @toggle-theme="emit('toggle-theme')">
    <template #navigation>
      <button v-for="tab in tabs" :key="tab.id" class="workspace-nav" :class="{'workspace-nav-active':activeTab===tab.id}" @click="changeTab(tab.id)">
        <component :is="tab.icon" :size="17" /><span>{{ tab.label }}</span><span v-if="tab.count" class="booking-nav-count">{{ tab.count }}</span>
      </button>
    </template>
    <div class="booking-renew">
    <div v-if="adminToast.message" class="fixed right-4 top-4 z-[100] flex max-w-sm items-center gap-3 rounded-xl px-4 py-3 font-bold text-white shadow-2xl" :class="adminToast.tone === 'error' ? 'bg-red-600' : 'bg-court-600'" role="status">
      <CheckCircle2 v-if="adminToast.tone !== 'error'" class="h-5 w-5 shrink-0" /><XCircle v-else class="h-5 w-5 shrink-0" />{{ adminToast.message }}
    </div>
    <header class="booking-page-heading workspace-page-heading">
      <div><h1 class="workspace-page-title">ระบบจองสนาม</h1><p>{{ activeTab === 'pending' ? displayDate : tabs.find(tab => tab.id === activeTab)?.label }}</p></div>
      <div class="booking-command-actions flex items-center justify-end gap-2">
        <span
          v-if="lastUpdated"
          class="hidden items-center gap-1.5 text-xs font-bold text-stone-500 xl:inline-flex"
        >
          <span class="h-2 w-2 rounded-full bg-court-500"></span>
          อัปเดต
          {{
            lastUpdated.toLocaleTimeString("th-TH", {
              hour: "2-digit",
              minute: "2-digit",
            })
          }}
        </span>
        <button
          class="booking-secondary-button"
          :disabled="state.loading"
          @click="loadOverview()"
        >
          <RefreshCw class="h-4 w-4" :class="state.loading && 'animate-spin'" />
          <span class="hidden sm:inline">รีเฟรชตาราง</span>
        </button>
        <button class="booking-secondary-button" @click="openQrModal">
          <QrCode class="h-4 w-4" /><span class="hidden sm:inline"
            >QR/ลิงก์</span
          >
        </button>
        <button class="booking-primary-button" @click="openNewBooking">
          <Plus class="h-4 w-4" />สร้างการจอง
        </button>
      </div>
    </header>
    <p
      v-if="state.error"
      class="rounded-xl bg-red-50 p-3 font-bold text-red-700 dark:bg-red-950/30 dark:text-red-200"
    >
      {{ state.error }}
    </p>

    <div v-if="activeTab === 'pending'" class="booking-daily-summary">
      <div class="workspace-panel workspace-stat workspace-stat-primary"><div class="workspace-stat-top"><span class="workspace-stat-label">สนามเปิดใช้งาน</span><span class="workspace-stat-icon"><CalendarDays :size="17" /></span></div><div><strong class="workspace-stat-value">{{ activeCourts.length }}</strong><small class="workspace-stat-note">สนาม</small></div></div>
      <div class="workspace-panel workspace-stat"><div class="workspace-stat-top"><span class="workspace-stat-label">ช่องเวลาว่าง</span><span class="workspace-stat-icon"><Clock3 :size="17" /></span></div><div><strong class="workspace-stat-value">{{ dailySlots.free }}</strong><small class="workspace-stat-note">จาก {{ dailySlots.total }} ช่องเวลา</small></div></div>
      <div class="workspace-panel workspace-stat"><div class="workspace-stat-top"><span class="workspace-stat-label">ช่องที่จองสำเร็จ</span><span class="workspace-stat-icon"><CheckCircle2 :size="17" /></span></div><div><strong class="workspace-stat-value">{{ dailySlots.busy }}</strong><small class="workspace-stat-note">ช่องเวลาของวันที่เลือก</small></div></div>
      <div class="workspace-panel workspace-stat"><div class="workspace-stat-top"><span class="workspace-stat-label">รอตรวจสอบทั้งหมด</span><span class="workspace-stat-icon"><ClipboardList :size="17" /></span></div><div><strong class="workspace-stat-value">{{ pendingTotal }}</strong><small class="workspace-stat-note">ชุดการจอง</small></div></div>
    </div>
    <div
      v-show="activeTab === 'pending'" class="booking-workspace booking-renew-schedule"
      :class="editor && 'booking-workspace--inspecting'"
    >
      <section
        class="workspace-panel min-w-0 overflow-hidden"
      >
        <div
          class="flex flex-wrap items-center justify-between gap-3 border-b px-4 py-3"
        >
          <div>
            <p
              class="text-xs font-black uppercase tracking-[0.14em] text-court-700"
            >
              ตารางประจำวัน
            </p>
            <h2 class="text-lg font-black">ตารางการจองสนาม</h2>
          </div>
          <p class="text-sm font-bold text-stone-500">
            {{ savedScheduleSettings.openTime || "16:00" }}–{{
              savedScheduleSettings.closeTime || "22:00"
            }}
            · ช่องละ {{ savedScheduleSettings.intervalMinutes || 60 }} นาที
          </p>
        </div>
        <div class="booking-schedule-date">
      <div class="booking-date-control">
        <button
          type="button"
          class="booking-date-arrow"
          aria-label="วันก่อนหน้า"
          @click="changeDate(-1)"
        >
          &lt;
        </button>
        <label class="booking-date-label">
          <CalendarDays class="h-5 w-5 text-court-700" />
          <span class="hidden font-black md:inline">{{ displayDate }}</span>
          <input
            v-model="state.date"
            type="date"
            class="booking-date-input"
            aria-label="วันที่แสดงตาราง"
            @change="loadOverview()"
          />
        </label>
        <button
          type="button"
          class="booking-date-arrow"
          aria-label="วันถัดไป"
          @click="changeDate(1)"
        >
          &gt;
        </button>
        <button type="button" class="booking-today-button" @click="goToday">
          วันนี้
        </button>
      </div>

        </div>
        <div ref="scheduleScroll" class="booking-schedule-scroll max-w-full overflow-x-auto overscroll-x-contain">
          <table class="booking-schedule-table w-full border-collapse">
            <thead>
              <tr class="booking-table-head">
                <th class="sticky left-0 z-10 min-w-28 p-3">เวลา / สนาม</th>
                <th
                  v-for="court in activeCourts"
                  :key="court.id"
                  class="min-w-32 p-3"
                >
                  {{ court.name }}
                </th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="minute in slots"
                :key="minute"
                class="border-b dark:border-stone-700"
              >
                <th class="booking-time-cell">{{ timeLabel(minute) }} น.</th>
                <td v-for="court in activeCourts" :key="court.id" class="p-1.5">
                  <button
                    class="booking-slot"
                    :class="cellClass(cell(court, minute), court, minute)"
                    :title="cell(court, minute).item?.note || ''"
                    @click="openCell(court, minute)"
                  >
                    {{ cell(court, minute).label }}
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <p v-if="!activeCourts.length && !state.loading" class="workspace-empty"><CalendarDays :size="24" />ยังไม่มีสนามที่เปิดใช้งาน</p>
        <div
          class="flex flex-wrap items-center gap-x-5 gap-y-2 border-t px-4 py-3 text-xs font-bold text-stone-500"
        >
          <span class="inline-flex items-center gap-2"><i class="legend-dot legend-dot--free"></i>ว่าง</span>
          <span class="inline-flex items-center gap-2"><i class="legend-dot legend-dot--hold"></i>กำลังจอง</span>
          <span class="inline-flex items-center gap-2"><i class="legend-dot legend-dot--pending"></i>รอตรวจสอบ</span>
          <span class="inline-flex items-center gap-2"><i class="legend-dot legend-dot--busy"></i>จองแล้ว</span>
          <span class="inline-flex items-center gap-2"><i class="legend-dot legend-dot--closed"></i>ปิดสนาม</span>
          <span class="ml-auto hidden text-court-700 md:inline"
            >คลิกช่องเวลาเพื่อสร้างหรือจัดการรายการ</span
          >
        </div>
      </section>

      <aside v-if="!editor" class="booking-calendar-rail">
        <section class="workspace-panel workspace-rail-panel booking-calendar-panel">
          <div class="booking-calendar-heading"><h2 class="workspace-panel-title">{{ calendarMonthLabel }}</h2><div class="flex gap-1"><button class="booking-calendar-arrow" aria-label="เดือนก่อนหน้า" @click="changeCalendarMonth(-1)">‹</button><button class="booking-calendar-arrow" aria-label="เดือนถัดไป" @click="changeCalendarMonth(1)">›</button></div></div>
          <div class="booking-mini-calendar"><span v-for="weekday in calendarWeekdays" :key="weekday" class="booking-calendar-weekday">{{ weekday }}</span><template v-for="day in calendarDays" :key="day.key"><span v-if="!day.date"></span><button v-else type="button" :class="{'booking-calendar-selected':day.date===state.date,'booking-calendar-today':day.date===today}" :aria-label="`เลือกวันที่ ${day.date}`" :aria-pressed="day.date===state.date" @click="selectCalendarDate(day.date)">{{ day.day }}</button></template></div>
        </section>
        <section class="workspace-panel workspace-rail-panel booking-availability-panel">
          <h2 class="workspace-panel-title">ภาพรวมช่องเวลา</h2><p class="workspace-panel-caption">วันที่เลือกในตาราง</p>
          <div class="workspace-ring" :style="availabilityRing" role="img" :aria-label="`ช่องจองสำเร็จ ${dailySlots.busy} จาก ${dailySlots.total}`"><div class="workspace-ring-inner"><strong>{{ dailySlots.total ? Math.round(dailySlots.busy / dailySlots.total * 100) : 0 }}%</strong><small>จองแล้ว</small></div></div>
          <div class="workspace-legend"><span class="workspace-legend-label"><i></i>จองแล้ว</span><b>{{ dailySlots.busy }}</b></div><div class="workspace-legend"><span class="workspace-legend-label"><i class="booking-legend-free"></i>ว่าง</span><b>{{ dailySlots.free }}</b></div><div class="workspace-legend"><span class="workspace-legend-label"><i class="booking-legend-pending"></i>รอตรวจสอบ / กำลังจอง</span><b>{{ dailySlots.pending + dailySlots.hold }}</b></div><div class="workspace-legend"><span class="workspace-legend-label"><i class="booking-legend-closed"></i>ปิดสนาม</span><b>{{ dailySlots.closed }}</b></div>
        </section>
      </aside>
      <aside v-if="editor" class="booking-inspector" role="dialog" aria-modal="true" aria-labelledby="booking-inspector-title" @keydown.esc="closeEditor">
        <div class="flex items-start justify-between gap-3 border-b pb-4">
          <div>
            <p
              class="text-xs font-black uppercase tracking-[0.14em] text-court-700"
            >
              จัดการรายการ
            </p>
            <h2 id="booking-inspector-title" class="mt-1 text-xl font-black">
              {{
                review
                  ? "รายละเอียดการจอง"
                  : editor?.kind === "reopen"
                    ? "ช่วงเวลาปิดสนาม"
                    : "สร้างรายการ"
              }}
            </h2>
            <p
              v-if="editor?.courtId"
              class="mt-1 text-sm font-bold text-stone-500"
            >
              {{ editorSlots.length > 1 ? `เลือกแล้ว ${editorSlots.length} ช่องเวลา` : selectedEditorCourt?.name }}
            </p>
          </div>
          <button
            class="booking-icon-button"
            aria-label="ปิดรายละเอียด"
            @click="
              editor = null;
              review = null;
            "
          >
            <X class="h-4 w-4" />
          </button>
        </div>

        <form
          v-if="editor && editor.kind !== 'reopen'"
          class="mt-4 grid gap-4"
          @submit.prevent="createEntry"
        >
          <div class="booking-segmented">
            <button
              type="button"
              :class="editor.kind === 'booking' && 'is-active'"
              @click="editor.kind = 'booking'"
            >
              <UserRound class="h-4 w-4" />จองสนาม
            </button>
            <button
              type="button"
              :class="editor.kind === 'closure' && 'is-active'"
              @click="editor.kind = 'closure'"
            >
              <XCircle class="h-4 w-4" />ปิดช่วงเวลา
            </button>
          </div>
          <template v-if="editor.kind === 'booking'">
            <div class="booking-field">
              <label for="admin-booking-member">ผู้จอง</label>
              <div class="relative">
                <input
                  id="admin-booking-member"
                  v-model="editor.memberQuery"
                  role="combobox"
                  aria-label="ผู้จอง"
                  aria-autocomplete="list"
                  :aria-expanded="editor.memberComboOpen"
                  placeholder="ค้นหาสมาชิกด้วยชื่อหรือเบอร์โทร"
                  autocomplete="off"
                  @focus="editor.memberComboOpen = true; $event.target.select()"
                  @blur="editor.memberComboOpen = false"
                  @input="searchMember"
                />
                <div
                  v-if="editor.memberComboOpen"
                  role="listbox"
                  class="absolute left-0 right-0 top-full z-30 mt-1 max-h-64 overflow-y-auto rounded-xl border border-stone-200 bg-white p-1 shadow-lg dark:border-stone-700 dark:bg-stone-900"
                >
                  <button
                    type="button"
                    role="option"
                    :aria-selected="editor.memberId === ''"
                    class="flex w-full items-center justify-between rounded-lg px-3 py-2 text-left text-sm font-black hover:bg-paper-100 dark:hover:bg-stone-800"
                    @mousedown.prevent="selectBookingMember()"
                  >
                    <span>จองโดย Admin</span>
                    <CheckCircle2 v-if="editor.memberId === ''" class="h-4 w-4 text-court-600" />
                  </button>
                  <button
                    v-for="member in editor.memberOptions"
                    :key="member.id"
                    type="button"
                    role="option"
                    :aria-selected="editor.memberId === member.id"
                    class="flex w-full items-center justify-between gap-3 rounded-lg px-3 py-2 text-left text-sm hover:bg-paper-100 dark:hover:bg-stone-800"
                    @mousedown.prevent="selectBookingMember(member)"
                  >
                    <span><strong>{{ member.name }}</strong><small class="mt-0.5 block font-semibold text-stone-500">{{ member.phone }}</small></span>
                    <CheckCircle2 v-if="editor.memberId === member.id" class="h-4 w-4 shrink-0 text-court-600" />
                  </button>
                  <p v-if="editor.memberQuery !== 'จองโดย Admin' && !editor.memberOptions.length" class="px-3 py-2 text-sm font-semibold text-stone-500">
                    ไม่พบสมาชิกที่ค้นหา
                  </p>
                </div>
              </div>
            </div>
          </template>
          <div class="rounded-xl border border-court-200 bg-court-500/10 p-3 dark:border-court-900">
            <p class="text-sm font-black text-court-800 dark:text-court-200">เลือกแล้ว {{ editorSlots.length }} ช่องเวลา</p>
            <p class="mt-1 text-xs font-semibold text-stone-600 dark:text-stone-300">คลิกช่องว่างในตารางเพื่อเลือกเพิ่มหรือเอาออก</p>
            <div class="mt-2 grid gap-1 text-sm font-bold">
              <span v-for="item in editorItems" :key="`${item.courtId}-${item.startMinute}`">
                {{ item.courtName }} · {{ timeLabel(item.startMinute) }}–{{ timeLabel(item.endMinute) }} น.
              </span>
            </div>
          </div>
          <div class="grid min-w-0 gap-3 rounded-xl border border-stone-200 p-3 dark:border-stone-700">
            <label class="booking-field min-w-0"><span>วันเริ่มทำซ้ำ</span><input v-model="editor.repeatStartDate" class="min-w-0" type="date" /></label>
            <label class="booking-field min-w-0"><span>วันสุดท้าย</span><input v-model="editor.repeatEndDate" class="min-w-0" type="date" :min="editor.repeatStartDate" /></label>
            <p class="rounded-lg bg-paper-100 px-3 py-2 text-sm font-black text-stone-600 dark:bg-stone-800 dark:text-stone-300">ทำซ้ำ {{ repeatDayCount }} วัน · รวม {{ repeatedEditorItems.length }} รายการ</p>
          </div>
          <p class="rounded-xl bg-paper-100 p-3 text-sm font-semibold text-stone-600 dark:bg-stone-800 dark:text-stone-300">
            ระบบจะทำซ้ำเฉพาะสนามและช่องเวลาที่เลือกในทุกวัน ตั้งแต่วันเริ่มถึงวันสุดท้าย
          </p>
          <label v-if="editor.kind === 'closure'" class="booking-field"
            ><span>เหตุผล</span
            ><textarea
              v-model="editor.note"
              required
              rows="3"
              placeholder="เช่น ซ่อมพื้นสนาม"
            ></textarea>
          </label>
          <div v-if="editor.kind === 'booking'" class="booking-total">
            <span>สรุปค่าใช้จ่าย</span
            ><strong>฿{{ editorTotal.toLocaleString("th-TH") }}</strong
            ><small
              >{{ editorSlots.length }} ช่อง / วัน × {{ repeatDayCount }} วัน
              · {{ editorDailyTotal.toLocaleString("th-TH") }} บาท / วัน</small
            >
          </div>
          <button class="booking-primary-button h-12 w-full justify-center" :disabled="actionBusy.entry">
            <RefreshCw v-if="actionBusy.entry" class="h-4 w-4 animate-spin" />
            {{
              actionBusy.entry ? "กำลังบันทึก..." : editor.kind === "booking" ? "ยืนยันการจอง" : "ยืนยันปิดช่วงเวลา"
            }}
          </button>
        </form>

        <div v-else-if="editor?.kind === 'reopen'" class="mt-4 grid gap-4">
          <div class="rounded-xl bg-paper-100 p-4">
            <p class="text-sm font-bold text-stone-500">เหตุผล</p>
            <p class="mt-1 font-black">{{ editor.note || "ไม่ระบุเหตุผล" }}</p>
          </div>
          <button
            class="booking-primary-button h-12 w-full justify-center"
            :disabled="actionBusy.reopen"
            @click="reopenClosure"
          >
            <RefreshCw v-if="actionBusy.reopen" class="h-4 w-4 animate-spin" />{{ actionBusy.reopen ? "กำลังเปิดช่วงเวลา..." : "เปิดช่วงเวลานี้" }}
          </button>
        </div>

        <form
          v-else-if="review"
          class="mt-4 grid gap-4"
          @submit.prevent="submitReview"
        >
          <div class="rounded-xl bg-paper-100 p-4">
            <p class="text-lg font-black">
              {{ review.bookerName }} · {{ review.courtName }}
            </p>
            <p class="mt-1 text-sm font-bold text-stone-500">
              {{ new Date(review.startAt).toLocaleString("th-TH") }}
            </p>
            <p class="mt-3 text-2xl font-black text-court-700">
              ฿{{ review.totalPriceThb }}
            </p>
          </div>
          <img
			v-if="review.slipUrl || review.slipData"
			:src="review.slipUrl || review.slipData"
            alt="สลิปชำระเงิน"
            class="max-h-72 w-full rounded-xl bg-paper-100 object-contain"
          />
          <div
            v-if="review.status === 'pending_review'"
            class="booking-segmented"
          >
            <button
              type="button"
              :class="review.action === 'approve' && 'is-active'"
              @click="review.action = 'approve'"
            >
              อนุมัติ</button
            ><button
              type="button"
              :class="review.action === 'reject' && 'is-active'"
              @click="review.action = 'reject'"
            >
              ไม่อนุมัติ
            </button>
          </div>
          <label class="booking-field"
            ><span>เหตุผล / หมายเหตุ</span
            ><textarea
              v-model="review.note"
              rows="3"
              :required="review.action !== 'approve'"
            ></textarea>
          </label>
          <button class="booking-primary-button h-12 w-full justify-center" :disabled="actionBusy.review">
            <RefreshCw v-if="actionBusy.review" class="h-4 w-4 animate-spin" />{{ actionBusy.review ? "กำลังบันทึก..." : "ยืนยัน" }}{{ !actionBusy.review ? (
              review.action === "approve"
                ? "อนุมัติ"
                : review.action === "cancel"
                  ? "ยกเลิก"
                  : "ไม่อนุมัติ"
            ) : "" }}
          </button>
        </form>
      </aside>
    </div>



    <section
      v-if="activeTab === 'pending'"
      class="rounded-xl border bg-white p-4 dark:border-stone-700 dark:bg-stone-900"
    >
      <h2 class="flex items-center gap-2 text-lg font-black">
        <CheckCircle2 class="h-5 w-5" />รายการรอตรวจสอบ
      </h2>
      <div class="mt-3 grid gap-2">
        <article
          v-for="booking in pagedPendingBookings"
          :key="booking.id"
          class="booking-pending-row grid gap-3 sm:grid-cols-[1fr_auto] sm:items-center"
        >
          <div>
            <p class="font-black">
              {{ booking.bookerName }} · {{ booking.items.length > 1 ? `${booking.items.length} ช่วงเวลา` : booking.courtName }}
            </p>
            <p class="text-sm">
              {{ new Date(booking.startAt).toLocaleString("th-TH") }}
              <template v-if="booking.items.length > 1"> · {{ booking.courtCount }} สนาม</template>
              · ฿{{ Number(booking.totalPriceThb || 0).toLocaleString("th-TH") }}
            </p>
          </div>
          <div class="flex flex-wrap gap-2">
            <button
              class="inline-flex h-10 items-center gap-1.5 rounded-lg border border-stone-300 px-3 font-black dark:border-stone-600"
              @click="review = { ...booking, action: 'approve', note: '' }"
            >
              <Eye class="h-4 w-4" />ดูรายละเอียด
            </button>
          </div>
        </article>
        <p
          v-if="!pendingBookings.length"
          class="workspace-empty !py-5"
        >
          ไม่มีรายการรอตรวจสอบ
        </p>
      </div>
      <div v-if="pendingTotal > pendingPageSize" class="mt-4 flex items-center justify-between border-t pt-3 dark:border-stone-700">
        <button class="booking-secondary-button h-10" :disabled="pendingPage <= 1" @click="loadPendingPage(pendingPage-1)">ก่อนหน้า</button>
        <span class="text-sm font-black">หน้า {{ pendingPage }} / {{ pendingTotalPages }} · {{ pendingTotal }} รายการ</span>
        <button class="booking-secondary-button h-10" :disabled="pendingPage >= pendingTotalPages" @click="loadPendingPage(pendingPage+1)">ถัดไป</button>
      </div>
    </section>

    <section
      v-else-if="activeTab === 'dashboard'"
      class="booking-business-dashboard relative min-w-0"
      data-testid="booking-dashboard"
    >
      <header class="booking-dashboard-header workspace-panel flex flex-wrap items-end justify-between gap-3 p-4">
        <div>

          <h2 class="mt-1 text-2xl font-black sm:text-3xl">ภาพรวมการจอง</h2>
          <p class="mt-2 inline-flex items-center gap-2 text-sm font-bold text-stone-500"><CalendarDays class="h-4 w-4" />{{ dashboardRangeLabel || 'ข้อมูลการจองตามช่วงเวลาที่เลือก' }}</p>
        </div>
        <div class="booking-period-switch grid grid-cols-4 overflow-hidden">
          <button v-for="option in [{ id: 'day', label: 'Day' }, { id: 'week', label: 'Week' }, { id: 'month', label: 'Month' }, { id: 'custom', label: 'กำหนดเอง' }]" :key="option.id" type="button" class="h-11 border-r border-stone-300 px-3 text-sm font-black transition last:border-r-0 dark:border-stone-600" :class="dashboardPeriod === option.id ? 'bg-court-700 text-white' : 'bg-white text-stone-600 hover:bg-paper-100 dark:bg-stone-900 dark:text-stone-300 dark:hover:bg-stone-800'" :disabled="dashboardLoading" @click="loadBookingDashboard(option.id)">{{ option.label }}</button>
        </div>
      </header>

      <form v-if="dashboardPeriod === 'custom'" data-testid="booking-dashboard-custom-filter" class="mx-4 mb-5 grid gap-3 rounded-xl border border-stone-200 bg-paper-50 p-4 dark:border-stone-700 dark:bg-stone-950/40 sm:mx-6 sm:grid-cols-[1fr_1fr_auto] sm:items-end lg:mx-8" @submit.prevent="loadBookingDashboard('custom')">
        <label class="booking-field"><span>วันเริ่มต้น</span><input v-model="dashboardCustomRange.startDate" data-testid="dashboard-custom-start" type="date" :max="dashboardCustomRange.endDate" required /></label>
        <label class="booking-field"><span>วันสิ้นสุด</span><input v-model="dashboardCustomRange.endDate" data-testid="dashboard-custom-end" type="date" :min="dashboardCustomRange.startDate" required /></label>
        <button type="submit" class="booking-primary-button h-11" :disabled="dashboardLoading">แสดงผล</button>
      </form>

      <p v-if="dashboardError" class="mx-4 mb-4 rounded-xl bg-red-50 p-3 font-bold text-red-700 dark:bg-red-950/30 dark:text-red-200 sm:mx-6 lg:mx-8">{{ dashboardError }}</p>
      <div v-if="dashboardLoading" class="pointer-events-none absolute inset-x-0 top-0 z-20 flex h-1 overflow-hidden bg-court-100 dark:bg-court-950"><span class="h-full w-1/3 animate-pulse rounded-full bg-court-600"></span><span class="sr-only">กำลังโหลด Dashboard...</span></div>
      <div :class="dashboardLoading ? 'pointer-events-none opacity-60' : ''" class="transition-opacity">
        <div class="booking-dashboard-metrics">
          <div class="workspace-panel workspace-stat"><p class="flex items-center gap-2 text-xs font-black text-stone-500"><Coins class="h-4 w-4 text-court-700" />รายรับสุทธิ</p><p class="mt-2 text-2xl font-black text-court-800 dark:text-court-300">฿{{ Number(dashboard.summary.paidRevenueThb || 0).toLocaleString('th-TH') }}</p></div>
          <div class="workspace-panel workspace-stat"><p class="text-xs font-black text-stone-500">ยอดค้างชำระ</p><p class="mt-2 text-2xl font-black text-amber-600">฿{{ Number(dashboard.summary.outstandingRevenueThb || 0).toLocaleString('th-TH') }}</p></div>
          <div class="workspace-panel workspace-stat"><p class="text-xs font-black text-stone-500">การจองยืนยัน</p><p class="mt-2 text-2xl font-black">{{ Number(dashboard.summary.confirmedBookings || 0).toLocaleString('th-TH') }} <small class="text-xs text-stone-500">ชุด</small></p></div>
          <div class="workspace-panel workspace-stat"><p class="flex items-center gap-2 text-xs font-black text-stone-500"><Users class="h-4 w-4" />สมาชิกใหม่</p><p class="mt-2 text-2xl font-black">{{ Number(dashboard.summary.newCustomers || 0).toLocaleString('th-TH') }} <small class="text-xs text-stone-500">คน</small></p></div>
          <div class="workspace-panel workspace-stat"><p class="flex items-center gap-2 text-xs font-black text-stone-500"><RefreshCw class="h-4 w-4" />กลับมาจองซ้ำ</p><p class="mt-2 text-2xl font-black">{{ Number(dashboard.summary.returningCustomers || 0).toLocaleString('th-TH') }} <small class="text-xs text-stone-500">คน</small></p></div>
        </div>

        <section class="workspace-panel booking-dashboard-chart p-4">
          <div class="flex flex-wrap items-end justify-between gap-3"><div><h3 class="text-lg font-black">รายรับสุทธิและจำนวนการจอง</h3><p class="mt-1 text-xs font-semibold text-stone-500">แท่งสีเขียวคือรายรับที่ชำระแล้ว · ตัวเลขด้านบนคือจำนวนชุดจอง</p></div><span class="rounded-lg bg-court-50 px-3 py-2 text-xs font-black text-court-800 dark:bg-court-950/30 dark:text-court-300">สูงสุด ฿{{ Number(dashboardMaxRevenue || 0).toLocaleString('th-TH') }}</span></div>
          <div class="mt-6 overflow-x-auto overflow-y-hidden pb-7">
            <div class="relative flex h-64 min-w-[34rem] items-end gap-3 border-b border-stone-300 px-2 dark:border-stone-600">
              <div class="pointer-events-none absolute inset-x-0 top-1/4 border-t border-dashed border-stone-200 dark:border-stone-700"></div>
              <div class="pointer-events-none absolute inset-x-0 top-1/2 border-t border-dashed border-stone-200 dark:border-stone-700"></div>
              <div class="pointer-events-none absolute inset-x-0 top-3/4 border-t border-dashed border-stone-200 dark:border-stone-700"></div>
              <div v-for="item in dashboardVisibleTrend" :key="item.label" class="relative z-10 flex min-w-14 flex-1 flex-col items-center justify-end gap-1" :title="`${item.label}: ${item.bookings} ชุด · ฿${Number(item.revenueThb || 0).toLocaleString('th-TH')}`">
                <span class="rounded bg-amber-50 px-1.5 py-0.5 text-[10px] font-black text-amber-700 dark:bg-amber-950/30 dark:text-amber-300">{{ item.bookings || 0 }}</span>
                <div class="w-full max-w-11 rounded-t-sm bg-court-700 transition-all dark:bg-court-500" :style="{ height: `${Math.max(Number(item.revenueThb || 0) > 0 ? 10 : 2, Math.round(Number(item.revenueThb || 0) / dashboardMaxRevenue * 180))}px` }"></div>
                <span class="absolute top-full mt-2 whitespace-nowrap text-[10px] font-bold text-stone-500">{{ item.label }}</span>
              </div>
            </div>
          </div>
        </section>

        <div class="booking-dashboard-bottom">
          <section class="workspace-panel p-4">
            <div class="flex items-center justify-between gap-3"><div><h3 class="text-lg font-black">ลูกค้า</h3><p class="mt-1 text-xs font-semibold text-stone-500">สัดส่วนสมาชิกที่เข้ามาจองในช่วงนี้</p></div><Users class="h-7 w-7 text-court-700 dark:text-court-300" /></div>
            <div class="mt-6 grid grid-cols-2 divide-x divide-stone-200 dark:divide-stone-700">
              <div class="pr-5"><p class="text-xs font-black text-stone-500">สมาชิกใหม่</p><p class="mt-2 text-3xl font-black">{{ dashboard.summary.newCustomers || 0 }}</p><p class="mt-1 text-sm font-black text-court-700 dark:text-court-300">{{ dashboardNewRate }}%</p></div>
              <div class="pl-5"><p class="text-xs font-black text-stone-500">กลับมาจองซ้ำ</p><p class="mt-2 text-3xl font-black">{{ dashboard.summary.returningCustomers || 0 }}</p><p class="mt-1 text-sm font-black text-amber-600">{{ dashboardReturnRate }}%</p></div>
            </div>
            <div class="mt-5 flex h-3 overflow-hidden rounded-full bg-stone-100 dark:bg-stone-800"><div class="bg-court-700" :style="{ width: `${dashboardNewRate}%` }"></div><div class="bg-amber-500" :style="{ width: `${dashboardReturnRate}%` }"></div></div>
            <div class="mt-5 flex items-center justify-between border-t border-stone-200 pt-4 text-sm dark:border-stone-700"><span class="font-bold text-stone-500">จองซ้ำสูงสุดต่อคน</span><strong class="text-xl text-court-800 dark:text-court-300">{{ dashboard.summary.maxRepeatBookings || 0 }} ครั้ง</strong></div>
          </section>

          <section class="workspace-panel p-4">
            <div class="flex items-center justify-between gap-3"><div><h3 class="text-lg font-black">การกระจายสนาม</h3><p class="mt-1 text-xs font-semibold text-stone-500">จำนวนช่องเวลาที่ได้รับการยืนยันและชั่วโมงใช้งาน</p></div><span class="text-xs font-black text-stone-500">รวม {{ dashboardCourtTotal }} ช่อง</span></div>
            <div v-if="dashboard.courts.length" class="mt-4 grid gap-4">
              <div v-for="court in dashboard.courts" :key="court.courtId">
                <div class="grid grid-cols-[5.5rem_1fr_auto] items-center gap-3 text-sm"><span class="truncate font-black">{{ court.courtName }}</span><div class="h-2.5 overflow-hidden rounded-full bg-stone-100 dark:bg-stone-800"><div class="h-full rounded-full bg-court-700 dark:bg-court-500" :style="{ width: `${dashboardCourtTotal ? Math.max(3, Math.round(Number(court.slots || 0) / dashboardCourtTotal * 100)) : 0}%` }"></div></div><span class="min-w-24 text-right font-black">{{ dashboardCourtTotal ? Math.round(Number(court.slots || 0) / dashboardCourtTotal * 100) : 0 }}%</span></div>
                <p class="mt-1 pl-[6.25rem] text-xs font-semibold text-stone-500">{{ court.slots }} ช่อง · {{ Number(court.hours || 0).toLocaleString('th-TH', { maximumFractionDigits: 1 }) }} ชม. · ฿{{ Number(court.revenueThb || 0).toLocaleString('th-TH') }}</p>
              </div>
            </div>
            <p v-else class="py-10 text-center text-sm font-bold text-stone-500">ยังไม่มีการจองที่ยืนยันในช่วงนี้</p>
          </section>
        </div>
      </div>
    </section>

    <section
      v-else-if="activeTab === 'history'"
      class="overflow-hidden rounded-xl border bg-white dark:border-stone-700 dark:bg-stone-900"
    >
      <div class="border-b p-4 dark:border-stone-700">
        <h2 class="flex items-center gap-2 text-lg font-black">
          <History class="h-5 w-5" />ประวัติการจองสนาม
        </h2>
        <form
          class="mt-4 grid gap-3 sm:grid-cols-2 lg:grid-cols-[1fr_1fr_1fr_1fr_auto_auto] lg:items-end"
          @submit.prevent="loadHistory(1)"
        >
          <label class="booking-field">
            <span>วันเริ่มต้น</span>
            <input v-model="historyFilters.startDate" type="date" required />
          </label>
          <label class="booking-field">
            <span>วันสิ้นสุด</span>
            <input
              v-model="historyFilters.endDate"
              type="date"
              :min="historyFilters.startDate"
              required
            />
          </label>
          <label class="booking-field">
            <span>สนาม</span>
            <select v-model="historyFilters.courtId">
              <option value="">ทุกสนาม</option>
              <option v-for="court in courts" :key="court.id" :value="court.id">
                {{ court.name }}
              </option>
            </select>
          </label>
          <label class="booking-field">
            <span>เบอร์โทร</span>
            <input
              v-model="historyFilters.phone"
              inputmode="tel"
              placeholder="ค้นหาจากเบอร์โทร"
            />
          </label>
          <button
            type="submit"
            class="booking-primary-button h-11 justify-center"
            :disabled="historyLoading"
          >
            <RefreshCw class="h-4 w-4" :class="historyLoading && 'animate-spin'" />
            ค้นหา
          </button>
          <button
            type="button"
            class="booking-secondary-button h-11 justify-center"
            @click="resetHistoryFilters"
          >
            วันนี้
          </button>
        </form>
      </div>

      <div class="overflow-x-auto">
        <table class="w-full min-w-[900px] border-collapse text-sm">
          <thead>
            <tr class="booking-table-head text-left">
              <th class="p-3">วันที่จอง</th>
              <th class="p-3">จำนวน</th>
              <th class="p-3">ผู้จอง</th>
              <th class="p-3">เบอร์โทร</th>
              <th class="p-3">สถานะการจอง</th>
              <th class="p-3">เวลาที่ทำรายการ</th>
              <th class="p-3 text-right">ยอดรวม</th>
              <th class="p-3 text-center">รายการ</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="booking in historyItems"
              :key="booking.id"
              class="border-b dark:border-stone-700"
            >
              <td class="p-3 font-bold whitespace-nowrap">{{ new Date(booking.startAt).toLocaleDateString("th-TH") }}</td>
              <td class="p-3 align-top">
                <span class="inline-flex rounded-full bg-court-500/10 px-2.5 py-1 text-xs font-black text-court-700 dark:text-court-300">{{ booking.bookingCount || 1 }} ช่วงเวลา</span>
              </td>
              <td class="p-3">
                <span class="font-black">{{ booking.bookerName || "Admin" }}</span>
                <span class="block text-xs text-stone-500">
                  {{ booking.bookedBy === "admin" ? "สร้างโดย Admin" : "สมาชิก" }}
                </span>
              </td>
              <td class="p-3 font-bold">{{ booking.phone || "-" }}</td>
              <td class="p-3">
                <span
                  class="inline-flex rounded-full px-2.5 py-1 text-xs font-black"
                  :class="historyStatusClass(booking.status)"
                >{{ bookingStatusLabel(booking.status) }}</span>
              </td>
              <td class="p-3 font-bold whitespace-nowrap">{{ booking.createdAt || "-" }}</td>
              <td class="p-3 text-right text-base font-black">
                ฿{{ Number(booking.totalPriceThb || 0).toLocaleString("th-TH") }}
              </td>
              <td class="p-3 text-center">
                <button type="button" class="booking-secondary-button h-9 whitespace-nowrap px-3" @click="openHistoryDetail(booking)">
                  <ClipboardList class="h-4 w-4" />ดูรายการ
                </button>
              </td>
            </tr>
          </tbody>
        </table>
        <p
          v-if="!historyLoading && !historyItems.length"
          class="p-10 text-center font-bold text-stone-500"
        >
          ไม่พบประวัติการจองตามตัวกรอง
        </p>
      </div>
      <div class="flex flex-wrap items-center justify-between gap-3 border-t px-4 py-3 text-sm font-bold text-stone-500 dark:border-stone-700">
        <span>แสดง {{ historyItems.length }} จาก {{ historyTotal }} รายการ</span>
        <div class="flex items-center gap-2">
          <button class="booking-secondary-button h-10" :disabled="historyPage <= 1 || historyLoading" @click="loadHistory(historyPage - 1)">ก่อนหน้า</button>
          <span>หน้า {{ historyPage }} / {{ historyTotalPages }}</span>
          <button class="booking-secondary-button h-10" :disabled="historyPage >= historyTotalPages || historyLoading" @click="loadHistory(historyPage + 1)">ถัดไป</button>
        </div>
      </div>
    </section>

    <section v-else-if="activeTab === 'blacklist'" class="rounded-xl border bg-white p-4 dark:border-stone-700 dark:bg-stone-900">
	  <div class="flex flex-wrap items-start justify-between gap-3"><div><h2 class="flex items-center gap-2 text-lg font-black"><ShieldCheck class="h-5 w-5 text-red-600" />Blacklist · ประวัติสลิปผิดปกติ</h2><p class="mt-1 text-sm font-semibold text-stone-500">บล็อกบัญชีและ IP ตาม policy พร้อมปรับเวลาหรือปลดรายกรณีได้</p></div><span class="rounded-full bg-red-50 px-3 py-1 text-sm font-black text-red-700">{{ incidents.total }} เหตุการณ์</span></div>
      <form class="mt-4 grid gap-2 sm:grid-cols-[1fr_13rem_auto]" @submit.prevent="loadIncidents(1)"><input v-model="incidents.search" class="h-11 rounded-lg border bg-transparent px-3" placeholder="ค้นหาชื่อ เบอร์ หรือ transRef" /><select v-model="incidents.type" class="h-11 rounded-lg border bg-transparent px-3"><option value="">ทุกประเภท</option><option value="duplicate">สลิปซ้ำ</option><option value="verification_failed">ตรวจสลิปไม่ผ่าน</option></select><button class="booking-primary-button justify-center">ค้นหา</button></form>
	  <div class="mt-4 grid gap-3">
		<article v-for="item in incidents.items" :key="item.id" class="rounded-xl border p-4 dark:border-stone-700">
		  <div class="flex flex-wrap items-start justify-between gap-2"><div><p class="font-black">{{ item.memberName || 'ไม่พบชื่อสมาชิก' }} · {{ item.phone || '-' }}</p><p class="text-xs font-semibold text-stone-500">{{ item.createdAt }} · Booking {{ item.bookingId }}</p></div><span class="rounded-full px-2 py-1 text-xs font-black" :class="item.type === 'duplicate' ? 'bg-red-100 text-red-700' : 'bg-amber-100 text-amber-800'">{{ item.type === 'duplicate' ? 'สลิปซ้ำ' : 'ตรวจไม่ผ่าน' }}</span></div>
		  <p class="mt-3 rounded-lg bg-paper-100 p-3 text-sm font-bold dark:bg-stone-800">{{ item.reason }}</p>
		  <p v-if="item.transRef" class="mt-2 break-all text-xs font-semibold text-stone-500">transRef: {{ item.transRef }}</p>
		  <div v-if="item.type === 'duplicate'" class="mt-3 rounded-lg border border-red-200 bg-red-50 p-3 text-sm dark:border-red-900 dark:bg-red-950/20"><b>ซ้ำกับ:</b> {{ item.duplicateMemberName || '-' }} · {{ item.duplicatePhone || '-' }} · {{ item.duplicateAt || '-' }}</div>
		  <div class="mt-3 grid gap-2">
			<div v-for="block in item.blocks" :key="block.id" class="grid min-w-0 gap-2 rounded-lg border p-3 sm:grid-cols-[7rem_minmax(0,1fr)_auto_auto] sm:items-end">
			  <p class="font-black">{{ block.target === 'account' ? 'บัญชีผู้ใช้' : `IP ${block.ipMasked || ''}` }}</p>
			  <label class="grid min-w-0 gap-1 text-xs font-bold">บล็อกถึง<input v-model="block.editUntil" type="datetime-local" class="h-10 min-w-0 rounded-lg border bg-transparent px-2" :disabled="!block.active" /></label>
			  <button class="booking-secondary-button h-10 justify-center" :disabled="!block.active || blockBusy.has(block.id)" @click="updateBlock(block)">ปรับเวลา</button>
			  <button class="h-10 rounded-lg border border-red-200 px-3 font-black text-red-700 disabled:opacity-40" :disabled="!block.active || blockBusy.has(block.id)" @click="revokeBlock(block)">{{ block.active ? 'ปลดบล็อก' : 'สิ้นสุดแล้ว' }}</button>
			</div>
			<div class="grid gap-2 rounded-lg bg-paper-100 p-3 dark:bg-stone-800 sm:grid-cols-[auto_auto_8rem_auto] sm:items-center">
			  <label class="flex items-center gap-2 font-bold"><input v-model="item.blockAccount" type="checkbox" />บัญชี</label>
			  <label class="flex items-center gap-2 font-bold"><input v-model="item.blockIp" type="checkbox" />IP</label>
			  <label class="grid gap-1 text-xs font-bold">นาที<input v-model.number="item.durationMinutes" type="number" min="1" max="43200" class="h-10 rounded-lg border bg-transparent px-2" /></label>
			  <button class="booking-primary-button h-10 justify-center" :disabled="blockBusy.has(`incident-${item.id}`)" @click="createIncidentBlock(item)">เพิ่มการบล็อก</button>
			</div>
		  </div>
		</article>
		<p v-if="!incidents.loading && !incidents.items.length" class="p-8 text-center text-stone-500">ยังไม่มีประวัติสลิปผิดปกติ</p>
	  </div>
      <div v-if="incidents.totalPages > 1" class="mt-4 flex items-center justify-between"><button class="rounded-lg border px-3 py-2 font-bold disabled:opacity-40" :disabled="incidents.page<=1" @click="loadIncidents(incidents.page-1)">ก่อนหน้า</button><span class="text-sm font-black">หน้า {{ incidents.page }} / {{ incidents.totalPages }}</span><button class="rounded-lg border px-3 py-2 font-bold disabled:opacity-40" :disabled="incidents.page>=incidents.totalPages" @click="loadIncidents(incidents.page+1)">ถัดไป</button></div>
    </section>

    <section
      v-else-if="activeTab === 'export'"
      class="rounded-xl border bg-white p-4 dark:border-stone-700 dark:bg-stone-900"
    >
      <div class="mx-auto max-w-3xl">
        <h2 class="flex items-center gap-2 text-lg font-black">
          <Download class="h-5 w-5" />รายงานรายละเอียดการจองสนาม
        </h2>
        <p class="mt-1 text-sm text-stone-500">
          ไฟล์จะแสดงผู้จอง สนาม ช่วงเวลา ยอดเงิน เวลาโอน เวลาอนุมัติ และสถานะทั้งหมด โดยไม่รวมรูปสลิป
        </p>
        <form
          class="mt-4 grid gap-3 sm:grid-cols-2 lg:grid-cols-[1fr_1fr_1fr_auto] lg:items-end"
          @submit.prevent="downloadBookingExport"
        >
          <label class="booking-field">
            <span>วันที่เริ่มต้น</span>
            <input v-model="exportFilters.startDate" type="date" required />
          </label>
          <label class="booking-field">
            <span>วันที่สิ้นสุด</span>
            <input
              v-model="exportFilters.endDate"
              type="date"
              :min="exportFilters.startDate"
              required
            />
          </label>
          <label class="booking-field">
            <span>สถานะการจอง</span>
            <select v-model="exportFilters.status">
              <option value="all">ทั้งหมด</option>
              <option value="hold">กำลังจอง</option>
              <option value="pending_review">รอตรวจสอบ</option>
              <option value="confirmed">ยืนยันแล้ว</option>
              <option value="rejected">ไม่อนุมัติ</option>
              <option value="cancelled">ยกเลิก</option>
              <option value="expired">หมดเวลา</option>
            </select>
          </label>
          <button
            type="submit"
            class="booking-primary-button h-11 justify-center"
            :disabled="exportLoading"
          >
            <Download class="h-4 w-4" />
            {{ exportLoading ? "กำลังสร้างไฟล์..." : "ดาวน์โหลดรายงาน" }}
          </button>
        </form>
        <p
          v-if="exportStatus"
          class="mt-4 rounded-lg bg-green-50 p-3 font-bold text-green-700 dark:bg-green-950/30 dark:text-green-200"
        >
          {{ exportStatus }}
        </p>
      </div>
    </section>

    <div v-else-if="activeTab === 'settings'" class="grid gap-4">
      <nav
        class="booking-settings-nav flex gap-2 overflow-x-auto rounded-xl border bg-white p-2 dark:border-stone-700 dark:bg-stone-900"
        aria-label="หมวดการตั้งค่าระบบจอง"
      >
        <button
          v-for="item in settingsTabs"
          :key="item.id"
          type="button"
          class="h-10 shrink-0 rounded-lg px-4 text-sm font-black transition"
          :class="settingsTab === item.id ? 'bg-court-500 text-white shadow-sm' : 'text-stone-600 hover:bg-paper-100 dark:text-stone-300 dark:hover:bg-stone-800'"
          @click="settingsTab = item.id"
        >
          {{ item.label }}
        </button>
      </nav>

      <section v-if="settingsTab !== 'courts'" class="court-management booking-settings-renew" aria-labelledby="booking-settings-heading">
        <header class="settings-hero court-pattern">
          <div class="settings-hero-icon"><component :is="selectedSettingsTab?.icon" class="h-6 w-6" /></div>
          <div class="min-w-0"><h2 id="booking-settings-heading">{{ selectedSettingsTab?.label }}</h2><p>{{ selectedSettingsTab?.description }}</p></div>
          <span class="court-mode-indicator" :class="{'is-dirty': settingsDirty}">{{ settingsDirty ? 'ยังไม่ได้บันทึก' : 'บันทึกแล้ว' }}</span>
        </header>

        <template v-if="settingsTab === 'booking'">
          <div class="settings-panels">
            <section class="court-panel">
              <header class="court-panel-heading"><div class="court-heading-icon"><Clock3 class="h-5 w-5" /></div><div><h3>เวลาให้บริการสนาม</h3><p>กำหนดช่วงเวลาที่ลูกค้าสามารถเลือกจองได้</p></div></header>
              <div class="settings-card-body">
                <div class="settings-fields settings-hours-fields">
                  <label class="court-field"><span>เวลาเริ่ม</span><input v-model="settings.openTime" type="time" /></label>
                  <label class="court-field"><span>เวลาสิ้นสุด</span><input v-model="settings.closeTime" type="time" /></label>
                  <label class="court-field"><span>ช่วงเวลา (นาที)</span><input v-model.number="settings.intervalMinutes" type="number" min="10" step="10" /><small>เพิ่มทีละ 10 นาที</small></label>
                </div>
                <label class="settings-toggle"><input v-model="settings.allowOvernight" type="checkbox" /><span><strong>จองข้ามวัน</strong><small>รองรับช่วงเวลาหลังเที่ยงคืนและการเลือกวันจองอื่น</small></span></label>
              </div>
            </section>
            <section class="court-panel">
              <header class="court-panel-heading"><div class="court-heading-icon"><CalendarDays class="h-5 w-5" /></div><div><h3>การเปิดรับจองออนไลน์</h3><p>ควบคุมเวลาที่ลูกค้าสามารถทำรายการจอง</p></div></header>
              <div class="settings-card-body">
                <label class="settings-toggle settings-toggle-feature" :class="{'settings-toggle-warning': settings.bookingPaused}"><input v-model="settings.bookingPaused" type="checkbox" /><span><strong>ปิดรับจองออนไลน์ชั่วคราว</strong><small>เปิดดูตารางได้ แต่สร้างรายการจองใหม่ไม่ได้</small></span><span class="settings-state" :class="{'is-warning':settings.bookingPaused}">{{ settings.bookingPaused ? 'ปิดรับ' : 'เปิดรับ' }}</span></label>
                <label class="settings-toggle"><input v-model="settings.bookingAcceptanceEnabled" type="checkbox" /><span><strong>จำกัดเวลาเปิดรับการจอง</strong><small>ให้ลูกค้าดำเนินการจองได้เฉพาะเวลาที่กำหนด</small></span></label>
                <div v-if="settings.bookingAcceptanceEnabled" class="settings-fields settings-inset">
                  <label class="court-field"><span>เปิดรับเวลา</span><input v-model="settings.bookingAcceptanceOpenTime" type="time" required /></label>
                  <label class="court-field"><span>ปิดรับเวลา</span><input v-model="settings.bookingAcceptanceCloseTime" type="time" required /></label>
                </div>
              </div>
            </section>
            <section class="court-panel settings-panel-wide">
              <header class="court-panel-heading"><div class="court-heading-icon"><ClipboardList class="h-5 w-5" /></div><div><h3>กติกาการจอง</h3><p>กำหนดสิทธิ์และจำนวนช่วงที่ลูกค้าเลือกได้ในแต่ละครั้ง</p></div></header>
              <div class="settings-card-body settings-fields">
                <label class="settings-toggle"><input v-model="settings.allowPastBooking" data-testid="allow-past-booking" type="checkbox" /><span><strong>อนุญาตให้ผู้ใช้จองช่วงเวลาที่ผ่านไปแล้วของวันนี้</strong><small>ใช้ได้เฉพาะวันที่ปัจจุบัน</small></span></label>
                <label class="settings-toggle"><input v-model="settings.singleSlotPurchaseEnabled" type="checkbox" /><span><strong>ซื้อได้ครั้งละ 1 สนาม × 1 ช่วงเวลา</strong><small>เมื่อปิด ลูกค้าสามารถเลือกหลายช่วงในรายการเดียว</small></span></label>
              </div>
            </section>
          </div>
        </template>

        <template v-else-if="settingsTab === 'payment'">
          <div class="settings-panels settings-payment-panels">
            <section class="court-panel">
              <header class="court-panel-heading"><div class="court-heading-icon"><QrCode class="h-5 w-5" /></div><div><h3>ช่องทางรับชำระเงิน</h3><p>เลือก QR ที่จะแสดงให้ลูกค้าเมื่อจองสนาม</p></div></header>
              <div class="settings-card-body">
                <label class="court-field"><span>QR ที่ใช้รับชำระ</span><select v-model="settings.paymentQrMode" data-testid="booking-payment-qr-mode" @change="clearPaymentTest"><option value="generated">ให้ระบบสร้าง QR ตามยอดจอง</option><option value="uploaded">ใช้รูป QR รับเงินที่อัปโหลด</option></select><small>{{ settings.paymentQrMode === 'uploaded' ? 'ลูกค้าต้องกรอกยอดโอนตามรายการจอง' : 'ยอดโอนใน QR จะตรงกับยอดจองโดยอัตโนมัติ' }}</small></label>
                <div v-if="settings.paymentQrMode === 'generated'" class="settings-fields">
                  <label class="court-field"><span>ประเภท QR รับชำระ</span><select :value="settings.promptPayType" data-testid="booking-payment-qr-type" @change="changePaymentQRType"><option value="mobile">เบอร์โทร</option><option value="national_id">บัตรประชาชน / เลขผู้เสียภาษีนิติบุคคล</option><option value="ewallet">e-Wallet</option></select></label>
                  <label class="court-field"><span>เลข PromptPay</span><input v-model="settings.promptPayId" data-testid="booking-payment-qr-id" inputmode="numeric" autocomplete="off" :placeholder="settings.promptPayType === 'mobile' ? '08xxxxxxxx' : 'กรอกหมายเลขรับเงิน'" @input="clearPaymentTest" /></label>
                </div>
                <label class="court-field"><span>ชื่อผู้รับ</span><input v-model="settings.promptPayReceiverName" autocomplete="off" placeholder="ชื่อที่ลูกค้าจะใช้ตรวจสอบผู้รับเงิน" /></label>
              </div>
            </section>
            <section class="court-panel">
              <header class="court-panel-heading"><div class="court-heading-icon"><Eye class="h-5 w-5" /></div><div><h3>{{ settings.paymentQrMode === 'generated' ? 'ทดสอบ QR รับเงิน' : 'รูป QR รับเงิน' }}</h3><p>{{ settings.paymentQrMode === 'generated' ? 'ตรวจสอบ QR จากข้อมูลที่กรอกก่อนบันทึก' : 'ตัวอย่างรูปที่ลูกค้าจะเห็น' }}</p></div></header>
              <div class="settings-card-body">
                <template v-if="settings.paymentQrMode === 'generated'">
                  <div class="settings-preview settings-qr-preview" data-testid="booking-payment-test-preview" v-if="paymentTestQr"><img :src="paymentTestQr" alt="QR ทดสอบการรับชำระ" /><span>QR ทดสอบยอด ฿1</span></div>
                  <div v-else class="settings-preview settings-preview-empty"><QrCode class="h-10 w-10" /><span>ยังไม่ได้สร้าง QR ทดสอบ</span></div>
                  <button type="button" data-testid="booking-payment-test-qr" class="court-primary" :disabled="paymentTestLoading" @click="testPaymentQR"><RefreshCw class="h-4 w-4" :class="paymentTestLoading && 'animate-spin'" />{{ paymentTestLoading ? 'กำลังสร้าง QR...' : 'ทดสอบสร้าง QR ยอด ฿1' }}</button>
                  <p v-if="paymentTestError" data-testid="booking-payment-test-error" class="settings-inline-error" role="alert">{{ paymentTestError }}</p>
                  <p class="settings-small">ตรวจสอบชื่อผู้รับและยอดด้วยแอปธนาคารก่อนใช้งานจริง</p>
                </template>
                <template v-else>
                  <div v-if="settings.paymentQrImage" class="settings-preview settings-qr-preview"><img :src="settings.paymentQrImage" alt="ตัวอย่าง QR รับเงินที่อัปโหลด" /><span>เลือกใช้รูปนี้อยู่</span></div>
                  <div v-else class="settings-preview settings-preview-empty"><QrCode class="h-10 w-10" /><span>ยังไม่มีรูป QR รับเงิน</span></div>
                  <div class="settings-upload-actions"><label class="court-secondary settings-upload-button" :class="{'is-busy':settingsUploadBusy.has('paymentQrImage')}">{{ settingsUploadBusy.has('paymentQrImage') ? 'กำลังอัปโหลด...' : 'อัปโหลดรูป QR รับเงิน' }}<input data-testid="booking-payment-qr-upload" class="sr-only" type="file" accept="image/png,image/jpeg,image/webp" :disabled="settingsUploadBusy.has('paymentQrImage')" @change="fileData($event, 'paymentQrImage', 2 * 1024 * 1024)" /></label><button v-if="settings.paymentQrImage" type="button" class="court-secondary court-danger" :disabled="settingsUploadBusy.has('paymentQrImage')" @click="settings.paymentQrImage = ''">ลบรูป QR รับเงิน</button></div>
                  <p class="settings-small">PNG, JPEG หรือ WebP ไม่เกิน 2 MB</p>
                </template>
              </div>
            </section>
            <section class="court-panel settings-panel-wide">
              <header class="court-panel-heading"><div class="court-heading-icon"><History class="h-5 w-5" /></div><div><h3>Telegram แจ้งเตือน</h3><p>เชื่อมต่อบอตสำหรับแจ้งเตือนรายการจองและสลิป</p></div><span class="court-mode-indicator" :class="{'is-dirty': !bookingBotReady}">{{ bookingBotReady ? 'ตั้งค่าบอตแล้ว' : 'ยังไม่เชื่อมต่อ' }}</span></header>
              <div class="settings-card-body">
                <div class="settings-fields">
                  <label class="settings-toggle"><input v-model="settings.telegramEnabled" type="checkbox" role="switch" data-testid="booking-telegram-enabled" /><span><strong>รับแจ้งเตือน</strong><small>เฉพาะรายการจองสนามและสลิป</small></span></label>
                  <label class="settings-toggle"><input type="checkbox" data-testid="booking-telegram-share" :checked="!!settings.telegramSource" @change="settings.telegramSource = $event.target.checked ? 'pos' : ''" /><span><strong>ใช้งานร่วมกัน</strong><small>ใช้บอตและกลุ่มเดียวกับ POS</small></span></label>
                </div>
                <fieldset class="booking-alerts" :disabled="!settings.telegramEnabled">
                  <legend>ประเภทที่ส่งเข้ากลุ่ม</legend>
                  <div v-for="group in telegramGroups" :key="group.label" class="booking-alert-row" role="group" :aria-label="group.label">
                    <strong>{{ group.label }}</strong>
                    <label v-for="item in group.options" :key="item.key">
                      <input v-model="settings['telegram_' + item.key]" type="checkbox" :data-testid="'booking-alert-' + item.key" />
                      {{ item.label }}
                    </label>
                  </div>
                </fieldset>
                <p v-if="!settings.telegramEnabled" class="settings-small">หยุดส่งแจ้งเตือนแล้ว ระบบจะจำตัวเลือกไว้เมื่อเปิดอีกครั้ง</p>
                <p v-else-if="!settings.telegram_pending" class="settings-small">รายการใหม่จะไม่มีปุ่มตรวจสลิปใน Telegram ยังตรวจได้ที่เมนูตรวจสลิปบนเว็บไซต์</p>
                <p v-else class="settings-small">ผลจากแอดมินรวมการตรวจผ่านเว็บไซต์และปุ่มใน Telegram</p>
                <div v-if="settings.telegramSource" class="settings-inset">
                  <label class="court-field"><span>ใช้ Bot Token และ Chat ID จาก</span>
                    <select v-model="settings.telegramSource"><option value="pos">POS</option><option value="booking">ระบบจองสนาม</option></select>
                  </label>
                  <p class="settings-small">ทั้งสองระบบใช้บอตและกลุ่มตามต้นทาง แต่แยกการเปิดรับแจ้งเตือนของแต่ละระบบ</p>
                </div>
                <p v-if="settings.telegramSource === 'pos'" class="settings-small">{{ settings.telegramLink?.posConfigured ? 'Chat ID จาก POS · ' + settings.telegramLink.posChat : 'กรุณาตั้งค่า Telegram ใน POS ก่อน' }}</p>
                <template v-else>
                <div class="settings-fields"><label class="court-field"><span>Telegram Bot token</span><input v-model="settings.telegramBotToken" type="password" autocomplete="new-password" placeholder="เว้นว่างเพื่อใช้ค่าเดิม" /></label><label class="court-field"><span>Telegram Chat ID</span><input v-model="settings.telegramChatId" autocomplete="off" placeholder="กรอก Chat ID" /></label></div>
                <div class="settings-action-row"><p class="settings-small">ตรวจสอบ Bot Token และดูข้อมูล Chat ID จากผลการเชื่อมต่อ</p><button type="button" class="court-secondary" :disabled="telegramCheckLoading || (!settings.telegramBotToken && !settings.telegramConfigured)" @click="checkTelegramConnection"><RefreshCw class="h-4 w-4" :class="telegramCheckLoading && 'animate-spin'" />{{ telegramCheckLoading ? 'กำลังตรวจสอบ...' : 'ตรวจสอบ Telegram · getUpdates' }}</button></div>
                <pre v-if="telegramCheckResult" class="settings-json">{{ JSON.stringify(telegramCheckResult, null, 2) }}</pre>
                <p v-if="telegramCheckError" class="settings-inline-error" role="alert">{{ telegramCheckError }}</p>
                </template>
              </div>
            </section>
          </div>
        </template>

        <template v-else-if="settingsTab === 'slipok'">
          <div class="settings-panels">
            <section class="court-panel">
              <header class="court-panel-heading"><div class="court-heading-icon"><CheckCircle2 class="h-5 w-5" /></div><div><h3>การตรวจสลิปอัตโนมัติ</h3><p>ตั้งค่าการเชื่อมต่อ SlipOK สำหรับการจองสนาม</p></div></header>
              <div class="settings-card-body">
                <label class="settings-toggle settings-toggle-feature"><input v-model="settings.slipOKEnabled" type="checkbox" /><span><strong>เปิดใช้ Auto Slip</strong><small>ตรวจสอบสลิปที่ลูกค้าอัปโหลดโดยอัตโนมัติ</small></span><span class="settings-state">{{ settings.slipOKEnabled ? 'เปิด' : 'ปิด' }}</span></label>
                <label class="court-field"><span>Branch ID</span><input v-model="settings.slipOKBranchId" autocomplete="off" placeholder="กรอก Branch ID" /></label>
                <label class="court-field"><span>API Key</span><input v-model="settings.slipOKApiKey" type="password" autocomplete="new-password" :placeholder="settings.slipOKApiKeyMasked || 'กรอก API Key'" /><small v-if="settings.slipOKApiKeyMasked">เว้นว่างเพื่อใช้ API Key ที่บันทึกไว้</small></label>
                <p class="settings-help-note">หาก Auto Slip ใช้งานไม่ได้หรือโควตาหมด ระบบจะส่งให้ Admin ตรวจ Manual</p>
              </div>
            </section>
            <section class="court-panel">
              <header class="court-panel-heading"><div class="court-heading-icon"><BarChart3 class="h-5 w-5" /></div><div><h3>โควตาภายใน LiveMatch</h3><p>เดือน {{ slipOKQuota.month || '-' }}</p></div></header>
              <div class="settings-card-body">
                <div class="settings-quota-summary court-pattern"><div><span>ใช้แล้ว · จองสนามเดือนนี้</span><strong>{{ slipOKQuota.error || !slipOKQuota.month ? '–' : slipOKQuota.used }} <small>ครั้ง</small></strong></div><div><span>คงเหลือ</span><strong v-if="slipOKQuota.limitEnabled">{{ slipOKQuota.remaining ?? 0 }} <small>/ {{ slipOKQuota.limit }}</small></strong><strong v-else class="settings-unlimited">ไม่จำกัด</strong></div><div v-if="slipOKQuota.limitEnabled && Number(slipOKQuota.limit)>0" class="settings-quota-meter"><span :style="{width:Math.min(100, Number(slipOKQuota.used || 0)*100/Number(slipOKQuota.limit))+'%'}"></span></div></div>
                <button type="button" class="court-secondary" :disabled="slipQuotaLoading" @click="loadSlipOKQuota"><RefreshCw class="h-4 w-4" :class="slipQuotaLoading && 'animate-spin'" />{{ slipQuotaLoading ? 'กำลังโหลด...' : 'รีเฟรชยอดใช้' }}</button>
                <p v-if="slipOKQuota.error" class="settings-inline-error" role="alert">{{ slipOKQuota.error }}</p>
                <label class="settings-toggle"><input v-model="settings.slipOKLimitEnabled" type="checkbox" /><span><strong>จำกัดการใช้งานต่อเดือน</strong><small>ควบคุมจำนวนตรวจสลิปในระบบจอง</small></span></label>
                <label class="court-field"><span>จำนวนสูงสุดต่อเดือน</span><input v-model.number="settings.slipOKMonthlyCap" type="number" :min="Math.max(1, Number(slipOKQuota.used || 0))" :disabled="!settings.slipOKLimitEnabled" /><small>ห้ามต่ำกว่ายอดใช้แล้ว {{ slipOKQuota.used || 0 }} ครั้ง</small></label>
              </div>
            </section>
          </div>
        </template>

        <template v-else-if="settingsTab === 'security'">
          <div class="settings-panels">
            <section class="court-panel">
              <header class="court-panel-heading"><div class="court-heading-icon"><ShieldCheck class="h-5 w-5" /></div><div><h3>บล็อกบัญชีอัตโนมัติ</h3><p>ตั้งเวลาระงับบัญชีที่ตรวจพบสลิปผิดปกติ</p></div></header>
              <div class="settings-card-body">
                <label class="settings-toggle settings-toggle-feature"><input v-model="settings.blockAccountEnabled" type="checkbox" /><span><strong>บล็อกบัญชีอัตโนมัติ</strong><small>เมื่อพบสลิปซ้ำหรือตรวจยืนยันว่าไม่ผ่าน</small></span><span class="settings-state">{{ settings.blockAccountEnabled ? 'เปิด' : 'ปิด' }}</span></label>
                <label class="court-field"><span>ระยะเวลาบล็อก (นาที)</span><input v-model.number="settings.blockDurationMinutes" type="number" min="1" max="43200" /><small>กำหนดได้ 1 นาที ถึง 30 วัน</small></label>
              </div>
            </section>
            <section class="court-panel">
              <header class="court-panel-heading"><div class="court-heading-icon"><Users class="h-5 w-5" /></div><div><h3>การจัดการเหตุการณ์</h3><p>ตรวจสอบและแก้ไขรายการที่ถูกบล็อก</p></div></header>
              <div class="settings-card-body"><div class="settings-help-note"><strong>บล็อกเฉพาะบัญชีผู้ส่ง</strong><p>ระบบจะไม่กระทบผู้ใช้อื่นใน Wi-Fi หรือเครือข่ายเดียวกัน</p></div><p class="settings-small">การบล็อก IP ทำได้ด้วยตนเองจากรายละเอียดเหตุการณ์ในหน้า Blacklist</p><button type="button" class="court-secondary" @click="changeTab('blacklist')"><ShieldCheck class="h-4 w-4" />เปิดหน้า Blacklist</button></div>
            </section>
          </div>
        </template>

        <template v-else-if="settingsTab === 'display'">
          <div class="settings-panels">
            <section class="court-panel settings-panel-wide">
              <header class="court-panel-heading"><div class="court-heading-icon"><Eye class="h-5 w-5" /></div><div><h3>ข้อมูลบนตารางจอง</h3><p>ตั้งค่าข้อมูลที่ลูกค้าจะมองเห็นในหน้าจองสาธารณะ</p></div></header>
              <div class="settings-card-body"><label class="settings-toggle settings-toggle-feature"><input v-model="settings.showBookerName" type="checkbox" data-testid="show-booker-name" /><span><strong>แสดงชื่อผู้จองบนหน้าจองของผู้ใช้</strong><small>เมื่อปิด Backend จะไม่ส่งชื่อจริงในข้อมูลตารางจองสาธารณะ</small></span><span class="settings-state">{{ settings.showBookerName ? 'แสดงชื่อ' : 'ซ่อนชื่อ' }}</span></label></div>
            </section>
            <section class="court-panel">
              <header class="court-panel-heading"><div class="court-heading-icon"><QrCode class="h-5 w-5" /></div><div><h3>โลโก้หน้าจอง</h3><p>แสดงในส่วนหัวของหน้าจองฝั่งลูกค้า</p></div></header>
              <div class="settings-card-body">
                <div v-if="settings.logoData" class="settings-preview settings-logo-preview"><img :src="settings.logoData" alt="ตัวอย่างโลโก้" /></div><div v-else class="settings-preview settings-preview-empty"><UserRound class="h-10 w-10" /><span>ยังไม่ได้เลือกโลโก้</span></div>
                <div class="settings-upload-actions"><label class="court-secondary settings-upload-button" :class="{'is-busy':settingsUploadBusy.has('logoData')}">{{ settingsUploadBusy.has('logoData') ? 'กำลังอัปโหลด...' : 'เลือกโลโก้' }}<input class="sr-only" data-testid="booking-logo-upload" type="file" accept="image/png,image/jpeg,image/webp" :disabled="settingsUploadBusy.has('logoData')" @change="fileData($event, 'logoData', 2 * 1024 * 1024)" /></label><button v-if="settings.logoData" type="button" class="court-secondary court-danger" :disabled="settingsUploadBusy.has('logoData')" @click="settings.logoData = ''">ลบโลโก้</button></div>
                <p class="settings-small">PNG, JPEG หรือ WebP ไม่เกิน 2 MB</p>
              </div>
            </section>
            <section class="court-panel">
              <header class="court-panel-heading"><div class="court-heading-icon"><ClipboardList class="h-5 w-5" /></div><div><h3>ภาพประกาศ Popup</h3><p>แสดงภาพแจ้งข่าวสารบนหน้าจองลูกค้า</p></div></header>
              <div class="settings-card-body">
                <label class="settings-toggle"><input v-model="settings.popupEnabled" type="checkbox" /><span><strong>เปิด Popup หน้า Booking User</strong><small>เลือกว่าจะให้ภาพประกาศปรากฏหรือไม่</small></span></label>
                <div v-if="settings.popupImage" class="settings-preview settings-popup-preview"><img :src="settings.popupImage" alt="ตัวอย่าง Popup" /></div><div v-else class="settings-preview settings-preview-empty"><ClipboardList class="h-10 w-10" /><span>ยังไม่มีภาพประกาศ</span></div>
                <div class="settings-upload-actions"><label class="court-secondary settings-upload-button" :class="{'is-busy':settingsUploadBusy.has('popupImage')}">{{ settingsUploadBusy.has('popupImage') ? 'กำลังอัปโหลด...' : 'อัปโหลดภาพ Popup' }}<input class="sr-only" data-testid="booking-popup-upload" type="file" accept="image/png,image/jpeg,image/webp" :disabled="settingsUploadBusy.has('popupImage')" @change="fileData($event, 'popupImage', 2 * 1024 * 1024)" /></label><button v-if="settings.popupImage" type="button" class="court-secondary court-danger" :disabled="settingsUploadBusy.has('popupImage')" @click="settings.popupImage = ''">ลบภาพ Popup</button></div>
                <p class="settings-small">PNG, JPEG หรือ WebP ไม่เกิน 2 MB</p>
              </div>
            </section>
          </div>
        </template>

        <div class="settings-save-panel" :class="{'is-dirty':settingsDirty}">
          <p v-if="settingsFormError" class="settings-inline-error" role="alert">{{ settingsFormError }}</p>
          <p v-if="settingsStatus && !settingsDirty" class="settings-success" role="status"><CheckCircle2 class="h-4 w-4" />{{ settingsStatus }}</p>
          <footer class="settings-save-footer"><div><strong>{{ settingsDirty ? 'มีการเปลี่ยนแปลงที่ยังไม่ได้บันทึก' : 'การตั้งค่าระบบจองสนาม' }}</strong><p>บันทึกการเปลี่ยนแปลงทุกหมวดพร้อมกัน</p></div><div class="settings-save-actions"><button type="button" class="court-secondary" :disabled="!settingsDirty || actionBusy.settings || settingsUploadBusy.size > 0" @click="resetSettingsDraft">ยกเลิก</button><button type="button" class="court-primary" :disabled="actionBusy.settings || settingsUploadBusy.size > 0" @click="saveSettings"><RefreshCw v-if="actionBusy.settings" class="h-4 w-4 animate-spin" /><Save v-else class="h-4 w-4" />{{ actionBusy.settings ? 'กำลังบันทึก...' : 'บันทึกตั้งค่า' }}</button></div></footer>
        </div>
      </section>
      <section v-else class="court-management" aria-labelledby="court-management-title">
        <div class="court-management-hero court-pattern">
          <div><h2 id="court-management-title">จัดการสนาม</h2><p>ดูแลรายชื่อสนาม สถานะเปิดใช้งาน และราคาจอง</p></div>
          <div class="court-management-metrics">
            <div><span>เปิดใช้งาน</span><strong>{{ activeCourts.length }}<small> สนาม</small></strong></div>
            <div><span>รูปแบบราคาที่ใช้อยู่</span><strong class="court-mode-value">{{ savedScheduleSettings.useSamePrice ? 'ราคาเดียว' : 'ราคาแยก' }}</strong></div>
          </div>
          <button type="button" class="court-primary court-add-button" @click="openCourtEditor()"><Plus class="h-4 w-4" />เพิ่มสนาม</button>
        </div>
        <section class="court-panel" aria-labelledby="court-list-heading">
          <header class="court-panel-heading"><div class="court-heading-icon"><CalendarDays class="h-5 w-5" /></div><div class="min-w-0"><h3 id="court-list-heading">สนามทั้งหมด</h3><p>แก้ไขชื่อ ราคาพื้นฐาน และสถานะของแต่ละสนาม</p></div><span class="court-list-count">{{ courts.length }} สนาม</span></header>
          <div v-if="courts.length" class="court-list">
            <div class="court-list-header"><span>ชื่อสนาม</span><span>{{ savedScheduleSettings.useSamePrice ? 'ราคากลาง / ช่วง' : 'ราคาพื้นฐาน / ช่วง' }}</span><span>สถานะ</span><span>จัดการ</span></div>
            <article v-for="court in courts" :key="court.id" class="court-list-row">
              <div class="court-list-identity"><span class="court-list-icon"><CalendarDays class="h-4 w-4" /></span><div class="min-w-0"><strong>{{ court.name }}</strong><small v-if="court.deleted">เก็บประวัติไว้</small></div></div>
              <div class="court-list-price"><small>{{ savedScheduleSettings.useSamePrice ? 'ราคากลาง / ช่วง' : 'ราคาพื้นฐาน / ช่วง' }}</small><strong>฿{{ Number(savedScheduleSettings.useSamePrice ? (sharedCourtPrice ?? court.pricePerInterval) : court.pricePerInterval).toLocaleString('th-TH') }}</strong></div>
              <div class="court-list-status"><label class="court-status-toggle" :class="court.active && 'is-active'"><input type="checkbox" :checked="court.active" :disabled="courtBusy.has(court.id)" :aria-label="`เปิดใช้งาน ${court.name}`" @change="updateCourt({...court, active: $event.target.checked})" /><span>{{ court.active ? 'เปิดใช้งาน' : 'ปิดใช้งาน' }}</span></label></div>
              <div class="court-list-actions"><button type="button" class="court-secondary" :disabled="courtBusy.has(court.id)" @click="openCourtEditor(court)">แก้ไข</button><button type="button" class="court-secondary court-danger" :disabled="courtBusy.has(court.id) || court.deleted" @click="courtDeleteTarget = court">ลบ</button></div>
            </article>
          </div>
          <div v-else class="court-empty"><CalendarDays class="h-7 w-7" /><p>ยังไม่มีสนาม</p><button type="button" class="court-primary" @click="openCourtEditor()"><Plus class="h-4 w-4" />เพิ่มสนาม</button></div>
          <div class="court-list-footer"><small>{{ savedScheduleSettings.useSamePrice ? 'แก้ราคากลางที่ส่วนราคาค่าสนามด้านล่าง' : 'ราคาพื้นฐานจะใช้กับช่วงเวลาที่ไม่ได้กำหนดราคาแยก' }}</small></div>
        </section>
        <BookingPricingEditor :courts="courts" :settings="savedScheduleSettings" :slots="slots" :api-request="apiRequest" @saved="refreshAfterPricingSave" />
        <div v-if="courtEditor" class="court-modal-backdrop" role="dialog" aria-modal="true" :aria-label="courtEditor.id ? 'แก้ไขสนาม' : 'เพิ่มสนาม'" @click.self="!courtEditorBusy && (courtEditor=null)">
          <form class="court-modal" @submit.prevent="saveCourtEditor">
            <header class="court-modal-header"><div><h3>{{ courtEditor.id ? 'แก้ไขสนาม' : 'เพิ่มสนาม' }}</h3><p>{{ courtEditor.id ? 'ปรับข้อมูลสนามที่เลือก' : 'กรอกชื่อและราคาเพื่อเพิ่มสนามใหม่' }}</p></div><button type="button" class="court-icon-control" aria-label="ปิด" :disabled="courtEditorBusy" @click="courtEditor=null"><X class="h-5 w-5" /></button></header>
            <div class="court-modal-fields">
              <label class="court-field"><span>ชื่อสนาม</span><input v-model="courtEditor.name" placeholder="เช่น สนาม 1" required maxlength="100" /></label>
              <label class="court-field"><span>{{ courtEditorUsesSharedPrice ? 'ราคากลางต่อช่วง (บาท)' : 'ราคาพื้นฐานต่อช่วง (บาท)' }}</span><div class="court-price-input"><span>฿</span><input v-if="courtEditorUsesSharedPrice" :value="sharedCourtPrice" type="number" disabled /><input v-else v-model.number="courtEditor.pricePerInterval" type="number" min="0" max="1000000" step="1" required /></div><small>{{ courtEditorUsesSharedPrice ? 'ตั้งราคาได้ที่ส่วนราคาค่าสนาม' : 'ใช้เมื่อไม่ได้กำหนดราคาตามช่วงเวลา' }}</small></label>
              <label v-if="courtEditor.id" class="court-choice"><input v-model="courtEditor.active" type="checkbox" />เปิดใช้งานสนาม</label>
            </div>
            <footer class="court-modal-footer"><button type="button" class="court-secondary" :disabled="courtEditorBusy" @click="courtEditor=null">ยกเลิก</button><button type="submit" class="court-primary" :disabled="courtEditorBusy"><RefreshCw v-if="courtEditorBusy" class="h-4 w-4 animate-spin" /><Save v-else class="h-4 w-4" />{{ courtEditorBusy ? 'กำลังบันทึก...' : courtEditor.id ? 'บันทึกสนาม' : 'เพิ่มสนาม' }}</button></footer>
          </form>
        </div>
        <div v-if="courtDeleteTarget" class="court-modal-backdrop" role="dialog" aria-modal="true" aria-label="ยืนยันลบสนาม" @click.self="!courtBusy.has(courtDeleteTarget.id) && (courtDeleteTarget=null)">
          <section class="court-modal"><header class="court-modal-header"><div><h3>ลบ {{ courtDeleteTarget.name }}?</h3><p>หากสนามมีประวัติการจอง ระบบจะปิดใช้งานและเก็บประวัติไว้</p></div><button type="button" class="court-icon-control" aria-label="ปิด" :disabled="courtBusy.has(courtDeleteTarget.id)" @click="courtDeleteTarget=null"><X class="h-5 w-5" /></button></header><footer class="court-modal-footer"><button type="button" class="court-secondary" :disabled="courtBusy.has(courtDeleteTarget.id)" @click="courtDeleteTarget=null">ยกเลิก</button><button type="button" class="court-primary court-delete-button" :disabled="courtBusy.has(courtDeleteTarget.id)" @click="confirmCourtDelete">ยืนยันลบสนาม</button></footer></section>
        </div>
      </section>
    </div>

    <div
      v-if="false && editor?.kind === 'reopen'"
      class="fixed inset-0 z-50 grid place-items-center bg-black/50 p-3"
      @click.self="editor = null"
    >
      <div class="w-full max-w-md rounded-xl bg-white p-4 dark:bg-stone-900">
        <div class="flex justify-between">
          <h2 class="text-xl font-black">ช่วงเวลาปิดสนาม</h2>
          <button @click="editor = null"><X class="h-5 w-5" /></button>
        </div>
        <p class="mt-3 rounded-lg bg-paper-100 p-3 font-bold dark:bg-stone-800">
          {{ editor.note || "ไม่ระบุเหตุผล" }}
        </p>
        <div class="mt-4 grid grid-cols-2 gap-2">
          <button class="h-11 rounded-lg border" @click="editor = null">
            กลับ</button
          ><button
            class="h-11 rounded-lg bg-court-500 font-black text-white"
            @click="reopenClosure"
          >
            เปิดช่วงเวลานี้
          </button>
        </div>
      </div>
    </div>

    <div
      v-else-if="false && editor"
      class="fixed inset-0 z-50 grid place-items-end bg-black/50 p-3 sm:place-items-center"
      @click.self="editor = null"
    >
      <form
        class="w-full max-w-lg rounded-xl bg-white p-4 dark:bg-stone-900"
        @submit.prevent="createEntry"
      >
        <div class="flex justify-between">
          <h2 class="text-xl font-black">สร้างรายการ</h2>
          <button type="button" @click="editor = null">
            <X class="h-5 w-5" />
          </button>
        </div>
        <div class="mt-4 grid gap-3">
          <div class="grid grid-cols-2 gap-2">
            <button
              type="button"
              class="h-10 rounded-lg border font-black"
              :class="editor.kind === 'booking' && 'bg-court-500 text-white'"
              @click="editor.kind = 'booking'"
            >
              จองสนาม</button
            ><button
              type="button"
              class="h-10 rounded-lg border font-black"
              :class="editor.kind === 'closure' && 'bg-stone-700 text-white'"
              @click="editor.kind = 'closure'"
            >
              ปิดช่วงเวลา
            </button>
          </div>
          <label v-if="editor.kind === 'booking'" class="grid gap-1 font-bold"
            >ค้นสมาชิกด้วยเบอร์<input
              v-model="editor.phone"
              class="h-11 rounded-lg border bg-transparent px-3"
              @input="searchMember" /></label
          ><select
            v-if="editor.kind === 'booking'"
            v-model="editor.memberId"
            class="h-11 rounded-lg border bg-transparent px-3"
          >
            <option value="">จองโดย Admin</option>
            <option
              v-for="member in editor.memberOptions"
              :key="member.id"
              :value="member.id"
            >
              {{ member.phone }} · {{ member.name }}
            </option></select
          ><label class="grid gap-1 font-bold"
            >{{ editor.kind === "closure" ? "วันแรก / เวลาเริ่มปิด" : "เริ่ม"
            }}<input
              v-model="editor.startAt"
              type="datetime-local"
              class="h-11 rounded-lg border bg-transparent px-3" /></label
          ><label class="grid gap-1 font-bold"
            >{{
              editor.kind === "closure"
                ? "วันสุดท้าย / เวลาสิ้นสุดในแต่ละวัน"
                : "สิ้นสุด"
            }}<input
              v-model="editor.endAt"
              type="datetime-local"
              class="h-11 rounded-lg border bg-transparent px-3"
          /></label>
          <p
            v-if="editor.kind === 'closure'"
            class="rounded-lg bg-paper-100 p-3 text-sm font-semibold text-stone-600 dark:bg-stone-800 dark:text-stone-300"
          >
            ระบบจะปิดช่วงเวลาเดียวกันซ้ำทุกวัน ตั้งแต่วันแรกถึงวันสุดท้าย เช่น
            22 ก.ค. 20:00 ถึง 30 ก.ค. 21:00 = ปิด 20:00–21:00 ทุกวัน
          </p>
          <label v-if="editor.kind === 'closure'" class="grid gap-1 font-bold"
            >เหตุผล<input
              v-model="editor.note"
              required
              class="h-11 rounded-lg border bg-transparent px-3" /></label
          ><button class="h-11 rounded-lg bg-court-500 font-black text-white" :disabled="actionBusy.entry">
            <RefreshCw v-if="actionBusy.entry" class="inline h-4 w-4 animate-spin" /> {{ actionBusy.entry ? "กำลังบันทึก..." : "ยืนยัน" }}
          </button>
        </div>
      </form>
    </div>

    <div
      v-if="review"
      class="booking-detail-backdrop fixed inset-0 z-50"
      role="dialog"
      aria-modal="true"
      aria-labelledby="booking-review-title"
      @click.self="review = null"
      @keydown.esc="review = null"
    >
      <form
        class="booking-detail-modal booking-detail-modal--review max-h-[92vh]"
        @submit.prevent="submitReview"
      >
        <header class="booking-detail-header court-pattern">
          <span class="booking-detail-header-icon"><ClipboardList class="h-5 w-5" /></span>
          <div>
            <h2 id="booking-review-title">รายละเอียดการจอง</h2>
            <p>Slip review · ตรวจสอบหลักฐานการชำระเงิน</p>
          </div>
          <button
            type="button"
            class="booking-icon-button"
            aria-label="ปิดรายละเอียด"
            @click="review = null"
          ><X class="h-4 w-4" /></button>
        </header>
        <div class="booking-detail-body booking-detail-body--columns">
          <div class="booking-detail-main">
            <section class="booking-detail-summary">
              <div class="booking-detail-identity">
                <span class="booking-detail-person"><UserRound class="h-5 w-5" /></span>
                <div><p class="booking-detail-label">ผู้จอง</p><strong>{{ review.bookerName || 'Admin' }}</strong></div>
                <span class="booking-detail-status" :class="historyStatusClass(review.status)">{{ bookingStatusLabel(review.status) }}</span>
              </div>
              <div class="booking-detail-amount"><span>ยอดชำระ</span><strong>฿{{ Number(review.totalPriceThb || 0).toLocaleString('th-TH') }}</strong></div>
            </section>
            <section class="booking-detail-section">
              <h3>ช่วงเวลาที่จอง {{ review.items?.length || 1 }} รายการ</h3>
              <div class="booking-detail-slots">
                <article v-for="(item, index) in review.items?.length ? review.items : [review]" :key="item.id || index" class="booking-detail-slot">
                  <CalendarDays class="booking-detail-slot-icon h-4 w-4" />
                  <div><p>{{ index + 1 }}. {{ item.courtName }}</p><small>{{ new Date(item.startAt).toLocaleString('th-TH') }}–{{ new Date(item.endAt).toLocaleTimeString('th-TH', { hour: '2-digit', minute: '2-digit' }) }} น.</small></div>
                  <strong>฿{{ Number(item.totalPriceThb || 0).toLocaleString('th-TH') }}</strong>
                </article>
              </div>
            </section>
            <section class="booking-detail-section booking-detail-decision">
              <h3>{{ review.status === 'pending_review' ? 'ผลตรวจสอบ' : 'จัดการการจอง' }}</h3>
              <div v-if="review.status === 'pending_review'" class="booking-review-options">
                <button type="button" :aria-pressed="review.action === 'approve'" @click="review.action = 'approve'"><CheckCircle2 class="h-4 w-4" />อนุมัติ</button>
                <button type="button" class="booking-review-reject" :aria-pressed="review.action === 'reject'" @click="review.action = 'reject'"><XCircle class="h-4 w-4" />ไม่อนุมัติ</button>
              </div>
              <label class="booking-field">
                <span>เหตุผล / หมายเหตุ <span v-if="review.action !== 'approve'" class="booking-detail-required">*</span></span>
                <textarea v-model="review.note" rows="3" :required="review.action !== 'approve'" placeholder="ระบุหมายเหตุ"></textarea>
              </label>
              <button v-if="review.status === 'confirmed'" type="button" class="booking-secondary-button h-11 w-full justify-center" @click="openReschedule(review)"><CalendarDays class="h-4 w-4" />ย้ายเวลา / สนาม</button>
            </section>
          </div>
          <section class="booking-detail-evidence">
            <h3><Eye class="h-4 w-4" />หลักฐานการชำระเงิน</h3>
            <div v-if="review.slipUrl || review.slipData" class="booking-detail-slip"><img :src="review.slipUrl || review.slipData" alt="สลิปชำระเงิน" /></div>
            <div v-else class="booking-detail-no-slip"><ClipboardList class="h-8 w-8" /><p>ไม่พบรูปสลิปในรายการนี้</p></div>
          </section>
        </div>
        <footer class="booking-detail-footer">
          <button
            type="button"
            class="booking-secondary-button h-11 justify-center"
            @click="review = null"
          >
            กลับ</button
          ><button class="booking-primary-button h-11 justify-center" :class="review.action !== 'approve' && 'booking-detail-danger'" :disabled="actionBusy.review">
            <RefreshCw v-if="actionBusy.review" class="h-4 w-4 animate-spin" />{{ actionBusy.review ? "กำลังบันทึก..." : `ยืนยัน${review.action === "approve" ? "อนุมัติ" : review.action === "cancel" ? "ยกเลิก" : "ไม่อนุมัติ"}` }}
          </button>
        </footer>
      </form>
    </div>

    <div
      v-if="reschedule"
      class="fixed inset-0 z-[75] grid place-items-end bg-black/60 p-3 sm:place-items-center"
      role="dialog"
      aria-modal="true"
      aria-labelledby="booking-reschedule-title"
      @click.self="reschedule = null"
      @keydown.esc="reschedule = null"
    >
      <form class="w-full max-w-lg rounded-xl bg-white p-4 shadow-2xl dark:bg-stone-900" @submit.prevent="submitReschedule">
        <div class="flex items-start justify-between gap-3">
          <div>
            <p class="text-xs font-black uppercase tracking-[0.14em] text-court-700">Reschedule</p>
            <h2 id="booking-reschedule-title" class="mt-1 text-xl font-black">ย้ายเวลาและสนาม</h2>
            <p class="mt-1 text-sm font-semibold text-stone-500">{{ reschedule.bookerName }}</p>
          </div>
          <button type="button" class="booking-icon-button" aria-label="ปิด" @click="reschedule = null"><X class="h-4 w-4" /></button>
        </div>
        <div class="mt-4 rounded-xl bg-paper-100 p-3 text-sm font-semibold dark:bg-stone-800">
          <p class="font-black">รายการเดิม · {{ reschedule.oldCourtName }}</p>
          <p class="mt-1 text-stone-500">{{ new Date(reschedule.oldStartAt).toLocaleString('th-TH') }}–{{ new Date(reschedule.oldEndAt).toLocaleTimeString('th-TH', { hour: '2-digit', minute: '2-digit' }) }} น.</p>
          <p class="mt-2 text-xs text-court-700 dark:text-court-300">ยอดชำระเดิมจะไม่เปลี่ยน</p>
        </div>
        <label class="booking-field mt-4">
          <span>สนามใหม่</span>
          <select v-model="reschedule.courtId" required>
            <option v-for="court in activeCourts" :key="court.id" :value="court.id">{{ court.name }}</option>
          </select>
        </label>
        <label class="booking-field mt-4">
          <span>วันและเวลาเริ่มใหม่</span>
          <input v-model="reschedule.startAt" type="datetime-local" required />
        </label>
        <p class="mt-3 text-xs font-semibold text-stone-500">ระบบจะคงระยะเวลาเดิม และตรวจว่าสนามว่างอีกครั้งก่อนบันทึก</p>
        <div class="mt-5 grid grid-cols-2 gap-2">
          <button type="button" class="booking-secondary-button h-11 justify-center" @click="reschedule = null">ไม่ย้าย</button>
          <button class="booking-primary-button h-11 justify-center" :disabled="actionBusy.reschedule">
            <RefreshCw v-if="actionBusy.reschedule" class="h-4 w-4 animate-spin" />{{ actionBusy.reschedule ? 'กำลังย้าย...' : 'ยืนยันย้าย' }}
          </button>
        </div>
      </form>
    </div>

    <div
      v-if="historyDetail"
      class="booking-detail-backdrop fixed inset-0 z-[70]"
      role="dialog"
      aria-modal="true"
      aria-labelledby="booking-history-detail-title"
      @click.self="historyDetail = null"
      @keydown.esc="historyDetail = null"
    >
      <section class="booking-detail-modal" :class="historyDetail.slipUrl && 'booking-detail-modal--review'">
        <header class="booking-detail-header court-pattern">
          <span class="booking-detail-header-icon"><History class="h-5 w-5" /></span>
          <div>
            <h2 id="booking-history-detail-title">รายละเอียดชุดการจอง</h2>
            <p>{{ historyDetail.bookingCount || 1 }} ช่วงเวลา · ทำรายการเมื่อ {{ historyDetail.createdAt || '-' }}</p>
          </div>
          <button type="button" class="booking-icon-button" aria-label="ปิดรายละเอียด" @click="historyDetail = null"><X class="h-4 w-4" /></button>
        </header>

        <div class="booking-detail-body" :class="historyDetail.slipUrl && 'booking-detail-body--columns'">
          <div class="booking-detail-main">
            <section class="booking-detail-summary">
              <div class="booking-detail-identity">
                <span class="booking-detail-person"><UserRound class="h-5 w-5" /></span>
                <div><p class="booking-detail-label">ผู้จอง</p><strong>{{ historyDetail.bookerName || 'Admin' }}</strong></div>
                <span class="booking-detail-status" :class="historyStatusClass(historyDetail.status)">{{ bookingStatusLabel(historyDetail.status) }}</span>
              </div>
              <div class="booking-detail-amount"><span>ยอดรวมทั้งชุด</span><strong>฿{{ Number(historyDetail.totalPriceThb || 0).toLocaleString('th-TH') }}</strong></div>
              <dl class="booking-detail-metadata">
                <div><dt>เบอร์โทร</dt><dd>{{ historyDetail.phone || '-' }}</dd></div>
                <div><dt>ยืนยัน/ปฏิเสธจาก</dt><dd>{{ ({ web: 'หน้าเว็บ', telegram: 'Telegram', auto_slip: 'Auto Slip', legacy_unknown: 'ข้อมูลเดิม ไม่พบแหล่งที่มา' })[historyDetail.decisionSource] || '-' }}</dd></div>
                <div><dt>เวลาดำเนินการ</dt><dd>{{ historyDetail.decisionAt || '-' }}<small v-if="historyDetail.decisionBy">โดย {{ historyDetail.decisionBy }}</small></dd></div>
              </dl>
            </section>
            <section class="booking-detail-section">
              <h3>ช่วงเวลาที่จอง</h3>
              <div class="booking-detail-slots">
                <article v-for="(item, index) in historyDetail.items || []" :key="item.id || index" class="booking-detail-slot">
                  <CalendarDays class="booking-detail-slot-icon h-4 w-4" />
                  <div><p>{{ index + 1 }}. {{ item.courtName }}</p><small>{{ new Date(item.startAt).toLocaleString('th-TH') }}–{{ new Date(item.endAt).toLocaleTimeString('th-TH', { hour: '2-digit', minute: '2-digit' }) }} น.</small></div>
                  <strong>฿{{ Number(item.totalPriceThb || 0).toLocaleString('th-TH') }}</strong>
                </article>
                <p v-if="!historyDetail.items?.length" class="booking-detail-empty">ไม่พบรายละเอียดช่วงเวลา</p>
              </div>
            </section>
            <p v-if="historyDetail.note" class="booking-detail-note"><b>หมายเหตุ:</b> {{ historyDetail.note }}</p>
            <section v-if="historyDetail.memberId && historyDetail.paymentStatus === 'paid'" class="booking-detail-section booking-detail-refund">
              <h3>คืนเงิน</h3>
              <button v-if="!bookingRefund" type="button" class="booking-secondary-button h-10" @click="openBookingRefund">บันทึกการคืนเงินจริง</button>
              <form v-else class="grid gap-3" @submit.prevent="submitBookingRefund">
                <h4 class="font-bold">บันทึกเงินที่คืนให้สมาชิกแล้ว</h4>
                <label class="booking-field"><span>จำนวนเงิน (บาท)</span><input v-model="bookingRefund.amount" type="number" min="0.01" step="0.01" required /></label>
                <label class="booking-field"><span>วันเวลาที่คืนเงินจริง</span><input v-model="bookingRefund.refundedAt" type="datetime-local" required /></label>
                <label class="booking-field"><span>หมายเหตุ</span><input v-model="bookingRefund.note" required /></label>
                <div class="booking-detail-refund-actions"><button type="button" class="booking-secondary-button h-10" :disabled="refundBusy" @click="bookingRefund=null">ยกเลิก</button><button class="booking-primary-button h-10" :disabled="refundBusy">{{ refundBusy ? 'กำลังบันทึก...' : 'ยืนยันบันทึกเงินคืน' }}</button></div>
              </form>
            </section>
          </div>
          <section v-if="historyDetail.slipUrl" class="booking-detail-evidence">
            <h3><Eye class="h-4 w-4" />สลิปที่ลูกค้าอัปโหลด</h3>
            <div class="booking-detail-slip"><img :src="historyDetail.slipUrl" alt="สลิปชำระเงินของการจอง" /></div>
          </section>
        </div>
        <footer class="booking-detail-footer booking-detail-footer--single"><button type="button" class="booking-primary-button h-11 justify-center" @click="historyDetail = null">ปิด</button></footer>
      </section>
    </div>

    <div
      v-if="qrModal"
      class="fixed inset-0 z-50 grid place-items-end bg-black/50 p-3 sm:place-items-center"
      role="dialog"
      aria-modal="true"
      aria-labelledby="booking-qr-title"
      @click.self="qrModal = false"
      @keydown.esc="qrModal = false"
    >
      <div class="w-full max-w-md rounded-xl bg-white p-4 dark:bg-stone-900">
        <div class="flex items-center justify-between">
          <div>
            <p class="text-sm font-black text-court-700">QR Code</p>
            <h2 id="booking-qr-title" class="text-xl font-black">ลิงก์ลงทะเบียนและจองสนาม</h2>
          </div>
          <button
            class="grid h-9 w-9 place-items-center rounded-lg border"
            aria-label="ปิด modal"
            @click="qrModal = false"
          >
            <X class="h-4 w-4" />
          </button>
        </div>
        <div class="mt-4 grid place-items-center">
          <img
            v-if="qrDataUrl"
            :src="qrDataUrl"
            alt="QR จองสนาม"
            class="h-64 w-64 rounded-lg bg-white p-2"
          />
        </div>
        <input
          :value="publicLink"
          readonly
          class="mt-4 h-11 w-full rounded-lg border bg-paper-50 px-3 text-sm dark:bg-stone-800"
        />
        <p v-if="qrStatus" class="mt-2 text-sm font-bold text-court-700">
          {{ qrStatus }}
        </p>
        <div class="mt-4 grid grid-cols-2 gap-2">
          <button
            class="h-11 rounded-lg border font-bold"
            @click="qrModal = false"
          >
            กลับ</button
          ><button
            class="inline-flex h-11 items-center justify-center gap-2 rounded-lg bg-court-500 font-black text-white"
            @click="copyLink"
          >
            <Copy class="h-4 w-4" />คัดลอกลิงก์
          </button>
        </div>
      </div>
    </div>
    </div>
  </AdminWorkspace>
</template>
<style src="./bookingAdminRenew.css"></style>
