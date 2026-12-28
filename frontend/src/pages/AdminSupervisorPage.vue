<script setup>
import { uiText, t, memberTypeText } from '../i18n'
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import ProductStockCombobox from '../components/ProductStockCombobox.vue'
import {
  Activity,
  CalendarDays,
  BarChart3,
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  Coins,
  CreditCard,
  Database,
  Eye,
  Lock,
  ImagePlus,
  UserRound,
  Play,
  Volume2,
  Plus,
  Radio,
  ReceiptText,
  RefreshCw,
  Share2,
  ShieldCheck,
  SlidersHorizontal,
  Trash2,
  Trophy,
  Upload,
  Users,
  X,
  XCircle
} from '@lucide/vue'

const props = defineProps([
  'auth',
  'apiRequest',
  'forms',
  'ui',
  'money',
  'createSession',
  'openOwnedSession',
  'refreshAdminSupervisor',
  'loadMatchDefaults',
  'navigateAdminFeature',
  'openDashboardAnnouncements',
  'saveAdminDefaultSettings',
  'saveAdminMatchPolicy',
  'uploadAdminAnnouncementBell',
  'removeAdminAnnouncementBell',
  'previewAdminAnnouncementBell',
  'saveAdminBranding',
  'addAdminDefaultShuttleBrand',
  'removeAdminDefaultShuttleBrand',
  'addAdminDefaultCourt',
  'removeAdminDefaultCourt',
  'addAdminDefaultLevel',
  'removeAdminDefaultLevel'
])
if (!props.auth.branding) props.auth.branding = { systemName: '', logoData: '' }
if (!props.auth.matchPolicy) props.auth.matchPolicy = { allowMatchGuestEntry: true }
if (!Array.isArray(props.auth.memberTypes)) props.auth.memberTypes = []

const profile = ref(null)
const profileError = ref('')
const profileBusy = ref(false)
const profileLoaded = ref(false)
const profileImageLoading = ref(false)
let profileRequest = 0
async function openProfile() {
  const request = ++profileRequest
  profileError.value = ''
  profileLoaded.value = false
  profileImageLoading.value = false
  profile.value = { name: props.auth.user?.name || '', email: props.auth.user?.email || '', phone: '', image: '', password: '', currentPassword: '' }
  try {
    const data = await props.apiRequest('/api/admin/profile')
    if (profile.value && request === profileRequest) {
      Object.assign(profile.value, data)
      profileLoaded.value = true
    }
  } catch (error) {
    if (request === profileRequest) profileError.value = error.message || 'โหลดโปรไฟล์ไม่สำเร็จ'
  }
}
function closeProfile() {
  if (profileBusy.value) return
  profileRequest++
  profileImageLoading.value = false
  profile.value = null
}
function profileImage(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file || !profile.value) return
  if (!['image/png', 'image/jpeg', 'image/webp'].includes(file.type) || file.size > 1400000) {
    profileError.value = 'เลือกรูป PNG, JPG หรือ WebP ขนาดไม่เกิน 1.4 MB'
    return
  }
  const request = profileRequest
  profileError.value = ''
  profileImageLoading.value = true
  const reader = new FileReader()
  reader.onload = () => {
    if (profile.value && request === profileRequest) {
      profile.value.image = String(reader.result)
      profileImageLoading.value = false
    }
  }
  reader.onerror = () => {
    if (request === profileRequest) {
      profileError.value = 'อ่านไฟล์รูปโปรไฟล์ไม่สำเร็จ'
      profileImageLoading.value = false
    }
  }
  reader.readAsDataURL(file)
}
async function saveProfile() {
  if (!profileLoaded.value || profileBusy.value || profileImageLoading.value || !profile.value) return
  const { name, phone, image, password, currentPassword } = profile.value
  profileBusy.value = true
  profileError.value = ''
  try {
    const result = await props.apiRequest('/api/admin/profile', {
      method: 'PUT', body: JSON.stringify({ name, phone, image, password, currentPassword })
    })
    profile.value = null
    if (result.reauthenticate) window.location.reload()
    else await props.refreshAdminSupervisor()
  } catch (error) {
    profileError.value = error.message || 'บันทึกโปรไฟล์ไม่สำเร็จ'
  } finally {
    profileBusy.value = false
  }
}
const sessionPage = ref(1)
const adminDefaultSettingsTab = ref('costs')
const adminDefaultSettingsSaving = ref(false)
const announcementBellSaving = ref(false)
const announcementBellPlaying = ref(false)
const dashboardFilter = ref(['week', 'month', 'custom'].includes(props.auth.dashboardPeriod) ? props.auth.dashboardPeriod : 'week')
const dashboardFilterLoading = ref(false)
const dashboardFilterError = ref('')
const bangkokToday = new Intl.DateTimeFormat('en-CA', {
  timeZone: 'Asia/Bangkok', year: 'numeric', month: '2-digit', day: '2-digit'
}).format(new Date())
const dashboardCustomRange = reactive({ startDate: bangkokToday, endDate: bangkokToday })
const sessionPageSize = 6
const adminDefaultSettingsTabs = [
  { id: 'system', label: 'ตั้งค่าระบบ', hint: 'ชื่อ โลโก้ ผู้ดูแล', icon: ShieldCheck },
  { id: 'costs', label: 'ค่าใช้จ่ายและลูกแบด', hint: 'ราคาและสต็อก POS เริ่มต้น', icon: CreditCard },
  { id: 'courts', label: 'สนาม', hint: 'รายชื่อสนาม', icon: Database },
  { id: 'match', label: 'LiveMatch', hint: 'ระดับมือและเสียง', icon: SlidersHorizontal },
  { id: 'announcements', label: 'ประกาศ', hint: 'ข้อความอ่านออกเสียง', icon: Volume2 }
]
const benefits = computed(() => props.auth.benefits || { discountPercent: 0, pricing: {}, subscription: null })
const subscription = computed(() => benefits.value.subscription || null)
const canUseSubscription = computed(() => subscription.value?.status === 'active' && Number(subscription.value?.remaining || 0) > 0)
function priceQuote(type, fallback) {
  const quote = benefits.value.pricing?.[type]
  if (quote) return quote
  if (fallback === null || fallback === undefined) return null
  return { baseCost: Number(fallback), discountPercent: 0, finalCost: Number(fallback) }
}
const liveMatchQuote = computed(() => priceQuote('liveMatch', props.auth.liveMatchSessionCost))
const liveShareQuote = computed(() => priceQuote('liveShare', props.auth.liveShareSessionCost))
const liveMatchCost = computed(() => liveMatchQuote.value?.finalCost ?? null)
const liveShareCost = computed(() => liveShareQuote.value?.finalCost ?? null)
const sessions = computed(() => props.auth.sessions || [])
const dashboardRangeLabel = computed(() => {
  if (!props.auth.dashboardStartAt || !props.auth.dashboardEndAt) return ''
  const options = { timeZone: 'Asia/Bangkok', day: 'numeric', month: 'short', year: 'numeric' }
  const start = new Date(props.auth.dashboardStartAt).toLocaleDateString(t('th-TH', 'en-GB'), options)
  const end = new Date(new Date(props.auth.dashboardEndAt).getTime() - 1).toLocaleDateString(t('th-TH', 'en-GB'), options)
  return start === end ? start : `${start} – ${end}`
})
const canCreateLiveMatch = computed(() => liveMatchCost.value !== null && (canUseSubscription.value || Number(props.auth.user?.coins || 0) >= Number(liveMatchCost.value || 0)))
const canCreateLiveShare = computed(() => liveShareCost.value !== null && (canUseSubscription.value || Number(props.auth.user?.coins || 0) >= Number(liveShareCost.value || 0)))
const createBlockedText = computed(() => {
  if (props.forms.sessionCreateType === 'liveShare' && liveShareCost.value === null) return 'ยังไม่ได้ตั้งราคา liveShare coin'
  if (props.forms.sessionCreateType === 'liveShare' && !canCreateLiveShare.value) return 'coin ไม่พอ'
  if (liveMatchCost.value === null) return 'ยังไม่ได้ตั้งราคา coin'
  if (!canCreateLiveMatch.value) return 'coin ไม่พอ'
  return ''
})
const canCreateSelectedSession = computed(() => !props.forms.sessionCreateSubmitting && (props.forms.sessionCreateType === 'liveShare' ? canCreateLiveShare.value : canCreateLiveMatch.value))

const sessionPages = computed(() => props.auth.compact ? Math.max(1, Number(props.auth.sessionPagination?.totalPages || 1)) : Math.max(1, Math.ceil(sessions.value.length / sessionPageSize)))
const pagedSessions = computed(() => {
  if (props.auth.compact) return sessions.value
  const start = (sessionPage.value - 1) * sessionPageSize
  return sessions.value.slice(start, start + sessionPageSize)
})

const totals = computed(() => props.auth.dashboardTotals || sessions.value.reduce((sum, session) => ({
  players: sum.players + Number(session.players || 0),
  paidPlayers: sum.paidPlayers + Number(session.paidPlayers || 0),
  unpaidPlayers: sum.unpaidPlayers + Number(session.unpaidPlayers || 0),
  matches: sum.matches + Number(session.matches || 0),
  queueMatches: sum.queueMatches + Number(session.queueMatches || 0),
  liveMatches: sum.liveMatches + Number(session.liveMatches || 0),
  historyMatches: sum.historyMatches + Number(session.historyMatches || 0),
  shuttles: sum.shuttles + Number(session.shuttles || 0),
  revenue: sum.revenue + Number(session.revenue || 0)
}), {
  players: 0,
  paidPlayers: 0,
  unpaidPlayers: 0,
  matches: 0,
  queueMatches: 0,
  liveMatches: 0,
  historyMatches: 0,
  shuttles: 0,
  revenue: 0
}))

const numberValue = (value) => Number(value || 0).toLocaleString('th-TH')
const moneyValue = (value) => props.money ? props.money(value || 0) : `${numberValue(value)}${t(' บาท', ' THB')}`
function applyLinkedShuttleProduct(brand, product) {
  if (!product) return
  brand.priceSatang = Math.max(0, Number(product.priceSatang || 0))
  brand.price = brand.priceSatang / 100
}
function updateShuttleBrandPrice(brand, event) {
  const price = Math.max(0, Number(event.target.value || 0))
  brand.price = price
  brand.priceSatang = Math.round(price * 100)
}
const percent = (value, total) => {
  if (!total) return 0
  return Math.min(100, Math.round((Number(value || 0) / Number(total || 0)) * 100))
}
const paymentPercent = computed(() => percent(totals.value.paidPlayers, totals.value.players))
const queuePercent = computed(() => percent(totals.value.queueMatches, Math.max(1, totals.value.matches + totals.value.queueMatches)))
const livePercent = computed(() => percent(totals.value.liveMatches, Math.max(1, totals.value.matches + totals.value.queueMatches)))
const historyPercent = computed(() => percent(totals.value.historyMatches, Math.max(1, totals.value.matches + totals.value.queueMatches)))

const primaryStats = computed(() => [
  { label: 'Coin ที่เหลือ', value: numberValue(props.auth.user?.coins), detail: liveMatchCost.value === null ? 'ยังไม่ได้ตั้งราคา liveMatch' : `liveMatch ${numberValue(liveMatchCost.value)} coin/session`, icon: Coins, tone: 'text-shuttle-700 bg-shuttle-400/20 dark:text-shuttle-300' },
  { label: 'Session ของคุณ', value: numberValue(props.auth.compact ? props.auth.sessionTotal : sessions.value.length), detail: 'session ที่สร้างด้วยบัญชีนี้', icon: Database, tone: 'text-court-600 bg-court-500/10 dark:text-court-300' },
  { label: 'สมาชิกทั้งหมด', value: `${numberValue(totals.value.players)}${t(' คน', ' players')}`, detail: `${t('จ่ายแล้ว ', 'Paid ')}${numberValue(totals.value.paidPlayers)}${t(' / ค้าง ', ' / Unpaid ')}${numberValue(totals.value.unpaidPlayers)}`, icon: Users, tone: 'text-sky-700 bg-sky-100 dark:text-sky-300 dark:bg-sky-950/40' },
  { label: 'รายรับประเมิน', value: moneyValue(totals.value.revenue), detail: `${t('ลูกแบดรวม ', 'Total: ')}${numberValue(totals.value.shuttles)}${t(' ลูก', ' shuttles')}`, icon: CreditCard, tone: 'text-rose-700 bg-rose-100 dark:text-rose-300 dark:bg-rose-950/40' }
])
const visiblePrimaryStats = computed(() => primaryStats.value.filter((stat) => stat.label !== 'Coin ที่เหลือ'))
const visibleFeatureCardCount = computed(() => [
  props.auth.features?.memberEnabled,
  props.auth.features?.bookingEnabled,
  props.auth.features?.tournamentEnabled
].filter(Boolean).length)
const tournamentOpening = ref(false)
const tournamentOpeningError = ref('')
let tournamentHandoffForm
let tournamentHandoffReferrer
function resetTournamentOpening() {
  tournamentHandoffForm?.remove()
  tournamentHandoffReferrer?.remove()
  tournamentHandoffForm = undefined
  tournamentHandoffReferrer = undefined
  tournamentOpening.value = false
}
onMounted(() => window.addEventListener('pageshow', resetTournamentOpening))
onBeforeUnmount(() => {
  window.removeEventListener('pageshow', resetTournamentOpening)
  resetTournamentOpening()
})
async function openTournament() {
  if (tournamentOpening.value) return
  tournamentOpening.value = true
  tournamentOpeningError.value = ''
  try {
    const { code, destination } = await props.apiRequest('/api/auth/tournament/handoff', { method: 'POST' })
    const form = document.createElement('form')
    form.method = 'POST'
    form.action = new URL('/api/auth/tournament/handoff/redeem', destination).href
    const input = document.createElement('input')
    input.type = 'hidden'
    input.name = 'code'
    input.value = code
    form.append(input)
    // Reverse proxies may set Referrer-Policy: same-origin, which makes a
    // cross-origin form POST send Origin: null. Keep the source origin for
    // this navigation so the server can validate the one-time handoff.
    const referrer = document.createElement('meta')
    referrer.name = 'referrer'
    referrer.content = 'strict-origin-when-cross-origin'
    document.head.append(referrer)
    tournamentHandoffReferrer = referrer
    document.body.append(form)
    tournamentHandoffForm = form
    form.submit()
  } catch (error) {
    tournamentOpeningError.value = error.message || 'เปิดระบบจัดแข่งไม่สำเร็จ กรุณาลองใหม่'
    resetTournamentOpening()
  }
}

const detailStats = computed(() => [
  { label: 'เกมจริงทั้งหมด', value: numberValue(totals.value.matches), caption: `${t('จบแล้ว ', 'Completed: ')}${numberValue(totals.value.historyMatches)}${t(' เกม', ' games')}`, icon: Activity },
  { label: 'รอคิว', value: numberValue(totals.value.queueMatches), caption: `${queuePercent.value}${t('% ของ pipeline', '% of matches')}`, icon: ReceiptText },
  { label: 'กำลังแข่ง', value: numberValue(totals.value.liveMatches), caption: `${livePercent.value}${t('% ของ pipeline', '% of matches')}`, icon: BarChart3 },
  { label: 'ประวัติ', value: numberValue(totals.value.historyMatches), caption: `${historyPercent.value}${t('% ของ pipeline', '% of matches')}`, icon: CheckCircle2 }
])

const changeSessionPage = async (nextPage) => {
  const page = Math.min(sessionPages.value, Math.max(1, nextPage))
  if (props.auth.compact) {
    if (dashboardFilterLoading.value) return
    dashboardFilterLoading.value = true
    try {
      if (await props.refreshAdminSupervisor({ period: dashboardFilter.value, ...dashboardCustomRange, page, pageOnly: true })) sessionPage.value = page
    } finally { dashboardFilterLoading.value = false }
  } else sessionPage.value = page
}

const openAdminDefaultSettingsModal = async () => {
  if (props.auth.compact && !await props.loadMatchDefaults()) return
  adminDefaultSettingsTab.value = 'system'
  props.ui.showAdminDefaultSettingsModal = true
}

async function applyDashboardFilter(period) {
  if (dashboardFilterLoading.value) return
  if (period === 'custom' && (!dashboardCustomRange.startDate || !dashboardCustomRange.endDate || dashboardCustomRange.endDate < dashboardCustomRange.startDate)) {
    dashboardFilterError.value = 'กรุณาเลือกช่วงวันที่ให้ถูกต้อง'
    return
  }
  dashboardFilter.value = period
  dashboardFilterError.value = ''
  dashboardFilterLoading.value = true
  try {
    const refreshed = await props.refreshAdminSupervisor({ period, ...dashboardCustomRange })
    if (refreshed === false) {
      dashboardFilterError.value = 'โหลดข้อมูลไม่สำเร็จ กรุณาลองใหม่'
      return
    }
    sessionPage.value = 1
  } catch (error) {
    dashboardFilterError.value = error.message || 'โหลดข้อมูลไม่สำเร็จ'
  } finally {
    dashboardFilterLoading.value = false
  }
}

onMounted(() => {
  if (props.auth.compact || (props.auth.dashboardPeriod && (props.auth.dashboardPeriod !== 'week' || !props.auth.dashboardStartAt || !props.auth.dashboardEndAt))) {
    applyDashboardFilter('week')
  }
})

async function handleBrandLogo(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file || file.size > 2 * 1024 * 1024 || !['image/png', 'image/jpeg', 'image/webp'].includes(file.type)) {
    props.forms.adminDefaultSettingsStatus = 'โลโก้ต้องเป็น PNG/JPEG/WebP ไม่เกิน 2 MB'
    return
  }
  const body = new FormData()
  body.append('file', file)
  try {
    const uploaded = await props.apiRequest('/api/media/stage?kind=admin_branding', { method: 'POST', body })
    props.auth.branding.logoData = uploaded.url
  } catch (error) {
    props.forms.adminDefaultSettingsStatus = error.message || 'บันทึกโลโก้ไม่สำเร็จ'
  }
}

async function saveCurrentSettings() {
  if (adminDefaultSettingsSaving.value) return
  adminDefaultSettingsSaving.value = true
  const spinnerStartedAt = performance.now()
  await nextTick()
  try {
    if (adminDefaultSettingsTab.value === 'system') await props.saveAdminBranding()
    else if (adminDefaultSettingsTab.value === 'match') {
      if (props.saveAdminMatchPolicy) await props.saveAdminMatchPolicy()
      await props.saveAdminDefaultSettings()
    }
    else {
      await props.saveAdminDefaultSettings()
    }
  } finally {
    const remaining = 500 - (performance.now() - spinnerStartedAt)
    if (remaining > 0) await new Promise((resolve) => window.setTimeout(resolve, remaining))
    adminDefaultSettingsSaving.value = false
  }
}

async function handleAnnouncementBellUpload(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file || announcementBellSaving.value) return
  if (file.size > 2 * 1024 * 1024) {
    props.forms.adminDefaultSettingsStatus = 'ไฟล์เสียงต้องมีขนาดไม่เกิน 2 MB'
    return
  }
  announcementBellSaving.value = true
  try {
    await props.uploadAdminAnnouncementBell(file)
  } finally {
    announcementBellSaving.value = false
  }
}

async function previewAnnouncementBell() {
  if (announcementBellPlaying.value) return
  announcementBellPlaying.value = true
  try {
    await props.previewAdminAnnouncementBell()
  } catch (error) {
    props.forms.adminDefaultSettingsStatus = error?.message || 'เปิดเสียงตัวอย่างไม่สำเร็จ'
  } finally {
    announcementBellPlaying.value = false
  }
}

async function removeAnnouncementBell() {
  if (announcementBellSaving.value) return
  announcementBellSaving.value = true
  try {
    await props.removeAdminAnnouncementBell()
  } finally {
    announcementBellSaving.value = false
  }
}

const closeAdminDefaultSettingsModal = () => {
  props.ui.showAdminDefaultSettingsModal = false
}

function announcementLength(value) {
  return Array.from(String(value || '')).length
}

function addDashboardAnnouncement() {
  const items = props.auth.defaultSettings.dashboardAnnouncements || (props.auth.defaultSettings.dashboardAnnouncements = [])
  if (items.length < 5) items.push('')
}

function removeDashboardAnnouncement(index) {
  props.auth.defaultSettings.dashboardAnnouncements.splice(index, 1)
}

function updateDashboardAnnouncement(index, value) {
  props.auth.defaultSettings.dashboardAnnouncements[index] = Array.from(String(value || '')).slice(0, 200).join('')
}
</script>

<template>
  <section class="match-page match-page-admin-supervisor mx-auto grid max-w-6xl gap-4">
    <header class="match-admin-heading grid gap-4 overflow-hidden rounded-lg p-4 lg:grid-cols-[1fr_auto] lg:items-center">
      <div class="match-admin-pattern" aria-hidden="true"><i></i><i></i><i></i></div>
      <div class="min-w-0">
        <div class="inline-flex items-center gap-2 text-xs font-semibold text-court-700 dark:text-court-300">
          <ShieldCheck class="h-4 w-4" />
          {{ uiText('แดชบอร์ดผู้ดูแล') }}
        </div>
        <h1 class="mt-2 truncate text-2xl font-semibold leading-tight sm:text-3xl">{{ uiText('สวัสดี') }} {{ auth.user?.name || auth.user?.email }}</h1>
        <p class="mt-1 text-sm font-semibold text-stone-500 dark:text-stone-400">{{ uiText('ภาพรวม session, รายรับ และสถานะเกมของบัญชี admin นี้') }}</p>
      </div>
      <div class="match-admin-actions flex flex-wrap gap-2">
        <button type="button" class="h-11 rounded-md border px-4 font-semibold" @click="openProfile">{{ t('โปรไฟล์', 'Profile') }}</button>
        <button type="button" class="inline-flex h-11 flex-1 items-center justify-center gap-2 rounded-md border border-stone-200 bg-paper-50 px-4 text-sm font-bold transition hover:bg-paper-100 dark:border-stone-700 dark:bg-stone-800 sm:flex-none" @click="applyDashboardFilter(dashboardFilter)">
          <RefreshCw class="h-4 w-4" />
          {{ uiText('รีเฟรช') }}
        </button>
        <button class="relative inline-flex h-11 flex-1 items-center justify-center gap-2 rounded-md border border-amber-200 bg-amber-50 px-4 text-sm font-black text-amber-800 transition hover:bg-amber-100 dark:border-amber-900/60 dark:bg-amber-950/30 dark:text-amber-300 sm:flex-none" @click="openDashboardAnnouncements">
          <Volume2 class="h-4 w-4" />
          {{ uiText('ประกาศ') }}
          <span v-if="auth.defaultSettings?.dashboardAnnouncements?.length" class="rounded-full bg-amber-600 px-1.5 py-0.5 text-[10px] text-white">{{ auth.defaultSettings.dashboardAnnouncements.length }}</span>
        </button>
        <button class="inline-flex h-11 flex-1 items-center justify-center gap-2 rounded-md border border-court-200 bg-court-500/10 px-4 text-sm font-black text-court-700 transition hover:bg-court-500/15 dark:border-court-900/60 dark:text-court-300 sm:flex-none" @click="openAdminDefaultSettingsModal">
          <Database class="h-4 w-4" />
          {{ uiText('ค่าเริ่มต้น') }}
        </button>
        <button class="inline-flex h-11 flex-1 items-center justify-center gap-2 rounded-md bg-court-500 px-4 text-sm font-black text-white transition hover:bg-court-600 sm:flex-none" @click="ui.showCreateSessionModal = true">
          <Plus class="h-4 w-4" />
          {{ uiText('สร้าง session') }}
        </button>
      </div>
  </header>

    <section data-testid="admin-dashboard-filter" class="match-admin-filter rounded-lg border border-stone-200 bg-white p-3 shadow-soft dark:border-stone-700 dark:bg-stone-900 sm:flex sm:items-center sm:justify-between sm:gap-4">
      <div class="min-w-0">
        <p class="text-xs font-black uppercase tracking-wider text-stone-500 dark:text-stone-400">{{ uiText('ช่วงเวลาภาพรวม') }}</p>
        <p class="mt-1 truncate text-sm font-bold">{{ dashboardRangeLabel || uiText('เลือกช่วงเวลาที่ต้องการ') }}</p>
      </div>
      <div class="mt-3 grid grid-cols-3 overflow-hidden rounded-md border border-stone-200 dark:border-stone-700 sm:mt-0 sm:min-w-[20rem]">
        <button v-for="option in [{ id: 'week', label: t('สัปดาห์', 'Week') }, { id: 'month', label: t('เดือน', 'Month') }, { id: 'custom', label: uiText('กำหนดเอง') }]" :key="option.id" type="button" class="h-10 border-r border-stone-200 px-2 text-xs font-black transition last:border-r-0 dark:border-stone-700 sm:text-sm" :class="dashboardFilter === option.id ? 'bg-court-600 text-white' : 'bg-paper-50 text-stone-600 hover:bg-paper-100 dark:bg-stone-800 dark:text-stone-300'" :disabled="dashboardFilterLoading" @click="option.id === 'custom' ? dashboardFilter = 'custom' : applyDashboardFilter(option.id)">{{ uiText(option.label) }}</button>
      </div>
    </section>

    <form v-if="dashboardFilter === 'custom'" data-testid="admin-dashboard-custom-filter" class="grid gap-3 rounded-lg border border-stone-200 bg-white p-3 shadow-soft dark:border-stone-700 dark:bg-stone-900 sm:grid-cols-[1fr_1fr_auto] sm:items-end" @submit.prevent="applyDashboardFilter('custom')">
      <label class="grid gap-1 text-sm font-black"><span>{{ uiText('วันเริ่มต้น') }}</span><input v-model="dashboardCustomRange.startDate" data-testid="admin-dashboard-custom-start" type="date" :max="dashboardCustomRange.endDate" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" required /></label>
      <label class="grid gap-1 text-sm font-black"><span>{{ uiText('วันสิ้นสุด') }}</span><input v-model="dashboardCustomRange.endDate" data-testid="admin-dashboard-custom-end" type="date" :min="dashboardCustomRange.startDate" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" required /></label>
      <button type="submit" class="h-11 rounded-md bg-court-600 px-5 text-sm font-black text-white disabled:opacity-50" :disabled="dashboardFilterLoading">{{ dashboardFilterLoading ? uiText('กำลังโหลด...') : uiText('แสดงผล') }}</button>
    </form>
    <p v-if="dashboardFilterError" class="rounded-md bg-rose-50 p-3 text-sm font-bold text-rose-700 dark:bg-rose-950/30 dark:text-rose-300">{{ uiText(dashboardFilterError) }}</p>

    <div class="match-admin-kpis grid grid-cols-2 gap-3 xl:grid-cols-4">
      <article
        v-for="stat in visiblePrimaryStats"
        :key="stat.label"
        class="match-admin-kpi rounded-lg border border-stone-200 bg-white p-3 dark:border-stone-700 dark:bg-stone-900 sm:p-4"
        :class="stat.icon === CreditCard ? 'match-admin-kpi-income col-span-2' : ''"
      >
        <div class="flex items-start justify-between gap-3">
          <div class="min-w-0">
            <p class="text-xs font-bold text-stone-500 dark:text-stone-400 sm:text-sm">{{ uiText(stat.label) }}</p>
            <p class="mt-2 truncate text-xl font-black tabular-nums sm:text-3xl">{{ uiText(stat.value) }}</p>
          </div>
          <span class="grid h-8 w-8 shrink-0 place-items-center rounded-md sm:h-10 sm:w-10" :class="stat.tone">
            <component :is="stat.icon" class="h-4 w-4 sm:h-5 sm:w-5" />
          </span>
        </div>
        <p class="mt-3 text-xs font-semibold text-stone-500 dark:text-stone-400">{{ uiText(stat.detail) }}</p>
      </article>
    </div>

    <section
      v-if="visibleFeatureCardCount"
      data-testid="admin-feature-grid"
      class="match-admin-modules grid gap-3"
      :class="{
        'grid-cols-1': visibleFeatureCardCount === 1,
        'sm:grid-cols-2': visibleFeatureCardCount === 2,
        'sm:grid-cols-3': visibleFeatureCardCount >= 3
      }"
    >
      <button v-if="auth.features?.memberEnabled" class="group rounded-xl border border-court-200 bg-white p-5 text-left shadow-soft transition hover:-translate-y-0.5 hover:border-court-500 dark:border-court-900 dark:bg-stone-900" @click="navigateAdminFeature('members')">
        <span class="grid h-12 w-12 place-items-center rounded-xl bg-court-500/10 text-court-700 dark:text-court-300"><Users class="h-6 w-6" /></span>
        <h2 class="mt-4 text-xl font-black">{{ uiText('ระบบสมาชิก') }}</h2>
        <p class="mt-1 text-sm font-semibold text-stone-500">{{ uiText('จัดการรายชื่อ โปรไฟล์ และประวัติสมาชิก') }}</p>
        <p class="mt-3 text-sm font-black text-court-700 dark:text-court-300">{{ Number(auth.memberCount || 0).toLocaleString('th-TH') }} {{ uiText('สมาชิก →') }}</p>
      </button>
      <button v-if="auth.features?.bookingEnabled" class="group rounded-xl border border-sky-200 bg-white p-5 text-left shadow-soft transition hover:-translate-y-0.5 hover:border-sky-500 dark:border-sky-900 dark:bg-stone-900" @click="navigateAdminFeature('booking')">
        <span class="grid h-12 w-12 place-items-center rounded-xl bg-sky-100 text-sky-700 dark:bg-sky-950 dark:text-sky-300"><CalendarDays class="h-6 w-6" /></span>
        <h2 class="mt-4 text-xl font-black">{{ uiText('ระบบจองสนาม') }}</h2>
        <p class="mt-1 text-sm font-semibold text-stone-500">{{ uiText('ตารางสนาม การชำระเงิน และอนุมัติการจอง') }}</p>
        <p class="mt-3 text-sm font-black text-sky-700 dark:text-sky-300">{{ Number(auth.bookingCount || 0).toLocaleString('th-TH') }} {{ uiText('รายการ →') }}</p>
      </button>
      <button v-if="auth.features?.tournamentEnabled" type="button" data-testid="tournament-feature-card" class="group rounded-xl border border-amber-200 bg-white p-5 text-left shadow-soft transition hover:-translate-y-0.5 hover:border-amber-500 dark:border-amber-900 dark:bg-stone-900 disabled:opacity-60" :aria-label="uiText('เปิดระบบจัดแข่ง')" :disabled="tournamentOpening" @click="openTournament">
        <div class="flex items-start justify-between gap-3">
          <span class="grid h-12 w-12 place-items-center rounded-xl bg-amber-100 text-amber-700 dark:bg-amber-950 dark:text-amber-300"><Trophy class="h-6 w-6" /></span>
          <span class="rounded-full bg-amber-100 px-3 py-1 text-xs font-black text-amber-800 dark:bg-amber-950 dark:text-amber-200">{{ tournamentOpening ? uiText('กำลังเข้าสู่ระบบ…') : uiText('เปิดระบบ →') }}</span>
        </div>
        <h2 class="mt-4 text-xl font-black">{{ uiText('ระบบจัดแข่ง') }}</h2>
        <p class="mt-1 text-sm font-semibold text-stone-500">{{ uiText('รับสมัคร จัดสาย และบริหารการแข่งขันแยกจาก Match') }}</p>
        <p v-if="tournamentOpeningError" role="alert" class="mt-2 text-sm text-red-600 dark:text-red-400">{{ uiText(tournamentOpeningError) }}</p>
      </button>
    </section>

    <div v-if="ui.showAdminDefaultSettingsModal" class="match-dialog-backdrop match-defaults-backdrop fixed inset-0 z-40 grid place-items-end bg-black/40 p-3 sm:place-items-center" role="dialog" aria-modal="true" :aria-label="uiText('ค่าเริ่มต้น Session ใหม่')" @click.self="closeAdminDefaultSettingsModal">
    <section class="match-defaults-dialog">
      <div class="match-dialog-header match-defaults-header">
        <div>
          <p class="match-section-kicker">Admin · Session</p>
          <h2>{{ uiText('ตั้งค่าส่วนกลางสำหรับกดสร้าง session') }}</h2>
          <p class="match-field-help">{{ uiText('จัดการค่าเริ่มต้นและนโยบายของบัญชี') }}</p>
        </div>
        <div class="flex flex-wrap gap-2">
        <button class="match-icon-button" :aria-label="uiText('ปิด modal')" @click="closeAdminDefaultSettingsModal">
          <X class="h-4 w-4" />
        </button>
        </div>
      </div>

      <nav class="match-defaults-navigation" :aria-label="uiText('หมวดค่าเริ่มต้น Session ใหม่')">
        <button
          v-for="tab in adminDefaultSettingsTabs"
          :key="tab.id"
          type="button"
          class="match-settings-nav-item"
          :aria-pressed="adminDefaultSettingsTab === tab.id"
          :class="{ 'is-active': adminDefaultSettingsTab === tab.id }"
          @click="adminDefaultSettingsTab = tab.id"
        >
          <span class="match-settings-nav-icon">
            <component :is="tab.icon" class="h-4 w-4" />
          </span>
          <span class="min-w-0">
            <span class="match-settings-nav-label">{{ uiText(tab.label) }}</span>
            <span class="match-settings-nav-hint">{{ uiText(tab.hint) }}</span>
          </span>
        </button>
      </nav>

      <div class="match-defaults-content" :data-settings-section="adminDefaultSettingsTab">
      <div class="match-settings-section-heading">
        <h3>{{ uiText(adminDefaultSettingsTabs.find(tab => tab.id === adminDefaultSettingsTab)?.label) }}</h3>
        <p class="match-field-help">{{ adminDefaultSettingsTab === 'system' ? uiText('มีผลกับชื่อและรูปแบรนด์ของระบบบัญชีนี้') : adminDefaultSettingsTab === 'match' ? uiText('นโยบายขาจรมีผลทันทีทุก Session ส่วนค่าเริ่มต้นใช้เมื่อสร้าง Session ใหม่') : adminDefaultSettingsTab === 'announcements' ? uiText('ประกาศแสดงใน Admin Dashboard และ Session ของบัญชีนี้') : uiText('ใช้เป็นค่าเริ่มต้นเมื่อสร้าง Session ใหม่') }}</p>
      </div>
      <div v-show="adminDefaultSettingsTab === 'system'" class="match-defaults-brand grid gap-4 md:grid-cols-[12rem_1fr]">
        <div class="grid place-items-center rounded-xl border border-stone-200 bg-paper-50 p-4 dark:border-stone-700 dark:bg-stone-800">
          <img v-if="auth.branding?.logoData" :src="auth.branding.logoData" :alt="uiText('โลโก้ระบบ')" class="h-32 w-32 rounded-2xl object-cover" />
          <div v-else class="grid h-32 w-32 place-items-center rounded-2xl bg-gradient-to-br from-court-500 to-skycourt-500 text-white"><ShieldCheck class="h-12 w-12" /></div>
          <label class="mt-3 inline-flex h-10 cursor-pointer items-center rounded-md border px-3 text-sm font-black">{{ uiText('อัปโหลดโลโก้') }}<input class="sr-only" type="file" accept="image/png,image/jpeg,image/webp" @change="handleBrandLogo" /></label>
          <button v-if="auth.branding?.logoData" class="mt-2 text-xs font-black text-red-700" @click="auth.branding.logoData=''">{{ uiText('ใช้โลโก้เริ่มต้น') }}</button>
        </div>
        <div class="grid content-start gap-3">
          <label class="grid gap-2 text-sm font-black">{{ uiText('ชื่อระบบ') }}<input v-model="auth.branding.systemName" maxlength="100" class="h-11 rounded-md border bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" placeholder="LiveMatch" /><small class="font-semibold text-stone-500">{{ uiText('หากเว้นว่าง ระบบจะแสดง LiveMatch') }}</small></label>
          <label class="grid gap-2 text-sm font-black">{{ uiText('ชื่อผู้ดูแล Admin') }}<input v-model="auth.user.name" required maxlength="100" class="h-11 rounded-md border bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" /></label>
          <p class="rounded-lg bg-court-500/10 p-3 text-sm font-bold text-court-700 dark:text-court-300">{{ uiText('ใช้บน Navbar, Admin dashboard, ระบบสมาชิก และระบบจองสนาม') }}</p>
        </div>
      </div>

      <div v-show="adminDefaultSettingsTab === 'announcements'" class="grid gap-3">
        <div class="flex items-start justify-between gap-3 rounded-lg border border-stone-200 p-3 dark:border-stone-700">
          <div>
            <p class="font-black">{{ uiText('รายการประกาศส่วนกลาง') }}</p>
            <p class="mt-1 text-xs font-semibold text-stone-500 dark:text-stone-400">{{ uiText('ใช้ร่วมกันใน Admin dashboard และทุก Session ของบัญชีนี้') }}</p>
          </div>
          <button type="button" class="inline-flex h-10 shrink-0 items-center gap-2 rounded-md bg-court-500 px-3 text-sm font-black text-white disabled:opacity-40" :disabled="(auth.defaultSettings.dashboardAnnouncements || []).length >= 5" @click="addDashboardAnnouncement">
            <Plus class="h-4 w-4" /> {{ uiText('เพิ่มประกาศ') }}
          </button>
        </div>
        <div v-for="(announcement, index) in (auth.defaultSettings.dashboardAnnouncements || [])" :key="index" class="grid gap-2 rounded-lg border border-stone-200 p-3 dark:border-stone-700 sm:grid-cols-[auto_1fr_auto] sm:items-start">
          <span class="grid h-10 w-10 place-items-center rounded-md bg-amber-100 text-sm font-black text-amber-800 dark:bg-amber-950/40 dark:text-amber-300">{{ index + 1 }}</span>
          <div class="min-w-0">
            <input :value="auth.defaultSettings.dashboardAnnouncements[index]" class="h-10 w-full rounded-md border border-stone-200 bg-paper-50 px-3 text-sm font-semibold dark:border-stone-700 dark:bg-stone-800" :placeholder="`${t('ข้อความประกาศที่ ', 'Announcement ')}${index + 1}`" @input="updateDashboardAnnouncement(index, $event.target.value)" />
            <p class="mt-1 text-right text-[11px] font-bold" :class="announcementLength(announcement) >= 200 ? 'text-amber-700 dark:text-amber-300' : 'text-stone-400'">{{ announcementLength(announcement) }}/200</p>
          </div>
          <button type="button" class="h-10 rounded-md border border-rose-200 px-3 text-sm font-black text-rose-700 dark:border-rose-900/60 dark:text-rose-300" @click="removeDashboardAnnouncement(index)">{{ uiText('ลบ') }}</button>
        </div>
        <div v-if="!(auth.defaultSettings.dashboardAnnouncements || []).length" class="rounded-lg border border-dashed border-stone-300 p-8 text-center dark:border-stone-700">
          <Volume2 class="mx-auto h-8 w-8 text-stone-300 dark:text-stone-600" />
          <p class="mt-2 font-black">{{ uiText('ยังไม่มีประกาศ') }}</p>
          <p class="mt-1 text-sm font-semibold text-stone-500">{{ uiText('เพิ่มได้สูงสุด 5 รายการ รายการละไม่เกิน 200 ตัวอักษร') }}</p>
        </div>
      </div>

      <div v-show="adminDefaultSettingsTab === 'costs'" class="match-defaults-costs grid gap-3 md:grid-cols-2">
        <label v-for="memberType in (auth.memberTypes || []).filter((item) => item.active)" :key="memberType.id" class="grid gap-2 rounded-lg border border-stone-200 bg-paper-50 p-3 text-sm font-bold dark:border-stone-700 dark:bg-stone-800">
          {{ uiText('ค่าเข้าสนาม') }} {{ memberTypeText(memberType.name) }}
          <input v-model.number="auth.defaultSettings.memberEntryFees[memberType.id]" type="number" min="0" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" />
        </label>
        <label class="grid gap-2 rounded-lg border border-stone-200 bg-paper-50 p-3 text-sm font-bold dark:border-stone-700 dark:bg-stone-800">
          {{ uiText('ค่าสนามต่อชั่วโมง liveShare') }}
          <input v-model.number="auth.defaultSettings.courtFeePerHour" type="number" min="0" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" />
        </label>
      </div>

      <div v-show="['costs', 'match', 'courts'].includes(adminDefaultSettingsTab)" class="match-defaults-groups grid gap-4 lg:grid-cols-2" :class="adminDefaultSettingsTab === 'match' ? 'lg:grid-cols-1' : ''">
        <div v-show="adminDefaultSettingsTab === 'costs'" class="grid gap-4 rounded-xl border border-stone-200 p-3 dark:border-stone-700 lg:col-span-2 sm:p-4">
          <div>
            <p class="font-black">{{ uiText('ยี่ห้อลูกแบด') }}</p>
            <p class="mt-1 text-xs font-semibold leading-5 text-stone-500 dark:text-stone-400">{{ uiText('กำหนดชื่อ ราคาสำรอง และสินค้าสต็อก POS สำหรับ Session ใหม่') }}</p>
          </div>

          <div class="grid gap-3">
            <article v-for="(brand, index) in auth.defaultSettings.shuttleBrands" :key="brand.id" class="grid gap-3 rounded-xl border border-stone-200 bg-paper-100 p-3 dark:border-stone-700 dark:bg-stone-800/70">
              <div class="flex min-w-0 items-end gap-2">
                <label class="grid min-w-0 flex-1 gap-1.5">
                  <span class="text-xs font-black text-stone-500 dark:text-stone-400">{{ uiText('ชื่อยี่ห้อลูกแบด') }}</span>
                  <input v-model="brand.name" class="h-11 min-w-0 rounded-lg border border-stone-200 bg-white px-3 font-bold dark:border-stone-700 dark:bg-stone-900" :placeholder="uiText('ชื่อยี่ห้อ')" />
                </label>
                <label class="flex h-11 shrink-0 items-center gap-2 rounded-lg border border-stone-200 bg-white px-3 text-sm font-bold dark:border-stone-700 dark:bg-stone-900">
                  <input v-model="brand.active" type="checkbox" class="h-4 w-4 accent-court-600" />
                  {{ uiText('ใช้งาน') }}
                </label>
                <button type="button" class="grid h-11 w-11 shrink-0 place-items-center rounded-lg border border-rose-200 text-rose-700 transition hover:bg-rose-50 disabled:cursor-not-allowed disabled:opacity-35 dark:border-rose-900/60 dark:text-rose-300 dark:hover:bg-rose-950/30" :disabled="auth.defaultSettings.shuttleBrands.length <= 1" :aria-label="uiText('ลบยี่ห้อลูกแบด')" @click="removeAdminDefaultShuttleBrand(index)">
                  <Trash2 class="h-4 w-4" />
                </button>
              </div>

              <div class="grid min-w-0 gap-3 md:grid-cols-[10rem_minmax(0,1fr)]">
                <label class="grid min-w-0 gap-1.5">
                  <span class="text-xs font-black text-stone-500 dark:text-stone-400">{{ uiText('ราคาต่อลูก') }}</span>
                  <input :value="Number(brand.priceSatang ?? Math.round(Number(brand.price || 0) * 100)) / 100" type="number" min="0" step="0.01" :disabled="Boolean(brand.posProductId)" class="h-11 min-w-0 rounded-lg border border-stone-200 bg-white px-3 font-bold tabular-nums disabled:cursor-not-allowed disabled:bg-stone-100 disabled:text-stone-500 dark:border-stone-700 dark:bg-stone-900 dark:disabled:bg-stone-900/50" placeholder="0.00" @input="updateShuttleBrandPrice(brand, $event)" />
                  <small v-if="brand.posProductId" class="font-bold text-court-700 dark:text-court-300">{{ uiText('ใช้ราคา POS') }} {{ moneyValue(Number(brand.priceSatang || 0) / 100) }}</small>
                  <small v-else class="font-semibold text-stone-500">{{ uiText('ราคาสำรองของ Match') }}</small>
                </label>
                <label class="grid min-w-0 gap-1.5">
                  <span class="text-xs font-black text-stone-500 dark:text-stone-400">{{ uiText('เชื่อมสินค้าสต็อก POS') }}</span>
                  <ProductStockCombobox v-model="brand.posProductId" :api-request="apiRequest" @selected-product="applyLinkedShuttleProduct(brand, $event)" />
                  <small class="font-semibold text-stone-500">{{ uiText('เลือกเฉพาะสินค้าที่เปิดติดตามสต็อก') }}</small>
                </label>
              </div>
            </article>
          </div>

          <div class="grid gap-3 rounded-xl border border-dashed border-stone-300 bg-white p-3 dark:border-stone-700 dark:bg-stone-900/50 sm:grid-cols-[minmax(0,1fr)_9rem_auto] sm:items-end">
            <label class="grid min-w-0 gap-1.5">
              <span class="text-xs font-black text-stone-500 dark:text-stone-400">{{ uiText('เพิ่มยี่ห้อใหม่') }}</span>
              <input v-model="forms.adminDefaultNewShuttleBrandName" class="h-11 min-w-0 rounded-lg border border-stone-200 bg-paper-50 px-3 font-bold dark:border-stone-700 dark:bg-stone-800" :placeholder="uiText('ชื่อยี่ห้อลูกแบด')" />
            </label>
            <label class="grid min-w-0 gap-1.5">
              <span class="text-xs font-black text-stone-500 dark:text-stone-400">{{ uiText('ราคาเริ่มต้น') }}</span>
              <input v-model.number="forms.adminDefaultNewShuttleBrandPrice" type="number" min="0" step="0.01" class="h-11 min-w-0 rounded-lg border border-stone-200 bg-paper-50 px-3 font-bold tabular-nums dark:border-stone-700 dark:bg-stone-800" placeholder="0.00" />
            </label>
            <button type="button" class="inline-flex h-11 items-center justify-center gap-2 rounded-lg bg-stone-900 px-4 text-sm font-black text-white transition hover:bg-stone-800 dark:bg-white dark:text-stone-900 dark:hover:bg-stone-100" @click="addAdminDefaultShuttleBrand"><Plus class="h-4 w-4" />{{ uiText('เพิ่ม') }}</button>
          </div>
          <p class="rounded-lg bg-court-500/10 px-3 py-2.5 text-xs font-semibold leading-5 text-court-700 dark:text-court-300">{{ uiText('สินค้า POS ต้องเปิดติดตามสต็อก เมื่อสร้าง Session ใหม่ การใช้ลูกแบด 1 ลูกจะตัดสินค้าที่เชื่อมไว้ 1 หน่วย') }}</p>
        </div>

        <div v-show="adminDefaultSettingsTab === 'match'" class="grid gap-2 rounded-lg border border-stone-200 p-3 dark:border-stone-700">
          <div>
            <p class="font-black">{{ uiText('คำอ่านตอนเรียกคิว') }}</p>
            <p class="mt-1 text-xs font-semibold text-stone-500 dark:text-stone-400">{{ uiText('ใช้เป็นข้อความเริ่มต้นของ Session แบบ LiveMatch') }}</p>
          </div>
          <textarea v-model="auth.defaultSettings.announcementTemplate" rows="5" class="rounded-md border border-stone-200 bg-paper-50 px-3 py-2 text-sm font-semibold dark:border-stone-700 dark:bg-stone-800" :placeholder="uiText('บุฟเฟ่ต์สนามที่ {court}\n{pause}\nคุณ{a} คุณ{b} คุณ{c} คุณ{d}')"></textarea>
          <p class="text-xs font-semibold text-stone-500 dark:text-stone-400">{{ uiText('ตัวแปร: court, pause, a, b, c, d') }}</p>
        </div>
        <section v-show="adminDefaultSettingsTab === 'match'" class="overflow-hidden rounded-xl border border-stone-200 bg-paper-50 dark:border-stone-700 dark:bg-stone-800/60">
          <div class="flex items-start justify-between gap-3 px-4 pb-3 pt-4">
            <div class="min-w-0">
              <p class="font-black">{{ uiText('เสียงกริ่งก่อนเรียกคิว') }}</p>
              <p class="mt-1 text-xs font-semibold leading-5 text-stone-500 dark:text-stone-400">{{ uiText('เสียงจะเล่นหนึ่งครั้งก่อนระบบอ่านชื่อผู้เล่น') }}</p>
            </div>
            <span class="shrink-0 rounded-full px-2.5 py-1 text-[11px] font-black" :class="auth.defaultSettings.announcementBellKey ? 'bg-court-500/15 text-court-700 dark:text-court-300' : 'bg-stone-200/70 text-stone-600 dark:bg-stone-700 dark:text-stone-300'">
              {{ auth.defaultSettings.announcementBellKey ? uiText('กำหนดเอง') : uiText('ค่าเริ่มต้น') }}
            </span>
          </div>
          <div class="mx-3 flex min-w-0 items-center gap-3 rounded-lg border border-stone-200 bg-white p-3 dark:border-stone-700 dark:bg-stone-900">
            <span class="grid h-11 w-11 shrink-0 place-items-center rounded-full bg-court-500 text-white shadow-sm"><Volume2 class="h-5 w-5" /></span>
            <div class="min-w-0 flex-1">
              <p class="truncate text-sm font-black">{{ auth.defaultSettings.announcementBellName || uiText('เสียงกริ่ง LiveMatch') }}</p>
              <p class="mt-0.5 text-xs font-semibold text-stone-400">{{ auth.defaultSettings.announcementBellKey ? uiText('ไฟล์เสียงที่อัปโหลด') : uiText('เสียงมาตรฐานของระบบ') }}</p>
            </div>
            <button type="button" class="grid h-10 w-10 shrink-0 place-items-center rounded-full border border-stone-200 text-court-700 transition hover:bg-court-500/10 disabled:opacity-50 dark:border-stone-700 dark:text-court-300" :disabled="announcementBellPlaying || announcementBellSaving" :aria-label="uiText('ทดลองฟังเสียงกริ่ง')" @click="previewAnnouncementBell">
              <RefreshCw v-if="announcementBellPlaying" class="h-4 w-4 animate-spin" />
              <Play v-else class="ml-0.5 h-4 w-4 fill-current" />
            </button>
          </div>

          <div class="flex flex-col gap-2 px-3 py-3 sm:flex-row sm:items-center">
            <label class="inline-flex h-10 cursor-pointer items-center justify-center gap-2 rounded-md bg-court-500 px-4 text-sm font-black text-white transition hover:bg-court-600 sm:w-auto" :class="announcementBellSaving ? 'pointer-events-none opacity-60' : ''">
              <RefreshCw v-if="announcementBellSaving" class="h-4 w-4 animate-spin" />
              <Upload v-else class="h-4 w-4" />
              {{ announcementBellSaving ? uiText('กำลังอัปโหลด...') : (auth.defaultSettings.announcementBellKey ? uiText('เปลี่ยนเสียง') : uiText('อัปโหลดเสียง')) }}
              <input class="sr-only" type="file" accept="audio/mpeg,audio/wav,audio/ogg,audio/webm,.mp3,.wav,.ogg,.webm" :disabled="announcementBellSaving" @change="handleAnnouncementBellUpload" />
            </label>
            <button v-if="auth.defaultSettings.announcementBellKey" type="button" class="inline-flex h-10 items-center justify-center gap-2 rounded-md px-3 text-sm font-black text-stone-500 transition hover:bg-rose-500/10 hover:text-rose-700 disabled:opacity-60 dark:text-stone-400 dark:hover:text-rose-300" :disabled="announcementBellSaving" @click="removeAnnouncementBell">
              <Trash2 class="h-4 w-4" />
              {{ uiText('คืนค่าเสียงเริ่มต้น') }}
            </button>
            <p class="text-center text-[11px] font-semibold text-stone-400 sm:ml-auto sm:text-right">{{ uiText('MP3, WAV, OGG, WebM · สูงสุด 2 MB') }}</p>
          </div>
        </section>
        <label v-show="adminDefaultSettingsTab === 'match'" class="flex items-center justify-between gap-4 rounded-lg border border-court-200 bg-court-500/10 p-4 dark:border-court-900/60">
          <span>
            <span class="block font-black">{{ uiText('อนุญาตเพิ่มขาจรด้วย Enter') }}</span>
            <span class="mt-1 block text-xs font-semibold text-stone-500 dark:text-stone-400">{{ uiText('มีผลทันทีกับ Match ทุก Session') }}<span v-if="!auth.matchPolicy.allowMatchGuestEntry"> {{ uiText('ระบบจะไม่สามารถเพิ่มขาจรได้') }}</span></span>
          </span>
          <input v-model="auth.matchPolicy.allowMatchGuestEntry" type="checkbox" class="h-5 w-5 shrink-0" />
        </label>
      </div>

      <div class="grid gap-4 lg:grid-cols-2">
        <div v-show="adminDefaultSettingsTab === 'courts'" class="grid gap-2 rounded-lg border border-stone-200 p-3 dark:border-stone-700 lg:col-span-2">
          <div>
            <p class="font-black">{{ uiText('ชื่อสนาม') }}</p>
            <p class="mt-1 text-xs font-semibold text-stone-500 dark:text-stone-400">{{ uiText('เรียงตามลำดับที่ต้องการให้แสดงตอนเลือกสนาม') }}</p>
          </div>
          <div v-for="(court, index) in auth.defaultSettings.courtNames" :key="index" class="grid grid-cols-[1fr_auto] gap-2">
            <input v-model="auth.defaultSettings.courtNames[index]" class="h-10 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" />
            <button class="h-10 rounded-md border border-rose-200 px-3 text-sm font-black text-rose-700 disabled:opacity-40 dark:border-rose-900/60 dark:text-rose-300" :disabled="auth.defaultSettings.courtNames.length <= 1" @click="removeAdminDefaultCourt(index)">{{ uiText('ลบ') }}</button>
          </div>
          <div class="grid grid-cols-[1fr_auto] gap-2">
            <input v-model="forms.adminDefaultNewCourtName" class="h-10 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" :placeholder="uiText('ชื่อสนามใหม่')" />
            <button class="h-10 rounded-md bg-stone-900 px-3 text-sm font-black text-white dark:bg-white dark:text-stone-900" @click="addAdminDefaultCourt">{{ uiText('เพิ่มสนาม') }}</button>
          </div>
        </div>

        <div v-show="adminDefaultSettingsTab === 'match'" class="grid gap-2 rounded-lg border border-stone-200 p-3 dark:border-stone-700 lg:col-span-2">
          <div>
            <p class="font-black">{{ uiText('ระดับมือ LiveMatch') }}</p>
            <p class="mt-1 text-xs font-semibold text-stone-500 dark:text-stone-400">{{ uiText('เรียงจากระดับเบาไปหนักสำหรับใช้จับคู่') }}</p>
          </div>
          <div v-for="(level, index) in auth.defaultSettings.levels" :key="index" class="grid grid-cols-[1fr_auto] gap-2">
            <input v-model="auth.defaultSettings.levels[index]" class="h-10 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" />
            <button class="h-10 rounded-md border border-rose-200 px-3 text-sm font-black text-rose-700 disabled:opacity-40 dark:border-rose-900/60 dark:text-rose-300" :disabled="auth.defaultSettings.levels.length <= 1" @click="removeAdminDefaultLevel(index)">{{ uiText('ลบ') }}</button>
          </div>
          <div class="grid grid-cols-[1fr_auto] gap-2">
            <input v-model="forms.adminDefaultNewLevelName" class="h-10 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" :placeholder="uiText('ระดับใหม่')" />
            <button class="h-10 rounded-md bg-stone-900 px-3 text-sm font-black text-white dark:bg-white dark:text-stone-900" @click="addAdminDefaultLevel">{{ uiText('เพิ่มระดับ') }}</button>
          </div>
        </div>
      </div>

      </div>

      <div class="match-dialog-footer match-defaults-footer">
        <p v-if="forms.adminDefaultSettingsStatus" class="match-defaults-status min-w-0 flex-1 text-sm font-bold text-court-700 dark:text-court-300" role="status">{{ uiText(forms.adminDefaultSettingsStatus) }}</p>
        <span v-else class="hidden text-xs font-semibold text-stone-500 sm:block">{{ adminDefaultSettingsTab === 'system' ? uiText('บันทึกข้อมูลระบบ') : adminDefaultSettingsTab === 'match' ? uiText('บันทึกนโยบายและค่าเริ่มต้น') : adminDefaultSettingsTab === 'announcements' ? uiText('บันทึกประกาศ') : uiText('บันทึกค่าเริ่มต้น') }}</span>
        <div class="ml-auto grid grid-cols-2 gap-2">
          <button class="match-secondary-button" @click="closeAdminDefaultSettingsModal">{{ uiText('ยกเลิก') }}</button>
          <button class="match-primary-button" :disabled="adminDefaultSettingsSaving" @click="saveCurrentSettings">
            <RefreshCw v-if="adminDefaultSettingsSaving" class="h-4 w-4 animate-spin" />
            <CheckCircle2 v-else class="h-4 w-4" />
            {{ adminDefaultSettingsSaving ? uiText('กำลังบันทึก...') : uiText('บันทึก') }}
          </button>
        </div>
      </div>
    </section>
    </div>

    <div class="match-admin-analysis grid gap-4 lg:grid-cols-[1.15fr_0.85fr]">
      <section class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
        <div class="flex items-center justify-between gap-3">
          <div>
            <p class="text-sm font-semibold text-stone-500 dark:text-stone-400">{{ uiText('การเงินรวม') }}</p>
            <h2 class="mt-1 text-xl font-black">{{ uiText('สมาชิกจ่ายแล้ว') }} {{ paymentPercent }}%</h2>
          </div>
          <CreditCard class="h-6 w-6 text-court-600 dark:text-court-300" />
        </div>
        <div class="match-admin-payment-meter mt-4 h-3 overflow-hidden rounded-full bg-paper-100 dark:bg-stone-800">
          <div class="h-full rounded-full bg-court-500 transition-all" :style="{ width: `${paymentPercent}%` }"></div>
        </div>
        <div class="mt-4 grid gap-3 sm:grid-cols-3">
          <div class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
            <p class="text-xs font-bold text-stone-500 dark:text-stone-400">{{ uiText('รายรับประเมิน') }}</p>
            <p class="mt-1 text-lg font-black tabular-nums">{{ moneyValue(totals.revenue) }}</p>
          </div>
          <div class="rounded-md bg-court-500/10 p-3">
            <p class="text-xs font-bold text-court-700 dark:text-court-300">{{ uiText('สมาชิกจ่ายแล้ว') }}</p>
            <p class="mt-1 text-lg font-black tabular-nums">{{ numberValue(totals.paidPlayers) }} {{ uiText('คน') }}</p>
          </div>
          <div class="rounded-md bg-amber-100 p-3 dark:bg-amber-950/40">
            <p class="text-xs font-bold text-amber-800 dark:text-amber-300">{{ uiText('ยังไม่จ่าย') }}</p>
            <p class="mt-1 text-lg font-black tabular-nums">{{ numberValue(totals.unpaidPlayers) }} {{ uiText('คน') }}</p>
          </div>
        </div>
      </section>

      <section class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
        <div class="flex items-center justify-between gap-3">
          <div>
            <p class="text-sm font-semibold text-stone-500 dark:text-stone-400">{{ uiText('สถานะเกม') }}</p>
            <h2 class="mt-1 text-xl font-black">{{ uiText('ภาพรวมการแข่งขัน') }}</h2>
          </div>
          <Activity class="h-6 w-6 text-court-600 dark:text-court-300" />
        </div>
        <div class="mt-4 space-y-3">
          <div>
            <div class="flex justify-between text-sm font-bold"><span>{{ uiText('รอคิว') }}</span><span>{{ numberValue(totals.queueMatches) }} {{ uiText('เกม') }}</span></div>
            <div class="mt-2 h-2 overflow-hidden rounded-full bg-paper-100 dark:bg-stone-800"><div class="h-full rounded-full bg-amber-500" :style="{ width: `${queuePercent}%` }"></div></div>
          </div>
          <div>
            <div class="flex justify-between text-sm font-bold"><span>{{ uiText('กำลังแข่ง') }}</span><span>{{ numberValue(totals.liveMatches) }} {{ uiText('เกม') }}</span></div>
            <div class="mt-2 h-2 overflow-hidden rounded-full bg-paper-100 dark:bg-stone-800"><div class="h-full rounded-full bg-court-500" :style="{ width: `${livePercent}%` }"></div></div>
          </div>
          <div>
            <div class="flex justify-between text-sm font-bold"><span>{{ uiText('ประวัติ') }}</span><span>{{ numberValue(totals.historyMatches) }} {{ uiText('เกม') }}</span></div>
            <div class="mt-2 h-2 overflow-hidden rounded-full bg-paper-100 dark:bg-stone-800"><div class="h-full rounded-full bg-stone-700 dark:bg-stone-300" :style="{ width: `${historyPercent}%` }"></div></div>
          </div>
        </div>
      </section>
    </div>

    <div class="match-admin-details grid grid-cols-2 gap-3 xl:grid-cols-4">
      <article v-for="stat in detailStats" :key="stat.label" class="rounded-lg border border-stone-200 bg-white p-3 dark:border-stone-700 dark:bg-stone-900 sm:p-4">
        <div class="flex items-center gap-2 text-stone-500 dark:text-stone-400">
          <component :is="stat.icon" class="h-4 w-4" />
          <p class="text-xs font-bold sm:text-sm">{{ uiText(stat.label) }}</p>
        </div>
        <p class="mt-2 text-xl font-black tabular-nums sm:text-2xl">{{ uiText(stat.value) }}</p>
        <p class="mt-1 text-xs font-semibold text-stone-500 dark:text-stone-400">{{ uiText(stat.caption) }}</p>
      </article>
    </div>

    <div class="grid gap-4">
      <section class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
        <div class="flex items-center justify-between gap-3">
          <div>
            <p class="text-sm font-semibold text-stone-500 dark:text-stone-400">{{ uiText('Session ล่าสุด') }}</p>
            <h2 class="mt-1 font-black">{{ uiText('รายละเอียดแยกสนาม') }}</h2>
          </div>
          <span class="rounded-md bg-paper-100 px-3 py-1 text-xs font-black text-stone-600 dark:bg-stone-800 dark:text-stone-300">{{ sessions.length }} {{ uiText('รายการ') }}</span>
        </div>

        <div class="match-admin-session-list mt-4 overflow-hidden rounded-lg border border-stone-200 dark:border-stone-800">
          <div class="hidden grid-cols-[1.2fr_0.65fr_0.8fr_0.65fr_0.75fr_5rem] gap-3 bg-paper-100 px-3 py-2 text-xs font-black text-stone-500 dark:bg-stone-800 dark:text-stone-300 md:grid">
            <span>Session</span><span>{{ uiText('สมาชิก') }}</span><span>{{ uiText('เกม') }}</span><span>{{ uiText('ลูกแบด') }}</span><span class="text-right">{{ uiText('รายรับ') }}</span><span class="text-right">{{ uiText('เปิด') }}</span>
          </div>
          <div v-for="session in pagedSessions" :key="session.id" class="border-t border-stone-200 p-3 first:border-t-0 dark:border-stone-800 md:grid md:grid-cols-[1.2fr_0.65fr_0.8fr_0.65fr_0.75fr_5rem] md:items-center md:gap-3">
            <div class="min-w-0">
              <p class="truncate font-black">{{ session.name }}</p>
              <p class="mt-1 truncate text-xs font-semibold text-stone-500 dark:text-stone-400">
                <span class="rounded bg-paper-100 px-1.5 py-0.5 font-black dark:bg-stone-800">{{ session.type || 'liveMatch' }}</span>
                {{ uiText('· อัปเดต') }} {{ session.updatedAt || '-' }}
              </p>
            </div>
            <div class="mt-3 grid grid-cols-2 gap-2 text-sm md:mt-0 md:block">
              <p class="font-black tabular-nums">{{ numberValue(session.players) }} {{ uiText('คน') }}</p>
              <p class="flex items-center gap-1 text-xs font-bold text-stone-500 dark:text-stone-400">
                <CheckCircle2 class="h-3.5 w-3.5 text-court-600" />{{ numberValue(session.paidPlayers) }}
                <XCircle class="ml-1 h-3.5 w-3.5 text-amber-600" />{{ numberValue(session.unpaidPlayers) }}
              </p>
            </div>
            <div class="mt-3 grid grid-cols-3 gap-2 text-xs font-bold md:mt-0">
              <span class="rounded-md bg-amber-100 px-2 py-1 text-amber-800 dark:bg-amber-950/40 dark:text-amber-300">{{ uiText('รอ') }} {{ numberValue(session.queueMatches) }}</span>
              <span class="rounded-md bg-court-500/10 px-2 py-1 text-court-700 dark:text-court-300">{{ uiText('แข่ง') }} {{ numberValue(session.liveMatches) }}</span>
              <span class="rounded-md bg-paper-100 px-2 py-1 text-stone-600 dark:bg-stone-800 dark:text-stone-300">{{ uiText('จบ') }} {{ numberValue(session.historyMatches) }}</span>
            </div>
            <p class="mt-3 font-black tabular-nums md:mt-0">{{ numberValue(session.shuttles) }} {{ uiText('ลูก') }}</p>
            <p class="mt-3 text-right text-lg font-black tabular-nums md:mt-0">{{ moneyValue(session.revenue) }}</p>
            <button class="mt-3 inline-flex h-10 w-full items-center justify-center gap-2 rounded-md border border-stone-200 bg-white px-3 text-sm font-black transition hover:bg-paper-100 dark:border-stone-700 dark:bg-stone-900 dark:hover:bg-stone-800 md:mt-0" @click="openOwnedSession(session.id)">
              <Eye class="h-4 w-4" />
              {{ uiText('เปิด') }}
            </button>
          </div>
          <p v-if="!sessions.length" class="p-4 text-sm font-semibold text-stone-500 dark:text-stone-400">{{ uiText('ยังไม่มี session') }}</p>
        </div>

        <div v-if="sessions.length" class="mt-3 flex items-center justify-between gap-3">
          <button class="inline-flex h-10 items-center gap-2 rounded-md border border-stone-200 px-3 text-sm font-bold disabled:opacity-40 dark:border-stone-700" :disabled="sessionPage <= 1" @click="changeSessionPage(sessionPage - 1)">
            <ChevronLeft class="h-4 w-4" />
            {{ uiText('ก่อนหน้า') }}
          </button>
          <span class="text-sm font-black">{{ uiText('หน้า') }} {{ sessionPage }} / {{ sessionPages }}</span>
          <button class="inline-flex h-10 items-center gap-2 rounded-md border border-stone-200 px-3 text-sm font-bold disabled:opacity-40 dark:border-stone-700" :disabled="sessionPage >= sessionPages" @click="changeSessionPage(sessionPage + 1)">
            {{ uiText('ถัดไป') }}
            <ChevronRight class="h-4 w-4" />
          </button>
        </div>
      </section>
    </div>

    <div v-if="ui.showCreateSessionModal" class="match-dialog-backdrop fixed inset-0 z-40 grid place-items-end bg-black/40 p-3 sm:place-items-center" role="dialog" aria-modal="true" aria-labelledby="create-session-title">
      <div class="w-full max-w-lg rounded-lg bg-white p-4 shadow-soft dark:bg-stone-900">
        <div class="flex items-start justify-between gap-3">
          <div>
            <h2 id="create-session-title" class="text-lg font-black">{{ uiText('สร้าง session') }}</h2>
            <p class="mt-1 text-sm font-semibold text-stone-500 dark:text-stone-400">{{ uiText('เลือกประเภท session ที่ต้องการสร้าง') }}</p>
          </div>
          <button class="grid h-9 w-9 place-items-center rounded-md border border-stone-200 disabled:opacity-40 dark:border-stone-700" :aria-label="uiText('ปิด modal')" :disabled="forms.sessionCreateSubmitting" @click="ui.showCreateSessionModal = false">
            <X class="h-4 w-4" />
          </button>
        </div>

        <input v-model="forms.sessionCreateName" class="mt-4 h-11 w-full rounded-md border border-stone-200 bg-paper-50 px-3 font-semibold outline-none focus:border-court-500 disabled:opacity-60 dark:border-stone-700 dark:bg-stone-800" :placeholder="uiText('ชื่อ session')" :disabled="forms.sessionCreateSubmitting" />

        <div v-if="subscription" class="mt-3 rounded-md border px-3 py-2 text-sm" :class="canUseSubscription ? 'border-court-500 bg-court-500/10 text-court-700 dark:text-court-300' : 'border-stone-200 bg-paper-100 text-stone-600 dark:border-stone-700 dark:bg-stone-800 dark:text-stone-300'">
          <p class="font-black">
            {{ canUseSubscription ? t(`สิทธิ์รายเดือนเหลือ ${subscription.remaining}/${subscription.totalSessions} Session`, `Monthly credits left: ${subscription.remaining}/${subscription.totalSessions}`) : subscription.status === 'upcoming' ? uiText('แพ็กเกจยังไม่ถึงวันเริ่ม') : uiText('แพ็กเกจไม่มีสิทธิ์คงเหลือ') }}
          </p>
          <p class="mt-0.5 text-xs font-semibold">{{ subscription.startDate }} – {{ subscription.endDate }} {{ uiText('· ระบบใช้สิทธิ์ก่อน Coin อัตโนมัติ') }}</p>
        </div>

        <div class="mt-4 grid gap-3 sm:grid-cols-2">
          <button type="button" class="rounded-md border p-4 text-left transition disabled:opacity-60" :disabled="forms.sessionCreateSubmitting" :class="forms.sessionCreateType === 'liveMatch' ? 'border-court-500 bg-court-500/10 ring-2 ring-court-500/20' : 'border-stone-200 bg-paper-100 hover:bg-paper-50 dark:border-stone-700 dark:bg-stone-800 dark:hover:bg-stone-700'" @click="forms.sessionCreateType = 'liveMatch'">
            <Radio class="h-6 w-6 text-court-600 dark:text-court-300" />
            <p class="mt-3 text-lg font-black">liveMatch</p>
            <p class="mt-1 text-xs font-black text-court-700 dark:text-court-300">{{ uiText('ใช้งานได้ 3 วันนับจากเวลาสร้าง session') }}</p>
            <template v-if="liveMatchQuote">
              <div v-if="liveMatchQuote.discountPercent > 0" class="mt-2 flex flex-wrap items-center gap-2 text-xs font-black">
                <span class="text-stone-400 line-through">{{ liveMatchQuote.baseCost }} coin</span>
                <span class="rounded bg-coral-100 px-2 py-0.5 text-coral-500">{{ uiText('ลด') }} {{ liveMatchQuote.discountPercent }}%</span>
              </div>
              <p class="mt-1 text-sm font-black text-stone-700 dark:text-stone-200">{{ liveMatchQuote.finalCost }} coin <span v-if="canUseSubscription" class="font-semibold text-stone-500">{{ uiText('หลังสิทธิ์หมด') }}</span></p>
              <p v-if="canUseSubscription" class="mt-1 text-xs font-black text-court-700 dark:text-court-300">{{ uiText('ครั้งนี้ใช้สิทธิ์รายเดือน') }}</p>
            </template>
            <p v-else class="mt-1 text-sm font-semibold text-stone-500 dark:text-stone-400">{{ uiText('ยังไม่ได้ตั้งราคา coin') }}</p>
            <p v-if="forms.sessionCreateType === 'liveMatch' && createBlockedText" class="mt-2 text-xs font-black text-red-700 dark:text-red-300">{{ uiText(createBlockedText) }}</p>
          </button>

          <button type="button" class="rounded-md border p-4 text-left transition disabled:opacity-60" :disabled="forms.sessionCreateSubmitting" :class="forms.sessionCreateType === 'liveShare' ? 'border-shuttle-500 bg-shuttle-400/15 ring-2 ring-shuttle-500/20' : 'border-stone-200 bg-paper-100 hover:bg-paper-50 dark:border-stone-700 dark:bg-stone-800 dark:hover:bg-stone-700'" @click="forms.sessionCreateType = 'liveShare'">
            <Share2 class="h-6 w-6 text-stone-500" />
            <p class="mt-3 text-lg font-black">liveShare</p>
            <p class="mt-1 text-xs font-black text-court-700 dark:text-court-300">{{ uiText('คิดค่าสนามและลูกแบดตามชั่วโมงเล่น') }}</p>
            <template v-if="liveShareQuote">
              <div v-if="liveShareQuote.discountPercent > 0" class="mt-2 flex flex-wrap items-center gap-2 text-xs font-black">
                <span class="text-stone-400 line-through">{{ liveShareQuote.baseCost }} coin</span>
                <span class="rounded bg-coral-100 px-2 py-0.5 text-coral-500">{{ uiText('ลด') }} {{ liveShareQuote.discountPercent }}%</span>
              </div>
              <p class="mt-1 text-sm font-black text-stone-700 dark:text-stone-200">{{ liveShareQuote.finalCost }} coin <span v-if="canUseSubscription" class="font-semibold text-stone-500">{{ uiText('หลังสิทธิ์หมด') }}</span></p>
              <p v-if="canUseSubscription" class="mt-1 text-xs font-black text-court-700 dark:text-court-300">{{ uiText('ครั้งนี้ใช้สิทธิ์รายเดือน') }}</p>
            </template>
            <p v-else class="mt-1 text-sm font-semibold text-stone-500 dark:text-stone-400">{{ uiText('ยังไม่ได้ตั้งราคา coin') }}</p>
          </button>
        </div>

        <div class="mt-4 grid grid-cols-[1fr_auto] gap-2">
          <button type="button" class="h-11 rounded-md border border-stone-200 px-4 font-bold disabled:opacity-40 dark:border-stone-700" :disabled="forms.sessionCreateSubmitting" @click="ui.showCreateSessionModal = false">{{ uiText('ยกเลิก') }}</button>
          <button type="button" class="inline-flex h-11 items-center justify-center gap-2 rounded-md bg-court-500 px-5 font-black text-white transition hover:bg-court-600 disabled:opacity-50" :disabled="!canCreateSelectedSession" @click="createSession">
            <RefreshCw v-if="forms.sessionCreateSubmitting" class="h-4 w-4 animate-spin" />
            <Plus v-else class="h-4 w-4" />
            {{ forms.sessionCreateSubmitting ? uiText('กำลังสร้าง Session...') : uiText('สร้าง') }}
          </button>
        </div>
        <p v-if="forms.sessionCreateStatus" class="mt-2 rounded-md bg-paper-100 px-3 py-2 text-sm font-bold text-stone-600 dark:bg-stone-800 dark:text-stone-300">{{ uiText(forms.sessionCreateStatus) }}</p>
        <p v-if="createBlockedText" class="mt-2 rounded-md bg-amber-50 px-3 py-2 text-sm font-bold text-amber-800 dark:bg-amber-950/40 dark:text-amber-300">{{ uiText(createBlockedText) }}</p>
      </div>
    </div>
    <Teleport to="body">
      <div v-if="profile" class="match-dialog-backdrop fixed inset-0 z-[100] grid place-items-center bg-black/60 p-3" @click.self="closeProfile()" @keydown.esc="closeProfile()">
        <form role="dialog" aria-modal="true" aria-labelledby="match-profile-title" class="match-dialog-theme match-profile-dialog" @submit.prevent="saveProfile">
          <header class="match-dialog-header">
            <div>
              <p class="match-section-kicker">{{ uiText('บัญชีผู้ดูแล') }}</p>
              <h2 id="match-profile-title">{{ uiText('โปรไฟล์แอดมิน') }}</h2>
            </div>
            <button type="button" class="match-icon-button" :aria-label="uiText('ปิดโปรไฟล์')" :disabled="profileBusy" @click="closeProfile()"><X :size="20" /></button>
          </header>
          <div class="match-profile-content">
            <fieldset :disabled="!profileLoaded || profileBusy" class="match-profile-fields">
              <section class="match-profile-avatar-row">
                <div class="match-profile-avatar">
                  <img v-if="profile.image" :src="profile.image" :alt="uiText('รูปโปรไฟล์')" />
                  <UserRound v-else :size="32" aria-hidden="true" />
                </div>
                <div class="match-profile-avatar-info">
                  <p class="match-avatar-name">{{ profile.name || uiText('แอดมิน') }}</p>
                  <p class="match-field-help">{{ uiText('PNG, JPG หรือ WebP · ไม่เกิน 1.4 MB') }}</p>
                  <label class="match-secondary-button match-upload-button"><ImagePlus :size="16" /> {{ uiText('เลือกรูปโปรไฟล์') }}<input type="file" accept="image/png,image/jpeg,image/webp" class="sr-only" :aria-label="uiText('รูปโปรไฟล์')" @change="profileImage" /></label>
                </div>
                <div class="match-profile-court-pattern" aria-hidden="true"></div>
              </section>
              <div class="match-form-section">
                <h3>{{ uiText('ข้อมูลบัญชี') }}</h3>
                <div class="match-form-grid">
                  <label class="match-field">{{ uiText('ชื่อ') }}<input v-model="profile.name" required maxlength="200" autocomplete="name" /></label>
                  <label class="match-field">{{ uiText('เบอร์โทร') }}<input v-model="profile.phone" type="tel" maxlength="40" autocomplete="tel" :placeholder="uiText('กรอกเบอร์โทร')" /></label>
                  <label class="match-field match-field-wide">{{ uiText('อีเมล') }}<span class="match-locked-input"><Lock :size="17" aria-hidden="true" /><input :value="profile.email" :title="profile.email" type="email" readonly autocomplete="email" aria-readonly="true" /></span><small class="match-field-help">{{ uiText('เปลี่ยนอีเมลได้เฉพาะผ่าน Backoffice') }}</small></label>
                </div>
              </div>
              <section class="match-form-section match-profile-password">
                <div><h3>{{ uiText('เปลี่ยนรหัสผ่าน') }}</h3><p class="match-field-help">{{ uiText('กรอกทั้งสองช่องเมื่อต้องการเปลี่ยนรหัสผ่าน') }}</p></div>
                <div class="match-form-grid">
                  <label class="match-field">{{ uiText('รหัสผ่านปัจจุบัน') }}<input v-model="profile.currentPassword" type="password" autocomplete="current-password" :required="Boolean(profile.password)" :placeholder="uiText('รหัสผ่านปัจจุบัน')" /></label>
                  <label class="match-field">{{ uiText('รหัสผ่านใหม่') }}<input v-model="profile.password" type="password" autocomplete="new-password" minlength="8" :placeholder="uiText('อย่างน้อย 8 ตัวอักษร')" /></label>
                </div>
              </section>
            </fieldset>
            <p v-if="!profileLoaded && !profileError" class="match-field-help" role="status">{{ uiText('กำลังโหลดโปรไฟล์...') }}</p>
            <p v-if="profileError" role="alert" class="match-form-error">{{ uiText(profileError) }}</p>
          </div>
          <footer class="match-dialog-footer">
            <button type="button" :disabled="profileBusy" class="match-secondary-button" @click="closeProfile()">{{ uiText('ยกเลิก') }}</button>
            <button type="submit" :disabled="profileBusy || profileImageLoading || !profileLoaded" class="match-primary-button"><RefreshCw v-if="profileBusy" class="h-4 w-4 animate-spin" /><CheckCircle2 v-else :size="17" /> {{ profileBusy ? uiText('กำลังบันทึก...') : uiText('บันทึก') }}</button>
          </footer>
        </form>
      </div>
    </Teleport>
  </section>
</template>
