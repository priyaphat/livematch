<script setup>
import { computed, onMounted, onUnmounted, reactive, ref } from "vue";
import {
  ArrowLeft,
  CalendarDays,
  CreditCard,
  History,
  ImagePlus,
  LogOut,
  Moon,
  Save,
  Sun,
  Upload,
  UserRound,
  X,
} from "@lucide/vue";
import { statusText, statusTone } from "../statusDefinitions";
import { uploadCompressedProfileImage } from "../profileImage";

const props = defineProps(["apiRequest", "token", "theme"]);
const emit = defineEmits(["toggle-theme"]);
const state = reactive({
  member: null,
  bookingToken: "",
  bookings: [],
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
const saveStatus = ref("");
const uploadingId = ref("");
const uploadStatus = ref("");
const loggingOut = ref(false);
const avatarUploading = ref(false);
const toastMessage = ref("");
const paymentDetail = ref(null);
const originalMemberName = ref("");
const historyPages = reactive({ bookings: 1, payments: 1, matches: 1, pageSize: 10 });
let clock;
let toastTimer;
let refreshingExpired = false;
const upcomingCount = computed(() => Number(state.upcomingCount || 0));
const profileNameLength = computed(() => Array.from(String(state.member?.name || "").trim()).length);
const profileNameChanged = computed(() => String(state.member?.name || "").trim() !== originalMemberName.value.trim());
const profileNameTooLong = computed(() => profileNameChanged.value && profileNameLength.value > 30);

function handleSessionEnded(event) {
  state.member = null;
  state.bookings = [];
  state.payments = [];
  state.matches = [];
  state.error = event?.detail?.code === "session_reuse_detected"
    ? "ตรวจพบการใช้ Session ที่ผิดปกติ กรุณาเข้าสู่ระบบใหม่"
    : "Session หมดอายุ กรุณาเข้าสู่ระบบใหม่";
  showProfileToast(state.error);
}

function historyTotal(section) {
  return Number(state.pagination?.[section]?.total || 0);
}
function historyTotalPages(section) {
  const meta = state.pagination?.[section];
  return Math.max(1, Math.ceil(historyTotal(section) / Number(meta?.pageSize || historyPages.pageSize)));
}

async function load() {
  state.loading = true;
  try {
    const params = new URLSearchParams({
      bookingPage: historyPages.bookings,
      paymentPage: historyPages.payments,
      matchPage: historyPages.matches,
      pageSize: historyPages.pageSize,
    });
    const data = await props.apiRequest(`/api/profile/${props.token}?${params}`);
    Object.assign(state, data);
    originalMemberName.value = String(data.member?.name || "");
    if (data.serverNow) {
      state.clockOffsetMs = timestamp(data.serverNow) - Date.now();
      state.now = Date.now() + state.clockOffsetMs;
    }
  } catch (error) {
    state.error = error.message;
  } finally {
    state.loading = false;
  }
}
async function loadHistoryPage(section, page) {
  historyPages[section] = Math.max(1, Number(page) || 1);
  await load();
}
async function save() {
  saveStatus.value = "";
  if (profileNameTooLong.value) {
    state.error = "ชื่อสมาชิกต้องไม่เกิน 30 ตัวอักษร";
    return;
  }
  try {
    await props.apiRequest(`/api/profile/${props.token}`, {
      method: "PATCH",
      body: JSON.stringify({
        name: state.member.name,
        phone: state.member.phone,
      }),
    });
    saveStatus.value = "บันทึกข้อมูลแล้ว";
    await load();
  } catch (error) {
    state.error = error.message;
  }
}
async function uploadAvatar(event) {
  const file = event.target.files?.[0];
  event.target.value = "";
  if (!file || avatarUploading.value) return;
  avatarUploading.value = true;
  state.error = "";
  try {
    const result = await uploadCompressedProfileImage(props.apiRequest, `/api/profile/${props.token}/avatar`, file);
    state.member.avatarUrl = result.avatarUrl || "";
    showProfileToast("อัปเดตรูปโปรไฟล์แล้ว");
  } catch (error) {
    state.error = error.message || "อัปโหลดรูปโปรไฟล์ไม่สำเร็จ";
  } finally {
    avatarUploading.value = false;
  }
}
async function deleteAvatar() {
  if (!state.member?.avatarUrl || avatarUploading.value) return;
  avatarUploading.value = true;
  state.error = "";
  try {
    await props.apiRequest(`/api/profile/${props.token}/avatar`, { method: "DELETE" });
    state.member.avatarUrl = "";
    showProfileToast("ลบรูปโปรไฟล์แล้ว");
  } catch (error) {
    state.error = error.message || "ลบรูปโปรไฟล์ไม่สำเร็จ";
  } finally {
    avatarUploading.value = false;
  }
}
function goBooking() {
  if (state.bookingToken)
    window.location.assign(`/booking/${state.bookingToken}`);
}
async function logout() {
  if (loggingOut.value) return;
  loggingOut.value = true;
  state.error = "";
  try {
    await props.apiRequest("/api/public-auth/logout", { method: "POST" });
    window.location.assign(state.bookingToken ? `/booking/${state.bookingToken}` : "/");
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
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
}
function showProfileToast(message) {
  window.clearTimeout(toastTimer);
  toastMessage.value = message;
  toastTimer = window.setTimeout(() => { toastMessage.value = ""; }, 5000);
}
function uploadSlip(event, booking) {
  const file = event.target.files?.[0];
  event.target.value = "";
  if (!file) return;
  if (
    !["image/jpeg", "image/png", "image/webp"].includes(file.type) ||
    file.size > 5 * 1024 * 1024
  ) {
    state.error = "รองรับสลิป JPEG, PNG หรือ WebP ขนาดไม่เกิน 5 MB";
    return;
  }
  uploadingId.value = booking.id;
  uploadStatus.value = "";
  const reader = new FileReader();
  reader.onload = async () => {
    try {
      await props.apiRequest(
        `/api/public-booking/${state.bookingToken}/slip/${booking.id}`,
        { method: "POST", body: JSON.stringify({ slipData: reader.result }) },
      );
      uploadStatus.value = "อัปโหลดสลิปแล้ว รอผู้ดูแลตรวจสอบ";
      await load();
    } catch (error) {
      showProfileToast(error.message || "อัปโหลดสลิปไม่สำเร็จ กรุณาตรวจสอบสถานะการจอง");
      await load();
    } finally {
      uploadingId.value = "";
    }
  };
  reader.readAsDataURL(file);
}
onMounted(async () => {
  window.addEventListener("livematch:session-ended", handleSessionEnded);
  await load();
  clock = window.setInterval(async () => {
    state.now = Date.now() + state.clockOffsetMs;
    const expired = state.bookings.some(
      (booking) =>
        booking.status === "hold" &&
        booking.holdExpiresAt &&
        timestamp(booking.holdExpiresAt) <= state.now,
    );
    if (expired && !refreshingExpired) {
      refreshingExpired = true;
      await load();
      refreshingExpired = false;
    }
  }, 1000);
});
onUnmounted(() => {
  window.removeEventListener("livematch:session-ended", handleSessionEnded);
  window.clearInterval(clock);
  window.clearTimeout(toastTimer);
});
</script>

<template>
  <main class="profile-shell">
    <div v-if="toastMessage" class="booking-toast booking-toast--error" role="alert">
      <X class="h-4 w-4" /><span>{{ toastMessage }}</span>
      <button aria-label="ปิดข้อความ" @click="toastMessage = ''">×</button>
    </div>
    <header class="profile-header">
      <div class="flex items-center gap-3">
        <button
          class="booking-icon-button"
          aria-label="กลับ"
          @click="history.back()"
        >
          <ArrowLeft class="h-5 w-5" />
        </button>
        <div>
          <p
            class="text-xs font-black uppercase tracking-[0.16em] text-court-700"
          >
            โปรไฟล์ LiveMatch
          </p>
          <h1 class="text-xl font-black sm:text-2xl">ข้อมูลสมาชิกและประวัติ</h1>
        </div>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button
          class="booking-icon-button"
          :aria-label="props.theme === 'dark' ? 'ใช้โหมดสว่าง' : 'ใช้โหมดมืด'"
          :title="props.theme === 'dark' ? 'Light mode' : 'Dark mode'"
          @click="emit('toggle-theme')"
        >
          <Sun v-if="props.theme === 'dark'" class="h-4 w-4" />
          <Moon v-else class="h-4 w-4" />
        </button>
        <template v-if="state.member">
        <span
          class="rounded-full bg-court-50 px-3 py-1.5 text-sm font-black text-court-700"
          >{{
            state.member.active === false ? "ปิดใช้งาน" : "สมาชิกที่ใช้งานอยู่"
          }}</span
        >
        <button
          v-if="state.bookingToken"
          class="booking-primary-button h-11"
          @click="goBooking"
        >
          <CalendarDays class="h-4 w-4" />จองสนาม
        </button>
        <button
          class="booking-secondary-button h-11"
          :disabled="loggingOut"
          @click="logout"
        >
          <LogOut class="h-4 w-4" />{{ loggingOut ? "กำลังออกจากระบบ" : "ออกจากระบบ" }}
        </button>
        </template>
      </div>
    </header>
    <p
      v-if="state.error"
      class="rounded-xl bg-red-50 p-3 font-bold text-red-700"
    >
      {{ state.error }}
    </p>

    <template v-if="state.member">
      <section class="profile-overview">
        <div class="profile-avatar overflow-hidden">
          <img v-if="state.member.avatarUrl" :src="state.member.avatarUrl" :alt="`รูปโปรไฟล์ ${state.member.name}`" class="h-full w-full object-cover" />
          <UserRound v-else class="h-8 w-8" />
        </div>
        <div class="min-w-0">
          <h2 class="truncate text-2xl font-black">{{ state.member.name }}</h2>
          <p class="truncate text-sm text-stone-500">
            {{ state.member.email }}
          </p>
        </div>
        <div class="profile-stat">
          <strong>{{ upcomingCount }}</strong
          ><span>รายการที่กำลังดำเนินการ</span>
        </div>
        <div class="profile-stat">
          <strong>{{ historyTotal("bookings") }}</strong
          ><span>ประวัติการจองทั้งหมด</span>
        </div>
      </section>

      <div class="profile-layout">
        <aside class="profile-editor">
          <div>
            <p
              class="text-xs font-black uppercase tracking-[0.14em] text-court-700"
            >
              Personal details
            </p>
            <h2 class="mt-1 text-lg font-black">ข้อมูลพื้นฐาน</h2>
          </div>
          <div class="mt-5 grid gap-4">
            <div class="rounded-xl border border-stone-200 p-3">
              <div class="flex items-center gap-3">
                <div class="grid h-16 w-16 shrink-0 place-items-center overflow-hidden rounded-full bg-court-500/10 text-court-700">
                  <img v-if="state.member.avatarUrl" :src="state.member.avatarUrl" alt="รูปโปรไฟล์" class="h-full w-full object-cover" />
                  <UserRound v-else class="h-7 w-7" />
                </div>
                <div class="min-w-0 flex-1">
                  <b class="block">รูปโปรไฟล์</b>
                  <p class="text-xs text-stone-500">JPEG, PNG หรือ WebP ไม่เกิน 5 MB · ระบบจะบีบเหลือไม่เกิน 720px</p>
                  <div class="mt-2 flex flex-wrap gap-2">
                    <label class="inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-lg bg-court-500 px-3 text-sm font-black text-white" :class="avatarUploading && 'pointer-events-none opacity-60'">
                      <ImagePlus class="h-4 w-4" />{{ avatarUploading ? 'กำลังบีบรูป...' : 'เลือกรูป' }}
                      <input class="sr-only" type="file" accept="image/jpeg,image/png,image/webp" :disabled="avatarUploading" data-testid="profile-avatar-input" @change="uploadAvatar" />
                    </label>
                    <button v-if="state.member.avatarUrl" type="button" class="h-9 rounded-lg border border-red-200 px-3 text-sm font-black text-red-700" :disabled="avatarUploading" @click="deleteAvatar">ลบรูป</button>
                  </div>
                </div>
              </div>
            </div>
            <label class="booking-field"
              ><span class="flex justify-between"><span>ชื่อ</span><small :class="profileNameTooLong ? 'text-red-600' : 'text-stone-500'">{{ profileNameLength }}/30</small></span><input v-model="state.member.name" :maxlength="profileNameChanged || profileNameLength <= 30 ? 30 : undefined"
            /><small :class="profileNameTooLong ? 'text-red-600' : 'text-stone-500'">{{ profileNameTooLong ? 'ชื่อสมาชิกต้องไม่เกิน 30 ตัวอักษร' : 'จำกัด 30 ตัวอักษรเมื่อเปลี่ยนชื่อ' }}</small></label>
            <label class="booking-field"
              ><span>เบอร์โทร</span
              ><input v-model="state.member.phone" inputmode="tel"
            /></label>
            <label class="booking-field"
              ><span>อีเมล (แก้ไขไม่ได้)</span
              ><input :value="state.member.email" disabled
            /></label>
          </div>
          <p v-if="saveStatus" class="mt-3 text-sm font-bold text-court-700">
            {{ saveStatus }}
          </p>
          <button class="booking-primary-button mt-5 h-12 w-full disabled:cursor-not-allowed disabled:opacity-50" :disabled="profileNameTooLong" @click="save">
            <Save class="h-4 w-4" />บันทึกข้อมูล
          </button>
        </aside>

        <section class="profile-activity">
          <nav class="profile-tabs" aria-label="ประวัติสมาชิก">
            <button
              :class="activeSection === 'bookings' && 'is-active'"
              @click="activeSection = 'bookings'"
            >
              <CalendarDays class="h-4 w-4" />การจอง
              <span>{{ historyTotal("bookings") }}</span>
            </button>
            <button
              :class="activeSection === 'payments' && 'is-active'"
              @click="activeSection = 'payments'"
            >
              <CreditCard class="h-4 w-4" />การชำระเงิน
              <span>{{ historyTotal("payments") }}</span>
            </button>
            <button
              :class="activeSection === 'matches' && 'is-active'"
              @click="activeSection = 'matches'"
            >
              <History class="h-4 w-4" />ประวัติการแข่งขัน
              <span>{{ historyTotal("matches") }}</span>
            </button>
          </nav>

          <div v-if="activeSection === 'bookings'" class="profile-list">
            <p
              v-if="uploadStatus"
              class="m-3 rounded-xl bg-court-50 p-3 text-sm font-black text-court-700"
            >
              {{ uploadStatus }}
            </p>
            <article
              v-for="booking in state.bookings"
              :key="booking.id"
              class="profile-list-row profile-booking-row"
            >
              <div class="profile-row-icon">
                <CalendarDays class="h-5 w-5" />
              </div>
              <div class="min-w-0">
                <p class="font-black">{{ booking.courtName }}</p>
                <p class="mt-1 text-sm text-stone-500">
                  {{ new Date(booking.startAt).toLocaleString("th-TH") }}–{{
                    new Date(booking.endAt).toLocaleTimeString("th-TH", {
                      hour: "2-digit",
                      minute: "2-digit",
                    })
                  }}
                </p>
              </div>
              <div class="profile-booking-actions text-right">
                <span class="profile-status" :data-tone="statusTone(booking.status)">{{
                  statusText(booking.status)
                }}</span>
                <p class="mt-2 font-black">฿{{ booking.totalPriceThb }}</p>
                <p
                  v-if="booking.status === 'hold' && booking.holdExpiresAt"
                  class="mt-1 text-xs font-black text-amber-600"
                >
                  เหลือ {{ remainingText(booking) }} นาที
                </p>
                <label
                  v-if="booking.status === 'hold' && state.bookingToken"
                  class="mt-2 inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-lg bg-court-500 px-3 text-xs font-black text-white"
                  :class="uploadingId === booking.id && 'pointer-events-none opacity-60'"
                >
                  <Upload class="h-3.5 w-3.5" />
                  {{ uploadingId === booking.id ? "กำลังอัปโหลด" : "อัปโหลดสลิป" }}
                  <input
                    type="file"
                    accept="image/jpeg,image/png,image/webp"
                    class="hidden"
                    @change="uploadSlip($event, booking)"
                  />
                </label>
              </div>
            </article>
            <p v-if="!state.bookings.length" class="profile-empty">
              ยังไม่มีประวัติการจอง
            </p>
            <div v-if="historyTotal('bookings') > historyPages.pageSize" class="profile-pager">
              <button :disabled="historyPages.bookings <= 1 || state.loading" @click="loadHistoryPage('bookings', historyPages.bookings - 1)">ก่อนหน้า</button>
              <span>หน้า {{ historyPages.bookings }} / {{ historyTotalPages('bookings') }}</span>
              <button :disabled="historyPages.bookings >= historyTotalPages('bookings') || state.loading" @click="loadHistoryPage('bookings', historyPages.bookings + 1)">ถัดไป</button>
            </div>
          </div>

          <div v-else-if="activeSection === 'payments'" class="profile-list">
            <article
              v-for="payment in state.payments"
              :key="`${payment.kind}-${payment.id}-${payment.createdAt}`"
              class="profile-list-row"
            >
              <div class="profile-row-icon"><CreditCard class="h-5 w-5" /></div>
              <div>
                <p class="font-black">
                  {{
                    payment.kind === "booking" ? "ค่าจองสนาม" : payment.kind.startsWith("pos") ? "สินค้า POS" : "ค่าเล่น Match"
                  }}
                </p>
                <p class="mt-1 text-sm text-stone-500">
                  {{ payment.createdAt }}
                </p>
              </div>
              <div class="text-right">
                <span class="profile-status" :data-tone="statusTone(payment.status)">{{
                  statusText(payment.status)
                }}</span>
                <p class="mt-2 font-black">฿{{ payment.amountThb }}</p>
				<button type="button" class="mt-2 rounded-lg border px-2.5 py-1.5 text-xs font-black dark:border-stone-600" @click="paymentDetail=payment">ดูเพิ่มเติม</button>
              </div>
            </article>
            <p v-if="!state.payments.length" class="profile-empty">
              ยังไม่มีรายการชำระเงิน
            </p>
            <div v-if="historyTotal('payments') > historyPages.pageSize" class="profile-pager">
              <button :disabled="historyPages.payments <= 1 || state.loading" @click="loadHistoryPage('payments', historyPages.payments - 1)">ก่อนหน้า</button>
              <span>หน้า {{ historyPages.payments }} / {{ historyTotalPages('payments') }}</span>
              <button :disabled="historyPages.payments >= historyTotalPages('payments') || state.loading" @click="loadHistoryPage('payments', historyPages.payments + 1)">ถัดไป</button>
            </div>
          </div>

          <div v-else class="profile-list">
            <article
              v-for="match in state.matches"
              :key="`${match.sessionName}-${match.matchId}`"
              class="profile-list-row"
            >
              <div class="profile-row-icon"><History class="h-5 w-5" /></div>
              <div>
                <p class="font-black">
                  {{ match.sessionName }} · เกม {{ match.matchId }}
                </p>
                <p class="mt-1 text-sm text-stone-500">
				  {{ match.startedAt }}–{{ match.endedAt }} · ลูกแบด {{ match.shuttles || 0 }} ลูก
                </p>
              </div>
              <div class="text-right">
                <span class="profile-status" :data-tone="statusTone(match.status)">{{ statusText(match.status) }}</span>
                <p class="mt-2 font-black">{{ match.court }}</p>
              </div>
            </article>
            <p v-if="!state.matches.length" class="profile-empty">
              ยังไม่มีประวัติการแข่งขันที่เชื่อมสมาชิก
            </p>
            <div v-if="historyTotal('matches') > historyPages.pageSize" class="profile-pager">
              <button :disabled="historyPages.matches <= 1 || state.loading" @click="loadHistoryPage('matches', historyPages.matches - 1)">ก่อนหน้า</button>
              <span>หน้า {{ historyPages.matches }} / {{ historyTotalPages('matches') }}</span>
              <button :disabled="historyPages.matches >= historyTotalPages('matches') || state.loading" @click="loadHistoryPage('matches', historyPages.matches + 1)">ถัดไป</button>
            </div>
          </div>
        </section>
      </div>
    </template>
	<div v-if="paymentDetail" class="fixed inset-0 z-[80] grid place-items-end bg-black/60 p-3 sm:place-items-center" role="dialog" aria-modal="true" aria-label="รายละเอียดการชำระเงิน" @click.self="paymentDetail=null">
	  <section class="max-h-[88dvh] w-full max-w-lg overflow-y-auto rounded-2xl bg-white p-4 shadow-2xl dark:bg-stone-900">
		<div class="flex items-start justify-between gap-3"><div><p class="text-sm font-black text-court-700">รายละเอียดการชำระเงิน</p><h2 class="text-xl font-black">{{ paymentDetail.kind==='booking'?'ค่าจองสนาม':paymentDetail.kind.startsWith('pos')?'สินค้า POS':'ค่าแข่งขัน' }}</h2></div><button aria-label="ปิด" @click="paymentDetail=null"><X class="h-5 w-5" /></button></div>
		<div class="mt-4 divide-y rounded-xl border dark:border-stone-700 dark:divide-stone-700">
		  <div v-for="(item,index) in paymentDetail.detailItems || []" :key="index" class="grid grid-cols-[1fr_auto] gap-3 p-3 text-sm"><div><p class="font-black">{{ item.label || item.name || '-' }}</p><p v-if="item.description" class="mt-1 text-xs text-stone-500">{{ item.description }}</p><p class="mt-1 text-xs text-stone-500">จำนวน {{ item.quantity || 1 }}</p></div><b>฿{{ (Number(item.amountSatang || item.amountThb*100 || 0)/100).toLocaleString('th-TH',{minimumFractionDigits:2}) }}</b></div>
		  <p v-if="!paymentDetail.detailItems?.length" class="p-5 text-center text-sm font-bold text-stone-500">ไม่มีรายละเอียดรายการเพิ่มเติม</p>
		</div>
		<div class="mt-4 flex items-center justify-between rounded-xl bg-paper-100 p-3 dark:bg-stone-800"><b>ยอดชำระรวม</b><b class="text-lg text-court-700">฿{{ Number(paymentDetail.amountThb || 0).toLocaleString('th-TH') }}</b></div>
	  </section>
	</div>
  </main>
</template>
