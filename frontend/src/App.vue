<script setup>
import { computed, defineAsyncComponent, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { sportModalFocus as vSportModalFocus } from './components/sportModalFocus.js'
import { createAnnouncementAudioCache } from './utils/announcementAudioCache.js'
import { playAudioUntilEnded } from './utils/audioPlayback.js'
import { arrangeTeamsByTeammateHistory } from './utils/teamRotation.js'
import { emptyMatchScores, validateMatchScores } from './matchScores.js'
import {
  Activity,
  ArrowLeft,
  BarChart3,
  BookOpen,
  Check,
  ClipboardList,
  Clock3,
  Coins,
  Copy,
  CreditCard,
  House,
  LayoutDashboard,
  UsersRound,
  ListTodo,
  RadioTower,
  Archive,
  SlidersHorizontal,
  Medal,
  Volume2,
  History,
  Home,
  ImagePlus,
  LogOut,
  Moon,
  Play,
  Plus,
  RefreshCw,
  Save,
  Settings,
  Share2,
  Shuffle,
  Sun,
  Upload,
  Users,
  X
} from '@lucide/vue'
import MatchSetupModal from './components/MatchSetupModal.vue'
import ManualTeamModal from './components/ManualTeamModal.vue'
import InstallPwaButton from './components/InstallPwaButton.vue'
import AuthPage from './pages/AuthPage.vue'
import BackofficePage from './pages/BackofficePage.vue'
import { installDomTranslator, uiText, language, levelText, t, toggleLanguage } from './i18n'
import { persistPublicTheme, persistTheme, readStoredPublicTheme, readStoredTheme } from './theme'
import { collectIdleWaitAlerts } from './idleWaitAlerts'
const AdminSupervisorPage = defineAsyncComponent(() => import('./pages/AdminSupervisorPage.vue'))
const DashboardPage = defineAsyncComponent(() => import('./pages/DashboardPage.vue'))
const HistoryPage = defineAsyncComponent(() => import('./pages/HistoryPage.vue'))
const HomePage = defineAsyncComponent(() => import('./pages/HomePage.vue'))
const HelpPage = defineAsyncComponent(() => import('./pages/HelpPage.vue'))
const LiveBoardPage = defineAsyncComponent(() => import('./pages/LiveBoardPage.vue'))
const LiveShareHoursPage = defineAsyncComponent(() => import('./pages/LiveShareHoursPage.vue'))
const LiveMatchPage = defineAsyncComponent(() => import('./pages/LiveMatchPage.vue'))
const PlayersPage = defineAsyncComponent(() => import('./pages/PlayersPage.vue'))
const QueuePage = defineAsyncComponent(() => import('./pages/QueuePage.vue'))
const SettingsPage = defineAsyncComponent(() => import('./pages/SettingsPage.vue'))
const SharedPlayersPage = defineAsyncComponent(() => import('./pages/SharedPlayersPage.vue'))
const SharedQueuePage = defineAsyncComponent(() => import('./pages/SharedQueuePage.vue'))
const VerifyEmailPage = defineAsyncComponent(() => import('./pages/VerifyEmailPage.vue'))
const MemberAdminPage = defineAsyncComponent(() => import('./pages/MemberAdminPage.vue'))
const BookingAdminPage = defineAsyncComponent(() => import('./pages/BookingAdminPage.vue'))
const PublicBookingPage = defineAsyncComponent(() => import('./pages/PublicBookingPage.vue'))
const PublicProfilePage = defineAsyncComponent(() => import('./pages/PublicProfilePage.vue'))

const apiUrl = import.meta.env.VITE_API_URL || ''
const routePath = window.location.pathname
const adminFeaturePage = routePath === '/admin/members' ? 'members' : routePath === '/admin/booking' ? 'booking' : ''
const adminReturnLoadingKey = 'livematch_admin_return_loading'
const publicBookingToken = routePath.startsWith('/booking/') ? routePath.slice('/booking/'.length).split('/')[0] : ''
const publicProfileToken = routePath.startsWith('/p/') ? routePath.slice('/p/'.length).split('/')[0] : ''
const isPublicBookingSurface = Boolean(publicBookingToken || publicProfileToken)
function bookingBlockSurfaceToken() {
	const path = window.location.pathname
	if (path.startsWith('/booking/')) return path.slice('/booking/'.length).split('/')[0]
	if (path.startsWith('/p/')) return path.slice('/p/'.length).split('/')[0]
	return ''
}
const isBookingBlockSurface = () => Boolean(bookingBlockSurfaceToken())
const adminNavigationKey = 'livematch_admin_navigation'
const restorableAdminTabs = new Set(['dashboard', 'players', 'livematch', 'queue', 'liveboard', 'history', 'settings', 'liveShareHours', 'help'])
const defaultAnnouncementTemplate = 'บุฟเฟ่ต์สนามที่ {court}\n{pause}\nคุณ{a} คุณ{b} คุณ{c} คุณ{d}'

function readAdminNavigation() {
  const params = new URLSearchParams(window.location.search)
  const sessionId = params.get('session') || ''
  const tab = params.get('tab') || ''
  if (sessionId) return { sessionId, tab: restorableAdminTabs.has(tab) ? tab : 'dashboard' }
  try {
    const saved = JSON.parse(window.sessionStorage.getItem(adminNavigationKey) || 'null')
    return saved?.sessionId ? { sessionId: saved.sessionId, tab: restorableAdminTabs.has(saved.tab) ? saved.tab : 'dashboard' } : null
  } catch {
    return null
  }
}

function persistAdminNavigation(sessionId, tab = 'dashboard') {
  const safeTab = restorableAdminTabs.has(tab) ? tab : 'dashboard'
  try { window.sessionStorage.setItem(adminNavigationKey, JSON.stringify({ sessionId, tab: safeTab })) } catch { /* URL remains the fallback. */ }
  const url = new URL(window.location.href)
  url.searchParams.set('session', sessionId)
  url.searchParams.set('tab', safeTab)
  window.history.replaceState({}, '', url)
}

function clearAdminNavigation() {
  try { window.sessionStorage.removeItem(adminNavigationKey) } catch { /* Ignore unavailable storage. */ }
  const url = new URL(window.location.href)
  url.searchParams.delete('session')
  url.searchParams.delete('tab')
  window.history.replaceState({}, '', url)
}

function defaultSessionSettingsTemplate() {
  return {
    entryFee: 120,
    clubEntryFee: 120,
    memberEntryFees: {},
    courtFeePerHour: 150,
    shuttleFee: 85,
    shuttleBrands: [{ id: 'default', name: 'ลูกแบดทั่วไป', price: 85, active: true }],
    courtCount: 4,
    courtNames: ['สนาม 1', 'สนาม 2', 'สนาม 3', 'สนาม 4'],
    levels: ['เบา', 'กลาง', 'หนัก'],
    announcementTemplate: defaultAnnouncementTemplate,
    announcementBellKey: '',
    announcementBellName: '',
    announcementBellMime: '',
    dashboardAnnouncements: []
  }
}

const tabs = computed(() => [
  { id: 'home', label: t('หน้าแรก', 'Home'), icon: House },
  { id: 'dashboard', label: t('แดชบอร์ด', 'Dashboard'), icon: LayoutDashboard },
  { id: 'players', label: t('สมาชิก', 'Players'), icon: UsersRound },
  { id: 'livematch', label: t('จัดคู่', 'Pairing'), icon: Shuffle },
  { id: 'queue', label: t('รอคิว', 'Queue'), icon: ListTodo },
  { id: 'liveboard', label: t('แข่งอยู่', 'Live board'), icon: RadioTower },
  { id: 'history', label: t('ประวัติ', 'History'), icon: Archive },
  { id: 'settings', label: t('ตั้งค่า', 'Settings'), icon: SlidersHorizontal },
  ...(isLiveShare.value ? [{ id: 'liveShareHours', label: t('ชั่วโมงเล่น', 'Hours'), icon: Clock3 }] : []),
  { id: 'help', label: t('วิธีใช้', 'Guide'), icon: BookOpen }
])

const adminTabs = computed(() => tabs.value.filter((tab) => tab.id !== 'home'))
const mobileTabs = computed(() => adminTabs.value)
const currentTab = computed(() => tabs.value.find((tab) => tab.id === state.tab) || tabs.value[0])

const state = reactive({
  version: 0,
  tab: 'home',
  theme: isPublicBookingSurface ? readStoredPublicTheme() : readStoredTheme(),
  session: {
    id: 'demo-session',
    name: 'แบดวันอังคาร',
    type: 'liveMatch',
    adminPasscode: 'LM-2406',
    unlocked: false,
    createdAt: '',
    expiresAt: '',
    expired: false,
    readOnly: false,
    readOnlyReason: '',
    allowMatchGuestEntry: true
  },
  settings: {
    entryFee: 120,
    clubEntryFee: 100,
    memberEntryFees: {},
    courtFeePerHour: 150,
    shuttleFee: 85,
    shuttleBrands: [{ id: 'default', name: 'ลูกแบดทั่วไป', price: 85, active: true }],
    sessionFee: 0,
    courtCount: 4,
    courtNames: ['สนาม 1', 'สนาม 2', 'สนาม 3', 'สนาม 4'],
    levels: ['เบา', 'กลาง', 'หนัก'],
    allowCrossLevel: true,
    crossLevelRange: 1,
    randomPriority: 'level',
    showPaymentOnShare: true,
    showTotalOnShare: true,
    showWaitingOnQueueShare: false,
    showWaitTimePlayers: true,
    showWaitTimePairing: true,
    showWaitTimeQueue: true,
    idleWaitAlertEnabled: true,
    matchStartAnimationEnabled: true,
    resetPlayersAfterFinish: true,
    startMatchWithShuttle: true,
    announcementTemplate: defaultAnnouncementTemplate,
    announcementBellKey: '',
    announcementBellName: '',
    announcementBellMime: ''
  },
  players: [
    { id: 1, name: 'ต้น', games: 4, wins: 2, draws: 0, losses: 2, shuttles: 4, paid: true, active: true, level: 'กลาง', coupon: true, clubMember: true },
    { id: 2, name: 'แพรว', games: 3, wins: 2, draws: 0, losses: 1, shuttles: 3, paid: false, active: true, level: 'กลาง', coupon: true, clubMember: false },
    { id: 3, name: 'บอล', games: 2, wins: 1, draws: 0, losses: 1, shuttles: 2, paid: false, active: true, level: 'light', coupon: true },
    { id: 4, name: 'เมย์', games: 2, wins: 1, draws: 0, losses: 1, shuttles: 2, paid: true, active: true, level: 'light', coupon: true },
    { id: 5, name: 'ฟ้า', games: 5, wins: 3, draws: 0, losses: 2, shuttles: 5, paid: true, active: true, level: 'heavy', coupon: true },
    { id: 6, name: 'วิน', games: 1, wins: 0, draws: 0, losses: 1, shuttles: 1, paid: false, active: true, level: 'heavy', coupon: true },
    { id: 7, name: 'บีม', games: 0, wins: 0, draws: 0, losses: 0, shuttles: 0, paid: false, active: true, level: 'middle', coupon: true },
    { id: 8, name: 'นัท', games: 0, wins: 0, draws: 0, losses: 0, shuttles: 0, paid: false, active: true, level: 'middle', coupon: true },
    { id: 9, name: 'เจน', games: 0, wins: 0, draws: 0, losses: 0, shuttles: 0, paid: false, active: true, level: 'light', coupon: true },
    { id: 10, name: 'โอ๊ต', games: 0, wins: 0, draws: 0, losses: 0, shuttles: 0, paid: false, active: true, level: 'light', coupon: true },
    { id: 11, name: 'ก้อง', games: 1, wins: 1, draws: 0, losses: 0, shuttles: 1, paid: false, active: true, level: 'light', coupon: true },
    { id: 12, name: 'พลอย', games: 1, wins: 1, draws: 0, losses: 0, shuttles: 1, paid: true, active: true, level: 'light', coupon: true }
  ],
  memberTypes: [],
  couples: [{ id: 1, a: 1, b: 2 }],
  returnedShuttles: [],
  pending: [],
  queue: [
    { id: 1, court: '-', level: 'middle', a1: 1, a2: 2, b1: 7, b2: 8 }
  ],
  live: [
    { id: 50, court: '1', level: 'heavy', a1: 5, a2: 6, b1: 3, b2: 4, shuttles: 2, status: 'กำลังเล่น', startedAt: '19:20' }
  ],
  history: [
    { id: 49, court: '2', level: 'middle', a1: 1, a2: 2, b1: 3, b2: 4, shuttles: 2, winner: 'A', shuttleSequence: '1-2', startedAt: '18:50', endedAt: '19:08', note: 'เกมแรก' }
  ],
  historyView: {
    items: [], page: 1, pageSize: 20, total: 0, totalPages: 0, search: ''
  },
  queueAnnouncement: { sequence: 0, matchId: 0, court: '', announcedAt: '' },
  dashboardSummary: null,
  shuttleStockAvailability: [],
  liveShare: {
    courtHours: {},
    playerHours: {},
    shuttleHours: {}
  }
})

const forms = reactive({
  newSessionName: '',
  passcodeInput: '',
  createdPasscode: '',
  loginError: '',
  newPlayerName: '',
  newPlayerPhone: '',
  newPlayerMemberId: '',
  newPlayerMemberTypeId: '',
  playerSearch: '',
  playerPaymentFilter: 'all',
  playerPage: 1,
  playerPageSize: 8,
  coupleSearch: '',
  couplePage: 1,
  couplePageSize: 8,
  couponSearch: '',
  couponPage: 1,
  couponPageSize: 8,
  randomError: '',
  qrLink: '',
  qrTitle: '',
  qrDataUrl: '',
  qrStatus: '',
  supervisorPassword: '',
  supervisorError: '',
  supervisorSummary: null,
  authMode: 'login',
  authName: '',
  authEmail: '',
  authPassword: '',
  authMessage: '',
  authError: '',
  resetToken: '',
  sessionCreateName: '',
  sessionCreateType: 'liveMatch',
  sessionCreateSubmitting: false,
  sessionCreateStatus: '',
  sessionCreateRequestId: '',
  sessionCreateFingerprint: '',
  backofficeUsername: '',
  backofficePassword: '',
  backofficeError: '',
  backofficeTab: 'overview',
  backofficeOverviewTab: 'system',
  backofficeSummary: null,
  backofficeAdminsSearch: '',
  backofficeAdminsPage: 1,
  backofficeAdminsPageSize: 20,
  backofficeAdminsPagination: { page: 1, pageSize: 20, total: 0, totalPages: 0 },
  backofficeAdminOptions: [],
  backofficeSlipOKLogsUserSearch: '',
  backofficeActivityUserSearch: '',
  backofficeAdminDetail: null,
  backofficeAdminSlipOKMonth: new Date().toLocaleDateString('en-CA', { timeZone: 'Asia/Bangkok', year: 'numeric', month: '2-digit' }).slice(0, 7),
  backofficeAdminSlipOKUsage: null,
  backofficeAdminSlipOKLoading: false,
  backofficeDiscountPercent: 0,
  backofficeSubscriptionId: '',
  backofficeSubscriptionStartDate: '',
  backofficeSubscriptionEndDate: '',
  backofficeSubscriptionTotalSessions: 1,
  backofficeSubscriptionPaidAmountThb: 0,
  backofficeSubscriptionNote: '',
  backofficeSubscriptionCancelNote: '',
  backofficeBenefitStatus: '',
  backofficeCoinAdminId: '',
  backofficeCoinDelta: 0,
  backofficeCoinNote: '',
	backofficeLiveMatchCost: null,
	backofficeLiveShareCost: null,
	backofficeTournamentFreeParticipants: 20,
	backofficeTournamentCoinPerParticipant: 10,
	backofficeSettingsSaving: false,
  backofficeCoinPackages: [],
  backofficeSubscriptionPackages: [],
  backofficeCoinPaymentQrImage: '',
  backofficePromptPayId: '',
  backofficePromptPayType: 'mobile',
  backofficePromptPayReceiverName: '',
  backofficeCoinShopSaving: false,
  backofficeCoinShopStatus: '',
  backofficeTelegramBotToken: '',
  backofficeTelegramChatId: '',
  backofficeTelegramWebhookSecret: '',
  backofficeTelegramWebhookUrl: '',
  backofficeTelegramWebhookStatus: '',
  backofficeSlipOKEnabled: false,
  backofficeSlipOKBranchId: '',
  backofficeSlipOKApiKey: '',
  backofficeSlipOKApiKeyMasked: '',
  backofficeSlipOKMonthlyCap: 0,
  backofficeSlipOKQuota: { available: false, remaining: 0, used: 0, limit: 0, overQuota: 0, capReached: false, error: '' },
  backofficeSlipOKStatus: '',
  backofficeRejectOrderId: '',
  backofficeRejectNote: '',
  backofficeTelegramSendingId: '',
  backofficeSlipPreview: null,
  backofficeOrdersPage: 1,
  backofficeOrdersPageSize: 10,
  backofficeOrdersPagination: { page: 1, pageSize: 10, total: 0, totalPages: 0 },
  backofficeLedgerPage: 1,
  backofficeLedgerPageSize: 20,
  backofficeLedgerPagination: { page: 1, pageSize: 20, total: 0, totalPages: 0 },
  backofficeActivityPage: 1,
  backofficeActivityPageSize: 20,
  backofficeActivityUserId: '',
  backofficeActivitySessionId: '',
  backofficeActivitySessionOptions: [],
  backofficeActivityPagination: { page: 1, pageSize: 20, total: 0, totalPages: 0 },
  backofficeSlipOKLogs: [],
  backofficeSlipOKLogsPage: 1,
  backofficeSlipOKLogsPageSize: 20,
  backofficeSlipOKLogsUserId: '',
  backofficeSlipOKLogsSystem: '',
  backofficeSlipOKLogsStatus: '',
  backofficeSlipOKLogsSearch: '',
  backofficeSlipOKLogsPagination: { page: 1, pageSize: 20, total: 0, totalPages: 0 },
  backofficeSupportIssues: [],
  backofficeSupportIssueDetail: null,
  backofficeSupportStatus: '',
  backofficeSupportSearch: '',
  backofficeSupportPage: 1,
  backofficeSupportPageSize: 20,
  backofficeSupportNewCount: 0,
  backofficeSupportPagination: { page: 1, pageSize: 20, total: 0, totalPages: 0 },
  backofficeSupportSaving: false,
  coinModalMode: 'shop',
  coinShopTab: 'coin',
  coinSelectedPackageId: '',
  subscriptionSelectedPackageId: '',
  coinPaymentQrDataUrl: '',
  coinSlipImage: '',
  coinOrderStatus: '',
  coinOrderSubmitting: false,
  shareLink: '',
  shareStatus: '',
  finishNote: '',
  finishWinner: '',
  finishScores: emptyMatchScores(),
  finishScoreError: '',
  cancelNote: '',
  cancelShuttleReturned: false,
  newPlayerClubMember: false,
  selectedPlayerId: 1,
  coupleAId: '',
  coupleBId: '',
  matchCourts: {},
  matchShuttleBrands: {},
  addShuttleBrandId: '',
  playerNameEdits: {},
  newShuttleBrandName: '',
  newShuttleBrandPrice: 0,
  adminDefaultNewShuttleBrandName: '',
  adminDefaultNewShuttleBrandPrice: 0,
  adminDefaultNewCourtName: '',
  adminDefaultNewLevelName: '',
  adminDefaultSettingsStatus: '',
  dashboardAnnouncementPlayingIndex: -1,
  dashboardAnnouncementStatus: '',
  newCourtName: '',
  newLevelName: ''
})
const ui = reactive({
  showCouponModal: false,
  showCoupleModal: false,
  showManualTeamModal: false,
  showFinishModal: false,
  finishMatch: null,
  showCancelModal: false,
  cancelMatch: null,
  showShuttleModal: false,
  shuttleMatch: null,
  showReturnShuttleModal: false,
  returnShuttleMatch: null,
  showQrModal: false,
  showCreateSessionModal: false,
  showAdminDefaultSettingsModal: false,
  showDashboardAnnouncementsModal: false,
  showCoinModal: false,
  showBackofficeAdminModal: false,
  showBackofficeSlipModal: false,
  showBackofficeSupportModal: false,
  toast: null,
  loadingTab: ''
})
const share = reactive({
  isPublic: false,
  view: '',
  loading: false,
  error: '',
  showPayment: false,
  showTotal: true
})
const dashboardAnnouncementModal = ref(null)
const coinModalBody = ref(null)
watch(() => [forms.coinModalMode, forms.coinShopTab], () => {
  nextTick(() => { if (coinModalBody.value) coinModalBody.value.scrollTop = 0 })
})
let dashboardAnnouncementTrigger = null
const auth = reactive({
  loading: false,
  ready: true,
  user: null,
  sessions: [],
  compact: false,
  sessionPagination: null,
  dashboardTotals: null,
  sessionTotal: 0,
  dashboardPeriod: '',
  coinLedger: [],
  coinLedgerPagination: null,
  coinLedgerLoading: false,
  liveMatchSessionCost: null,
  liveShareSessionCost: null,
  benefits: { discountPercent: 0, pricing: {}, subscription: null },
  coinPackages: [],
  subscriptionPackages: [],
  coinPaymentQrImage: '',
  defaultSettings: defaultSessionSettingsTemplate(),
  memberTypes: [],
  matchPolicy: { allowMatchGuestEntry: true },
  promptPayId: '',
  promptPayType: 'mobile',
  promptPayReceiverName: '',
  promptPayPayloads: {},
  subscriptionPromptPayPayloads: {},
  promptPayAvailable: false,
  subscriptionEligibility: { canPurchase: true, reason: '', renewal: false, estimatedStartDate: '' },
  coinOrders: [],
  features: { memberEnabled: false, bookingEnabled: false, posEnabled: false, tournamentEnabled: false },
  memberCount: 0,
  bookingCount: 0,
  posSaleCount: 0,
  branding: { systemName: '', logoData: '' }
})
const adminFeatureAuthChecking = ref(Boolean(adminFeaturePage))
const adminReturnAuthChecking = ref(!adminFeaturePage && sessionStorage.getItem(adminReturnLoadingKey) === '1')
let adminFeatureAuthFallbackTimer = null

function finishAdminFeatureAuthCheck() {
  adminFeatureAuthChecking.value = false
  adminReturnAuthChecking.value = false
  if (!adminFeaturePage) sessionStorage.removeItem(adminReturnLoadingKey)
  if (adminFeatureAuthFallbackTimer) {
    window.clearTimeout(adminFeatureAuthFallbackTimer)
    adminFeatureAuthFallbackTimer = null
  }
}

function handleAdminReturnPageShow() {
  if (adminFeaturePage || sessionStorage.getItem(adminReturnLoadingKey) !== '1') return
  adminReturnAuthChecking.value = true
  if (adminFeatureAuthFallbackTimer) window.clearTimeout(adminFeatureAuthFallbackTimer)
  adminFeatureAuthFallbackTimer = window.setTimeout(finishAdminFeatureAuthCheck, 8000)
  void restoreAdminAccount(true)
}

watch(
  () => auth.branding?.systemName,
  (systemName) => {
    document.title = String(systemName || '').trim() || 'LiveMatch'
  },
  { immediate: true },
)
const backoffice = reactive({
  isPage: window.location.pathname === '/backoffice' || window.location.pathname === '/supervisor',
  unlocked: false,
  loading: false,
  loaded: {}
})
const verifyEmail = reactive({
  isPage: window.location.pathname === '/verify-email',
  status: 'loading',
  message: 'กรุณารอสักครู่ ระบบกำลังตรวจสอบลิงก์ยืนยันอีเมลของคุณ'
})
const selectedLiveId = ref(null)
const bookingBlock = reactive({ blockedUntil: '', targets: [], deadlineMs: 0, surfaceToken: '', now: Date.now() })
let toastTimer = null
let idleWaitAlertTimer = null
const idleReminderQueue = []
let sharedRefreshTimer = null
let sharedRefreshInterval = 0
let sharedAnnouncementRefreshTimer = null
let sharedAnnouncementController = null
let bookingBlockTimer = null
let billingSyncTimer = null
let billingSyncInFlight = null
let billingSyncBlockedUntil = 0
let versionConflictRefresh = null
const terminalSessionCodes = new Set([
  'session_idle_expired',
  'session_absolute_expired',
  'session_revoked',
  'session_reuse_detected',
  'booking_slip_rejected_logout'
])

function sessionEndedMessage(code) {
  const messages = language.value === 'en'
    ? {
        session_idle_expired: 'Your session expired due to inactivity. Please sign in again.',
        session_absolute_expired: 'Your session reached its maximum lifetime. Please sign in again.',
        session_revoked: 'This session has been revoked. Please sign in again.',
        session_reuse_detected: 'Suspicious session reuse was detected. Please sign in again.',
        booking_slip_rejected_logout: 'The payment slip was rejected. Please sign in again.'
      }
    : {
        session_idle_expired: 'หมดเวลาใช้งานเนื่องจากไม่มีการใช้งาน กรุณาเข้าสู่ระบบใหม่',
        session_absolute_expired: 'Session ครบอายุสูงสุดแล้ว กรุณาเข้าสู่ระบบใหม่',
        session_revoked: 'Session นี้ถูกยกเลิกแล้ว กรุณาเข้าสู่ระบบใหม่',
        session_reuse_detected: 'ตรวจพบการใช้ Session ที่ผิดปกติ ระบบออกจากระบบเพื่อความปลอดภัย',
        booking_slip_rejected_logout: 'สลิปถูกปฏิเสธและออกจากระบบแล้ว กรุณาเข้าสู่ระบบใหม่'
      }
  return messages[code] || (language.value === 'en' ? 'Please sign in again.' : 'กรุณาเข้าสู่ระบบใหม่')
}

function handleSessionEnded(event) {
  cancelQueueAudio()
  const code = event?.detail?.code || 'session_revoked'
  sessionOpenRequest++
  auth.user = null
  auth.sessions = []
  auth.coinLedger = []
  backoffice.unlocked = false
  state.session.unlocked = false
  state.tab = 'home'
  clearAdminNavigation()
  sessionStorage.removeItem(adminReturnLoadingKey)
  showToast(sessionEndedMessage(code), event?.detail?.quickTeam ? 'quick-team-error' : 'error')
}

function showToast(message, type = 'error') {
  if (!message) return
  ui.toast = { message, type }
  if (toastTimer) window.clearTimeout(toastTimer)
  toastTimer = window.setTimeout(() => {
    ui.toast = null
    toastTimer = null
    showNextIdleReminder()
  }, 4200)
}

function showNextIdleReminder() {
  if (ui.toast || !idleReminderQueue.length) return
  const reminder = idleReminderQueue.shift()
  showToast(reminder, 'idle-warning')
}

function enqueueIdleReminder(message) {
  if (!message || idleReminderQueue.includes(message) || ui.toast?.message === message) return
  idleReminderQueue.push(message)
  showNextIdleReminder()
}

function closeToast() {
  ui.toast = null
  if (toastTimer) {
    window.clearTimeout(toastTimer)
    toastTimer = null
  }
  window.setTimeout(showNextIdleReminder, 0)
}

const matchMutationRequests = new Map()
function api(path, options = {}) {
  const method = String(options.method || 'GET').toUpperCase()
  if (!['POST', 'PUT', 'PATCH', 'DELETE'].includes(method) || !path.startsWith('/api/sessions/') || (options.body && typeof options.body !== 'string')) return requestAPI(path, options)
  const key = `${method}:${path}:${options.body || ''}`
  if (matchMutationRequests.has(key)) return matchMutationRequests.get(key)
  const pending = requestAPI(path, options).finally(() => matchMutationRequests.delete(key))
  matchMutationRequests.set(key, pending)
  return pending
}

async function requestAPI(path, options = {}) {
  const { __staleRetried = false, __quietConflict = false, ...fetchOptions } = options
  const isFormData = options.body instanceof FormData
  const csrfToken = document.cookie.split('; ').find((item) => item.startsWith('livematch_csrf='))?.split('=').slice(1).join('=') || ''
  const method = String(options.method || 'GET').toUpperCase()
  const isSessionMutation = method !== 'GET' && method !== 'HEAD' && method !== 'OPTIONS' && path.startsWith('/api/sessions/')
  const response = await fetch(`${apiUrl}${path}`, {
    ...fetchOptions,
    cache: fetchOptions.cache || 'no-store',
    credentials: 'include',
    headers: {
      ...(!isFormData ? { 'Content-Type': 'application/json' } : {}),
      'Accept': 'application/json',
      'X-LiveMatch-View': 'compact',
      ...(csrfToken ? { 'X-CSRF-Token': decodeURIComponent(csrfToken) } : {}),
      ...(isSessionMutation && Number.isFinite(Number(state.version)) ? { 'X-Session-Version': String(Number(state.version)) } : {}),
      ...(options.headers || {})
    }
  })
  if (!response.ok) {
    const error = await response.json().catch(() => ({ error: 'request failed' }))
    const requestError = new Error(response.status === 429
      ? (language.value === 'en' ? 'Too many requests. Please wait and try again.' : 'มีการเรียกใช้งานถี่เกินไป กรุณารอสักครู่แล้วลองใหม่')
      : (error.error || 'request failed'))
    requestError.status = response.status
    requestError.retryAfter = Number(response.headers?.get?.('Retry-After') || 0)
    requestError.code = error.code || error.error || ''
    requestError.payload = error
    if (requestError.code === 'session_token_stale' && (method === 'GET' || method === 'HEAD') && !__staleRetried) {
      return api(path, { ...options, __staleRetried: true })
    }
    if (requestError.code === 'booking_blacklisted') {
      window.dispatchEvent(new CustomEvent('livematch:booking-blocked', { detail: error }))
    }
    if (terminalSessionCodes.has(requestError.code)) {
      window.dispatchEvent(new CustomEvent('livematch:session-ended', { detail: { code: requestError.code, quickTeam: __quietConflict } }))
    }
    if (requestError.code === 'SESSION_VERSION_CONFLICT') {
      if (!__quietConflict) showToast('ข้อมูล Session ถูกแก้ไขจากแท็บอื่น ระบบกำลังโหลดข้อมูลล่าสุด')
      if (!versionConflictRefresh) {
        versionConflictRefresh = Promise.resolve().then(async () => {
          operationalContextSessionId = ''
          await ensureOperationalContext()
          if (state.tab !== 'dashboard') await reloadAdminTab(state.tab)
        }).catch(() => {}).finally(() => { versionConflictRefresh = null })
      }
    }
    throw requestError
  }
  return response.json()
}

async function mutateAdminAccount(record) {
  const path = record.id ? `/api/backoffice/admins/${encodeURIComponent(record.id)}` : '/api/backoffice/admins'
  return api(path,{method:record.deleting ? 'DELETE' : record.id ? 'PATCH' : 'POST',headers:backofficeAuthHeaders(),body:JSON.stringify(record)})
}

function backofficeAuthHeaders() {
  if (!forms.backofficeUsername || !forms.backofficePassword) return {}
  return {
    Authorization: `Basic ${btoa(`${forms.backofficeUsername}:${forms.backofficePassword}`)}`
  }
}

function applyServerState(nextState) {
  const currentTab = state.tab
  const currentTheme = readStoredTheme()
  const { historyPatch, historyDeletedIDs, playerPatch, playerDeletedIDs, ...fields } = nextState
  if (fields.session?.id === state.session.id && Number(fields.version ?? state.version) < Number(state.version)) return
  if (fields.session?.id && fields.session.id !== state.session.id) {
    state.playerCosts = null
    state.historyPlayers = null
    state.historyCourts = null
    state.historyLevels = null
  }
  Object.assign(state, fields)
  if (Array.isArray(playerPatch) || Array.isArray(playerDeletedIDs)) {
    const players = new Map(state.players.map(player => [player.id, player]))
    for (const id of playerDeletedIDs || []) players.delete(id)
    for (const player of playerPatch || []) players.set(player.id, player)
    state.players = [...players.values()].sort((a, b) => a.id - b.id)
  }
  if (Array.isArray(historyDeletedIDs)) {
    const removed = new Set(historyDeletedIDs)
    state.history = state.history.filter((item) => !removed.has(item.id))
  }
  if (Array.isArray(historyPatch)) {
    const changed = new Map(historyPatch.map((item) => [item.id, item]))
    const existing = new Set(state.history.map((item) => item.id))
    state.history = [...historyPatch.filter((item) => !existing.has(item.id)), ...state.history.map((item) => changed.get(item.id) || item)]
  }
  normalizeClientSettings()
  state.tab = currentTab
  state.theme = persistTheme(currentTheme)
  if (state.players.length && !state.players.some((player) => player.id === forms.selectedPlayerId)) {
    forms.selectedPlayerId = state.players[0].id
  }
  Promise.resolve().then(checkIdleWaitAlerts)
}

function mergeSessionPatch(patch = {}) {
  if (patch.version !== undefined && Number(patch.version) < Number(state.version)) return
  if (patch.version !== undefined) state.version = Number(patch.version || 0)
  if (Array.isArray(patch.players)) state.players = patch.players
  if (Array.isArray(patch.couples)) state.couples = patch.couples
  if (Array.isArray(patch.returnedShuttles)) state.returnedShuttles = patch.returnedShuttles
  if (Array.isArray(patch.pending)) state.pending = patch.pending
  if (Array.isArray(patch.queue)) state.queue = patch.queue
  if (Array.isArray(patch.live)) state.live = patch.live
  if (Array.isArray(patch.history)) state.history = patch.history
  if (patch.queueAnnouncement) state.queueAnnouncement = patch.queueAnnouncement
  if (patch.liveShare) state.liveShare = patch.liveShare
  if (patch.settings) state.settings = patch.settings
  if (Array.isArray(patch.memberTypes)) state.memberTypes = patch.memberTypes
  if (Array.isArray(patch.shuttleStockAvailability)) state.shuttleStockAvailability = patch.shuttleStockAvailability
  if (patch.summary) state.dashboardSummary = patch.summary
  normalizeClientSettings()
  if (state.players.length && !state.players.some((player) => player.id === forms.selectedPlayerId)) {
    forms.selectedPlayerId = state.players[0].id
  }
  Promise.resolve().then(checkIdleWaitAlerts)
}

function normalizeClientSettings() {
  if (!state.session.type) {
    state.session.type = 'liveMatch'
  }
  if (state.settings.sessionFee === undefined) {
    state.settings.sessionFee = 0
  }
  if (state.settings.clubEntryFee === undefined || state.settings.clubEntryFee === null) {
    state.settings.clubEntryFee = state.settings.entryFee || 0
  }
  if (!Array.isArray(state.settings.shuttleBrands) || !state.settings.shuttleBrands.length) {
    state.settings.shuttleBrands = [{ id: 'default', name: 'ลูกแบดทั่วไป', price: Number(state.settings.shuttleFee || 0), priceSatang: Number(state.settings.shuttleFee || 0) * 100, active: true }]
  }
  state.settings.shuttleBrands = state.settings.shuttleBrands.map((brand) => ({ ...brand, priceSatang: brand.priceSatang == null ? Math.round(Number(brand.price || 0) * 100) : Math.max(0, Number(brand.priceSatang || 0)) }))
  if (!activeShuttleBrands().length) {
    state.settings.shuttleBrands[0].active = true
  }
  state.settings.shuttleFee = Number(state.settings.shuttleBrands[0]?.price || state.settings.shuttleFee || 0)
  for (const player of state.players || []) {
    if (player.clubMember === undefined) player.clubMember = false
    if (player.libero === undefined) player.libero = false
  }
  if (!state.settings.memberEntryFees || typeof state.settings.memberEntryFees !== 'object') state.settings.memberEntryFees = {}
  for (const memberType of state.memberTypes || []) {
    if (state.settings.memberEntryFees[memberType.id] === undefined) state.settings.memberEntryFees[memberType.id] = 0
  }
  const livePlayerIds = new Set((state.live || []).flatMap((match) => matchPlayers(match)))
  for (const player of state.players || []) {
    if (player.waitStartedAt === undefined) {
      player.waitStartedAt = livePlayerIds.has(player.id) ? '' : new Date().toISOString()
    }
  }
  for (const match of [...(state.live || []), ...(state.history || []), ...(state.queue || []), ...(state.pending || [])]) {
    normalizeMatchShuttleItems(match)
  }
  if (state.settings.courtFeePerHour === undefined || state.settings.courtFeePerHour === null) {
    state.settings.courtFeePerHour = 150
  }
  if (state.settings.startMatchWithShuttle === undefined) {
    state.settings.startMatchWithShuttle = true
  }
  if (state.settings.showTotalOnShare === undefined) {
    state.settings.showTotalOnShare = true
  }
  if (state.settings.showWaitingOnQueueShare === undefined) {
    state.settings.showWaitingOnQueueShare = false
  }
  if (state.settings.showWaitTimePlayers === undefined) state.settings.showWaitTimePlayers = true
  if (state.settings.showWaitTimePairing === undefined) state.settings.showWaitTimePairing = true
  if (state.settings.showWaitTimeQueue === undefined) state.settings.showWaitTimeQueue = true
  if (state.settings.matchStartAnimationEnabled === undefined) state.settings.matchStartAnimationEnabled = true
  if (state.settings.idleWaitAlertEnabled === undefined) state.settings.idleWaitAlertEnabled = true
  if (!String(state.settings.announcementTemplate || '').trim()) {
    state.settings.announcementTemplate = defaultAnnouncementTemplate
  }
  if (!state.liveShare) {
    state.liveShare = { courtHours: {}, playerHours: {}, shuttleHours: {} }
  }
  if (!state.liveShare.courtHours) state.liveShare.courtHours = {}
  if (!state.liveShare.playerHours) state.liveShare.playerHours = {}
  if (!state.liveShare.shuttleHours) state.liveShare.shuttleHours = {}
  state.returnedShuttles = (state.returnedShuttles || []).map((item) => (
    typeof item === 'number' ? { brandId: 'default', number: item } : { brandId: item.brandId || 'default', number: Number(item.number || 0) }
  )).filter((item) => item.number > 0)
  if (state.session.type === 'liveShare') {
    state.settings.startMatchWithShuttle = false
  }
}

let operationalContextSessionId = ''
let operationalContextLoad = null
async function ensureOperationalContext() {
  if (auth.compact) {
    const sessionId = state.session.id
    const query = operationalContextSessionId === sessionId ? `?version=${state.version}` : ''
    const key = `${sessionId}${query}`
    if (operationalContextLoad?.key === key) return operationalContextLoad.promise
    const promise = (async () => {
      const payload = await api(`/api/sessions/${sessionId}/operational${query}`)
      if (state.session.id !== sessionId || !state.session.unlocked || Number(payload.version) < Number(state.version)) return
      if (!payload.unchanged) {
        state.history = []
        applyServerState(payload)
      } else {
        if (payload.session) state.session = payload.session
        mergeSessionPatch(payload)
      }
      operationalContextSessionId = sessionId
    })().finally(() => { if (operationalContextLoad?.key === key) operationalContextLoad = null })
    operationalContextLoad = { key, promise }
    return promise
  }
  if (operationalContextSessionId === state.session.id) return
  mergeSessionPatch(await api(`/api/sessions/${state.session.id}/dashboard`))
  operationalContextSessionId = state.session.id
}

async function reloadAdminTab(tabId) {
  if (!state.session.id || !state.session.unlocked) return
  if (auth.compact) {
    if (tabId === 'dashboard') {
      await ensureOperationalContext()
      const sessionId = state.session.id
      let payload = await api(`/api/sessions/${sessionId}/dashboard?view=summary`)
      if (state.session.id !== sessionId || state.tab !== tabId) return
      if (Number(payload.version) > Number(state.version)) {
        await ensureOperationalContext()
        payload = await api(`/api/sessions/${sessionId}/dashboard?view=summary`)
      }
      if (state.session.id === sessionId && Number(payload.version) === Number(state.version)) mergeSessionPatch(payload)
    } else if (tabId === 'history') {
      await ensureOperationalContext()
      await loadMatchHistory(state.historyView.page || 1, state.historyView.search || '')
    } else if (tabId !== 'home') {
      const sessionId = state.session.id
      if (operationalContextSessionId !== sessionId) {
        await ensureOperationalContext()
        return
      }
      const endpoint = {
        players: 'players?view=operational', livematch: 'queue', queue: 'queue', liveboard: 'live', settings: 'settings', liveShareHours: 'live-share-hours'
      }[tabId]
      if (!endpoint) return
      const payload = await api(`/api/sessions/${sessionId}/${endpoint}`)
      if (state.session.id !== sessionId || state.tab !== tabId) return
      if (Number(payload.version) > Number(state.version)) { await ensureOperationalContext(); return }
      if (payload.playerCosts) state.playerCosts = payload.playerCosts
      if (payload.historyPlayers) state.historyPlayers = payload.historyPlayers
      mergeSessionPatch(payload)
    }
    return
  }
  switch (tabId) {
  case 'dashboard': {
    const payload = await api(`/api/sessions/${state.session.id}/dashboard`)
    mergeSessionPatch(payload)
    operationalContextSessionId = state.session.id
    break
  }
  case 'players': {
    await ensureOperationalContext()
    const payload = await api(`/api/sessions/${state.session.id}/players?page=1&pageSize=100`)
    mergeSessionPatch({ players: payload.items || [] })
    break
  }
  case 'livematch': {
    await ensureOperationalContext()
    const [couponsPayload, couplesPayload, queuePayload] = await Promise.all([
      api(`/api/sessions/${state.session.id}/coupons?page=1&pageSize=100&includeNotReady=1`),
      api(`/api/sessions/${state.session.id}/couples?page=1&pageSize=100`),
      api(`/api/sessions/${state.session.id}/queue`)
    ])
    void couponsPayload
    mergeSessionPatch({ couples: couplesPayload.items || [], ...queuePayload })
    break
  }
  case 'queue':
    await ensureOperationalContext()
    mergeSessionPatch(await api(`/api/sessions/${state.session.id}/queue`))
    break
  case 'liveboard':
    await ensureOperationalContext()
    mergeSessionPatch(await api(`/api/sessions/${state.session.id}/live`))
    break
  case 'history':
    await loadMatchHistory(state.historyView.page || 1, state.historyView.search || '')
    break
  case 'settings':
    await ensureOperationalContext()
    mergeSessionPatch(await api(`/api/sessions/${state.session.id}/settings`))
    break
  case 'liveShareHours':
    await ensureOperationalContext()
    mergeSessionPatch(await api(`/api/sessions/${state.session.id}/live-share-hours`))
    break
  default:
    break
  }
}

async function selectAdminTab(tabId) {
  if (state.tab === tabId && ui.loadingTab) return
  const previousTab = state.tab
  state.tab = tabId
  if (state.session.unlocked && state.session.id && restorableAdminTabs.has(tabId)) {
    persistAdminNavigation(state.session.id, tabId)
  }
  if (!state.session.unlocked || tabId === 'home') return
  ui.loadingTab = tabId
  try {
    await reloadAdminTab(tabId)
  } catch (error) {
    state.tab = tabId || previousTab
    showToast(error.message || 'โหลดข้อมูลล่าสุดไม่สำเร็จ')
  } finally {
    ui.loadingTab = ''
  }
}

let matchHistoryRequest = 0
async function loadMatchHistory(page = 1, search = state.historyView.search || '') {
  if (!state.session.id || !state.session.unlocked) return
  const request = ++matchHistoryRequest
  const sessionId = state.session.id
  const normalizedSearch = String(search || '').trim()
  const params = new URLSearchParams({
    page: String(Math.max(1, Number(page || 1))),
    pageSize: String(Math.max(1, Math.min(100, Number(state.historyView.pageSize || 20))))
  })
  if (normalizedSearch) params.set('search', normalizedSearch)
  const payload = await api(`/api/sessions/${sessionId}/history?${params}`)
  if (request !== matchHistoryRequest || sessionId !== state.session.id) return
  if (Array.isArray(payload.players)) {
    const players = new Map(state.players.map(player => [player.id, player]))
    for (const player of payload.players) players.set(player.id, { ...players.get(player.id), ...player })
    mergeSessionPatch({ players: [...players.values()] })
  }
  const pagination = payload.pagination || {}
  state.historyView = {
    items: payload.history || [],
    page: Number(pagination.page || payload.page || 1),
    pageSize: Number(pagination.pageSize || payload.pageSize || state.historyView.pageSize || 20),
    total: Number(pagination.total ?? payload.total ?? 0),
    totalPages: Number(pagination.totalPages || 0),
    search: normalizedSearch
  }
  for (const match of state.historyView.items) normalizeMatchShuttleItems(match)
}

async function loadBackofficeBootstrap(options = {}) {
  try {
    return await api('/api/backoffice/bootstrap', options)
  } catch (error) {
    // A cached/new frontend can briefly run against the previous backend during
    // a rolling deployment. Only a missing endpoint is safe to fall back from;
    // authentication and server errors must remain visible to the operator.
    if (error?.status !== 404) throw error
    return api('/api/backoffice/summary', options)
  }
}

async function refreshMatchBilling() {
  if (!auth.user || !state.session.unlocked || !state.session.id || state.session.id === 'demo-session' || document.visibilityState !== 'visible') return
  if (billingSyncInFlight || matchMutationRequests.size || Date.now() < billingSyncBlockedUntil) return
  const sessionId = state.session.id
  billingSyncInFlight = sessionId
  try {
    const payload = await api(`/api/sessions/${sessionId}/billing-sync`)
    if (state.session.id !== sessionId || !state.session.unlocked || !auth.user) return
    if (auth.compact && Number(payload.version) > Number(state.version)) {
      if (matchMutationRequests.size) return
      if (state.tab === 'dashboard') await reloadAdminTab('dashboard')
      else await ensureOperationalContext()
      if (state.session.id !== sessionId || Number(payload.version) !== Number(state.version)) return
    }
    if (auth.compact && Number(payload.version) < Number(state.version)) return
    for (const item of payload.players || []) {
      const player = playerById(item.playerId)
      if (!player) continue
      player.paid = Boolean(item.paid)
      player.billingAccountId = item.billingAccountId || player.billingAccountId
      player.matchTotalSatang = Number(item.matchTotalSatang || 0)
      player.posTotalSatang = Number(item.posTotalSatang || 0)
      player.billingTotalSatang = Number(item.totalSatang || 0)
    }
    window.dispatchEvent(new CustomEvent('livematch:billing-sync', { detail: payload }))
  } catch (error) {
    if (error?.status === 429) billingSyncBlockedUntil = Date.now() + Math.max(10, Number(error.retryAfter || 60)) * 1000
  } finally {
    billingSyncInFlight = null
  }
}

function idleAlertStorageKey(player) {
  return `livematch:idle-wait:${state.session.id}:${player.id}`
}

function checkIdleWaitAlerts() {
  const enabled = state.session.unlocked
    && state.session.type === 'liveMatch'
    && state.tab !== 'home'
    && !adminFeaturePage
    && !backoffice.isPage
    && !share.isPublic
    && !isSessionReadOnly.value
    && state.settings.idleWaitAlertEnabled !== false
    && document.visibilityState === 'visible'
  if (!enabled) {
    idleReminderQueue.splice(0)
    return
  }
  for (const { player, threshold, signature } of collectIdleWaitAlerts(state)) {
    const storageKey = idleAlertStorageKey(player)
    try {
      if (window.localStorage.getItem(storageKey) === signature) continue
      window.localStorage.setItem(storageKey, signature)
    } catch {
      if (player.__idleWaitAlertSignature === signature) continue
      player.__idleWaitAlertSignature = signature
    }
    enqueueIdleReminder(`${player.name}${t(' ยังไม่ได้เล่นมา ', ' has waited ')}${threshold}${t(' นาทีแล้ว', ' minutes')}`)
  }
}

function refreshMatchBillingOnFocus() {
  if (document.visibilityState === 'visible') {
    void refreshMatchBilling()
    checkIdleWaitAlerts()
  }
}

onMounted(() => {
  window.addEventListener('keydown', handleDashboardAnnouncementKeydown)
	window.addEventListener('livematch:session-ended', handleSessionEnded)
	window.addEventListener('livematch:booking-blocked', handleBookingBlocked)
	window.addEventListener('focus', refreshMatchBillingOnFocus)
	document.addEventListener('visibilitychange', refreshMatchBillingOnFocus)
	billingSyncTimer = window.setInterval(refreshMatchBillingOnFocus, 10_000)
	idleWaitAlertTimer = window.setInterval(checkIdleWaitAlerts, 60_000)
	bookingBlockTimer = window.setInterval(() => {
		bookingBlock.now = Date.now()
		if (isBookingBlockSurface() && bookingBlock.deadlineMs && bookingBlock.deadlineMs <= bookingBlock.now) {
			bookingBlock.blockedUntil = ''
			bookingBlock.targets = []
			bookingBlock.deadlineMs = 0
			window.location.reload()
		}
	}, 1000)
  state.theme = persistTheme(readStoredTheme())
  document.documentElement.lang = language.value
  if (adminFeaturePage || isPublicBookingSurface || backoffice.isPage) installDomTranslator(() => document.body)
  if (adminFeaturePage) {
    adminFeatureAuthFallbackTimer = window.setTimeout(finishAdminFeatureAuthCheck, 8000)
  } else if (adminReturnAuthChecking.value) {
    adminFeatureAuthFallbackTimer = window.setTimeout(finishAdminFeatureAuthCheck, 8000)
  }
  window.addEventListener('pageshow', handleAdminReturnPageShow)
  const params = new URLSearchParams(window.location.search)
  if (params.get('mode')) {
    forms.authMode = params.get('mode')
  }
  if (verifyEmail.isPage) {
    confirmVerifyEmail(params.get('token'))
    return
  }
  if (backoffice.isPage) {
    restoreBackoffice()
    return
  }
  const resetToken = params.get('token')
  if (window.location.pathname === '/reset-password' && resetToken) {
    forms.authMode = 'reset'
    forms.resetToken = resetToken
  }
  loadSharedView()
  restoreAdminAccount(true)
})

async function confirmVerifyEmail(token) {
  if (!token) {
    verifyEmail.status = 'error'
    verifyEmail.message = 'ไม่พบ token สำหรับยืนยันอีเมล กรุณาเปิดลิงก์จากอีเมลอีกครั้ง'
    return
  }
  verifyEmail.status = 'loading'
  verifyEmail.message = 'กรุณารอสักครู่ ระบบกำลังตรวจสอบลิงก์ยืนยันอีเมลของคุณ'
  try {
    await api(`/api/auth/verify-email?token=${encodeURIComponent(token)}`)
    verifyEmail.status = 'success'
    verifyEmail.message = 'บัญชี admin ของคุณพร้อมใช้งานแล้ว สามารถเข้าสู่ระบบและสร้าง session ได้เลย'
  } catch (error) {
    verifyEmail.status = 'error'
    verifyEmail.message = error.message || 'ลิงก์ยืนยันอีเมลหมดอายุหรือถูกใช้งานไปแล้ว'
  }
}

onUnmounted(() => {
  window.removeEventListener('pageshow', handleAdminReturnPageShow)
  window.removeEventListener('keydown', handleDashboardAnnouncementKeydown)
	window.removeEventListener('livematch:session-ended', handleSessionEnded)
	window.removeEventListener('livematch:booking-blocked', handleBookingBlocked)
	window.removeEventListener('focus', refreshMatchBillingOnFocus)
	document.removeEventListener('visibilitychange', refreshMatchBillingOnFocus)
	if (billingSyncTimer) window.clearInterval(billingSyncTimer)
	if (idleWaitAlertTimer) window.clearInterval(idleWaitAlertTimer)
	if (bookingBlockTimer) window.clearInterval(bookingBlockTimer)
  if (adminFeatureAuthFallbackTimer) window.clearTimeout(adminFeatureAuthFallbackTimer)
  stopSharedRefresh()
  cancelQueueAudio()
  announcementAudioCache.dispose()
  dashboardAnnouncementAudioCache.dispose()
})

function handleBookingBlocked(event) {
	const detail = event.detail || {}
	const surfaceToken = bookingBlockSurfaceToken()
	if (!surfaceToken) return
	bookingBlock.blockedUntil = detail.blockedUntil || ''
	bookingBlock.targets = Array.isArray(detail.targets) ? detail.targets : []
	bookingBlock.surfaceToken = surfaceToken
	bookingBlock.now = Date.now()
	bookingBlock.deadlineMs = bookingBlock.now + Math.max(0, Number(detail.remainingSeconds) || 0) * 1000
	if (!bookingBlock.deadlineMs || bookingBlock.deadlineMs <= bookingBlock.now) {
		const parsedUntil = Date.parse(bookingBlock.blockedUntil)
		bookingBlock.deadlineMs = Number.isFinite(parsedUntil) ? parsedUntil : 0
	}
}

async function leaveBlockedBookingAccount() {
	try { await api('/api/public-auth/logout', { method: 'POST' }) } catch { /* A fresh load still checks the server. */ }
	bookingBlock.blockedUntil = ''
	bookingBlock.targets = []
	bookingBlock.deadlineMs = 0
	bookingBlock.surfaceToken = ''
	window.location.reload()
}

const bookingBlockRemaining = computed(() => Math.max(0, Math.ceil((bookingBlock.deadlineMs - bookingBlock.now) / 1000)))
const bookingBlockCountdown = computed(() => {
	const seconds = bookingBlockRemaining.value
	const hours = Math.floor(seconds / 3600)
	const minutes = Math.floor((seconds % 3600) / 60)
	const rest = seconds % 60
	return `${hours ? `${hours}:` : ''}${String(minutes).padStart(2, '0')}:${String(rest).padStart(2, '0')}`
})

function handleDashboardAnnouncementKeydown(event) {
  if (!ui.showDashboardAnnouncementsModal) return
  if (event.key === 'Escape') {
    closeDashboardAnnouncements()
    return
  }
  if (event.key !== 'Tab' || !dashboardAnnouncementModal.value) return
  const focusable = [...dashboardAnnouncementModal.value.querySelectorAll('button:not([disabled])')]
  if (!focusable.length) return
  const first = focusable[0]
  const last = focusable.at(-1)
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault()
    last.focus()
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault()
    first.focus()
  }
}

async function saveSettings() {
  if (!ensureSessionActive()) return
  applyServerState(await api(`/api/sessions/${state.session.id}/settings`, {
    method: 'PUT',
    body: JSON.stringify({ ...state.settings, sessionName: state.session.name })
  }))
}

async function loginAdmin() {
  if (auth.loading) return
  forms.authError = ''
  forms.authMessage = ''
  auth.loading = true
  try {
    applyAdminPayload(await api('/api/auth/login', {
      method: 'POST',
      body: JSON.stringify({ email: forms.authEmail, password: forms.authPassword })
    }))
    forms.authPassword = ''
  } catch (error) {
    const loginMessages = language.value === 'en'
      ? {
          'invalid_login': 'The email or password is incorrect. Please try again.',
          'invalid login': 'The email or password is incorrect. Please try again.',
          'email not verified': 'Please verify your email before signing in.',
          'too many requests': 'Too many sign-in attempts. Please wait a moment and try again.'
        }
      : {
          'invalid_login': 'อีเมลหรือรหัสผ่านไม่ถูกต้อง กรุณาตรวจสอบแล้วลองใหม่',
          'invalid login': 'อีเมลหรือรหัสผ่านไม่ถูกต้อง กรุณาตรวจสอบแล้วลองใหม่',
          'email not verified': 'กรุณายืนยันอีเมลก่อนเข้าสู่ระบบ',
          'too many requests': 'ลองเข้าสู่ระบบหลายครั้งเกินไป กรุณารอสักครู่แล้วลองใหม่'
        }
    forms.authError = loginMessages[error.code] || loginMessages[error.message] || (language.value === 'en' ? 'Unable to sign in right now. Please try again.' : 'เข้าสู่ระบบไม่สำเร็จ กรุณาลองใหม่อีกครั้ง')
  } finally {
    auth.loading = false
  }
}

async function registerAdmin() {
  forms.authError = ''
  forms.authMessage = ''
  auth.loading = true
  try {
    await api('/api/auth/register', {
      method: 'POST',
      body: JSON.stringify({ name: forms.authName, email: forms.authEmail, password: forms.authPassword })
    })
    forms.authMessage = 'ส่งอีเมลยืนยันแล้ว กรุณาตรวจสอบกล่องอีเมล'
    forms.authPassword = ''
    forms.authMode = 'login'
  } catch (error) {
    forms.authError = error.message || 'สมัครสมาชิกไม่สำเร็จ'
  } finally {
    auth.loading = false
  }
}

async function forgotPassword() {
  forms.authError = ''
  forms.authMessage = ''
  auth.loading = true
  try {
    await api('/api/auth/forgot-password', {
      method: 'POST',
      body: JSON.stringify({ email: forms.authEmail })
    })
    forms.authMessage = 'ส่งอีเมลรีเซ็ตรหัสผ่านแล้ว'
  } catch (error) {
    forms.authError = error.message || 'ส่งอีเมลรีเซ็ตไม่สำเร็จ'
  } finally {
    auth.loading = false
  }
}

async function resetPassword() {
  forms.authError = ''
  forms.authMessage = ''
  auth.loading = true
  try {
    await api('/api/auth/reset-password', {
      method: 'POST',
      body: JSON.stringify({ token: forms.resetToken, password: forms.authPassword })
    })
    forms.authMessage = 'รีเซ็ตรหัสผ่านแล้ว กรุณาเข้าสู่ระบบ'
    forms.authPassword = ''
    forms.authMode = 'login'
  } catch (error) {
    forms.authError = error.message || 'รีเซ็ตรหัสผ่านไม่สำเร็จ'
  } finally {
    auth.loading = false
  }
}

let sessionOpenRequest = 0
async function openOwnedSession(sessionId, requestedTab = 'dashboard') {
  const request = ++sessionOpenRequest
  try {
    operationalContextSessionId = ''
    const bootstrap = await api(`/api/sessions/${sessionId}/bootstrap?open=1`)
    if (request !== sessionOpenRequest) return
    state.players = []
    state.couples = []
    state.returnedShuttles = []
    state.pending = []
    state.queue = []
    state.live = []
    state.history = []
    state.playerCosts = null
    state.historyPlayers = null
    state.historyCourts = null
    state.historyLevels = null
    state.dashboardSummary = null
    state.historyView = { items: [], page: 1, pageSize: 20, total: 0, totalPages: 0, search: '' }
    if (bootstrap.session) state.session = bootstrap.session
    mergeSessionPatch(bootstrap)
    state.session.unlocked = true
    state.tab = restorableAdminTabs.has(requestedTab) ? requestedTab : 'dashboard'
    await reloadAdminTab(state.tab)
    if (request !== sessionOpenRequest || state.session.id !== sessionId) return
    persistAdminNavigation(sessionId, state.tab)
    if (state.session.readOnly || state.session.expired) {
      showToast(sessionReadOnlyMessage.value, 'info')
    }
  } catch (error) {
    if (request !== sessionOpenRequest) return
    if ((error?.status === 404 || error?.status === 403) && readAdminNavigation()?.sessionId === sessionId) clearAdminNavigation()
    showToast(error.message || 'เปิด session ไม่สำเร็จ')
  }
}

async function refreshAdminSupervisor(filter = {}) {
  try {
    const params = new URLSearchParams()
    if (filter?.period && filter.period !== 'all') params.set('period', filter.period)
    if (filter?.period === 'custom') {
      params.set('startDate', filter.startDate || '')
      params.set('endDate', filter.endDate || '')
    }
    if (!auth.compact) {
      applyAdminPayload(await api(`/api/admin/supervisor${params.size ? `?${params.toString()}` : ''}`))
      return true
    }
    const request = ++supervisorRequest
    const pageParams = new URLSearchParams(params)
    pageParams.set('page', String(filter.page || 1))
    pageParams.set('pageSize', '6')
    const account = auth.user?.id
    const list = api(`/api/admin/supervisor/sessions?${pageParams}`)
    const summary = filter.pageOnly ? Promise.resolve(null) : api(`/api/admin/supervisor/summary?${params}`)
    const pricing = filter.pageOnly ? Promise.resolve(null) : api('/api/admin/match-pricing')
    const responses = await Promise.allSettled([list, summary, pricing].map(async (pending) => {
      const payload = await pending
      if (payload && request === supervisorRequest && account === auth.user?.id) applyAdminPayload(payload)
    }))
    if (request !== supervisorRequest || account !== auth.user?.id) return false
    const failed = responses.find(result => result.status === 'rejected')
    if (failed) throw failed.reason
    return true
  } catch (error) {
    showToast(error.message || 'โหลด dashboard admin ไม่สำเร็จ')
    return false
  }
}

let supervisorRequest = 0
let matchDefaultsRequest = null

async function loadMatchDefaults() {
  if (!auth.compact) return true
  if (matchDefaultsRequest) return matchDefaultsRequest
  matchDefaultsRequest = (async () => { try {
    const account = auth.user?.id
    const payload = await api('/api/admin/match-defaults')
    if (account !== auth.user?.id) return false
    applyAdminPayload(payload)
    return true
  } catch (error) {
    showToast(error.message || 'โหลดการตั้งค่าไม่สำเร็จ')
    return false
  } })().finally(() => { matchDefaultsRequest = null })
  return matchDefaultsRequest
}

async function loadMatchCoinLedger(page = 1) {
  if (!auth.compact || auth.coinLedgerLoading) return
  auth.coinLedgerLoading = true
  try {
    const account = auth.user?.id
    const payload = await api(`/api/admin/match-coin-ledger?page=${page}&pageSize=20`)
    if (account === auth.user?.id) applyAdminPayload(payload)
  } catch (error) { showToast(error.message || 'โหลดประวัติ Coin ไม่สำเร็จ') }
  finally { auth.coinLedgerLoading = false }
}

async function backToAdminDashboard() {
  sessionOpenRequest++
  state.session.unlocked = false
  state.tab = 'home'
  clearAdminNavigation()
  if (!auth.compact) await refreshAdminSupervisor()
}

async function restoreBackoffice() {
  forms.backofficeError = ''
  backoffice.loading = true
  try {
    forms.backofficeSummary = await loadBackofficeBootstrap()
    forms.backofficeLiveMatchCost = forms.backofficeSummary.liveMatchSessionCost
    forms.backofficeLiveShareCost = forms.backofficeSummary.liveShareSessionCost
    forms.backofficeTournamentFreeParticipants = forms.backofficeSummary.tournamentFreeParticipants ?? 20
    forms.backofficeTournamentCoinPerParticipant = forms.backofficeSummary.tournamentCoinPerParticipant ?? 10
    backoffice.loaded = { system: true }
    backoffice.unlocked = true
  } catch (error) {
    backoffice.unlocked = false
    if (error.status !== 401) forms.backofficeError = error.message || 'โหลดหลังบ้านไม่สำเร็จ'
  } finally {
    backoffice.loading = false
  }
}

async function loadBackoffice() {
  forms.backofficeError = ''
  backoffice.loading = true
  try {
    forms.backofficeSummary = await loadBackofficeBootstrap({
      headers: backofficeAuthHeaders()
    })
    forms.backofficeLiveMatchCost = forms.backofficeSummary.liveMatchSessionCost
    forms.backofficeLiveShareCost = forms.backofficeSummary.liveShareSessionCost
    forms.backofficeTournamentFreeParticipants = forms.backofficeSummary.tournamentFreeParticipants ?? 20
    forms.backofficeTournamentCoinPerParticipant = forms.backofficeSummary.tournamentCoinPerParticipant ?? 10
    backoffice.loaded = { system: true }
    backoffice.unlocked = true
    forms.backofficePassword = ''
  } catch (error) {
    forms.backofficeError = error.message || 'เข้าสู่หลังบ้านไม่สำเร็จ'
  } finally {
    backoffice.loading = false
  }
}

async function submitSupportIssue(formData) {
  return api('/api/support-issues', {
    method: 'POST',
    body: formData
  })
}

async function loadBackofficeSupportIssues(page = forms.backofficeSupportPage) {
  const params = new URLSearchParams({
    page: String(Math.max(1, Number(page || 1))),
    pageSize: String(forms.backofficeSupportPageSize)
  })
  if (forms.backofficeSupportStatus) params.set('status', forms.backofficeSupportStatus)
  if (forms.backofficeSupportSearch.trim()) params.set('search', forms.backofficeSupportSearch.trim())
  const payload = await api(`/api/backoffice/support-issues?${params}`, {
    headers: backofficeAuthHeaders()
  })
  forms.backofficeSupportIssues = payload.issues || []
  forms.backofficeSupportNewCount = Number(payload.newCount || 0)
  forms.backofficeSupportPagination = payload.pagination || { page: 1, pageSize: forms.backofficeSupportPageSize, total: 0, totalPages: 0 }
  forms.backofficeSupportPage = forms.backofficeSupportPagination.page || 1
}

function applyBackofficeSupportFilters() {
  forms.backofficeSupportPage = 1
  return loadBackofficeSupportIssues(1)
}

async function openBackofficeSupportIssue(issueId) {
  forms.backofficeSupportIssueDetail = await api(`/api/backoffice/support-issues/${issueId}`, {
    headers: backofficeAuthHeaders()
  })
  ui.showBackofficeSupportModal = true
}

async function saveBackofficeSupportIssue() {
  const issue = forms.backofficeSupportIssueDetail
  if (!issue || forms.backofficeSupportSaving) return
  forms.backofficeSupportSaving = true
  try {
    forms.backofficeSupportIssueDetail = await api(`/api/backoffice/support-issues/${issue.id}`, {
      method: 'PUT',
      headers: backofficeAuthHeaders(),
      body: JSON.stringify({
        status: issue.status,
        supervisorReply: issue.supervisorReply || ''
      })
    })
    await loadBackofficeSupportIssues(forms.backofficeSupportPage)
    showToast('บันทึกรายการแจ้งปัญหาแล้ว', 'info')
  } catch (error) {
    showToast(error.message || 'บันทึกรายการแจ้งปัญหาไม่สำเร็จ')
  } finally {
    forms.backofficeSupportSaving = false
  }
}

async function loadBackofficeCoinOrders(page = forms.backofficeOrdersPage) {
  const params = new URLSearchParams({
    page: String(Math.max(1, Number(page || 1))),
    pageSize: String(forms.backofficeOrdersPageSize)
  })
  const payload = await api(`/api/backoffice/coin-orders?${params}`, {
    headers: backofficeAuthHeaders()
  })
  forms.backofficeSummary = {
    ...(forms.backofficeSummary || {}),
    coinPurchaseOrders: payload.orders || []
  }
  forms.backofficeOrdersPagination = payload.pagination || { page: 1, pageSize: forms.backofficeOrdersPageSize, total: 0, totalPages: 0 }
  forms.backofficeOrdersPage = forms.backofficeOrdersPagination.page || 1
}

async function loadBackofficeActivityLogs(page = forms.backofficeActivityPage) {
  const params = new URLSearchParams({
    page: String(Math.max(1, Number(page || 1))),
    pageSize: String(forms.backofficeActivityPageSize)
  })
  if (forms.backofficeActivityUserId) params.set('userId', forms.backofficeActivityUserId)
  if (forms.backofficeActivitySessionId.trim()) params.set('sessionId', forms.backofficeActivitySessionId.trim())
  const payload = await api(`/api/backoffice/activity-logs?${params}`, {
    headers: backofficeAuthHeaders()
  })
  forms.backofficeSummary = {
    ...(forms.backofficeSummary || {}),
    activityLogs: payload.logs || []
  }
  forms.backofficeActivityPagination = payload.pagination || { page: 1, pageSize: forms.backofficeActivityPageSize, total: 0, totalPages: 0 }
  forms.backofficeActivitySessionOptions = payload.sessionOptions || []
  forms.backofficeActivityPage = forms.backofficeActivityPagination.page || 1
}

function applyBackofficeActivityFilters() {
  forms.backofficeActivityPage = 1
  return loadBackofficeActivityLogs(1)
}

function changeBackofficeActivityUser() {
  forms.backofficeActivitySessionId = ''
  forms.backofficeActivitySessionOptions = []
  return applyBackofficeActivityFilters()
}

async function openBackofficeAdminDetail(adminId) {
  forms.backofficeError = ''
  try {
    applyBackofficeAdminDetail(await api(`/api/backoffice/admins/${adminId}`, {
      headers: backofficeAuthHeaders()
    }))
    ui.showBackofficeAdminModal = true
    forms.backofficeAdminSlipOKMonth = new Date().toLocaleDateString('en-CA', { timeZone: 'Asia/Bangkok', year: 'numeric', month: '2-digit' }).slice(0, 7)
    forms.backofficeAdminSlipOKUsage = null
    void loadBackofficeAdminSlipOKUsage(forms.backofficeAdminSlipOKMonth, true)
  } catch (error) {
    forms.backofficeError = error.message || 'โหลดรายละเอียด admin ไม่สำเร็จ'
  }
}

let backofficeAdminSlipOKRequest = 0
async function loadBackofficeAdminSlipOKUsage(month = forms.backofficeAdminSlipOKMonth, includeProvider = false) {
  const adminId = forms.backofficeAdminDetail?.user?.id
  if (!adminId) return
  const request = ++backofficeAdminSlipOKRequest
  forms.backofficeAdminSlipOKLoading = true
  try {
    const params = new URLSearchParams({ month: String(month || '') })
    params.set('includeProvider', includeProvider ? '1' : '0')
    const payload = await api(`/api/backoffice/admins/${adminId}/slipok-usage?${params}`, { headers: backofficeAuthHeaders() })
    if (request !== backofficeAdminSlipOKRequest || forms.backofficeAdminDetail?.user?.id !== adminId) return
    const previousProvider = forms.backofficeAdminSlipOKUsage?.provider
    forms.backofficeAdminSlipOKUsage = { ...payload, provider: payload.provider ?? previousProvider }
    forms.backofficeAdminSlipOKMonth = payload.month || month
  } catch (error) {
    if (request === backofficeAdminSlipOKRequest) showToast(error.message || 'โหลดการใช้งาน Auto Slip ไม่สำเร็จ')
  } finally {
    if (request === backofficeAdminSlipOKRequest) forms.backofficeAdminSlipOKLoading = false
  }
}

async function deleteBackofficeAdminSession(session, refund = false) {
  const adminId = forms.backofficeAdminDetail?.user?.id
  if (!adminId || !session?.id) throw new Error('ไม่พบ Session ที่ต้องการลบ')
  try {
    const payload = await api(`/api/backoffice/admins/${adminId}/sessions/${session.id}?refund=${refund ? 'true' : 'false'}`, {
      method: 'DELETE',
      headers: backofficeAuthHeaders()
    })
    applyBackofficeAdminDetail(payload)
    showToast(refund ? 'ลบ Session และคืนค่าบริการแล้ว' : 'ลบ Session แล้ว', 'success')
    return payload
  } catch (error) {
    showToast(error.message || 'ลบ Session ไม่สำเร็จ')
    throw error
  }
}

function dateInputValue(date = new Date()) {
  const local = new Date(date.getTime() - date.getTimezoneOffset() * 60000)
  return local.toISOString().slice(0, 10)
}

function defaultSubscriptionDates() {
  const start = new Date()
  const end = new Date(start)
  end.setMonth(end.getMonth() + 1)
  end.setDate(end.getDate() - 1)
  return { startDate: dateInputValue(start), endDate: dateInputValue(end) }
}

function syncBackofficeBenefitForms() {
  const benefits = forms.backofficeAdminDetail?.benefits || {}
  const subscription = benefits.subscription || null
  const defaults = defaultSubscriptionDates()
  forms.backofficeDiscountPercent = Number(benefits.discountPercent || 0)
  forms.backofficeSubscriptionId = subscription?.id || ''
  forms.backofficeSubscriptionStartDate = subscription?.startDate || defaults.startDate
  forms.backofficeSubscriptionEndDate = subscription?.endDate || defaults.endDate
  forms.backofficeSubscriptionTotalSessions = Number(subscription?.totalSessions || 1)
  forms.backofficeSubscriptionPaidAmountThb = Number(subscription?.paidAmountThb || 0)
  forms.backofficeSubscriptionNote = subscription?.note || ''
  forms.backofficeSubscriptionCancelNote = ''
  forms.backofficeBenefitStatus = ''
}

function applyBackofficeAdminDetail(payload) {
  forms.backofficeAdminDetail = payload
  syncBackofficeBenefitForms()
  const userId = payload?.user?.id
  const summaryUser = forms.backofficeSummary?.users?.find((item) => item.id === userId)
  if (summaryUser) {
    summaryUser.coins = Number(payload?.user?.coins || 0)
    summaryUser.sessions = Number(payload?.sessionPagination?.total ?? (Array.isArray(payload?.sessions) ? payload.sessions.length : summaryUser.sessions))
    summaryUser.discountPercent = Number(payload?.benefits?.discountPercent || 0)
    summaryUser.subscription = payload?.benefits?.subscription || null
  }
}

async function saveBackofficeAdminDiscount() {
  const adminId = forms.backofficeAdminDetail?.user?.id
  if (!adminId) return
  forms.backofficeBenefitStatus = ''
  try {
    applyBackofficeAdminDetail(await api(`/api/backoffice/admins/${adminId}/discount`, {
      method: 'PUT',
      headers: backofficeAuthHeaders(),
      body: JSON.stringify({ discountPercent: Number(forms.backofficeDiscountPercent) })
    }))
    forms.backofficeBenefitStatus = 'บันทึกส่วนลดแล้ว'
  } catch (error) {
    forms.backofficeBenefitStatus = error.message || 'บันทึกส่วนลดไม่สำเร็จ'
  }
}

async function saveBackofficeAdminSubscription() {
  const adminId = forms.backofficeAdminDetail?.user?.id
  if (!adminId) return
  const subscriptionId = forms.backofficeSubscriptionId
  const path = subscriptionId
    ? `/api/backoffice/admins/${adminId}/subscriptions/${subscriptionId}`
    : `/api/backoffice/admins/${adminId}/subscriptions`
  forms.backofficeBenefitStatus = ''
  try {
    applyBackofficeAdminDetail(await api(path, {
      method: subscriptionId ? 'PUT' : 'POST',
      headers: backofficeAuthHeaders(),
      body: JSON.stringify({
        startDate: forms.backofficeSubscriptionStartDate,
        endDate: forms.backofficeSubscriptionEndDate,
        totalSessions: Number(forms.backofficeSubscriptionTotalSessions),
        paidAmountThb: Number(forms.backofficeSubscriptionPaidAmountThb),
        note: forms.backofficeSubscriptionNote || ''
      })
    }))
    forms.backofficeBenefitStatus = subscriptionId ? 'แก้ไขแพ็กเกจแล้ว' : 'สร้างแพ็กเกจแล้ว'
  } catch (error) {
    forms.backofficeBenefitStatus = error.message || 'บันทึกแพ็กเกจไม่สำเร็จ'
  }
}

async function cancelBackofficeAdminSubscription() {
  const adminId = forms.backofficeAdminDetail?.user?.id
  const subscriptionId = forms.backofficeSubscriptionId
  if (!adminId || !subscriptionId) return
  if (!window.confirm('ยืนยันยกเลิกแพ็กเกจนี้? สิทธิ์ที่เหลือจะใช้ไม่ได้ทันที')) return
  forms.backofficeBenefitStatus = ''
  try {
    applyBackofficeAdminDetail(await api(`/api/backoffice/admins/${adminId}/subscriptions/${subscriptionId}/cancel`, {
      method: 'POST',
      headers: backofficeAuthHeaders(),
      body: JSON.stringify({ note: forms.backofficeSubscriptionCancelNote || '' })
    }))
    forms.backofficeBenefitStatus = 'ยกเลิกแพ็กเกจแล้ว'
  } catch (error) {
    forms.backofficeBenefitStatus = error.message || 'ยกเลิกแพ็กเกจไม่สำเร็จ'
  }
}

function syncBackofficeCoinShopForms() {
  const summary = forms.backofficeSummary || {}
  forms.backofficeCoinPackages = (summary.coinPackages || []).map((item) => ({ ...item }))
  forms.backofficeSubscriptionPackages = (summary.subscriptionPackages || []).map((item) => ({ ...item }))
  forms.backofficeCoinPaymentQrImage = summary.coinPaymentQrImage || ''
  forms.backofficePromptPayId = summary.promptPayId || ''
  forms.backofficePromptPayType = summary.promptPayType || 'mobile'
  forms.backofficePromptPayReceiverName = summary.promptPayReceiverName || ''
  forms.backofficeTelegramBotToken = summary.telegramBotToken || ''
  forms.backofficeTelegramChatId = summary.telegramChatId || ''
  forms.backofficeTelegramWebhookSecret = summary.telegramWebhookSecret || ''
  forms.backofficeTelegramWebhookUrl = summary.telegramWebhookUrl || ''
  forms.backofficeSlipOKEnabled = Boolean(summary.slipOKEnabled)
  forms.backofficeSlipOKBranchId = summary.slipOKBranchId || ''
  forms.backofficeSlipOKApiKey = ''
  forms.backofficeSlipOKApiKeyMasked = summary.slipOKApiKeyMasked || ''
  forms.backofficeSlipOKMonthlyCap = Number(summary.slipOKMonthlyCap || 0)
  forms.backofficeSlipOKQuota = summary.slipOKQuota || forms.backofficeSlipOKQuota
}

async function saveBackofficeSettings() {
	if (forms.backofficeSettingsSaving) return
	forms.backofficeError = ''
	forms.backofficeSettingsSaving = true
	try {
    const payload = await api('/api/backoffice/settings', {
      method: 'PUT',
      headers: backofficeAuthHeaders(),
      body: JSON.stringify({
        liveMatchSessionCost: Number(forms.backofficeLiveMatchCost),
        liveShareSessionCost: Number(forms.backofficeLiveShareCost),
        tournamentFreeParticipants: Number(forms.backofficeTournamentFreeParticipants),
        tournamentCoinPerParticipant: Number(forms.backofficeTournamentCoinPerParticipant)
      })
		})
    mergeBackofficeSummary(payload)
		showToast('บันทึกราคา Session แล้ว', 'success')
	} catch (error) {
		forms.backofficeError = error.message || 'บันทึกราคา coin ไม่สำเร็จ'
		showToast(forms.backofficeError)
	} finally {
		forms.backofficeSettingsSaving = false
	}
}

function mergeBackofficeSummary(payload) {
  forms.backofficeSummary = { ...(forms.backofficeSummary || {}), ...(payload || {}) }
}

async function loadBackofficeSection(name, force = false) {
  if (!force && backoffice.loaded[name]) return
  if (name === 'integrations' || name === 'promotions') {
    mergeBackofficeSummary(await api(`/api/backoffice/section?name=${name}`, { headers: backofficeAuthHeaders() }))
    syncBackofficeCoinShopForms()
  } else if (name === 'orders') {
    await Promise.all([loadBackofficeCoinOrders(1), loadBackofficeCoinLedger(1)])
  } else if (name === 'members') {
    await loadBackofficeAdmins(1)
  } else if (name === 'support') {
    await loadBackofficeSupportIssues(1)
  } else if (name === 'slipok_logs') {
    await Promise.all([loadBackofficeSlipOKLogs(1), loadBackofficeAdminOptions()])
  } else if (name === 'activity') {
    await Promise.all([loadBackofficeActivityLogs(1), loadBackofficeAdminOptions()])
  }
  backoffice.loaded[name] = true
}

async function selectBackofficeTab(tabId) {
  forms.backofficeTab = tabId
  try {
    await loadBackofficeSection(tabId)
  } catch (error) {
    showToast(error.message || 'โหลดข้อมูลแท็บไม่สำเร็จ')
  }
}

async function loadBackofficeAdminDetailPage(section, page = 1) {
  const detail = forms.backofficeAdminDetail
  const adminId = detail?.user?.id
  const sections = ['session', 'order', 'ledger']
  if (!adminId || !sections.includes(section)) return
  const params = new URLSearchParams()
  for (const key of sections) {
    const pagination = detail?.[`${key}Pagination`] || {}
    params.set(`${key}Page`, String(key === section ? Math.max(1, Number(page || 1)) : Math.max(1, Number(pagination.page || 1))))
    params.set(`${key}PageSize`, String(Math.max(5, Number(pagination.pageSize || 10))))
  }
  try {
    applyBackofficeAdminDetail(await api(`/api/backoffice/admins/${adminId}?${params}`, {
      headers: backofficeAuthHeaders()
    }))
  } catch (error) {
    showToast(error.message || 'โหลดหน้ารายละเอียด admin ไม่สำเร็จ')
  }
}

async function selectBackofficeOverviewTab(tabId) {
  forms.backofficeOverviewTab = tabId
  if (tabId === 'system' || tabId === 'coins') return
  try {
    await loadBackofficeSection(tabId)
  } catch (error) {
    showToast(error.message || 'โหลดข้อมูลการเชื่อมต่อไม่สำเร็จ')
  }
}

async function loadBackofficeAdmins(page = forms.backofficeAdminsPage) {
  const params = new URLSearchParams({
    page: String(Math.max(1, Number(page || 1))),
    pageSize: String(forms.backofficeAdminsPageSize)
  })
  if (forms.backofficeAdminsSearch.trim()) params.set('search', forms.backofficeAdminsSearch.trim())
  const payload = await api(`/api/backoffice/admins?${params}`, { headers: backofficeAuthHeaders() })
  mergeBackofficeSummary({ users: payload.users || [] })
  forms.backofficeAdminsPagination = payload.pagination || { page: 1, pageSize: forms.backofficeAdminsPageSize, total: 0, totalPages: 0 }
  forms.backofficeAdminsPage = forms.backofficeAdminsPagination.page || 1
}

let backofficeAdminOptionsRequest = 0
async function loadBackofficeAdminOptions(search = '') {
  const request = ++backofficeAdminOptionsRequest
  const params = new URLSearchParams({ limit: '50' })
  if (String(search).trim()) params.set('search', String(search).trim())
  const payload = await api(`/api/backoffice/admin-options?${params}`, { headers: backofficeAuthHeaders() })
  if (request !== backofficeAdminOptionsRequest) return
  forms.backofficeAdminOptions = payload.items || []
}

async function loadBackofficeSlipOKLogs(page = forms.backofficeSlipOKLogsPage) {
  const params = new URLSearchParams({
    page: String(Math.max(1, Number(page || 1))),
    pageSize: String(forms.backofficeSlipOKLogsPageSize)
  })
  if (forms.backofficeSlipOKLogsUserId) params.set('userId', forms.backofficeSlipOKLogsUserId)
  if (forms.backofficeSlipOKLogsSystem) params.set('system', forms.backofficeSlipOKLogsSystem)
  if (forms.backofficeSlipOKLogsStatus) params.set('status', forms.backofficeSlipOKLogsStatus)
  if (forms.backofficeSlipOKLogsSearch.trim()) params.set('search', forms.backofficeSlipOKLogsSearch.trim())
  const payload = await api(`/api/backoffice/slipok-logs?${params}`, { headers: backofficeAuthHeaders() })
  forms.backofficeSlipOKLogs = payload.items || []
  forms.backofficeSlipOKLogsPagination = payload.pagination || { page: 1, pageSize: forms.backofficeSlipOKLogsPageSize, total: 0, totalPages: 0 }
  forms.backofficeSlipOKLogsPage = forms.backofficeSlipOKLogsPagination.page || 1
}

function applyBackofficeSlipOKLogFilters() {
  forms.backofficeSlipOKLogsPage = 1
  return loadBackofficeSlipOKLogs(1)
}

async function saveBackofficeCoinShop() {
  forms.backofficeError = ''
  forms.backofficeCoinShopStatus = ''
  forms.backofficeCoinShopSaving = true
  try {
    // The legacy endpoint saves both groups atomically. Load the missing group only
    // after an explicit Save so an unopened tab can never be overwritten with blanks.
    await Promise.all([
      loadBackofficeSection('integrations'),
      loadBackofficeSection('promotions')
    ])
    await api('/api/backoffice/coin-shop', {
      method: 'PUT',
      headers: backofficeAuthHeaders(),
      body: JSON.stringify({
        packages: forms.backofficeCoinPackages,
        subscriptionPackages: forms.backofficeSubscriptionPackages,
        paymentQrImage: forms.backofficeCoinPaymentQrImage,
        promptPayId: forms.backofficePromptPayId,
        promptPayType: forms.backofficePromptPayType,
        promptPayReceiverName: forms.backofficePromptPayReceiverName,
        telegramBotToken: forms.backofficeTelegramBotToken,
        telegramChatId: forms.backofficeTelegramChatId,
        telegramWebhookSecret: forms.backofficeTelegramWebhookSecret,
        slipOKEnabled: forms.backofficeSlipOKEnabled,
        slipOKBranchId: forms.backofficeSlipOKBranchId,
        slipOKApiKey: forms.backofficeSlipOKApiKey,
        slipOKMonthlyCap: Number(forms.backofficeSlipOKMonthlyCap)
      })
    })
    backoffice.loaded.integrations = false
    backoffice.loaded.promotions = false
    await loadBackofficeSection(forms.backofficeOverviewTab === 'integrations' ? 'integrations' : 'promotions', true)
    forms.backofficeCoinShopStatus = 'บันทึกการตั้งค่าแล้ว'
  } catch (error) {
    forms.backofficeError = error.message || 'บันทึกโปรโมชัน coin ไม่สำเร็จ'
  } finally {
    forms.backofficeCoinShopSaving = false
  }
}

async function refreshBackofficeSlipOKQuota() {
  forms.backofficeSlipOKStatus = 'กำลังตรวจสอบการเชื่อมต่อ...'
  try {
    const quota = await api('/api/backoffice/slipok-quota', {
      headers: backofficeAuthHeaders()
    })
    forms.backofficeSlipOKQuota = quota
    forms.backofficeSlipOKStatus = 'เชื่อมต่อ Auto Slip สำเร็จ'
  } catch (error) {
    forms.backofficeSlipOKStatus = error.message || 'เชื่อมต่อ Auto Slip ไม่สำเร็จ'
  }
}

async function setupBackofficeTelegramWebhook() {
  forms.backofficeError = ''
  forms.backofficeTelegramWebhookStatus = ''
  const webhookUrl = forms.backofficeTelegramWebhookUrl || ''
  if (!webhookUrl.startsWith('https://')) {
    forms.backofficeTelegramWebhookStatus = 'Telegram รับเฉพาะ HTTPS กรุณาตั้ง APP_BASE_URL เป็นโดเมน HTTPS แล้ว restart backend'
    return
  }
  try {
    const payload = await api('/api/backoffice/telegram-webhook', {
      method: 'POST',
      headers: backofficeAuthHeaders()
    })
    forms.backofficeTelegramWebhookUrl = payload.webhookUrl || forms.backofficeTelegramWebhookUrl
    forms.backofficeTelegramWebhookStatus = 'ตั้งค่า Telegram webhook สำเร็จ'
  } catch (error) {
    forms.backofficeTelegramWebhookStatus = error.message || 'ตั้งค่า Telegram webhook ไม่สำเร็จ'
  }
}

function addBackofficeCoinPackage() {
  forms.backofficeCoinPackages.push({
    id: '',
    name: 'แพ็กเกจใหม่',
    priceThb: 100,
    coins: 100,
    bonusText: '',
    active: true,
    sortOrder: forms.backofficeCoinPackages.length + 1
  })
}

function removeBackofficeCoinPackage(index) {
  forms.backofficeCoinPackages.splice(index, 1)
}

function addBackofficeSubscriptionPackage() {
  forms.backofficeSubscriptionPackages.push({
    id: '',
    name: 'แพ็กเกจรายเดือนใหม่',
    priceThb: 999,
    totalSessions: 30,
    durationDays: 30,
    bonusText: '',
    active: true,
    sortOrder: forms.backofficeSubscriptionPackages.length + 1
  })
}

function removeBackofficeSubscriptionPackage(index) {
  forms.backofficeSubscriptionPackages.splice(index, 1)
}

async function adjustBackofficeCoins() {
  forms.backofficeError = ''
  try {
    const payload = await api('/api/backoffice/coins', {
      method: 'POST',
      headers: backofficeAuthHeaders(),
      body: JSON.stringify({
        adminId: forms.backofficeCoinAdminId,
        delta: Number(forms.backofficeCoinDelta),
        note: forms.backofficeCoinNote
      })
    })
    const changed = forms.backofficeSummary?.users?.find((item) => item.id === payload.adminId)
    if (changed) changed.coins = Number(payload.balance || 0)
    forms.backofficeCoinDelta = 0
    forms.backofficeCoinNote = ''
  } catch (error) {
    forms.backofficeError = error.message || 'ปรับ coin ไม่สำเร็จ'
  }
}

async function reviewBackofficeCoinOrder(orderId, status) {
  forms.backofficeError = ''
  try {
    await api(`/api/backoffice/coin-orders/${orderId}/${status === 'approved' ? 'approve' : 'reject'}`, {
      method: 'POST',
      headers: backofficeAuthHeaders(),
      body: JSON.stringify({ note: status === 'rejected' ? forms.backofficeRejectNote : '' })
    })
    forms.backofficeRejectOrderId = ''
    forms.backofficeRejectNote = ''
    await loadBackofficeCoinOrders(forms.backofficeOrdersPage)
  } catch (error) {
    forms.backofficeError = error.message || 'อัปเดตรายการชำระเงินไม่สำเร็จ'
  }
}

function applyAdminPayload(payload) {
  if ('user' in payload) {
    if (auth.user?.id !== payload.user?.id) {
      auth.sessions = []
      auth.coinLedger = []
      auth.sessionPagination = null
      auth.dashboardTotals = null
      auth.sessionTotal = 0
      auth.dashboardPeriod = ''
      auth.defaultSettings = defaultSessionSettingsTemplate()
      auth.memberTypes = []
      auth.liveMatchSessionCost = null
      auth.liveShareSessionCost = null
      auth.benefits = { discountPercent: 0, pricing: {}, subscription: null }
      auth.memberCount = auth.bookingCount = auth.posSaleCount = 0
      auth.compact = false
    }
    auth.user = payload.user || null
  }
  if ('compact' in payload) auth.compact = Boolean(payload.compact)
  if ('sessions' in payload) auth.sessions = payload.sessions || []
  if ('sessionPagination' in payload) auth.sessionPagination = payload.sessionPagination
  if ('dashboardTotals' in payload) auth.dashboardTotals = payload.dashboardTotals
  if ('sessionTotal' in payload) auth.sessionTotal = Number(payload.sessionTotal || 0)
  if ('coinLedger' in payload) auth.coinLedger = payload.coinLedger || []
  if ('coinLedgerPagination' in payload) auth.coinLedgerPagination = payload.coinLedgerPagination
  if ('defaultSettings' in payload) auth.defaultSettings = normalizeSessionDefaults(payload.defaultSettings || auth.defaultSettings)
  if ('memberTypes' in payload) auth.memberTypes = payload.memberTypes || []
  if ('matchPolicy' in payload) auth.matchPolicy = payload.matchPolicy
  for (const memberType of auth.memberTypes) {
    if (auth.defaultSettings.memberEntryFees[memberType.id] === undefined) auth.defaultSettings.memberEntryFees[memberType.id] = 0
  }
  auth.branding = payload.branding || auth.branding || { systemName: '', logoData: '' }
  if ('liveMatchSessionCost' in payload) auth.liveMatchSessionCost = payload.liveMatchSessionCost ?? null
  if ('liveShareSessionCost' in payload) auth.liveShareSessionCost = payload.liveShareSessionCost ?? null
  if ('benefits' in payload) auth.benefits = payload.benefits || { discountPercent: 0, pricing: {}, subscription: null }
  if ('features' in payload) auth.features = payload.features
  if ('memberCount' in payload) auth.memberCount = Number(payload.memberCount || 0)
  if ('bookingCount' in payload) auth.bookingCount = Number(payload.bookingCount || 0)
  if ('posSaleCount' in payload) auth.posSaleCount = Number(payload.posSaleCount || 0)
  if (Object.prototype.hasOwnProperty.call(payload, 'dashboardPeriod')) {
    auth.dashboardPeriod = payload.dashboardPeriod || 'all'
    auth.dashboardStartAt = payload.dashboardStartAt || ''
    auth.dashboardEndAt = payload.dashboardEndAt || ''
  }
}

function navigateAdminFeature(feature) {
  const paths = { members: '/admin/members', booking: '/admin/booking' }
  if (paths[feature]) {
    sessionStorage.setItem(adminReturnLoadingKey, '1')
    window.location.href = paths[feature]
  }
}

async function saveBackofficeAdminFeatures(features) {
  const adminId = forms.backofficeAdminDetail?.user?.id
  if (!adminId) return
  try {
    applyBackofficeAdminDetail(await api(`/api/backoffice/admins/${adminId}/features`, {
      method: 'PATCH', headers: backofficeAuthHeaders(), body: JSON.stringify(features)
    }))
    forms.backofficeBenefitStatus = 'บันทึกสิทธิ์ระบบแล้ว'
  } catch (error) { forms.backofficeBenefitStatus = error.message || 'บันทึกสิทธิ์ไม่สำเร็จ' }
}

function applyCoinShopPayload(payload) {
  auth.coinPackages = payload.packages || []
  auth.subscriptionPackages = payload.subscriptionPackages || []
  auth.coinPaymentQrImage = payload.paymentQrImage || ''
  auth.promptPayId = payload.promptPayId || ''
  auth.promptPayType = payload.promptPayType || 'mobile'
  auth.promptPayReceiverName = payload.promptPayReceiverName || ''
  auth.promptPayPayloads = payload.promptPayPayloads || {}
  auth.subscriptionPromptPayPayloads = payload.subscriptionPromptPayPayloads || {}
  auth.promptPayAvailable = Boolean(payload.promptPayAvailable)
  auth.subscriptionEligibility = payload.subscriptionEligibility || { canPurchase: true, reason: '', renewal: false, estimatedStartDate: '' }
  auth.coinOrders = payload.orders || []
  if (!forms.coinSelectedPackageId && auth.coinPackages.length) {
    forms.coinSelectedPackageId = auth.coinPackages[0].id
  }
  if (!forms.subscriptionSelectedPackageId && auth.subscriptionPackages.length) {
    forms.subscriptionSelectedPackageId = auth.subscriptionPackages[0].id
  }
  refreshCoinPaymentQr()
}

async function openCoinModal(mode = 'shop') {
  forms.coinModalMode = mode
  ui.showCoinModal = true
  if (mode === 'shop') await loadCoinShop()
  else await loadMatchCoinLedger()
}

async function loadCoinShop() {
  if (!auth.user) return
  try {
    applyCoinShopPayload(await api('/api/admin/coin-shop'))
  } catch (error) {
    showToast(error.message || 'โหลดร้านค้าไม่สำเร็จ')
  }
}

async function submitCoinOrder() {
  if (forms.coinOrderSubmitting || !canSubmitShopOrder.value) return
  forms.coinOrderSubmitting = true
  forms.coinOrderStatus = 'กำลังส่งสลิปและตรวจสอบ กรุณารอสักครู่...'
  try {
    const payload = await api('/api/admin/coin-orders', {
      method: 'POST',
      body: JSON.stringify({
        productType: forms.coinShopTab,
        packageId: selectedShopPackage()?.id,
        slipImage: forms.coinSlipImage
      })
    })
    applyCoinShopPayload(payload)
    const latestOrder = auth.coinOrders[0]
    forms.coinSlipImage = ''
    forms.coinOrderStatus = latestOrder?.status === 'approved'
      ? latestOrder?.productType === 'subscription'
        ? 'Auto Slip ตรวจสอบผ่าน เปิดสิทธิ์แพ็กเกจสำเร็จ'
        : 'Auto Slip ตรวจสอบผ่าน เติม coin สำเร็จ'
      : 'ส่งรายการแล้ว รอ backoffice ตรวจสอบ'
    showToast(forms.coinOrderStatus)
    await restoreAdminAccount()
    if (auth.compact && auth.user) {
      try { applyAdminPayload(await api('/api/admin/match-pricing')) } catch { /* The order has already been submitted. */ }
    }
  } catch (error) {
    forms.coinOrderStatus = error.message || 'ส่งรายการชำระเงินไม่สำเร็จ'
    showToast(forms.coinOrderStatus)
  } finally {
    forms.coinOrderSubmitting = false
  }
}

let adminRestoreInFlight = null
function restoreAdminAccount(restoreNavigation = false) {
  if (adminRestoreInFlight) return adminRestoreInFlight
  adminRestoreInFlight = restoreAdminAccountRequest(restoreNavigation).finally(() => { adminRestoreInFlight = null })
  return adminRestoreInFlight
}

async function restoreAdminAccountRequest(restoreNavigation = false) {
  if (share.isPublic) {
    auth.ready = true
    return
  }
  const navigation = restoreNavigation && !adminFeaturePage ? readAdminNavigation() : null
  if (navigation) auth.restoringNavigation = true
  try {
    let payload
    try { payload = await api('/api/auth/me') } catch (error) {
      if (error?.status && error.status < 500 && !(error.status === 401 && auth.user && !terminalSessionCodes.has(error.code))) throw error
      payload = await api('/api/auth/me')
    }
    applyAdminPayload(payload)
    if (restoreNavigation && !adminFeaturePage) {
      if (navigation && (auth.compact || auth.sessions.some((session) => session.id === navigation.sessionId))) {
        await openOwnedSession(navigation.sessionId, navigation.tab)
      } else if (navigation) {
        clearAdminNavigation()
      }
    }
  } catch (error) {
    if (error?.status === 401 || error?.status === 403) {
      auth.user = null
      state.session.unlocked = false
    }
    else if (auth.user) showToast('เชื่อมต่อข้อมูลบัญชีไม่สำเร็จ กรุณาลองใหม่')
    if (restoreNavigation && terminalSessionCodes.has(error?.code)) {
      clearAdminNavigation()
      showToast(sessionEndedMessage(error.code))
    }
  } finally {
    auth.restoringNavigation = false
    auth.ready = true
    if (adminFeaturePage || adminReturnAuthChecking.value) finishAdminFeatureAuthCheck()
  }
}

async function logout() {
  cancelQueueAudio()
  sessionOpenRequest++
  try {
    await api('/api/auth/logout', { method: 'POST' })
  } catch {
    // Local state is still cleared if the backend session is already gone.
  }
  auth.user = null
  auth.sessions = []
  auth.coinLedger = []
  state.session.unlocked = false
  state.tab = 'home'
  clearAdminNavigation()
  sessionStorage.removeItem(adminReturnLoadingKey)
  forms.authPassword = ''
  forms.loginError = ''
}

watch(
  () => state.theme,
  (theme) => {
    state.theme = isPublicBookingSurface
      ? persistPublicTheme(theme)
      : persistTheme(theme)
  },
  { immediate: true }
)

function toggleTheme() {
  const nextTheme = state.theme === 'dark' ? 'light' : 'dark'
  state.theme = isPublicBookingSurface
    ? persistPublicTheme(nextTheme)
    : persistTheme(nextTheme)
}

const playersById = computed(() => new Map(state.players.map(player => [player.id, player])))
const playerById = (id) => playersById.value.get(id)
const playerName = (id) => playerById(id)?.name || '-'
const levelLabel = (level) => levelText(level)
function matchLevelLabel(match) {
  const orderedLevels = state.settings.levels
  const levels = [...new Set(matchPlayers(match).map((id) => playerById(id)?.level || match.level))]
    .sort((a, b) => {
      const aIndex = orderedLevels.indexOf(a)
      const bIndex = orderedLevels.indexOf(b)
      return (aIndex === -1 ? 999 : aIndex) - (bIndex === -1 ? 999 : bIndex)
    })
  return levels.map(levelLabel).join(' + ')
}
const isAdmin = computed(() => state.session.unlocked)
const isLiveShare = computed(() => state.session.type === 'liveShare')
const isSessionExpired = computed(() => Boolean(state.session.expired))
const isSessionReadOnly = computed(() => Boolean(state.session.readOnly || state.session.expired))
const sessionReadOnlyMessage = computed(() => (
  state.session.readOnlyReason === 'paid_complete_24h'
    ? 'session นี้ชำระครบและเกิน 1 วันแล้ว เปิดดูย้อนหลังได้ แต่ต้องสร้าง session ใหม่เพื่อจัดผู้เล่นหรือบันทึกเกมต่อ'
    : 'session นี้ครบ 3 วันแล้ว เปิดดูย้อนหลังได้ แต่ต้องสร้าง session ใหม่เพื่อจัดผู้เล่นหรือบันทึกเกมต่อ'
))
const showAppHeader = computed(() => !((isAdmin.value && state.tab === 'home') || (!auth.user && !isAdmin.value)))

const queuedPlayerIds = computed(() => new Set([...state.pending, ...state.queue].flatMap(matchPlayers)))
const livePlayerIds = computed(() => new Set(state.live.flatMap(matchPlayers)))
const activePlayers = computed(() => state.players.filter((player) => player.active))
const realHistoryMatches = computed(() => state.history.filter((match) => !isCancelledMatch(match)))
const cancelledMatches = computed(() => state.history.filter(isCancelledMatch))
const chargeableCancelledMatches = computed(() => cancelledMatches.value.filter((match) => !match.shuttleReturned))
const activePlayerCount = computed(() => activePlayers.value.length)
const liveShareShuttleCount = computed(() => Object.values(state.liveShare?.shuttleHours || {}).reduce((sum, value) => sum + Math.max(0, Number(value || 0)), 0))
const totalShuttles = computed(() => (
  isLiveShare.value
    ? liveShareShuttleCount.value
    : state.live.reduce((sum, match) => sum + match.shuttles, 0)
      + realHistoryMatches.value.reduce((sum, match) => sum + match.shuttles, 0)
      + chargeableCancelledMatches.value.reduce((sum, match) => sum + match.shuttles, 0)
))
const totalRecordedMatches = computed(() => state.live.length + realHistoryMatches.value.length)
const totalPlays = computed(() => activePlayers.value.reduce((sum, player) => sum + player.games, 0))
const averageGames = computed(() => activePlayerCount.value ? totalPlays.value / activePlayerCount.value : 0)
const liveShareCourtHours = computed(() => Object.values(state.liveShare?.courtHours || {}).reduce((sum, hours) => sum + normalizedHours(hours).length, 0))
const liveSharePlayerHours = computed(() => activePlayers.value.reduce((sum, player) => sum + playerLiveShareHours(player.id), 0))
const liveShareCourtCost = computed(() => liveShareCourtHours.value * Number(state.settings.courtFeePerHour || 0))
const liveShareShuttleCost = computed(() => liveShareShuttleCount.value * Number(state.settings.shuttleFee || 0))
const liveShareSessionCost = computed(() => Math.max(0, Number(state.settings.sessionFee || 0)))
const liveShareTotalCost = computed(() => liveShareCourtCost.value + liveShareShuttleCost.value + liveShareSessionCost.value)
const totalRevenue = computed(() => activePlayers.value.reduce((sum, player) => sum + playerCost(player), 0))
const paidRevenue = computed(() => activePlayers.value.reduce((sum, player) => sum + playerSettledCost(player), 0))
const unpaidRevenue = computed(() => Math.max(0, totalRevenue.value - paidRevenue.value))
const paymentPercent = computed(() => totalRevenue.value ? Math.round((paidRevenue.value / totalRevenue.value) * 100) : 0)
const unpaidPlayers = computed(() => activePlayers.value.filter((player) => playerOutstandingCost(player) > 0))
const minGames = computed(() => (activePlayers.value.length ? Math.min(...activePlayers.value.map((player) => player.games)) : 0))
const maxGames = computed(() => (activePlayers.value.length ? Math.max(...activePlayers.value.map((player) => player.games)) : 0))
const topPlayers = computed(() => [...activePlayers.value].sort((a, b) => b.games - a.games || a.id - b.id).slice(0, 4))
const quietPlayers = computed(() => [...activePlayers.value].sort((a, b) => a.games - b.games || a.id - b.id).slice(0, 4))
const playerScore = (player) => (player.wins || 0) + (player.draws || 0) * 0.5
const topWinners = computed(() => [...activePlayers.value].sort((a, b) => playerScore(b) - playerScore(a) || (b.wins || 0) - (a.wins || 0) || (a.losses || 0) - (b.losses || 0) || a.id - b.id).slice(0, 5))
const usedCourts = computed(() => new Set(state.live.map((match) => match.court)))
const availableCourtNames = computed(() => state.settings.courtNames.filter((court) => !usedCourts.value.has(court)))
const usedCourtNames = computed(() => new Set([
  ...Object.keys(auth.compact ? state.historyCourts || {} : {}),
  ...[...state.queue, ...state.live, ...state.history].map((match) => match.court)
].filter((court) => court && court !== '-')))
const usedLevels = computed(() => new Set([
  ...state.players.map((player) => player.level),
  ...state.pending.map((match) => match.level),
  ...state.queue.map((match) => match.level),
  ...state.live.map((match) => match.level),
  ...Object.keys(auth.compact ? state.historyLevels || {} : {}),
  ...state.history.map((match) => match.level)
].filter(Boolean)))
const availablePlayers = computed(() =>
  state.players
    .filter((player) => player.active && !player.paid && (!queuedPlayerIds.value.has(player.id) || player.libero) && (!livePlayerIds.value.has(player.id) || player.libero))
    .sort((a, b) => a.games - b.games || a.id - b.id)
)

const couponGroups = computed(() => {
  const used = new Set()
  const groups = []
  for (const player of availablePlayers.value) {
    if (used.has(player.id)) continue
    const couple = state.couples.find((item) => item.a === player.id || item.b === player.id)
    if (couple) {
      const mateId = couple.a === player.id ? couple.b : couple.a
      const mate = availablePlayers.value.find((item) => item.id === mateId)
      if (mate) {
        groups.push({ ids: [player.id, mate.id], name: `${player.name} + ${mate.name}`, level: player.level, coupon: player.coupon && mate.coupon, games: player.games + mate.games })
        used.add(player.id)
        used.add(mate.id)
        continue
      }
      continue
    }
    groups.push({ ids: [player.id], name: player.name, level: player.level, coupon: player.coupon, games: player.games })
    used.add(player.id)
  }
  return groups.sort((a, b) => a.games - b.games)
})
const randomEligibleGroups = computed(() => couponGroups.value.filter((group) => group.coupon))

const dashboardCards = computed(() => [
  { label: 'ผู้เล่นวันนี้', value: `${activePlayerCount.value}${t(' คน', ' players')}`, icon: Users },
  { label: 'จำนวนแมตช์ที่บันทึก', value: `${totalRecordedMatches.value}${t(' เกม', ' games')}`, icon: ClipboardList },
  { label: 'รวมการลงเล่น', value: `${totalPlays.value}${t(' ครั้ง', ' appearances')}`, icon: Medal },
  { label: 'เฉลี่ยเกมต่อคน', value: averageGames.value.toFixed(2), icon: BarChart3 },
  { label: 'ลงน้อยสุด', value: `${minGames.value}${t(' เกม', ' games')}`, icon: Clock3 },
  { label: 'ลงมากสุด', value: `${maxGames.value}${t(' เกม', ' games')}`, icon: Activity },
  { label: 'ใช้ลูกแบดที่เบิก', value: `${totalShuttles.value}${t(' ลูก', ' shuttles')}`, icon: RefreshCw },
  ...(isLiveShare.value ? [{ label: 'ค่าคอร์ด/ค่าสนาม', value: money(liveShareCourtCost.value), icon: Coins }] : []),
  { label: 'รายรับรวม', value: money(totalRevenue.value), icon: CreditCard }
])

function matchPlayers(match) {
  return [...new Set([match.a1, match.a2, match.b1, match.b2].map(Number).filter((id) => id > 0))]
}

function pairingPatternForMatch(match) {
  const players = matchPlayers(match)
  if (players.length === 2 && Number(match.a1) > 0 && !Number(match.a2) && Number(match.b1) > 0 && !Number(match.b2)) return 'one_one'
  if (players.length !== 4) return 'legacy_unknown'
  const teamByPlayer = new Map([
    [Number(match.a1), 0], [Number(match.a2), 0], [Number(match.b1), 1], [Number(match.b2), 1]
  ])
  let pairCount = 0
  for (const couple of state.couples || []) {
    if (!teamByPlayer.has(Number(couple.a)) || !teamByPlayer.has(Number(couple.b))) continue
    if (teamByPlayer.get(Number(couple.a)) !== teamByPlayer.get(Number(couple.b))) return 'legacy_unknown'
    pairCount += 1
  }
  return ['four_singles', 'pair_two_singles', 'pair_pair'][pairCount] || 'legacy_unknown'
}

function manualPairingPatternForMatch(match) {
  const players = matchPlayers(match)
  if (players.length === 2 && Number(match.a1) > 0 && !Number(match.a2) && Number(match.b1) > 0 && !Number(match.b2)) return 'one_one'
  if (players.length === 4 && Number(match.a1) > 0 && Number(match.a2) > 0 && Number(match.b1) > 0 && Number(match.b2) > 0) return 'manual_four'
  return 'legacy_unknown'
}

function normalizedHours(hours = []) {
  return [...new Set((hours || []).map((hour) => Number(hour)).filter((hour) => Number.isInteger(hour) && hour > 0))].sort((a, b) => a - b)
}

function playerLiveShareHours(playerId) {
  return normalizedHours(state.liveShare?.playerHours?.[String(playerId)] || []).length
}

function liveShareActiveHoursList() {
  const hours = new Set()
  for (const item of Object.values(state.liveShare?.courtHours || {})) {
    normalizedHours(item).forEach((hour) => hours.add(hour))
  }
  for (const item of Object.values(state.liveShare?.playerHours || {})) {
    normalizedHours(item).forEach((hour) => hours.add(hour))
  }
  for (const [hour, quantity] of Object.entries(state.liveShare?.shuttleHours || {})) {
    if (Number(quantity || 0) > 0) hours.add(Number(hour))
  }
  return [...hours].sort((a, b) => a - b)
}

function liveShareCourtCountForHour(hour) {
  return Object.values(state.liveShare?.courtHours || {}).filter((hours) => normalizedHours(hours).includes(hour)).length
}

function liveSharePlayerCountForHour(hour) {
  return activePlayers.value.filter((player) => normalizedHours(state.liveShare?.playerHours?.[String(player.id)] || []).includes(hour)).length
}

function liveShareHourlyPlayerCost(player) {
  const activeHours = liveShareActiveHoursList()
  if (!activeHours.length) return 0
  return normalizedHours(state.liveShare?.playerHours?.[String(player.id)] || []).reduce((sum, hour) => {
    const playerCount = liveSharePlayerCountForHour(hour)
    if (!playerCount) return sum
    const hourCourtCost = liveShareCourtCountForHour(hour) * Number(state.settings.courtFeePerHour || 0)
    const hourShuttleCost = Math.max(0, Number(state.liveShare?.shuttleHours?.[String(hour)] || 0)) * Number(state.settings.shuttleFee || 0)
    const numerator = (hourCourtCost + hourShuttleCost) * activeHours.length + liveShareSessionCost.value
    const denominator = activeHours.length * playerCount
    return sum + Math.ceil(numerator / denominator)
  }, 0)
}

function playerCost(player) {
  if (share.isPublic && state.sharedPlayerCosts && Object.prototype.hasOwnProperty.call(state.sharedPlayerCosts, player.id)) return Number(state.sharedPlayerCosts[player.id]) / 100
  if (auth.compact && state.session.id !== 'demo-session' && state.playerCosts && Object.prototype.hasOwnProperty.call(state.playerCosts, player.id)) return Number(state.playerCosts[player.id]) / 100
  if (isLiveShare.value) {
    return liveShareHourlyPlayerCost(player)
  }
  return playerEntryFee(player) + playerShuttleCost(player.id) + sessionFeeShare.value
}

function playerEntryFee(player) {
  if (player?.memberTypeId && state.settings.memberEntryFees?.[player.memberTypeId] !== undefined) {
    return Math.max(0, Number(state.settings.memberEntryFees[player.memberTypeId]) || 0)
  }
  return Number(player?.clubMember ? state.settings.clubEntryFee : state.settings.entryFee) || 0
}

function playerSettledCost(player) {
  const fullCost = playerCost(player)
  const stored = Math.max(0, Number(player?.settledAmountSatang || 0)) / 100
  return Math.min(fullCost, stored || (player?.paid ? fullCost : 0))
}

function playerOutstandingCost(player) {
  const matchOutstanding = Math.max(0, playerCost(player) - playerSettledCost(player))
  const syncedCombinedOutstanding = Math.max(0, Number(player?.billingTotalSatang || 0)) / 100
  return Math.max(matchOutstanding, syncedCombinedOutstanding)
}

function activeShuttleBrands() {
  return (state.settings.shuttleBrands || []).filter((brand) => brand.active)
}

function defaultShuttleBrand() {
  return activeShuttleBrands()[0] || state.settings.shuttleBrands?.[0] || { id: 'default', name: 'ลูกแบดทั่วไป', price: Number(state.settings.shuttleFee || 0), priceSatang: Math.round(Number(state.settings.shuttleFee || 0) * 100), active: true }
}

function shuttleBrandById(brandId) {
  return (state.settings.shuttleBrands || []).find((brand) => brand.id === brandId) || defaultShuttleBrand()
}

function shuttleBrandName(brandId) {
  return shuttleBrandById(brandId).name || 'ลูกแบด'
}

function normalizeMatchShuttleItems(match) {
  if (!match) return []
  if (!Array.isArray(match.shuttleSequenceItems)) {
    match.shuttleSequenceItems = []
  }
  if (!match.shuttleSequenceItems.length && match.shuttleSequence) {
    match.shuttleSequenceItems = shuttleSequenceNumbers(match.shuttleSequence).map((number) => ({ brandId: 'default', number }))
  }
  return match.shuttleSequenceItems
}

function matchShuttleItems(match) {
  return normalizeMatchShuttleItems(match)
}

function matchShuttleSummary(match) {
  const counts = new Map()
  for (const item of matchShuttleItems(match)) {
    const name = item.productName || shuttleBrandName(item.brandId)
    counts.set(name, (counts.get(name) || 0) + 1)
  }
  return Array.from(counts.entries()).map(([name, count]) => `${name} ${count}`).join(' · ')
}

function matchShuttleSequenceText(match) {
  return matchShuttleItems(match).map((item) => `${shuttleBrandName(item.brandId)} #${item.number}`).join(', ') || match?.shuttleSequence || '-'
}

function playerShuttleCost(playerId) {
  let totalSatang = 0
  for (const match of [...state.live, ...state.history]) {
    const players = matchPlayers(match)
    const position = players.indexOf(Number(playerId))
    if (position < 0) continue
    if (isCancelledMatch(match) && match.shuttleReturned) continue
    const items = matchShuttleItems(match)
    const legacy = match.shuttlePricingMode !== 'split_per_match'
    const priceSatangFor = (item) => {
      if (item?.priceSource) return Number(item.unitPriceSatang || 0)
      if (!legacy) return Number(shuttleBrandById(item.brandId).priceSatang ?? Math.round(Number(shuttleBrandById(item.brandId).price || 0) * 100))
      const snapshot = (match.shuttlePriceSnapshot || []).find((brand) => brand.id === item.brandId)
      return Number(snapshot?.priceSatang ?? Math.round(Number(snapshot?.price ?? match.legacyShuttleFee ?? shuttleBrandById(item.brandId).price ?? 0) * 100))
    }
    let matchSatang = 0
    if (items.length) {
      matchSatang = items.reduce((sum, item) => sum + priceSatangFor(item), 0)
    } else {
      const fallbackPrice = legacy ? Number(match.legacyShuttleFee ?? state.settings.shuttleFee ?? 0) : Number(state.settings.shuttleFee || 0)
      matchSatang = Number(match.shuttles || 0) * fallbackPrice * 100
    }
    if (legacy || players.length === 0) {
      totalSatang += matchSatang
    } else {
      totalSatang += Math.floor(matchSatang / players.length) + (position < (matchSatang % players.length) ? 1 : 0)
    }
  }
  return totalSatang / 100
}

const sessionFeeShare = computed(() => {
  if (!activePlayerCount.value || !state.settings.sessionFee) return 0
  return Math.ceil(Number(state.settings.sessionFee || 0) / activePlayerCount.value)
})

function money(value) {
  const hasSatang = Math.round(Number(value || 0) * 100) % 100 !== 0
  return new Intl.NumberFormat(language.value === 'en' ? 'en-US' : 'th-TH', { style: 'currency', currency: 'THB', minimumFractionDigits: hasSatang ? 2 : 0, maximumFractionDigits: 2 }).format(value)
}

function coinReasonText(item) {
  if (item.reason === 'create_session') return 'ใช้สร้าง session'
  if (item.reason === 'session_refund') return 'คืน Coin จากการลบ Session'
  if (item.reason === 'coin_purchase') return 'ซื้อ coin'
  if (item.reason === 'manual_adjustment' && item.delta > 0) return 'เติม coin โดยแอดมิน'
  if (item.reason === 'manual_adjustment' && item.delta < 0) return 'หัก coin โดยแอดมิน'
  return item.reason || 'รายการ coin'
}

function requestBuyCoin() {
  openCoinModal()
}

function coinOrderStatusText(status) {
  if (status === 'approved') return 'อนุมัติแล้ว'
  if (status === 'rejected') return 'ไม่อนุมัติ'
  return 'รอตรวจสอบ'
}

function coinOrderStatusClass(status) {
  if (status === 'approved') return 'bg-court-500/10 text-court-700 dark:text-court-300'
  if (status === 'rejected') return 'bg-red-50 text-red-700 dark:bg-red-950/40 dark:text-red-200'
  return 'bg-amber-100 text-amber-800 dark:bg-amber-950/40 dark:text-amber-300'
}

function selectedCoinPackage() {
  return auth.coinPackages.find((item) => item.id === forms.coinSelectedPackageId) || auth.coinPackages[0] || null
}

function selectedSubscriptionPackage() {
  return auth.subscriptionPackages.find((item) => item.id === forms.subscriptionSelectedPackageId) || auth.subscriptionPackages[0] || null
}

function selectedShopPackage() {
  return forms.coinShopTab === 'subscription' ? selectedSubscriptionPackage() : selectedCoinPackage()
}

const canSubmitShopOrder = computed(() => {
  if (forms.coinOrderSubmitting) return false
  if (forms.coinShopTab === 'subscription' && !auth.subscriptionEligibility?.canPurchase) return false
  return Boolean(selectedShopPackage()?.id && forms.coinSlipImage && coinPaymentQrReady.value)
})

const coinPaymentQrReady = computed(() => Boolean(forms.coinPaymentQrDataUrl || auth.coinPaymentQrImage))
const selectedPromptPayPayload = computed(() => forms.coinShopTab === 'subscription'
  ? auth.subscriptionPromptPayPayloads?.[forms.subscriptionSelectedPackageId] || ''
  : auth.promptPayPayloads?.[forms.coinSelectedPackageId] || '')

async function refreshCoinPaymentQr() {
  const payload = selectedPromptPayPayload.value
  if (payload) {
    try {
      const QRCode = (await import('qrcode')).default
      forms.coinPaymentQrDataUrl = await QRCode.toDataURL(payload, {
        margin: 1,
        width: 256,
        color: { dark: '#1c1917', light: '#ffffff' }
      })
      return
    } catch {
      forms.coinPaymentQrDataUrl = ''
    }
  }
  forms.coinPaymentQrDataUrl = ''
}

watch(
  () => [forms.coinShopTab, forms.coinSelectedPackageId, forms.subscriptionSelectedPackageId, auth.promptPayPayloads, auth.subscriptionPromptPayPayloads],
  () => {
    refreshCoinPaymentQr()
  },
  { deep: true }
)

async function handleCoinSlipFile(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  forms.coinSlipImage = ''
  const body = new FormData()
  body.append('file', file)
  try {
    const uploaded = await api('/api/media/stage?kind=coin_slip', { method: 'POST', body })
    forms.coinSlipImage = uploaded.url
  } catch (error) {
    showToast(error.message || 'บันทึกสลิปไม่สำเร็จ')
  }
}

async function handleBackofficeQrFile(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  const body = new FormData()
  body.append('file', file)
  try {
    const uploaded = await api('/api/media/stage?kind=coin_qr', { method: 'POST', body })
    forms.backofficeCoinPaymentQrImage = uploaded.url
  } catch (error) {
    showToast(error.message || 'บันทึกรูป QR ไม่สำเร็จ')
  }
}

async function createSession() {
  try {
    const response = await fetch(`${apiUrl}/api/sessions`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: forms.newSessionName })
    })
    if (!response.ok) throw new Error('backend unavailable')
    const session = await response.json()
    state.session = { ...session, unlocked: false }
  } catch {
    state.session = {
      id: crypto.randomUUID(),
      name: forms.newSessionName || 'แบดวันนี้',
      adminPasscode: `LM-${Math.floor(1000 + Math.random() * 9000)}`,
      unlocked: false
    }
  }
  forms.createdPasscode = state.session.adminPasscode
  forms.passcodeInput = ''
  forms.loginError = ''
}

function unlockDashboard() {
  state.session.unlocked = forms.passcodeInput === state.session.adminPasscode
  if (state.session.unlocked) {
    forms.loginError = ''
    state.tab = 'dashboard'
    return
  }
  forms.loginError = t('Passcode ไม่ถูกต้อง', 'Incorrect passcode')
}

function addPlayer() {
  const name = forms.newPlayerName.trim()
  if (!name) return
  const id = Math.max(...state.players.map((player) => player.id), 0) + 1
  const memberTypeId = forms.newPlayerMemberTypeId || state.memberTypes.find((item) => item.code === 'general')?.id || ''
  state.players.push({ id, name, games: 0, wins: 0, draws: 0, losses: 0, shuttles: 0, paid: false, active: true, level: state.settings.levels[0] || 'กลาง', coupon: false, clubMember: state.memberTypes.find((item) => item.id === memberTypeId)?.code === 'club', memberTypeId, waitStartedAt: new Date().toISOString() })
  forms.newPlayerName = ''
  forms.newPlayerClubMember = false
}

function renamePlayer(player, name) {
  const nextName = name.trim()
  if (!nextName) return
  player.name = nextName
}

function deletePlayer(player) {
  const reasons = playerDeleteBlockReasons(player.id)
  if (reasons.length) {
    throw new Error(`${t('ลบไม่ได้: ', 'Cannot delete: ')}${reasons.join(', ')}`)
  }
  state.players = state.players.filter((item) => item.id !== player.id)
}

function playerReferenced(playerId) {
  return playerDeleteBlockReasons(playerId).length > 0
}

function playerDeleteBlockReasons(playerId) {
  const reasons = []
  if (state.couples.some((couple) => couple.a === playerId || couple.b === playerId)) reasons.push('มีคู่จับ')
  if (state.pending.some((match) => matchPlayers(match).includes(playerId))) reasons.push('อยู่ในรายการจับคู่')
  if (state.queue.some((match) => matchPlayers(match).includes(playerId))) reasons.push('รอคิว')
  if (state.live.some((match) => matchPlayers(match).includes(playerId))) reasons.push('กำลังแข่ง')
  if ((auth.compact && state.historyPlayers?.[playerId]) || state.history.some((match) => matchPlayers(match).includes(playerId))) reasons.push('มีประวัติ')
  return reasons
}

function togglePayment(player) {
  player.paid = !player.paid
  if (player.paid) {
    player.coupon = false
    state.couples = state.couples.filter((couple) => couple.a !== player.id && couple.b !== player.id)
  }
}

function normalizeSessionDefaults(input = {}) {
  const base = defaultSessionSettingsTemplate()
  const next = {
    ...base,
    ...input,
    courtNames: Array.isArray(input.courtNames) ? input.courtNames.map((name) => String(name || '').trim()).filter(Boolean) : base.courtNames,
    levels: Array.isArray(input.levels) ? input.levels.map((name) => String(name || '').trim()).filter(Boolean) : base.levels,
    shuttleBrands: Array.isArray(input.shuttleBrands) ? input.shuttleBrands.map((brand) => ({
      id: String(brand.id || brand.name || `brand-${Date.now()}`).trim() || `brand-${Date.now()}`,
      name: String(brand.name || '').trim(),
	  price: Math.max(0, Number(brand.price || 0)),
	  priceSatang: brand.priceSatang == null ? Math.round(Math.max(0, Number(brand.price || 0)) * 100) : Math.max(0, Number(brand.priceSatang || 0)),
	  active: Boolean(brand.active),
	  posProductId: String(brand.posProductId || '')
    })).filter((brand) => brand.name) : base.shuttleBrands,
    dashboardAnnouncements: Array.isArray(input.dashboardAnnouncements)
      ? input.dashboardAnnouncements.map((item) => String(item || '').trim()).filter(Boolean).slice(0, 5)
      : [],
    memberEntryFees: input.memberEntryFees && typeof input.memberEntryFees === 'object' ? { ...input.memberEntryFees } : {}
  }
  next.entryFee = Math.max(0, Number(next.entryFee || 0))
  next.clubEntryFee = Math.max(0, Number(next.clubEntryFee || next.entryFee || 0))
  for (const [id, fee] of Object.entries(next.memberEntryFees)) next.memberEntryFees[id] = Math.max(0, Number(fee) || 0)
  next.courtFeePerHour = Math.max(0, Number(next.courtFeePerHour || 0))
  if (!next.courtNames.length) next.courtNames = [...base.courtNames]
  if (!next.levels.length) next.levels = [...base.levels]
  if (!next.shuttleBrands.length) next.shuttleBrands = [...base.shuttleBrands]
  if (!next.shuttleBrands.some((brand) => brand.active)) next.shuttleBrands[0].active = true
  next.shuttleFee = Number(next.shuttleBrands[0]?.price || next.shuttleFee || 0)
  next.courtCount = next.courtNames.length
  if (!String(next.announcementTemplate || '').trim()) next.announcementTemplate = defaultAnnouncementTemplate
  return next
}

function randomMatch() {
  const usedThisRun = new Set()
  while (true) {
    const candidates = randomEligibleGroups.value.filter((group) => group.ids.every((id) => !usedThisRun.has(id)))
    const { selected, level } = pickRandomMatch(candidates)
    if (selected.length < 4) return

    const teams = arrangeTeamsByTeammateHistory(selected, state.couples, state.history)

    const pendingMatch = {
      id: nextPendingId(),
      court: '-',
      level,
      a1: teams[0],
      a2: teams[1],
      b1: teams[2],
      b2: teams[3],
      shuttlePricingMode: 'split_per_match'
    }
    pendingMatch.pairingPattern = pairingPatternForMatch(pendingMatch)
    state.pending.push(pendingMatch)
    for (const id of selected) usedThisRun.add(id)
  }
}

function pickRandomMatch(groups) {
  if (state.settings.randomPriority === 'games') return pickRandomMatchByGames(groups)
  return pickRandomMatchByLevel(groups)
}

function pickRandomMatchByLevel(groups) {
  for (const level of state.settings.levels) {
    const selected = pickFourGroups(groups.filter((group) => group.level === level))
    if (selected.length === 4) return { selected, level }
  }
  if (state.settings.allowCrossLevel) {
    for (const level of state.settings.levels) {
      for (const poolLevels of adjacentLevelWindows(level)) {
        const selected = pickFourGroups(groups.filter((group) => poolLevels.includes(group.level)))
        if (selected.length === 4) return { selected, level }
      }
    }
  }
  return { selected: [], level: '' }
}

function pickRandomMatchByGames(groups) {
  const sameLevel = bestMatchForLevels(groups, state.settings.levels)
  if (sameLevel.selected.length === 4) return sameLevel
  if (!state.settings.allowCrossLevel) return { selected: [], level: '' }

  let best = { selected: [], level: '', games: Number.POSITIVE_INFINITY }
  for (const level of state.settings.levels) {
    for (const poolLevels of adjacentLevelWindows(level)) {
      const pool = groups.filter((group) => poolLevels.includes(group.level))
      const selected = pickFourGroups(pool)
      if (selected.length === 4) {
        const games = selectedGroupGames(pool, selected)
        if (games < best.games) best = { selected, level, games }
      }
    }
  }
  return best.selected.length === 4 ? best : { selected: [], level: '' }
}

function bestMatchForLevels(groups, levels) {
  let best = { selected: [], level: '', games: Number.POSITIVE_INFINITY }
  for (const level of levels) {
    const pool = groups.filter((group) => group.level === level)
    const selected = pickFourGroups(pool)
    if (selected.length === 4) {
      const games = selectedGroupGames(pool, selected)
      if (games < best.games) best = { selected, level, games }
    }
  }
  return best.selected.length === 4 ? best : { selected: [], level: '' }
}

function selectedGroupGames(groups, selected) {
  const selectedSet = new Set(selected)
  return groups.reduce((sum, group) => (
    group.ids.some((id) => selectedSet.has(id)) ? sum + group.games : sum
  ), 0)
}

function adjacentLevelWindows(level) {
  const index = state.settings.levels.indexOf(level)
  if (index < 0) return []
  return [
    index > 0 ? [level, state.settings.levels[index - 1]] : null,
    index < state.settings.levels.length - 1 ? [level, state.settings.levels[index + 1]] : null
  ].filter(Boolean)
}

function pickFourGroups(groups) {
  return pickFourGroupsFrom(groups, 0, [])
}

function pickFourGroupsFrom(groups, index, selected) {
  if (selected.length === 4) return selected
  if (selected.length > 4 || index >= groups.length) return selected
  const group = groups[index]
  if (selected.length + group.ids.length <= 4) {
    const withGroup = pickFourGroupsFrom(groups, index + 1, [...selected, ...group.ids])
    if (withGroup.length === 4) return withGroup
  }
  return pickFourGroupsFrom(groups, index + 1, selected)
}

function startMatch(match, court = '', brandId = defaultShuttleBrand().id) {
  if (!court) return
  const conflicts = matchPlayers(match).filter((id) => livePlayerIds.value.has(id)).map((id) => playerName(id))
  if (conflicts.length) throw new Error(`${t('ยังเริ่มเกมไม่ได้: ', 'Cannot start yet: ')}${conflicts.join(', ')}${t(' กำลังเล่นอยู่', ' still playing')}`)
  state.queue = state.queue.filter((item) => item.id !== match.id)
  const started = { ...match, court, shuttles: 0, shuttleSequence: '', shuttleSequenceItems: [], status: 'กำลังเล่น', startedAt: currentTime() }
  if (state.settings.startMatchWithShuttle) {
    const number = nextShuttleNumber(brandId)
    started.shuttles = 1
    started.shuttleSequenceItems.push({ brandId, number })
    started.shuttleSequence = appendShuttleNumber(started.shuttleSequence, number)
  }
  for (const id of matchPlayers(match)) {
    const player = playerById(id)
    if (player) player.waitStartedAt = ''
  }
  state.live.push(started)
  state.tab = 'liveboard'
}

function confirmPendingMatch(match) {
  state.pending = state.pending.filter((item) => item.id !== match.id)
  state.queue.push({ ...match, id: nextGameId(), court: '-' })
}

function cancelPendingMatch(match) {
  state.pending = state.pending.filter((item) => item.id !== match.id)
}

function cancelQueuedMatch(match) {
  state.queue = state.queue.filter((item) => item.id !== match.id)
  delete forms.matchCourts[match.id]
}

function adjustShuttle(match, delta, brandId = defaultShuttleBrand().id) {
  if (delta <= 0) return
  for (let index = 0; index < delta; index += 1) {
    const nextNumber = nextShuttleNumber(brandId)
    match.shuttles += 1
    normalizeMatchShuttleItems(match).push({ brandId, number: nextNumber })
    match.shuttleSequence = appendShuttleNumber(match.shuttleSequence || '', nextNumber)
  }
}

function createManualMatch(match) {
  const slots = [match.a1, match.a2, match.b1, match.b2].map(Number)
  const ids = slots.filter((id) => id > 0)
  if (!slots[0] || !slots[2]) throw new Error('กรุณาเลือกผู้เล่น A1 และ B1')
  if (Boolean(slots[1]) !== Boolean(slots[3])) throw new Error('จัดทีมได้เฉพาะ 1 ต่อ 1 หรือ 2 ต่อ 2 เท่านั้น')
  if (new Set(ids).size !== ids.length) {
    throw new Error('ผู้เล่นในทีมต้องไม่ซ้ำกัน')
  }
  const availableIds = new Set(availablePlayers.value.map((player) => player.id))
  if (ids.some((id) => !availableIds.has(id))) {
    throw new Error('มีผู้เล่นที่ไม่ว่างหรือไม่สามารถจัดทีมได้')
  }
  const teamByPlayer = new Map([
    [slots[0], 0], [slots[1], 0], [slots[2], 1], [slots[3], 1]
  ].filter(([id]) => id > 0))
  for (const couple of state.couples) {
    const hasA = teamByPlayer.has(couple.a)
    const hasB = teamByPlayer.has(couple.b)
    if (hasA !== hasB) throw new Error('คู่ที่กำหนดไว้ต้องถูกเลือกมาด้วยกัน')
    if (hasA && teamByPlayer.get(couple.a) !== teamByPlayer.get(couple.b)) {
      throw new Error('คู่ที่กำหนดไว้ต้องอยู่ทีมเดียวกัน')
    }
  }
  const level = state.settings.levels.includes(match.level) ? match.level : state.settings.levels[0]
  if (!level) throw new Error('กรุณาเลือกระดับมือที่ถูกต้อง')
  const pendingMatch = {
    id: nextPendingId(),
    court: '-',
    level,
    a1: slots[0],
    a2: slots[1] || 0,
    b1: slots[2],
    b2: slots[3] || 0,
    shuttlePricingMode: 'split_per_match'
  }
  pendingMatch.pairingPattern = manualPairingPatternForMatch(pendingMatch)
  state.pending.push(pendingMatch)
}

function closeLive(match, cancelled = false, note = '', shuttleReturned = false, scores = []) {
  selectedLiveId.value = match.id
  const ended = {
    ...match,
    endedAt: currentTime(),
    winner: cancelled ? '' : forms.finishWinner,
    scores: cancelled ? [] : scores,
    shuttleSequence: match.shuttleSequence || '',
    shuttleSequenceItems: matchShuttleItems(match),
    shuttleReturned: cancelled && shuttleReturned && match.shuttles > 0 && Boolean(match.shuttleSequence),
    status: cancelled ? 'cancelled' : 'finished',
    note: note || forms.finishNote || (cancelled ? 'ยกเลิกการแข่งขัน' : 'จบการแข่งขัน')
  }
  if (ended.shuttleReturned) {
    const latest = matchShuttleItems(ended).at(-1)
    if (latest) {
      ended.returnedShuttleBrandId = latest.brandId
      ended.returnedShuttleNumber = latest.number
      if (!state.returnedShuttles.some((item) => (item.brandId || 'default') === latest.brandId && item.number === latest.number)) {
        state.returnedShuttles.push({ brandId: latest.brandId, number: latest.number })
      }
    }
  }
  state.history.unshift(ended)
  const waitStartedAt = new Date().toISOString()
  for (const id of matchPlayers(match)) {
    const player = playerById(id)
    if (player) player.waitStartedAt = waitStartedAt
    if (player && (!cancelled || !ended.shuttleReturned)) {
      player.shuttles += match.shuttles
      if (cancelled) continue
      player.games += 1
      if (state.settings.resetPlayersAfterFinish) {
        const hasFutureMatch = [...state.pending, ...state.queue].some((futureMatch) => matchPlayers(futureMatch).includes(id))
        if (!player.libero || !hasFutureMatch) player.coupon = false
      }
      const won = (ended.winner === 'A' && (id === match.a1 || id === match.a2)) || (ended.winner === 'B' && (id === match.b1 || id === match.b2))
      if (won) player.wins = (player.wins || 0) + 1
      else if (ended.winner === 'draw') player.draws = (player.draws || 0) + 1
      else if (ended.winner && ended.winner !== 'draw') player.losses = (player.losses || 0) + 1
    }
  }
  state.live = state.live.filter((item) => item.id !== match.id)
  forms.finishNote = ''
  selectedLiveId.value = null
}

function updateHistoryWinner(match, winner) {
  const normalizedWinner = ['A', 'B', 'draw'].includes(winner) ? winner : ''
  if (isCancelledMatch(match)) return
  applyResultStats(match, match.winner, -1)
  match.winner = normalizedWinner
  applyResultStats(match, normalizedWinner, 1)
}

function applyResultStats(match, winner, delta) {
  if (!['A', 'B', 'draw'].includes(winner)) return
  for (const id of matchPlayers(match)) {
    const player = playerById(id)
    if (!player) continue
    if (winner === 'draw') {
      player.draws = Math.max(0, (player.draws || 0) + delta)
      continue
    }
    const won = (winner === 'A' && (id === match.a1 || id === match.a2)) || (winner === 'B' && (id === match.b1 || id === match.b2))
    if (won) player.wins = Math.max(0, (player.wins || 0) + delta)
    else player.losses = Math.max(0, (player.losses || 0) + delta)
  }
}

function isCancelledMatch(match) {
  return match.status === 'cancelled'
}

function requestFinishMatch(match) {
  if (!ensureSessionActive()) return
  ui.finishMatch = match
  forms.finishNote = ''
  forms.finishWinner = ''
  forms.finishScores = emptyMatchScores()
  forms.finishScoreError = ''
  ui.showFinishModal = true
}

function confirmFinishMatch() {
  if (!ui.finishMatch) return
  const result = validateMatchScores(forms.finishScores)
  forms.finishScoreError = result.error
  if (result.error) return
  if (result.scores.length) forms.finishWinner = result.winner
  closeLive(ui.finishMatch, false, forms.finishNote, false, result.scores)
  ui.finishMatch = null
  forms.finishNote = ''
  forms.finishWinner = ''
  forms.finishScores = emptyMatchScores()
  forms.finishScoreError = ''
  ui.showFinishModal = false
}

function requestCancelMatch(match) {
  if (!ensureSessionActive()) return
  ui.cancelMatch = match
  forms.cancelNote = ''
  forms.cancelShuttleReturned = false
  ui.showCancelModal = true
}

function requestAddShuttle(match) {
  if (!ensureSessionActive()) return
  ui.shuttleMatch = match
  forms.addShuttleBrandId = latestShuttleBrandId(match) || defaultShuttleBrand().id
  ui.showShuttleModal = true
}

let activeSpeechUtterances = []
let activeAnnouncementAudio = null
let activeAnnouncementAudioStop = null
let announcementRunId = 0
let lastCloudTTSNoticeCode = ''
const announcementAudioCache = createAnnouncementAudioCache(fetchCloudAnnouncementBlob)
const dashboardAnnouncementAudioCache = createAnnouncementAudioCache(fetchDashboardAnnouncementBlob)

function waitForSpeechVoices(timeoutMs = 2500) {
  if (!('speechSynthesis' in window)) return Promise.resolve([])
  const currentVoices = window.speechSynthesis.getVoices()
  if (currentVoices.length) return Promise.resolve(currentVoices)
  return new Promise((resolve) => {
    let done = false
    const finish = () => {
      if (done) return
      done = true
      window.speechSynthesis.removeEventListener?.('voiceschanged', finish)
      resolve(window.speechSynthesis.getVoices())
    }
    window.speechSynthesis.addEventListener?.('voiceschanged', finish)
    window.speechSynthesis.onvoiceschanged = finish
    window.setTimeout(finish, timeoutMs)
  })
}

function announcementParts(match, court = '') {
  const nameForSlot = (id) => Number(id) > 0 ? playerName(id) : ''
  const values = {
    court,
    สนาม: court,
    a: nameForSlot(match.a1),
    b: nameForSlot(match.a2),
    c: nameForSlot(match.b1),
    d: nameForSlot(match.b2)
  }
  const pauseToken = '__LIVEMATCH_SPEECH_PAUSE__'
  let text = String(state.settings.announcementTemplate || defaultAnnouncementTemplate)
    .replace(/\{\s*pause\s*\}/gi, `\n${pauseToken}\n`)
    .replace(/\{\s*เว้นช่วงพูด\s*\}/g, `\n${pauseToken}\n`)

  for (const [key, value] of Object.entries(values)) {
    text = text.replace(new RegExp(`\\{\\s*${key}\\s*\\}`, 'g'), value)
  }

  return text
    .split(pauseToken)
    .map((part) => part.replace(/\s*\n+\s*/g, ' ').replace(/\s+/g, ' ').trim())
    .filter(Boolean)
}

const defaultBellPath = '/sounds/announcement-bell.mp3'
const queueBellPath = computed(() => state.settings.announcementBellKey
    ? `/api/sessions/${encodeURIComponent(state.session.id)}/announcement-bell`
    : defaultBellPath)
const warmedBells = new Map()
watch(() => [state.tab, state.session.id, state.settings.announcementBellKey], () => {
  warmedBells.clear()
  if (share.isPublic || state.tab !== 'queue' || !state.session.id || typeof Audio === 'undefined') return
  for (const path of new Set([defaultBellPath, queueBellPath.value])) {
    const bell = new Audio(path)
    bell.preload = 'auto'
    warmedBells.set(path, bell)
  }
}, { immediate: true })

async function playAnnouncementChime(source = '') {
  const bellPath = source || queueBellPath.value
  const customBellRequested = bellPath !== defaultBellPath
  const playBell = async (path) => {
    const bell = warmedBells.get(path) || new Audio(path)
    if (bell.error) throw new Error('bell unavailable')
    if (bell.ended) bell.currentTime = 0
    bell.preload = 'auto'
    bell.volume = 0.85
    const playback = playAudioUntilEnded(bell)
    activeAnnouncementAudio = bell
    activeAnnouncementAudioStop = playback.cancel
    try {
      await playback.promise
    } finally {
      if (activeAnnouncementAudio === bell) activeAnnouncementAudio = null
      if (activeAnnouncementAudioStop === playback.cancel) activeAnnouncementAudioStop = null
    }
  }

  try {
    await playBell(bellPath)
    return
  } catch {
    if (customBellRequested) {
      showToast('ไม่พบเสียงกริ่งที่ตั้งไว้ ระบบใช้เสียงเริ่มต้น กรุณาอัปโหลดเสียงใหม่', 'info')
      try {
        await playBell(defaultBellPath)
        return
      } catch {
        // Continue with the generated chime when the bundled sound is blocked too.
      }
    }
  }

  try {
    const AudioContext = window.AudioContext || window.webkitAudioContext
    if (!AudioContext) return
    const audio = new AudioContext()
    if (audio.state === 'suspended') {
      await audio.resume()
    }
    const now = audio.currentTime
    const gain = audio.createGain()
    gain.connect(audio.destination)
    gain.gain.setValueAtTime(0.0001, now)
    gain.gain.exponentialRampToValueAtTime(0.16, now + 0.025)
    gain.gain.exponentialRampToValueAtTime(0.0001, now + 0.48)

    for (const [index, frequency] of [880, 1174.66].entries()) {
      const oscillator = audio.createOscillator()
      oscillator.type = 'sine'
      oscillator.frequency.setValueAtTime(frequency, now + index * 0.12)
      oscillator.connect(gain)
      oscillator.start(now + index * 0.12)
      oscillator.stop(now + index * 0.12 + 0.22)
    }

    await new Promise((resolve) => window.setTimeout(resolve, 560))
    await audio.close()
  } catch {
    // Audio can be blocked on some mobile browsers; speech should still continue.
  }
}

function cloudAnnouncementText(parts) {
  return parts.map((part) => String(part || '').trim()).filter(Boolean).join('\n')
}

async function requestCloudAnnouncementAudio(parts) {
  const text = cloudAnnouncementText(parts)
  if (!text) throw new Error('ไม่มีข้อความสำหรับอ่านออกเสียง')
  return announcementAudioCache.get(text)
}

async function fetchCloudAnnouncementBlob(text) {
	return fetchAnnouncementBlob(`/api/sessions/${state.session.id}/announcement-audio`, text)
}

async function fetchDashboardAnnouncementBlob(text) {
	return fetchAnnouncementBlob('/api/admin/announcement-audio', text)
}

async function fetchAnnouncementBlob(path, text) {
	const csrfToken = document.cookie.split('; ').find((item) => item.startsWith('livematch_csrf='))?.split('=').slice(1).join('=') || ''
  const response = await fetch(`${apiUrl}${path}`, {
    method: 'POST',
    credentials: 'include',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'audio/mpeg, application/json',
      ...(csrfToken ? { 'X-CSRF-Token': decodeURIComponent(csrfToken) } : {})
    },
    body: JSON.stringify({ text })
  })
  if (!response.ok) {
    const payload = await response.json().catch(() => ({}))
    const error = new Error(payload.error || 'ไม่สามารถสร้างเสียง Google ได้')
    error.code = payload.code || 'tts_unavailable'
    throw error
  }
  const blob = await response.blob()
  if (!blob.size) throw new Error('ไฟล์เสียง Google ว่างเปล่า')
  return blob
}

function dashboardAnnouncements() {
  return Array.isArray(auth.defaultSettings?.dashboardAnnouncements) ? auth.defaultSettings.dashboardAnnouncements : []
}

async function openDashboardAnnouncements() {
  if (auth.compact && !await loadMatchDefaults()) return
  dashboardAnnouncementTrigger = document.activeElement
  forms.dashboardAnnouncementStatus = ''
  ui.showDashboardAnnouncementsModal = true
  nextTick(() => dashboardAnnouncementModal.value?.querySelector('button')?.focus())
}

function closeDashboardAnnouncements() {
  announcementRunId++
  stopAnnouncementAudio()
  window.speechSynthesis?.cancel?.()
  forms.dashboardAnnouncementPlayingIndex = -1
  forms.dashboardAnnouncementStatus = ''
  ui.showDashboardAnnouncementsModal = false
  nextTick(() => dashboardAnnouncementTrigger?.focus?.())
}

function stopAnnouncementAudio() {
  if (!activeAnnouncementAudio) return
  const audio = activeAnnouncementAudio
  const stop = activeAnnouncementAudioStop
  activeAnnouncementAudio = null
  activeAnnouncementAudioStop = null
  audio.pause?.()
  audio.removeAttribute?.('src')
  audio.load?.()
  stop?.()
}

function playCloudAnnouncementAudio(url) {
  stopAnnouncementAudio()
  return new Promise((resolve, reject) => {
    const audio = new Audio(url)
    activeAnnouncementAudio = audio
    const finish = () => {
      if (activeAnnouncementAudio === audio) activeAnnouncementAudio = null
      if (activeAnnouncementAudioStop === finish) activeAnnouncementAudioStop = null
      resolve()
    }
    activeAnnouncementAudioStop = finish
    audio.addEventListener('ended', finish, { once: true })
    audio.addEventListener('error', () => {
      if (activeAnnouncementAudio === audio) activeAnnouncementAudio = null
      if (activeAnnouncementAudioStop === finish) activeAnnouncementAudioStop = null
      reject(new Error('ไม่สามารถเล่นไฟล์เสียง Google ได้'))
    }, { once: true })
    audio.play().catch((error) => {
      if (activeAnnouncementAudio === audio) activeAnnouncementAudio = null
      if (activeAnnouncementAudioStop === finish) activeAnnouncementAudioStop = null
      reject(error)
    })
  })
}

function currentThaiSpeechVoice() {
  const voices = window.speechSynthesis.getVoices()
  return voices.find((voice) => voice.lang?.toLowerCase() === 'th-th')
    || voices.find((voice) => voice.lang?.toLowerCase().startsWith('th'))
    || null
}

function resumeSpeechForIOS() {
  window.speechSynthesis.resume?.()
  window.setTimeout(() => window.speechSynthesis.resume?.(), 120)
  window.setTimeout(() => window.speechSynthesis.resume?.(), 450)
}

function primeSpeechForIOS() {
  try {
    const primer = new window.SpeechSynthesisUtterance('.')
    primer.lang = 'th-TH'
    primer.volume = 0
    primer.rate = 1
    activeSpeechUtterances = [primer]
    window.speechSynthesis.speak(primer)
    resumeSpeechForIOS()
  } catch {
    // Some browsers reject silent primer utterances; the real announcement can still try to speak.
  }
}

function speakAnnouncement(parts, thaiVoice = null) {
  return new Promise((resolve) => {
    const pending = new Set()
    const finish = utterance => {
      pending.delete(utterance)
      activeSpeechUtterances = activeSpeechUtterances.filter(item => item !== utterance)
      if (!pending.size) resolve()
    }
    activeSpeechUtterances = parts.map(text => {
      const utterance = new window.SpeechSynthesisUtterance(text)
      utterance.lang = 'th-TH'
      if (thaiVoice) utterance.voice = thaiVoice
      utterance.rate = 0.85
      utterance.pitch = 1
      utterance.onend = utterance.onerror = () => finish(utterance)
      pending.add(utterance)
      return utterance
    })
    if (!pending.size) return resolve()
    for (const utterance of activeSpeechUtterances) window.speechSynthesis.speak(utterance)
    resumeSpeechForIOS()
  })
}

// Publish clicks in order, independently of playback. Starting a match after a
// click must not invalidate the announcement while another court is speaking.
let publishing = Promise.resolve()
let playback = Promise.resolve()
let queueGeneration = 0
let cancelActiveCall
function cancelQueueAudio() {
  queueGeneration++
  announcementRunId++
  cancelActiveCall?.()
  stopAnnouncementAudio()
  if (activeSpeechUtterances.length) window.speechSynthesis?.cancel?.()
}
watch(() => state.session.id, (current, previous) => {
  if (previous && previous !== current) cancelQueueAudio()
})
const delayCall = ms => new Promise(resolve => window.setTimeout(resolve, ms))
function announceQueuedMatch(match, court = '') {
  if (!court) return
  const sessionId = state.session.id
  const path = `/api/sessions/${sessionId}`
  const generation = queueGeneration
  const cancelled = () => generation !== queueGeneration || state.session.id !== sessionId
  const parts = announcementParts(match, court)
  const wait = state.settings.matchStartAnimationEnabled !== false
  const failed = error => showToast(error.message || 'ส่งอนิเมชันไปยังหน้าคิวไม่สำเร็จ')
  publishing = publishing.then(async () => {
    if (cancelled()) return
    const { queueAnnouncement: call } = await api(`${path}/queue/${match.id}/announce`, {
      method: 'POST', body: JSON.stringify({ court, synced: true })
    })
    if (!call?.sequence || cancelled()) return
    const cloud = requestCloudAnnouncementAudio(parts)
      .then(url => ({ url })).catch(error => ({ error }))
    playback = playback.then(async () => {
      if (cancelled()) return
      const control = action => api(path + '/queue-playback', {
        method: 'POST', body: JSON.stringify({ sequence: call.sequence, action, wait })
      })
      if (call.synced) {
        const deadline = Date.now() + 180000
        while ((await control('play')).busy) {
          if (cancelled()) return
          if (Date.now() > deadline) throw new Error('คิวประกาศหมดเวลา')
          await delayCall(350)
        }
      }
      const started = Date.now()
      let timeout
      try {
        if (cancelled()) return
        const watchdog = new Promise(resolve => {
          cancelActiveCall = resolve
          timeout = window.setTimeout(() => {
            announcementRunId++
            stopAnnouncementAudio()
            window.speechSynthesis?.cancel?.()
            resolve()
          }, 150000)
        })
        await Promise.race([playQueueAudio(parts, cloud), watchdog])
      } finally {
        window.clearTimeout(timeout)
        cancelActiveCall = null
        if (wait && !cancelled()) await delayCall(Math.max(0, started + 5000 - Date.now()))
        if (call.synced) {
          try { await control('finish') }
          catch (error) {
            if (error.status || cancelled()) throw error
            await delayCall(250)
            await control('finish')
          }
        }
        if (wait && !cancelled()) await delayCall(450)
      }
    }).catch(failed)
  }).catch(failed)
  return publishing
}

async function playQueueAudio(parts, cloudResultPromise) {
  const hasDeviceSpeech = 'speechSynthesis' in window && typeof window.SpeechSynthesisUtterance === 'function'
  const runId = ++announcementRunId
  stopAnnouncementAudio()
  if (hasDeviceSpeech) {
    window.speechSynthesis.cancel()
    primeSpeechForIOS()
  }
  await playAnnouncementChime()
  if (runId !== announcementRunId) return
  const cloudResult = await cloudResultPromise
  if (runId !== announcementRunId) return
  if (cloudResult.url) {
    try {
      await playCloudAnnouncementAudio(cloudResult.url)
      return
    } catch {
      // If MP3 playback is blocked, continue with the device speech fallback.
    }
  } else if (cloudResult.error?.code && cloudResult.error.code !== 'tts_disabled' && lastCloudTTSNoticeCode !== cloudResult.error.code) {
    lastCloudTTSNoticeCode = cloudResult.error.code
    showToast(cloudResult.error.message, 'info')
  }

  if (!hasDeviceSpeech) {
    showToast('Google TTS ใช้งานไม่ได้ และอุปกรณ์นี้ไม่รองรับเสียงสำรอง')
    return
  }
  if (!currentThaiSpeechVoice()) await waitForSpeechVoices(900)
  if (runId !== announcementRunId) return
  const voice = currentThaiSpeechVoice()
  if (!voice) showToast('ไม่พบเสียงภาษาไทยในอุปกรณ์นี้ จะลองอ่านด้วยเสียงเริ่มต้น', 'info')
  await speakAnnouncement(parts, voice)
}

async function announceDashboardAnnouncement(text, index) {
  const announcement = String(text || '').trim()
  if (!announcement || forms.dashboardAnnouncementPlayingIndex === index) return
  const hasDeviceSpeech = 'speechSynthesis' in window && typeof window.SpeechSynthesisUtterance === 'function'
  const runId = ++announcementRunId
  const parts = [announcement]
  forms.dashboardAnnouncementPlayingIndex = index
  forms.dashboardAnnouncementStatus = ''
  const cloudResultPromise = dashboardAnnouncementAudioCache.get(announcement)
    .then((url) => ({ url, error: null }))
    .catch((error) => ({ url: '', error }))
  stopAnnouncementAudio()
  if (hasDeviceSpeech) {
    window.speechSynthesis.cancel()
    primeSpeechForIOS()
  }
  try {
    const bellSource = auth.defaultSettings?.announcementBellKey
      ? `/api/admin/announcement-bell?t=${Date.now()}`
      : '/sounds/announcement-bell.mp3'
    await playAnnouncementChime(bellSource)
    const cloudResult = await cloudResultPromise
    if (runId !== announcementRunId) return
    if (cloudResult.url) {
      try {
        await playCloudAnnouncementAudio(cloudResult.url)
        return
      } catch {
        // Continue with device speech fallback.
      }
    } else if (cloudResult.error?.code && cloudResult.error.code !== 'tts_disabled') {
      forms.dashboardAnnouncementStatus = cloudResult.error.message
    }
    if (!hasDeviceSpeech) {
      forms.dashboardAnnouncementStatus = 'ไม่สามารถอ่านประกาศบนอุปกรณ์นี้ได้'
      return
    }
    const voices = currentThaiSpeechVoice() ? [] : await waitForSpeechVoices(900)
    const thaiVoice = currentThaiSpeechVoice()
      || voices.find((voice) => voice.lang?.toLowerCase() === 'th-th')
      || voices.find((voice) => voice.lang?.toLowerCase().startsWith('th'))
      || null
    speakAnnouncement(parts, thaiVoice)
  } finally {
    if (runId === announcementRunId) forms.dashboardAnnouncementPlayingIndex = -1
  }
}

function latestShuttleNumber(match) {
  return matchShuttleItems(match).at(-1)?.number || shuttleSequenceNumbers(match?.shuttleSequence || '').at(-1) || null
}

function latestShuttleBrandId(match) {
  return matchShuttleItems(match).at(-1)?.brandId || defaultShuttleBrand().id
}

function requestReturnShuttle(match) {
  if (!ensureSessionActive() || Number(match?.shuttles || 0) <= 1) return
  ui.returnShuttleMatch = match
  ui.showReturnShuttleModal = true
}

async function confirmAddShuttle() {
  if (!ui.shuttleMatch) return
  await adjustShuttleApi(ui.shuttleMatch, 1, forms.addShuttleBrandId || latestShuttleBrandId(ui.shuttleMatch) || defaultShuttleBrand().id)
  ui.shuttleMatch = null
  forms.addShuttleBrandId = ''
  ui.showShuttleModal = false
}

async function confirmReturnShuttle() {
  if (!ui.returnShuttleMatch) return
  await returnShuttleApi(ui.returnShuttleMatch)
  ui.returnShuttleMatch = null
  ui.showReturnShuttleModal = false
}

function confirmCancelMatch() {
  if (!ui.cancelMatch) return
  closeLive(ui.cancelMatch, true, forms.cancelNote, forms.cancelShuttleReturned)
  ui.cancelMatch = null
  forms.cancelNote = ''
  forms.cancelShuttleReturned = false
  ui.showCancelModal = false
}

function appendShuttleNumber(sequence, number) {
  return sequence ? `${sequence},${number}` : `${number}`
}

function nextShuttleNumber(brandId = defaultShuttleBrand().id) {
  brandId = brandId || defaultShuttleBrand().id
  if ((state.returnedShuttles || []).length) {
    state.returnedShuttles.sort((a, b) => String(a.brandId || 'default').localeCompare(String(b.brandId || 'default')) || a.number - b.number)
    const index = state.returnedShuttles.findIndex((item) => (item.brandId || 'default') === brandId)
    if (index >= 0) {
      const [item] = state.returnedShuttles.splice(index, 1)
      return item.number
    }
  }
  const matches = [...state.live, ...state.history]
  const maxSequence = matches.reduce((max, match) => Math.max(max, ...matchShuttleItems(match).filter((item) => item.brandId === brandId).map((item) => item.number), 0), 0)
  const allocationCount = new Map()
  const returnCount = new Map()
  for (const match of matches) {
    for (const item of matchShuttleItems(match).filter((entry) => entry.brandId === brandId)) {
      const number = item.number
      allocationCount.set(number, (allocationCount.get(number) || 0) + 1)
      if (match.status === 'cancelled' && match.shuttleReturned) {
        returnCount.set(number, (returnCount.get(number) || 0) + 1)
      }
    }
  }
  for (let number = 1; number <= maxSequence; number += 1) {
    if ((allocationCount.get(number) || 0) > 0 && allocationCount.get(number) === returnCount.get(number)) return number
  }
  const legacyCount = matches
    .filter((match) => !match.shuttleSequence)
    .reduce((sum, match) => sum + (match.shuttles || 0), 0)
  return Math.max(maxSequence, legacyCount) + 1
}

function returnLatestShuttle(match) {
  const items = matchShuttleItems(match)
  if (match.shuttles <= 1 || items.length <= 1) return
  const returned = items.pop()
  match.shuttles -= 1
  match.shuttleSequence = items.map((item) => item.number).join(',')
  match.returnedShuttleBrandId = returned.brandId
  match.returnedShuttleNumber = returned.number
  if (!state.returnedShuttles.some((item) => (item.brandId || 'default') === returned.brandId && item.number === returned.number)) {
    state.returnedShuttles.push({ brandId: returned.brandId, number: returned.number })
  }
}

async function loadBackofficeCoinLedger(page = forms.backofficeLedgerPage) {
  const params = new URLSearchParams({
    page: String(Math.max(1, Number(page || 1))),
    pageSize: String(forms.backofficeLedgerPageSize)
  })
  const payload = await api(`/api/backoffice/coin-ledger?${params}`, {
    headers: backofficeAuthHeaders()
  })
  forms.backofficeSummary = {
    ...(forms.backofficeSummary || {}),
    coinLedger: payload.items || []
  }
  forms.backofficeLedgerPagination = payload.pagination || { page: 1, pageSize: forms.backofficeLedgerPageSize, total: 0, totalPages: 0 }
  forms.backofficeLedgerPage = forms.backofficeLedgerPagination.page || 1
}

async function resendBackofficeCoinOrderTelegram(orderId) {
  if (forms.backofficeTelegramSendingId) return
  forms.backofficeTelegramSendingId = orderId
  forms.backofficeError = ''
  try {
    await api(`/api/backoffice/coin-orders/${orderId}/telegram`, {
      method: 'POST',
      headers: backofficeAuthHeaders()
    })
    showToast('ส่งรายการซื้อไป Telegram แล้ว', 'info')
  } catch (error) {
    forms.backofficeError = error.message || 'ส่งรายการซื้อไป Telegram ไม่สำเร็จ'
    showToast(forms.backofficeError)
  } finally {
    forms.backofficeTelegramSendingId = ''
  }
}

function shuttleSequenceNumbers(sequence) {
  return sequence.split(',').flatMap((part) => {
    const bounds = part.trim().split('-').map((value) => Number.parseInt(value.trim(), 10))
    if (!Number.isFinite(bounds[0])) return []
    const start = Math.min(bounds[0], Number.isFinite(bounds.at(-1)) ? bounds.at(-1) : bounds[0])
    const end = Math.max(bounds[0], Number.isFinite(bounds.at(-1)) ? bounds.at(-1) : bounds[0])
    return Array.from({ length: end - start + 1 }, (_, index) => start + index)
  })
}

function maxShuttleSequenceNumber(sequence) {
  return sequence.split(',').reduce((max, part) => {
    const value = part.trim()
    if (!value) return max
    const end = value.split('-').pop()
    const number = Number.parseInt(end, 10)
    return Number.isFinite(number) ? Math.max(max, number) : max
  }, 0)
}

function addCouple() {
  const a = Number(forms.coupleAId)
  const b = Number(forms.coupleBId)
  if (!a || !b || a === b) return
  state.couples = state.couples.filter((couple) => couple.a !== a && couple.b !== a && couple.a !== b && couple.b !== b)
  state.couples.push({ id: Date.now(), a, b })
  syncNewCouple(a, b)
  forms.coupleAId = ''
  forms.coupleBId = ''
}

function removeCouple(id) {
  state.couples = state.couples.filter((couple) => couple.id !== id)
}

function syncNewCouple(a, b) {
  const source = playerById(a)
  const mate = playerById(b)
  if (!source || !mate) return
  mate.level = source.level
  mate.coupon = source.coupon
}

function syncCoupledPlayerStatus(playerId) {
  const couple = state.couples.find((item) => item.a === playerId || item.b === playerId)
  if (!couple) return
  const source = playerById(playerId)
  const mate = playerById(couple.a === playerId ? couple.b : couple.a)
  if (!source || !mate) return
  mate.level = source.level
  mate.coupon = source.coupon
}

function nextGameId() {
  return Math.max(0, ...state.queue.map((m) => m.id), ...state.live.map((m) => m.id), ...state.history.map((m) => m.id)) + 1
}

function nextPendingId() {
  return Math.min(0, ...state.pending.map((m) => m.id)) - 1
}

function currentTime() {
  return new Date().toLocaleTimeString('th-TH', { hour: '2-digit', minute: '2-digit', timeZone: 'Asia/Bangkok' })
}

function addCourt() {
  if (!ensureSessionActive()) return
  const name = forms.newCourtName.trim()
  state.settings.courtNames.push(name || `สนาม ${state.settings.courtNames.length + 1}`)
  state.settings.courtCount = state.settings.courtNames.length
  forms.newCourtName = ''
  saveSettings().catch(() => {})
}

function removeCourt(index) {
  if (!ensureSessionActive()) return
  if (state.settings.courtNames.length <= 1) return
  if (usedCourtNames.value.has(state.settings.courtNames[index])) return
  state.settings.courtNames.splice(index, 1)
  state.settings.courtCount = state.settings.courtNames.length
  saveSettings().catch(() => {})
}

function addLevel() {
  if (!ensureSessionActive()) return
  const level = forms.newLevelName.trim()
  if (!level || state.settings.levels.includes(level)) return
  state.settings.levels.push(level)
  forms.newLevelName = ''
  saveSettings().catch(() => {})
}

function removeLevel(index) {
  if (!ensureSessionActive()) return
  if (state.settings.levels.length <= 1) return
  if (usedLevels.value.has(state.settings.levels[index])) return
  state.settings.levels.splice(index, 1)
  saveSettings().catch(() => {})
}

function addShuttleBrand() {
  if (!ensureSessionActive()) return
  const name = forms.newShuttleBrandName.trim()
  if (!name) return
  const idBase = name.toLowerCase().replace(/[^a-z0-9ก-๙]+/gi, '-').replace(/^-|-$/g, '') || `brand-${Date.now()}`
  let id = idBase
  let suffix = 2
  while ((state.settings.shuttleBrands || []).some((brand) => brand.id === id)) {
    id = `${idBase}-${suffix}`
    suffix += 1
  }
  state.settings.shuttleBrands.push({ id, name, price: Math.max(0, Number(forms.newShuttleBrandPrice || 0)), priceSatang: Math.round(Math.max(0, Number(forms.newShuttleBrandPrice || 0)) * 100), active: true })
  forms.newShuttleBrandName = ''
  forms.newShuttleBrandPrice = 0
  saveSettings().catch(() => {})
}

function addAdminDefaultShuttleBrand() {
  const name = forms.adminDefaultNewShuttleBrandName.trim()
  if (!name) return
  const idBase = name.toLowerCase().replace(/[^a-z0-9ก-๙]+/gi, '-').replace(/^-|-$/g, '') || `brand-${Date.now()}`
  let id = idBase
  let suffix = 2
  while ((auth.defaultSettings.shuttleBrands || []).some((brand) => brand.id === id)) {
    id = `${idBase}-${suffix}`
    suffix += 1
  }
  auth.defaultSettings.shuttleBrands.push({ id, name, price: Math.max(0, Number(forms.adminDefaultNewShuttleBrandPrice || 0)), priceSatang: Math.round(Math.max(0, Number(forms.adminDefaultNewShuttleBrandPrice || 0)) * 100), active: true, posProductId: '' })
  forms.adminDefaultNewShuttleBrandName = ''
  forms.adminDefaultNewShuttleBrandPrice = 0
}

function removeAdminDefaultShuttleBrand(index) {
  if ((auth.defaultSettings.shuttleBrands || []).length <= 1) return
  auth.defaultSettings.shuttleBrands.splice(index, 1)
  if (!auth.defaultSettings.shuttleBrands.some((brand) => brand.active)) {
    auth.defaultSettings.shuttleBrands[0].active = true
  }
}

function addAdminDefaultCourt() {
  const name = forms.adminDefaultNewCourtName.trim() || `สนาม ${(auth.defaultSettings.courtNames || []).length + 1}`
  auth.defaultSettings.courtNames.push(name)
  forms.adminDefaultNewCourtName = ''
}

function removeAdminDefaultCourt(index) {
  if ((auth.defaultSettings.courtNames || []).length <= 1) return
  auth.defaultSettings.courtNames.splice(index, 1)
}

function addAdminDefaultLevel() {
  const name = forms.adminDefaultNewLevelName.trim()
  if (!name || auth.defaultSettings.levels.includes(name)) return
  auth.defaultSettings.levels.push(name)
  forms.adminDefaultNewLevelName = ''
}

function removeAdminDefaultLevel(index) {
  if ((auth.defaultSettings.levels || []).length <= 1) return
  auth.defaultSettings.levels.splice(index, 1)
}

async function saveAdminDefaultSettings() {
  forms.adminDefaultSettingsStatus = ''
  auth.defaultSettings = normalizeSessionDefaults(auth.defaultSettings)
  try {
    applyAdminPayload(await api('/api/admin/default-settings', {
      method: 'PUT',
      body: JSON.stringify(auth.defaultSettings)
    }))
    forms.adminDefaultSettingsStatus = 'บันทึกค่าเริ่มต้นแล้ว'
    showToast('บันทึกค่าเริ่มต้นแล้ว', 'success')
  } catch (error) {
    forms.adminDefaultSettingsStatus = error.message || 'บันทึกค่าเริ่มต้นไม่สำเร็จ'
    showToast(forms.adminDefaultSettingsStatus)
  }
}

async function uploadAdminAnnouncementBell(file) {
  const formData = new FormData()
  formData.append('bell', file)
  try {
    applyAdminPayload(await api('/api/admin/announcement-bell', { method: 'POST', body: formData }))
    forms.adminDefaultSettingsStatus = 'อัปโหลดเสียงกริ่งแล้ว'
    showToast('อัปโหลดเสียงกริ่งแล้ว', 'success')
  } catch (error) {
    forms.adminDefaultSettingsStatus = error.message || 'อัปโหลดเสียงกริ่งไม่สำเร็จ'
    showToast(forms.adminDefaultSettingsStatus)
    throw error
  }
}

async function removeAdminAnnouncementBell() {
  try {
    applyAdminPayload(await api('/api/admin/announcement-bell', { method: 'DELETE' }))
    forms.adminDefaultSettingsStatus = 'กลับไปใช้เสียงกริ่งเริ่มต้นแล้ว'
    showToast('กลับไปใช้เสียงกริ่งเริ่มต้นแล้ว', 'success')
  } catch (error) {
    forms.adminDefaultSettingsStatus = error.message || 'ลบเสียงกริ่งไม่สำเร็จ'
    showToast(forms.adminDefaultSettingsStatus)
    throw error
  }
}

async function previewAdminAnnouncementBell() {
  const source = auth.defaultSettings?.announcementBellKey
    ? `/api/admin/announcement-bell?t=${Date.now()}`
    : '/sounds/announcement-bell.mp3'
  await playAnnouncementChime(source)
}

async function saveAdminMatchPolicy() {
  try {
    const { defaultSettings: _ignoredDefaults, ...payload } = await api('/api/admin/match-policy', {
      method: 'PUT',
      body: JSON.stringify(auth.matchPolicy)
    })
    applyAdminPayload(payload)
    forms.adminDefaultSettingsStatus = 'บันทึกสิทธิ์เพิ่มขาจรแล้ว'
    showToast('บันทึกสิทธิ์เพิ่มขาจรแล้ว', 'success')
  } catch (error) {
    forms.adminDefaultSettingsStatus = error.message || 'บันทึกสิทธิ์เพิ่มขาจรไม่สำเร็จ'
    showToast(forms.adminDefaultSettingsStatus)
    throw error
  }
}

async function saveAdminBranding() {
  forms.adminDefaultSettingsStatus = ''
  try {
    applyAdminPayload(await api('/api/admin/profile-branding', {
      method: 'PUT',
      body: JSON.stringify({ name: auth.user?.name || '', systemName: auth.branding?.systemName || '', logoData: auth.branding?.logoData || '' })
    }))
    forms.adminDefaultSettingsStatus = 'บันทึกตั้งค่าระบบแล้ว'
    showToast('บันทึกตั้งค่าระบบแล้ว', 'success')
  } catch (error) {
    forms.adminDefaultSettingsStatus = error.message || 'บันทึกตั้งค่าระบบไม่สำเร็จ'
    showToast(forms.adminDefaultSettingsStatus)
  }
}

function playerShareLink() {
  const params = new URLSearchParams({
    view: 'players',
    session: state.session.id
  })
  return `${window.location.origin}${window.location.pathname}?${params.toString()}`
}

function queueShareLink() {
  const params = new URLSearchParams({
    view: 'queue',
    session: state.session.id
  })
  return `${window.location.origin}${window.location.pathname}?${params.toString()}`
}

async function sharePlayers() {
  forms.shareLink = playerShareLink()
  forms.shareStatus = ''
  try {
    await navigator.clipboard.writeText(forms.shareLink)
    forms.shareStatus = 'คัดลอกลิงก์แล้ว'
  } catch {
    forms.shareStatus = 'คัดลอกอัตโนมัติไม่ได้ ใช้ลิงก์ด้านล่างได้เลย'
  }
}

async function copyQueueLink() {
  forms.shareLink = queueShareLink()
  forms.shareStatus = ''
  try {
    await navigator.clipboard.writeText(forms.shareLink)
    forms.shareStatus = 'คัดลอกลิงก์แล้ว'
    showToast('คัดลอกลิงก์แล้ว', 'success')
  } catch {
    forms.shareStatus = 'คัดลอกอัตโนมัติไม่ได้ ใช้ลิงก์ด้านล่างได้เลย'
    showToast(forms.shareStatus)
  }
}

async function openQr(title, link) {
  forms.qrTitle = title
  forms.qrLink = link
  forms.qrStatus = ''
  const QRCode = (await import('qrcode')).default
  forms.qrDataUrl = await QRCode.toDataURL(link, {
    width: 320,
    margin: 2,
    color: {
      dark: '#191b18',
      light: '#fbfaf4'
    }
  })
  ui.showQrModal = true
}

function openPlayersQr() {
  return openQr('QR ลิงก์สมาชิก', playerShareLink())
}

function openQueueQr() {
  return openQr('QR ลิงก์คิวจัดคู่', queueShareLink())
}

async function copyQrLink() {
  try {
    await navigator.clipboard.writeText(forms.qrLink)
    forms.qrStatus = 'คัดลอกลิงก์แล้ว'
  } catch {
    forms.qrStatus = 'คัดลอกอัตโนมัติไม่ได้ ใช้ลิงก์ด้านล่างได้เลย'
  }
}

function startSharedRefresh(view) {
  const interval = view === 'queue' ? 9000 : 30000
  if (sharedRefreshTimer && sharedRefreshInterval === interval) {
    if (view === 'queue') startSharedAnnouncementRefresh()
    return
  }
  stopSharedRefresh()
  sharedRefreshInterval = interval
  sharedRefreshTimer = window.setInterval(() => {
    loadSharedView({ silent: true })
  }, interval)
  if (view === 'queue') startSharedAnnouncementRefresh()
}

function startSharedAnnouncementRefresh() {
  if (!state.session.id || sharedAnnouncementController?.sessionId === state.session.id) return
  sharedAnnouncementController?.abort()
  if (sharedAnnouncementRefreshTimer) window.clearTimeout(sharedAnnouncementRefreshTimer)
  const controller = new AbortController()
  controller.sessionId = state.session.id
  sharedAnnouncementController = controller
  const sessionId = state.session.id
  let cursor = ''
  async function poll() {
    let delay = 1000
    try {
      if (document.hidden) return
      const { queueAnnouncement, queuePlayback, rankChanged } = await api(`/api/sessions/${sessionId}/queue-announcement?watch=${cursor}`, { signal: controller.signal })
      if (controller.signal.aborted || sessionId !== state.session.id) return
      if (rankChanged) void loadSharedView({ silent: true })
      if (queuePlayback) {
        const next = `${queuePlayback.sequence}-${queuePlayback.phase}-${queueAnnouncement.sequence}`
        if (cursor !== next) state.queuePlayback = queuePlayback
        cursor = next
        delay = 25
      }
      if (sessionId !== state.session.id || !queueAnnouncement ||
          Number(queueAnnouncement.sequence) <= Number(state.queueAnnouncement?.sequence || 0)) return
      // Fetch the full roster only if the announced game is missing locally.
      state.queueAnnouncement = queueAnnouncement
      const announced = match => Number(match.id) === Number(queueAnnouncement.matchId)
      if (!state.queue.some(announced) && !state.live.some(announced)) {
        await loadSharedView({ silent: true })
      }
    } catch {
      // The regular shared-view refresh remains the recovery path for transient failures.
    } finally {
      if (!controller.signal.aborted && sessionId === state.session.id) sharedAnnouncementRefreshTimer = window.setTimeout(poll, delay)
    }
  }
  poll()
}

function acknowledgeQueuePhotos(sequence) {
  if (!share.isPublic || share.view !== 'queue') return
  api(`/api/sessions/${state.session.id}/queue-ready?sequence=${sequence}`, { method: 'POST' }).catch(() => {})
}

function stopSharedRefresh() {
  if (sharedRefreshTimer) window.clearInterval(sharedRefreshTimer)
  if (sharedAnnouncementRefreshTimer) window.clearTimeout(sharedAnnouncementRefreshTimer)
  sharedRefreshTimer = null
  sharedAnnouncementRefreshTimer = null
  sharedAnnouncementController?.abort()
  sharedAnnouncementController = null
  state.queuePlayback = null
  sharedRefreshInterval = 0
}

let sharedViewInFlight = false
let sharedViewBlockedUntil = 0
async function loadSharedView({ silent = false } = {}) {
  const params = new URLSearchParams(window.location.search)
  const view = params.get('view')
  if (!['players', 'queue'].includes(view) || !params.get('session')) return
  if (sharedViewInFlight || (silent && (document.hidden || Date.now() < sharedViewBlockedUntil))) return
  sharedViewInFlight = true
  share.isPublic = true
  share.view = view
  if (!silent) share.loading = true
  share.error = ''
  try {
    const nextState = await api(`/api/sessions/${params.get('session')}/state?view=${view}`)
    if (view === 'queue' && state.session.id === nextState.session?.id &&
        Number(state.queueAnnouncement?.sequence) > Number(nextState.queueAnnouncement?.sequence || 0)) {
      nextState.queueAnnouncement = state.queueAnnouncement
    }
    applyServerState(nextState)
    share.showPayment = state.settings.showPaymentOnShare
    share.showTotal = state.settings.showTotalOnShare !== false
    state.session.unlocked = false
    startSharedRefresh(view)
  } catch (error) {
    if (error?.status === 429) sharedViewBlockedUntil = Date.now() + Math.max(10, Number(error.retryAfter || 60)) * 1000
    if (!silent) share.error = t('ไม่พบข้อมูล session นี้', 'Session not found')
  } finally {
    sharedViewInFlight = false
    if (!silent) share.loading = false
  }
}

async function createSessionApi() {
  if (forms.sessionCreateSubmitting) return
  const name = String(forms.sessionCreateName || forms.newSessionName || '').trim()
  const type = forms.sessionCreateType || 'liveMatch'
  const fingerprint = `${type}\u0000${name}`
  if (!forms.sessionCreateRequestId || forms.sessionCreateFingerprint !== fingerprint) {
    forms.sessionCreateRequestId = crypto.randomUUID()
    forms.sessionCreateFingerprint = fingerprint
  }
  forms.sessionCreateSubmitting = true
  forms.sessionCreateStatus = 'กำลังสร้าง Session กรุณารอสักครู่...'
  try {
    const record = await api('/api/admin/sessions', {
      method: 'POST',
      body: JSON.stringify({ name, type, requestId: forms.sessionCreateRequestId })
    })
    applyServerState(record.state)
    if (auth.compact) {
      try { applyAdminPayload(await api('/api/admin/match-pricing')) } catch { /* Session creation has already succeeded. */ }
    } else applyAdminPayload(await api('/api/admin/supervisor'))
    ui.showCreateSessionModal = false
    forms.sessionCreateName = ''
    forms.sessionCreateType = 'liveMatch'
    forms.sessionCreateRequestId = ''
    forms.sessionCreateFingerprint = ''
    forms.sessionCreateStatus = ''
    forms.loginError = ''
    state.session.unlocked = true
    state.tab = 'dashboard'
    showToast('สร้าง Session สำเร็จ', 'success')
  } catch (error) {
    forms.sessionCreateStatus = error.message || 'สร้าง Session ไม่สำเร็จ'
    showToast(forms.sessionCreateStatus)
  } finally {
    forms.sessionCreateSubmitting = false
  }
}

async function unlockDashboardApi() {
  forms.loginError = 'ระบบ passcode ถูกยกเลิกแล้ว กรุณา login ด้วยบัญชี admin'
}

function ensureSessionActive() {
  if (!isSessionReadOnly.value) return true
  showToast(sessionReadOnlyMessage.value)
  return false
}

function requireServerMutation(error) {
  if (!auth.compact || state.session.id === 'demo-session') return
  showToast(error?.message || 'บันทึกข้อมูลไม่สำเร็จ กรุณาลองใหม่')
  throw error
}

async function addPlayerApi() {
  if (!ensureSessionActive()) return
  const name = forms.newPlayerName.trim()
  if (!name) return
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/players`, {
      method: 'POST',
      body: JSON.stringify({ name, memberId: forms.newPlayerMemberId, memberTypeId: forms.newPlayerMemberTypeId, level: state.settings.levels[0] || 'กลาง', coupon: false })
    }))
    forms.newPlayerName = ''
    forms.newPlayerPhone = ''
    forms.newPlayerMemberId = ''
    forms.newPlayerMemberTypeId = ''
  } catch (error) {
    showToast(error.message || 'เพิ่มผู้เล่นไม่สำเร็จ')
  }
}

async function renamePlayerApi(player, name, memberTypeId = player.memberTypeId, memberId = player.memberId) {
  if (!ensureSessionActive()) return
  const nextName = name.trim()
  if (!nextName) return
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/players/${player.id}`, {
      method: 'PATCH',
      body: JSON.stringify({ name: nextName, memberTypeId, memberId })
    }))
  } catch (error) {
    requireServerMutation(error)
    renamePlayer(player, nextName)
    player.memberTypeId = memberTypeId
    player.memberTypeName = state.memberTypes.find((item) => item.id === memberTypeId)?.name || player.memberTypeName
    player.clubMember = state.memberTypes.find((item) => item.id === memberTypeId)?.code === 'club'
  }
}

async function deletePlayerApi(player) {
  if (!ensureSessionActive()) return
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/players/${player.id}`, { method: 'DELETE' }))
  } catch (error) {
    requireServerMutation(error)
    if (error.status === 409) {
      showToast(error.message)
      throw error
    }
    try {
      deletePlayer(player)
    } catch (localError) {
      showToast(localError.message)
      throw localError
    }
  }
}

async function togglePaymentApi(player, paymentSummary = null, paymentMethod = 'cash') {
  if (!ensureSessionActive()) return
  const targetPaid = !player.paid
  try {
    if (targetPaid && paymentSummary?.posEnabled && paymentSummary?.billingAccountId) {
      const result = await api(`/api/sessions/${state.session.id}/players/${player.id}/settle`, {
        method: 'POST',
		body: JSON.stringify({ method: paymentMethod, expectedTotalSatang: Number(paymentSummary.totalSatang ?? Math.round(Number(paymentSummary.totalThb || 0) * 100)), cashReceivedSatang: paymentMethod === 'cash' ? Number(paymentSummary.totalSatang ?? Math.round(Number(paymentSummary.totalThb || 0) * 100)) : 0 })
      })
      applyServerState(result.state)
    } else {
      applyServerState(await api(`/api/sessions/${state.session.id}/players/${player.id}`, {
        method: 'PATCH',
        body: JSON.stringify({ paid: targetPaid, method: paymentMethod })
      }))
    }
    showToast(targetPaid ? 'บันทึกการชำระเงินแล้ว' : 'ยกเลิกการชำระเงินแล้ว')
  } catch (error) {
    showToast(error.message || 'บันทึกสถานะชำระเงินไม่สำเร็จ')
    throw error
  }
}

async function resumePlayerApi(player) {
  if (!ensureSessionActive()) return
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/players/${player.id}/resume`, { method: 'POST' }))
    showToast(`${player.name}${t(' กลับมาเล่นแล้ว กรุณาเปิดสิทธิ์สุ่มเมื่อต้องการจัดลงสนาม', ' rejoined. Enable random pairing when ready.')}`)
  } catch (error) {
    showToast(error.message || 'เปิดให้ผู้เล่นกลับมาเล่นไม่สำเร็จ')
    throw error
  }
}

async function withdrawPlayerApi(player, note = '') {
  if (!ensureSessionActive()) return
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/players/${player.id}/withdraw`, {
      method: 'POST',
      body: JSON.stringify({ note })
    }))
    showToast(`${player.name}${t(' ถอนตัวแล้ว และไม่นำไปคิดยอด Match', ' withdrew and will not be charged.')}`)
  } catch (error) {
    showToast(error.message || 'ถอนตัวไม่สำเร็จ')
    throw error
  }
}

async function restoreWithdrawnPlayerApi(player) {
  if (!ensureSessionActive()) return
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/players/${player.id}/restore-withdrawn`, { method: 'POST' }))
    showToast(`${player.name}${t(' กลับเข้าสู่รายชื่อผู้เล่นแล้ว', ' returned to the player list.')}`)
  } catch (error) {
    showToast(error.message || 'คืนสถานะผู้เล่นไม่สำเร็จ')
    throw error
  }
}

async function updatePlayerLevelApi(playerId, level) {
  if (!ensureSessionActive()) return
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/players/${playerId}`, {
      method: 'PATCH',
      body: JSON.stringify({ level })
    }))
  } catch (error) {
    requireServerMutation(error)
    const player = playerById(playerId)
    if (player) player.level = level
    syncCoupledPlayerStatus(playerId)
  }
}

async function updatePlayerRandomStatusApi(playerId, level) {
  if (!ensureSessionActive()) return
  const ready = level !== 'not-ready'
  const body = ready ? { level, coupon: true } : { coupon: false }
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/players/${playerId}`, {
      method: 'PATCH',
      body: JSON.stringify(body)
    }))
  } catch (error) {
    requireServerMutation(error)
    const player = playerById(playerId)
    if (!player) return
    player.coupon = ready
    if (ready) player.level = level
    syncCoupledPlayerStatus(playerId)
  }
}

async function updatePlayerLiberoApi(playerId, libero) {
  if (!ensureSessionActive()) return
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/players/${playerId}`, {
      method: 'PATCH',
      body: JSON.stringify({ libero: Boolean(libero) })
    }))
    showToast(libero ? 'เพิ่มรายชื่อริโบโร่แล้ว' : 'นำรายชื่อริโบโร่ออกแล้ว', 'success')
  } catch (error) {
    showToast(error.message || 'บันทึกรายชื่อริโบโร่ไม่สำเร็จ')
    throw error
  }
}

async function randomMatchApi() {
  if (!ensureSessionActive()) return
  forms.randomError = ''
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/random`, { method: 'POST' }))
  } catch (error) {
    forms.randomError = error.message || t('สุ่มจับคู่ไม่สำเร็จ', 'Could not randomize pairs')
    showToast(forms.randomError)
  }
}

async function startMatchApi(match, court = '') {
  if (!ensureSessionActive()) return
  if (!court) return
  const brandId = forms.matchShuttleBrands[match.id] || defaultShuttleBrand().id
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/queue/${match.id}/start`, {
      method: 'POST',
      body: JSON.stringify({ court, brandId })
    }))
    state.tab = 'liveboard'
  } catch (error) {
    requireServerMutation(error)
    if (error?.status) {
      showToast(error.message || 'เริ่มการแข่งขันไม่สำเร็จ')
      throw error
    }
    startMatch(match, court, brandId)
  }
}

async function createManualMatchApi(match) {
  if (!ensureSessionActive()) throw new Error(sessionReadOnlyMessage.value)
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/pending`, {
      method: 'POST',
      body: JSON.stringify(match)
    }))
  } catch (error) {
    requireServerMutation(error)
    if (error?.status) {
      showToast(error.message || 'สร้างทีมไม่สำเร็จ')
      throw error
    }
    createManualMatch(match)
  }
}

async function createQuickManualMatchApi(match) {
  if (isSessionReadOnly.value) throw Object.assign(new Error('Session is read-only'), { code: 'SESSION_READ_ONLY' })
  const sessionId = state.session.id
  if (sessionId === 'demo-session') {
    createManualMatch(match)
    return
  }
  try {
    const payload = await api(`/api/sessions/${sessionId}/pending`, {
      method: 'POST',
      body: JSON.stringify(match),
      __quietConflict: true
    })
    if (state.session.id === sessionId && state.session.unlocked) applyServerState(payload)
  } catch (error) {
    if (error.code === 'SESSION_VERSION_CONFLICT') await versionConflictRefresh
    throw error
  }
}

async function confirmPendingMatchApi(match) {
  if (!ensureSessionActive()) return
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/pending/${match.id}/confirm`, { method: 'POST' }))
    state.tab = 'queue'
  } catch (error) {
    requireServerMutation(error)
    confirmPendingMatch(match)
    state.tab = 'queue'
  }
}

async function cancelPendingMatchApi(match) {
  if (!ensureSessionActive()) return
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/pending/${match.id}`, { method: 'DELETE' }))
  } catch (error) {
    requireServerMutation(error)
    cancelPendingMatch(match)
  }
}

async function cancelQueuedMatchApi(match) {
  if (!ensureSessionActive()) return
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/queue/${match.id}`, { method: 'DELETE' }))
  } catch (error) {
    requireServerMutation(error)
    cancelQueuedMatch(match)
  }
}

async function adjustShuttleApi(match, delta, brandId = defaultShuttleBrand().id) {
  if (!ensureSessionActive()) return
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/live/${match.id}/shuttles`, {
      method: 'PATCH',
      body: JSON.stringify({ delta, brandId })
    }))
  } catch (error) {
    requireServerMutation(error)
    if (error?.status) {
      showToast(error.message || 'บันทึกการใช้ลูกแบดไม่สำเร็จ')
      throw error
    }
    adjustShuttle(match, delta, brandId)
    return
  }
  try {
    await reloadAdminTab('liveboard')
  } catch {
    // The shuttle was already recorded successfully. Keep the saved state and
    // let the next live-board refresh reconcile the stock badge.
  }
}

async function returnShuttleApi(match) {
  if (!ensureSessionActive()) return
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/live/${match.id}/shuttles/return`, {
      method: 'POST'
    }))
  } catch (error) {
    requireServerMutation(error)
    if (error?.status) {
      showToast(error.message || 'คืนลูกแบดไม่สำเร็จ')
      throw error
    }
    returnLatestShuttle(match)
  }
}

async function closeLiveApi(match, cancelled = false, note = '', shuttleReturned = false, scores = []) {
  if (!ensureSessionActive()) return
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/live/${match.id}/${cancelled ? 'cancel' : 'finish'}`, {
      method: 'POST',
      body: JSON.stringify({ note, winner: forms.finishWinner, scores, shuttleReturned })
    }))
    forms.finishNote = ''
  } catch (error) {
    requireServerMutation(error)
    if (error?.status) {
      showToast(error.message || 'บันทึกผลการแข่งขันไม่สำเร็จ')
      throw error
    }
    closeLive(match, cancelled, note, shuttleReturned, scores)
  }
}

async function updateHistoryWinnerApi(match, winner, scores) {
  if (!ensureSessionActive()) return
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/history/${match.id}`, {
      method: 'PATCH',
      body: JSON.stringify({ winner, ...(scores !== undefined ? { scores } : {}) })
    }))
    await loadMatchHistory(state.historyView.page, state.historyView.search)
  } catch (error) {
    requireServerMutation(error)
    if (error?.status) throw error
    if (scores !== undefined) {
      const result = validateMatchScores(scores)
      if (result.error) throw new Error(result.error)
      applyResultStats(match, match.winner, -1)
      match.scores = result.scores
      match.winner = result.scores.length ? result.winner : winner
      applyResultStats(match, match.winner, 1)
    } else updateHistoryWinner(match, winner)
  }
}

async function confirmFinishMatchApi() {
  if (!ui.finishMatch) return
  const result = validateMatchScores(forms.finishScores)
  forms.finishScoreError = result.error
  if (result.error) return
  if (result.scores.length) forms.finishWinner = result.winner
  try {
    await closeLiveApi(ui.finishMatch, false, forms.finishNote, false, result.scores)
  } catch (error) {
    forms.finishScoreError = error.message || 'บันทึกผลไม่สำเร็จ'
    return
  }
  ui.finishMatch = null
  forms.finishNote = ''
  forms.finishWinner = ''
  forms.finishScores = emptyMatchScores()
  forms.finishScoreError = ''
  ui.showFinishModal = false
}

async function confirmCancelMatchApi() {
  if (!ui.cancelMatch) return
  await closeLiveApi(ui.cancelMatch, true, forms.cancelNote, forms.cancelShuttleReturned)
  ui.cancelMatch = null
  forms.cancelNote = ''
  forms.cancelShuttleReturned = false
  ui.showCancelModal = false
}

async function addCoupleApi() {
  if (!ensureSessionActive()) return
  const a = Number(forms.coupleAId)
  const b = Number(forms.coupleBId)
  if (!a || !b || a === b) return
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/couples`, {
      method: 'POST',
      body: JSON.stringify({ a, b })
    }))
    forms.coupleAId = ''
    forms.coupleBId = ''
  } catch (error) {
    requireServerMutation(error)
    addCouple()
  }
}

async function removeCoupleApi(id) {
  if (!ensureSessionActive()) return
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/couples/${id}`, { method: 'DELETE' }))
  } catch (error) {
    requireServerMutation(error)
    removeCouple(id)
  }
}

async function saveSettingsApi() {
  if (!ensureSessionActive()) return
  state.settings.crossLevelRange = 1
  if (isLiveShare.value) {
    state.settings.startMatchWithShuttle = false
  }
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/settings`, {
      method: 'PUT',
      body: JSON.stringify({ ...state.settings, sessionName: state.session.name })
    }))
  } catch (error) {
    requireServerMutation(error)
  }
}

async function saveLiveShareHoursApi() {
  if (!ensureSessionActive() || !isLiveShare.value) return
  state.liveShare.courtHours = Object.fromEntries(
    Object.entries(state.liveShare.courtHours || {}).map(([key, hours]) => [key, normalizedHours(hours)])
  )
  state.liveShare.playerHours = Object.fromEntries(
    Object.entries(state.liveShare.playerHours || {}).map(([key, hours]) => [key, normalizedHours(hours)])
  )
  state.liveShare.shuttleHours = Object.fromEntries(
    Object.entries(state.liveShare.shuttleHours || {})
      .map(([key, value]) => [String(Number(key)), Math.max(0, Math.floor(Number(value || 0)))])
      .filter(([key, value]) => Number(key) > 0 && value > 0)
  )
  try {
    applyServerState(await api(`/api/sessions/${state.session.id}/live-share-hours`, {
      method: 'PUT',
      body: JSON.stringify(state.liveShare)
    }))
    showToast('บันทึกชั่วโมงเล่นแล้ว', 'info')
  } catch (error) {
    showToast(error.message || 'บันทึกชั่วโมงเล่นไม่สำเร็จ')
  }
}

const pageProps = computed(() => ({
  apiRequest: api,
  mutateAdminAccount,
  compactMatch: auth.compact,
  state,
  forms,
  ui,
  activePlayerCount: activePlayerCount.value,
  totalRecordedMatches: totalRecordedMatches.value,
  pairingPatternSummary: state.dashboardSummary?.pairingPatterns || null,
  cancelledMatches: cancelledMatches.value,
  averageGames: averageGames.value,
  minGames: minGames.value,
  maxGames: maxGames.value,
  totalShuttles: totalShuttles.value,
  paymentPercent: paymentPercent.value,
  totalRevenue: totalRevenue.value,
  paidRevenue: paidRevenue.value,
  unpaidRevenue: unpaidRevenue.value,
  liveShareCourtHours: liveShareCourtHours.value,
  liveSharePlayerHours: liveSharePlayerHours.value,
  liveShareCourtCost: liveShareCourtCost.value,
  liveShareShuttleCount: liveShareShuttleCount.value,
  liveShareShuttleCost: liveShareShuttleCost.value,
  liveShareSessionCost: liveShareSessionCost.value,
  liveShareTotalCost: liveShareTotalCost.value,
  unpaidPlayers: unpaidPlayers.value,
  topPlayers: topPlayers.value,
  quietPlayers: quietPlayers.value,
  topWinners: topWinners.value,
  couponGroups: couponGroups.value,
  availableCourtNames: availableCourtNames.value,
  usedCourtNames: usedCourtNames.value,
  usedLevels: usedLevels.value,
  isSessionReadOnly: isSessionReadOnly.value,
  isLiveShare: isLiveShare.value,
  money,
  playerCost,
  playerSettledCost,
  playerOutstandingCost,
  playerEntryFee,
  playerLiveShareHours,
  playerDeleteBlockReasons,
  playerScore,
  levelLabel,
  matchLevelLabel,
  activeShuttleBrands,
  defaultShuttleBrand,
  shuttleBrandName,
  matchShuttleSummary,
  matchShuttleSequenceText,
  addPlayer: addPlayerApi,
  renamePlayer: renamePlayerApi,
  deletePlayer: deletePlayerApi,
  sharePlayers,
  copyQueueLink,
  openPlayersQr,
  openQueueQr,
  copyQrLink,
  togglePayment: togglePaymentApi,
  resumePlayer: resumePlayerApi,
  withdrawPlayer: withdrawPlayerApi,
  restoreWithdrawnPlayer: restoreWithdrawnPlayerApi,
  updatePlayerLevel: updatePlayerLevelApi,
  updatePlayerRandomStatus: updatePlayerRandomStatusApi,
  updatePlayerLibero: updatePlayerLiberoApi,
  randomMatch: randomMatchApi,
  createQuickManualMatch: createQuickManualMatchApi,
  confirmPendingMatch: confirmPendingMatchApi,
  cancelPendingMatch: cancelPendingMatchApi,
  startMatch: startMatchApi,
  announceQueuedMatch,
  openDashboardAnnouncements,
  announceDashboardAnnouncement,
  closeDashboardAnnouncements,
  cancelQueuedMatch: cancelQueuedMatchApi,
  playerName,
  requestAddShuttle,
  confirmAddShuttle,
  latestShuttleNumber,
  latestShuttleBrandId,
  requestReturnShuttle,
  confirmReturnShuttle,
  closeLive: closeLiveApi,
  requestFinishMatch,
  confirmFinishMatch: confirmFinishMatchApi,
  requestCancelMatch,
  confirmCancelMatch: confirmCancelMatchApi,
  updateHistoryWinner: updateHistoryWinnerApi,
  loadMatchHistory,
  addCouple: addCoupleApi,
  removeCouple: removeCoupleApi,
  addCourt,
  removeCourt,
  addLevel,
  removeLevel,
  addShuttleBrand,
  addAdminDefaultShuttleBrand,
  removeAdminDefaultShuttleBrand,
  addAdminDefaultCourt,
  removeAdminDefaultCourt,
  addAdminDefaultLevel,
  removeAdminDefaultLevel,
  saveAdminDefaultSettings,
  saveAdminMatchPolicy,
  uploadAdminAnnouncementBell,
  removeAdminAnnouncementBell,
  previewAdminAnnouncementBell,
  saveAdminBranding,
  saveSettings: saveSettingsApi,
  saveLiveShareHours: saveLiveShareHoursApi,
  selectAdminTab,
  language: language.value,
  toggleLanguage,
  toggleTheme,
  auth,
  backoffice,
  verifyEmail,
  loginAdmin,
  registerAdmin,
  forgotPassword,
  resetPassword,
  openOwnedSession,
  refreshAdminSupervisor,
  loadMatchDefaults,
  navigateAdminFeature,
  backToAdminDashboard,
  logout,
  coinReasonText,
  coinOrderStatusText,
  coinOrderStatusClass,
  selectedCoinPackage,
  requestBuyCoin,
  openCoinModal,
  loadCoinShop,
  submitCoinOrder,
  handleCoinSlipFile,
  handleBackofficeQrFile,
  createSession: createSessionApi,
  unlockDashboard: unlockDashboardApi,
  loadBackoffice,
  selectBackofficeTab,
  selectBackofficeOverviewTab,
  loadBackofficeAdmins,
  loadBackofficeAdminOptions,
  loadBackofficeAdminDetailPage,
  submitSupportIssue,
  loadBackofficeSupportIssues,
  applyBackofficeSupportFilters,
  openBackofficeSupportIssue,
  saveBackofficeSupportIssue,
  loadBackofficeCoinOrders,
  loadBackofficeCoinLedger,
  loadBackofficeActivityLogs,
  applyBackofficeActivityFilters,
  changeBackofficeActivityUser,
  loadBackofficeSlipOKLogs,
  applyBackofficeSlipOKLogFilters,
  openBackofficeAdminDetail,
  loadBackofficeAdminSlipOKUsage,
  deleteBackofficeAdminSession,
  saveBackofficeAdminDiscount,
  saveBackofficeAdminFeatures,
  saveBackofficeAdminSubscription,
  cancelBackofficeAdminSubscription,
  saveBackofficeSettings,
  saveBackofficeCoinShop,
  setupBackofficeTelegramWebhook,
  refreshBackofficeSlipOKQuota,
  addBackofficeCoinPackage,
  removeBackofficeCoinPackage,
  addBackofficeSubscriptionPackage,
  removeBackofficeSubscriptionPackage,
  adjustBackofficeCoins,
  reviewBackofficeCoinOrder,
  resendBackofficeCoinOrderTelegram
}))
</script>

<template>
  <div class="min-h-screen bg-paper-50 text-stone-900 transition dark:bg-paper-900 dark:text-stone-100" :class="{ 'match-renew': !adminFeaturePage && !publicBookingToken && !publicProfileToken && !backoffice.isPage && !verifyEmail.isPage, 'match-shared': share.isPublic, 'match-owner-shell': !isAdmin && auth.user && !share.isPublic, 'match-session-shell': isAdmin && state.tab !== 'home' && !share.isPublic }">
    <Transition
      enter-active-class="transition duration-200 ease-out"
      enter-from-class="translate-y-2 opacity-0"
      enter-to-class="translate-y-0 opacity-100"
      leave-active-class="transition duration-150 ease-in"
      leave-from-class="translate-y-0 opacity-100"
      leave-to-class="translate-y-2 opacity-0"
    >
      <div
        v-if="ui.toast"
        class="fixed z-[100] flex max-w-md items-start justify-between gap-3 rounded-md border p-3 shadow-soft"
        :class="ui.toast.type === 'quick-team-error'
          ? 'left-1/2 top-1/2 w-[90vw] -translate-x-1/2 -translate-y-1/2 border-red-300 bg-red-900 text-white'
          : ui.toast.type === 'idle-warning'
          ? 'bottom-[max(5rem,env(safe-area-inset-bottom))] left-3 right-3 border-red-700 bg-red-600 text-white shadow-xl sm:right-auto sm:w-[26rem]'
          : ui.toast.type === 'error'
            ? 'inset-x-3 top-3 mx-auto border-amber-200 bg-amber-50 text-amber-900 dark:border-amber-900 dark:bg-amber-950 dark:text-amber-100 sm:left-auto sm:right-4 sm:mx-0'
            : 'inset-x-3 top-3 mx-auto border-court-500 bg-white text-stone-900 dark:border-court-600 dark:bg-stone-900 dark:text-stone-100 sm:left-auto sm:right-4 sm:mx-0'"
        role="status"
        aria-live="polite"
      >
        <span class="text-sm font-bold leading-6">{{ uiText(ui.toast.message) }}</span>
        <button class="grid h-7 w-7 shrink-0 place-items-center rounded-md hover:bg-black/5 dark:hover:bg-white/10" :aria-label="uiText('ปิดแจ้งเตือน')" @click="closeToast">
          <X class="h-4 w-4" />
        </button>
      </div>
    </Transition>

	<section v-if="bookingBlock.surfaceToken && bookingBlockRemaining > 0" class="fixed inset-0 z-[200] grid min-h-screen place-items-center bg-paper-50 px-5 text-center text-stone-950 dark:bg-paper-900 dark:text-white">
	  <div class="w-full max-w-md rounded-2xl border border-red-200 bg-white p-6 shadow-soft dark:border-red-900 dark:bg-stone-900">
		<Clock3 class="mx-auto h-12 w-12 text-red-600" />
		<p class="mt-4 text-sm font-black uppercase tracking-[0.16em] text-red-600">{{ uiText('ระงับการใช้งานชั่วคราว') }}</p>
		<h1 class="mt-2 text-2xl font-black">{{ uiText('ไม่สามารถใช้งานระบบจองสนามได้') }}</h1>
		<p class="mt-3 font-semibold text-stone-500 dark:text-stone-400">{{ uiText('ระบบตรวจพบรายการสลิปผิดปกติ กรุณารอจนกว่าจะครบกำหนด') }}</p>
		<p class="mt-6 font-mono text-5xl font-black tabular-nums">{{ bookingBlockCountdown }}</p>
		<p class="mt-4 text-xs font-bold text-stone-400">{{ uiText('ข้อจำกัดนี้ผูกกับบัญชีผู้ส่งสลิปเท่านั้น ผู้ใช้อื่นยังจองได้ตามปกติ') }}</p>
		<button type="button" class="mt-5 h-11 w-full rounded-lg border border-stone-300 font-black text-stone-700 dark:border-stone-700 dark:text-stone-200" @click="leaveBlockedBookingAccount">{{ uiText('ออกจากบัญชีนี้') }}</button>
	  </div>
	</section>
	<VerifyEmailPage v-else-if="verifyEmail.isPage" v-bind="pageProps" />
    <BackofficePage v-else-if="backoffice.isPage" v-bind="pageProps" />
    <PublicBookingPage v-else-if="publicBookingToken" :api-request="api" :token="publicBookingToken" :theme="state.theme" @toggle-theme="toggleTheme" />
    <PublicProfilePage v-else-if="publicProfileToken" :api-request="api" :token="publicProfileToken" :theme="state.theme" @toggle-theme="toggleTheme" />
    <section v-else-if="adminFeatureAuthChecking || adminReturnAuthChecking" data-testid="admin-feature-auth-spinner" class="fixed inset-0 z-[190] grid min-h-screen place-items-center bg-paper-50 px-5 text-center text-stone-950 dark:bg-paper-900 dark:text-white">
      <div class="flex flex-col items-center">
        <div class="grid h-16 w-16 place-items-center rounded-2xl border border-court-200 bg-white shadow-soft dark:border-court-900 dark:bg-stone-900">
          <RefreshCw class="h-8 w-8 animate-spin text-court-600 dark:text-court-300" />
        </div>
        <p class="mt-5 text-lg font-black">{{ uiText('กำลังตรวจสอบสิทธิ์ผู้ดูแล') }}</p>
        <p class="mt-1 text-sm font-semibold text-stone-500 dark:text-stone-400">{{ adminFeaturePage ? `กำลังเปิด${adminFeaturePage === 'members' ? uiText('ระบบสมาชิก') : uiText('ระบบจองสนาม')}...` : uiText('กำลังกลับเข้าสู่ Admin Dashboard...') }}</p>
      </div>
    </section>
    <MemberAdminPage v-else-if="adminFeaturePage === 'members' && auth.user" :api-request="api" :auth="auth" :show-toast="showToast" :theme="state.theme" @toggle-theme="toggleTheme" />
    <BookingAdminPage v-else-if="adminFeaturePage === 'booking' && auth.user" :api-request="api" :auth="auth" :theme="state.theme" @toggle-theme="toggleTheme" />
    <AuthPage v-else-if="adminFeaturePage" v-bind="pageProps" />

    <SharedPlayersPage v-else-if="share.isPublic && share.view === 'players'" :state="state" :share="share" :money="money" :player-cost="playerCost" />
    <SharedQueuePage v-else-if="share.isPublic && share.view === 'queue'" :state="state" :share="share" :share-link="queueShareLink()" :player-name="playerName" :match-level-label="matchLevelLabel" @photos-ready="acknowledgeQueuePhotos" />

    <template v-else>
    <div class="match-workbench" :class="{ 'match-workbench-session': isAdmin && state.tab !== 'home', 'match-workbench-dashboard': isAdmin && state.tab === 'dashboard', 'match-workbench-owner': !isAdmin && auth.user, 'match-workbench-auth': !isAdmin && !auth.user }">
    <header v-if="showAppHeader && !isAdmin" class="match-topbar sticky top-0 z-30 border-b border-stone-200/80 bg-paper-50/80 dark:border-stone-700 dark:bg-paper-900/80">
      <div class="mx-auto flex h-16 max-w-7xl items-center justify-between gap-2 px-3 sm:gap-3 sm:px-4">
        <button class="flex min-w-0 items-center gap-2 text-left sm:gap-3" @click="isAdmin ? selectAdminTab('dashboard') : state.tab = 'home'">
          <img v-if="auth.branding?.logoData" :src="auth.branding.logoData" :alt="uiText('โลโก้ระบบ')" class="h-10 w-10 shrink-0 rounded-xl object-cover shadow-soft" />
          <span v-else class="grid h-10 w-10 shrink-0 place-items-center rounded-xl bg-gradient-to-br from-court-500 to-skycourt-500 text-white shadow-soft">
            <Medal class="h-5 w-5" />
          </span>
          <span class="hidden min-w-0 xs:block sm:block">
            <span class="block truncate text-base font-black leading-5 sm:text-lg">{{ auth.branding?.systemName || 'LiveMatch' }}</span>
            <span class="block truncate text-xs text-stone-500 dark:text-stone-400">{{ isAdmin ? currentTab.label : (auth.user ? 'Admin dashboard' : 'Admin access') }}</span>
          </span>
        </button>
        <div class="flex min-w-0 items-center gap-1.5 sm:gap-2">
          <InstallPwaButton />
          <button
            v-if="auth.user && !isAdmin"
            class="owner-coin-history inline-flex h-9 max-w-[4rem] items-center justify-center gap-1 rounded-md border border-shuttle-500 bg-shuttle-400 px-1.5 text-xs font-black uppercase text-stone-950 shadow-[0_8px_24px_rgba(245,197,66,0.28)] transition hover:bg-shuttle-300 dark:border-shuttle-600 dark:bg-shuttle-400 dark:text-stone-950 sm:h-10 sm:max-w-none sm:gap-2 sm:px-3"
            :title="uiText('ดูประวัติ coin')"
            @click="openCoinModal('history')"
          >
            <CreditCard class="h-4 w-4" />
            <span class="hidden sm:inline">COIN :</span>
            <span class="truncate tabular-nums">{{ Number(auth.user.coins || 0).toLocaleString('th-TH') }}</span>
          </button>
          <button
            v-if="auth.user && !isAdmin"
            class="owner-coin-shop grid h-9 w-9 place-items-center rounded-xl border border-court-200 bg-white text-court-700 transition hover:bg-court-500/10 dark:border-court-900 dark:bg-stone-800 dark:text-court-300 sm:inline-flex sm:h-10 sm:w-auto sm:gap-2 sm:px-3 sm:text-xs sm:font-black"
            :title="uiText('ซื้อ coin')"
            @click="openCoinModal('shop')"
          >
            <Coins class="h-4 w-4" />
            <span class="hidden sm:inline">{{ uiText('ซื้อ coin') }}</span>
          </button>
          <button
            v-if="auth.user && !isAdmin"
            class="owner-logout grid h-9 w-9 place-items-center rounded-xl border border-stone-200 bg-white text-stone-700 transition hover:bg-paper-100 dark:border-stone-700 dark:bg-stone-800 dark:text-stone-100 sm:h-10 sm:w-10"
            :title="uiText('ออกจากระบบ')"
            @click="logout"
          >
            <LogOut class="h-5 w-5" /><span v-if="auth.user" class="hidden lg:inline">{{ uiText('ออกจากระบบ') }}</span>
          </button>
          <button
            class="owner-language grid h-9 min-w-9 place-items-center rounded-md border border-stone-200 bg-white px-1.5 text-xs font-black text-stone-700 dark:border-stone-700 dark:bg-stone-800 dark:text-stone-100 sm:h-10 sm:min-w-10 sm:px-2"
            :title="language === 'th' ? 'Switch to English' : 'เปลี่ยนเป็นภาษาไทย'"
            @click="toggleLanguage"
          >
            {{ language === 'th' ? 'EN' : 'TH' }}
          </button>
          <button
            class="grid h-9 w-9 place-items-center rounded-md border border-stone-200 bg-white text-stone-700 dark:border-stone-700 dark:bg-stone-800 dark:text-stone-100 sm:h-10 sm:w-10"
            :title="state.theme === 'dark' ? 'Light mode' : 'Dark mode'"
            @click="toggleTheme"
          >
            <Sun v-if="state.theme === 'dark'" class="h-5 w-5" />
            <Moon v-else class="h-5 w-5" />
          </button>
        </div>
      </div>
    </header>
    <header v-if="isAdmin && state.tab !== 'home'" class="match-session-bar">
      <div class="match-session-brand">
        <button type="button" class="match-session-control match-session-back" :title="uiText('กลับ Admin dashboard')" :aria-label="uiText('กลับ Admin dashboard')" @click="backToAdminDashboard">
          <ArrowLeft class="h-5 w-5" />
        </button>
        <button type="button" class="match-session-logo" :title="uiText('แดชบอร์ด')" @click="selectAdminTab('dashboard')">
          <img v-if="auth.branding?.logoData" :src="auth.branding.logoData" :alt="uiText('โลโก้ระบบ')" class="match-session-logo-image" />
          <span v-else class="match-session-logo-image match-session-logo-fallback"><Medal class="h-5 w-5" /></span>
          <span class="match-session-brand-text">
            <strong>{{ auth.branding?.systemName || 'LiveMatch' }}</strong>
            <small>{{ state.session.name }}</small>
          </span>
        </button>
      </div>
      <nav class="match-sidebar match-session-nav hidden lg:flex" :aria-label="uiText('เมนู Match')">
        <button
          v-for="tab in adminTabs"
          :key="tab.id"
          class="match-nav-item flex h-10 shrink-0 items-center gap-2 rounded-md px-3 text-sm font-semibold transition"
          :class="{ 'match-nav-active': state.tab === tab.id }"
          :aria-current="state.tab === tab.id ? 'page' : undefined"
          @click="selectAdminTab(tab.id)"
        >
          <component :is="tab.icon" class="h-4 w-4" />
          {{ uiText(tab.label) }}
        </button>
      </nav>
      <div class="match-session-tools">
        <InstallPwaButton />
        <button v-if="auth.user" type="button" class="match-session-control match-session-announcements" :title="uiText('ประกาศ')" :aria-label="uiText('เปิดรายการประกาศ')" @click="openDashboardAnnouncements">
          <Volume2 class="h-4 w-4" />
          <span class="match-session-announcement-label">{{ uiText('ประกาศ') }}</span>
          <span v-if="dashboardAnnouncements().length" class="match-session-announcement-count">{{ dashboardAnnouncements().length }}</span>
        </button>
        <button type="button" class="match-session-control match-session-language" :title="language === 'th' ? 'Switch to English' : 'เปลี่ยนเป็นภาษาไทย'" @click="toggleLanguage">
          {{ language === 'th' ? 'EN' : 'TH' }}
        </button>
        <button type="button" class="match-session-control" :title="state.theme === 'dark' ? 'Light mode' : 'Dark mode'" :aria-label="state.theme === 'dark' ? 'Light mode' : 'Dark mode'" @click="toggleTheme">
          <Sun v-if="state.theme === 'dark'" class="h-5 w-5" />
          <Moon v-else class="h-5 w-5" />
        </button>
      </div>
    </header>

    <main class="match-workbench-main mx-auto max-w-7xl px-4 pb-28 pt-4 lg:pb-8 md:pt-5">
      <AuthPage v-if="!auth.user && !isAdmin" v-bind="pageProps" />

      <div v-else-if="auth.user && auth.restoringNavigation" class="py-16 text-center text-sm font-semibold text-stone-500">{{ uiText('กำลังเปิด Session เดิม...') }}</div>
      <AdminSupervisorPage v-else-if="auth.user && !isAdmin" v-bind="pageProps" />

      <div v-if="ui.loadingTab" class="mb-3 rounded-md border border-court-200 bg-court-500/10 p-3 text-sm font-bold text-court-700 dark:border-court-900/60 dark:text-court-300">
        {{ uiText('กำลังโหลดข้อมูลล่าสุด...') }}
      </div>

      <div v-if="isAdmin && isSessionReadOnly" class="match-session-notice" role="status">
        <div class="match-session-notice-message">
          <Clock3 class="h-5 w-5 shrink-0" aria-hidden="true" />
          <span>{{ uiText(sessionReadOnlyMessage) }}</span>
        </div>
        <button type="button" class="match-session-notice-action" @click="backToAdminDashboard">
          <Plus class="h-4 w-4 shrink-0" aria-hidden="true" />
          {{ uiText('สร้าง session ใหม่') }}
        </button>
      </div>

      <HomePage v-if="isAdmin && state.tab === 'home'" v-bind="pageProps" />

      <DashboardPage v-if="isAdmin && state.tab === 'dashboard'" v-bind="pageProps" />

      <PlayersPage v-if="isAdmin && state.tab === 'players'" v-bind="pageProps" />

      <LiveMatchPage v-if="isAdmin && state.tab === 'livematch'" v-bind="pageProps" />

      <QueuePage
        v-if="isAdmin && state.tab === 'queue'"
        :state="state"
        :forms="forms"
        :match-level-label="matchLevelLabel"
        :open-queue-qr="openQueueQr"
        :start-match="startMatchApi"
        :announce-queued-match="announceQueuedMatch"
        :cancel-queued-match="cancelQueuedMatchApi"
        :player-name="playerName"
        :available-court-names="availableCourtNames"
        :active-shuttle-brands="activeShuttleBrands"
        :save-settings="saveSettingsApi"
        :is-session-read-only="isSessionReadOnly"
      />

      <LiveBoardPage v-if="isAdmin && state.tab === 'liveboard'" v-bind="pageProps" />

      <HistoryPage v-if="isAdmin && state.tab === 'history'" v-bind="pageProps" />

      <SettingsPage v-if="isAdmin && state.tab === 'settings'" v-bind="pageProps" />

      <LiveShareHoursPage v-if="isAdmin && state.tab === 'liveShareHours' && isLiveShare" v-bind="pageProps" :player-cost="liveShareHourlyPlayerCost" />

      <HelpPage v-if="isAdmin && state.tab === 'help'" v-bind="pageProps" />
    </main>

    <nav
      v-if="isAdmin"
      class="match-mobile-nav fixed inset-x-0 bottom-0 z-30 border-t border-stone-200 bg-paper-50/85 px-2 pb-[max(0.65rem,env(safe-area-inset-bottom))] pt-2 dark:border-stone-700 dark:bg-paper-900/85 lg:hidden"
      :aria-label="uiText('เมนู Match มือถือ')"
    >
      <div class="match-mobile-nav-items mx-auto grid max-w-3xl gap-1">
        <button
          v-for="tab in mobileTabs"
          :key="tab.id"
          class="flex min-w-0 flex-col items-center justify-center gap-1 rounded-lg text-[11px] font-semibold leading-none transition"
          :class="state.tab === tab.id ? 'bg-court-500 text-white shadow-soft dark:bg-court-500 dark:text-white' : 'text-stone-500 active:bg-stone-100 dark:text-stone-400 dark:active:bg-stone-800'"
          :aria-current="state.tab === tab.id ? 'page' : undefined"
          @click="selectAdminTab(tab.id)"
        >
          <component :is="tab.icon" class="h-5 w-5 shrink-0" />
          <span class="max-w-full truncate">{{ uiText(tab.label) }}</span>
        </button>
      </div>
    </nav>
    </div>

    <MatchSetupModal v-if="isAdmin && (ui.showCouponModal || ui.showCoupleModal)" v-bind="pageProps" />

    <ManualTeamModal
      v-if="isAdmin && ui.showManualTeamModal"
      :state="state"
      :players="availablePlayers"
      :create-manual-match="createManualMatchApi"
      :is-session-read-only="isSessionReadOnly"
      @close="ui.showManualTeamModal = false"
    />

    <div v-if="ui.showCoinModal" class="match-dialog-backdrop sport-modal-backdrop fixed inset-0 z-40 grid place-items-end bg-stone-950/55 backdrop-blur-sm sm:place-items-center sm:p-4">
      <div v-sport-modal-focus role="dialog" aria-modal="true" aria-labelledby="sport-coin-title" class="sport-modal sport-coin-modal flex h-[100dvh] w-full flex-col overflow-hidden bg-paper-50 shadow-2xl dark:bg-stone-900 sm:h-auto sm:max-h-[92vh] sm:max-w-6xl sm:rounded-2xl sm:border sm:border-stone-200 dark:sm:border-stone-700">
        <header class="sport-modal-header shrink-0 border-b border-stone-200 bg-white px-4 py-4 dark:border-stone-700 dark:bg-stone-900 sm:px-6">
          <div class="flex items-start justify-between gap-3">
            <div class="flex min-w-0 items-center gap-3">
              <span class="grid h-11 w-11 shrink-0 place-items-center rounded-xl bg-shuttle-400 text-stone-950"><Coins class="h-5 w-5" /></span>
              <div class="min-w-0">
                <h2 id="sport-coin-title" class="text-xl font-black">{{ uiText('Coin และแพ็กเกจ') }}</h2>
                <p class="mt-0.5 text-xs font-semibold text-stone-500 dark:text-stone-400">{{ uiText('เลือกแพ็กเกจ ชำระเงิน และส่งสลิปในที่เดียว') }}</p>
                <span class="mt-2 inline-flex rounded-md bg-paper-100 px-2 py-1 text-[11px] font-black text-stone-600 dark:bg-stone-800 dark:text-stone-300 sm:hidden">{{ uiText('Coin คงเหลือ') }} {{ Number(auth.user?.coins || 0).toLocaleString('th-TH') }}</span>
              </div>
            </div>
            <div class="flex items-center gap-2">
              <div class="hidden rounded-lg bg-paper-100 px-3 py-2 text-right dark:bg-stone-800 sm:block">
                <p class="text-[10px] font-black uppercase tracking-wide text-stone-400">{{ uiText('Coin คงเหลือ') }}</p>
                <p class="text-lg font-black tabular-nums">{{ Number(auth.user?.coins || 0).toLocaleString('th-TH') }}</p>
              </div>
              <button class="grid h-10 w-10 place-items-center rounded-lg border border-stone-200 text-stone-500 transition hover:bg-paper-100 disabled:cursor-not-allowed disabled:opacity-40 dark:border-stone-700 dark:hover:bg-stone-800" :aria-label="uiText('ปิด modal')" :disabled="forms.coinOrderSubmitting" @click="ui.showCoinModal = false"><X class="h-4 w-4" /></button>
            </div>
          </div>

          <nav class="sport-modal-tabs mt-4 grid grid-cols-3 gap-1 rounded-lg bg-paper-100 p-1 dark:bg-stone-800" :aria-label="uiText('เมนู Coin และแพ็กเกจ')">
            <button type="button" class="inline-flex h-10 items-center justify-center gap-2 rounded-md text-xs font-black transition sm:text-sm" :aria-pressed="forms.coinModalMode === 'shop'" :class="forms.coinModalMode === 'shop' ? 'bg-white text-stone-900 shadow-sm dark:bg-stone-700 dark:text-white' : 'text-stone-500'" @click="openCoinModal('shop')"><Coins class="h-4 w-4" />{{ uiText('ซื้อแพ็กเกจ') }}</button>
            <button type="button" class="inline-flex h-10 items-center justify-center gap-2 rounded-md text-xs font-black transition sm:text-sm" :aria-pressed="forms.coinModalMode === 'orders'" :class="forms.coinModalMode === 'orders' ? 'bg-white text-stone-900 shadow-sm dark:bg-stone-700 dark:text-white' : 'text-stone-500'" @click="forms.coinModalMode = 'orders'"><ClipboardList class="h-4 w-4" />{{ uiText('รายการชำระ') }}</button>
            <button type="button" class="inline-flex h-10 items-center justify-center gap-2 rounded-md text-xs font-black transition sm:text-sm" :aria-pressed="forms.coinModalMode === 'history'" :class="forms.coinModalMode === 'history' ? 'bg-white text-stone-900 shadow-sm dark:bg-stone-700 dark:text-white' : 'text-stone-500'" @click="forms.coinModalMode = 'history'"><History class="h-4 w-4" />{{ uiText('ประวัติ Coin') }}</button>
          </nav>
        </header>

        <main ref="coinModalBody" class="sport-modal-body min-h-0 flex-1 overflow-y-auto px-4 py-4 sm:px-6 sm:py-5">
          <section v-if="forms.coinModalMode === 'shop'" class="grid gap-5 lg:grid-cols-[minmax(0,1fr)_22rem]">
            <div class="min-w-0">
              <div class="sport-coin-steps mb-4 grid grid-cols-3 gap-2 text-center text-[11px] font-black text-stone-500">
                <div class="rounded-lg bg-white px-2 py-2 dark:bg-stone-800"><span class="mr-1 text-court-600">1</span>{{ uiText('เลือกแพ็กเกจ') }}</div>
                <div class="rounded-lg bg-white px-2 py-2 dark:bg-stone-800"><span class="mr-1 text-court-600">2</span>{{ uiText('สแกนจ่าย') }}</div>
                <div class="rounded-lg bg-white px-2 py-2 dark:bg-stone-800"><span class="mr-1 text-court-600">3</span>{{ uiText('ส่งสลิป') }}</div>
              </div>

              <div class="sport-coin-catalog rounded-xl border border-stone-200 bg-white p-3 dark:border-stone-700 dark:bg-stone-900">
                <nav class="sport-modal-tabs grid grid-cols-2 gap-1 rounded-lg bg-paper-100 p-1 dark:bg-stone-800" :aria-label="uiText('ประเภทสินค้า')">
                  <button type="button" class="h-11 rounded-md text-sm font-black transition" :aria-pressed="forms.coinShopTab === 'coin'" :class="forms.coinShopTab === 'coin' ? 'bg-white text-stone-900 shadow-sm dark:bg-stone-700 dark:text-white' : 'text-stone-500'" @click="forms.coinShopTab = 'coin'">{{ uiText('เติม Coin') }}</button>
                  <button type="button" class="h-11 rounded-md text-sm font-black transition" :aria-pressed="forms.coinShopTab === 'subscription'" :class="forms.coinShopTab === 'subscription' ? 'bg-white text-stone-900 shadow-sm dark:bg-stone-700 dark:text-white' : 'text-stone-500'" @click="forms.coinShopTab = 'subscription'">{{ uiText('แพ็กเกจรายเดือน') }}</button>
                </nav>

                <div v-if="forms.coinShopTab === 'coin'" class="mt-3 grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
                  <button v-for="pkg in auth.coinPackages" :key="pkg.id" type="button" class="sport-modal-choice relative min-h-40 rounded-xl border p-4 text-left transition" :aria-pressed="forms.coinSelectedPackageId === pkg.id" :class="forms.coinSelectedPackageId === pkg.id ? 'border-shuttle-500 bg-shuttle-400/10 ring-2 ring-shuttle-500/15' : 'border-stone-200 hover:border-stone-300 hover:bg-paper-50 dark:border-stone-700 dark:hover:bg-stone-800'" @click="forms.coinSelectedPackageId = pkg.id">
                    <span v-if="forms.coinSelectedPackageId === pkg.id" class="absolute right-3 top-3 grid h-6 w-6 place-items-center rounded-full bg-shuttle-400 text-stone-950"><Check class="h-3.5 w-3.5" /></span>
                    <p class="pr-8 text-base font-black">{{ pkg.name }}</p>
                    <p class="mt-3 text-2xl font-black tabular-nums">฿{{ Number(pkg.priceThb || 0).toLocaleString('th-TH') }}</p>
                    <p class="mt-3 text-sm font-black text-shuttle-700 dark:text-shuttle-300">{{ uiText('รับ') }} {{ Number(pkg.coins || 0).toLocaleString('th-TH') }} Coin</p>
                    <span v-if="pkg.bonusText" class="mt-2 inline-flex rounded-md bg-court-500/10 px-2 py-1 text-[11px] font-black text-court-700 dark:text-court-300">{{ pkg.bonusText }}</span>
                  </button>
                </div>
                <p v-if="forms.coinShopTab === 'coin' && !auth.coinPackages.length" class="mt-3 rounded-lg bg-paper-100 p-5 text-center text-sm font-semibold text-stone-500 dark:bg-stone-800">{{ uiText('ยังไม่มีโปรโมชัน Coin') }}</p>

                <div v-if="forms.coinShopTab === 'subscription'" class="mt-3 grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
                  <button v-for="pkg in auth.subscriptionPackages" :key="pkg.id" type="button" class="sport-modal-choice relative min-h-40 rounded-xl border p-4 text-left transition" :aria-pressed="forms.subscriptionSelectedPackageId === pkg.id" :class="forms.subscriptionSelectedPackageId === pkg.id ? 'border-court-500 bg-court-500/10 ring-2 ring-court-500/15' : 'border-stone-200 hover:border-stone-300 hover:bg-paper-50 dark:border-stone-700 dark:hover:bg-stone-800'" @click="forms.subscriptionSelectedPackageId = pkg.id">
                    <span v-if="forms.subscriptionSelectedPackageId === pkg.id" class="absolute right-3 top-3 grid h-6 w-6 place-items-center rounded-full bg-court-500 text-white"><Check class="h-3.5 w-3.5" /></span>
                    <p class="pr-8 text-base font-black">{{ pkg.name }}</p>
                    <p class="mt-3 text-2xl font-black tabular-nums">฿{{ Number(pkg.priceThb || 0).toLocaleString('th-TH') }}</p>
                    <p class="mt-3 text-sm font-black text-court-700 dark:text-court-300">{{ Number(pkg.totalSessions || 0).toLocaleString('th-TH') }} Session · {{ Number(pkg.durationDays || 0).toLocaleString('th-TH') }} {{ uiText('วัน') }}</p>
                    <span v-if="pkg.bonusText" class="mt-2 inline-flex rounded-md bg-court-500/10 px-2 py-1 text-[11px] font-black text-court-700 dark:text-court-300">{{ pkg.bonusText }}</span>
                  </button>
                </div>
                <p v-if="forms.coinShopTab === 'subscription' && !auth.subscriptionPackages.length" class="mt-3 rounded-lg bg-paper-100 p-5 text-center text-sm font-semibold text-stone-500 dark:bg-stone-800">{{ uiText('ยังไม่มีแพ็กเกจรายเดือนเปิดขาย') }}</p>
              </div>

              <div v-if="forms.coinShopTab === 'subscription' && auth.subscriptionEligibility?.renewal" class="mt-3 rounded-lg border border-amber-200 bg-amber-50 px-4 py-3 text-sm font-bold text-amber-900 dark:border-amber-900 dark:bg-amber-950/30 dark:text-amber-200">
                {{ uiText('ต่ออายุล่วงหน้า · รอบใหม่คาดว่าจะเริ่มวันที่') }} {{ auth.subscriptionEligibility.estimatedStartDate }} {{ uiText('หลังรอบเดิมสิ้นสุด') }} {{ auth.subscriptionEligibility.currentEndDate }}
              </div>
              <div v-if="forms.coinShopTab === 'subscription' && !auth.subscriptionEligibility?.canPurchase" class="mt-3 rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm font-bold text-red-700 dark:border-red-900 dark:bg-red-950/30 dark:text-red-200">{{ auth.subscriptionEligibility?.reason || uiText('ยังไม่สามารถซื้อแพ็กเกจรายเดือนได้') }}</div>
            </div>

            <aside class="sport-coin-payment h-max rounded-xl border border-stone-200 bg-white p-4 dark:border-stone-700 dark:bg-stone-900 lg:sticky lg:top-0">
              <div class="flex items-start justify-between gap-3 border-b border-stone-100 pb-3 dark:border-stone-800">
                <div>
                  <p class="text-xs font-black text-stone-400">{{ uiText('ยอดชำระ') }}</p>
                  <p class="mt-1 text-3xl font-black tabular-nums">฿{{ Number(selectedShopPackage()?.priceThb || 0).toLocaleString('th-TH') }}</p>
                </div>
                <span class="rounded-md bg-paper-100 px-2 py-1 text-xs font-black text-stone-500 dark:bg-stone-800">{{ forms.coinShopTab === 'subscription' ? uiText('รายเดือน') : 'Coin' }}</span>
              </div>
              <p class="mt-3 font-black">{{ selectedShopPackage()?.name || uiText('กรุณาเลือกแพ็กเกจ') }}</p>
              <p class="mt-1 text-xs font-semibold text-stone-500 dark:text-stone-400">
                <template v-if="forms.coinShopTab === 'subscription'">{{ Number(selectedShopPackage()?.totalSessions || 0).toLocaleString('th-TH') }} Session · {{ Number(selectedShopPackage()?.durationDays || 0).toLocaleString('th-TH') }} {{ uiText('วัน') }}</template>
                <template v-else>{{ uiText('รับ') }} {{ Number(selectedShopPackage()?.coins || 0).toLocaleString('th-TH') }} Coin</template>
              </p>

              <div class="mt-4 grid min-h-52 place-items-center rounded-xl bg-paper-100 p-3 dark:bg-stone-800">
                <img v-if="forms.coinPaymentQrDataUrl" :src="forms.coinPaymentQrDataUrl" :alt="uiText('PromptPay QR ตามยอด')" class="h-48 w-48 rounded-lg bg-white object-contain p-2" />
                <img v-else-if="auth.coinPaymentQrImage" :src="auth.coinPaymentQrImage" :alt="uiText('QR ชำระเงินสำรอง')" class="h-48 w-48 rounded-lg bg-white object-contain p-2" />
                <p v-else class="max-w-48 text-center text-sm font-bold text-stone-500">{{ uiText('Backoffice ยังไม่ได้ตั้ง PromptPay หรือ QR สำรอง') }}</p>
              </div>
              <p class="mt-2 text-center text-[11px] font-bold" :class="forms.coinPaymentQrDataUrl ? 'text-court-700 dark:text-court-300' : 'text-amber-700 dark:text-amber-300'">{{ forms.coinPaymentQrDataUrl ? uiText('QR สร้างตามยอดแพ็กเกจนี้แล้ว') : uiText('กรุณาโอนตามยอดที่แสดง') }}</p>

              <label class="mt-4 flex min-h-20 cursor-pointer items-center justify-center gap-3 rounded-xl border border-dashed border-stone-300 px-3 text-center text-sm font-black transition hover:border-court-500 hover:bg-court-500/5 dark:border-stone-700">
                <Upload class="h-5 w-5 text-court-600" />
                <span>{{ forms.coinSlipImage ? uiText('เปลี่ยนรูปสลิป') : uiText('เลือกรูปสลิป') }}</span>
                <input type="file" accept="image/*" class="sr-only" :aria-label="forms.coinSlipImage ? uiText('เปลี่ยนรูปสลิป') : uiText('เลือกรูปสลิป')" :disabled="forms.coinOrderSubmitting" @change="handleCoinSlipFile" />
              </label>
              <img v-if="forms.coinSlipImage" :src="forms.coinSlipImage" :alt="uiText('สลิปที่เลือก')" class="mt-3 h-28 w-full rounded-lg border border-stone-200 bg-paper-100 object-contain dark:border-stone-700 dark:bg-stone-800" />
            </aside>
          </section>

          <section v-else-if="forms.coinModalMode === 'orders'" class="sport-coin-list mx-auto grid max-w-3xl gap-3">
            <div class="mb-1 flex items-end justify-between gap-3">
              <div><h3 class="text-lg font-black">{{ uiText('รายการชำระเงิน') }}</h3><p class="mt-1 text-sm font-semibold text-stone-500">{{ uiText('ตรวจสอบสถานะสลิปและสิทธิ์ที่ได้รับ') }}</p></div>
              <span class="rounded-md bg-white px-3 py-1 text-xs font-black dark:bg-stone-800">{{ auth.coinOrders.length }} {{ uiText('รายการ') }}</span>
            </div>
            <article v-for="order in auth.coinOrders" :key="order.id" class="rounded-xl border border-stone-200 bg-white p-4 dark:border-stone-700 dark:bg-stone-900">
              <div class="flex items-start justify-between gap-3">
                <div class="min-w-0"><p class="font-black break-words">{{ order.packageName || order.packageId }}</p><p class="mt-1 text-xs font-semibold text-stone-500">{{ order.createdAt }} · {{ order.productType === 'subscription' ? uiText('แพ็กเกจรายเดือน') : uiText('เติม Coin') }}</p></div>
                <span class="shrink-0 rounded-md px-2 py-1 text-xs font-black" :class="coinOrderStatusClass(order.status)">{{ uiText(coinOrderStatusText(order.status)) }}</span>
              </div>
              <div class="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-3">
                <div class="rounded-lg bg-paper-100 p-3 dark:bg-stone-800"><p class="text-[10px] font-black text-stone-400">{{ uiText('ยอดชำระ') }}</p><p class="mt-1 font-black">฿{{ Number(order.priceThb || 0).toLocaleString('th-TH') }}</p></div>
                <div class="rounded-lg bg-paper-100 p-3 dark:bg-stone-800"><p class="text-[10px] font-black text-stone-400">{{ uiText('ได้รับ') }}</p><p class="mt-1 font-black text-court-700 dark:text-court-300">{{ order.productType === 'subscription' ? `${Number(order.totalSessions || 0).toLocaleString('th-TH')} Session` : `${Number(order.coins || 0).toLocaleString('th-TH')} Coin` }}</p></div>
                <div class="col-span-2 rounded-lg bg-paper-100 p-3 dark:bg-stone-800 sm:col-span-1"><p class="text-[10px] font-black text-stone-400">{{ uiText('เลขรายการ') }}</p><p class="mt-1 break-all text-xs font-black">{{ order.id }}</p></div>
              </div>
              <p v-if="order.note" class="mt-3 text-xs font-semibold text-stone-500">{{ order.note }}</p>
            </article>
            <p v-if="!auth.coinOrders.length" class="rounded-xl bg-white p-8 text-center text-sm font-semibold text-stone-500 dark:bg-stone-800">{{ uiText('ยังไม่มีรายการชำระเงิน') }}</p>
          </section>

          <section v-else class="sport-coin-list sport-coin-ledger mx-auto grid max-w-3xl gap-3">
            <div class="mb-1 flex items-end justify-between gap-3"><div><h3 class="text-lg font-black">{{ uiText('ประวัติ Coin') }}</h3><p class="mt-1 text-sm font-semibold text-stone-500">{{ uiText('รายการเติมและใช้ Coin ของบัญชีนี้') }}</p></div><span class="rounded-lg bg-shuttle-400 px-3 py-2 text-sm font-black text-stone-950">{{ uiText('คงเหลือ') }} {{ Number(auth.user?.coins || 0).toLocaleString('th-TH') }}</span></div>
            <article v-for="item in auth.coinLedger" :key="item.id" class="flex items-center justify-between gap-4 rounded-xl border border-stone-200 bg-white p-4 dark:border-stone-700 dark:bg-stone-900">
              <div class="min-w-0"><p class="font-black" :class="item.delta > 0 ? 'text-court-700 dark:text-court-300' : 'text-red-700 dark:text-red-300'">{{ uiText(coinReasonText(item)) }}</p><p class="mt-1 text-xs font-semibold text-stone-500">{{ item.createdAt }} {{ uiText('· คงเหลือ') }} {{ Number(item.balance || 0).toLocaleString('th-TH') }}</p></div>
              <p class="shrink-0 text-lg font-black tabular-nums" :class="item.delta > 0 ? 'text-court-700 dark:text-court-300' : 'text-red-700 dark:text-red-300'">{{ item.delta > 0 ? '+' : '' }}{{ item.delta }}</p>
            </article>
            <p v-if="auth.coinLedgerLoading && !auth.coinLedger.length" class="p-4 text-center text-sm text-stone-500">{{ uiText('กำลังโหลดประวัติ Coin...') }}</p>
            <p v-else-if="!auth.coinLedger.length" class="rounded-xl bg-white p-8 text-center text-sm font-semibold text-stone-500 dark:bg-stone-800">{{ uiText('ยังไม่มีประวัติ Coin') }}</p>
            <nav v-if="auth.coinLedgerPagination?.totalPages > 1" class="flex items-center justify-between gap-2 text-sm font-bold">
              <button class="rounded-md border px-3 py-2 disabled:opacity-40" :disabled="auth.coinLedgerLoading || auth.coinLedgerPagination.page <= 1" @click="loadMatchCoinLedger(auth.coinLedgerPagination.page - 1)">{{ uiText('ก่อนหน้า') }}</button>
              <span>{{ uiText('หน้า') }} {{ auth.coinLedgerPagination.page }} / {{ auth.coinLedgerPagination.totalPages }}</span>
              <button class="rounded-md border px-3 py-2 disabled:opacity-40" :disabled="auth.coinLedgerLoading || auth.coinLedgerPagination.page >= auth.coinLedgerPagination.totalPages" @click="loadMatchCoinLedger(auth.coinLedgerPagination.page + 1)">{{ uiText('ถัดไป') }}</button>
            </nav>
          </section>
        </main>
        <footer class="sport-modal-footer sport-coin-footer">
          <template v-if="forms.coinModalMode === 'shop'">
              <p v-if="forms.coinOrderStatus" class="sport-coin-status rounded-lg bg-paper-100 px-3 py-2 text-sm font-bold text-stone-600 dark:bg-stone-800 dark:text-stone-300">{{ uiText(forms.coinOrderStatus) }}</p>
            <div class="sport-coin-checkout"><span>{{ uiText('ยอดชำระ') }}</span><strong>฿{{ Number(selectedShopPackage()?.priceThb || 0).toLocaleString('th-TH') }}</strong></div>
            <div class="sport-modal-actions">
              <button type="button" class="sport-modal-secondary" :disabled="forms.coinOrderSubmitting" @click="ui.showCoinModal = false">{{ uiText('ปิด') }}</button>
              <button class="sport-modal-primary inline-flex h-12 items-center justify-center gap-2 rounded-lg bg-court-500 px-4 font-black text-white transition hover:bg-court-600 disabled:cursor-not-allowed disabled:opacity-40" :disabled="!canSubmitShopOrder" @click="submitCoinOrder">
                <RefreshCw v-if="forms.coinOrderSubmitting" class="h-4 w-4 animate-spin" />
                {{ forms.coinOrderSubmitting ? uiText('กำลังส่งและตรวจสอบ...') : uiText('ส่งสลิปตรวจสอบ') }}
              </button>
            </div>
          </template>
          <button v-else type="button" class="sport-modal-secondary" :disabled="forms.coinOrderSubmitting" @click="ui.showCoinModal = false">{{ uiText('ปิด') }}</button>
        </footer>
      </div>
    </div>

    <div v-if="ui.showDashboardAnnouncementsModal" class="match-dialog-backdrop sport-modal-backdrop fixed inset-0 z-50 grid place-items-end bg-black/55 p-3 backdrop-blur-sm sm:place-items-center" role="dialog" aria-modal="true" aria-labelledby="dashboard-announcement-title" @click.self="closeDashboardAnnouncements">
      <section v-sport-modal-focus ref="dashboardAnnouncementModal" class="sport-modal sport-announcement-modal flex max-h-[88vh] w-full max-w-xl flex-col overflow-hidden rounded-xl border border-stone-200 bg-white shadow-2xl dark:border-stone-700 dark:bg-stone-900">
        <header class="sport-modal-header flex shrink-0 items-start justify-between gap-3 border-b border-stone-200 p-4 dark:border-stone-700">
          <div>
            <p class="text-xs font-black uppercase tracking-[0.16em] text-amber-700 dark:text-amber-300">{{ t('ประกาศ', 'Announcement') }}</p>
            <h2 id="dashboard-announcement-title" class="mt-1 text-xl font-black">{{ uiText('ประกาศส่วนกลาง') }}</h2>
            <p class="mt-1 text-sm font-semibold text-stone-500">{{ uiText('เลือกข้อความที่ต้องการอ่านออกเสียง') }}</p>
          </div>
          <button class="grid h-10 w-10 shrink-0 place-items-center rounded-md border border-stone-200 dark:border-stone-700" :aria-label="uiText('ปิดประกาศ')" @click="closeDashboardAnnouncements"><X class="h-4 w-4" /></button>
        </header>
        <div class="sport-modal-body min-h-0 flex-1 space-y-3 overflow-y-auto p-4">
          <article v-for="(announcement, index) in dashboardAnnouncements()" :key="`${index}-${announcement}`" class="sport-announcement-row grid gap-3 rounded-lg border border-stone-200 p-3 dark:border-stone-700 sm:grid-cols-[auto_1fr_auto] sm:items-center">
            <span class="grid h-10 w-10 place-items-center rounded-md bg-amber-100 text-sm font-black text-amber-800 dark:bg-amber-950/40 dark:text-amber-300">{{ index + 1 }}</span>
            <p class="min-w-0 whitespace-pre-wrap text-sm font-semibold leading-relaxed">{{ announcement }}</p>
            <button class="sport-modal-primary inline-flex h-10 items-center justify-center gap-2 rounded-md bg-court-500 px-3 text-sm font-black text-white disabled:cursor-not-allowed disabled:opacity-50" :disabled="forms.dashboardAnnouncementPlayingIndex === index" @click="announceDashboardAnnouncement(announcement, index)">
              <RefreshCw v-if="forms.dashboardAnnouncementPlayingIndex === index" class="h-4 w-4 animate-spin" />
              <Volume2 v-else class="h-4 w-4" />
              {{ forms.dashboardAnnouncementPlayingIndex === index ? uiText('กำลังอ่าน...') : uiText('อ่านประกาศ') }}
            </button>
          </article>
          <div v-if="!dashboardAnnouncements().length" class="grid min-h-48 place-content-center text-center">
            <Volume2 class="mx-auto h-10 w-10 text-stone-300 dark:text-stone-600" />
            <p class="mt-3 font-black">{{ uiText('ยังไม่มีประกาศ') }}</p>
            <p class="mt-1 text-sm font-semibold text-stone-500">{{ uiText('เพิ่มประกาศได้จากเมนูค่าเริ่มต้น → ประกาศ') }}</p>
          </div>
          <p v-if="forms.dashboardAnnouncementStatus" class="rounded-md bg-amber-50 p-3 text-sm font-bold text-amber-800 dark:bg-amber-950/30 dark:text-amber-200">{{ uiText(forms.dashboardAnnouncementStatus) }}</p>
        </div>
        <footer class="sport-modal-footer shrink-0 border-t border-stone-200 p-3 dark:border-stone-700">
          <button class="sport-modal-secondary h-11 w-full rounded-md border border-stone-200 font-black dark:border-stone-700" @click="closeDashboardAnnouncements">{{ uiText('ปิด') }}</button>
        </footer>
      </section>
    </div>

    <div v-if="ui.showQrModal" class="match-dialog-backdrop fixed inset-0 z-40 grid place-items-end bg-black/40 p-3 sm:place-items-center">
      <div class="w-full max-w-md rounded-lg bg-white p-4 shadow-soft dark:bg-stone-900">
        <div class="flex items-start justify-between gap-3">
          <div>
            <h2 class="text-lg font-black">{{ uiText(forms.qrTitle) }}</h2>
            <p class="mt-1 text-sm font-semibold text-stone-500 dark:text-stone-400">{{ uiText('สแกนเพื่อเปิดลิงก์ หรือคัดลอกลิงก์ด้านล่าง') }}</p>
          </div>
          <button class="grid h-9 w-9 place-items-center rounded-md border border-stone-200 dark:border-stone-700" :aria-label="uiText('ปิด modal')" @click="ui.showQrModal = false">
            <X class="h-4 w-4" />
          </button>
        </div>

        <div class="mt-4 grid place-items-center rounded-lg bg-paper-100 p-4 dark:bg-stone-800">
          <img v-if="forms.qrDataUrl" :src="forms.qrDataUrl" alt="QR code" class="h-64 w-64 rounded-md bg-white p-2" />
        </div>

        <input
          :value="forms.qrLink"
          readonly
          class="mt-3 h-10 w-full rounded-md border border-stone-200 bg-paper-50 px-3 text-xs text-stone-500 dark:border-stone-700 dark:bg-stone-800"
        />
        <p v-if="forms.qrStatus" class="mt-2 text-sm font-bold text-court-700 dark:text-court-300">{{ uiText(forms.qrStatus) }}</p>

        <div class="mt-4 grid grid-cols-2 gap-2">
          <button class="h-11 rounded-md border border-stone-200 font-bold dark:border-stone-700" @click="ui.showQrModal = false">{{ uiText('กลับ') }}</button>
          <button class="inline-flex h-11 items-center justify-center gap-2 rounded-md bg-court-500 font-bold text-white" @click="copyQrLink">
            <Copy class="h-4 w-4" />
            {{ uiText('คัดลอกลิงก์') }}
          </button>
        </div>
      </div>
    </div>
    </template>
  </div>
</template>
