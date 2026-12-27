<script setup>
import { computed, ref } from 'vue'
import { Activity, CheckCircle2, Coins, Eye, ImagePlus, Link, Lock, MessageCircleWarning, ReceiptText, RefreshCw, RotateCcw, Save, Search, Send, Settings, Trash2, Upload, Users, X, XCircle } from '@lucide/vue'

const props = defineProps([
  'forms',
  'ui',
  'backoffice',
  'loadBackoffice',
  'selectBackofficeTab',
  'selectBackofficeOverviewTab',
  'loadBackofficeAdmins',
  'mutateAdminAccount',
  'loadBackofficeAdminOptions',
  'loadBackofficeCoinOrders',
  'loadBackofficeCoinLedger',
  'loadBackofficeActivityLogs',
  'applyBackofficeActivityFilters',
  'changeBackofficeActivityUser',
  'loadBackofficeSlipOKLogs',
  'applyBackofficeSlipOKLogFilters',
  'loadBackofficeSupportIssues',
  'applyBackofficeSupportFilters',
  'openBackofficeSupportIssue',
  'saveBackofficeSupportIssue',
  'openBackofficeAdminDetail',
  'loadBackofficeAdminSlipOKUsage',
  'loadBackofficeAdminDetailPage',
  'deleteBackofficeAdminSession',
  'saveBackofficeAdminDiscount',
  'saveBackofficeAdminFeatures',
  'saveBackofficeAdminSubscription',
  'cancelBackofficeAdminSubscription',
  'saveBackofficeSettings',
  'saveBackofficeCoinShop',
  'setupBackofficeTelegramWebhook',
  'refreshBackofficeSlipOKQuota',
  'addBackofficeCoinPackage',
  'removeBackofficeCoinPackage',
  'addBackofficeSubscriptionPackage',
  'removeBackofficeSubscriptionPackage',
  'adjustBackofficeCoins',
  'reviewBackofficeCoinOrder',
  'resendBackofficeCoinOrderTelegram',
  'handleBackofficeQrFile',
  'coinOrderStatusText',
  'coinOrderStatusClass'
])

const accountModal = ref(null)
const accountBusy = ref(false)
const accountError = ref('')
function openAccount(user = null, deleting = false) {
  accountError.value = ''
  accountModal.value = { id: user?.id || '', name: user?.name || '', email: user?.email || '', phone: user?.phone || '', password: '', deleting, confirmation: '' }
}
async function submitAccount() {
  accountBusy.value = true
  accountError.value = ''
  try {
    await props.mutateAdminAccount(accountModal.value)
    accountModal.value = null
    await props.loadBackofficeAdmins(1)
  } catch (err) { accountError.value = err.message || 'บันทึกไม่สำเร็จ' }
  finally { accountBusy.value = false }
}
const summary = computed(() => props.forms.backofficeSummary || {})
const users = computed(() => summary.value.users || [])
const ledger = computed(() => summary.value.coinLedger || [])
const orders = computed(() => summary.value.coinPurchaseOrders || [])
const logs = computed(() => summary.value.activityLogs || [])
const ordersPagination = computed(() => props.forms.backofficeOrdersPagination || { page: 1, total: 0, totalPages: 0 })
const ledgerPagination = computed(() => props.forms.backofficeLedgerPagination || { page: 1, total: 0, totalPages: 0 })
const activityPagination = computed(() => props.forms.backofficeActivityPagination || { page: 1, total: 0, totalPages: 0 })
const slipOKLogs = computed(() => props.forms.backofficeSlipOKLogs || [])
const slipOKLogsPagination = computed(() => props.forms.backofficeSlipOKLogsPagination || { page: 1, total: 0, totalPages: 0 })
const supportIssues = computed(() => props.forms.backofficeSupportIssues || [])
const supportPagination = computed(() => props.forms.backofficeSupportPagination || { page: 1, total: 0, totalPages: 0 })
const supportIssueDetail = computed(() => props.forms.backofficeSupportIssueDetail || null)
const adminDetail = computed(() => props.forms.backofficeAdminDetail || {})
const adminDetailUser = computed(() => adminDetail.value.user || {})
const adminDetailSessions = computed(() => adminDetail.value.sessions || [])
const adminDetailLedger = computed(() => adminDetail.value.coinLedger || [])
const adminDetailOrders = computed(() => adminDetail.value.orders || [])
const adminDetailSessionPagination = computed(() => adminDetail.value.sessionPagination || { page: 1, pageSize: 10, total: adminDetailSessions.value.length, totalPages: adminDetailSessions.value.length ? 1 : 0 })
const adminDetailOrderPagination = computed(() => adminDetail.value.orderPagination || { page: 1, pageSize: 10, total: adminDetailOrders.value.length, totalPages: adminDetailOrders.value.length ? 1 : 0 })
const adminDetailLedgerPagination = computed(() => adminDetail.value.ledgerPagination || { page: 1, pageSize: 10, total: adminDetailLedger.value.length, totalPages: adminDetailLedger.value.length ? 1 : 0 })
const adminSlipOKUsage = computed(() => props.forms.backofficeAdminSlipOKUsage || {})
const adminSlipOKProvider = computed(() => adminSlipOKUsage.value.provider || {})
const adminBenefits = computed(() => adminDetail.value.benefits || { discountPercent: 0, pricing: {}, subscription: null, subscriptionHistory: [] })
const adminFeatures = computed(() => adminDetail.value.features || (adminDetail.value.features = { memberEnabled: false, bookingEnabled: false, posEnabled: false, tournamentEnabled: false }))
const adminSubscription = computed(() => adminBenefits.value.subscription || null)
const adminSubscriptionHistory = computed(() => adminBenefits.value.subscriptionHistory || [])
const sessionDeleteTarget = ref(null)
const sessionDeleteRefund = ref(false)
const sessionDeleteSaving = ref(false)
const sessionDeleteError = ref('')

function formatSlipOKMonth(value) {
  if (!/^\d{4}-\d{2}$/.test(String(value || ''))) return value || '-'
  return new Intl.DateTimeFormat('th-TH', { month: 'long', year: 'numeric', timeZone: 'Asia/Bangkok' }).format(new Date(`${value}-01T00:00:00+07:00`))
}

function openSessionDelete(session, refund) {
  if (!session?.deletable || (refund && !session?.refundAvailable)) return
  sessionDeleteTarget.value = session
  sessionDeleteRefund.value = Boolean(refund)
  sessionDeleteError.value = ''
}

function closeSessionDelete() {
  if (sessionDeleteSaving.value) return
  sessionDeleteTarget.value = null
  sessionDeleteError.value = ''
}

async function confirmSessionDelete() {
  if (!sessionDeleteTarget.value || sessionDeleteSaving.value) return
  sessionDeleteSaving.value = true
  sessionDeleteError.value = ''
  try {
    await props.deleteBackofficeAdminSession(sessionDeleteTarget.value, sessionDeleteRefund.value)
    sessionDeleteTarget.value = null
  } catch (error) {
    sessionDeleteError.value = error.message || 'ลบ Session ไม่สำเร็จ'
  } finally {
    sessionDeleteSaving.value = false
  }
}
const slipOKQuota = computed(() => props.forms.backofficeSlipOKQuota || {})
const slipOKUsagePercent = computed(() => {
  const limit = Number(slipOKQuota.value.limit || props.forms.backofficeSlipOKMonthlyCap || 0)
  return limit > 0 ? Math.min(100, Math.round((Number(slipOKQuota.value.used || 0) / limit) * 100)) : 0
})
const ttsUsage = computed(() => summary.value.ttsUsage || {})
const ttsUsagePercent = computed(() => Math.min(100, Math.max(0, Number(ttsUsage.value.percent || 0))))
const ttsUsageColor = computed(() => {
  if (ttsUsage.value.limitReached || ttsUsagePercent.value >= 90) return 'bg-red-500'
  if (ttsUsagePercent.value >= 75) return 'bg-amber-500'
  return 'bg-court-500'
})
const telegramWebhookURL = computed(() => props.forms.backofficeTelegramWebhookUrl || (props.forms.backofficeTelegramWebhookSecret ? `/api/telegram/webhook/${props.forms.backofficeTelegramWebhookSecret}` : ''))
const telegramWebhookIsHTTPS = computed(() => telegramWebhookURL.value.startsWith('https://'))
const tabs = [
  { id: 'overview', label: 'ภาพรวม', icon: Settings },
  { id: 'promotions', label: 'แพ็กเกจขาย', icon: Coins },
  { id: 'orders', label: 'รายการชำระเงิน', icon: ReceiptText },
  { id: 'members', label: 'สมาชิก admin', icon: Users },
  { id: 'support', label: 'แจ้งปัญหา', icon: MessageCircleWarning },
  { id: 'slipok_logs', label: 'OKSlip log', icon: Search },
  { id: 'activity', label: 'Activity log', icon: Activity }
]
const overviewTabs = [
  { id: 'system', label: 'ระบบและราคา', description: 'TTS และราคา Session', icon: Settings },
  { id: 'integrations', label: 'บริการเชื่อมต่อ', description: 'Auto Slip และ Telegram', icon: Link },
  { id: 'coins', label: 'จัดการ Coin', description: 'เพิ่มหรือหัก Coin', icon: Coins }
]
const overviewTab = computed(() => props.forms.backofficeOverviewTab || 'system')

function selectOverviewTab(tabId) {
  if (props.selectBackofficeOverviewTab) return props.selectBackofficeOverviewTab(tabId)
  props.forms.backofficeOverviewTab = tabId
}

function selectMainTab(tabId) {
  if (props.selectBackofficeTab) return props.selectBackofficeTab(tabId)
  props.forms.backofficeTab = tabId
}

function selectAdminFilter(kind, value) {
  const normalized = String(value || '').trim().toLowerCase()
  const selected = (props.forms.backofficeAdminOptions || []).find((item) =>
    [item.id, item.email, item.name].some((candidate) => String(candidate || '').trim().toLowerCase() === normalized)
  )
  if (kind === 'slipok') {
    props.forms.backofficeSlipOKLogsUserId = selected?.id || ''
    if (selected) props.forms.backofficeSlipOKLogsUserSearch = selected.email
    props.applyBackofficeSlipOKLogFilters?.()
  } else {
    props.forms.backofficeActivityUserId = selected?.id || ''
    if (selected) props.forms.backofficeActivityUserSearch = selected.email
    props.changeBackofficeActivityUser?.()
  }
}

function supportStatusText(status) {
  return {
    new: 'ใหม่',
    in_progress: 'กำลังตรวจสอบ',
    resolved: 'แก้ไขแล้ว'
  }[status] || status
}

function supportStatusClass(status) {
  if (status === 'resolved') return 'bg-court-500/10 text-court-700 dark:text-court-300'
  if (status === 'in_progress') return 'bg-amber-100 text-amber-800 dark:bg-amber-950/40 dark:text-amber-300'
  return 'bg-red-100 text-red-700 dark:bg-red-950/40 dark:text-red-300'
}

function activityText(action) {
  const map = {
    create_session_spend_coin: 'สร้าง session และตัด coin',
    create_session_use_subscription: 'สร้าง session ด้วยสิทธิ์รายเดือน',
    submit_coin_purchase: 'ส่งคำสั่งซื้อ coin',
    update_session_coin_cost: 'แก้ราคาสร้าง session',
    update_coin_shop: 'แก้แพ็กเกจ/QR coin',
    manual_coin_adjustment: 'เพิ่ม/หัก coin manual',
    update_admin_discount: 'แก้ส่วนลดบัญชี Admin',
    create_admin_subscription: 'สร้างแพ็กเกจรายเดือน',
    update_admin_subscription: 'แก้แพ็กเกจรายเดือน',
    cancel_admin_subscription: 'ยกเลิกแพ็กเกจรายเดือน',
    approve_coin_purchase: 'อนุมัติรายการซื้อ coin',
    reject_coin_purchase: 'ไม่อนุมัติรายการซื้อ coin',
    submit_support_issue: 'ส่งรายการแจ้งปัญหา',
    update_support_issue: 'อัปเดตรายการแจ้งปัญหา',
    telegram_support_notification_failed: 'ส่งแจ้งเตือนปัญหาไป Telegram ไม่สำเร็จ',
    telegram_support_media_failed: 'ส่งรูปปัญหาไป Telegram ไม่สำเร็จ'
  }
  const sessionMap = {
    open_session: 'เปิด session เดิม',
    blocked_expired_session_action: 'บล็อก action เพราะ session ครบ 3 วัน',
    add_player: 'เพิ่มสมาชิก',
    rename_player: 'แก้ชื่อสมาชิก',
    update_player: 'แก้ไขสมาชิก',
    toggle_player_paid: 'อัปเดตสถานะจ่ายเงิน',
    delete_player: 'ลบสมาชิก',
    update_session_settings: 'แก้ตั้งค่า session',
    add_couple: 'เพิ่มคู่รัก',
    delete_couple: 'ลบคู่รัก',
    random_matches: 'สุ่มจัดคู่',
    confirm_pending_match: 'ยืนยันเกมเข้าคิว',
    cancel_pending_match: 'ยกเลิกเกมที่สุ่มไว้',
    start_match: 'เริ่มการแข่งขัน',
    cancel_queued_match: 'ยกเลิกคิว',
    adjust_match_shuttles: 'ปรับจำนวนลูกแบด',
    finish_match: 'จบการแข่งขัน',
    cancel_live_match: 'ยกเลิกการแข่งขัน',
    update_history_winner: 'แก้ผลย้อนหลัง'
  }
  return sessionMap[action] || map[action] || action
}

function activityDetails(details) {
  try {
    const parsed = JSON.parse(details || '{}')
    return Object.entries(parsed).map(([key, value]) => `${key}: ${value}`).join(' · ')
  } catch {
    return details
  }
}

function slipOKStatusText(status) {
  return { passed: 'ผ่าน', failed: 'ไม่ผ่าน', manual_review: 'ตรวจ Manual', disabled: 'ปิดใช้งาน', config_not_ready: 'ตั้งค่าไม่ครบ', quota_error: 'ตรวจโควตาไม่ได้', cap_reached: 'โควตาเต็ม' }[status] || status || '-'
}

function slipOKStatusClass(status) {
  if (status === 'passed') return 'bg-court-500/10 text-court-700 dark:text-court-300'
  if (status === 'failed') return 'bg-red-100 text-red-700 dark:bg-red-950/40 dark:text-red-300'
  return 'bg-amber-100 text-amber-800 dark:bg-amber-950/40 dark:text-amber-300'
}

function prettyPayload(value) {
  if (!value) return '-'
  try {
    return JSON.stringify(JSON.parse(value), null, 2)
  } catch {
    return value
  }
}

function subscriptionStatusText(status) {
  return {
    active: 'ใช้งานอยู่',
    upcoming: 'รอเริ่ม',
    exhausted: 'ใช้สิทธิ์ครบแล้ว',
    expired: 'หมดอายุ',
    cancelled: 'ยกเลิกแล้ว'
  }[status] || status || '-'
}

function subscriptionStatusClass(status) {
  if (status === 'active') return 'bg-court-500/10 text-court-700 dark:text-court-300'
  if (status === 'upcoming') return 'bg-sky-100 text-sky-700 dark:bg-sky-950/40 dark:text-sky-300'
  if (status === 'exhausted') return 'bg-amber-100 text-amber-800 dark:bg-amber-950/40 dark:text-amber-300'
  return 'bg-stone-100 text-stone-500 dark:bg-stone-800 dark:text-stone-300'
}

function openSlipPreview(order) {
  props.forms.backofficeSlipPreview = order
  props.ui.showBackofficeSlipModal = true
}

function closeSlipPreview() {
  props.forms.backofficeSlipPreview = null
  props.ui.showBackofficeSlipModal = false
}
</script>

<template>
  <section class="min-h-screen bg-paper-50 px-4 py-5 text-stone-950 dark:bg-paper-900 dark:text-white">
    <div class="mx-auto grid max-w-6xl gap-4">
      <header class="grid gap-3 rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900 sm:grid-cols-[1fr_auto] sm:items-center">
        <div>
          <p class="text-sm font-black text-court-700 dark:text-court-300">Backoffice</p>
          <h1 class="mt-1 text-2xl font-black">LiveMatch Admin Members</h1>
          <p class="mt-1 text-sm font-semibold text-stone-500 dark:text-stone-400">ดูสมาชิก admin ตั้งราคา session โปรโมชัน coin และตรวจรายการซื้อ coin</p>
        </div>
        <button v-if="backoffice.unlocked" class="inline-flex h-11 items-center justify-center gap-2 rounded-md border border-stone-200 px-4 font-bold dark:border-stone-700" :disabled="backoffice.loading" @click="loadBackoffice">
          <RefreshCw class="h-4 w-4" :class="{ 'animate-spin': backoffice.loading }" />
          รีเฟรช
        </button>
      </header>

      <section v-if="!backoffice.unlocked" class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
        <div class="grid gap-3 sm:grid-cols-2">
          <label class="grid gap-2 text-sm font-bold">
            Username
            <input v-model="forms.backofficeUsername" class="h-12 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" placeholder="superadmin" />
          </label>
          <label class="grid gap-2 text-sm font-bold">
            Password
            <input v-model="forms.backofficePassword" type="password" class="h-12 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" placeholder="password" @keyup.enter="loadBackoffice" />
          </label>
        </div>
        <button class="mt-3 inline-flex h-12 items-center justify-center gap-2 rounded-md bg-court-500 px-5 font-bold text-white disabled:opacity-60" :disabled="backoffice.loading" @click="loadBackoffice">
          <Lock class="h-4 w-4" />
          {{ backoffice.loading ? 'กำลังตรวจสอบ' : 'เข้าสู่หลังบ้าน' }}
        </button>
        <p v-if="forms.backofficeError" class="mt-3 rounded-md bg-red-50 px-3 py-2 text-sm font-bold text-red-700 dark:bg-red-950/40 dark:text-red-200">{{ forms.backofficeError }}</p>
      </section>

      <template v-else>
        <nav class="scrollbar-none flex gap-2 overflow-x-auto rounded-lg border border-stone-200 bg-white p-2 shadow-soft dark:border-stone-700 dark:bg-stone-900">
          <button
            v-for="tab in tabs"
            :key="tab.id"
            class="inline-flex h-11 shrink-0 items-center gap-2 rounded-md px-3 text-sm font-black transition"
            :class="forms.backofficeTab === tab.id ? 'bg-stone-900 text-white dark:bg-white dark:text-stone-900' : 'text-stone-600 hover:bg-paper-100 dark:text-stone-300 dark:hover:bg-stone-800'"
            @click="selectMainTab(tab.id)"
          >
            <component :is="tab.icon" class="h-4 w-4" />
            {{ tab.label }}
            <span v-if="tab.id === 'support' && forms.backofficeSupportNewCount" class="rounded bg-red-600 px-1.5 py-0.5 text-[10px] font-black text-white">
              {{ forms.backofficeSupportNewCount }}
            </span>
          </button>
        </nav>

        <div v-if="forms.backofficeTab === 'overview'" class="grid gap-4">
          <section class="rounded-lg border border-stone-200 bg-white p-2 shadow-soft dark:border-stone-700 dark:bg-stone-900">
            <div class="px-2 pb-2 pt-1">
              <p class="text-sm font-black">ตั้งค่าภาพรวม</p>
              <p class="mt-0.5 text-xs font-semibold text-stone-500 dark:text-stone-400">เลือกหมวดที่ต้องการจัดการ เพื่อลดข้อมูลที่แสดงพร้อมกัน</p>
            </div>
            <nav class="grid grid-cols-3 gap-2" aria-label="หมวดภาพรวม Backoffice">
              <button
                v-for="tab in overviewTabs"
                :key="tab.id"
                class="grid min-h-16 place-items-center rounded-md border px-2 py-2 text-center transition sm:grid-cols-[auto_1fr] sm:place-items-start sm:text-left"
                :class="overviewTab === tab.id ? 'border-court-500 bg-court-500 text-white shadow-sm' : 'border-stone-200 bg-paper-50 text-stone-600 hover:border-court-500 dark:border-stone-700 dark:bg-stone-800 dark:text-stone-300'"
                @click="selectOverviewTab(tab.id)"
              >
                <component :is="tab.icon" class="h-5 w-5 sm:mt-0.5" />
                <span class="min-w-0 sm:ml-2">
                  <span class="block text-xs font-black sm:text-sm">{{ tab.label }}</span>
                  <span class="mt-0.5 hidden text-[11px] font-semibold opacity-75 sm:block">{{ tab.description }}</span>
                </span>
              </button>
            </nav>
          </section>

          <section class="grid gap-4" :class="overviewTab === 'coins' ? 'max-w-2xl' : 'lg:grid-cols-2'">
            <article v-if="overviewTab === 'system'" class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
              <div class="flex flex-wrap items-start justify-between gap-3">
                <div class="flex items-center gap-2">
                  <Activity class="h-5 w-5 text-court-600" />
                  <div>
                    <h2 class="text-lg font-black">Google TTS Usage</h2>
                    <p class="text-xs font-semibold text-stone-500 dark:text-stone-400">รอบเดือน {{ ttsUsage.period || '-' }}</p>
                  </div>
                </div>
                <span class="rounded-md px-2 py-1 text-xs font-black" :class="ttsUsage.enabled ? 'bg-court-500/10 text-court-700 dark:text-court-300' : 'bg-stone-100 text-stone-500 dark:bg-stone-800 dark:text-stone-300'">
                  {{ ttsUsage.enabled ? 'เปิดใช้งาน' : 'ปิดใช้งาน' }}
                </span>
              </div>

              <div class="mt-4 flex flex-wrap items-end justify-between gap-2">
                <div>
                  <p class="text-xs font-black text-stone-500 dark:text-stone-400">ใช้แล้ว</p>
                  <p class="mt-1 text-2xl font-black tabular-nums">{{ Number(ttsUsage.characters || 0).toLocaleString('th-TH') }}</p>
                </div>
                <p class="text-sm font-black tabular-nums">คงเหลือ {{ Number(ttsUsage.remaining || 0).toLocaleString('th-TH') }}</p>
              </div>
              <div class="mt-3 h-2.5 overflow-hidden rounded-full bg-stone-200 dark:bg-stone-700">
                <div class="h-full rounded-full transition-all" :class="ttsUsageColor" :style="{ width: `${ttsUsagePercent}%` }"></div>
              </div>
              <div class="mt-2 flex flex-wrap justify-between gap-2 text-xs font-bold text-stone-500 dark:text-stone-400">
                <span>{{ ttsUsagePercent.toFixed(2) }}% ของเพดานระบบ</span>
                <span>{{ Number(ttsUsage.safetyLimit || 3900000).toLocaleString('th-TH') }} ตัวอักษร</span>
              </div>

              <div class="mt-4 grid grid-cols-2 gap-2 text-sm">
                <div class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
                  <p class="text-xs font-bold text-stone-500 dark:text-stone-400">Voice</p>
                  <p class="mt-1 break-all font-black">{{ ttsUsage.voice || '-' }}</p>
                </div>
                <div class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
                  <p class="text-xs font-bold text-stone-500 dark:text-stone-400">Speaking rate</p>
                  <p class="mt-1 font-black">{{ Number(ttsUsage.speakingRate || 0).toFixed(2) }}</p>
                </div>
              </div>
              <p v-if="ttsUsage.limitReached" class="mt-3 rounded-md bg-red-100 px-3 py-2 text-sm font-black text-red-700 dark:bg-red-950/40 dark:text-red-300">ถึงเพดานแล้ว ระบบกำลังใช้เสียงจากอุปกรณ์แทน</p>
              <p v-else-if="ttsUsagePercent >= 90" class="mt-3 rounded-md bg-amber-100 px-3 py-2 text-sm font-black text-amber-800 dark:bg-amber-950/40 dark:text-amber-300">ใกล้ถึงเพดาน 3.9 ล้านตัวอักษรแล้ว</p>
              <p v-if="ttsUsage.error" class="mt-3 text-xs font-bold text-red-600 dark:text-red-400">{{ ttsUsage.error }}</p>
              <p class="mt-3 text-xs font-semibold text-stone-500 dark:text-stone-400">Google Standard free tier: {{ Number(ttsUsage.providerFreeLimit || 4000000).toLocaleString('th-TH') }} ตัวอักษร/เดือน · ไฟล์ที่อ่านจาก cache ไม่เพิ่ม usage · ไม่รวม TTS จากระบบอื่นใน Google Cloud project เดียวกัน</p>
              <p v-if="ttsUsage.updatedAt" class="mt-1 text-[11px] font-semibold text-stone-400">อัปเดตล่าสุด {{ ttsUsage.updatedAt }}</p>
            </article>

            <article v-if="overviewTab === 'system'" class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
              <div class="flex items-center gap-2">
                <Settings class="h-5 w-5 text-court-600" />
                <h2 class="text-lg font-black">ราคา session</h2>
              </div>
              <label class="mt-3 grid gap-2 text-sm font-bold">
                liveMatch session cost
				<input v-model.number="forms.backofficeLiveMatchCost" type="number" min="0" :disabled="forms.backofficeSettingsSaving" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 disabled:opacity-60 dark:border-stone-700 dark:bg-stone-800" />
              </label>
              <label class="mt-3 grid gap-2 text-sm font-bold">
                liveShare session cost
				<input v-model.number="forms.backofficeLiveShareCost" type="number" min="0" :disabled="forms.backofficeSettingsSaving" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 disabled:opacity-60 dark:border-stone-700 dark:bg-stone-800" />
			</label>
				<label class="mt-3 grid gap-1 text-sm font-bold">Tournament ฟรีกี่คน
					<input v-model.number="forms.backofficeTournamentFreeParticipants" type="number" min="0" :disabled="forms.backofficeSettingsSaving" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 disabled:opacity-60 dark:border-stone-700 dark:bg-stone-800" />
				</label>
				<label class="mt-3 grid gap-1 text-sm font-bold">Coin ต่อคนที่เกิน
					<input v-model.number="forms.backofficeTournamentCoinPerParticipant" type="number" min="0" :disabled="forms.backofficeSettingsSaving" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 disabled:opacity-60 dark:border-stone-700 dark:bg-stone-800" />
				</label>
			  <button class="mt-3 inline-flex h-11 items-center justify-center gap-2 rounded-md bg-court-500 px-4 font-bold text-white disabled:cursor-wait disabled:opacity-60" :disabled="forms.backofficeSettingsSaving" @click="saveBackofficeSettings">
				<RefreshCw v-if="forms.backofficeSettingsSaving" class="h-4 w-4 animate-spin" /><Save v-else class="h-4 w-4" />
				{{ forms.backofficeSettingsSaving ? 'กำลังบันทึก...' : 'บันทึกราคา' }}
              </button>
            </article>

            <article v-if="overviewTab === 'integrations'" class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
              <div class="flex items-center justify-between gap-3">
                <div class="flex items-center gap-2">
                  <CheckCircle2 class="h-5 w-5 text-court-600" />
                  <h2 class="text-lg font-black">Auto Slip</h2>
                </div>
                <label class="inline-flex items-center gap-2 text-sm font-black">
                  <input v-model="forms.backofficeSlipOKEnabled" type="checkbox" />
                  {{ forms.backofficeSlipOKEnabled ? 'เปิดใช้งาน' : 'ปิดใช้งาน' }}
                </label>
              </div>
              <p class="mt-1 text-sm font-semibold text-stone-500 dark:text-stone-400">ตรวจสลิปก่อนเติม coin อัตโนมัติ หากตรวจไม่ผ่านจะส่งเข้าคิวตรวจแบบเดิม</p>
              <div class="mt-3 grid gap-3 sm:grid-cols-2">
                <label class="grid gap-2 text-sm font-bold">
                  Branch ID
                  <input v-model="forms.backofficeSlipOKBranchId" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" placeholder="เช่น 70006 (ไม่ต้องใส่ URL)" />
                </label>
                <label class="grid gap-2 text-sm font-bold">
                  API Key
                  <input v-model="forms.backofficeSlipOKApiKey" type="password" autocomplete="new-password" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" :placeholder="forms.backofficeSlipOKApiKeyMasked || 'Auto Slip API Key'" />
                </label>
                <label class="grid gap-2 text-sm font-bold sm:col-span-2">
                  ขีดจำกัดการตรวจต่อเดือน
                  <input v-model.number="forms.backofficeSlipOKMonthlyCap" type="number" min="0" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" />
                </label>
              </div>
              <div class="mt-4 rounded-md bg-paper-100 p-3 dark:bg-stone-800">
                <div class="flex flex-wrap items-center justify-between gap-2 text-sm font-black">
                  <span>ใช้แล้ว {{ Number(slipOKQuota.used || 0).toLocaleString('th-TH') }} / {{ Number(slipOKQuota.limit || forms.backofficeSlipOKMonthlyCap || 0).toLocaleString('th-TH') }}</span>
                  <span>คงเหลือ {{ Number(slipOKQuota.remaining || 0).toLocaleString('th-TH') }}</span>
                </div>
                <div class="mt-2 h-2 overflow-hidden rounded-full bg-stone-200 dark:bg-stone-700">
                  <div class="h-full rounded-full transition-all" :class="slipOKQuota.capReached ? 'bg-red-500' : 'bg-court-500'" :style="{ width: `${slipOKUsagePercent}%` }"></div>
                </div>
                <p v-if="slipOKQuota.error" class="mt-2 text-xs font-bold text-amber-700 dark:text-amber-300">{{ slipOKQuota.error }}</p>
              </div>
              <div class="mt-3 grid gap-2 sm:grid-cols-2">
                <button class="inline-flex h-11 items-center justify-center gap-2 rounded-md bg-court-500 px-4 font-bold text-white" @click="saveBackofficeCoinShop">
                  <Save class="h-4 w-4" />
                  บันทึก Auto Slip
                </button>
                <button class="inline-flex h-11 items-center justify-center gap-2 rounded-md border border-court-200 bg-court-500/10 px-4 font-bold text-court-700 dark:border-court-900 dark:text-court-300" @click="refreshBackofficeSlipOKQuota">
                  <RefreshCw class="h-4 w-4" />
                  ทดสอบและรีเฟรชโควตา
                </button>
              </div>
              <p v-if="forms.backofficeSlipOKStatus" class="mt-2 rounded-md bg-paper-100 px-3 py-2 text-sm font-bold dark:bg-stone-800">{{ forms.backofficeSlipOKStatus }}</p>
            </article>

            <article v-if="overviewTab === 'integrations'" class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
              <div class="flex items-center gap-2">
                <ReceiptText class="h-5 w-5 text-court-600" />
                <h2 class="text-lg font-black">Telegram notification</h2>
              </div>
              <p class="mt-1 text-sm font-semibold text-stone-500 dark:text-stone-400">แจ้ง backoffice เมื่อมีรายการซื้อ coin หรือรายการแจ้งปัญหาใหม่ ผ่าน Telegram Bot</p>
              <div class="mt-3 grid gap-3">
                <label class="grid gap-2 text-sm font-bold">
                  Bot token
                  <input v-model="forms.backofficeTelegramBotToken" type="password" autocomplete="off" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" placeholder="TELEGRAM_BOT_TOKEN" />
                </label>
                <label class="grid gap-2 text-sm font-bold">
                  Chat ID
                  <input v-model="forms.backofficeTelegramChatId" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" placeholder="chat_id เช่น -1001234567890" />
                </label>
                <label class="grid gap-2 text-sm font-bold">
                  Webhook secret
                  <input v-model="forms.backofficeTelegramWebhookSecret" readonly class="h-11 rounded-md border border-stone-200 bg-paper-100 px-3 text-stone-600 dark:border-stone-700 dark:bg-stone-800 dark:text-stone-300" placeholder="ระบบสร้างให้อัตโนมัติ" />
                </label>
                <label class="grid gap-2 text-sm font-bold">
                  Webhook URL
                  <input :value="telegramWebhookURL" readonly class="h-11 rounded-md border border-stone-200 bg-paper-100 px-3 text-xs text-stone-600 dark:border-stone-700 dark:bg-stone-800 dark:text-stone-300" placeholder="บันทึก Telegram ก่อนเพื่อสร้าง URL" />
                </label>
              </div>
              <p v-if="telegramWebhookURL && !telegramWebhookIsHTTPS" class="mt-2 rounded-md bg-amber-100 px-3 py-2 text-sm font-bold text-amber-800 dark:bg-amber-950/40 dark:text-amber-300">
                Telegram รับเฉพาะ HTTPS กรุณาตั้ง APP_BASE_URL เป็นโดเมน HTTPS ของระบบ แล้ว restart backend
              </p>
              <div class="mt-3 grid gap-2 sm:grid-cols-2">
                <button class="inline-flex h-11 items-center justify-center gap-2 rounded-md bg-court-500 px-4 font-bold text-white" @click="saveBackofficeCoinShop">
                  <Save class="h-4 w-4" />
                  บันทึก Telegram
                </button>
                <button class="inline-flex h-11 items-center justify-center gap-2 rounded-md border border-court-200 bg-court-500/10 px-4 font-bold text-court-700 disabled:cursor-not-allowed disabled:opacity-50 dark:border-court-900 dark:text-court-300" :disabled="!telegramWebhookIsHTTPS" @click="setupBackofficeTelegramWebhook">
                  <Link class="h-4 w-4" />
                  ตั้งค่า Telegram webhook
                </button>
              </div>
              <p v-if="forms.backofficeTelegramWebhookStatus" class="mt-2 rounded-md bg-paper-100 px-3 py-2 text-sm font-bold text-stone-700 dark:bg-stone-800 dark:text-stone-200">{{ forms.backofficeTelegramWebhookStatus }}</p>
            </article>

            <article v-if="overviewTab === 'coins'" class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
              <div class="flex items-center gap-2">
                <Coins class="h-5 w-5 text-shuttle-500" />
                <h2 class="text-lg font-black">เพิ่ม/หัก coin manual</h2>
              </div>
              <div class="mt-3 grid gap-3">
                <select v-model="forms.backofficeCoinAdminId" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800">
                  <option value="">เลือก admin</option>
                  <option v-for="user in users" :key="user.id" :value="user.id">{{ user.email }} ({{ user.coins }} coin)</option>
                </select>
                <input v-model.number="forms.backofficeCoinDelta" type="number" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" placeholder="+10 หรือ -5" />
                <input v-model="forms.backofficeCoinNote" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" placeholder="note" />
              </div>
              <button class="mt-3 inline-flex h-11 items-center justify-center gap-2 rounded-md bg-shuttle-500 px-4 font-bold text-stone-950" @click="adjustBackofficeCoins">
                <Coins class="h-4 w-4" />
                บันทึก coin
              </button>
            </article>
            <p v-if="forms.backofficeError" class="rounded-md bg-red-50 px-3 py-2 text-sm font-bold text-red-700 dark:bg-red-950/40 dark:text-red-200">{{ forms.backofficeError }}</p>
          </section>
        </div>

        <section v-if="forms.backofficeTab === 'promotions'" class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
          <div class="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 class="text-lg font-black">แพ็กเกจ Coin และรายเดือน</h2>
              <p class="mt-1 text-sm font-semibold text-stone-500 dark:text-stone-400">ตั้งสินค้าที่ Admin สามารถเลือก สแกน PromptPay และส่งสลิปชำระเอง</p>
            </div>
            <div class="flex gap-2">
              <button class="inline-flex h-10 items-center gap-2 rounded-md border border-stone-200 px-3 text-sm font-bold dark:border-stone-700" @click="addBackofficeCoinPackage">
                <Coins class="h-4 w-4" />
                เพิ่ม Coin
              </button>
              <button class="inline-flex h-10 items-center gap-2 rounded-md border border-stone-200 px-3 text-sm font-bold dark:border-stone-700" @click="addBackofficeSubscriptionPackage">
                <ReceiptText class="h-4 w-4" />
                เพิ่มรายเดือน
              </button>
              <button class="inline-flex h-10 items-center gap-2 rounded-md bg-court-500 px-3 text-sm font-bold text-white" @click="saveBackofficeCoinShop">
                <Save class="h-4 w-4" />
                บันทึกแพ็กเกจ
              </button>
            </div>
          </div>

          <div class="mt-4 grid gap-4 lg:grid-cols-[1fr_16rem]">
            <div class="grid min-w-0 gap-3">
              <div class="flex items-center justify-between gap-3">
                <div>
                  <h3 class="font-black">แพ็กเกจเติม Coin</h3>
                  <p class="text-xs font-semibold text-stone-500">ผู้ซื้อได้รับ Coin หลังรายการอนุมัติ</p>
                </div>
                <span class="rounded-md bg-paper-100 px-2 py-1 text-xs font-black dark:bg-stone-800">{{ forms.backofficeCoinPackages.length }} แพ็กเกจ</span>
              </div>
              <div v-for="(pkg, index) in forms.backofficeCoinPackages" :key="pkg.id || index" class="min-w-0 rounded-lg bg-paper-100 p-3 dark:bg-stone-800">
                <div class="flex items-start justify-between gap-3">
                  <div>
                    <p class="text-sm font-black">แพ็กเกจที่ {{ index + 1 }}</p>
                    <p class="mt-1 text-xs font-semibold text-stone-500 dark:text-stone-400">เปิดขายแล้วลูกค้าจะเห็นแพ็กเกจนี้ในหน้าซื้อ coin</p>
                  </div>
                  <button class="grid h-9 w-9 shrink-0 place-items-center rounded-md border border-red-200 text-red-700 dark:border-red-900 dark:text-red-300" title="ลบแพ็กเกจนี้" @click="removeBackofficeCoinPackage(index)">
                    <XCircle class="h-4 w-4" />
                  </button>
                </div>

                <div class="mt-3 grid gap-3 sm:grid-cols-2 2xl:grid-cols-4">
                  <label class="grid min-w-0 gap-1 text-xs font-black text-stone-500 dark:text-stone-400">
                    ชื่อแพ็กเกจ
                    <input v-model="pkg.name" class="h-10 w-full min-w-0 rounded-md border border-stone-200 bg-white px-3 text-sm font-semibold text-stone-900 dark:border-stone-700 dark:bg-stone-900 dark:text-white" placeholder="เช่น Starter 100" />
                  </label>
                  <label class="grid min-w-0 gap-1 text-xs font-black text-stone-500 dark:text-stone-400">
                    ราคาโอน (บาท)
                    <input v-model.number="pkg.priceThb" type="number" min="1" class="h-10 w-full min-w-0 rounded-md border border-stone-200 bg-white px-3 text-sm font-semibold text-stone-900 dark:border-stone-700 dark:bg-stone-900 dark:text-white" placeholder="เช่น 99" />
                  </label>
                  <label class="grid min-w-0 gap-1 text-xs font-black text-stone-500 dark:text-stone-400">
                    coin ที่ลูกค้าได้รับ
                    <input v-model.number="pkg.coins" type="number" min="1" class="h-10 w-full min-w-0 rounded-md border border-stone-200 bg-white px-3 text-sm font-semibold text-stone-900 dark:border-stone-700 dark:bg-stone-900 dark:text-white" placeholder="เช่น 100" />
                  </label>
                  <label class="grid min-w-0 gap-1 text-xs font-black text-stone-500 dark:text-stone-400">
                    ป้ายโปรโมชัน
                    <input v-model="pkg.bonusText" class="h-10 w-full min-w-0 rounded-md border border-stone-200 bg-white px-3 text-sm font-semibold text-stone-900 dark:border-stone-700 dark:bg-stone-900 dark:text-white" placeholder="เช่น คุ้มสุด / แนะนำ" />
                  </label>
                </div>

                <div class="mt-3 flex flex-wrap items-center justify-between gap-3 rounded-md bg-white p-3 dark:bg-stone-900">
                  <div>
                    <p class="text-xs font-bold text-stone-500 dark:text-stone-400">ตัวอย่างที่ลูกค้าจะเห็น</p>
                    <p class="mt-1 font-black">{{ pkg.name || 'ชื่อแพ็กเกจ' }} · โอน ฿{{ Number(pkg.priceThb || 0).toLocaleString('th-TH') }} ได้ {{ Number(pkg.coins || 0).toLocaleString('th-TH') }} coin</p>
                    <p v-if="pkg.bonusText" class="mt-1 text-xs font-black text-court-700 dark:text-court-300">{{ pkg.bonusText }}</p>
                  </div>
                  <label class="inline-flex h-10 items-center gap-2 rounded-md border px-3 text-sm font-black" :class="pkg.active ? 'border-court-200 bg-court-500/10 text-court-700 dark:border-court-900 dark:text-court-300' : 'border-stone-200 bg-paper-100 text-stone-500 dark:border-stone-700 dark:bg-stone-800'">
                    <input v-model="pkg.active" type="checkbox" />
                    {{ pkg.active ? 'เปิดขาย' : 'ปิดขาย' }}
                  </label>
                </div>
              </div>
              <p v-if="!forms.backofficeCoinPackages.length" class="rounded-md bg-paper-100 p-4 text-sm font-semibold text-stone-500 dark:bg-stone-800">ยังไม่มีแพ็กเกจขาย coin กด “เพิ่มแพ็กเกจขาย” เพื่อเริ่มตั้งราคา</p>

              <div class="mt-3 flex items-center justify-between gap-3 border-t border-stone-200 pt-4 dark:border-stone-700">
                <div>
                  <h3 class="font-black">แพ็กเกจรายเดือน</h3>
                  <p class="text-xs font-semibold text-stone-500">เปิดสิทธิ์สร้าง Session ตามจำนวนและอายุวันที่กำหนด</p>
                </div>
                <span class="rounded-md bg-paper-100 px-2 py-1 text-xs font-black dark:bg-stone-800">{{ forms.backofficeSubscriptionPackages.length }} แพ็กเกจ</span>
              </div>

              <div v-for="(pkg, index) in forms.backofficeSubscriptionPackages" :key="pkg.id || `subscription-${index}`" class="min-w-0 rounded-lg bg-paper-100 p-3 dark:bg-stone-800">
                <div class="flex items-start justify-between gap-3">
                  <div>
                    <p class="text-sm font-black">แพ็กเกจรายเดือนที่ {{ index + 1 }}</p>
                    <p class="mt-1 text-xs font-semibold text-stone-500 dark:text-stone-400">ราคาคงที่ ไม่ใช้ส่วนลดรายบัญชี</p>
                  </div>
                  <button class="grid h-9 w-9 shrink-0 place-items-center rounded-md border border-red-200 text-red-700 dark:border-red-900 dark:text-red-300" title="ลบแพ็กเกจนี้" @click="removeBackofficeSubscriptionPackage(index)">
                    <XCircle class="h-4 w-4" />
                  </button>
                </div>
                <div class="mt-3 grid gap-3 sm:grid-cols-2 2xl:grid-cols-3">
                  <label class="grid min-w-0 gap-1 text-xs font-black text-stone-500 dark:text-stone-400">ชื่อแพ็กเกจ
                    <input v-model="pkg.name" class="h-10 w-full min-w-0 rounded-md border border-stone-200 bg-white px-3 text-sm font-semibold text-stone-900 dark:border-stone-700 dark:bg-stone-900 dark:text-white" placeholder="เช่น Pro 30 วัน" />
                  </label>
                  <label class="grid min-w-0 gap-1 text-xs font-black text-stone-500 dark:text-stone-400">ราคา (บาท)
                    <input v-model.number="pkg.priceThb" type="number" min="1" class="h-10 w-full min-w-0 rounded-md border border-stone-200 bg-white px-3 text-sm font-semibold text-stone-900 dark:border-stone-700 dark:bg-stone-900 dark:text-white" />
                  </label>
                  <label class="grid min-w-0 gap-1 text-xs font-black text-stone-500 dark:text-stone-400">จำนวน Session
                    <input v-model.number="pkg.totalSessions" type="number" min="1" class="h-10 w-full min-w-0 rounded-md border border-stone-200 bg-white px-3 text-sm font-semibold text-stone-900 dark:border-stone-700 dark:bg-stone-900 dark:text-white" />
                  </label>
                  <label class="grid min-w-0 gap-1 text-xs font-black text-stone-500 dark:text-stone-400">อายุสิทธิ์ (วัน)
                    <input v-model.number="pkg.durationDays" type="number" min="1" max="3660" class="h-10 w-full min-w-0 rounded-md border border-stone-200 bg-white px-3 text-sm font-semibold text-stone-900 dark:border-stone-700 dark:bg-stone-900 dark:text-white" />
                  </label>
                  <label class="grid min-w-0 gap-1 text-xs font-black text-stone-500 dark:text-stone-400">ป้ายโปรโมชัน
                    <input v-model="pkg.bonusText" class="h-10 w-full min-w-0 rounded-md border border-stone-200 bg-white px-3 text-sm font-semibold text-stone-900 dark:border-stone-700 dark:bg-stone-900 dark:text-white" placeholder="เช่น แนะนำ" />
                  </label>
                </div>
                <div class="mt-3 flex flex-wrap items-center justify-between gap-3 rounded-md bg-white p-3 dark:bg-stone-900">
                  <p class="font-black">{{ pkg.name || 'ชื่อแพ็กเกจ' }} · ฿{{ Number(pkg.priceThb || 0).toLocaleString('th-TH') }} · {{ Number(pkg.totalSessions || 0).toLocaleString('th-TH') }} Session / {{ Number(pkg.durationDays || 0).toLocaleString('th-TH') }} วัน</p>
                  <label class="inline-flex h-10 items-center gap-2 rounded-md border px-3 text-sm font-black" :class="pkg.active ? 'border-court-200 bg-court-500/10 text-court-700 dark:border-court-900 dark:text-court-300' : 'border-stone-200 bg-paper-100 text-stone-500 dark:border-stone-700 dark:bg-stone-800'">
                    <input v-model="pkg.active" type="checkbox" />
                    {{ pkg.active ? 'เปิดขาย' : 'ปิดขาย' }}
                  </label>
                </div>
              </div>
              <p v-if="!forms.backofficeSubscriptionPackages.length" class="rounded-md bg-paper-100 p-4 text-sm font-semibold text-stone-500 dark:bg-stone-800">ยังไม่มีแพ็กเกจรายเดือน</p>
            </div>

			<div class="min-w-0 overflow-hidden rounded-md bg-paper-100 p-3 dark:bg-stone-800">
              <p class="font-black">PromptPay ตามยอด</p>
              <p class="mt-1 text-xs font-semibold text-stone-500 dark:text-stone-400">ตั้งบัญชีรับเงิน ระบบจะสร้าง QR ตามราคาแพ็กเกจให้ลูกค้าอัตโนมัติ</p>
			  <div class="mt-3 grid min-w-0 gap-2">
                <label class="grid gap-1 text-xs font-black text-stone-500 dark:text-stone-400">
                  ประเภท PromptPay
				  <select v-model="forms.backofficePromptPayType" class="h-10 w-full min-w-0 rounded-md border border-stone-200 bg-white px-3 text-sm font-semibold text-stone-900 dark:border-stone-700 dark:bg-stone-900 dark:text-white">
                    <option value="mobile">เบอร์มือถือ</option>
                    <option value="national_id">เลขบัตรประชาชน / เลขผู้เสียภาษีนิติบุคคล</option>
                    <option value="ewallet">e-Wallet</option>
                  </select>
                </label>
                <label class="grid gap-1 text-xs font-black text-stone-500 dark:text-stone-400">
                  PromptPay ID
				  <input v-model="forms.backofficePromptPayId" class="h-10 w-full min-w-0 rounded-md border border-stone-200 bg-white px-3 text-sm font-semibold text-stone-900 dark:border-stone-700 dark:bg-stone-900 dark:text-white" placeholder="เช่น 0812345678" />
                </label>
                <label class="grid gap-1 text-xs font-black text-stone-500 dark:text-stone-400">
                  ชื่อผู้รับ / label ตรวจสลิป
				  <input v-model="forms.backofficePromptPayReceiverName" class="h-10 w-full min-w-0 rounded-md border border-stone-200 bg-white px-3 text-sm font-semibold text-stone-900 dark:border-stone-700 dark:bg-stone-900 dark:text-white" placeholder="ชื่อบัญชีผู้รับ" />
                </label>
                <button
                  class="mt-1 inline-flex h-11 w-full items-center justify-center gap-2 rounded-md bg-court-500 px-4 font-bold text-white disabled:cursor-wait disabled:opacity-60"
                  :disabled="forms.backofficeCoinShopSaving"
                  @click="saveBackofficeCoinShop"
                >
                  <Save class="h-4 w-4" />
                  {{ forms.backofficeCoinShopSaving ? 'กำลังบันทึก...' : 'บันทึก PromptPay' }}
                </button>
                <p v-if="forms.backofficeCoinShopStatus" class="rounded-md bg-court-500/10 px-3 py-2 text-center text-xs font-bold text-court-700 dark:text-court-300">
                  {{ forms.backofficeCoinShopStatus }}
                </p>
              </div>
            </div>

            <div class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
              <p class="font-black">QR สำหรับรับเงิน</p>
              <p class="mt-1 text-xs font-semibold text-stone-500 dark:text-stone-400">ลูกค้าจะสแกน QR นี้หลังเลือกแพ็กเกจ</p>
              <div class="mt-3 grid min-h-48 place-items-center rounded-md bg-white p-2 dark:bg-stone-900">
                <img v-if="forms.backofficeCoinPaymentQrImage" :src="forms.backofficeCoinPaymentQrImage" alt="QR รับเงิน" class="max-h-44 object-contain" />
                <ImagePlus v-else class="h-10 w-10 text-stone-400" />
              </div>
              <label class="mt-3 flex h-10 cursor-pointer items-center justify-center gap-2 rounded-md border border-dashed border-stone-300 text-sm font-black dark:border-stone-700">
                <Upload class="h-4 w-4" />
                อัปโหลด QR รับเงิน
                <input type="file" accept="image/*" class="hidden" @change="handleBackofficeQrFile" />
              </label>
            </div>
          </div>
        </section>

        <section v-if="forms.backofficeTab === 'orders'" class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h2 class="text-lg font-black">รายการชำระเงิน</h2>
            <span class="rounded-md bg-paper-100 px-3 py-1 text-xs font-black text-stone-600 dark:bg-stone-800 dark:text-stone-300">
              {{ ordersPagination.total }} รายการ
            </span>
          </div>
          <div class="mt-3 grid gap-3">
            <article v-for="order in orders" :key="order.id" class="grid gap-4 overflow-hidden rounded-lg border border-stone-200 bg-paper-50 p-4 shadow-sm dark:border-stone-700 dark:bg-stone-800 lg:grid-cols-[1fr_9rem_12rem] lg:items-start">
              <div class="min-w-0">
                <div class="flex flex-wrap items-start justify-between gap-2">
                  <div>
                    <p class="truncate font-black">{{ order.adminEmail }}</p>
                    <p class="mt-1 text-xs font-semibold text-stone-500 dark:text-stone-400">#{{ order.id }} · {{ order.createdAt }}</p>
                  </div>
                  <div class="flex flex-wrap justify-end gap-1.5">
                    <span class="w-max rounded-md bg-stone-100 px-2 py-1 text-xs font-black text-stone-600 dark:bg-stone-700 dark:text-stone-200">{{ order.productType === 'subscription' ? 'รายเดือน' : 'Coin' }}</span>
                    <span class="w-max rounded-md px-2 py-1 text-xs font-black" :class="coinOrderStatusClass(order.status)">{{ coinOrderStatusText(order.status) }}</span>
                  </div>
                </div>
                <div class="mt-3 grid grid-cols-3 gap-2">
                  <div class="rounded-md bg-white p-2 dark:bg-stone-900">
                    <p class="text-[10px] font-black uppercase text-stone-500">ยอดชำระ</p>
                    <p class="mt-1 font-black">฿{{ Number(order.priceThb || 0).toLocaleString('th-TH') }}</p>
                  </div>
                  <div class="rounded-md bg-white p-2 dark:bg-stone-900">
                    <p class="text-[10px] font-black uppercase text-stone-500">สิ่งที่ได้รับ</p>
                    <p class="mt-1 font-black text-court-700 dark:text-court-300">{{ order.productType === 'subscription' ? `${Number(order.totalSessions || 0).toLocaleString('th-TH')} Session` : `${Number(order.coins || 0).toLocaleString('th-TH')} Coin` }}</p>
                  </div>
                  <div class="min-w-0 rounded-md bg-white p-2 dark:bg-stone-900">
                    <p class="text-[10px] font-black uppercase text-stone-500">Package</p>
                    <p class="mt-1 truncate font-black">{{ order.packageName || order.packageId || '-' }}</p>
                  </div>
                </div>
                <p v-if="order.productType === 'subscription'" class="mt-2 rounded-md bg-court-500/10 px-3 py-2 text-xs font-black text-court-700 dark:text-court-300">แพ็กเกจรายเดือน · {{ order.durationDays }} วัน <span v-if="order.subscriptionId">· สิทธิ์ #{{ order.subscriptionId }}</span></p>
                <div class="mt-3 rounded-md bg-white p-3 text-xs font-semibold text-stone-600 dark:bg-stone-900 dark:text-stone-300">
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="rounded px-2 py-1 font-black" :class="order.verificationStatus === 'passed' ? 'bg-court-500/10 text-court-700 dark:text-court-300' : order.verificationStatus === 'warning' ? 'bg-amber-100 text-amber-800 dark:bg-amber-950/40 dark:text-amber-300' : 'bg-stone-100 text-stone-600 dark:bg-stone-800 dark:text-stone-300'">
                      {{ order.verificationStatus || 'manual_review' }}
                    </span>
                    <span v-if="order.transRef">transRef: {{ order.transRef }}</span>
                  </div>
                  <div v-if="order.verificationNote" class="mt-2 rounded-md border border-amber-200 bg-amber-50 p-2 text-amber-900 dark:border-amber-900/60 dark:bg-amber-950/30 dark:text-amber-200">
                    <p class="text-[10px] font-black uppercase">เหตุผลการตรวจสอบ</p>
                    <p class="mt-1">{{ order.verificationNote }}</p>
                  </div>
                  <div v-if="order.note" class="mt-2 rounded-md border border-stone-200 p-2 dark:border-stone-700">
                    <p class="text-[10px] font-black uppercase text-stone-500">หมายเหตุ Backoffice</p>
                    <p class="mt-1">{{ order.note }}</p>
                  </div>
                  <p class="mt-1">
                    <span v-if="order.detectedAmountThb">ยอดที่อ่านได้ ฿{{ Number(order.detectedAmountThb || 0).toLocaleString('th-TH') }}</span>
                    <span v-if="order.detectedPaidAt"> · เวลา {{ order.detectedPaidAt }}</span>
                    <span v-if="order.detectedReceiver"> · ผู้รับ {{ order.detectedReceiver }}</span>
                  </p>
                </div>
              </div>
              <button
                v-if="order.slipImage"
                type="button"
                class="group relative h-24 w-full overflow-hidden rounded-md bg-white p-1 ring-1 ring-stone-200 transition hover:ring-court-500 dark:bg-stone-900 dark:ring-stone-800"
                title="ดูสลิปขนาดใหญ่"
                @click="openSlipPreview(order)"
              >
                <img :src="order.slipImage" alt="สลิป" class="h-full w-full object-contain" />
                <span class="absolute inset-x-1 bottom-1 rounded bg-stone-950/70 px-2 py-1 text-center text-[11px] font-black text-white opacity-0 transition group-hover:opacity-100">ดูรูปใหญ่</span>
              </button>
              <div class="grid gap-2">
                <button
                  class="inline-flex h-10 items-center justify-center gap-2 rounded-md border border-sky-200 bg-sky-50 px-3 text-sm font-black text-sky-700 disabled:cursor-wait disabled:opacity-60 dark:border-sky-900 dark:bg-sky-950/40 dark:text-sky-200"
                  :disabled="Boolean(forms.backofficeTelegramSendingId)"
                  @click="resendBackofficeCoinOrderTelegram(order.id)"
                >
                  <Send class="h-4 w-4" :class="{ 'animate-pulse': forms.backofficeTelegramSendingId === order.id }" />
                  {{ forms.backofficeTelegramSendingId === order.id ? 'กำลังส่ง...' : 'ส่ง Telegram ซ้ำ' }}
                </button>
                <button v-if="order.status === 'pending'" class="inline-flex h-10 items-center justify-center gap-2 rounded-md bg-court-500 px-3 text-sm font-black text-white" @click="reviewBackofficeCoinOrder(order.id, 'approved')">
                  <CheckCircle2 class="h-4 w-4" />
                  อนุมัติ
                </button>
                <button v-if="order.status === 'pending'" class="inline-flex h-10 items-center justify-center gap-2 rounded-md border border-red-200 bg-red-50 px-3 text-sm font-black text-red-700 dark:border-red-900 dark:bg-red-950/40 dark:text-red-200" @click="reviewBackofficeCoinOrder(order.id, 'rejected')">
                  <XCircle class="h-4 w-4" />
                  ไม่อนุมัติ
                </button>
              </div>
            </article>
            <p v-if="!orders.length" class="rounded-md bg-paper-100 p-4 text-sm font-semibold text-stone-500 dark:bg-stone-800">ยังไม่มีรายการชำระเงิน</p>
          </div>
          <div v-if="ordersPagination.total > 0" class="mt-4 grid gap-3 border-t border-stone-200 pt-3 text-sm dark:border-stone-800 sm:grid-cols-[auto_1fr_auto] sm:items-center">
            <select
              v-model.number="forms.backofficeOrdersPageSize"
              class="h-9 rounded-md border border-stone-200 bg-paper-50 px-3 font-black dark:border-stone-700 dark:bg-stone-800"
              aria-label="จำนวนรายการซื้อต่อหน้า"
              @change="loadBackofficeCoinOrders(1)"
            >
              <option :value="10">10 รายการ</option>
              <option :value="20">20 รายการ</option>
              <option :value="50">50 รายการ</option>
            </select>
            <span class="text-center font-black">หน้า {{ ordersPagination.page }} / {{ Math.max(1, ordersPagination.totalPages) }}</span>
            <div class="grid grid-cols-2 gap-2">
            <button
              class="h-9 rounded-md border border-stone-200 px-3 font-black disabled:opacity-40 dark:border-stone-700"
              :disabled="ordersPagination.page <= 1"
              @click="loadBackofficeCoinOrders(ordersPagination.page - 1)"
            >
              ก่อนหน้า
            </button>
            <button
              class="h-9 rounded-md border border-stone-200 px-3 font-black disabled:opacity-40 dark:border-stone-700"
              :disabled="ordersPagination.page >= ordersPagination.totalPages"
              @click="loadBackofficeCoinOrders(ordersPagination.page + 1)"
            >
              ถัดไป
            </button>
            </div>
          </div>
        </section>

        <section v-if="forms.backofficeTab === 'members'" class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
          <div class="flex items-center justify-between gap-3">
            <div class="flex items-center gap-2">
              <Users class="h-5 w-5 text-court-600" />
              <h2 class="text-lg font-black">สมาชิก admin</h2>
            </div>
            <div class="flex items-center gap-2"><span class="rounded-md bg-paper-100 px-3 py-1 text-xs font-black text-stone-600 dark:bg-stone-800 dark:text-stone-300">{{ forms.backofficeAdminsPagination?.total ?? users.length }} คน</span><button class="h-10 rounded-md bg-court-600 px-3 text-white font-bold" @click="openAccount()">เพิ่มแอดมิน</button></div>
          </div>
          <form class="mt-3 flex gap-2" @submit.prevent="loadBackofficeAdmins(1)">
            <input v-model="forms.backofficeAdminsSearch" class="h-10 min-w-0 flex-1 rounded-md border border-stone-200 bg-paper-50 px-3 text-sm font-bold dark:border-stone-700 dark:bg-stone-800" placeholder="ค้นหาชื่อ อีเมล หรือ Admin No." />
            <button class="inline-flex h-10 items-center gap-2 rounded-md bg-court-500 px-4 text-sm font-black text-white"><Search class="h-4 w-4" />ค้นหา</button>
          </form>
          <div class="mt-3 divide-y divide-stone-200 overflow-hidden rounded-md border border-stone-200 dark:divide-stone-800 dark:border-stone-800">
            <div v-for="user in users" :key="user.id" class="grid gap-2 p-3 sm:grid-cols-[1fr_auto] sm:items-center">
              <div class="min-w-0">
                <p class="truncate font-black">{{ user.email }}</p>
                <p class="mt-1 truncate text-xs font-semibold text-stone-500">{{ user.name }} · {{ user.sessions }} session · {{ user.disabled ? 'ปิดใช้งาน' : user.verified ? 'ใช้งานได้' : 'รอเปิดบัญชี' }}</p>
                <div class="mt-2 flex flex-wrap gap-1.5">
                  <span v-if="Number(user.discountPercent || 0) > 0" class="rounded bg-coral-100 px-2 py-1 text-[11px] font-black text-coral-500">ลด {{ user.discountPercent }}%</span>
                  <span v-if="user.subscription" class="rounded px-2 py-1 text-[11px] font-black" :class="subscriptionStatusClass(user.subscription.status)">
                    {{ subscriptionStatusText(user.subscription.status) }} · เหลือ {{ user.subscription.remaining }}/{{ user.subscription.totalSessions }}
                  </span>
                  <span class="rounded bg-sky-100 px-2 py-1 text-[11px] font-black text-sky-700 dark:bg-sky-950/40 dark:text-sky-300">
                    Auto Slip {{ Number(user.slipOKUsage?.used || 0).toLocaleString('th-TH') }}{{ user.slipOKUsage?.limitEnabled ? ` / ${Number(user.slipOKUsage?.limit || 0).toLocaleString('th-TH')}` : ' · ไม่จำกัดในระบบ' }}
                  </span>
                </div>
              </div>
              <div class="flex items-center justify-end gap-2">
                <p class="text-right text-lg font-black tabular-nums">{{ user.coins }} coin</p><button class="rounded-md border p-2 text-sm font-bold" @click="openAccount(user)">แก้ไข / รหัสผ่าน</button><button v-if="!user.disabled" class="rounded-md border border-red-300 p-2 text-red-600" @click="openAccount(user,true)">ลบ</button>
                <button class="inline-flex h-10 items-center gap-2 rounded-md border border-stone-200 px-3 text-sm font-black dark:border-stone-700" @click="openBackofficeAdminDetail(user.id)">
                  <Eye class="h-4 w-4" />
                  Admin DB Preview / ตั้งค่าสิทธิ์
                </button>
              </div>
            </div>
            <p v-if="!users.length" class="p-4 text-sm font-semibold text-stone-500">ยังไม่มี admin user</p>
          </div>
          <div v-if="forms.backofficeAdminsPagination?.total > 0" class="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-stone-200 pt-3 text-sm dark:border-stone-800">
            <select v-model.number="forms.backofficeAdminsPageSize" class="h-9 rounded-md border border-stone-200 bg-paper-50 px-3 font-black dark:border-stone-700 dark:bg-stone-800" @change="loadBackofficeAdmins(1)">
              <option :value="20">20 / หน้า</option><option :value="50">50 / หน้า</option><option :value="100">100 / หน้า</option>
            </select>
            <div class="flex items-center gap-2">
              <button class="h-9 rounded-md border border-stone-200 px-3 font-black disabled:opacity-40 dark:border-stone-700" :disabled="forms.backofficeAdminsPagination.page <= 1" @click="loadBackofficeAdmins(forms.backofficeAdminsPagination.page - 1)">ก่อนหน้า</button>
              <span class="font-black">หน้า {{ forms.backofficeAdminsPagination.page }} / {{ Math.max(1, forms.backofficeAdminsPagination.totalPages) }}</span>
              <button class="h-9 rounded-md border border-stone-200 px-3 font-black disabled:opacity-40 dark:border-stone-700" :disabled="forms.backofficeAdminsPagination.page >= forms.backofficeAdminsPagination.totalPages" @click="loadBackofficeAdmins(forms.backofficeAdminsPagination.page + 1)">ถัดไป</button>
            </div>
          </div>
        </section>

        <section v-if="forms.backofficeTab === 'support'" class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 class="text-lg font-black">แจ้งปัญหา</h2>
              <p class="mt-1 text-sm font-semibold text-stone-500 dark:text-stone-400">ตรวจรายละเอียด รูปประกอบ และช่องทางติดต่อกลับ</p>
            </div>
            <span class="rounded-md bg-paper-100 px-3 py-1 text-xs font-black text-stone-600 dark:bg-stone-800 dark:text-stone-300">
              {{ supportPagination.total }} รายการ
            </span>
          </div>

          <form class="mt-4 grid gap-2 sm:grid-cols-[12rem_minmax(0,1fr)_auto]" @submit.prevent="applyBackofficeSupportFilters">
            <select v-model="forms.backofficeSupportStatus" class="h-10 rounded-md border border-stone-200 bg-paper-50 px-3 text-sm font-bold dark:border-stone-700 dark:bg-stone-800" @change="applyBackofficeSupportFilters">
              <option value="">ทุกสถานะ</option>
              <option value="new">ใหม่</option>
              <option value="in_progress">กำลังตรวจสอบ</option>
              <option value="resolved">แก้ไขแล้ว</option>
            </select>
            <input v-model="forms.backofficeSupportSearch" class="h-10 rounded-md border border-stone-200 bg-paper-50 px-3 text-sm font-bold dark:border-stone-700 dark:bg-stone-800" placeholder="ค้นหาเลขรายการ ชื่อปัญหา หรือติดต่อกลับ" />
            <button class="inline-flex h-10 items-center justify-center gap-2 rounded-md bg-court-500 px-4 text-sm font-black text-white">
              <Search class="h-4 w-4" />
              ค้นหา
            </button>
          </form>

          <div class="mt-4 grid gap-2">
            <button
              v-for="issue in supportIssues"
              :key="issue.id"
              class="grid gap-3 rounded-md border border-stone-200 bg-paper-50 p-3 text-left transition hover:border-court-500 dark:border-stone-700 dark:bg-stone-800 sm:grid-cols-[1fr_auto] sm:items-center"
              @click="openBackofficeSupportIssue(issue.id)"
            >
              <div class="min-w-0">
                <div class="flex flex-wrap items-center gap-2">
                  <p class="truncate font-black">{{ issue.title }}</p>
                  <span class="rounded-md px-2 py-1 text-xs font-black" :class="supportStatusClass(issue.status)">{{ supportStatusText(issue.status) }}</span>
                </div>
                <p class="mt-1 line-clamp-2 text-sm font-semibold text-stone-600 dark:text-stone-300">{{ issue.details }}</p>
                <p class="mt-1 text-xs font-semibold text-stone-500">{{ issue.id }} · {{ issue.contact }} · {{ issue.imageCount }} รูป</p>
              </div>
              <span class="text-xs font-black text-stone-500">{{ issue.createdAt }}</span>
            </button>
            <p v-if="!supportIssues.length" class="rounded-md bg-paper-100 p-4 text-sm font-semibold text-stone-500 dark:bg-stone-800">ไม่พบรายการแจ้งปัญหา</p>
          </div>

          <div v-if="supportPagination.totalPages > 1" class="mt-4 flex items-center justify-between gap-3 border-t border-stone-200 pt-3 text-sm dark:border-stone-800">
            <button class="h-9 rounded-md border border-stone-200 px-3 font-black disabled:opacity-40 dark:border-stone-700" :disabled="supportPagination.page <= 1" @click="loadBackofficeSupportIssues(supportPagination.page - 1)">ก่อนหน้า</button>
            <span class="font-black">หน้า {{ supportPagination.page }} / {{ supportPagination.totalPages }}</span>
            <button class="h-9 rounded-md border border-stone-200 px-3 font-black disabled:opacity-40 dark:border-stone-700" :disabled="supportPagination.page >= supportPagination.totalPages" @click="loadBackofficeSupportIssues(supportPagination.page + 1)">ถัดไป</button>
          </div>
        </section>

        <section v-if="forms.backofficeTab === 'slipok_logs'" class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
          <div class="flex flex-wrap items-start justify-between gap-3">
            <div>
              <h2 class="text-lg font-black">OKSlip request / response log</h2>
              <p class="mt-1 text-sm font-semibold text-stone-500 dark:text-stone-400">แสดงทั้งเหตุผลก่อนส่ง, การตรวจ quota และผลตอบกลับจาก OKSlip โดยไม่เก็บไฟล์รูปสลิป เก็บเฉพาะขนาดกับ SHA-256 สำหรับใช้อ้างอิงหลักฐาน</p>
            </div>
            <span class="rounded-md bg-paper-100 px-3 py-1 text-xs font-black text-stone-600 dark:bg-stone-800 dark:text-stone-300">{{ slipOKLogsPagination.total }} รายการ</span>
          </div>

          <form class="mt-4 grid gap-2 sm:grid-cols-2 lg:grid-cols-[minmax(12rem,1.5fr)_10rem_10rem_minmax(12rem,1fr)_auto]" @submit.prevent="applyBackofficeSlipOKLogFilters">
            <div>
              <input v-model="forms.backofficeSlipOKLogsUserSearch" list="slipok-admin-options" class="h-10 w-full rounded-md border border-stone-200 bg-paper-50 px-3 text-sm font-bold dark:border-stone-700 dark:bg-stone-800" placeholder="ค้นหา User ทั้งหมด" @input="loadBackofficeAdminOptions($event.target.value)" @change="selectAdminFilter('slipok', $event.target.value)" />
              <datalist id="slipok-admin-options"><option v-for="user in forms.backofficeAdminOptions" :key="user.id" :value="user.email">{{ user.name }}</option></datalist>
            </div>
            <select v-model="forms.backofficeSlipOKLogsSystem" class="h-10 rounded-md border border-stone-200 bg-paper-50 px-3 text-sm font-bold dark:border-stone-700 dark:bg-stone-800" @change="applyBackofficeSlipOKLogFilters">
              <option value="">ทุกระบบ</option>
              <option value="booking">ระบบจอง</option>
              <option value="coin_shop">ซื้อ Coin/แพ็กเกจ</option>
            </select>
            <select v-model="forms.backofficeSlipOKLogsStatus" class="h-10 rounded-md border border-stone-200 bg-paper-50 px-3 text-sm font-bold dark:border-stone-700 dark:bg-stone-800" @change="applyBackofficeSlipOKLogFilters">
              <option value="">ทุกผลตรวจ</option>
              <option value="passed">ผ่าน</option>
              <option value="failed">ไม่ผ่าน</option>
              <option value="manual_review">Manual/Error</option>
              <option value="disabled">ปิดใช้งาน</option>
              <option value="config_not_ready">ตั้งค่าไม่ครบ</option>
              <option value="quota_error">ตรวจโควตาไม่ได้</option>
              <option value="cap_reached">โควตาเต็ม</option>
            </select>
            <input v-model="forms.backofficeSlipOKLogsSearch" class="h-10 rounded-md border border-stone-200 bg-paper-50 px-3 text-sm font-bold dark:border-stone-700 dark:bg-stone-800" placeholder="ค้นหา code, transRef, error หรือเลขอ้างอิง" />
            <button class="inline-flex h-10 items-center justify-center gap-2 rounded-md bg-court-500 px-4 text-sm font-black text-white"><Search class="h-4 w-4" />กรอง</button>
          </form>

          <div class="mt-4 grid gap-3">
            <article v-for="item in slipOKLogs" :key="item.id" class="rounded-lg border border-stone-200 bg-paper-50 p-3 dark:border-stone-700 dark:bg-stone-800">
              <div class="flex flex-wrap items-start justify-between gap-3">
                <div class="min-w-0">
                  <div class="flex flex-wrap items-center gap-2">
                    <p class="break-all font-black">{{ item.adminEmail || item.adminId || 'ไม่ระบุ User' }}</p>
                    <span class="rounded-md px-2 py-1 text-xs font-black" :class="slipOKStatusClass(item.resultStatus)">{{ slipOKStatusText(item.resultStatus) }}</span>
                    <span class="rounded-md bg-white px-2 py-1 text-xs font-black dark:bg-stone-900">{{ item.sourceSystem === 'booking' ? 'ระบบจอง' : 'ซื้อ Coin/แพ็กเกจ' }}</span>
                  </div>
                  <p class="mt-1 break-all text-xs font-semibold text-stone-500 dark:text-stone-400">Ref: {{ item.referenceId || '-' }} · TransRef: {{ item.transRef || '-' }}</p>
                </div>
                <p class="text-xs font-black text-stone-500">{{ item.createdAt }}</p>
              </div>
              <div class="mt-3 grid grid-cols-2 gap-2 text-xs sm:grid-cols-3 lg:grid-cols-6">
                <div class="rounded-md bg-white p-2 dark:bg-stone-900"><span class="block text-stone-400">HTTP</span><strong>{{ item.httpStatus || 'ไม่มี response' }}</strong></div>
                <div class="rounded-md bg-white p-2 dark:bg-stone-900"><span class="block text-stone-400">OKSlip code</span><strong>{{ item.providerCode || 0 }}</strong></div>
                <div class="rounded-md bg-white p-2 dark:bg-stone-900"><span class="block text-stone-400">ยอดที่ส่ง</span><strong>฿{{ Number(item.expectedAmountThb || 0).toLocaleString('th-TH') }}</strong></div>
                <div class="rounded-md bg-white p-2 dark:bg-stone-900"><span class="block text-stone-400">ยอดที่พบ</span><strong>{{ item.detectedAmountThb == null ? '-' : `฿${Number(item.detectedAmountThb).toLocaleString('th-TH')}` }}</strong></div>
                <div class="rounded-md bg-white p-2 dark:bg-stone-900"><span class="block text-stone-400">ผู้รับ</span><strong class="break-all">{{ item.detectedReceiver || '-' }}</strong></div>
                <div class="rounded-md bg-white p-2 dark:bg-stone-900"><span class="block text-stone-400">เวลา API</span><strong>{{ Number(item.durationMs || 0).toLocaleString('th-TH') }} ms</strong></div>
              </div>
              <p class="mt-2 rounded-md px-3 py-2 text-xs font-bold" :class="item.resultStatus === 'passed' ? 'bg-court-500/10 text-court-700 dark:text-court-300' : 'bg-amber-100 text-amber-900 dark:bg-amber-950/40 dark:text-amber-200'">{{ item.resultNote || 'ไม่มีข้อความตอบกลับ' }}</p>
              <details class="mt-2 rounded-md border border-stone-200 bg-white dark:border-stone-700 dark:bg-stone-900">
                <summary class="cursor-pointer px-3 py-2 text-xs font-black">ดูข้อมูลที่ส่งและ response ฉบับเต็ม</summary>
                <div class="grid gap-2 border-t border-stone-200 p-3 dark:border-stone-700 lg:grid-cols-2">
                  <div class="min-w-0"><p class="mb-1 text-xs font-black">Request · {{ item.requestMethod }} {{ item.requestUrl }}</p><pre class="max-h-72 overflow-auto whitespace-pre-wrap break-all rounded-md bg-stone-950 p-3 text-[11px] text-stone-100">{{ prettyPayload(item.requestPayload) }}</pre></div>
                  <div class="min-w-0"><p class="mb-1 text-xs font-black">Response · HTTP {{ item.httpStatus || 0 }} / code {{ item.providerCode || 0 }}</p><pre class="max-h-72 overflow-auto whitespace-pre-wrap break-all rounded-md bg-stone-950 p-3 text-[11px] text-stone-100">{{ prettyPayload(item.responsePayload) }}</pre></div>
                </div>
              </details>
            </article>
            <p v-if="!slipOKLogs.length" class="rounded-md bg-paper-100 p-5 text-center text-sm font-semibold text-stone-500 dark:bg-stone-800">ยังไม่มี OKSlip log ตามตัวกรองนี้</p>
          </div>

          <div class="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-stone-200 pt-3 text-sm dark:border-stone-800">
            <select v-model.number="forms.backofficeSlipOKLogsPageSize" class="h-9 rounded-md border border-stone-200 bg-paper-50 px-3 font-black dark:border-stone-700 dark:bg-stone-800" aria-label="จำนวน OKSlip log ต่อหน้า" @change="loadBackofficeSlipOKLogs(1)">
              <option :value="10">10 / หน้า</option><option :value="20">20 / หน้า</option><option :value="50">50 / หน้า</option>
            </select>
            <div class="flex items-center gap-2">
              <button class="h-9 rounded-md border border-stone-200 px-3 font-black disabled:opacity-40 dark:border-stone-700" :disabled="slipOKLogsPagination.page <= 1" @click="loadBackofficeSlipOKLogs(slipOKLogsPagination.page - 1)">ก่อนหน้า</button>
              <span class="font-black">หน้า {{ slipOKLogsPagination.totalPages ? slipOKLogsPagination.page : 0 }} / {{ slipOKLogsPagination.totalPages }}</span>
              <button class="h-9 rounded-md border border-stone-200 px-3 font-black disabled:opacity-40 dark:border-stone-700" :disabled="slipOKLogsPagination.page >= slipOKLogsPagination.totalPages" @click="loadBackofficeSlipOKLogs(slipOKLogsPagination.page + 1)">ถัดไป</button>
            </div>
          </div>
        </section>

        <section v-if="forms.backofficeTab === 'activity'" class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h2 class="text-lg font-black">Activity log</h2>
            <span class="rounded-md bg-paper-100 px-3 py-1 text-xs font-black text-stone-600 dark:bg-stone-800 dark:text-stone-300">
              {{ activityPagination.total }} รายการ
            </span>
          </div>
          <p class="mt-1 text-sm font-semibold text-stone-500 dark:text-stone-400">บันทึกทุก action ที่เกี่ยวกับเงินและ coin เพื่อใช้ตรวจสอบย้อนหลัง</p>
          <form class="mt-3 grid gap-2 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto]" @submit.prevent="applyBackofficeActivityFilters">
            <label class="grid gap-1 text-xs font-black text-stone-500 dark:text-stone-400">
              User
              <input v-model="forms.backofficeActivityUserSearch" list="activity-admin-options" class="h-10 rounded-md border border-stone-200 bg-paper-50 px-3 text-sm font-bold text-stone-900 dark:border-stone-700 dark:bg-stone-800 dark:text-stone-100" placeholder="ค้นหา User ทั้งหมด" @input="loadBackofficeAdminOptions($event.target.value)" @change="selectAdminFilter('activity', $event.target.value)" />
              <datalist id="activity-admin-options"><option v-for="user in forms.backofficeAdminOptions" :key="user.id" :value="user.email">{{ user.name }}</option></datalist>
            </label>
            <label class="grid gap-1 text-xs font-black text-stone-500 dark:text-stone-400">
              Session
              <select
                v-model="forms.backofficeActivitySessionId"
                class="h-10 rounded-md border border-stone-200 bg-paper-50 px-3 text-sm font-bold text-stone-900 dark:border-stone-700 dark:bg-stone-800 dark:text-stone-100"
                :disabled="!forms.backofficeActivityUserId"
              >
                <option value="">{{ forms.backofficeActivityUserId ? 'Session ทั้งหมด' : 'เลือก User ก่อน' }}</option>
                <option v-for="session in forms.backofficeActivitySessionOptions" :key="session.id" :value="session.id">{{ session.label }}</option>
              </select>
            </label>
            <button class="mt-auto inline-flex h-10 items-center justify-center gap-2 rounded-md bg-court-500 px-4 text-sm font-black text-white">
              <Search class="h-4 w-4" />
              กรอง
            </button>
          </form>
          <div class="mt-3 grid gap-2">
            <article v-for="item in logs" :key="item.id" class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
              <div class="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <p class="font-black">{{ activityText(item.action) }}</p>
                  <p class="mt-1 text-xs font-semibold text-stone-500 dark:text-stone-400">{{ item.actorType }}: {{ item.actorId }} · {{ item.targetType }} {{ item.targetId }}</p>
                </div>
                <span class="rounded-md bg-white px-2 py-1 text-xs font-black text-stone-500 dark:bg-stone-900 dark:text-stone-300">{{ item.createdAt }}</span>
              </div>
              <p class="mt-2 rounded-md bg-white p-2 text-xs font-semibold text-stone-500 dark:bg-stone-900 dark:text-stone-300">{{ activityDetails(item.details) }}</p>
            </article>
            <p v-if="!logs.length" class="rounded-md bg-paper-100 p-4 text-sm font-semibold text-stone-500 dark:bg-stone-800">ยังไม่มี Activity log</p>
          </div>
          <div v-if="activityPagination.totalPages > 1" class="mt-4 flex items-center justify-between gap-3 border-t border-stone-200 pt-3 text-sm dark:border-stone-800">
            <button
              class="h-9 rounded-md border border-stone-200 px-3 font-black disabled:opacity-40 dark:border-stone-700"
              :disabled="activityPagination.page <= 1"
              @click="loadBackofficeActivityLogs(activityPagination.page - 1)"
            >
              ก่อนหน้า
            </button>
            <span class="font-black">หน้า {{ activityPagination.page }} / {{ activityPagination.totalPages }}</span>
            <button
              class="h-9 rounded-md border border-stone-200 px-3 font-black disabled:opacity-40 dark:border-stone-700"
              :disabled="activityPagination.page >= activityPagination.totalPages"
              @click="loadBackofficeActivityLogs(activityPagination.page + 1)"
            >
              ถัดไป
            </button>
          </div>
        </section>

        <section v-if="forms.backofficeTab === 'orders'" class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
          <div class="flex items-center justify-between gap-3">
            <h2 class="text-lg font-black">Coin ledger</h2>
            <span class="rounded-md bg-paper-100 px-3 py-1 text-xs font-black text-stone-600 dark:bg-stone-800 dark:text-stone-300">{{ ledgerPagination.total }} รายการ</span>
          </div>
          <div class="mt-3 grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
            <div v-for="item in ledger" :key="item.id" class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
              <div class="flex items-center justify-between gap-3">
                <p class="font-black" :class="item.delta > 0 ? 'text-court-700 dark:text-court-300' : 'text-red-700 dark:text-red-300'">{{ item.delta > 0 ? '+' : '' }}{{ item.delta }}</p>
                <p class="text-xs text-stone-500">{{ item.createdAt }}</p>
              </div>
              <p class="mt-1 truncate text-sm font-semibold">{{ item.adminEmail }}</p>
              <p class="mt-1 text-xs text-stone-500">{{ item.reason }} · balance {{ item.balance }}</p>
            </div>
            <p v-if="!ledger.length" class="rounded-md bg-paper-100 p-4 text-sm font-semibold text-stone-500 dark:bg-stone-800">ยังไม่มี coin ledger</p>
          </div>
          <div v-if="ledgerPagination.total > 0" class="mt-4 grid gap-3 border-t border-stone-200 pt-3 text-sm dark:border-stone-800 sm:grid-cols-[auto_1fr_auto] sm:items-center">
            <select v-model.number="forms.backofficeLedgerPageSize" class="h-9 rounded-md border border-stone-200 bg-paper-50 px-3 font-black dark:border-stone-700 dark:bg-stone-800" aria-label="จำนวน Coin ledger ต่อหน้า" @change="loadBackofficeCoinLedger(1)">
              <option :value="10">10 รายการ</option>
              <option :value="20">20 รายการ</option>
              <option :value="50">50 รายการ</option>
            </select>
            <span class="text-center font-black">หน้า {{ ledgerPagination.page }} / {{ Math.max(1, ledgerPagination.totalPages) }}</span>
            <div class="grid grid-cols-2 gap-2">
              <button class="h-9 rounded-md border border-stone-200 px-3 font-black disabled:opacity-40 dark:border-stone-700" :disabled="ledgerPagination.page <= 1" @click="loadBackofficeCoinLedger(ledgerPagination.page - 1)">ก่อนหน้า</button>
              <button class="h-9 rounded-md border border-stone-200 px-3 font-black disabled:opacity-40 dark:border-stone-700" :disabled="ledgerPagination.page >= ledgerPagination.totalPages" @click="loadBackofficeCoinLedger(ledgerPagination.page + 1)">ถัดไป</button>
            </div>
          </div>
        </section>
      </template>
    </div>

    <div v-if="ui.showBackofficeAdminModal" class="fixed inset-0 z-50 grid place-items-end bg-black/40 p-3 sm:place-items-center">
      <div class="w-full max-w-5xl rounded-lg bg-white p-4 shadow-soft dark:bg-stone-900">
        <div class="flex items-start justify-between gap-3">
          <div class="min-w-0">
            <p class="text-sm font-black text-court-700 dark:text-court-300">Admin DB Preview</p>
            <h2 class="mt-1 truncate text-2xl font-black">{{ adminDetailUser.name || adminDetailUser.email || '-' }}</h2>
            <p class="mt-1 truncate text-sm font-semibold text-stone-500 dark:text-stone-400">{{ adminDetailUser.email }} · {{ adminDetailUser.verified ? 'verified' : 'not verified' }}</p>
          </div>
          <button class="grid h-9 w-9 place-items-center rounded-md border border-stone-200 dark:border-stone-700" aria-label="ปิด modal" @click="ui.showBackofficeAdminModal = false">
            <X class="h-4 w-4" />
          </button>
        </div>

        <div class="mt-4 grid max-h-[74vh] gap-4 overflow-auto pr-1">
          <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
            <article class="rounded-lg border border-stone-200 p-3 dark:border-stone-700">
              <p class="text-xs font-bold text-stone-500 dark:text-stone-400">Coin ที่เหลือ</p>
              <p class="mt-2 text-2xl font-black tabular-nums">{{ Number(adminDetailUser.coins || 0).toLocaleString('th-TH') }}</p>
            </article>
            <article class="rounded-lg border border-stone-200 p-3 dark:border-stone-700">
              <p class="text-xs font-bold text-stone-500 dark:text-stone-400">Session</p>
              <p class="mt-2 text-2xl font-black tabular-nums">{{ adminDetailSessionPagination.total }}</p>
            </article>
            <article class="rounded-lg border border-stone-200 p-3 dark:border-stone-700">
              <p class="text-xs font-bold text-stone-500 dark:text-stone-400">รายการซื้อ coin</p>
              <p class="mt-2 text-2xl font-black tabular-nums">{{ adminDetailOrderPagination.total }}</p>
            </article>
            <article class="rounded-lg border border-stone-200 p-3 dark:border-stone-700">
              <p class="text-xs font-bold text-stone-500 dark:text-stone-400">สมัครเมื่อ</p>
              <p class="mt-2 text-sm font-black">{{ adminDetailUser.createdAt || '-' }}</p>
            </article>
          </div>

          <section class="rounded-lg border border-sky-200 bg-sky-50/70 p-4 dark:border-sky-900/70 dark:bg-sky-950/20" data-testid="admin-slipok-usage">
            <div class="flex flex-wrap items-start justify-between gap-3">
              <div>
                <h3 class="font-black text-sky-950 dark:text-sky-100">การใช้งาน Auto Slip ของระบบจอง</h3>
                <p class="mt-1 text-xs font-semibold text-sky-800/70 dark:text-sky-200/70">ยอดใช้จองสนามของบัญชีนี้ตามเดือนเวลาไทย · โควตาผู้ให้บริการแสดงแยกต่างหาก</p>
              </div>
              <div class="flex flex-wrap items-end gap-2">
                <label class="grid gap-1 text-xs font-black text-stone-500 dark:text-stone-300">
                  เลือกเดือน
                  <input v-model="forms.backofficeAdminSlipOKMonth" type="month" class="h-10 rounded-md border border-sky-200 bg-white px-3 text-sm font-black text-stone-900 dark:border-sky-900 dark:bg-stone-900 dark:text-white" @change="loadBackofficeAdminSlipOKUsage(forms.backofficeAdminSlipOKMonth, false)" />
                </label>
                <button type="button" class="inline-flex h-10 items-center gap-2 rounded-md border border-sky-300 bg-white px-3 text-xs font-black text-sky-800 disabled:opacity-50 dark:border-sky-800 dark:bg-stone-900 dark:text-sky-200" :disabled="forms.backofficeAdminSlipOKLoading" @click="loadBackofficeAdminSlipOKUsage(forms.backofficeAdminSlipOKMonth, true)">
                  <RefreshCw class="h-4 w-4" :class="forms.backofficeAdminSlipOKLoading ? 'animate-spin' : ''" />รีเฟรชโควตาจริง
                </button>
              </div>
            </div>

            <div v-if="forms.backofficeAdminSlipOKLoading && !forms.backofficeAdminSlipOKUsage" class="mt-3 rounded-md bg-white p-4 text-sm font-bold text-stone-500 dark:bg-stone-900">กำลังโหลดข้อมูล Auto Slip…</div>
            <div v-else class="mt-3 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
              <article class="rounded-md bg-white p-3 dark:bg-stone-900">
                <p class="text-xs font-bold text-stone-500">ใช้ใน {{ formatSlipOKMonth(adminSlipOKUsage.month || forms.backofficeAdminSlipOKMonth) }} · จองสนาม</p>
                <p class="mt-2 text-2xl font-black tabular-nums">{{ Number(adminSlipOKUsage.used || 0).toLocaleString('th-TH') }} <small class="text-xs text-stone-500">ครั้ง</small></p>
                <p class="mt-1 text-xs font-semibold text-stone-500"><template v-if="adminSlipOKUsage.limitEnabled">เทียบเพดานปัจจุบัน: คงเหลือ {{ Number(adminSlipOKUsage.remaining || 0).toLocaleString('th-TH') }} / {{ Number(adminSlipOKUsage.limit || 0).toLocaleString('th-TH') }}</template><template v-else>ไม่จำกัดภายใน LiveMatch</template></p>
              </article>
              <article class="rounded-md bg-white p-3 dark:bg-stone-900">
                <p class="text-xs font-bold text-stone-500">ใช้สะสมที่มีประวัติ</p>
                <p class="mt-2 text-2xl font-black tabular-nums">{{ Number(adminSlipOKUsage.totalUsed || 0).toLocaleString('th-TH') }} <small class="text-xs text-stone-500">ครั้ง</small></p>
                <p class="mt-1 text-xs font-semibold text-stone-500">{{ Number(adminSlipOKUsage.history?.length || 0).toLocaleString('th-TH') }} เดือน</p>
              </article>
              <article class="rounded-md bg-white p-3 dark:bg-stone-900">
                <p class="text-xs font-bold text-stone-500">โควตา SlipOK จริง · คงเหลือ</p>
                <p class="mt-2 text-2xl font-black tabular-nums" :class="adminSlipOKProvider.available && Number(adminSlipOKProvider.remaining || 0) <= 0 ? 'text-red-600' : 'text-sky-700 dark:text-sky-300'">{{ adminSlipOKProvider.available ? Number(adminSlipOKProvider.remaining || 0).toLocaleString('th-TH') : '-' }} <small class="text-xs text-stone-500">ครั้ง</small></p>
                <p class="mt-1 text-xs font-semibold text-stone-500">จำนวนคงเหลือจากผู้ให้บริการ · แยกจากยอดใช้รายเดือน</p>
              </article>
              <article class="rounded-md bg-white p-3 dark:bg-stone-900">
                <p class="text-xs font-bold text-stone-500">สถานะการเชื่อมต่อ</p>
                <p class="mt-2 font-black" :class="adminSlipOKProvider.available ? 'text-court-700 dark:text-court-300' : 'text-amber-700 dark:text-amber-300'">{{ adminSlipOKProvider.available ? 'เชื่อมต่อ SlipOK แล้ว' : adminSlipOKUsage.configured ? 'ตรวจโควตาไม่สำเร็จ' : 'ยังตั้งค่าไม่ครบ' }}</p>
                <p v-if="adminSlipOKProvider.overQuota" class="mt-1 text-xs font-black text-red-600">ใช้เกินโควตา {{ Number(adminSlipOKProvider.overQuota).toLocaleString('th-TH') }} ครั้ง</p>
                <p v-else-if="adminSlipOKProvider.error" class="mt-1 line-clamp-2 text-xs font-semibold text-amber-700 dark:text-amber-300">{{ adminSlipOKProvider.error }}</p>
              </article>
            </div>

            <details v-if="adminSlipOKUsage.history?.length" class="mt-3 rounded-md border border-sky-200 bg-white dark:border-sky-900 dark:bg-stone-900">
              <summary class="cursor-pointer px-3 py-2 text-sm font-black">ดูยอดใช้ย้อนหลังทุกเดือน</summary>
              <div class="grid gap-2 border-t border-sky-100 p-3 dark:border-sky-900 sm:grid-cols-2 lg:grid-cols-3">
                <button v-for="item in adminSlipOKUsage.history" :key="item.month" type="button" class="flex items-center justify-between rounded-md bg-paper-100 px-3 py-2 text-left text-sm font-bold dark:bg-stone-800" @click="forms.backofficeAdminSlipOKMonth = item.month; loadBackofficeAdminSlipOKUsage(item.month, false)">
                  <span>{{ formatSlipOKMonth(item.month) }}</span><strong>{{ Number(item.used || 0).toLocaleString('th-TH') }} ครั้ง</strong>
                </button>
              </div>
            </details>
          </section>

          <section class="rounded-lg border border-court-200 bg-court-500/5 p-4 dark:border-court-900/60">
            <div class="flex flex-wrap items-center justify-between gap-3">
              <div><h3 class="font-black">สิทธิ์ระบบของ Admin</h3><p class="mt-1 text-xs font-semibold text-stone-500">ควบคุมการแสดงการ์ดและป้องกัน API โดยตรง</p></div>
              <button class="inline-flex h-10 items-center gap-2 rounded-md bg-court-500 px-4 text-sm font-black text-white" @click="saveBackofficeAdminFeatures(adminFeatures)"><Save class="h-4 w-4" />บันทึกสิทธิ์</button>
            </div>
            <div class="mt-3 grid gap-3 sm:grid-cols-2">
              <label class="flex items-center justify-between rounded-lg bg-white p-3 font-black dark:bg-stone-800"><span>ระบบสมาชิก <small class="block font-semibold text-stone-500">{{ Number(adminDetail.memberCount || 0).toLocaleString('th-TH') }} คน</small></span><input v-model="adminFeatures.memberEnabled" type="checkbox" class="h-5 w-5" /></label>
              <label class="flex items-center justify-between rounded-lg bg-white p-3 font-black dark:bg-stone-800"><span>ระบบจองสนาม <small class="block font-semibold text-stone-500">{{ Number(adminDetail.bookingCount || 0).toLocaleString('th-TH') }} รายการ</small></span><input v-model="adminFeatures.bookingEnabled" type="checkbox" class="h-5 w-5" /></label>
              <label class="flex items-center justify-between rounded-lg bg-white p-3 font-black dark:bg-stone-800"><span>ระบบ POS <small class="block font-semibold text-stone-500">{{ Number(adminDetail.posSaleCount || 0).toLocaleString('th-TH') }} บิล</small></span><input v-model="adminFeatures.posEnabled" type="checkbox" class="h-5 w-5" /></label>
              <label class="flex items-center justify-between rounded-lg bg-white p-3 font-black dark:bg-stone-800"><span>ระบบจัดแข่ง <small class="block font-semibold text-stone-500">แยกจากระบบ Match</small></span><input v-model="adminFeatures.tournamentEnabled" type="checkbox" class="h-5 w-5" /></label>
            </div>
          </section>

          <section class="grid gap-4 lg:grid-cols-2">
            <article class="rounded-lg border border-stone-200 p-4 dark:border-stone-700">
              <div class="flex items-center justify-between gap-3">
                <div>
                  <h3 class="font-black">ส่วนลดบัญชี</h3>
                  <p class="mt-1 text-xs font-semibold text-stone-500 dark:text-stone-400">คำนวณฝั่ง backend และใช้กับ Session ทุกประเภท</p>
                </div>
                <span v-if="adminBenefits.discountPercent" class="rounded bg-coral-100 px-2 py-1 text-xs font-black text-coral-500">ลด {{ adminBenefits.discountPercent }}%</span>
              </div>
              <label class="mt-3 grid gap-1.5 text-sm font-bold">
                เปอร์เซ็นต์ส่วนลด
                <div class="grid grid-cols-[1fr_auto] items-center gap-2">
                  <input v-model.number="forms.backofficeDiscountPercent" type="number" min="0" max="100" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" />
                  <span class="font-black">%</span>
                </div>
              </label>
              <div class="mt-3 grid grid-cols-2 gap-2 text-xs">
                <div v-for="(price, type) in adminBenefits.pricing" :key="type" class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
                  <p class="font-black">{{ type }}</p>
                  <p class="mt-1 font-semibold text-stone-500"><span v-if="price.discountPercent" class="line-through">{{ price.baseCost }}</span> <strong class="text-stone-900 dark:text-white">{{ price.finalCost }} coin</strong></p>
                </div>
              </div>
              <button class="mt-3 inline-flex h-11 w-full items-center justify-center gap-2 rounded-md bg-court-500 px-4 font-bold text-white" @click="saveBackofficeAdminDiscount">
                <Save class="h-4 w-4" />
                บันทึกส่วนลด
              </button>
            </article>

            <article class="rounded-lg border border-stone-200 p-4 dark:border-stone-700">
              <div class="flex flex-wrap items-start justify-between gap-2">
                <div>
                  <h3 class="font-black">แพ็กเกจรายเดือน</h3>
                  <p class="mt-1 text-xs font-semibold text-stone-500 dark:text-stone-400">สิทธิ์รวมสำหรับ liveMatch และ liveShare</p>
                </div>
                <span v-if="adminSubscription" class="rounded px-2 py-1 text-xs font-black" :class="subscriptionStatusClass(adminSubscription.status)">{{ subscriptionStatusText(adminSubscription.status) }}</span>
              </div>
              <div v-if="adminSubscription" class="mt-3 grid grid-cols-3 gap-2 rounded-md bg-paper-100 p-3 text-center dark:bg-stone-800">
                <div><p class="text-[10px] font-black text-stone-500">ทั้งหมด</p><p class="mt-1 font-black">{{ adminSubscription.totalSessions }}</p></div>
                <div><p class="text-[10px] font-black text-stone-500">ใช้แล้ว</p><p class="mt-1 font-black">{{ adminSubscription.usedSessions }}</p></div>
                <div><p class="text-[10px] font-black text-stone-500">คงเหลือ</p><p class="mt-1 font-black text-court-700 dark:text-court-300">{{ adminSubscription.remaining }}</p></div>
              </div>
              <div class="mt-3 grid gap-3 sm:grid-cols-2">
                <label class="grid gap-1 text-xs font-black text-stone-500 dark:text-stone-400">วันเริ่ม
                  <input v-model="forms.backofficeSubscriptionStartDate" type="date" class="h-10 rounded-md border border-stone-200 bg-paper-50 px-3 text-sm text-stone-900 dark:border-stone-700 dark:bg-stone-800 dark:text-white" />
                </label>
                <label class="grid gap-1 text-xs font-black text-stone-500 dark:text-stone-400">วันสิ้นสุด
                  <input v-model="forms.backofficeSubscriptionEndDate" type="date" class="h-10 rounded-md border border-stone-200 bg-paper-50 px-3 text-sm text-stone-900 dark:border-stone-700 dark:bg-stone-800 dark:text-white" />
                </label>
                <label class="grid gap-1 text-xs font-black text-stone-500 dark:text-stone-400">จำนวน Session
                  <input v-model.number="forms.backofficeSubscriptionTotalSessions" type="number" min="1" class="h-10 rounded-md border border-stone-200 bg-paper-50 px-3 text-sm text-stone-900 dark:border-stone-700 dark:bg-stone-800 dark:text-white" />
                </label>
                <label class="grid gap-1 text-xs font-black text-stone-500 dark:text-stone-400">ยอดชำระ (บาท)
                  <input v-model.number="forms.backofficeSubscriptionPaidAmountThb" type="number" min="0" class="h-10 rounded-md border border-stone-200 bg-paper-50 px-3 text-sm text-stone-900 dark:border-stone-700 dark:bg-stone-800 dark:text-white" />
                </label>
                <label class="grid gap-1 text-xs font-black text-stone-500 dark:text-stone-400 sm:col-span-2">หมายเหตุ
                  <input v-model="forms.backofficeSubscriptionNote" class="h-10 rounded-md border border-stone-200 bg-paper-50 px-3 text-sm text-stone-900 dark:border-stone-700 dark:bg-stone-800 dark:text-white" placeholder="เช่น ชำระผ่านโอนธนาคาร" />
                </label>
              </div>
              <div class="mt-3 grid gap-2" :class="adminSubscription ? 'sm:grid-cols-2' : ''">
                <button class="inline-flex h-11 items-center justify-center gap-2 rounded-md bg-court-500 px-4 font-bold text-white" @click="saveBackofficeAdminSubscription">
                  <Save class="h-4 w-4" />
                  {{ adminSubscription ? 'บันทึกการแก้ไข' : 'สร้างแพ็กเกจ' }}
                </button>
                <button v-if="adminSubscription" class="inline-flex h-11 items-center justify-center gap-2 rounded-md border border-red-200 px-4 font-bold text-red-700 dark:border-red-900 dark:text-red-300" @click="cancelBackofficeAdminSubscription">
                  <XCircle class="h-4 w-4" />
                  ยกเลิกแพ็กเกจ
                </button>
              </div>
            </article>
          </section>

          <p v-if="forms.backofficeBenefitStatus" class="rounded-md bg-paper-100 px-3 py-2 text-sm font-bold dark:bg-stone-800">{{ forms.backofficeBenefitStatus }}</p>

          <section class="rounded-lg border border-stone-200 p-4 dark:border-stone-700">
            <div class="flex items-center justify-between gap-3">
              <h3 class="font-black">ประวัติแพ็กเกจรายเดือน</h3>
              <span class="rounded-md bg-paper-100 px-2 py-1 text-xs font-black text-stone-500 dark:bg-stone-800 dark:text-stone-300">{{ adminSubscriptionHistory.length }} รอบ</span>
            </div>
            <div class="mt-3 grid gap-2 sm:grid-cols-2">
              <article v-for="item in adminSubscriptionHistory" :key="item.id" class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
                <div class="flex items-start justify-between gap-2">
                  <div>
                    <p class="font-black">{{ item.startDate }} – {{ item.endDate }}</p>
                    <p class="mt-1 text-xs font-semibold text-stone-500">ใช้ {{ item.usedSessions }}/{{ item.totalSessions }} · เหลือ {{ item.remaining }} · ฿{{ Number(item.paidAmountThb || 0).toLocaleString('th-TH') }}</p>
                  </div>
                  <span class="shrink-0 rounded px-2 py-1 text-[11px] font-black" :class="subscriptionStatusClass(item.status)">{{ subscriptionStatusText(item.status) }}</span>
                </div>
                <p v-if="item.note" class="mt-2 text-xs font-semibold text-stone-600 dark:text-stone-300">{{ item.note }}</p>
              </article>
              <p v-if="!adminSubscriptionHistory.length" class="rounded-md bg-paper-100 p-4 text-sm font-semibold text-stone-500 dark:bg-stone-800">ยังไม่มีประวัติแพ็กเกจ</p>
            </div>
          </section>

          <section class="rounded-lg border border-stone-200 p-4 dark:border-stone-700">
            <div class="flex items-center justify-between gap-3">
              <h3 class="font-black">Session ของ admin นี้</h3>
              <span class="rounded-md bg-paper-100 px-2 py-1 text-xs font-black text-stone-500 dark:bg-stone-800 dark:text-stone-300">{{ adminDetailSessionPagination.total }} รายการ</span>
            </div>
            <div class="mt-3 overflow-hidden rounded-md border border-stone-200 dark:border-stone-800">
              <div v-for="session in adminDetailSessions" :key="session.id" class="grid gap-2 border-t border-stone-200 p-3 first:border-t-0 dark:border-stone-800 md:grid-cols-[minmax(0,1fr)_0.55fr_0.55fr_0.55fr_auto] md:items-center">
                <div class="min-w-0">
                  <p class="truncate font-black">{{ session.name }}</p>
                  <p class="mt-1 truncate text-xs font-semibold text-stone-500">{{ session.type || 'liveMatch' }} · {{ session.updatedAt || '-' }}</p>
                </div>
                <p class="text-sm font-black">{{ Number(session.players || 0).toLocaleString('th-TH') }} สมาชิก</p>
                <p class="text-sm font-black">{{ Number(session.matches || 0).toLocaleString('th-TH') }} เกม</p>
                <p class="text-sm font-black">{{ Number(session.revenue || 0).toLocaleString('th-TH') }} บาท</p>
                <div class="grid min-w-44 gap-1.5">
                  <div class="grid grid-cols-2 gap-1.5">
                    <button type="button" class="inline-flex h-9 items-center justify-center gap-1 rounded-md border border-rose-200 px-2 text-xs font-black text-rose-700 disabled:cursor-not-allowed disabled:opacity-35 dark:border-rose-900/60 dark:text-rose-300" :disabled="!session.deletable" @click="openSessionDelete(session, false)">
                      <Trash2 class="h-3.5 w-3.5" />ลบ Session
                    </button>
                    <button type="button" class="inline-flex h-9 items-center justify-center gap-1 rounded-md border border-amber-300 px-2 text-xs font-black text-amber-700 disabled:cursor-not-allowed disabled:opacity-35 dark:border-amber-900/60 dark:text-amber-300" :disabled="!session.deletable || !session.refundAvailable" @click="openSessionDelete(session, true)">
                      <RotateCcw class="h-3.5 w-3.5" />ลบและคืนเงิน
                    </button>
                  </div>
                  <p v-if="session.deleteBlockedReason" class="text-xs font-bold text-rose-700 dark:text-rose-300">{{ session.deleteBlockedReason }}</p>
                  <p v-else-if="session.refundAvailable" class="text-xs font-bold text-court-700 dark:text-court-300">{{ session.refundDescription }}</p>
                  <p v-else class="text-xs font-semibold text-stone-500">ไม่มีค่าบริการที่คืนได้</p>
                </div>
              </div>
              <p v-if="!adminDetailSessions.length" class="p-4 text-sm font-semibold text-stone-500">ยังไม่มี session</p>
            </div>
            <div v-if="adminDetailSessionPagination.total > 0" class="mt-3 grid gap-2 text-sm sm:grid-cols-[auto_1fr_auto] sm:items-center">
              <select v-model.number="adminDetailSessionPagination.pageSize" class="h-9 rounded-md border border-stone-200 bg-paper-50 px-3 font-black dark:border-stone-700 dark:bg-stone-800" aria-label="จำนวน Session ต่อหน้า" @change="loadBackofficeAdminDetailPage('session', 1)">
                <option :value="5">5 / หน้า</option><option :value="10">10 / หน้า</option><option :value="20">20 / หน้า</option><option :value="50">50 / หน้า</option>
              </select>
              <span class="text-center font-black">หน้า {{ adminDetailSessionPagination.page }} / {{ Math.max(1, adminDetailSessionPagination.totalPages) }}</span>
              <div class="grid grid-cols-2 gap-2">
                <button type="button" class="h-9 rounded-md border border-stone-200 px-3 font-black disabled:opacity-40 dark:border-stone-700" :disabled="adminDetailSessionPagination.page <= 1" @click="loadBackofficeAdminDetailPage('session', adminDetailSessionPagination.page - 1)">ก่อนหน้า</button>
                <button type="button" class="h-9 rounded-md border border-stone-200 px-3 font-black disabled:opacity-40 dark:border-stone-700" :disabled="adminDetailSessionPagination.page >= adminDetailSessionPagination.totalPages" @click="loadBackofficeAdminDetailPage('session', adminDetailSessionPagination.page + 1)">ถัดไป</button>
              </div>
            </div>
          </section>

          <div class="grid gap-4 lg:grid-cols-2">
            <section class="rounded-lg border border-stone-200 p-4 dark:border-stone-700">
              <div class="flex items-center justify-between gap-2"><h3 class="font-black">รายการซื้อ coin</h3><span class="text-xs font-black text-stone-500">{{ adminDetailOrderPagination.total }} รายการ</span></div>
              <div class="mt-3 grid gap-2">
                <div v-for="order in adminDetailOrders" :key="order.id" class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
                  <div class="flex items-center justify-between gap-3">
                    <p class="font-black">฿{{ Number(order.priceThb || 0).toLocaleString('th-TH') }} / {{ Number(order.coins || 0).toLocaleString('th-TH') }} coin</p>
                    <span class="rounded-md px-2 py-1 text-xs font-black" :class="coinOrderStatusClass(order.status)">{{ coinOrderStatusText(order.status) }}</span>
                  </div>
                  <p class="mt-1 text-xs font-semibold text-stone-500">{{ order.createdAt }}</p>
                </div>
                <p v-if="!adminDetailOrders.length" class="rounded-md bg-paper-100 p-4 text-sm font-semibold text-stone-500 dark:bg-stone-800">ยังไม่มีรายการซื้อ coin</p>
              </div>
              <div v-if="adminDetailOrderPagination.total > 0" class="mt-3 grid gap-2 text-sm">
                <div class="flex items-center justify-between gap-2"><select v-model.number="adminDetailOrderPagination.pageSize" class="h-9 rounded-md border border-stone-200 bg-paper-50 px-2 font-black dark:border-stone-700 dark:bg-stone-800" aria-label="จำนวนรายการซื้อ Coin ต่อหน้า" @change="loadBackofficeAdminDetailPage('order', 1)"><option :value="5">5 / หน้า</option><option :value="10">10 / หน้า</option><option :value="20">20 / หน้า</option><option :value="50">50 / หน้า</option></select><span class="font-black">หน้า {{ adminDetailOrderPagination.page }} / {{ Math.max(1, adminDetailOrderPagination.totalPages) }}</span></div>
                <div class="grid grid-cols-2 gap-2"><button type="button" class="h-9 rounded-md border border-stone-200 font-black disabled:opacity-40 dark:border-stone-700" :disabled="adminDetailOrderPagination.page <= 1" @click="loadBackofficeAdminDetailPage('order', adminDetailOrderPagination.page - 1)">ก่อนหน้า</button><button type="button" class="h-9 rounded-md border border-stone-200 font-black disabled:opacity-40 dark:border-stone-700" :disabled="adminDetailOrderPagination.page >= adminDetailOrderPagination.totalPages" @click="loadBackofficeAdminDetailPage('order', adminDetailOrderPagination.page + 1)">ถัดไป</button></div>
              </div>
            </section>

            <section class="rounded-lg border border-stone-200 p-4 dark:border-stone-700">
              <div class="flex items-center justify-between gap-2"><h3 class="font-black">Coin ledger</h3><span class="text-xs font-black text-stone-500">{{ adminDetailLedgerPagination.total }} รายการ</span></div>
              <div class="mt-3 grid gap-2">
                <div v-for="item in adminDetailLedger" :key="item.id" class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
                  <div class="flex items-center justify-between gap-3">
                    <p class="font-black">{{ item.reason }}</p>
                    <p class="font-black tabular-nums" :class="item.delta > 0 ? 'text-court-700 dark:text-court-300' : 'text-red-700 dark:text-red-300'">{{ item.delta > 0 ? '+' : '' }}{{ item.delta }}</p>
                  </div>
                  <p class="mt-1 text-xs font-semibold text-stone-500">{{ item.createdAt }} · คงเหลือ {{ item.balance }}</p>
                </div>
                <p v-if="!adminDetailLedger.length" class="rounded-md bg-paper-100 p-4 text-sm font-semibold text-stone-500 dark:bg-stone-800">ยังไม่มี coin ledger</p>
              </div>
              <div v-if="adminDetailLedgerPagination.total > 0" class="mt-3 grid gap-2 text-sm">
                <div class="flex items-center justify-between gap-2"><select v-model.number="adminDetailLedgerPagination.pageSize" class="h-9 rounded-md border border-stone-200 bg-paper-50 px-2 font-black dark:border-stone-700 dark:bg-stone-800" aria-label="จำนวน Coin ledger ต่อหน้าในรายละเอียด Admin" @change="loadBackofficeAdminDetailPage('ledger', 1)"><option :value="5">5 / หน้า</option><option :value="10">10 / หน้า</option><option :value="20">20 / หน้า</option><option :value="50">50 / หน้า</option></select><span class="font-black">หน้า {{ adminDetailLedgerPagination.page }} / {{ Math.max(1, adminDetailLedgerPagination.totalPages) }}</span></div>
                <div class="grid grid-cols-2 gap-2"><button type="button" class="h-9 rounded-md border border-stone-200 font-black disabled:opacity-40 dark:border-stone-700" :disabled="adminDetailLedgerPagination.page <= 1" @click="loadBackofficeAdminDetailPage('ledger', adminDetailLedgerPagination.page - 1)">ก่อนหน้า</button><button type="button" class="h-9 rounded-md border border-stone-200 font-black disabled:opacity-40 dark:border-stone-700" :disabled="adminDetailLedgerPagination.page >= adminDetailLedgerPagination.totalPages" @click="loadBackofficeAdminDetailPage('ledger', adminDetailLedgerPagination.page + 1)">ถัดไป</button></div>
              </div>
            </section>
          </div>
        </div>
      </div>
    </div>

    <div v-if="sessionDeleteTarget" class="fixed inset-0 z-[70] grid place-items-end bg-black/60 p-3 sm:place-items-center" role="dialog" aria-modal="true" aria-labelledby="delete-session-title" @click.self="closeSessionDelete">
      <div class="w-full max-w-md rounded-lg bg-white p-4 shadow-soft dark:bg-stone-900">
        <div class="flex items-start justify-between gap-3">
          <div>
            <p class="text-xs font-black uppercase tracking-wider" :class="sessionDeleteRefund ? 'text-amber-700 dark:text-amber-300' : 'text-rose-700 dark:text-rose-300'">{{ sessionDeleteRefund ? 'ลบและคืนค่าบริการ' : 'ลบถาวร' }}</p>
            <h2 id="delete-session-title" class="mt-1 text-xl font-black">{{ sessionDeleteTarget.name }}</h2>
          </div>
          <button class="grid h-9 w-9 place-items-center rounded-md border border-stone-200 disabled:opacity-40 dark:border-stone-700" aria-label="ปิด modal" :disabled="sessionDeleteSaving" @click="closeSessionDelete"><X class="h-4 w-4" /></button>
        </div>
        <div class="mt-4 rounded-lg p-4 text-sm font-bold" :class="sessionDeleteRefund ? 'bg-amber-50 text-amber-900 dark:bg-amber-950/25 dark:text-amber-200' : 'bg-rose-50 text-rose-800 dark:bg-rose-950/25 dark:text-rose-200'">
          <p v-if="sessionDeleteRefund">Session และข้อมูลทั้งหมดจะถูกลบถาวร พร้อม {{ sessionDeleteTarget.refundDescription }}</p>
          <p v-else>Session และข้อมูลทั้งหมดจะถูกลบถาวร โดยไม่คืน Coin หรือสิทธิ์แพ็กเกจ</p>
        </div>
        <p class="mt-3 text-xs font-semibold text-stone-500">การดำเนินการนี้ย้อนกลับไม่ได้ และจะถูกบันทึกใน Activity log</p>
        <p v-if="sessionDeleteError" class="mt-3 rounded-md bg-rose-50 p-3 text-sm font-bold text-rose-700 dark:bg-rose-950/30 dark:text-rose-200">{{ sessionDeleteError }}</p>
        <div class="mt-4 grid grid-cols-2 gap-2">
          <button class="h-11 rounded-md border border-stone-200 font-bold disabled:opacity-40 dark:border-stone-700" :disabled="sessionDeleteSaving" @click="closeSessionDelete">ยกเลิก</button>
          <button class="inline-flex h-11 items-center justify-center gap-2 rounded-md font-black text-white disabled:opacity-40" :class="sessionDeleteRefund ? 'bg-amber-600' : 'bg-rose-600'" :disabled="sessionDeleteSaving" @click="confirmSessionDelete">
            <RefreshCw v-if="sessionDeleteSaving" class="h-4 w-4 animate-spin" />
            {{ sessionDeleteSaving ? 'กำลังดำเนินการ...' : sessionDeleteRefund ? 'ลบและคืนเงิน' : 'ยืนยันลบ' }}
          </button>
        </div>
      </div>
    </div>

    <div v-if="ui.showBackofficeSupportModal && supportIssueDetail" class="fixed inset-0 z-[60] grid place-items-end bg-black/60 p-3 sm:place-items-center" role="dialog" aria-modal="true" aria-label="รายละเอียดแจ้งปัญหา" @click.self="ui.showBackofficeSupportModal = false">
      <div class="max-h-[92vh] w-full max-w-4xl overflow-auto rounded-lg bg-white p-4 shadow-soft dark:bg-stone-900 sm:p-5">
        <div class="flex items-start justify-between gap-3">
          <div class="min-w-0">
            <p class="text-sm font-black text-court-700 dark:text-court-300">{{ supportIssueDetail.id }}</p>
            <h2 class="mt-1 text-xl font-black">{{ supportIssueDetail.title }}</h2>
            <p class="mt-1 text-xs font-semibold text-stone-500">{{ supportIssueDetail.createdAt }}</p>
          </div>
          <button class="grid h-9 w-9 shrink-0 place-items-center rounded-md border border-stone-200 dark:border-stone-700" aria-label="ปิด modal" @click="ui.showBackofficeSupportModal = false">
            <X class="h-4 w-4" />
          </button>
        </div>

        <div class="mt-4 grid gap-4 lg:grid-cols-[1fr_0.8fr]">
          <div class="grid content-start gap-3">
            <div class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
              <p class="text-xs font-black text-stone-500">รายละเอียด</p>
              <p class="mt-2 whitespace-pre-wrap text-sm font-semibold">{{ supportIssueDetail.details }}</p>
            </div>
            <div class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
              <p class="text-xs font-black text-stone-500">ติดต่อกลับ</p>
              <p class="mt-2 break-words font-black">{{ supportIssueDetail.contact }}</p>
            </div>
            <div v-if="supportIssueDetail.images?.length" class="grid grid-cols-2 gap-2">
              <a v-for="(image, index) in supportIssueDetail.images" :key="index" :href="image" target="_blank" rel="noreferrer" class="aspect-square overflow-hidden rounded-md border border-stone-200 bg-paper-100 dark:border-stone-700 dark:bg-stone-800">
                <img :src="image" :alt="`รูปปัญหา ${index + 1}`" class="h-full w-full object-contain" />
              </a>
            </div>
          </div>

          <div class="grid content-start gap-3">
            <label class="grid gap-2 text-sm font-black">
              สถานะ
              <select v-model="supportIssueDetail.status" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800">
                <option value="new">ใหม่</option>
                <option value="in_progress">กำลังตรวจสอบ</option>
                <option value="resolved">แก้ไขแล้ว</option>
              </select>
            </label>
            <label class="grid gap-2 text-sm font-black">
              บันทึกข้อความตอบกลับ
              <textarea v-model="supportIssueDetail.supervisorReply" maxlength="5000" rows="7" class="rounded-md border border-stone-200 bg-paper-50 p-3 dark:border-stone-700 dark:bg-stone-800" placeholder="บันทึกคำตอบหรือแนวทางแก้ไข แล้วติดต่อผู้แจ้งผ่านช่องทางที่ให้มา" />
            </label>
            <button class="inline-flex h-11 items-center justify-center gap-2 rounded-md bg-court-500 px-4 text-sm font-black text-white disabled:cursor-wait disabled:opacity-60" :disabled="forms.backofficeSupportSaving" @click="saveBackofficeSupportIssue">
              <Save class="h-4 w-4" />
              {{ forms.backofficeSupportSaving ? 'กำลังบันทึก...' : 'บันทึก' }}
            </button>
          </div>
        </div>
      </div>
    </div>

    <div v-if="ui.showBackofficeSlipModal && forms.backofficeSlipPreview" class="fixed inset-0 z-[60] grid place-items-end bg-black/70 p-3 sm:place-items-center" role="dialog" aria-modal="true" aria-label="ดูสลิป">
      <div class="w-full max-w-3xl rounded-lg bg-white p-4 shadow-soft dark:bg-stone-900">
        <div class="flex items-start justify-between gap-3">
          <div class="min-w-0">
            <p class="text-sm font-black text-court-700 dark:text-court-300">Payment slip</p>
            <h2 class="mt-1 truncate text-xl font-black">{{ forms.backofficeSlipPreview.adminEmail || '-' }}</h2>
            <p class="mt-1 text-sm font-semibold text-stone-500 dark:text-stone-400">฿{{ Number(forms.backofficeSlipPreview.priceThb || 0).toLocaleString('th-TH') }} · {{ Number(forms.backofficeSlipPreview.coins || 0).toLocaleString('th-TH') }} coin · {{ forms.backofficeSlipPreview.createdAt }}</p>
          </div>
          <button class="grid h-9 w-9 shrink-0 place-items-center rounded-md border border-stone-200 dark:border-stone-700" aria-label="ปิด modal" @click="closeSlipPreview">
            <X class="h-4 w-4" />
          </button>
        </div>

        <div class="mt-4 grid max-h-[75vh] place-items-center overflow-auto rounded-md bg-paper-100 p-3 dark:bg-stone-800">
          <img :src="forms.backofficeSlipPreview.slipImage" alt="สลิปชำระเงิน" class="max-h-[70vh] max-w-full rounded-md bg-white object-contain p-2 dark:bg-stone-950" />
        </div>

        <div class="mt-4 flex justify-end">
          <button class="h-10 rounded-md border border-stone-200 px-4 text-sm font-black dark:border-stone-700" @click="closeSlipPreview">ปิด</button>
        </div>
      </div>
    </div>
    <Teleport to="body"><div v-if="accountModal" class="fixed inset-0 z-[100] grid place-items-center bg-black/60 p-3"><form role="dialog" aria-modal="true" class="max-h-[90dvh] w-full max-w-md space-y-4 overflow-y-auto rounded-xl bg-white p-5 text-stone-900 dark:bg-stone-900 dark:text-white" @submit.prevent="submitAccount">
      <h2 class="text-xl font-bold">{{ accountModal.deleting ? 'ปิดใช้งานบัญชีแอดมิน' : accountModal.id ? 'แก้ไขบัญชีแอดมิน' : 'เพิ่มบัญชีแอดมิน' }}</h2>
      <template v-if="accountModal.deleting"><p>ปิดการเข้าสู่ระบบของ {{ accountModal.email }} และเก็บประวัติทั้งหมด</p><label class="grid gap-1">พิมพ์ delete เพื่อยืนยัน<input v-model="accountModal.confirmation" class="rounded-md border p-2 dark:bg-stone-800" required /></label></template>
      <template v-else><label class="grid gap-1">ชื่อ<input v-model="accountModal.name" class="rounded-md border p-2 dark:bg-stone-800" required /></label><label class="grid gap-1">อีเมล<input v-model="accountModal.email" type="email" class="rounded-md border p-2 dark:bg-stone-800" required /></label><label class="grid gap-1">เบอร์โทร<input v-model="accountModal.phone" type="tel" class="rounded-md border p-2 dark:bg-stone-800" /></label><label class="grid gap-1">รหัสผ่าน<input v-model="accountModal.password" type="password" minlength="8" :required="!accountModal.id" class="rounded-md border p-2 dark:bg-stone-800" placeholder="เว้นว่างเพื่อใช้รหัสเดิม" /></label></template>
      <p v-if="accountError" role="alert" class="text-red-600">{{ accountError }}</p><div class="flex justify-end gap-2"><button type="button" class="rounded-md border px-4 py-2" :disabled="accountBusy" @click="accountModal=null">ยกเลิก</button><button class="rounded-md bg-court-600 px-4 py-2 text-white disabled:opacity-50" :disabled="accountBusy || (accountModal.deleting && accountModal.confirmation !== 'delete')">{{ accountBusy ? 'กำลังบันทึก' : accountModal.deleting ? 'ยืนยันปิดบัญชี' : 'บันทึก' }}</button></div>
    </form></div></Teleport>
  </section>
</template>
