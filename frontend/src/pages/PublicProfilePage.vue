<script setup>
import MemberPrivate from "../components/MemberPrivate.vue";
import {
  computed,
  nextTick,
  watch,
  onMounted,
  onUnmounted,
  reactive,
  ref,
} from "vue";
import {
  ArrowLeft,
  ChevronRight,
  Pencil,
  Plus,
  Clock3,
  ImagePlus,
  LogOut,
  Moon,
  Sun,
  Upload,
  X,
} from "@lucide/vue";
import { statusText } from "../statusDefinitions";
import { uploadCompressedProfileImage } from "../profileImage";
import { compressBookingSlip } from "../imageCompression";

const props = defineProps(["apiRequest", "token", "theme"]);
const emit = defineEmits(["toggle-theme"]);
const state = reactive({
  member: null,
  bookingToken: "",
  bookings: [],
  slipHolds: [],
  rank: null,
  payments: [],
  matches: [],
  pagination: {},
  upcomingCount: 0,
  loading: true,
  error: "",
  now: Date.now(),
  clockOffsetMs: 0,
});
const activeSection = ref("bookings");

const saveError = ref("");
const saving = ref(false);
const profileForm = reactive({ name: "", phone: "" });
const uploadingId = ref("");
const uploadStatus = ref("");
const loggingOut = ref(false);
const avatarUploading = ref(false);
const toastMessage = ref("");
const toastTone = ref("error");

const originalMemberName = ref("");
const originalMemberPhone = ref("");
const historyPages = reactive({
  bookings: 1,
  payments: 1,
  matches: 1,
  pageSize: 10,
});
let clock;
let toastTimer;
let refreshingExpired = false;
const upcomingCount = computed(() => Number(state.upcomingCount || 0));
const profileNameLength = computed(
  () => Array.from(profileForm.name.trim()).length,
);
const profileNameChanged = computed(
  () => profileForm.name.trim() !== originalMemberName.value.trim(),
);
const profileNameTooLong = computed(
  () => profileNameChanged.value && profileNameLength.value > 30,
);
const profileChanged = computed(
  () =>
    profileNameChanged.value || profileForm.phone !== originalMemberPhone.value,
);
const memberInitial = computed(
  () => Array.from(String(state.member?.name || "").trim())[0] || "•",
);

function handleSessionEnded(event) {
  ended = true;
  closePanel(true);
  state.slipHolds = [];
  state.rank = null;
  state.loading = false;
  state.member = null;
  state.bookings = [];
  state.payments = [];
  state.matches = [];
  state.error =
    event?.detail?.code === "session_reuse_detected"
      ? "ตรวจพบการใช้ Session ที่ผิดปกติ กรุณาเข้าสู่ระบบใหม่"
      : "Session หมดอายุ กรุณาเข้าสู่ระบบใหม่";
  showProfileToast(state.error);
}

function historyTotal(section) {
  return Number(state.pagination?.[section]?.total || 0);
}
function historyTotalPages(section) {
  const meta = state.pagination?.[section];
  return Math.max(
    1,
    Math.ceil(
      historyTotal(section) / Number(meta?.pageSize || historyPages.pageSize),
    ),
  );
}

async function load(resetForm = false) {
  if (ended) return;
  const request = ++serial;
  state.loading = true;
  state.error = "";
  try {
    const params = new URLSearchParams({
      bookingPage: historyPages.bookings,
      paymentPage: historyPages.payments,
      matchPage: historyPages.matches,
      pageSize: historyPages.pageSize,
    });
    const data = await props.apiRequest(
      `/api/profile/${props.token}?${params}`,
    );
    if (ended || request !== serial) return;
    const shouldReset =
      resetForm ||
      !state.member ||
      state.member.id !== data.member?.id ||
      !profileChanged.value;
    Object.assign(state, { rank: null, slipHolds: [] }, data);
    if (selected.value && mode.value === "รายละเอียดการจอง")
      selected.value =
        state.bookings.find((b) => b.id === selected.value.id) ||
        selected.value;
    nextTick(updateCover);
    originalMemberName.value = String(data.member?.name || "");
    originalMemberPhone.value = String(data.member?.phone || "");
    if (shouldReset) resetProfileForm();
    if (data.serverNow) {
      state.clockOffsetMs = timestamp(data.serverNow) - Date.now();
      state.now = Date.now() + state.clockOffsetMs;
    }
  } catch (error) {
    if (!ended && request === serial) {
      state.error = error.message;
      state.slipHolds = [];
    }
  } finally {
    if (request === serial) state.loading = false;
  }
}
function resetProfileForm() {
  profileForm.name = originalMemberName.value;
  profileForm.phone = originalMemberPhone.value;
  saveError.value = "";
}
async function loadHistoryPage(section, page) {
  historyPages[section] = Math.max(1, Number(page) || 1);
  await load();
  if (!state.error) journal.value?.scrollIntoView?.({ block: "start" });
}
async function save() {
  if (saving.value || avatarUploading.value || ended) return;

  saveError.value = "";
  if (profileNameTooLong.value) {
    saveError.value = "ชื่อสมาชิกต้องไม่เกิน 30 ตัวอักษร";
    return;
  }
  saving.value = true;
  try {
    await props.apiRequest(`/api/profile/${props.token}`, {
      method: "PATCH",
      body: JSON.stringify({
        name: profileForm.name,
        phone: profileForm.phone,
      }),
    });
    await load(true);
    if (ended) return;
    if (!state.error) {
      closePanel(true);
      showProfileToast("บันทึกข้อมูลแล้ว", "success");
    }
  } catch (error) {
    saveError.value = error.message;
  } finally {
    saving.value = false;
  }
}
async function uploadAvatar(event) {
  const file = event.target.files?.[0];
  event.target.value = "";
  if (!file || avatarUploading.value) return;
  avatarUploading.value = true;
  state.error = "";
  try {
    const result = await uploadCompressedProfileImage(
      props.apiRequest,
      `/api/profile/${props.token}/avatar`,
      file,
    );
    if (state.member) state.member.avatarUrl = result.avatarUrl || "";
    showProfileToast("อัปเดตรูปโปรไฟล์แล้ว", "success");
  } catch (error) {
    saveError.value = error.message || "อัปโหลดรูปโปรไฟล์ไม่สำเร็จ";
  } finally {
    avatarUploading.value = false;
  }
}
async function deleteAvatar() {
  if (!state.member?.avatarUrl || avatarUploading.value) return;
  avatarUploading.value = true;
  state.error = "";
  try {
    await props.apiRequest(`/api/profile/${props.token}/avatar`, {
      method: "DELETE",
    });
    if (state.member) state.member.avatarUrl = "";
    showProfileToast("ลบรูปโปรไฟล์แล้ว", "success");
  } catch (error) {
    saveError.value = error.message || "ลบรูปโปรไฟล์ไม่สำเร็จ";
  } finally {
    avatarUploading.value = false;
  }
}
function goBooking() {
  if (state.bookingToken)
    window.location.assign(`/booking/${state.bookingToken}`);
}
function goBack() {
  if (state.bookingToken) goBooking();
  else window.history.back();
}
async function logout() {
  if (loggingOut.value) return;
  loggingOut.value = true;
  state.error = "";
  try {
    await props.apiRequest("/api/public-auth/logout", { method: "POST" });
    window.location.assign(
      state.bookingToken ? `/booking/${state.bookingToken}` : "/",
    );
  } catch (error) {
    state.error = error.message;
    loggingOut.value = false;
  }
}
function timestamp(value) {
  const normalized = String(value || "").replace(/([+-]\d{2})$/, "$1:00");
  const result = Date.parse(normalized);
  return Number.isFinite(result) ? result : 0;
}
function remainingText(booking) {
  const seconds = Math.max(
    0,
    Math.ceil((timestamp(booking.holdExpiresAt) - state.now) / 1000),
  );
  return `${String(Math.floor(seconds / 60)).padStart(2, "0")}:${String(seconds % 60).padStart(2, "0")}`;
}
function showProfileToast(message, tone = "error") {
  window.clearTimeout(toastTimer);
  toastTone.value = tone;
  toastMessage.value = message;
  toastTimer = window.setTimeout(() => {
    toastMessage.value = "";
  }, 5000);
}
const hero = ref(),
  journal = ref(),
  panel = ref(),
  compact = ref(false),
  mode = ref(""),
  selected = ref(null),
  slip = ref(null),
  slipError = ref(""),
  photoReady = ref(false),
  photoFailed = ref(false);
let serial = 0,
  ended = false,
  frame,
  opener,
  scrollPosition,
  overflow;
const tabs = {
  bookings: "การจอง",
  payments: "การชำระเงิน",
  matches: "การแข่งขัน",
};
const rows = computed(() => state[activeSection.value] || []);
const member = computed(() => state.member);
watch(
  () => member.value?.avatarUrl,
  () => {
    photoReady.value = false;
    photoFailed.value = false;
  },
);
const tiers = ["Bronze", "Silver", "Gold", "Platinum"];
const points = (n) =>
  Number(n).toLocaleString("th-TH", { maximumFractionDigits: 4 });
const rank = computed(() => {
  const r = state.rank;
  if (!r || !Number.isFinite(r.points) || r.tiers?.length !== 4) return null;
  const level = tiers.findIndex((t) => t.toLowerCase() === r.tier);
  const next = r.tiers[level + 1];
  const start = r.tiers[level] || 0;
  return {
    label: r.frame === "vip" ? "VIP" : tiers[level] || "ยังไม่มีแรงค์",
    base: r.frame === "vip" ? tiers[level] : "",
    score: points(r.points),
    target: tiers[level + 1],
    gap: points(Math.max(0, next - r.points)),
    percent:
      level === 3 || next <= start
        ? 100
        : Math.min(
            100,
            Math.max(0, (100 * (r.points - start)) / (next - start)),
          ),
  };
});
const when = (v, options) =>
  timestamp(v)
    ? new Date(timestamp(v)).toLocaleString("th-TH", {
        timeZone: "Asia/Bangkok",
        ...options,
      })
    : "—";
const day = (v) => when(v, { day: "numeric", month: "short", year: "2-digit" });
const time = (v) => when(v, { hour: "2-digit", minute: "2-digit" });
const range = (b) =>
  day(b.startAt) +
  " · " +
  time(b.startAt) +
  "–" +
  (day(b.endAt) !== day(b.startAt) ? day(b.endAt) + " " : "") +
  time(b.endAt);
const price = (n) =>
  "฿" + Number(n).toLocaleString("th-TH", { maximumFractionDigits: 2 });
const paymentTitle = (p) =>
  p.kind === "booking"
    ? "ค่าจองสนาม"
    : p.kind.startsWith("pos")
      ? "สินค้า POS"
      : "ค่าเล่น Match";
const holds = computed(() => {
  if (!state.bookingToken || member.value?.active === false) return [];
  const groups = new Map();
  for (const b of state.slipHolds || []) {
    const key = b.batchId || b.id;
    if (!groups.has(key))
      groups.set(key, {
        id: key,
        items: [],
        total: 0,
        holdExpiresAt: b.holdExpiresAt,
      });
    const g = groups.get(key);
    g.items.push(b);
    g.total += Number(b.totalPriceThb);
  }
  return [...groups.values()].filter((g) =>
    g.items.every(
      (b) =>
        b.status === "hold" &&
        b.paymentStatus === "unpaid" &&
        timestamp(b.holdExpiresAt) > state.now,
    ),
  );
});
const first = computed(() => holds.value[0]);
const group = computed(() =>
  holds.value.find((g) => g.items.some((b) => b.id === selected.value?.id)),
);
const expired = (b) =>
  b.status === "hold" &&
  b.holdExpiresAt &&
  timestamp(b.holdExpiresAt) <= state.now;
function openPanel(title, row, event) {
  if (!panel.value.open) {
    opener = event?.currentTarget || document.activeElement;
    scrollPosition = window.scrollY;
    overflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
  }
  selected.value = row;
  mode.value = title;
  slip.value = null;
  slipError.value = "";
  toastMessage.value = "";
  if (title === "แก้ไขโปรไฟล์") resetProfileForm();
  nextTick(() => {
    if (!panel.value || ended || !mode.value) return;
    if (!panel.value.open) panel.value.showModal?.();
    panel.value.querySelector(".body").scrollTop = 0;
    panel.value.querySelector(".head button").focus({ preventScroll: true });
  });
}
function closePanel(force = false) {
  if (
    !mode.value ||
    (!force && (uploadingId.value || saving.value || avatarUploading.value))
  )
    return;
  panel.value?.close?.();
  document.body.style.overflow = overflow;
  mode.value = "";
  selected.value = null;
  slip.value = null;
  const previous = opener,
    y = scrollPosition;
  nextTick(() => {
    if (ended) return;
    const target = previous?.isConnected ? previous : journal.value;
    target?.focus?.({ preventScroll: true });
    if (scrollY !== y) window.scrollTo(0, y);
  });
}
function choose(event) {
  const f = event.target.files?.[0];
  event.target.value = "";
  slip.value = null;
  slipError.value = "";
  if (!f) return;
  if (
    !["image/jpeg", "image/png", "image/webp"].includes(f.type) ||
    !f.size ||
    f.size > 5 * 1024 * 1024
  ) {
    slipError.value = "เลือกรูป JPEG, PNG หรือ WebP ไม่เกิน 5 MB";
    return;
  }
  slip.value = f;
}
async function send() {
  const g = group.value;
  if (!slip.value || !g || uploadingId.value) return;
  uploadingId.value = g.id;
  slipError.value = "";
  try {
    const file = await compressBookingSlip(slip.value);
    state.now = Date.now() + state.clockOffsetMs;
    if (ended || group.value?.id !== g.id) return;
    const body = new FormData();
    body.append("slip", file, file.name);
    const result = await props.apiRequest(
      "/api/public-booking/" +
        state.bookingToken +
        "/slip/" +
        encodeURIComponent(g.id),
      { method: "POST", body },
    );
    if (ended) return;
    if (result.status === "rejected")
      throw new Error("สลิปไม่ผ่านการตรวจสอบ กรุณาตรวจสอบสถานะการจอง");
    if (!["confirmed", "pending_review"].includes(result.status))
      throw new Error("กรุณาตรวจสอบสถานะการจองอีกครั้ง");
    state.slipHolds = state.slipHolds.filter(
      (b) => (b.batchId || b.id) !== g.id,
    );
    uploadStatus.value =
      result.status === "confirmed"
        ? "ชำระเงินผ่านและยืนยันการจองแล้ว"
        : "อัปโหลดสลิปแล้ว รอผู้ดูแลตรวจสอบ";
    closePanel(true);
    showProfileToast(uploadStatus.value, "success");
    await load();
  } catch (e) {
    if (!ended) {
      slipError.value = e.message || "อัปโหลดสลิปไม่สำเร็จ";
      await load();
    }
  } finally {
    uploadingId.value = "";
  }
}
function updateCover() {
  frame = 0;
  if (!hero.value) return;
  const p = Math.max(0, Math.min(1, scrollY / (hero.value.offsetHeight || 1)));
  hero.value.style.setProperty("--p", p);
  compact.value = p > 0.94;
}
function scheduleCover() {
  if (!frame) frame = requestAnimationFrame(updateCover);
}
function viewport() {
  panel.value?.style.setProperty(
    "--screen",
    (window.visualViewport?.height || innerHeight) + "px",
  );
}
function tick() {
  const before = first.value;
  state.now = Date.now() + state.clockOffsetMs;
  if (
    before &&
    timestamp(before.holdExpiresAt) <= state.now &&
    !refreshingExpired &&
    !uploadingId.value &&
    !state.loading
  ) {
    refreshingExpired = true;
    load().finally(() => {
      refreshingExpired = false;
    });
  }
}
onMounted(() => {
  window.addEventListener("livematch:session-ended", handleSessionEnded);
  window.addEventListener("scroll", scheduleCover, { passive: true });
  window.addEventListener("resize", scheduleCover);
  window.visualViewport?.addEventListener("resize", viewport);
  viewport();
  load();
  clock = window.setInterval(tick, 1000);
});
onUnmounted(() => {
  ended = true;
  closePanel(true);
  window.removeEventListener("livematch:session-ended", handleSessionEnded);
  window.removeEventListener("scroll", scheduleCover);
  window.removeEventListener("resize", scheduleCover);
  window.visualViewport?.removeEventListener("resize", viewport);
  if (frame) cancelAnimationFrame(frame);
  clearInterval(clock);
  clearTimeout(toastTimer);
});
</script>
<template>
  <div class="sportProfile" :class="{ night: theme === 'dark' }">
    <header>
      <div class="wrap">
        <button aria-label="กลับ" @click="goBack"><ArrowLeft /></button
        ><em v-if="!compact || !member">LiveMatch</em>
        <button
          v-else
          class="miniBtn"
          aria-label="แก้ไขโปรไฟล์"
          @click="openPanel('แก้ไขโปรไฟล์', null, $event)"
        >
          <span class="thumb"
            ><span
              class="face"
              role="img"
              :aria-label="
                photoReady
                  ? 'รูปสมาชิก'
                  : photoFailed
                    ? 'โหลดรูปไม่ได้'
                    : member.avatarUrl
                      ? 'กำลังโหลดรูป'
                      : 'ไม่มีรูปสมาชิก'
              "
              ><span class="initial" v-if="!photoReady">{{
                memberInitial
              }}</span
              ><img
                v-if="member.avatarUrl && !photoFailed"
                :key="member.avatarUrl"
                :src="member.avatarUrl"
                alt=""
                decoding="async"
                :class="{ shown: photoReady }"
                @load="photoReady = true"
                @error="
                  photoFailed = true;
                  photoReady = false;
                " /></span></span
          ><b>{{ member.name }}</b
          ><Pencil />
        </button>
        <div class="push"></div>
        <button aria-label="สลับธีม" @click="emit('toggle-theme')">
          <Sun v-if="theme === 'dark'" /><Moon v-else />
        </button>
        <button
          v-if="member"
          class="signout"
          :disabled="loggingOut"
          @click="logout"
        >
          <LogOut /><span>ออกจากระบบ</span>
        </button>
      </div>
    </header>
    <div
      v-if="toastMessage"
      class="toast"
      :role="toastTone === 'error' ? 'alert' : 'status'"
    >
      {{ toastMessage
      }}<button @click="toastMessage = ''" aria-label="ปิดข้อความ">
        <X />
      </button>
    </div>
    <div v-if="state.error" role="alert" class="notice">
      {{ state.error }} <button v-if="!ended" @click="load()">ลองใหม่</button>
    </div>
    <div v-if="state.loading && !member" class="blank" role="status">
      กำลังโหลดข้อมูลสมาชิก
    </div>
    <main v-if="member">
      <section class="hero" ref="hero">
        <div class="court"></div>
        <div class="wrap">
          <div class="figure">
            <span
              class="face"
              role="img"
              :aria-label="
                photoReady
                  ? 'รูปสมาชิก'
                  : photoFailed
                    ? 'โหลดรูปไม่ได้'
                    : member.avatarUrl
                      ? 'กำลังโหลดรูป'
                      : 'ไม่มีรูปสมาชิก'
              "
              ><span class="initial" v-if="!photoReady">{{
                memberInitial
              }}</span
              ><img
                v-if="member.avatarUrl && !photoFailed"
                :key="member.avatarUrl"
                :src="member.avatarUrl"
                alt=""
                decoding="async"
                :class="{ shown: photoReady }"
                @load="photoReady = true"
                @error="
                  photoFailed = true;
                  photoReady = false;
                "
            /></span>
          </div>
          <div class="intro">
            <div class="eyebrow">LIVEMATCH / MEMBER</div>
            <h1 :class="{ long: member.name.length > 8 }">{{ member.name }}</h1>
            <div class="line">
              <b>{{ member.active === false ? "ปิดใช้งาน" : "ใช้งานอยู่" }}</b>
              ·
              {{
                member.memberType === "general"
                  ? "สมาชิกทั่วไป"
                  : member.memberType
              }}
            </div>
            <div class="mail">{{ member.email }}</div>
            <button
              class="edit"
              @click="openPanel('แก้ไขโปรไฟล์', null, $event)"
            >
              <Pencil /> แก้ไขโปรไฟล์
            </button>
          </div>
          <div class="stats">
            <div>
              <strong>{{ upcomingCount }}</strong
              >กำลังดำเนินการ
            </div>
            <div>
              <strong>{{ historyTotal("bookings") }}</strong
              >จองทั้งหมด
            </div>
          </div>
        </div>
      </section>
      <section v-if="first" class="sticky">
        <div class="slip">
          <div class="wrap">
            <i><Clock3 /></i>
            <div>
              <b
                >รอชำระ ·
                {{
                  first.items.length > 1
                    ? first.items.length + " รายการ"
                    : first.items[0].courtName
                }}</b
              ><small>{{
                first.items.length > 1
                  ? day(first.items[0].startAt) + " · ดูทั้งชุด"
                  : range(first.items[0])
              }}</small>
            </div>
            <b class="money">{{ price(first.total) }}</b>
            <div class="push"></div>
            <div class="timer">
              <small>เหลือเวลา</small
              ><strong>{{ remainingText(first) }}</strong>
            </div>
            <button
              class="action upload"
              @click="
                openPanel(
                  holds.length > 1 ? 'เลือกชุดการจอง' : 'ส่งสลิป',
                  first.items[0],
                  $event,
                )
              "
            >
              <Upload />ส่งสลิป{{
                holds.length > 1 ? " (" + holds.length + ")" : ""
              }}
            </button>
          </div>
        </div>
      </section>
      <section v-if="rank" class="rankBar">
        <div class="wrap">
          <div>
            <small class="eyebrow">RANK</small><strong>{{ rank.label }}</strong>
          </div>
          <div class="progress">
            <b>{{ rank.score }} คะแนน</b
            ><span v-if="rank.base"> · ระดับคะแนน {{ rank.base }}</span>
            <div class="track" aria-hidden="true">
              <div :style="{ width: rank.percent + '%' }"></div>
            </div>
            <span v-if="!rank.target">ถึงระดับคะแนนสูงสุดแล้ว</span>
            <span v-else-if="rank.gap === '0'"
              >ถึงเกณฑ์ {{ rank.target }} แล้ว · รอประเมิน</span
            >
            <span v-else
              >อีก <b>{{ rank.gap }}</b> คะแนนถึง {{ rank.target }}</span
            >
          </div>
        </div>
      </section>
      <p v-else-if="state.rank" class="wrap">ยังโหลดคะแนนแรงค์ไม่ได้</p>
      <div class="wrap journal" ref="journal" tabindex="-1">
        <div class="line">
          <div>
            <small class="eyebrow">ACTIVITY LOG</small>
            <h2>ประวัติของฉัน</h2>
          </div>
          <div class="push"></div>
          <button class="book" v-if="state.bookingToken" @click="goBooking">
            <Plus />จองสนาม
          </button>
        </div>
        <nav aria-label="ประวัติสมาชิก">
          <button
            v-for="(title, key) in tabs"
            :key="key"
            :aria-pressed="activeSection === key"
            @click="activeSection = key"
          >
            {{ title }} <small>{{ historyTotal(key) }}</small>
          </button>
        </nav>
        <p v-if="!rows.length" class="blank">
          {{
            state.loading
              ? "กำลังโหลด…"
              : "ยังไม่มีประวัติ" + tabs[activeSection]
          }}
        </p>
        <template v-if="activeSection === 'bookings'">
          <article
            v-for="b in rows"
            :key="b.id"
            class="inspect profile-booking-row"
          >
            <div class="date">
              <strong>{{ when(b.startAt, { day: "numeric" }) }}</strong
              >{{ when(b.startAt, { month: "short" }) }}
            </div>
            <div class="desc">
              <b>{{ b.courtName }}</b
              ><small>{{ time(b.startAt) }}–{{ time(b.endAt) }} น.</small>
            </div>
            <span class="state">{{
              statusText(expired(b) ? "expired" : b.status)
            }}</span
            ><strong class="amount">{{ price(b.totalPriceThb) }}</strong>
            <button
              class="go inspectRow"
              :aria-label="'ดูการจอง ' + b.courtName + ' ' + range(b)"
              @click="openPanel('รายละเอียดการจอง', b, $event)"
            >
              <ChevronRight />
            </button></article
        ></template>
        <template v-else-if="activeSection === 'payments'"
          ><article
            v-for="p in rows"
            :key="p.kind + p.id + p.createdAt"
            class="inspect"
          >
            <div class="date">{{ p.createdAt }}</div>
            <div class="desc">
              <b>{{ paymentTitle(p) }}</b
              ><small>{{ p.sessionName }}</small>
            </div>
            <span class="state">{{ statusText(p.status) }}</span
            ><strong class="amount">{{ price(p.amountThb) }}</strong
            ><button
              class="go inspectRow"
              :aria-label="'ดูบิล ' + paymentTitle(p) + ' ' + p.createdAt"
              @click="openPanel('รายละเอียดการชำระเงิน', p, $event)"
            >
              <ChevronRight />
            </button></article
        ></template>
        <template v-else
          ><article v-for="m in rows" :key="m.sessionName + m.matchId">
            <div class="date">เกม {{ m.matchId }}</div>
            <div class="desc">
              <b>{{ m.sessionName }}</b
              ><small
                >{{ m.startedAt }}–{{ m.endedAt }} · ลูกแบด
                {{ m.shuttles || 0 }} ลูก</small
              >
            </div>
            <span class="state">{{ statusText(m.status) }}</span
            ><strong class="amount">{{ m.court }}</strong>
          </article></template
        >
        <div
          v-if="historyTotalPages(activeSection) > 1"
          class="pager historyPager"
        >
          <button
            :disabled="historyPages[activeSection] <= 1 || state.loading"
            @click="
              loadHistoryPage(activeSection, historyPages[activeSection] - 1)
            "
          >
            ก่อนหน้า
          </button>
          <span
            >{{ historyPages[activeSection] }} /
            {{ historyTotalPages(activeSection) }}</span
          >
          <button
            :disabled="
              historyPages[activeSection] >= historyTotalPages(activeSection) ||
              state.loading
            "
            @click="
              loadHistoryPage(activeSection, historyPages[activeSection] + 1)
            "
          >
            ถัดไป
          </button>
        </div>
        <footer><em>LiveMatch</em></footer>
      </div>
    </main>
    <dialog
      ref="panel"
      @cancel.prevent="closePanel()"
      @click.self="closePanel()"
      :class="{ editor: mode === 'แก้ไขโปรไฟล์' }"
      aria-labelledby="profileTitle"
    >
      <div class="panel" v-if="mode && member">
        <div class="head">
          <h2 id="profileTitle">{{ mode }}</h2>
          <button aria-label="ปิด" @click="closePanel()"><X /></button>
        </div>
        <div class="body">
          <form
            v-if="mode === 'แก้ไขโปรไฟล์'"
            class="memberEdit"
            id="profileEdit"
            @submit.prevent="save"
          >
            <div class="line">
              <div class="thumb big">
                <span
                  class="face"
                  role="img"
                  :aria-label="
                    photoReady
                      ? 'รูปสมาชิก'
                      : photoFailed
                        ? 'โหลดรูปไม่ได้'
                        : member.avatarUrl
                          ? 'กำลังโหลดรูป'
                          : 'ไม่มีรูปสมาชิก'
                  "
                  ><span class="initial" v-if="!photoReady">{{
                    memberInitial
                  }}</span
                  ><img
                    v-if="member.avatarUrl && !photoFailed"
                    :key="member.avatarUrl"
                    :src="member.avatarUrl"
                    alt=""
                    decoding="async"
                    :class="{ shown: photoReady }"
                    @load="photoReady = true"
                    @error="
                      photoFailed = true;
                      photoReady = false;
                    "
                /></span>
              </div>
              <button
                type="button"
                class="link"
                :disabled="avatarUploading"
                @click="$refs.photo.click()"
              >
                {{ avatarUploading ? "กำลังอัปโหลด…" : "เปลี่ยนรูป" }}
              </button>
              <button
                type="button"
                v-if="member.avatarUrl"
                :disabled="avatarUploading"
                @click="deleteAvatar"
              >
                ลบรูป
              </button>
            </div>
            <input
              hidden
              type="file"
              ref="photo"
              accept="image/jpeg,image/png,image/webp"
              data-testid="profile-avatar-input"
              @change="uploadAvatar"
            /><small>JPEG, PNG หรือ WebP ไม่เกิน 5 MB · รูปเปลี่ยนทันที</small>
            <label class="memberField"
              >ชื่อสมาชิก <small>{{ profileNameLength }}/30</small
              ><input
                v-model="profileForm.name"
                required
                autocomplete="name"
                :maxlength="
                  profileNameChanged || profileNameLength <= 30 ? 30 : undefined
                "
            /></label>
            <p v-if="profileNameTooLong" role="alert">
              ชื่อสมาชิกต้องไม่เกิน 30 ตัวอักษร
            </p>
            <label class="memberField"
              >เบอร์โทร<input
                type="tel"
                autocomplete="tel"
                v-model="profileForm.phone"
                required
            /></label>
            <label
              >อีเมล (แก้ไขไม่ได้)<input :value="member.email" disabled
            /></label>
            <MemberPrivate
              :api-request="apiRequest"
              :url="'/api/profile/' + token + '/private'"
            />
            <p role="alert" v-if="saveError">{{ saveError }}</p>
            <p role="status" v-if="toastMessage">{{ toastMessage }}</p>
          </form>
          <template v-else-if="mode === 'รายละเอียดการจอง'"
            ><h2>{{ selected.courtName }}</h2>
            <p>{{ range(selected) }} น.</p>
            <div class="item">
              สถานะการจอง<b>{{
                statusText(expired(selected) ? "expired" : selected.status)
              }}</b>
            </div>
            <div class="item">
              ราคาช่วงนี้<b>{{ price(selected.totalPriceThb) }}</b>
            </div>
            <div class="item" v-if="group">
              เวลาส่งสลิปที่เหลือ<b>{{ remainingText(group) }} นาที</b>
            </div>
            <div v-if="group?.items.length > 1" class="item">
              รวมทั้งชุด {{ group.items.length }} รายการ<b>{{
                price(group.total)
              }}</b>
            </div>
            <div class="proof">
              รูปสลิป<small>ไม่มีภาพให้แสดง</small>
            </div></template
          >
          <template v-else-if="mode === 'รายละเอียดการชำระเงิน'">
            <h2>{{ paymentTitle(selected) }}</h2>
            <p>{{ selected.createdAt }} · {{ statusText(selected.status) }}</p>
            <div
              v-for="(item, i) in selected.detailItems"
              :key="i"
              class="item"
            >
              <div>
                {{ item.label || item.name }} × {{ item.quantity ?? 1 }}
                <p>{{ item.description }}</p>
              </div>
              <b>{{
                price(
                  item.amountSatang != null
                    ? item.amountSatang / 100
                    : item.amountThb || 0,
                )
              }}</b>
            </div>
            <p v-if="!selected.detailItems?.length">
              ไม่มีรายละเอียดรายการเพิ่มเติม
            </p>
            <div class="item">
              ยอดชำระรวม<b>{{ price(selected.amountThb) }}</b>
            </div></template
          >
          <template v-else-if="mode === 'เลือกชุดการจอง'"
            ><button
              class="expand"
              v-for="g in holds"
              :key="g.id"
              @click="openPanel('ส่งสลิป', g.items[0])"
            >
              <span
                ><span v-for="b in g.items" :key="b.id" class="slotLine"
                  >{{ b.courtName }} · {{ range(b) }}</span
                >{{ price(g.total) }} · เหลือ {{ remainingText(g) }} นาที</span
              ><ChevronRight />
            </button>
            <p v-if="!first">ไม่มีชุดที่ส่งสลิปได้แล้ว</p></template
          >
          <template v-else-if="mode === 'ส่งสลิป'">
            <template v-if="group"
              ><div class="item" v-for="b in group.items" :key="b.id">
                <div>
                  {{ b.courtName }}
                  <p>{{ range(b) }}</p>
                </div>
                <b>{{ price(b.totalPriceThb) }}</b>
              </div>
              <div class="item">
                ยอดรวม<b>{{ price(group.total) }}</b>
              </div>
              <h2>เหลือ {{ remainingText(group) }} นาที</h2>
              <input
                ref="file"
                type="file"
                hidden
                accept="image/jpeg,image/png,image/webp"
                @change="choose"
              /><button
                class="link"
                :disabled="!!uploadingId"
                @click="$refs.file.click()"
              >
                <ImagePlus />{{ slip ? "เปลี่ยนรูป" : "เลือกรูป" }}
              </button>
              <p>{{ slip?.name }}</p>
              <small>JPEG, PNG หรือ WebP ไม่เกิน 5 MB</small></template
            >
            <p v-else role="status">
              {{
                uploadingId
                  ? "กำลังตรวจสอบ…"
                  : expired(selected)
                    ? "หมดเวลาส่งสลิปแล้ว"
                    : "ไม่สามารถส่งสลิปรายการนี้ได้แล้ว"
              }}
            </p>
            <p v-if="slipError" role="alert">{{ slipError }}</p></template
          >
        </div>
        <div class="bottom" v-if="mode === 'แก้ไขโปรไฟล์'">
          <button @click="closePanel()">ยกเลิก</button
          ><button
            class="action"
            form="profileEdit"
            type="submit"
            :disabled="profileNameTooLong || saving || avatarUploading"
          >
            {{ saving ? "กำลังบันทึก…" : "บันทึกข้อมูล" }}
          </button>
        </div>
        <div class="bottom" v-else>
          <button @click="closePanel()">ปิด</button>
          <button
            class="action upload"
            v-if="mode === 'รายละเอียดการจอง' && group"
            @click="openPanel('ส่งสลิป', selected)"
          >
            <Upload />ไปส่งสลิป
          </button>
          <button
            class="action upload"
            v-if="mode === 'ส่งสลิป' && group"
            @click="send"
            :disabled="!slip || !!uploadingId"
          >
            <Upload />{{ uploadingId ? "กำลังส่ง…" : "ส่งสลิป" }}
          </button>
        </div>
      </div>
    </dialog>
  </div>
</template>
<style scoped src="./publicProfileRenew.css"></style>
