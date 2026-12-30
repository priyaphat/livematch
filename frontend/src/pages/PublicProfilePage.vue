<script setup>
import MemberPrivate from '../components/MemberPrivate.vue'
import { computed, onMounted, onUnmounted, reactive, ref } from "vue";
import {
  ArrowLeft,
  CalendarDays,
  CreditCard,
  History,
  ImagePlus,
  LogOut,
  Mail,
  Moon,
  Phone,
  RefreshCw,
  Save,
  Sun,
  Upload,
  UserRound,
  X,
} from "@lucide/vue";
import { statusText, statusTone } from "../statusDefinitions";
import { uploadCompressedProfileImage } from "../profileImage";
import { compressBookingSlip } from "../imageCompression";
import "./publicProfileRenew.css";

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
const saveError = ref("");
const saving = ref(false);
const profileForm = reactive({ name: "", phone: "" });
const uploadingId = ref("");
const uploadStatus = ref("");
const loggingOut = ref(false);
const avatarUploading = ref(false);
const toastMessage = ref("");
const toastTone = ref("error");
const paymentDetail = ref(null);
const originalMemberName = ref("");
const originalMemberPhone = ref("");
const historyPages = reactive({ bookings: 1, payments: 1, matches: 1, pageSize: 10 });
let clock;
let toastTimer;
let refreshingExpired = false;
const upcomingCount = computed(() => Number(state.upcomingCount || 0));
const profileNameLength = computed(() => Array.from(profileForm.name.trim()).length);
const profileNameChanged = computed(() => profileForm.name.trim() !== originalMemberName.value.trim());
const profileNameTooLong = computed(() => profileNameChanged.value && profileNameLength.value > 30);
const profileChanged = computed(() => profileNameChanged.value || profileForm.phone !== originalMemberPhone.value);
const memberInitial = computed(() => Array.from(String(state.member?.name || "").trim())[0] || "");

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

async function load(resetForm = false) {
  state.loading = true;
  state.error = "";
  try {
    const params = new URLSearchParams({
      bookingPage: historyPages.bookings,
      paymentPage: historyPages.payments,
      matchPage: historyPages.matches,
      pageSize: historyPages.pageSize,
    });
    const data = await props.apiRequest(`/api/profile/${props.token}?${params}`);
    const shouldReset = resetForm || !state.member || state.member.id !== data.member?.id || !profileChanged.value;
    Object.assign(state, data);
    originalMemberName.value = String(data.member?.name || "");
    originalMemberPhone.value = String(data.member?.phone || "");
    if (shouldReset) resetProfileForm();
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
function resetProfileForm() {
  profileForm.name = originalMemberName.value;
  profileForm.phone = originalMemberPhone.value;
  saveError.value = "";
  saveStatus.value = "";
}
async function loadHistoryPage(section, page) {
  historyPages[section] = Math.max(1, Number(page) || 1);
  await load();
}
async function save() {
  if (saving.value) return;
  saveStatus.value = "";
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
    saveStatus.value = "บันทึกข้อมูลแล้ว";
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
    const result = await uploadCompressedProfileImage(props.apiRequest, `/api/profile/${props.token}/avatar`, file);
    state.member.avatarUrl = result.avatarUrl || "";
    showProfileToast("อัปเดตรูปโปรไฟล์แล้ว", "success");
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
    showProfileToast("ลบรูปโปรไฟล์แล้ว", "success");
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
function showProfileToast(message, tone = "error") {
  window.clearTimeout(toastTimer);
  toastTone.value = tone;
  toastMessage.value = message;
  toastTimer = window.setTimeout(() => { toastMessage.value = ""; }, 5000);
}
async function uploadSlip(event, booking) {
  const file = event.target.files?.[0];
  event.target.value = "";
  if (!file || uploadingId.value) return;
  uploadingId.value = booking.id;
  uploadStatus.value = "";
  try {
    const compressed = await compressBookingSlip(file);
    const form = new FormData();
    form.append("slip", compressed, compressed.name);
    const result = await props.apiRequest(
      `/api/public-booking/${state.bookingToken}/slip/${booking.id}`,
      { method: "POST", body: form },
    );
    uploadStatus.value = result.status === "confirmed"
      ? "ชำระเงินผ่านและยืนยันการจองแล้ว"
      : "อัปโหลดสลิปแล้ว รอผู้ดูแลตรวจสอบ";
    await load();
  } catch (error) {
    showProfileToast(error.message || "อัปโหลดสลิปไม่สำเร็จ กรุณาตรวจสอบสถานะการจอง");
    await load();
  } finally {
    uploadingId.value = "";
  }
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
  <div class="public-renew-stage profile-stage">
  <main class="profile-shell profile-renew">
    <div v-if="toastMessage" class="booking-toast" :class="`booking-toast--${toastTone}`" :role="toastTone === 'error' ? 'alert' : 'status'">
      <span>{{ toastMessage }}</span><button aria-label="ปิดข้อความ" @click="toastMessage = ''"><X class="h-4 w-4" /></button>
    </div>
    <header class="profile-header">
      <div class="profile-heading">
        <button class="booking-icon-button" aria-label="กลับ" @click="goBack"><ArrowLeft class="h-5 w-5" /></button>
        <div class="min-w-0">
          <p class="profile-caption">LiveMatch / สมาชิก</p>
          <h1>โปรไฟล์สมาชิก</h1>
        </div>
      </div>
      <div class="profile-header-actions">
        <button class="booking-icon-button" :aria-label="props.theme === 'dark' ? 'ใช้โหมดสว่าง' : 'ใช้โหมดมืด'" @click="emit('toggle-theme')">
          <Sun v-if="props.theme === 'dark'" class="h-4 w-4" /><Moon v-else class="h-4 w-4" />
        </button>
        <template v-if="state.member">
          <button v-if="state.bookingToken" class="booking-primary-button" @click="goBooking"><CalendarDays class="h-4 w-4" /><span>จองสนาม</span></button>
          <button class="booking-secondary-button" :disabled="loggingOut" @click="logout"><LogOut class="h-4 w-4" /><span>{{ loggingOut ? 'กำลังออกจากระบบ' : 'ออกจากระบบ' }}</span></button>
        </template>
      </div>
    </header>
    <p v-if="state.error" class="profile-alert" role="alert">{{ state.error }}</p>
    <div v-if="state.loading && !state.member" class="profile-loading" role="status"><RefreshCw class="h-5 w-5 animate-spin" />กำลังโหลดข้อมูลสมาชิก</div>

    <template v-if="state.member">
      <section class="profile-overview" aria-label="ภาพรวมสมาชิก">
        <div class="profile-identity profile-court-pattern">
          <div class="profile-avatar">
            <img v-if="state.member.avatarUrl" :src="state.member.avatarUrl" :alt="`รูปโปรไฟล์ ${state.member.name}`" class="h-full w-full object-cover" />
            <span v-else-if="memberInitial">{{ memberInitial }}</span><UserRound v-else class="h-8 w-8" />
          </div>
          <div class="min-w-0">
            <span class="profile-member-status" :data-inactive="state.member.active === false"><i></i>{{ state.member.active === false ? 'ปิดใช้งาน' : 'สมาชิกที่ใช้งานอยู่' }}</span>
            <h2>{{ state.member.name }}</h2>
            <p>{{ state.member.email }}</p>
          </div>
        </div>
        <div class="profile-stat profile-stat-accent profile-court-pattern">
          <CalendarDays class="profile-stat-icon" /><span>รายการที่กำลังดำเนินการ</span><strong>{{ upcomingCount }}</strong>
        </div>
        <div class="profile-stat">
          <History class="profile-stat-icon" /><span>ประวัติการจองทั้งหมด</span><strong>{{ historyTotal('bookings') }}</strong>
        </div>
      </section>

      <div class="profile-layout">
        <form class="profile-editor" @submit.prevent="save">
          <div class="profile-section-heading">
            <div class="profile-section-icon"><UserRound class="h-5 w-5" /></div>
            <div><h2>ข้อมูลพื้นฐาน</h2><p>จัดการข้อมูลติดต่อและรูปโปรไฟล์</p></div>
          </div>
          <div class="profile-form-fields">
            <div class="profile-image-field">
              <div class="profile-image-preview">
                <img v-if="state.member.avatarUrl" :src="state.member.avatarUrl" alt="รูปโปรไฟล์" class="h-full w-full object-cover" />
                <UserRound v-else class="h-6 w-6" />
              </div>
              <div class="min-w-0">
                <b>รูปโปรไฟล์</b><p>JPEG, PNG หรือ WebP · ไม่เกิน 5 MB</p>
                <div class="profile-image-actions">
                  <label class="profile-outline-action cursor-pointer" :class="avatarUploading && 'pointer-events-none opacity-60'">
                    <ImagePlus class="h-4 w-4" />{{ avatarUploading ? 'กำลังอัปโหลด...' : 'เลือกรูป' }}
                    <input class="sr-only" type="file" accept="image/jpeg,image/png,image/webp" :disabled="avatarUploading" data-testid="profile-avatar-input" @change="uploadAvatar" />
                  </label>
                  <button v-if="state.member.avatarUrl" type="button" class="profile-outline-action profile-danger-action" :disabled="avatarUploading" @click="deleteAvatar">ลบรูป</button>
                </div>
              </div>
            </div>
            <label class="booking-field">
              <span class="profile-field-label"><span>ชื่อสมาชิก</span><small :class="profileNameTooLong ? 'profile-invalid' : ''">{{ profileNameLength }}/30</small></span>
              <div class="profile-input-wrap"><UserRound class="h-4 w-4" /><input v-model="profileForm.name" autocomplete="name" placeholder="กรอกชื่อสมาชิก" required :maxlength="profileNameChanged || profileNameLength <= 30 ? 30 : undefined" :aria-invalid="profileNameTooLong" /></div>
              <small :class="profileNameTooLong ? 'profile-invalid' : ''">{{ profileNameTooLong ? 'ชื่อสมาชิกต้องไม่เกิน 30 ตัวอักษร' : 'จำกัด 30 ตัวอักษรเมื่อเปลี่ยนชื่อ' }}</small>
            </label>
            <label class="booking-field">
              <span>เบอร์โทร</span>
              <div class="profile-input-wrap"><Phone class="h-4 w-4" /><input v-model="profileForm.phone" type="tel" inputmode="tel" autocomplete="tel" placeholder="08x-xxx-xxxx" required /></div>
            </label>
            <label class="booking-field">
              <span>อีเมล (แก้ไขไม่ได้)</span>
              <div class="profile-input-wrap profile-input-readonly"><Mail class="h-4 w-4" /><input :value="state.member.email" type="email" disabled /></div>
              <small>อีเมลจากบัญชีที่ใช้เข้าสู่ระบบ</small>
            </label>
          </div>
          <p v-if="saveError" class="profile-alert" role="alert">{{ saveError }}</p>
          <p v-if="saveStatus" class="profile-save-status" role="status">{{ saveStatus }}</p>
          <MemberPrivate :api-request="apiRequest" :url="`/api/profile/${token}/private`" />
          <div class="profile-form-actions">
            <button class="profile-outline-action" type="button" :disabled="!profileChanged || saving" @click="resetProfileForm">ยกเลิก</button>
            <button class="booking-primary-button" type="submit" :disabled="profileNameTooLong || saving"><RefreshCw v-if="saving" class="h-4 w-4 animate-spin" /><Save v-else class="h-4 w-4" />{{ saving ? 'กำลังบันทึก...' : 'บันทึกข้อมูล' }}</button>
          </div>
        </form>
        <section class="profile-activity">
          <div class="profile-section-heading">
            <div class="profile-section-icon"><History class="h-5 w-5" /></div><div><h2>ประวัติของฉัน</h2><p>การจองสนาม การชำระเงิน และการแข่งขัน</p></div>
          </div>
          <nav class="profile-tabs" aria-label="ประวัติสมาชิก">
            <button
              :class="activeSection === 'bookings' && 'is-active'" :aria-pressed="activeSection === 'bookings'"
              @click="activeSection = 'bookings'"
            >
              <CalendarDays class="h-4 w-4" />การจอง
              <span>{{ historyTotal("bookings") }}</span>
            </button>
            <button
              :class="activeSection === 'payments' && 'is-active'" :aria-pressed="activeSection === 'payments'"
              @click="activeSection = 'payments'"
            >
              <CreditCard class="h-4 w-4" />การชำระเงิน
              <span>{{ historyTotal("payments") }}</span>
            </button>
            <button
              :class="activeSection === 'matches' && 'is-active'" :aria-pressed="activeSection === 'matches'"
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
                    :disabled="Boolean(uploadingId)"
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
	  <section class="profile-payment-detail max-h-[88dvh] w-full max-w-lg overflow-y-auto">
		<div class="flex items-start justify-between gap-3"><div><p class="text-sm font-black text-court-700">รายละเอียดการชำระเงิน</p><h2 class="text-xl font-black">{{ paymentDetail.kind==='booking'?'ค่าจองสนาม':paymentDetail.kind.startsWith('pos')?'สินค้า POS':'ค่าแข่งขัน' }}</h2></div><button aria-label="ปิด" @click="paymentDetail=null"><X class="h-5 w-5" /></button></div>
		<div class="mt-4 divide-y rounded-xl border dark:border-stone-700 dark:divide-stone-700">
		  <div v-for="(item,index) in paymentDetail.detailItems || []" :key="index" class="grid grid-cols-[1fr_auto] gap-3 p-3 text-sm"><div><p class="font-black">{{ item.label || item.name || '-' }}</p><p v-if="item.description" class="mt-1 text-xs text-stone-500">{{ item.description }}</p><p class="mt-1 text-xs text-stone-500">จำนวน {{ item.quantity || 1 }}</p></div><b>฿{{ (Number(item.amountSatang || item.amountThb*100 || 0)/100).toLocaleString('th-TH',{minimumFractionDigits:2}) }}</b></div>
		  <p v-if="!paymentDetail.detailItems?.length" class="p-5 text-center text-sm font-bold text-stone-500">ไม่มีรายละเอียดรายการเพิ่มเติม</p>
		</div>
		<div class="profile-payment-total mt-4 flex items-center justify-between rounded-lg p-3"><b>ยอดชำระรวม</b><b class="text-lg text-court-700">฿{{ Number(paymentDetail.amountThb || 0).toLocaleString('th-TH') }}</b></div>
	  </section>
	</div>
  </main>
  </div>
</template>
