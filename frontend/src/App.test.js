import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { reactive } from 'vue'
import App from './App.vue'
import AdminSupervisorPage from './pages/AdminSupervisorPage.vue'
import MatchSetupModal from './components/MatchSetupModal.vue'
import ManualTeamModal from './components/ManualTeamModal.vue'
import LineArt from './components/LineArt.vue'
import SupportIssueModal from './components/SupportIssueModal.vue'
import AuthPage from './pages/AuthPage.vue'
import BackofficePage from './pages/BackofficePage.vue'
import DashboardPage from './pages/DashboardPage.vue'
import HelpPage from './pages/HelpPage.vue'
import HistoryPage from './pages/HistoryPage.vue'
import LiveBoardPage from './pages/LiveBoardPage.vue'
import LiveMatchPage from './pages/LiveMatchPage.vue'
import LiveShareHoursPage from './pages/LiveShareHoursPage.vue'
import PlayersPage from './pages/PlayersPage.vue'
import QueuePage from './pages/QueuePage.vue'
import SettingsPage from './pages/SettingsPage.vue'
import SharedPlayersPage from './pages/SharedPlayersPage.vue'
import SharedQueuePage from './pages/SharedQueuePage.vue'
import { applyStoredTheme } from './theme'
import { setLanguage } from './i18n'

vi.mock('qrcode', () => ({
  default: { toDataURL: vi.fn((value) => Promise.resolve(`data:image/png;base64,${btoa(value)}`)) }
}))

beforeEach(() => {
  setLanguage('th')
  sessionStorage.removeItem('livematch_admin_navigation')
  window.history.replaceState({}, '', '/')
})

function sessionStatePayload(type = 'liveMatch', extraSession = {}) {
  return {
    tab: 'home',
    theme: 'light',
    session: { id: 'test-session', name: 'Test Session', type, adminPasscode: '', unlocked: true, ...extraSession },
    settings: {
      entryFee: 0,
      courtFeePerHour: 150,
      shuttleFee: 0,
      sessionFee: 0,
      courtCount: 1,
      courtNames: ['สนาม 1'],
      levels: ['light', 'middle', 'heavy'],
      allowCrossLevel: true,
      crossLevelRange: 1,
      randomPriority: 'level',
      showPaymentOnShare: true,
      showTotalOnShare: true,
      resetPlayersAfterFinish: true,
      startMatchWithShuttle: type !== 'liveShare'
    },
    players: [],
    couples: [],
    pending: [],
    queue: [],
    live: [],
    history: [],
    liveShare: { courtHours: {}, playerHours: {}, shuttleHours: {} },
    nextIds: { player: 0, match: 0, couple: 0, pending: 0 }
  }
}

describe('rotating auth session errors', () => {
  it('clears restored navigation and explains token reuse without retrying', async () => {
    sessionStorage.setItem('livematch_admin_navigation', JSON.stringify({ sessionId: 'stale-session', tab: 'players' }))
    const originalFetch = globalThis.fetch
    const fetchMock = vi.fn(() => Promise.resolve({
      ok: false,
      status: 401,
      json: () => Promise.resolve({ error: 'session_reuse_detected', code: 'session_reuse_detected' })
    }))
    globalThis.fetch = fetchMock
    const wrapper = mount(App)
    await flushPromises()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(sessionStorage.getItem('livematch_admin_navigation')).toBeNull()
    expect(wrapper.text()).toContain('ตรวจพบการใช้ Session ที่ผิดปกติ')
    wrapper.unmount()
    globalThis.fetch = originalFetch
  })
})

async function openMockedOwnedSession(type = 'liveMatch', extraSession = {}) {
  const statePayload = sessionStatePayload(type, extraSession)
  const originalFetch = globalThis.fetch
  globalThis.fetch = vi.fn((url) => {
    const target = String(url)
    if (target.includes('/api/auth/me')) {
      return Promise.resolve({
        ok: true,
        json: () => Promise.resolve({
          user: { id: 'admin-1', email: 'admin@example.com', name: 'Admin', verified: true, coins: 5 },
          sessions: [{ id: 'test-session', name: 'Test Session', type, updatedAt: '2026-06-23 21:00' }],
          coinLedger: [],
          liveMatchSessionCost: 1,
          liveShareSessionCost: 1
        })
      })
    }
    if (target.includes('/dashboard')) {
      return Promise.resolve({
        ok: true,
        json: () => Promise.resolve({ players: [] })
      })
    }
    return Promise.resolve({
      ok: true,
      json: () => Promise.resolve(statePayload)
    })
  })

  const wrapper = mount(App)
  await flushPromises()
  const openButton = wrapper.findAll('button').find((button) => ['เปิด', 'Open'].some((label) => button.text().includes(label)))
  expect(openButton?.exists()).toBe(true)
  await openButton.trigger('click')
  for (let index = 0; index < 5; index += 1) await Promise.resolve()
  return { wrapper, originalFetch }
}

describe('LiveMatch app', () => {
  it('uses the configured system name as the browser tab title', async () => {
    const originalFetch = globalThis.fetch
    globalThis.fetch = vi.fn(() => Promise.resolve({
      ok: true,
      json: () => Promise.resolve({
        user: { id: 'admin-1', email: 'admin@example.com', name: 'Admin', verified: true },
        sessions: [],
        branding: { systemName: 'Badminton Phrae', logoData: '' },
      }),
    }))
    const wrapper = mount(App)
    await flushPromises()

    expect(document.title).toBe('Badminton Phrae')
    wrapper.unmount()
    globalThis.fetch = originalFetch
  })

  it('hides admin screens before admin account login', async () => {
    const wrapper = mount(App)
    await flushPromises()

    expect(wrapper.text()).toContain('LiveMatch')
    expect(wrapper.text()).toContain('เข้าสู่ระบบ')
    expect(wrapper.text()).not.toContain('สมัครสมาชิก')
    expect(wrapper.text()).not.toContain('ผู้เล่นวันนี้')
    expect(wrapper.text()).not.toContain('จัดคู่')
  })
	it('keeps the login page available when the session probe does not finish', async () => {
    const originalFetch = globalThis.fetch
    globalThis.fetch = vi.fn(() => new Promise(() => {}))
    const wrapper = mount(App)

    expect(wrapper.text()).toContain('เข้าสู่ระบบ')
    expect(wrapper.text()).not.toContain('กำลังเตรียมข้อมูลผู้ดูแล')

    wrapper.unmount()
    globalThis.fetch = originalFetch
	})
	it('locks only the current booking account without persisting a venue-wide block', async () => {
		const wrapper = mount(App)
		await flushPromises()
		window.history.replaceState({}, '', '/booking/test-tenant')
		window.dispatchEvent(new window.CustomEvent('livematch:booking-blocked', { detail: { code: 'booking_blacklisted', blockedUntil: new Date(Date.now() + 10 * 60 * 1000).toISOString(), remainingSeconds: 600, targets: ['account', 'ip'] } }))
		await wrapper.vm.$nextTick()
		expect(localStorage.getItem('livematch_booking_block:test-tenant')).toBeNull()
		const blockedScreen = wrapper.text()
		expect(blockedScreen).toContain('ระงับการใช้งานชั่วคราว')
		expect(blockedScreen).toContain('ไม่สามารถใช้งานระบบจองสนามได้')
		expect(blockedScreen).toContain('ผูกกับบัญชีผู้ส่งสลิปเท่านั้น')
		expect(blockedScreen).toContain('ออกจากบัญชีนี้')
		wrapper.unmount()
		window.history.replaceState({}, '', '/')
	})
  it('shows a user-friendly message when admin credentials are incorrect', async () => {
    const originalFetch = globalThis.fetch
    globalThis.fetch = vi.fn((url, options = {}) => {
      const isLogin = String(url).includes('/api/auth/login') && options.method === 'POST'
      return Promise.resolve({
        ok: false,
        status: 401,
        json: () => Promise.resolve(isLogin
          ? { error: 'อีเมลหรือรหัสผ่านไม่ถูกต้อง กรุณาตรวจสอบแล้วลองใหม่', code: 'invalid_login' }
          : { error: 'login required' })
      })
    })
    const wrapper = mount(App)
    await flushPromises()
    const email = wrapper.find('input[type="email"]')
    const password = wrapper.find('input[type="password"]')
    await email.setValue('admin@example.com')
    await password.setValue('wrong-password')
    await wrapper.findAll('button').filter((button) => button.text() === 'เข้าสู่ระบบ').at(-1).trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('อีเมลหรือรหัสผ่านไม่ถูกต้อง กรุณาตรวจสอบแล้วลองใหม่')
    expect(wrapper.text()).not.toContain('invalid login')
    wrapper.unmount()
    globalThis.fetch = originalFetch
  })
  it('toggles interface language', async () => {
    localStorage.setItem('livematch.language', 'th')
    const wrapper = mount(App)
    await flushPromises()
    const languageButton = wrapper.findAll('button').find((button) => button.text() === 'EN')
    expect(languageButton.exists()).toBe(true)
    await languageButton.trigger('click')
    expect(wrapper.text()).toContain('TH')
    expect(wrapper.text()).toContain('Sign in')
    await languageButton.trigger('click')
    expect(wrapper.text()).toContain('เข้าสู่ระบบ')
    wrapper.unmount()
  })

  it('restores and persists dark mode preference', async () => {
    localStorage.removeItem('livematch.adminSessionId')
    localStorage.removeItem('livematch.theme')
    document.documentElement.classList.remove('dark')
    const wrapper = mount(App)
    await flushPromises()

    const darkButton = wrapper.findAll('button').find((button) => button.attributes('title') === 'Dark mode')
    expect(darkButton.exists()).toBe(true)
    await darkButton.trigger('click')

    expect(localStorage.getItem('livematch.theme')).toBe('dark')
    expect(document.documentElement.classList.contains('dark')).toBe(true)

    wrapper.unmount()
    document.documentElement.classList.remove('dark')

    const restoredWrapper = mount(App)
    await flushPromises()
    expect(document.documentElement.classList.contains('dark')).toBe(true)

    const themeButton = restoredWrapper.findAll('button').find((button) => button.attributes('title') === 'Light mode')
    expect(themeButton.exists()).toBe(true)
    await themeButton.trigger('click')

    expect(localStorage.getItem('livematch.theme')).toBe('light')
    expect(document.documentElement.classList.contains('dark')).toBe(false)

    restoredWrapper.unmount()
    localStorage.removeItem('livematch.theme')
    document.documentElement.classList.remove('dark')
  })

  it('shows the login page while checking an unauthenticated session', async () => {
    const originalFetch = globalThis.fetch
    let resolveAuth
    globalThis.fetch = vi.fn(() => new Promise((resolve) => { resolveAuth = resolve }))
    const wrapper = mount(App)

    expect(wrapper.find('[data-testid="auth-boot-screen"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('เข้าสู่ระบบ')

    resolveAuth({ ok: false, status: 401, json: () => Promise.resolve({ error: 'login required' }) })
    await flushPromises()
    expect(wrapper.find('[data-testid="auth-boot-screen"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('เข้าสู่ระบบ')
    wrapper.unmount()
    globalThis.fetch = originalFetch
  })

	it('leaves the auth boot screen after auth succeeds even when restoring the previous session stalls', async () => {
		sessionStorage.setItem('livematch_admin_navigation', JSON.stringify({ sessionId: 'stalled-session', tab: 'dashboard' }))
		const originalFetch = globalThis.fetch
		globalThis.fetch = vi.fn((url) => {
			if (String(url).includes('/api/auth/me')) {
				return Promise.resolve({
					ok: true,
					json: () => Promise.resolve({
						user: { id: 'admin-1', email: 'admin@example.com', name: 'Admin', verified: true, coins: 5 },
						sessions: [{ id: 'stalled-session', name: 'Stalled Session', type: 'liveMatch' }]
					})
				})
			}
			return new Promise(() => {})
		})
		const wrapper = mount(App)
		expect(wrapper.find('[data-testid="auth-boot-screen"]').exists()).toBe(false)
		expect(wrapper.find('.match-login-form').exists()).toBe(true)
		wrapper.unmount()
		globalThis.fetch = originalFetch
	})

  it('creates the theme storage key when the app opens', () => {
    localStorage.removeItem('livematch.theme')
    document.documentElement.classList.remove('dark')

    applyStoredTheme()

    expect(localStorage.getItem('livematch.theme')).toBe('light')
  })

  it('keeps stored dark mode when restored session state says light', async () => {
    localStorage.setItem('livematch.adminSessionId', 'test-session')
    localStorage.setItem('livematch.theme', 'dark')
    document.documentElement.classList.remove('dark')
    const statePayload = {
      tab: 'home',
      theme: 'light',
      session: { id: 'test-session', name: 'Test Session', adminPasscode: '', unlocked: false },
      settings: {
        entryFee: 0,
        shuttleFee: 0,
        courtCount: 1,
        courtNames: ['สนาม 1'],
        levels: ['light', 'middle', 'heavy'],
        allowCrossLevel: true,
        crossLevelRange: 1,
        randomPriority: 'level',
        showPaymentOnShare: true,
        resetPlayersAfterFinish: true,
        startMatchWithShuttle: true
      },
      players: [],
      couples: [],
      pending: [],
      queue: [],
      live: [],
      history: [],
      nextIds: { player: 0, match: 0, couple: 0, pending: 0 }
    }
    const originalFetch = globalThis.fetch
    globalThis.fetch = vi.fn(() => Promise.resolve({
      ok: true,
      json: () => Promise.resolve(statePayload)
    }))

    const wrapper = mount(App)
    await Promise.resolve()
    await Promise.resolve()

    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(localStorage.getItem('livematch.theme')).toBe('dark')

    wrapper.unmount()
    globalThis.fetch = originalFetch
    localStorage.removeItem('livematch.adminSessionId')
    localStorage.removeItem('livematch.theme')
    document.documentElement.classList.remove('dark')
  })

  it('renders Telegram webhook setup controls in backoffice', async () => {
    const setupBackofficeTelegramWebhook = vi.fn()
    const refreshBackofficeSlipOKQuota = vi.fn()
    const wrapper = mount(BackofficePage, {
      props: {
        forms: {
          backofficeTab: 'overview',
          backofficeSummary: {
            users: [], coinLedger: [], coinPurchaseOrders: [], activityLogs: [],
            ttsUsage: { enabled: true, period: '2026-07', characters: 12345, safetyLimit: 3900000, providerFreeLimit: 4000000, remaining: 3887655, percent: 0.3165, voice: 'th-TH-Standard-A', speakingRate: 0.82 }
          },
          backofficeTelegramBotToken: '',
          backofficeTelegramChatId: '',
          backofficeTelegramWebhookSecret: 'secret-123',
          backofficeTelegramWebhookUrl: 'https://livematch.vibestudio.work/api/telegram/webhook/secret-123',
          backofficeTelegramWebhookStatus: 'ตั้งค่า Telegram webhook สำเร็จ',
          backofficeSlipOKEnabled: true,
          backofficeSlipOKBranchId: 'branch-1',
          backofficeSlipOKApiKey: '',
          backofficeSlipOKApiKeyMasked: 'abcd••••••••wxyz',
          backofficeSlipOKMonthlyCap: 100,
          backofficeSlipOKQuota: { available: true, used: 20, remaining: 80, limit: 100 }
        },
        ui: {},
        backoffice: { unlocked: true },
        loadBackoffice: vi.fn(),
        openBackofficeAdminDetail: vi.fn(),
        saveBackofficeSettings: vi.fn(),
        saveBackofficeCoinShop: vi.fn(),
        setupBackofficeTelegramWebhook,
        refreshBackofficeSlipOKQuota,
        addBackofficeCoinPackage: vi.fn(),
        removeBackofficeCoinPackage: vi.fn(),
        adjustBackofficeCoins: vi.fn(),
        reviewBackofficeCoinOrder: vi.fn(),
        handleBackofficeQrFile: vi.fn(),
        coinOrderStatusText: () => '',
        coinOrderStatusClass: () => ''
      }
    })

    expect(wrapper.text()).toContain('Google TTS Usage')
    expect(wrapper.text()).toContain('12,345')
    expect(wrapper.text()).toContain('th-TH-Standard-A')
    expect(wrapper.text()).toContain('3,887,655')
    expect(wrapper.text()).not.toContain('Webhook URL')

    await wrapper.findAll('button').find((button) => button.text().includes('บริการเชื่อมต่อ')).trigger('click')
    expect(wrapper.text()).not.toContain('Google TTS Usage')
    expect(wrapper.text()).toContain('Webhook URL')
    expect(wrapper.find('input[value="https://livematch.vibestudio.work/api/telegram/webhook/secret-123"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('Telegram webhook')
    expect(wrapper.text()).toContain('Auto Slip')
    expect(wrapper.text()).toContain('20 / 100')
    await wrapper.findAll('button').find((button) => button.text().includes('Telegram webhook')).trigger('click')
    expect(setupBackofficeTelegramWebhook).toHaveBeenCalledTimes(1)
    await wrapper.findAll('button').find((button) => button.text().includes('ทดสอบและรีเฟรชโควตา')).trigger('click')
    expect(refreshBackofficeSlipOKQuota).toHaveBeenCalledTimes(1)
  })

  it('opens and submits the public support issue form', async () => {
    const submitSupportIssue = vi.fn().mockResolvedValue({ id: 'issue-test123' })
    const wrapper = mount(AuthPage, {
      props: {
        forms: { authMode: 'login', authEmail: '', authPassword: '', authError: '', authMessage: '' },
        auth: { loading: false },
        loginAdmin: vi.fn(),
        registerAdmin: vi.fn(),
        forgotPassword: vi.fn(),
        resetPassword: vi.fn(),
        language: 'th',
        toggleLanguage: vi.fn(),
        toggleTheme: vi.fn(),
        state: { theme: 'light' },
        submitSupportIssue
      }
    })

    await wrapper.findAll('button').find((button) => button.text().includes('ติดต่อแอดมิน')).trigger('click')
    const dialog = wrapper.get('[role="dialog"]')
    await dialog.get('input[placeholder="สรุปปัญหาที่พบ"]').setValue('กดบันทึกไม่ได้')
    await dialog.get('textarea[placeholder*="เกิดอะไรขึ้น"]').setValue('หน้า setting ไม่ตอบสนอง')
    await dialog.get('input[placeholder*="LINE"]').setValue('line: tester')
    await dialog.get('form').trigger('submit')
    await Promise.resolve()

    expect(submitSupportIssue).toHaveBeenCalledTimes(1)
    expect(submitSupportIssue.mock.calls[0][0]).toBeInstanceOf(FormData)
    expect(wrapper.text()).toContain('issue-test123')
    const footerLink = wrapper.get('a[href="https://www.vibestudio.work/"]')
    expect(footerLink.attributes('target')).toBe('_blank')
    expect(wrapper.text()).toContain('Copyright 2026 LiveMatch v2.1')
  })

  it('rejects support images larger than 3MB before upload', async () => {
    const wrapper = mount(SupportIssueModal, {
      props: { submitSupportIssue: vi.fn() }
    })
    const input = wrapper.get('input[type="file"]')
    const file = new File([new Uint8Array(3 * 1024 * 1024 + 1)], 'large.png', { type: 'image/png' })
    Object.defineProperty(input.element, 'files', { value: [file], configurable: true })
    await input.trigger('change')

    expect(wrapper.text()).toContain('รูปแต่ละไฟล์ต้องมีขนาดไม่เกิน 3MB')
  })

  it('shows support issues, filters and pagination in backoffice', async () => {
    const applyFilters = vi.fn()
    const loadIssues = vi.fn()
    const openIssue = vi.fn()
    const wrapper = mount(BackofficePage, {
      props: {
        forms: {
          backofficeTab: 'support',
          backofficeSummary: { users: [], coinLedger: [], coinPurchaseOrders: [], activityLogs: [] },
          backofficeSupportIssues: [{ id: 'issue-1', title: 'ทดสอบ', details: 'รายละเอียด', contact: 'line:test', imageCount: 2, status: 'new', createdAt: '2026-06-28 20:00' }],
          backofficeSupportStatus: '',
          backofficeSupportSearch: '',
          backofficeSupportNewCount: 1,
          backofficeSupportPagination: { page: 1, pageSize: 20, total: 21, totalPages: 2 }
        },
        ui: {},
        backoffice: { unlocked: true },
        loadBackoffice: vi.fn(),
        loadBackofficeCoinOrders: vi.fn(),
        loadBackofficeActivityLogs: vi.fn(),
        applyBackofficeActivityFilters: vi.fn(),
        loadBackofficeSupportIssues: loadIssues,
        applyBackofficeSupportFilters: applyFilters,
        openBackofficeSupportIssue: openIssue,
        saveBackofficeSupportIssue: vi.fn(),
        openBackofficeAdminDetail: vi.fn(),
        saveBackofficeSettings: vi.fn(),
        saveBackofficeCoinShop: vi.fn(),
        setupBackofficeTelegramWebhook: vi.fn(),
        addBackofficeCoinPackage: vi.fn(),
        removeBackofficeCoinPackage: vi.fn(),
        adjustBackofficeCoins: vi.fn(),
        reviewBackofficeCoinOrder: vi.fn(),
        handleBackofficeQrFile: vi.fn(),
        coinOrderStatusText: () => '',
        coinOrderStatusClass: () => ''
      }
    })

    await wrapper.get('input[placeholder*="เลขรายการ"]').setValue('issue-1')
    await wrapper.get('form').trigger('submit')
    await wrapper.findAll('button').find((button) => button.text().includes('ทดสอบ')).trigger('click')
    await wrapper.findAll('button').find((button) => button.text().trim() === 'ถัดไป').trigger('click')

    expect(applyFilters).toHaveBeenCalledTimes(1)
    expect(openIssue).toHaveBeenCalledWith('issue-1')
    expect(loadIssues).toHaveBeenCalledWith(2)
    expect(wrapper.text()).toContain('1')
  })

  it('filters and paginates backoffice activity logs', async () => {
    const applyFilters = vi.fn()
    const changeUser = vi.fn()
    const loadActivity = vi.fn()
    const wrapper = mount(BackofficePage, {
      props: {
        forms: {
          backofficeTab: 'activity',
          backofficeSummary: {
            users: [{ id: 'admin-1', email: 'admin@example.com' }],
            coinLedger: [],
            coinPurchaseOrders: [],
            activityLogs: [{ id: 1, action: 'start_match', actorType: 'admin', actorId: 'admin-1', targetType: 'match', targetId: '12', details: '{}', createdAt: '2026-06-28 20:00' }]
          },
          backofficeActivityUserId: '',
          backofficeActivityUserSearch: '',
          backofficeAdminOptions: [{ id: 'admin-1', email: 'admin@example.com', name: 'Admin' }],
          backofficeActivitySessionId: '',
          backofficeActivitySessionOptions: [{ id: 'session-1', label: 'Test Session' }],
          backofficeActivityPagination: { page: 2, pageSize: 20, total: 45, totalPages: 3 }
        },
        ui: {},
        backoffice: { unlocked: true },
        loadBackoffice: vi.fn(),
        loadBackofficeCoinOrders: vi.fn(),
        loadBackofficeActivityLogs: loadActivity,
        loadBackofficeAdminOptions: vi.fn(),
        applyBackofficeActivityFilters: applyFilters,
        changeBackofficeActivityUser: changeUser,
        openBackofficeAdminDetail: vi.fn(),
        saveBackofficeSettings: vi.fn(),
        saveBackofficeCoinShop: vi.fn(),
        setupBackofficeTelegramWebhook: vi.fn(),
        addBackofficeCoinPackage: vi.fn(),
        removeBackofficeCoinPackage: vi.fn(),
        adjustBackofficeCoins: vi.fn(),
        reviewBackofficeCoinOrder: vi.fn(),
        handleBackofficeQrFile: vi.fn(),
        coinOrderStatusText: () => '',
        coinOrderStatusClass: () => ''
      }
    })

    const userFilter = wrapper.get('form input[list="activity-admin-options"]')
    const filters = wrapper.findAll('form select')
    await userFilter.setValue('admin@example.com')
    await filters[0].setValue('session-1')
    await wrapper.get('form').trigger('submit')
    const paginationButtons = wrapper.findAll('section button').filter((button) => ['ก่อนหน้า', 'ถัดไป'].includes(button.text().trim()))
    await paginationButtons[1].trigger('click')

    expect(changeUser).toHaveBeenCalledTimes(1)
    expect(applyFilters).toHaveBeenCalledTimes(1)
    expect(filters[0].text()).toContain('Test Session')
    expect(loadActivity).toHaveBeenCalledWith(3)
    expect(wrapper.text()).toContain('หน้า 2 / 3')
  })

  it('paginates coin purchase orders in backoffice', async () => {
    const loadOrders = vi.fn()
    const resendTelegram = vi.fn()
    const wrapper = mount(BackofficePage, {
      props: {
        forms: {
          backofficeTab: 'orders',
          backofficeSummary: {
            users: [],
            coinLedger: [],
            activityLogs: [],
            coinPurchaseOrders: [{ id: 'order-1', adminEmail: 'admin@example.com', packageId: 'starter', priceThb: 100, coins: 100, status: 'approved', verificationNote: 'ยอดเงินไม่ตรง', createdAt: '2026-06-28 20:00' }]
          },
          backofficeOrdersPagination: { page: 1, pageSize: 10, total: 21, totalPages: 3 }
        },
        ui: {},
        backoffice: { unlocked: true },
        loadBackoffice: vi.fn(),
        loadBackofficeCoinOrders: loadOrders,
        loadBackofficeActivityLogs: vi.fn(),
        applyBackofficeActivityFilters: vi.fn(),
        openBackofficeAdminDetail: vi.fn(),
        saveBackofficeSettings: vi.fn(),
        saveBackofficeCoinShop: vi.fn(),
        setupBackofficeTelegramWebhook: vi.fn(),
        addBackofficeCoinPackage: vi.fn(),
        removeBackofficeCoinPackage: vi.fn(),
        adjustBackofficeCoins: vi.fn(),
        reviewBackofficeCoinOrder: vi.fn(),
        resendBackofficeCoinOrderTelegram: resendTelegram,
        handleBackofficeQrFile: vi.fn(),
        coinOrderStatusText: () => 'อนุมัติแล้ว',
        coinOrderStatusClass: () => ''
      }
    })

    const paginationButtons = wrapper.findAll('section button').filter((button) => ['ก่อนหน้า', 'ถัดไป'].includes(button.text().trim()))
    expect(paginationButtons[0].element.disabled).toBe(true)
    await wrapper.get('select[aria-label="จำนวนรายการซื้อต่อหน้า"]').setValue('20')
    await paginationButtons[1].trigger('click')
    await wrapper.findAll('button').find((button) => button.text().includes('Telegram')).trigger('click')
    expect(loadOrders).toHaveBeenCalledWith(1)
    expect(loadOrders).toHaveBeenCalledWith(2)
    expect(resendTelegram).toHaveBeenCalledWith('order-1')
    expect(wrapper.text()).toContain('เหตุผลการตรวจสอบ')
    expect(wrapper.text()).toContain('21 รายการ')
  })

  it('disables settings controls when the session is read-only', () => {
    const wrapper = mount(SettingsPage, {
      props: {
        state: {
          session: { type: 'liveMatch' },
          settings: {
            entryFee: 100,
            shuttleFee: 80,
            sessionFee: 0,
            allowCrossLevel: true,
            resetPlayersAfterFinish: true,
            startMatchWithShuttle: true,
            randomPriority: 'level',
            courtNames: ['1'],
            levels: ['light']
          }
        },
        forms: { newCourtName: '', newLevelName: '' },
        addCourt: vi.fn(),
        removeCourt: vi.fn(),
        addLevel: vi.fn(),
        removeLevel: vi.fn(),
        usedCourtNames: new Set(),
        usedLevels: new Set(),
        saveSettings: vi.fn(),
        isSessionReadOnly: true
      }
    })

    expect(wrapper.find('fieldset').attributes('disabled')).toBeDefined()
    expect(wrapper.find('fieldset').find('input').exists()).toBe(true)
  })

  it('manages session libero players and exposes the long-wait alert setting', async () => {
    const updatePlayerLibero = vi.fn().mockResolvedValue(undefined)
    const wrapper = mount(SettingsPage, {
      props: {
        state: {
          session: { type: 'liveMatch' },
          players: [
            { id: 1, name: 'ปุ้ย', active: true, paid: false, libero: false },
            { id: 2, name: 'นัท', active: true, paid: false, libero: true, games: 7 }
          ],
          settings: {
            entryFee: 100,
            shuttleFee: 80,
            sessionFee: 0,
            idleWaitAlertEnabled: true,
            courtNames: ['1'],
            levels: ['middle']
          }
        },
        forms: { newCourtName: '', newLevelName: '' },
        usedCourtNames: new Set(),
        usedLevels: new Set(),
        saveSettings: vi.fn(),
        updatePlayerLibero
      }
    })

    await wrapper.findAll('button').find((button) => button.text().includes('เวลารอเล่น')).trigger('click')
    expect(wrapper.text()).toContain('แจ้งเตือนผู้เล่นที่รอนาน')

    await wrapper.findAll('button').find((button) => button.text().includes('ริโบโร่')).trigger('click')
    expect(wrapper.text()).toContain('รายชื่อริโบโร่ 1 คน')
    expect(wrapper.text()).toContain('นัท')
    expect(wrapper.text()).toContain('7 ตา')
    const combobox = wrapper.get('[role="combobox"]')
    await combobox.trigger('focus')
    await combobox.setValue('ปุ้ย')
    await wrapper.get('[role="option"]').trigger('mousedown')
    await flushPromises()
    expect(updatePlayerLibero).toHaveBeenCalledWith(1, true)
  })

  it('shows provider quota and selectable monthly history in Admin DB Preview', async () => {
    const loadBackofficeAdminSlipOKUsage = vi.fn()
    const forms = {
      backofficeTab: 'members',
      backofficeSummary: { users: [], coinLedger: [], coinPurchaseOrders: [], activityLogs: [] },
      backofficeAdminsPagination: { page: 1, pageSize: 20, total: 0, totalPages: 0 },
      backofficeAdminDetail: {
        user: { id: 'admin-1', name: 'สนามทดสอบ', email: 'admin@example.test', verified: true, coins: 5, createdAt: '2026-08-01 10:00' },
        sessions: [], coinLedger: [], orders: [], features: {}, benefits: { pricing: {}, subscriptionHistory: [] },
        sessionPagination: { page: 1, pageSize: 10, total: 0, totalPages: 0 },
        orderPagination: { page: 1, pageSize: 10, total: 0, totalPages: 0 },
        ledgerPagination: { page: 1, pageSize: 10, total: 0, totalPages: 0 }
      },
      backofficeAdminSlipOKMonth: '2026-08',
      backofficeAdminSlipOKLoading: false,
      backofficeAdminSlipOKUsage: {
        month: '2026-08', used: 12, totalUsed: 31, limitEnabled: true, limit: 50, remaining: 38,
        provider: { available: true, used: 95, limit: 95, remaining: 0, overQuota: 4 },
        history: [{ month: '2026-08', used: 12 }, { month: '2026-07', used: 19 }]
      }
    }
    const wrapper = mount(BackofficePage, {
      props: { forms, ui: { showBackofficeAdminModal: true }, backoffice: { unlocked: true }, loadBackofficeAdminSlipOKUsage }
    })

    const usage = wrapper.get('[data-testid="admin-slipok-usage"]')
    expect(usage.text()).toContain('โควตา SlipOK จริง · คงเหลือ')
    expect(usage.text()).toContain('จำนวนคงเหลือจากผู้ให้บริการ')
    expect(usage.text()).toContain('ใช้เกินโควตา 4 ครั้ง')
    expect(usage.text()).toContain('31')
    await usage.get('input[type="month"]').setValue('2026-07')
    await usage.get('input[type="month"]').trigger('change')
    expect(loadBackofficeAdminSlipOKUsage).toHaveBeenCalledWith('2026-07', false)
  })

  it('uses the POS product combobox and locks the linked shuttle price in session settings', async () => {
    const apiRequest = vi.fn().mockResolvedValue({
      items: [{ id: 'product-victor', name: 'Victor No.1', sku: 'PROD-019', priceSatang: 10000, stockQuantity: 12, unit: 'ลูก', active: true, trackStock: true }]
    })
    const wrapper = mount(SettingsPage, {
      props: {
        apiRequest,
        state: {
          session: { type: 'liveMatch' },
          memberTypes: [],
          settings: {
            entryFee: 20,
            memberEntryFees: {},
            shuttleFee: 100,
            shuttleBrands: [{ id: 'default', name: 'Victor No.1', price: 100, priceSatang: 10000, posProductId: 'product-victor', active: true }],
            sessionFee: 0,
            courtNames: ['สนาม 1'],
            levels: ['BG']
          }
        },
        forms: { newShuttleBrandName: '', newShuttleBrandPrice: 0, newCourtName: '', newLevelName: '' },
        addShuttleBrand: vi.fn(),
        addCourt: vi.fn(),
        removeCourt: vi.fn(),
        addLevel: vi.fn(),
        removeLevel: vi.fn(),
        usedCourtNames: new Set(),
        usedLevels: new Set(),
        saveSettings: vi.fn()
      }
    })

    await wrapper.findAll('button').find((button) => button.text().includes('ค่าใช้จ่าย')).trigger('click')
    await flushPromises()

    const priceLabel = wrapper.findAll('label').find((label) => label.text().includes('ราคาต่อลูก'))
    expect(priceLabel.get('input[type="number"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[role="combobox"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('ใช้ราคา POS 100 บาท')
    expect(apiRequest).toHaveBeenCalledWith(expect.stringContaining('/api/admin/pos/products?'))
  })

  it('disables liveShare hour editing when the session is read-only', () => {
    const saveLiveShareHours = vi.fn()
    const wrapper = mount(LiveShareHoursPage, {
      props: {
        state: {
          settings: { courtNames: ['1'] },
          players: [{ id: 1, name: 'A', active: true }],
          liveShare: { courtHours: {}, playerHours: {}, shuttleHours: {} }
        },
        money: (value) => `${value}`,
        playerCost: () => 0,
        playerLiveShareHours: () => 0,
        liveShareCourtHours: 0,
        liveSharePlayerHours: 0,
        liveShareCourtCost: 0,
        liveShareShuttleCount: 0,
        liveShareShuttleCost: 0,
        liveShareSessionCost: 0,
        liveShareTotalCost: 0,
        saveLiveShareHours,
        isSessionReadOnly: true
      }
    })

    expect(wrapper.find('button').element.disabled).toBe(true)
    expect(wrapper.find('input[type="checkbox"]').element.disabled).toBe(true)
    expect(wrapper.find('input[type="number"]').element.disabled).toBe(true)
  })

  it('renders LiveMatch guide content', () => {
    const wrapper = mount(HelpPage, {
      props: {
        state: { session: { name: 'Test Match', type: 'liveMatch' } },
        isLiveShare: false
      }
    })

    expect(wrapper.text()).toContain('วิธีใช้ LiveMatch')
    expect(wrapper.text()).toContain('ตั้งค่า')
    expect(wrapper.text()).toContain('จัดคู่')
    expect(wrapper.text()).toContain('QR คิว')
    expect(wrapper.text()).toContain('read-only')
    expect(wrapper.text()).not.toContain('วิธีใช้ LiveShare')
  })

  it('renders LiveShare guide content with hour instructions', () => {
    const wrapper = mount(HelpPage, {
      props: {
        state: { session: { name: 'Test Share', type: 'liveShare' } },
        isLiveShare: true
      }
    })

    expect(wrapper.text()).toContain('วิธีใช้ LiveShare')
    expect(wrapper.text()).toContain('ชั่วโมงเล่น')
    expect(wrapper.text()).toContain('คำนวณแยกทีละชั่วโมง')
    expect(wrapper.text()).toContain('ค่าสนามต่อชั่วโมง')
    expect(wrapper.text()).not.toContain('วิธีใช้ LiveMatch')
  })

  it('shows the guide tab after settings for liveMatch sessions', async () => {
    localStorage.setItem('livematch.language', 'th')
    const { wrapper, originalFetch } = await openMockedOwnedSession('liveMatch')
    const labels = wrapper.findAll('nav[aria-label="เมนู Match"] button').map((button) => button.text().trim())
    const settingsIndex = labels.findIndex((label) => label.includes('ตั้งค่า') || label.includes('Settings'))
    const guideIndex = labels.findIndex((label) => label.includes('วิธีใช้') || label.includes('Guide'))
    const hoursIndex = labels.findIndex((label) => label.includes('ชั่วโมงเล่น') || label.includes('Hours'))

    expect(settingsIndex).toBeGreaterThan(-1)
    expect(guideIndex).toBe(settingsIndex + 1)
    expect(hoursIndex).toBe(-1)

    wrapper.unmount()
    globalThis.fetch = originalFetch
    localStorage.removeItem('livematch.language')
  })

  it('keeps session navigation and header actions in a single session bar', async () => {
    const { wrapper, originalFetch } = await openMockedOwnedSession('liveMatch')
    try {
      const bar = wrapper.get('.match-session-bar')
      expect(wrapper.find('.match-topbar').exists()).toBe(false)
      expect(wrapper.find('.match-session-shell').exists()).toBe(true)
      expect(bar.get('.match-session-logo').text()).toContain('Test Session')
      expect(bar.get('nav[aria-label="เมนู Match"]').findAll('button').length).toBeGreaterThan(0)
      await bar.get('.match-session-announcements').trigger('click')
      await flushPromises()
      expect(wrapper.find('#dashboard-announcement-title').exists()).toBe(true)
      await wrapper.get('button[aria-label="ปิดประกาศ"]').trigger('click')
      expect(wrapper.find('#dashboard-announcement-title').exists()).toBe(false)
      await bar.get('.match-session-language').trigger('click')
      expect(bar.get('.match-session-language').text()).toBe('TH')
      await bar.get('.match-session-language').trigger('click')
      const themeButton = bar.findAll('button').find(button => /^(Dark mode|Light mode)$/.test(button.attributes('title') || ''))
      const previousTitle = themeButton.attributes('title')
      await themeButton.trigger('click')
      expect(themeButton.attributes('title')).not.toBe(previousTitle)
      await themeButton.trigger('click')
      const tabs = bar.get('nav[aria-label="เมนู Match"]').findAll('button')
      for (const tab of tabs) {
        await tab.trigger('click')
        await flushPromises()
        expect(wrapper.find('.match-session-shell').exists()).toBe(true)
        expect(tab.attributes('aria-current')).toBe('page')
      }
      await tabs.find((button) => button.text().trim() === 'แดชบอร์ด').trigger('click')
      await flushPromises()
      expect(wrapper.find('.match-session-shell').exists()).toBe(true)
      await bar.get('.match-session-back').trigger('click')
      await flushPromises()
      expect(wrapper.find('.match-session-bar').exists()).toBe(false)
      expect(wrapper.find('.match-session-shell').exists()).toBe(false)
    } finally {
      wrapper.unmount()
      globalThis.fetch = originalFetch
    }
  })

  it('shows the guide tab after liveShare hours for liveShare sessions', async () => {
    localStorage.setItem('livematch.language', 'th')
    const { wrapper, originalFetch } = await openMockedOwnedSession('liveShare')
    const labels = wrapper.findAll('nav[aria-label="เมนู Match"] button').map((button) => button.text().trim())
    const settingsIndex = labels.findIndex((label) => label.includes('ตั้งค่า') || label.includes('Settings'))
    const hoursIndex = labels.findIndex((label) => label.includes('ชั่วโมงเล่น') || label.includes('Hours'))
    const guideIndex = labels.findIndex((label) => label.includes('วิธีใช้') || label.includes('Guide'))

    expect(settingsIndex).toBeGreaterThan(-1)
    expect(hoursIndex).toBe(settingsIndex + 1)
    expect(guideIndex).toBe(hoursIndex + 1)

    wrapper.unmount()
    globalThis.fetch = originalFetch
    localStorage.removeItem('livematch.language')
  })

  it('keeps the guide tab available for read-only sessions', async () => {
    const { wrapper, originalFetch } = await openMockedOwnedSession('liveMatch', {
      expired: true,
      readOnly: true,
      readOnlyReason: 'paid_complete_24h'
    })
    const guideButton = wrapper.findAll('nav[aria-label="เมนู Match"] button').find((button) => button.text().includes('วิธีใช้') || button.text().includes('Guide'))
    expect(guideButton?.exists()).toBe(true)
    await guideButton.trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('วิธีใช้ LiveMatch')

    wrapper.unmount()
    globalThis.fetch = originalFetch
  })

  it('shows the session expiry notice and returns to admin dashboard from its action', async () => {
    const { wrapper, originalFetch } = await openMockedOwnedSession('liveMatch', { expired: true, readOnly: true })
    try {
      const notice = wrapper.get('.match-session-notice')
      expect(notice.text()).toContain('session นี้ครบ 3 วันแล้ว เปิดดูย้อนหลังได้ แต่ต้องสร้าง session ใหม่เพื่อจัดผู้เล่นหรือบันทึกเกมต่อ')
      expect(notice.get('button').text()).toContain('สร้าง session ใหม่')
      await notice.get('button').trigger('click')
      await flushPromises()
      expect(wrapper.find('.match-session-notice').exists()).toBe(false)
      expect(wrapper.find('.match-session-bar').exists()).toBe(false)
    } finally {
      wrapper.unmount()
      globalThis.fetch = originalFetch
    }
  })

  it('opens an owned session from the admin supervisor', async () => {
    const statePayload = {
      tab: 'home',
      theme: 'light',
      session: { id: 'test-session', name: 'Test Session', adminPasscode: '', unlocked: true },
      settings: {
        entryFee: 0,
        shuttleFee: 0,
        courtCount: 1,
        courtNames: ['สนาม 1'],
        levels: ['light', 'middle', 'heavy'],
        allowCrossLevel: true,
        crossLevelRange: 1,
        randomPriority: 'level',
        showPaymentOnShare: true,
        resetPlayersAfterFinish: true,
        startMatchWithShuttle: true
      },
      players: [],
      couples: [],
      pending: [],
      queue: [],
      live: [],
      history: [],
      nextIds: { player: 0, match: 0, couple: 0, pending: 0 }
    }
    const calls = []
    const originalFetch = globalThis.fetch
    globalThis.fetch = vi.fn((url) => {
      calls.push(String(url))
      if (String(url).includes('/api/auth/me')) {
        return Promise.resolve({
          ok: true,
          json: () => Promise.resolve({
            user: { id: 'admin-1', email: 'admin@example.com', name: 'Admin', verified: true, coins: 5 },
            sessions: [{ id: 'test-session', name: 'Test Session', updatedAt: '2026-06-23 21:00' }],
            coinLedger: [],
            liveMatchSessionCost: 1
          })
        })
      }
      if (String(url).includes('/dashboard')) {
        return Promise.resolve({
          ok: true,
          json: () => Promise.resolve({ players: [] })
        })
      }
      return Promise.resolve({
        ok: true,
        json: () => Promise.resolve(statePayload)
      })
    })

    const wrapper = mount(App)
    await flushPromises()
    await wrapper.findAll('button').find((button) => button.text().includes('เปิด')).trigger('click')
    for (let index = 0; index < 5; index += 1) await Promise.resolve()

    expect(calls.some((call) => call.includes('/api/sessions/test-session/dashboard'))).toBe(true)
    expect(calls.filter((call) => call.includes('/api/sessions/test-session/bootstrap')).length).toBe(1)
    expect(calls.filter((call) => call.includes('/api/sessions/test-session/state')).length).toBe(0)
    expect(wrapper.text()).toContain('Test Session')

    wrapper.unmount()
    globalThis.fetch = originalFetch
  })

  it('restores the active session and match tab after refresh', async () => {
    sessionStorage.setItem('livematch_admin_navigation', JSON.stringify({ sessionId: 'test-session', tab: 'livematch' }))
    const statePayload = sessionStatePayload('liveMatch')
    const originalFetch = globalThis.fetch
    globalThis.fetch = vi.fn((url) => {
      const target = String(url)
      if (target.includes('/api/auth/me')) {
        return Promise.resolve({
          ok: true,
          json: () => Promise.resolve({
            user: { id: 'admin-1', email: 'admin@example.com', name: 'Admin', verified: true, coins: 5 },
            sessions: [{ id: 'test-session', name: 'Test Session', type: 'liveMatch', updatedAt: '2026-06-23 21:00' }],
            coinLedger: [],
            liveMatchSessionCost: 1
          })
        })
      }
      if (target.includes('/dashboard')) return Promise.resolve({ ok: true, json: () => Promise.resolve({ players: [] }) })
      return Promise.resolve({ ok: true, json: () => Promise.resolve(statePayload) })
    })

    const wrapper = mount(App)
    await vi.waitFor(() => {
      expect(wrapper.findComponent(LiveMatchPage).exists()).toBe(true)
    })
    expect(window.location.search).toContain('session=test-session')
    expect(window.location.search).toContain('tab=livematch')

    wrapper.unmount()
    globalThis.fetch = originalFetch
  })

  it('restores a compact authenticated session without loading the supervisor or full state', async () => {
    sessionStorage.setItem('livematch_admin_navigation', JSON.stringify({ sessionId: 'test-session', tab: 'livematch' }))
    const statePayload = { ...sessionStatePayload('liveMatch'), version: 4 }
    const originalFetch = globalThis.fetch
    const fetchMock = vi.fn((url) => {
      const target = String(url)
      const payload = target.includes('/api/auth/me')
        ? { user: { id: 'admin-1', name: 'Admin', coins: 5 }, compact: true, features: {} }
        : statePayload
      return Promise.resolve({ ok: true, json: () => Promise.resolve(payload) })
    })
    globalThis.fetch = fetchMock
    const wrapper = mount(App)
    try {
      await vi.waitFor(() => expect(wrapper.findComponent(LiveMatchPage).exists()).toBe(true))
      const calls = fetchMock.mock.calls.map(([url]) => String(url))
      expect(calls.filter(url => url.includes('/api/auth/me'))).toHaveLength(1)
      expect(calls.filter(url => url.includes('/api/sessions/test-session/bootstrap'))).toHaveLength(1)
      expect(calls.filter(url => url.includes('/api/sessions/test-session/operational'))).toHaveLength(1)
      expect(calls.some(url => url.includes('/api/admin/supervisor') || url.includes('/api/sessions/test-session/state'))).toBe(false)
      expect(fetchMock.mock.calls[0][1].headers['X-LiveMatch-View']).toBe('compact')
    } finally { wrapper.unmount(); globalThis.fetch = originalFetch; sessionStorage.removeItem('livematch_admin_navigation') }
  })

  it('loads the compact supervisor summary and first page separately from auth', async () => {
    const originalFetch = globalThis.fetch
    const fetchMock = vi.fn((url) => {
      const target = String(url)
      let payload = { user: { id: 'admin-1', name: 'Admin', coins: 10 }, compact: true, features: {} }
      if (target.includes('/supervisor/summary')) payload = { dashboardTotals: { players: 5, revenue: 500 }, sessionTotal: 12 }
      else if (target.includes('/supervisor/sessions')) payload = { sessions: [{ id: 'session-1', name: 'First session', players: 2 }], sessionPagination: { page: 1, pageSize: 6, totalPages: 2, total: 12 } }
      else if (target.includes('/match-pricing')) payload = { liveMatchSessionCost: 1, liveShareSessionCost: 2 }
      return Promise.resolve({ ok: true, json: () => Promise.resolve(payload) })
    })
    globalThis.fetch = fetchMock
    const wrapper = mount(App)
    try {
      await vi.waitFor(() => expect(wrapper.text()).toContain('First session'))
      const calls = fetchMock.mock.calls.map(([url]) => String(url))
      expect(calls.filter(url => url.includes('/supervisor/summary'))).toHaveLength(1)
      expect(calls.filter(url => url.includes('/supervisor/sessions') && url.includes('pageSize=6'))).toHaveLength(1)
      expect(calls.filter(url => url.endsWith('/api/admin/supervisor'))).toHaveLength(0)
      expect(calls.filter(url => url.includes('/match-defaults') || url.includes('/match-coin-ledger'))).toHaveLength(0)
    } finally { wrapper.unmount(); globalThis.fetch = originalFetch }
  })

  it('defaults random coupon groups to not ready', () => {
    const wrapper = mount(MatchSetupModal, {
      props: {
        state: {
          settings: {
            levels: ['light', 'middle', 'heavy']
          },
          players: []
        },
        forms: {},
        ui: {
          showCouponModal: true,
          showCoupleModal: false
        },
        couponGroups: [
          { ids: [1], name: 'มาริ', level: 'light', coupon: false, games: 0 }
        ],
        levelLabel: (level) => ({ light: 'เบา', middle: 'กลาง', heavy: 'หนัก' }[level] || level),
        playerName: () => '',
        addCouple: () => {},
        removeCouple: () => {},
        updatePlayerRandomStatus: () => {}
      }
    })

    const select = wrapper.get('select')
    expect(select.element.value).toBe('not-ready')
    expect(wrapper.text()).toContain('ยังไม่พร้อม')
  })

  it('updates a coupled coupon group with one request to avoid session version conflicts', async () => {
    const updatePlayerRandomStatus = vi.fn()
    const wrapper = mount(MatchSetupModal, {
      props: {
        state: {
          settings: { levels: ['light', 'middle'] },
          players: [
            { id: 1, name: 'Player One', active: true },
            { id: 2, name: 'Player Two', active: true }
          ]
        },
        forms: { couponPage: 1, couponPageSize: 8 },
        ui: { showCouponModal: true, showCoupleModal: false },
        couponGroups: [{ ids: [1, 2], name: 'Player One + Player Two', level: 'light', coupon: false }],
        levelLabel: (level) => level,
        updatePlayerRandomStatus
      }
    })

    await wrapper.get('select').setValue('middle')
    expect(updatePlayerRandomStatus).toHaveBeenCalledExactlyOnceWith(1, 'middle')
    wrapper.unmount()
  })

  it('resets the coupon list to page one whenever the modal reopens', async () => {
    const forms = reactive({ couponPage: 2, couponPageSize: 8, couponSearch: '' })
    const ui = reactive({ showCouponModal: false, showCoupleModal: false })
    mount(MatchSetupModal, {
      props: {
        state: { settings: { levels: [] }, players: [], couples: [] },
        forms,
        ui,
        couponGroups: [],
        levelLabel: (level) => level,
        playerName: () => '',
        addCouple: () => {},
        removeCouple: () => {},
        updatePlayerRandomStatus: () => {}
      }
    })

    ui.showCouponModal = true
    await flushPromises()

    expect(forms.couponPage).toBe(1)
  })

  it('shows live and future queue counts beside a libero in the coupon list', () => {
    const player = { id: 1, name: 'ปุ้ย', active: true, coupon: true, libero: true, level: 'middle' }
    const wrapper = mount(MatchSetupModal, {
      props: {
        state: {
          settings: { levels: ['middle'] },
          players: [player],
          couples: [],
          pending: [{ id: -1, a1: 1 }],
          queue: [{ id: 2, a1: 1 }, { id: 3, b1: 1 }],
          live: [{ id: 1, court: 'สนาม 2', a1: 1 }]
        },
        forms: { couponPage: 1, couponPageSize: 8, couponSearch: '' },
        ui: { showCouponModal: true, showCoupleModal: false },
        couponGroups: [{ ids: [1], name: 'ปุ้ย', level: 'middle', coupon: true, games: 2 }],
        levelLabel: (level) => level,
        playerName: () => 'ปุ้ย',
        addCouple: () => {},
        removeCouple: () => {},
        updatePlayerRandomStatus: () => {}
      }
    })

    expect(wrapper.text()).toContain('ริโบโร่')
    expect(wrapper.text()).toContain('กำลังแข่ง สนาม 2 · Pending 1 · รอคิว 2')
  })

  it('opens couple modal with empty player inputs', async () => {
    const forms = { coupleAId: 1, coupleBId: 2 }
    const wrapper = mount(MatchSetupModal, {
      props: {
        state: {
          settings: {
            levels: ['light', 'middle', 'heavy']
          },
          players: [
            { id: 1, name: 'p1', active: true },
            { id: 2, name: 'p2', active: true }
          ],
          couples: []
        },
        forms,
        ui: {
          showCouponModal: false,
          showCoupleModal: true
        },
        couponGroups: [],
        levelLabel: (level) => level,
        playerName: (id) => `p${id}`,
        addCouple: () => {},
        removeCouple: () => {},
        updatePlayerRandomStatus: () => {}
      }
    })

    await Promise.resolve()
    const inputs = wrapper.findAll('input')

    expect(inputs.at(0).element.value).toBe('')
    expect(inputs.at(1).element.value).toBe('')
    expect(forms.coupleAId).toBe('')
    expect(forms.coupleBId).toBe('')
  })

  it('provides separate light and dark illustrations for empty states', () => {
    const wrapper = mount(LineArt, { props: { name: 'queue', tone: 'sky' } })
    const images = wrapper.findAll('img')

    expect(images).toHaveLength(2)
    expect(wrapper.findAll('source').at(0).attributes('srcset')).toContain('livematch-court-hero.webp')
    expect(images.at(0).classes()).toContain('dark:hidden')
    expect(wrapper.findAll('source').at(1).attributes('srcset')).toContain('livematch-court-hero-dark.webp')
    expect(images.at(1).classes()).toContain('dark:block')
  })

  it('opens Tournament through the runtime destination returned by Match', async () => {
    const apiRequest = vi.fn().mockResolvedValue({ code: 'one-time-code', destination: 'http://127.0.0.1:15181' })
    let submittedForm
    const submit = vi.spyOn(HTMLFormElement.prototype, 'submit').mockImplementation(function () { submittedForm = this })
    const wrapper = mount(AdminSupervisorPage, {
      props: {
        auth: { user: { coins: 10 }, sessions: [], features: { tournamentEnabled: true }, defaultSettings: {} },
        forms: { sessionCreateType: 'liveMatch' },
        ui: {},
        apiRequest
      }
    })
    try {
      const card = wrapper.get('[data-testid="tournament-feature-card"]')
      await card.trigger('click')
      await flushPromises()
      expect(apiRequest).toHaveBeenCalledWith('/api/auth/tournament/handoff', { method: 'POST' })
      expect(submittedForm.action).toBe('http://127.0.0.1:15181/api/auth/tournament/handoff/redeem')
      expect(submittedForm.method).toBe('post')
      expect(new FormData(submittedForm).get('code')).toBe('one-time-code')
      expect(document.head.querySelector('meta[name="referrer"][content="strict-origin-when-cross-origin"]')).not.toBeNull()
      expect(card.element.disabled).toBe(true)
      await card.trigger('click')
      expect(apiRequest).toHaveBeenCalledOnce()
      window.dispatchEvent(new Event('pageshow'))
      await wrapper.vm.$nextTick()
      expect(card.element.disabled).toBe(false)
      expect(submittedForm.isConnected).toBe(false)
    } finally {
      submittedForm?.remove()
      submit.mockRestore()
      wrapper.unmount()
    }
  })

  it('groups new session defaults into compact tabs', async () => {
    let resolveSave
    const saveOrder = []
    const savePolicy = vi.fn(async () => { saveOrder.push('policy') })
    const saveDefaults = vi.fn(() => { saveOrder.push('defaults'); return new Promise((resolve) => { resolveSave = resolve }) })
    const uploadBell = vi.fn().mockResolvedValue(undefined)
    const removeBell = vi.fn().mockResolvedValue(undefined)
    const previewBell = vi.fn().mockResolvedValue(undefined)
    const wrapper = mount(AdminSupervisorPage, {
      props: {
        auth: {
          user: { name: 'Admin', email: 'admin@example.com', coins: 10 },
          sessions: [],
          liveMatchSessionCost: 1,
          liveShareSessionCost: 1,
          defaultSettings: {
            entryFee: 120,
            clubEntryFee: 100,
            courtFeePerHour: 150,
            shuttleBrands: [{ id: 'default', name: 'Shuttle', price: 85, active: true }],
            announcementTemplate: 'court {court}',
            announcementBellKey: 'bell.mp3',
            announcementBellName: 'กริ่งสนาม.mp3',
            courtNames: ['Court 1'],
            levels: ['เบา', 'กลาง', 'หนัก']
          }
        },
        forms: {
          sessionCreateType: 'liveMatch',
          adminDefaultNewShuttleBrandName: '',
          adminDefaultNewShuttleBrandPrice: 0,
          adminDefaultNewCourtName: '',
          adminDefaultNewLevelName: '',
          adminDefaultSettingsStatus: ''
        },
        ui: { showAdminDefaultSettingsModal: true, showCreateSessionModal: false },
        money: (value) => `${value}`,
        createSession: vi.fn(),
        openOwnedSession: vi.fn(),
        refreshAdminSupervisor: vi.fn(),
        saveAdminDefaultSettings: saveDefaults,
        saveAdminMatchPolicy: savePolicy,
        uploadAdminAnnouncementBell: uploadBell,
        removeAdminAnnouncementBell: removeBell,
        previewAdminAnnouncementBell: previewBell,
        addAdminDefaultShuttleBrand: vi.fn(),
        removeAdminDefaultShuttleBrand: vi.fn(),
        addAdminDefaultCourt: vi.fn(),
        removeAdminDefaultCourt: vi.fn(),
        addAdminDefaultLevel: vi.fn(),
        removeAdminDefaultLevel: vi.fn()
      }
    })

    const dialog = wrapper.get('[role="dialog"]')
    expect(dialog.text()).toContain('ค่าใช้จ่ายและลูกแบด')
    expect(dialog.get('textarea').element.parentElement.style.display).toBe('none')

    const liveMatchTab = dialog.findAll('nav button').find((button) => button.text().includes('LiveMatch'))
    await liveMatchTab.trigger('click')
    expect(dialog.get('textarea').element.parentElement.style.display).toBe('')
    expect(dialog.text()).toContain('เสียงกริ่งก่อนเรียกคิว')
    expect(dialog.text()).toContain('กริ่งสนาม.mp3')
    await dialog.get('button[aria-label="ทดลองฟังเสียงกริ่ง"]').trigger('click')
    expect(previewBell).toHaveBeenCalledOnce()
    await dialog.findAll('button').find((button) => button.text().includes('คืนค่าเสียงเริ่มต้น')).trigger('click')
    expect(removeBell).toHaveBeenCalledOnce()
    const bellFile = new File([new Uint8Array([0x49, 0x44, 0x33])], 'new-bell.mp3', { type: 'audio/mpeg' })
    const bellInput = dialog.get('input[type="file"][accept*="audio/mpeg"]')
    Object.defineProperty(bellInput.element, 'files', { value: [bellFile] })
    await bellInput.trigger('change')
    expect(uploadBell).toHaveBeenCalledWith(bellFile)

    const saveButton = dialog.findAll('button').find((button) => button.text().trim() === 'บันทึก')
    await saveButton.trigger('click')
    await saveButton.trigger('click')
    expect(savePolicy).toHaveBeenCalledOnce()
    expect(saveDefaults).toHaveBeenCalledOnce()
    expect(saveOrder).toEqual(['policy', 'defaults'])
    expect(saveButton.attributes('disabled')).toBeDefined()
    expect(saveButton.text()).toContain('กำลังบันทึก...')
    expect(saveButton.find('.animate-spin').exists()).toBe(true)
    resolveSave()
    await vi.waitFor(() => expect(saveButton.element.disabled).toBe(false))
    expect(saveButton.text()).toBe('บันทึก')
  })

  it('shows backend discount pricing and monthly entitlement in create session modal', () => {
    const wrapper = mount(AdminSupervisorPage, {
      props: {
        auth: {
          user: { name: 'Admin', email: 'admin@example.com', coins: 0 },
          sessions: [],
          liveMatchSessionCost: 49,
          liveShareSessionCost: 39,
          benefits: {
            discountPercent: 10,
            pricing: {
              liveMatch: { baseCost: 49, discountPercent: 10, finalCost: 44 },
              liveShare: { baseCost: 39, discountPercent: 10, finalCost: 35 }
            },
            subscription: { id: 'sub-1', status: 'active', startDate: '2026-07-01', endDate: '2026-07-31', totalSessions: 20, remaining: 3 }
          },
          defaultSettings: { shuttleBrands: [], courtNames: [], levels: [] }
        },
        forms: { sessionCreateType: 'liveMatch', sessionCreateName: '' },
        ui: { showCreateSessionModal: true, showAdminDefaultSettingsModal: false },
        money: (value) => `${value}`,
        createSession: vi.fn(),
        openOwnedSession: vi.fn(),
        refreshAdminSupervisor: vi.fn(),
        saveAdminDefaultSettings: vi.fn(),
        addAdminDefaultShuttleBrand: vi.fn(),
        removeAdminDefaultShuttleBrand: vi.fn(),
        addAdminDefaultCourt: vi.fn(),
        removeAdminDefaultCourt: vi.fn(),
        addAdminDefaultLevel: vi.fn(),
        removeAdminDefaultLevel: vi.fn()
      }
    })

    expect(wrapper.text()).toContain('สิทธิ์รายเดือนเหลือ 3/20 Session')
    expect(wrapper.text()).toContain('ลด 10%')
    expect(wrapper.text()).toContain('44 coin')
    expect(wrapper.text()).toContain('49 coin')
    expect(wrapper.findAll('button').find((button) => button.text().trim() === 'สร้าง').element.disabled).toBe(false)
  })

  it('shows and saves admin discount and subscription benefits in backoffice detail', async () => {
    const saveDiscount = vi.fn()
    const saveSubscription = vi.fn()
    const subscription = { id: 'sub-1', status: 'active', startDate: '2026-07-01', endDate: '2026-07-31', totalSessions: 20, usedSessions: 7, remaining: 13, paidAmountThb: 990, note: 'รายเดือน' }
    const wrapper = mount(BackofficePage, {
      props: {
        forms: {
          backofficeTab: 'members',
          backofficeSummary: { users: [{ id: 'admin-1', email: 'admin@example.com', name: 'Admin', coins: 10, sessions: 2, verified: true, discountPercent: 10, subscription }], coinLedger: [], coinPurchaseOrders: [], activityLogs: [] },
          backofficeAdminDetail: { user: { id: 'admin-1', email: 'admin@example.com', name: 'Admin', coins: 10, verified: true }, sessions: [], orders: [], coinLedger: [], benefits: { discountPercent: 10, pricing: { liveMatch: { baseCost: 49, discountPercent: 10, finalCost: 44 } }, subscription, subscriptionHistory: [subscription] } },
          backofficeDiscountPercent: 10,
          backofficeSubscriptionId: 'sub-1',
          backofficeSubscriptionStartDate: '2026-07-01',
          backofficeSubscriptionEndDate: '2026-07-31',
          backofficeSubscriptionTotalSessions: 20,
          backofficeSubscriptionPaidAmountThb: 990,
          backofficeSubscriptionNote: 'รายเดือน',
          backofficeBenefitStatus: ''
        },
        ui: { showBackofficeAdminModal: true },
        backoffice: { unlocked: true },
        loadBackoffice: vi.fn(),
        openBackofficeAdminDetail: vi.fn(),
        saveBackofficeAdminDiscount: saveDiscount,
        saveBackofficeAdminSubscription: saveSubscription,
        cancelBackofficeAdminSubscription: vi.fn(),
        coinOrderStatusText: () => '',
        coinOrderStatusClass: () => ''
      }
    })

    expect(wrapper.text()).toContain('ลด 10%')
    expect(wrapper.text()).toContain('คงเหลือ')
    expect(wrapper.text()).toContain('13')
    expect(wrapper.text()).toContain('ประวัติแพ็กเกจรายเดือน')
    await wrapper.findAll('button').find((button) => button.text().includes('บันทึกส่วนลด')).trigger('click')
    await wrapper.findAll('button').find((button) => button.text().includes('บันทึกการแก้ไข')).trigger('click')
    expect(saveDiscount).toHaveBeenCalledOnce()
    expect(saveSubscription).toHaveBeenCalledOnce()
  })

  it('paginates each table in the backoffice admin detail independently', async () => {
    const loadDetailPage = vi.fn()
    const pagination = (total) => ({ page: 1, pageSize: 10, total, totalPages: Math.ceil(total / 10) })
    const wrapper = mount(BackofficePage, {
      props: {
        forms: {
          backofficeTab: 'members',
          backofficeSummary: { users: [], coinLedger: [], coinPurchaseOrders: [], activityLogs: [] },
          backofficeAdminDetail: {
            user: { id: 'admin-1', name: 'Admin', coins: 10 },
            sessions: [{ id: 'session-1', name: 'Session 1' }],
            orders: [{ id: 'order-1', priceThb: 100, coins: 100, status: 'pending' }],
            coinLedger: [{ id: 1, reason: 'test', delta: 10, balance: 10 }],
            sessionPagination: pagination(21), orderPagination: pagination(12), ledgerPagination: pagination(31),
            benefits: {}, features: {}
          },
          backofficeBenefitStatus: ''
        },
        ui: { showBackofficeAdminModal: true }, backoffice: { unlocked: true },
        loadBackofficeAdminDetailPage: loadDetailPage,
        loadBackoffice: vi.fn(), openBackofficeAdminDetail: vi.fn(), deleteBackofficeAdminSession: vi.fn(),
        saveBackofficeAdminDiscount: vi.fn(), saveBackofficeAdminFeatures: vi.fn(), saveBackofficeAdminSubscription: vi.fn(), cancelBackofficeAdminSubscription: vi.fn(),
        coinOrderStatusText: () => '', coinOrderStatusClass: () => ''
      }
    })

    await wrapper.get('select[aria-label="จำนวน Session ต่อหน้า"]').setValue('20')
    await wrapper.get('select[aria-label="จำนวนรายการซื้อ Coin ต่อหน้า"]').setValue('20')
    await wrapper.get('select[aria-label="จำนวน Coin ledger ต่อหน้าในรายละเอียด Admin"]').setValue('20')
    expect(loadDetailPage.mock.calls).toEqual([['session', 1], ['order', 1], ['ledger', 1]])
  })

  it('configures self-service subscription packages beside coin packages', async () => {
    const addSubscriptionPackage = vi.fn()
    const saveCoinShop = vi.fn()
    const wrapper = mount(BackofficePage, {
      props: {
        forms: {
          backofficeTab: 'promotions',
          backofficeSummary: { users: [], coinLedger: [], coinPurchaseOrders: [], activityLogs: [] },
          backofficeCoinPackages: [],
          backofficeSubscriptionPackages: [{ id: 'pro-30', name: 'Pro 30', priceThb: 999, totalSessions: 30, durationDays: 30, bonusText: 'แนะนำ', active: true }],
          backofficeError: ''
        },
        ui: {},
        backoffice: { unlocked: true },
        addBackofficeCoinPackage: vi.fn(),
        removeBackofficeCoinPackage: vi.fn(),
        addBackofficeSubscriptionPackage: addSubscriptionPackage,
        removeBackofficeSubscriptionPackage: vi.fn(),
        saveBackofficeCoinShop: saveCoinShop,
        coinOrderStatusText: () => '',
        coinOrderStatusClass: () => ''
      }
    })

    expect(wrapper.text()).toContain('แพ็กเกจ Coin และรายเดือน')
    expect(wrapper.text()).toContain('Pro 30')
    expect(wrapper.text()).toContain('30 Session / 30 วัน')
    expect(wrapper.text()).toContain('ราคาคงที่ ไม่ใช้ส่วนลดรายบัญชี')

    const addButton = wrapper.findAll('button').find((button) => button.text().includes('เพิ่มรายเดือน'))
    await addButton.trigger('click')
    expect(addSubscriptionPackage).toHaveBeenCalledOnce()

    const promptPaySaveButton = wrapper.findAll('button').find((button) => button.text().includes('บันทึก PromptPay'))
    expect(promptPaySaveButton).toBeTruthy()
    await promptPaySaveButton.trigger('click')
    expect(saveCoinShop).toHaveBeenCalledOnce()
  })

  it('shows subscription products and renewal warning in the admin shop', async () => {
    const originalFetch = globalThis.fetch
    globalThis.fetch = vi.fn((url) => {
      const target = String(url)
      if (target.includes('/api/admin/coin-shop')) {
        return Promise.resolve({
          ok: true,
          json: () => Promise.resolve({
            packages: [{ id: 'coin-100', name: 'Coin 100', priceThb: 100, coins: 100 }],
            subscriptionPackages: [{ id: 'pro-30', name: 'Pro 30', priceThb: 999, totalSessions: 30, durationDays: 30, bonusText: 'แนะนำ' }],
            paymentQrImage: 'data:image/png;base64,AA==',
            promptPayPayloads: {},
            subscriptionPromptPayPayloads: {},
            promptPayAvailable: false,
            subscriptionEligibility: { canPurchase: true, renewal: true, currentEndDate: '2026-07-31', estimatedStartDate: '2026-08-01' },
            orders: []
          })
        })
      }
      if (target.includes('/api/auth/me')) {
        return Promise.resolve({
          ok: true,
          json: () => Promise.resolve({
            user: { id: 'admin-1', email: 'admin@example.com', name: 'Admin', verified: true, coins: 10 },
            sessions: [],
            coinLedger: [],
            benefits: { discountPercent: 0, pricing: {}, subscription: null },
            defaultSettings: {}
          })
        })
      }
      return Promise.resolve({ ok: true, json: () => Promise.resolve({}) })
    })

    const wrapper = mount(App)
    for (let index = 0; index < 8; index += 1) await Promise.resolve()
    const shopButton = wrapper.find('button[title="ซื้อ coin"]')
    expect(shopButton.exists()).toBe(true)
    await shopButton.trigger('click')
    for (let index = 0; index < 8; index += 1) await Promise.resolve()

    const subscriptionTab = wrapper.findAll('button').find((button) => button.text().includes('แพ็กเกจรายเดือน'))
    await subscriptionTab.trigger('click')
    expect(wrapper.text()).toContain('Pro 30')
    expect(wrapper.text()).toContain('30 Session')
    expect(wrapper.text()).toContain('คาดว่าจะเริ่มวันที่ 2026-08-01')

    wrapper.unmount()
    globalThis.fetch = originalFetch
  })

  it('shows every couple option and requires an explicit player click', async () => {
    const forms = { coupleAId: '', coupleBId: '' }
    const players = Array.from({ length: 12 }, (_, index) => ({
      id: index + 1,
      name: `player ${index + 1}`,
      active: true,
      libero: index === 0
    }))
    const wrapper = mount(MatchSetupModal, {
      props: {
        state: { settings: { levels: ['light'] }, players, couples: [] },
        forms,
        ui: { showCouponModal: false, showCoupleModal: true },
        couponGroups: [],
        levelLabel: (level) => level,
        playerName: (id) => `player ${id}`,
        addCouple: () => {},
        removeCouple: () => {},
        updatePlayerRandomStatus: () => {}
      }
    })

    const firstInput = wrapper.findAll('input').at(0)
    await firstInput.trigger('focus')
    expect(wrapper.get('[data-testid="couple-a-options"]').findAll('button')).toHaveLength(12)
    expect(wrapper.get('[data-testid="couple-a-options"]').text()).toContain('ริโบโร่')

    await firstInput.setValue('1')
    expect(forms.coupleAId).toBe('')

    const filteredOptions = wrapper.get('[data-testid="couple-a-options"]').findAll('button')
    expect(filteredOptions).toHaveLength(4)
    await filteredOptions.at(0).trigger('mousedown')
    expect(forms.coupleAId).toBe(1)
  })

  it('does not show a stale coupon level in the manual team modal', async () => {
    const wrapper = mount(ManualTeamModal, {
      props: {
        state: { settings: { levels: ['light', 'heavy'] } },
        players: [
          { id: 2, name: 'Current coupon', level: 'light', coupon: true, games: 1 },
          { id: 1, name: 'Old coupon', level: 'heavy', coupon: false, games: 2 }
        ],
        createManualMatch: () => {}
      }
    })

    const optionText = wrapper.findAll('option').map((option) => option.text())
    expect(optionText).toContain('#1 Old coupon · 2 เกม')
    expect(optionText).toContain('#2 Current coupon · เบา · 1 เกม')
    expect(wrapper.find('select').findAll('option').slice(1).map((option) => option.text())).toEqual([
      '#1 Old coupon · 2 เกม',
      '#2 Current coupon · เบา · 1 เกม'
    ])
    setLanguage('en')
    await wrapper.vm.$nextTick()
    expect(wrapper.find('select').findAll('option').slice(1).map(option => option.text())).toEqual([
      '#1 Old coupon · 2 games',
      '#2 Current coupon · Light · 1 game'
    ])
    expect(wrapper.get('option[value="light"]').text()).toBe('Light')
    wrapper.unmount()
  })

  it('shows a queued libero in manual team options with every current status', () => {
    const wrapper = mount(ManualTeamModal, {
      props: {
        state: {
          settings: { levels: ['middle'], showWaitTimePairing: false },
          pending: [{ id: -1, a1: 1 }],
          queue: [{ id: 2, b1: 1 }],
          live: [{ id: 1, court: 'สนาม 1', a1: 1 }]
        },
        players: [{ id: 1, name: 'ริโบโร่หนึ่ง', level: 'middle', coupon: true, libero: true, games: 4 }],
        createManualMatch: () => {}
      }
    })

    expect(wrapper.findAll('option').map((option) => option.text()).join(' ')).toContain('ริโบโร่ · กำลังแข่ง สนาม 1 · Pending 1 · รอคิว 1')
  })

  it('confirms shuttle add without rendering a decrement button', async () => {
    let requested = null
    let confirmed = false
    const ui = {
      showShuttleModal: false,
      shuttleMatch: null,
      showFinishModal: false,
      showCancelModal: false
    }
    const wrapper = mount(LiveBoardPage, {
      props: {
        state: {
          live: [
            { id: 1, court: '1', status: 'playing', a1: 1, a2: 2, b1: 3, b2: 4, shuttles: 0, shuttleSequence: '' }
          ]
        },
        forms: {},
        ui,
        playerName: (id) => `p${id}`,
        requestAddShuttle: (match) => {
          requested = match
          ui.shuttleMatch = match
          ui.showShuttleModal = true
        },
        confirmAddShuttle: () => {
          confirmed = true
        },
        requestFinishMatch: () => {},
        confirmFinishMatch: () => {},
        requestCancelMatch: () => {},
        confirmCancelMatch: () => {}
      }
    })

    expect(wrapper.text()).not.toContain('-')
    await wrapper.get('button').trigger('click')
    expect(requested?.id).toBe(1)
    await wrapper.setProps({ ui: { ...ui } })
    const buttons = wrapper.findAll('button')
    await buttons.at(buttons.length - 1).trigger('click')
    expect(confirmed).toBe(true)
  })

  it('offers draw when finishing a live match', async () => {
    const forms = { finishWinner: '', finishNote: '' }
    const ui = {
      showShuttleModal: false,
      showFinishModal: true,
      finishMatch: { id: 1, a1: 1, a2: 2, b1: 3, b2: 4 },
      showCancelModal: false
    }
    let savedWinner = ''
    const wrapper = mount(LiveBoardPage, {
      props: {
        state: {
          live: [
            { id: 1, court: '1', status: 'playing', a1: 1, a2: 2, b1: 3, b2: 4, shuttles: 0, shuttleSequence: '' }
          ]
        },
        forms,
        ui,
        playerName: (id) => `p${id}`,
        requestAddShuttle: () => {},
        confirmAddShuttle: () => {},
        requestFinishMatch: () => {},
        confirmFinishMatch: () => {
          savedWinner = forms.finishWinner
        },
        requestCancelMatch: () => {},
        confirmCancelMatch: () => {}
      }
    })

    const drawInput = wrapper.get('input[value="draw"]')
    await drawInput.setValue(true)
    await wrapper.findAll('button').at(wrapper.findAll('button').length - 1).trigger('click')

    expect(savedWinner).toBe('draw')
  })

  it('collects two or three sets and previews the calculated winner', async () => {
    const match = { id: 8, a1: 1, a2: 2, b1: 3, b2: 4 }
    const forms = { finishWinner: '', finishNote: '', finishScores: [{ a: '', b: '' }, { a: '', b: '' }], finishScoreError: '' }
    const wrapper = mount(LiveBoardPage, {
      props: {
        state: { live: [match], settings: {} }, forms,
        ui: { showShuttleModal: false, showFinishModal: true, finishMatch: match, showCancelModal: false },
        playerName: (id) => `p${id}`,
        requestAddShuttle: () => {}, confirmAddShuttle: () => {}, requestFinishMatch: () => {},
        confirmFinishMatch: () => {}, requestCancelMatch: () => {}, confirmCancelMatch: () => {}
      }
    })

    expect(wrapper.findAll('input[type="number"]')).toHaveLength(4)
    await wrapper.get('[aria-label="คะแนนทีม A เซต 1"]').setValue('21')
    await wrapper.get('[aria-label="คะแนนทีม B เซต 1"]').setValue('18')
    await wrapper.get('[aria-label="คะแนนทีม A เซต 2"]').setValue('17')
    await wrapper.get('[aria-label="คะแนนทีม B เซต 2"]').setValue('21')
    expect(wrapper.text()).toContain('ผลอัตโนมัติ: เสมอ')
    await wrapper.findAll('button').find((button) => button.text().includes('เพิ่มเซตที่ 3')).trigger('click')
    expect(wrapper.findAll('input[type="number"]')).toHaveLength(6)
    await wrapper.get('[aria-label="คะแนนทีม A เซต 3"]').setValue('21')
    await wrapper.get('[aria-label="คะแนนทีม B เซต 3"]').setValue('15')
    expect(wrapper.text()).toContain('p1 + p2 ชนะ')
  })

  it('does not show an empty second player in the 1v1 finish modal', () => {
    const match = { id: 1, a1: 1, a2: 0, b1: 2, b2: 0 }
    const wrapper = mount(LiveBoardPage, {
      props: {
        state: { live: [{ ...match, court: '1', status: 'playing', shuttles: 0 }] },
        forms: { finishWinner: '', finishNote: '' },
        ui: { showShuttleModal: false, showFinishModal: true, finishMatch: match, showCancelModal: false },
        playerName: (id) => id ? `p${id}` : '-',
        requestAddShuttle: () => {}, confirmAddShuttle: () => {}, requestFinishMatch: () => {},
        confirmFinishMatch: () => {}, requestCancelMatch: () => {}, confirmCancelMatch: () => {}
      }
    })

    expect(wrapper.text()).toContain('p1')
    expect(wrapper.text()).toContain('p2')
    expect(wrapper.text()).not.toContain('p1 + -')
    expect(wrapper.text()).not.toContain('p2 + -')
  })

  it('offers an unchecked shuttle return option when cancelling a live match', async () => {
    const forms = { cancelNote: '', cancelShuttleReturned: false }
    const ui = {
      showShuttleModal: false,
      showFinishModal: false,
      showCancelModal: true,
      cancelMatch: {
        id: 2,
        court: '1',
        a1: 1,
        a2: 2,
        b1: 3,
        b2: 4,
        shuttles: 1,
        shuttleSequence: '2'
      }
    }
    let returned = null
    const wrapper = mount(LiveBoardPage, {
      props: {
        state: { live: [ui.cancelMatch] },
        forms,
        ui,
        playerName: (id) => `p${id}`,
        requestAddShuttle: () => {},
        confirmAddShuttle: () => {},
        requestFinishMatch: () => {},
        confirmFinishMatch: () => {},
        requestCancelMatch: () => {},
        confirmCancelMatch: () => {
          returned = forms.cancelShuttleReturned
        }
      }
    })

    const checkbox = wrapper.get('input[type="checkbox"]')
    expect(checkbox.element.checked).toBe(false)
    expect(wrapper.text()).toContain('คืนลูกหมายเลข 2')
    await checkbox.setValue(true)
    await wrapper.findAll('button').at(wrapper.findAll('button').length - 1).trigger('click')

    expect(returned).toBe(true)
  })

  it('shows the return button only for multiple shuttles and confirms the latest number', async () => {
    const match = { id: 5, court: '1', a1: 1, a2: 2, b1: 3, b2: 4, shuttles: 2, shuttleSequence: '5,6' }
    const ui = {
      showShuttleModal: false,
      showReturnShuttleModal: true,
      returnShuttleMatch: match,
      showFinishModal: false,
      showCancelModal: false
    }
    const confirmReturn = vi.fn()
    const wrapper = mount(LiveBoardPage, {
      props: {
        state: { live: [match] },
        forms: {},
        ui,
        playerName: (id) => `p${id}`,
        requestAddShuttle: () => {},
        confirmAddShuttle: () => {},
        latestShuttleNumber: () => 6,
        requestReturnShuttle: () => {},
        confirmReturnShuttle: confirmReturn,
        requestFinishMatch: () => {},
        confirmFinishMatch: () => {},
        requestCancelMatch: () => {},
        confirmCancelMatch: () => {}
      }
    })

    expect(wrapper.text()).toContain('เพิ่มลูก')
    expect(wrapper.text()).toContain('คืนลูก')
    expect(wrapper.text()).toContain('คืนลูกหมายเลข 6')
    await wrapper.findAll('button').find((item) => item.text().includes('ยืนยันคืนลูก')).trigger('click')
    expect(confirmReturn).toHaveBeenCalledOnce()
  })

  it('shows draw result and score in history', () => {
    const wrapper = mount(HistoryPage, {
      props: {
        state: {
          history: [
            { id: 1, court: '1', a1: 1, a2: 2, b1: 3, b2: 4, shuttles: 1, winner: 'draw', scores: [{ a: 21, b: 18 }, { a: 17, b: 21 }] }
          ]
        },
        playerName: (id) => `p${id}`,
        updateHistoryWinner: () => {}
      }
    })

    expect(wrapper.text()).toContain('เสมอ')
    expect(wrapper.text()).toContain('ทีม A +0.5')
    expect(wrapper.text()).toContain('ทีม B +0.5')
    expect(wrapper.text()).toContain('คะแนนรายเซต')
    expect(wrapper.text()).toContain('21–18')
    expect(wrapper.text()).toContain('1–1 เซต')
  })

  it('renders cancelled history and result edit controls', async () => {
    let nextWinner = ''
    const wrapper = mount(HistoryPage, {
      props: {
        state: {
          history: [
            { id: 13, court: '1', a1: 1, a2: 2, b1: 3, b2: 4, shuttles: 1, winner: 'A', status: 'finished' },
            { id: 14, court: '-', a1: 5, a2: 6, b1: 7, b2: 8, shuttles: 0, winner: '', status: 'cancelled', note: 'ยกเลิกคิว' }
          ]
        },
        playerName: (id) => `p${id}`,
        updateHistoryWinner: (_match, winner) => {
          nextWinner = winner
        }
      }
    })

    const selects = wrapper.findAll('select[aria-label="เปลี่ยนผลการแข่งขัน"]')
    await selects[0].setValue('B')

    expect(nextWinner).toBe('B')
    expect(selects[1].element.disabled).toBe(true)
    expect(wrapper.text()).toContain('ยกเลิก')
  })

  it('edits historical set scores and submits the calculated winner', async () => {
    const match = { id: 20, court: '1', a1: 1, a2: 2, b1: 3, b2: 4, shuttles: 1, winner: 'A', status: 'finished' }
    const updateHistoryWinner = vi.fn().mockResolvedValue(undefined)
    const wrapper = mount(HistoryPage, {
      props: {
        state: { history: [match] },
        playerName: (id) => `p${id}`,
        updateHistoryWinner
      }
    })

    await wrapper.findAll('button').find((button) => button.text().includes('เพิ่มคะแนน')).trigger('click')
    await wrapper.get('[aria-label="แก้คะแนนทีม A เซต 1"]').setValue('18')
    await wrapper.get('[aria-label="แก้คะแนนทีม B เซต 1"]').setValue('21')
    await wrapper.get('[aria-label="แก้คะแนนทีม A เซต 2"]').setValue('17')
    await wrapper.get('[aria-label="แก้คะแนนทีม B เซต 2"]').setValue('21')
    await wrapper.findAll('button').find((button) => button.text().includes('บันทึกคะแนน')).trigger('click')

    expect(updateHistoryWinner).toHaveBeenCalledWith(match, 'B', [{ a: 18, b: 21 }, { a: 17, b: 21 }])
  })

  it('shows returned shuttle status in cancelled history', () => {
    const wrapper = mount(HistoryPage, {
      props: {
        state: {
          history: [
            { id: 2, court: '1', a1: 1, a2: 2, b1: 3, b2: 4, shuttles: 1, shuttleSequence: '2', status: 'cancelled', shuttleReturned: true }
          ]
        },
        playerName: (id) => `p${id}`,
        updateHistoryWinner: () => {}
      }
    })

    expect(wrapper.text()).toContain('คืนลูกแล้ว')
    expect(wrapper.text()).toContain('2')
  })

  it('shows score and draw stats in shared players view', () => {
    const wrapper = mount(SharedPlayersPage, {
      props: {
        state: {
          session: { name: 'Test Session' },
          players: [
            { id: 1, name: 'p1', avatarUrl: '/api/member-avatar/m1?v=2', games: 2, wins: 1, draws: 1, losses: 0, shuttles: 2, paid: false, active: true }
          ]
        },
        share: { loading: false, error: '', showPayment: false, showTotal: true },
        money: (value) => `${value}`,
        playerCost: () => 0
      }
    })

    expect(wrapper.text()).toContain('แต้ม')
    expect(wrapper.text()).toContain('1.5')
    expect(wrapper.text()).toContain('เสมอ 1')
    expect(wrapper.get('img[alt="รูป p1"]').attributes('src')).toBe('/api/member-avatar/m1?v=2&thumb=1')
  })

  it('hides the shared players total when disabled', () => {
    const wrapper = mount(SharedPlayersPage, {
      props: {
        state: {
          session: { name: 'Test Session' },
          players: [
            { id: 1, name: 'p1', games: 1, wins: 1, draws: 0, losses: 0, shuttles: 1, paid: false, active: true }
          ]
        },
        share: { loading: false, error: '', showPayment: false, showTotal: false },
        money: (value) => `${value}`,
        playerCost: () => 120
      }
    })

    expect(wrapper.text()).not.toContain('ยอดรวม')
    expect(wrapper.text()).toContain('ค่าใช้จ่าย 120')
  })

  it('renders reset readiness setting', async () => {
    const wrapper = mount(SettingsPage, {
      props: {
        state: {
          session: { name: 'สนามเดิม', type: 'liveMatch' },
          settings: {
            entryFee: 120,
            shuttleFee: 85,
            allowCrossLevel: true,
            resetPlayersAfterFinish: true,
            startMatchWithShuttle: true,
            announcementTemplate: 'บุฟเฟ่ต์สนามที่ {court}\n{pause}\nคุณ{a} คุณ{b} คุณ{c} คุณ{d}',
            randomPriority: 'level',
            courtNames: ['court 1'],
            levels: ['light']
          }
        },
        forms: { newCourtName: '', newLevelName: '' },
        addCourt: () => {},
        removeCourt: () => {},
        addLevel: () => {},
        removeLevel: () => {},
        usedCourtNames: new Set(),
        usedLevels: new Set(),
        saveSettings: () => {}
      }
    })

    expect(wrapper.get('input[placeholder="ชื่อสนามหรือชื่อกิจกรรม"]').element.value).toBe('สนามเดิม')
    expect(wrapper.text()).toContain('จบเกมแล้วตั้งผู้เล่นเป็นยังไม่พร้อม')
    expect(wrapper.text()).toContain('เริ่มเกมแล้วนับลูกแบด 1 ลูกอัตโนมัติ')
    expect(wrapper.text()).not.toContain('คำอ่านตอนเรียกคิว')

    const matchTab = wrapper.findAll('button').find((button) => button.text().includes('จัดคู่ / เสียง'))
    await matchTab.trigger('click')

    expect(wrapper.text()).toContain('คำอ่านตอนเรียกคิว')
    expect(wrapper.get('textarea').element.value).toContain('{court}')
    expect(wrapper.get('textarea').element.value).toContain('{pause}')
    expect(wrapper.findAll('label').filter((label) => label.text().includes('จับคู่ข้ามระดับมือ'))).toHaveLength(1)
  })
  it('renders readable member share labels', () => {
    const wrapper = mount(PlayersPage, {
      props: {
        state: {
          settings: { showPaymentOnShare: true, showTotalOnShare: true },
          players: []
        },
        forms: {
          newPlayerName: '',
          playerSearch: '',
          playerPage: 1,
          playerPageSize: 8,
          selectedPlayerId: null,
          shareLink: '',
          shareStatus: ''
        },
        money: (value) => value,
        playerCost: () => 0,
        playerDeleteBlockReasons: () => [],
        addPlayer: () => {},
        renamePlayer: () => {},
        deletePlayer: () => {},
        sharePlayers: () => {},
        openPlayersQr: () => {},
        saveSettings: () => {},
        togglePayment: () => {}
      }
    })

    expect(wrapper.text()).toContain('คัดลอกลิงก์สมาชิก')
    expect(wrapper.text()).toContain('QR ลิงก์สมาชิก')
    expect(wrapper.text()).toContain('แสดงยอดรวมในลิงก์แชร์')
    expect(wrapper.text()).not.toContain('????')
  })

  it('renders member rename and delete controls', async () => {
    let renamed = ''
    let deleted = null
    const player = { id: 1, name: 'p1', games: 0, wins: 0, draws: 0, losses: 0, shuttles: 0, paid: false, active: true, libero: true }
    const wrapper = mount(PlayersPage, {
      props: {
        state: {
          settings: { showPaymentOnShare: true },
          players: [player]
        },
        forms: {
          newPlayerName: '',
          playerSearch: '',
          playerPage: 1,
          playerPageSize: 8,
          selectedPlayerId: null,
          shareLink: '',
          shareStatus: ''
        },
        money: (value) => value,
        playerCost: () => 0,
        playerDeleteBlockReasons: () => [],
        addPlayer: () => {},
        renamePlayer: (_player, name) => {
          renamed = name
        },
        deletePlayer: (_player) => {
          deleted = _player
        },
        sharePlayers: () => {},
        openPlayersQr: () => {},
        saveSettings: () => {},
        togglePayment: () => {}
      }
    })

    await wrapper.get('button[aria-label="แก้ไขสมาชิก"]').trigger('click')
    expect(wrapper.text()).toContain('แก้ไข')

    const nameInput = wrapper.get('div[role="dialog"] input[aria-label="แก้ชื่อสมาชิก"]')
    await nameInput.setValue('p1 edited')
    await wrapper.findAll('div[role="dialog"] button').at(1).trigger('click')

    expect(renamed).toBe('p1 edited')

    await wrapper.get('button[aria-label="แก้ไขสมาชิก"]').trigger('click')
    await wrapper.findAll('div[role="dialog"] button').at(2).trigger('click')
    expect(deleted?.id).toBe(player.id)
  })

  it('loads backoffice data only after its tab is selected', async () => {
    const selectBackofficeTab = vi.fn()
    const wrapper = mount(BackofficePage, {
      props: {
        forms: { backofficeTab: 'overview', backofficeOverviewTab: 'system', backofficeSummary: { ttsUsage: {} } },
        ui: {},
        backoffice: { unlocked: true },
        loadBackoffice: vi.fn(),
        selectBackofficeTab,
        selectBackofficeOverviewTab: vi.fn(),
        coinOrderStatusText: () => '',
        coinOrderStatusClass: () => ''
      }
    })

    expect(selectBackofficeTab).not.toHaveBeenCalled()
    await wrapper.findAll('button').find((button) => button.text().includes('สมาชิก admin')).trigger('click')
    expect(selectBackofficeTab).toHaveBeenCalledWith('members')
  })

  it('falls back to legacy backoffice summary only when bootstrap is unavailable', async () => {
    window.history.replaceState({}, '', '/backoffice')
    const originalFetch = globalThis.fetch
    const calls = []
    globalThis.fetch = vi.fn((url, options = {}) => {
      const target = String(url)
      calls.push(target)
      if (target.includes('/api/backoffice/bootstrap')) {
        const authenticated = Boolean(options.headers?.Authorization)
        return Promise.resolve({
          ok: false,
          status: authenticated ? 404 : 401,
          headers: { get: () => null },
          json: () => Promise.resolve({ error: authenticated ? 'not found' : 'invalid login' })
        })
      }
      if (target.includes('/api/backoffice/summary')) {
        return Promise.resolve({
          ok: true,
          status: 200,
          headers: { get: () => null },
          json: () => Promise.resolve({ liveMatchSessionCost: 10, liveShareSessionCost: 5, ttsUsage: {} })
        })
      }
      return Promise.resolve({ ok: false, status: 401, headers: { get: () => null }, json: () => Promise.resolve({ error: 'unauthorized' }) })
    })

    const wrapper = mount(App)
    await flushPromises()
    await wrapper.get('input[placeholder="superadmin"]').setValue('superadmin')
    await wrapper.get('input[type="password"]').setValue('secret')
    await wrapper.findAll('button').find((button) => button.text().includes('เข้าสู่หลังบ้าน')).trigger('click')
    await flushPromises()

    expect(calls.filter((url) => url.includes('/api/backoffice/summary'))).toHaveLength(1)
    expect(wrapper.text()).toContain('ตั้งค่าภาพรวม')
    wrapper.unmount()
    globalThis.fetch = originalFetch
  })

  it('requires explicit yes confirmation before marking a player as paid', async () => {
    const player = { id: 1, name: 'Player A', games: 0, wins: 0, draws: 0, losses: 0, shuttles: 0, paid: false, active: true }
    const togglePayment = vi.fn().mockResolvedValue(undefined)
    const apiRequest = vi.fn().mockResolvedValue({
      items: [],
      matchHistory: [],
      totalThb: 120,
      posEnabled: false,
      promptPayPayload: ''
    })
    const wrapper = mount(PlayersPage, {
      props: {
        state: {
          session: { id: 'session-1' },
          settings: { showPaymentOnShare: true },
          players: [player]
        },
        forms: {
          newPlayerName: '',
          newPlayerPhone: '',
          playerSearch: '',
          playerPaymentFilter: 'all',
          playerPage: 1,
          playerPageSize: 8,
          selectedPlayerId: null,
          shareLink: '',
          shareStatus: ''
        },
        money: (value) => `฿${value}`,
        playerCost: () => 120,
        playerLiveShareHours: () => 0,
        levelLabel: (value) => value,
        playerDeleteBlockReasons: () => [],
        addPlayer: () => {},
        renamePlayer: () => {},
        deletePlayer: () => {},
        sharePlayers: () => {},
        openPlayersQr: () => {},
        saveSettings: () => {},
        togglePayment,
        apiRequest,
        isSessionReadOnly: false
      }
    })

    const openButton = wrapper.findAll('button').find((button) => button.text().trim() === 'ชำระเงิน')
    await openButton.trigger('click')
    await flushPromises()
    const payButton = wrapper.findAll('button').find((button) => button.text().trim() === 'ชำระ')
    await payButton.trigger('click')
    expect(wrapper.text()).toContain('ยืนยันการชำระเงิน?')
    expect(togglePayment).not.toHaveBeenCalled()

    const yesButton = wrapper.findAll('button').find((button) => button.text().trim() === 'ใช่')
    await yesButton.trigger('click')
    await flushPromises()
    expect(togglePayment).toHaveBeenCalledTimes(1)
  })

  it('disables member delete when the player has references', async () => {
    const player = { id: 1, name: 'p1', games: 0, wins: 0, draws: 0, losses: 0, shuttles: 0, paid: false, active: true, libero: true }
    const wrapper = mount(PlayersPage, {
      props: {
        state: {
          settings: { showPaymentOnShare: true },
          players: [player]
        },
        forms: {
          newPlayerName: '',
          playerSearch: '',
          playerPage: 1,
          playerPageSize: 8,
          selectedPlayerId: null,
          shareLink: '',
          shareStatus: ''
        },
        money: (value) => value,
        playerCost: () => 0,
        playerDeleteBlockReasons: () => ['มีคู่จับ'],
        addPlayer: () => {},
        renamePlayer: () => {},
        deletePlayer: () => {
          throw new Error('should not delete')
        },
        sharePlayers: () => {},
        openPlayersQr: () => {},
        saveSettings: () => {},
        togglePayment: () => {}
      }
    })

    await wrapper.get('button[aria-label="แก้ไขสมาชิก"]').trigger('click')
    const deleteButton = wrapper.findAll('div[role="dialog"] button').at(2)

    expect(deleteButton.element.disabled).toBe(true)
    expect(wrapper.text()).toContain('ลบไม่ได้')
    expect(wrapper.text()).toContain('มีคู่จับ')
    expect(wrapper.text()).toContain('ริโบโร่')
  })

  it('keeps pairing drafts separate from queue controls', () => {
    const wrapper = mount(LiveMatchPage, {
      props: {
        state: {
          settings: { showWaitTimePairing: false },
          players: [
            { id: 1, name: 'p1', libero: true },
            { id: 2, name: 'p2' },
            { id: 3, name: 'p3' },
            { id: 4, name: 'p4' }
          ],
          pending: [
            { id: -1, level: 'middle', a1: 1, a2: 2, b1: 3, b2: 4 }
          ]
        },
        ui: {},
        matchLevelLabel: () => 'กลาง',
        randomMatch: () => {},
        confirmPendingMatch: () => {},
        cancelPendingMatch: () => {},
        playerName: (id) => `p${id}`
      }
    })

    expect(wrapper.text()).toContain('ยืนยัน')
    expect(wrapper.text()).toContain('ยกเลิกจับคู่')
    expect(wrapper.text()).not.toContain('เกมที่')
    expect(wrapper.text()).not.toContain('เริ่ม')
    expect(wrapper.find('select').exists()).toBe(false)
    expect(wrapper.text()).toContain('ริโบโร่')
  })

  it('renders queue controls for confirmed games', async () => {
    let cancelled = null
    const wrapper = mount(QueuePage, {
      props: {
        state: {
          queue: [
            { id: 9, level: 'middle', court: '-', a1: 1, a2: 2, b1: 3, b2: 4 }
          ]
        },
        forms: { matchCourts: { 9: '' } },
        matchLevelLabel: () => 'กลาง',
        copyQueueLink: () => {},
        openQueueQr: () => {},
        startMatch: () => {},
        cancelQueuedMatch: (match) => {
          cancelled = match
        },
        playerName: (id) => `p${id}`,
        availableCourtNames: ['สนาม 1', 'สนาม 2']
      }
    })

    expect(wrapper.text()).toContain('เกมที่ 9')
    expect(wrapper.text()).toContain('QR แสดงคิว')
    expect(wrapper.text()).toContain('เริ่ม')
    expect(wrapper.text()).not.toContain('คัดลอกคิว')
    expect(wrapper.find('[aria-label="ยกเลิกการจับคู่"]').exists()).toBe(false)
    expect(wrapper.find('select').exists()).toBe(true)
    await wrapper.get('button[title="ยกเลิกคิวเกม"]').trigger('click')
    expect(cancelled?.id).toBe(9)
  })

  it('creates a 1v1 manual team with A1 and B1', async () => {
    const createManualMatch = vi.fn().mockResolvedValue(undefined)
    const players = [1, 2, 3, 4, 5].map((id) => ({ id, name: `p${id}`, level: 'middle', games: id - 1 }))
    const wrapper = mount(ManualTeamModal, {
      props: {
        state: { settings: { levels: ['light', 'middle', 'heavy'] } },
        players,
        createManualMatch
      }
    })

    const selects = wrapper.findAll('select')
    expect(selects).toHaveLength(3)
    expect(selects.slice(0, 2).every((select) => select.element.value === '')).toBe(true)
    expect(wrapper.get('button[type="submit"]').element.disabled).toBe(true)

    await selects[0].setValue('1')
    await selects[1].setValue('2')
    await selects[2].setValue('middle')
    await wrapper.get('form').trigger('submit')

    expect(createManualMatch).toHaveBeenCalledWith({ a1: 1, a2: 0, b1: 2, b2: 0, level: 'middle' })
    expect(wrapper.emitted('close')).toHaveLength(1)
  })

  it('switches both manual teams to 2v2 and requires all four players', async () => {
    const createManualMatch = vi.fn().mockResolvedValue(undefined)
    const wrapper = mount(ManualTeamModal, {
      props: {
        state: { settings: { levels: ['middle'] } },
        players: [1, 2, 3, 4].map((id) => ({ id, name: `p${id}`, level: 'middle' })),
        createManualMatch
      }
    })

    await wrapper.findAll('button').find((button) => button.text() === '2 ต่อ 2').trigger('click')
    const selects = wrapper.findAll('select')
    await selects[0].setValue('1')
    await selects[1].setValue('2')
    await selects[2].setValue('3')
    expect(wrapper.get('button[type="submit"]').element.disabled).toBe(true)
    await selects[3].setValue('4')
    await selects[4].setValue('middle')
    await wrapper.get('form').trigger('submit')

    expect(createManualMatch).toHaveBeenCalledWith({ a1: 1, a2: 2, b1: 3, b2: 4, level: 'middle' })
  })

  it('auto-selects the only shuttle brand when starting a queued match', async () => {
    const startMatch = vi.fn()
    const match = { id: 9, level: 'middle', a1: 1, a2: 2, b1: 3, b2: 4 }
    const forms = { matchCourts: { 9: 'สนาม 1' }, matchShuttleBrands: {} }
    const wrapper = mount(QueuePage, {
      props: {
        state: {
          queue: [match],
          settings: { shuttleBrands: [{ id: 'yonex', name: 'Yonex', price: 90, active: true }] }
        },
        forms,
        matchLevelLabel: () => 'กลาง',
        openQueueQr: vi.fn(),
        startMatch,
        announceQueuedMatch: vi.fn(),
        cancelQueuedMatch: vi.fn(),
        playerName: (id) => `p${id}`,
        availableCourtNames: ['สนาม 1']
      }
    })

    const startButton = wrapper.findAll('button').find((button) => button.text().trim() === 'เริ่ม')
    await startButton.trigger('click')

    expect(forms.matchShuttleBrands[9]).toBe('yonex')
    expect(startMatch).toHaveBeenCalledWith(match, 'สนาม 1')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
  })

  it('opens a shuttle brand modal when more than one brand is active', async () => {
    const startMatch = vi.fn()
    const match = { id: 10, level: 'middle', a1: 1, a2: 2, b1: 3, b2: 4 }
    const forms = { matchCourts: { 10: 'สนาม 2' }, matchShuttleBrands: {} }
    const wrapper = mount(QueuePage, {
      props: {
        state: {
          queue: [match],
          settings: {
            shuttleBrands: [
              { id: 'yonex', name: 'Yonex', price: 90, active: true },
              { id: 'rsl', name: 'RSL', price: 85, active: true }
            ]
          }
        },
        forms,
        matchLevelLabel: () => 'กลาง',
        openQueueQr: vi.fn(),
        startMatch,
        announceQueuedMatch: vi.fn(),
        cancelQueuedMatch: vi.fn(),
        playerName: (id) => `p${id}`,
        availableCourtNames: ['สนาม 2']
      }
    })

    const startButton = wrapper.findAll('button').find((button) => button.text().trim() === 'เริ่ม')
    await startButton.trigger('click')

    const dialog = wrapper.get('[role="dialog"]')
    expect(startMatch).not.toHaveBeenCalled()
    expect(dialog.text()).toContain('เลือกลูกแบดลูกแรก')

    const rslButton = dialog.findAll('button').find((button) => button.text().includes('RSL'))
    await rslButton.trigger('click')
    const confirmButton = dialog.findAll('button').find((button) => button.text().trim() === 'เริ่มเกม')
    await confirmButton.trigger('click')

    expect(forms.matchShuttleBrands[10]).toBe('rsl')
    expect(startMatch).toHaveBeenCalledWith(match, 'สนาม 2')
  })

  it('announces a queued match after selecting a court', async () => {
    const announce = vi.fn()
    const wrapper = mount(QueuePage, {
      props: {
        state: { queue: [{ id: 9, level: 'middle', a1: 1, a2: 2, b1: 3, b2: 4 }] },
        forms: { matchCourts: { 9: '' } },
        matchLevelLabel: () => 'กลาง',
        openQueueQr: () => {},
        startMatch: () => {},
        announceQueuedMatch: announce,
        cancelQueuedMatch: () => {},
        playerName: (id) => `p${id}`,
        availableCourtNames: ['สนาม 1']
      }
    })

    expect(wrapper.text()).not.toContain('ประกาศชื่อ')
    await wrapper.get('select').setValue('สนาม 1')
    const button = wrapper.findAll('button').find((item) => item.text().includes('ประกาศชื่อ'))
    await button.trigger('click')
    expect(announce).toHaveBeenCalledWith(expect.objectContaining({ id: 9 }), 'สนาม 1')
    setLanguage('en')
    await wrapper.vm.$nextTick()
    expect(wrapper.get('select').text()).toContain('Court 1')
    expect(announce).toHaveBeenCalledTimes(1)
    await wrapper.findAll('button').find(item => item.text() === 'Call players').trigger('click')
    expect(announce).toHaveBeenLastCalledWith(expect.objectContaining({ id: 9 }), 'สนาม 1')
    wrapper.unmount()
  })

  it('shows dashboard game total after cancelled games are excluded', () => {
    const wrapper = mount(DashboardPage, {
      props: {
        state: {
          session: { name: 'Test Session' },
          queue: [{ id: 15 }],
          live: [{ id: 16 }],
          history: [
            { id: 13, status: 'finished' },
            { id: 14, status: 'cancelled' }
          ],
          settings: { courtNames: ['court 1', 'court 2'] }
        },
        activePlayerCount: 4,
        totalRecordedMatches: 2,
        pairingPatternSummary: {
          pair_pair: 1,
          pair_two_singles: 1,
          four_singles: 0,
          one_one: 0,
          legacy_unknown: 0
        },
        cancelledMatches: [{ id: 14, status: 'cancelled' }],
        averageGames: 1,
        minGames: 0,
        maxGames: 2,
        totalShuttles: 2,
        paymentPercent: 50,
        money: (value) => `${value}`,
        totalRevenue: 400,
        paidRevenue: 200,
        unpaidRevenue: 200,
        unpaidPlayers: [{ id: 1 }],
        topPlayers: [],
        quietPlayers: [],
        topWinners: [],
        playerCost: () => 0,
        playerScore: () => 0,
        levelLabel: (level) => level
      }
    })

    expect(wrapper.text()).toContain('2')
    expect(wrapper.text()).toContain('ยกเลิก 1')
    expect(wrapper.get('[data-testid="export-dashboard"]').text()).toContain('Export Excel')
    expect(wrapper.findAll('.dashboard-cover button').map(button => button.text())).toEqual(['Export Excel'])
    expect(wrapper.get('[data-testid="pairing-pattern-report"]').text()).toContain('การจับคู่ที่เกิดขึ้น')
    expect(wrapper.get('[data-testid="pairing-pattern-pair_pair"]').text()).toContain('1')
    expect(wrapper.get('[data-testid="pairing-pattern-pair_two_singles"]').text()).toContain('1')
    expect(wrapper.get('[data-testid="pairing-pattern-four_singles"]').text()).toContain('0')
  })

  it('paginates the dashboard player performance report without changing its total', async () => {
    const players = Array.from({ length: 23 }, (_, index) => ({
      id: index + 1,
      name: `Player ${String(index + 1).padStart(2, '0')}`,
      level: 'middle',
      games: 23 - index,
      wins: 0,
      draws: 0,
      losses: 0,
      paid: false,
      active: true
    }))
    const wrapper = mount(DashboardPage, {
      props: {
        state: {
          session: { name: 'Pagination Session' },
          queue: [],
          live: [],
          history: [],
          players,
          settings: { courtNames: [], shuttleBrands: [] }
        },
        activePlayerCount: players.length,
        totalRecordedMatches: 0,
        cancelledMatches: [],
        averageGames: 0,
        minGames: 0,
        maxGames: 0,
        totalShuttles: 0,
        paymentPercent: 0,
        money: (value) => `${value}`,
        totalRevenue: 0,
        paidRevenue: 0,
        unpaidRevenue: 0,
        unpaidPlayers: players,
        topPlayers: [],
        quietPlayers: [],
        topWinners: [],
        playerCost: () => 0,
        playerScore: () => 0,
        levelLabel: (level) => level,
        selectAdminTab: () => {}
      }
    })

    expect(wrapper.findAll('[data-testid="dashboard-player-report-row"]')).toHaveLength(10)
    expect(wrapper.get('[data-testid="dashboard-player-report-pagination"]').text()).toContain('แสดง 1–10 จาก 23 คน')
    expect(wrapper.text()).toContain('หน้า 1 / 3')

    await wrapper.findAll('button').find((button) => button.text() === 'ถัดไป').trigger('click')
    expect(wrapper.findAll('[data-testid="dashboard-player-report-row"]')).toHaveLength(10)
    expect(wrapper.text()).toContain('หน้า 2 / 3')

    await wrapper.findAll('button').find((button) => button.text() === 'ถัดไป').trigger('click')
    expect(wrapper.findAll('[data-testid="dashboard-player-report-row"]')).toHaveLength(3)
    expect(wrapper.get('[data-testid="dashboard-player-report-pagination"]').text()).toContain('แสดง 21–23 จาก 23 คน')
  })

  it('shows Excel export actions on members and history even when read-only', () => {
    const memberWrapper = mount(PlayersPage, {
      props: {
        state: {
          session: { type: 'liveShare' },
          settings: { showPaymentOnShare: true },
          players: []
        },
        forms: {
          newPlayerName: '',
          playerSearch: '',
          playerPage: 1,
          playerPageSize: 8,
          selectedPlayerId: null,
          shareLink: '',
          shareStatus: ''
        },
        money: (value) => value,
        playerCost: () => 0,
        playerLiveShareHours: () => 0,
        levelLabel: (level) => level,
        playerDeleteBlockReasons: () => [],
        addPlayer: () => {},
        renamePlayer: () => {},
        deletePlayer: () => {},
        sharePlayers: () => {},
        openPlayersQr: () => {},
        saveSettings: () => {},
        togglePayment: () => {},
        isSessionReadOnly: true
      }
    })
    const historyWrapper = mount(HistoryPage, {
      props: {
        state: {
          session: { type: 'liveShare' },
          history: []
        },
        playerName: (id) => `p${id}`,
        matchLevelLabel: (level) => level,
        updateHistoryWinner: () => {},
        isSessionReadOnly: true
      }
    })

    expect(memberWrapper.get('[data-testid="export-members"]').element.disabled).toBe(false)
    expect(historyWrapper.get('[data-testid="export-history"]').element.disabled).toBe(false)
  })

  it('defaults history to matches and loads payment events from its tab', async () => {
    const apiRequest = vi.fn().mockResolvedValue({
      items: [{ id: 1, playerName: 'Player A', paid: true, amount: 125, createdAt: '28/07/2026 12:00' }]
    })
    const wrapper = mount(HistoryPage, {
      props: {
        state: { session: { id: 'session-1', type: 'liveMatch' }, settings: {}, history: [] },
        playerName: (id) => `p${id}`,
        matchLevelLabel: (level) => level,
        updateHistoryWinner: () => {},
        apiRequest
      }
    })

    expect(wrapper.text()).toContain('ประวัติการแข่งขัน')
    expect(apiRequest).not.toHaveBeenCalled()
    const paymentTab = wrapper.findAll('button').find((button) => button.text().includes('ประวัติการชำระเงิน'))
    await paymentTab.trigger('click')
    await flushPromises()
    expect(apiRequest).toHaveBeenCalledWith('/api/sessions/session-1/payment-events?page=1&pageSize=100')
    expect(wrapper.text()).toContain('Player A')
    expect(wrapper.text()).toContain('฿125')
  })

  it('filters match and payment history by player name', async () => {
    const names = { 1: 'Alice', 2: 'Partner A', 3: 'Opponent A', 4: 'Opponent B', 5: 'Bob', 6: 'Partner B', 7: 'Opponent C', 8: 'Opponent D' }
    const apiRequest = vi.fn().mockResolvedValue({
      items: [
        { id: 'pay-a', playerName: 'Alice', paid: true, amount: 100, createdAt: '29/08/2026 10:00' },
        { id: 'pay-b', playerName: 'Bob', paid: true, amount: 200, createdAt: '29/08/2026 11:00' }
      ]
    })
    const wrapper = mount(HistoryPage, {
      props: {
        state: {
          session: { id: 'session-1', type: 'liveMatch' },
          settings: {},
          history: [
            { id: 1, a1: 1, a2: 2, b1: 3, b2: 4, court: '1', level: 'light', status: 'completed', winner: 'A', scores: [], shuttles: 0 },
            { id: 2, a1: 5, a2: 6, b1: 7, b2: 8, court: '2', level: 'light', status: 'completed', winner: 'B', scores: [], shuttles: 0 }
          ]
        },
        playerName: (id) => names[id] || `p${id}`,
        matchLevelLabel: (level) => level,
        updateHistoryWinner: () => {},
        apiRequest
      }
    })

    await wrapper.get('input[aria-label="กรองประวัติด้วยชื่อ"]').setValue('Alice')
    expect(wrapper.findAll('[data-testid="match-history-item"]')).toHaveLength(1)
    expect(wrapper.get('[data-testid="match-history-item"]').text()).toContain('Alice')

    const paymentTab = wrapper.findAll('button').find((button) => button.text().includes('ประวัติการชำระเงิน'))
    await paymentTab.trigger('click')
    await flushPromises()
    expect(wrapper.findAll('[data-testid="payment-history-item"]')).toHaveLength(1)
    expect(wrapper.get('[data-testid="payment-history-item"]').text()).toContain('Alice')
    expect(wrapper.get('[data-testid="payment-history-item"]').text()).not.toContain('Bob')
  })

  it('uses server pagination and search for match history', async () => {
    vi.useFakeTimers()
    const loadMatchHistory = vi.fn().mockResolvedValue(undefined)
    const wrapper = mount(HistoryPage, {
      props: {
        state: {
          session: { id: 'session-1', type: 'liveMatch' },
          settings: {},
          history: [{ id: 999, a1: 9, a2: 10, b1: 11, b2: 12 }],
          historyView: {
            items: [{ id: 81, a1: 1, a2: 2, b1: 3, b2: 4, court: '1', status: 'finished', scores: [], shuttles: 0 }],
            page: 2, pageSize: 20, total: 125, totalPages: 7, search: ''
          }
        },
        playerName: (id) => `p${id}`,
        updateHistoryWinner: vi.fn(),
        loadMatchHistory
      }
    })

    expect(wrapper.text()).toContain('125 รายการ')
    expect(wrapper.text()).toContain('หน้า 2 / 7')
    expect(wrapper.text()).toContain('เกมที่')
    expect(wrapper.text()).toContain('81')
    expect(wrapper.text()).not.toContain('999')
    await wrapper.findAll('[data-testid="match-history-pagination"] button')[1].trigger('click')
    expect(loadMatchHistory).toHaveBeenCalledWith(3, '')

    await wrapper.get('input[aria-label="กรองประวัติด้วยชื่อ"]').setValue('Alice')
    await vi.advanceTimersByTimeAsync(350)
    expect(loadMatchHistory).toHaveBeenCalledWith(1, 'Alice')
    wrapper.unmount()
    vi.useRealTimers()
  })

  it('refreshes the shared queue every 9 seconds', async () => {
    vi.useFakeTimers()
    const originalUrl = window.location.href
    window.history.pushState({}, '', '/?view=queue&session=test-session')
    const statePayload = {
      tab: 'home',
      theme: 'light',
      session: { id: 'test-session', name: 'Test Session', adminPasscode: '', unlocked: false },
      settings: {
        entryFee: 0,
        shuttleFee: 0,
        courtCount: 1,
        courtNames: ['สนาม 1'],
        levels: ['light', 'middle', 'heavy'],
        allowCrossLevel: true,
        crossLevelRange: 1,
        randomPriority: 'level',
        showPaymentOnShare: true,
        resetPlayersAfterFinish: true,
        startMatchWithShuttle: true
      },
      players: [
        { id: 1, name: 'Player 1', avatarUrl: '/api/member-avatar/m1?v=1' },
        { id: 2, name: 'Player 2' },
        { id: 3, name: 'Player 3' },
        { id: 4, name: 'Player 4' }
      ],
      couples: [],
      pending: [],
      queue: [],
      live: [],
      history: [],
      nextIds: { player: 0, match: 0, couple: 0, pending: 0 }
    }
    const fetchMock = vi.fn(() => Promise.resolve({
      ok: true,
      json: () => Promise.resolve(statePayload)
    }))
    const originalFetch = globalThis.fetch
    globalThis.fetch = fetchMock

    const wrapper = mount(App)
    await Promise.resolve()
    await Promise.resolve()
    expect(fetchMock).toHaveBeenCalledTimes(1)

    const stateRequestCount = () => fetchMock.mock.calls.filter(([url]) => String(url).endsWith('/api/sessions/test-session/state?view=queue')).length
    const announcementRequestCount = () => fetchMock.mock.calls.filter(([url]) => String(url).includes('/api/sessions/test-session/queue-announcement?watch=')).length

    await vi.advanceTimersByTimeAsync(8999)
    expect(stateRequestCount()).toBe(1)
    expect(announcementRequestCount()).toBe(9)
    await vi.advanceTimersByTimeAsync(1)
    await Promise.resolve()
    expect(stateRequestCount()).toBe(2)
    expect(announcementRequestCount()).toBe(10)

    wrapper.unmount()
    const requestsBeforeUnmountWait = fetchMock.mock.calls.length
    await vi.advanceTimersByTimeAsync(9000)
    expect(fetchMock).toHaveBeenCalledTimes(requestsBeforeUnmountWait)

    globalThis.fetch = originalFetch
    window.history.pushState({}, '', originalUrl)
    vi.useRealTimers()
  })

  it('shows live shared queue status and elapsed play time', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-06-17T10:17:00+07:00'))
    const wrapper = mount(SharedQueuePage, {
      props: {
        state: {
          session: { name: 'Test Session' },
          settings: { courtNames: ['สนาม 1'] },
          queue: [],
          live: [
            { id: 3, court: 'สนาม 1', level: 'middle', a1: 1, a2: 2, b1: 3, b2: 4, shuttles: 1, startedAt: '10:00' }
          ]
        },
        share: { loading: false, error: '' },
        playerName: (id) => `p${id}`,
        matchLevelLabel: () => 'กลาง'
      }
    })

    expect(wrapper.text()).toContain('กำลังแข่ง')
    expect(wrapper.text()).toContain('ตีมาแล้ว 17 นาที')
    expect(wrapper.text()).toContain('เริ่ม 10:00')
    expect(wrapper.get('[data-testid="shared-queue-navbar-clock"]').classes()).toContain('shared-navbar-clock')
    expect(wrapper.get('[data-testid="shared-queue-navbar-clock"]').text()).toContain('10:17:00')
    wrapper.unmount()
    vi.useRealTimers()
  })

  it('plays a five-second desktop player showcase when a queued match is announced', async () => {
    vi.useFakeTimers()
    vi.stubGlobal('Image', class {
      set src(url) { Promise.resolve().then(() => this.onload?.()) }
      async decode() {}
    })
    const queuedMatch = {
      id: 21,
      court: '-',
      level: 'middle',
      a1: 1,
      a2: 2,
      b1: 3,
      b2: 4
    }
    const baseState = {
      session: { name: 'Showcase Session' },
      settings: { courtNames: ['สนาม 1'] },
      players: [
        { id: 1, name: 'Player 1', avatarUrl: '/api/member-avatar/m1?v=1' },
        { id: 2, name: 'Player 2' },
        { id: 3, name: 'Player 3' },
        { id: 4, name: 'Player 4' }
      ],
      pending: [],
      queue: [queuedMatch],
      live: [],
      queueAnnouncement: { sequence: 0, matchId: 0, court: '' }
    }
    const wrapper = mount(SharedQueuePage, {
      props: {
        state: baseState,
        share: { loading: false, error: '' },
        playerName: (id) => `Player ${id}`,
        matchLevelLabel: () => 'กลาง'
      }
    })

    expect(wrapper.find('[data-testid="match-start-showcase"]').exists()).toBe(false)
    await wrapper.setProps({
      state: {
        ...baseState,
        queueAnnouncement: { sequence: 1, matchId: 21, court: 'สนาม 1', announcedAt: '2026-10-05T02:00:00Z' }
      }
    })
    await flushPromises()

    const showcase = wrapper.get('[data-testid="match-start-showcase"]')
    expect(showcase.text()).toContain('เกมที่ 21')
    expect(showcase.text()).toContain('สนาม 1')
    expect(showcase.text()).toContain('กรุณาไปที่สนาม')
    expect(showcase.text()).toContain('Player 1')
    expect(showcase.text()).toContain('Player 4')
    expect(showcase.findAll('.match-showcase-player')).toHaveLength(4)
    expect(showcase.get('.match-showcase-portrait-image').attributes('src')).toBe('/api/member-avatar/m1?v=1')
    expect(wrapper.get('.shared-next-fight-row').text()).toContain('Player 1')

    await vi.advanceTimersByTimeAsync(4999)
    expect(wrapper.find('[data-testid="match-start-showcase"]').exists()).toBe(true)
    await vi.advanceTimersByTimeAsync(1)
    await flushPromises()
    expect(wrapper.find('[data-testid="match-start-showcase"]').exists()).toBe(false)
    expect(wrapper.get('.shared-next-fight-row').text()).toContain('Player 1')

    wrapper.unmount()
    vi.unstubAllGlobals()
    vi.useRealTimers()
  })

  it('waits for missing queue data, preserves names and orders consecutive announcements across language changes', async () => {
    vi.useFakeTimers()
    const state = reactive(sessionStatePayload('liveMatch'))
    state.players = ['ประวัติ', 'Save', 'สมาชิก', 'Home'].map((name, i) => ({ id: i + 1, name }))
    state.players[0].avatarUrl = '/unavailable.jpg'
    const wrapper = mount(SharedQueuePage, {
      props: { state, share: { loading: false }, playerName: id => state.players[id - 1].name, matchLevelLabel: () => 'A' }
    })
    const intro = () => wrapper.find('[data-testid="match-start-showcase"]')
    try {
      state.queueAnnouncement = { sequence: 1, matchId: 1, court: 'สนาม 2' }
      await flushPromises()
      expect(intro().exists()).toBe(false)
      state.queue = [1, 2].map(id => ({ id, a1: 1, a2: 2, b1: 3, b2: 4 }))
      await flushPromises()
      expect(intro().exists()).toBe(false)
      await vi.advanceTimersByTimeAsync(2000)
      expect(intro().text()).toContain('เกมที่ 1')
      expect(intro().find('img').exists()).toBe(false)
      expect(intro().findAll('.avatar').map(el => el.classes()[1])).toEqual(['A1', 'A2', 'B1', 'B2'])
      await vi.advanceTimersByTimeAsync(2000)
      setLanguage('en')
      state.queueAnnouncement = { sequence: 2, matchId: 2, court: 'สนาม 3' }
      await flushPromises()
      expect(intro().text()).toContain('COURT 2')
      expect(intro().findAll('.match-showcase-nameplate strong').map(el => el.text())).toEqual(state.players.map(p => p.name))
      await vi.advanceTimersByTimeAsync(3899)
      expect(intro().exists()).toBe(false)
      await vi.advanceTimersByTimeAsync(1)
      expect(intro().text()).toContain('MATCH 2')
      state.queue = [...state.queue]
      await vi.advanceTimersByTimeAsync(6000)
      expect(intro().exists()).toBe(false)
    } finally {
      wrapper.unmount()
      setLanguage('th')
      vi.useRealTimers()
    }
  })

  it('keeps the same VS portraits until speech ends and ignores repeated playback snapshots', async () => {
    vi.useFakeTimers()
    const images = new Map()
    vi.stubGlobal('Image', class {
      set src(url) { images.set(url, this) }
      async decode() {}
    })
    const state = reactive(sessionStatePayload('liveMatch'))
    state.players = [{ id: 1, name: 'Ann', avatarUrl: '/photo.jpg', rank: 'gold' }, { id: 2, name: 'Bob', rank: 'bronze' }]
    const wrapper = mount(SharedQueuePage, {
      props: { state, share: { loading: false }, playerName: id => state.players[id - 1].name, matchLevelLabel: () => 'A' }
    })
    const call = { sequence: 4, matchId: 3, slots: [1, 0, 2, 0], court: 'สนาม 3' }
    const phase = async value => {
      state.queuePlayback = { ...call, phase: value }
      await flushPromises()
    }
    try {
      await phase('preparing')
      expect(wrapper.emitted('photos-ready')).toBeUndefined()
      await vi.advanceTimersByTimeAsync(2000)
      await phase('playing')
      expect(wrapper.findAll('.avatar')).toHaveLength(2)
      for (const image of images.values()) await image.onload()
      await vi.advanceTimersByTimeAsync(8000)
      expect(wrapper.findAll('.avatar')).toHaveLength(2)
      expect(wrapper.emitted('photos-ready')).toBeUndefined()
      await phase('done')
      await vi.advanceTimersByTimeAsync(400)
      await phase('playing')
      expect(wrapper.find('.match-start-showcase').exists()).toBe(false)
      call.sequence++
      await phase('preparing')
      expect(wrapper.emitted('photos-ready')).toEqual([[5]])
      await phase('playing')
      expect(wrapper.find('.rank-gold img').exists()).toBe(true)
      expect(wrapper.find('.match-showcase-nameplate small').exists()).toBe(false)
      state.players[0].rank = 'vip'
      await flushPromises()
      expect(wrapper.get('.rank-vip img').attributes('src')).toBe('/photo.jpg')
      expect(wrapper.emitted('photos-ready')).toEqual([[5]])
      expect(wrapper.find('.rank-bronze .avatar').exists()).toBe(true)
      expect(wrapper.findAll('.rank-frame')).toHaveLength(2)
      expect(wrapper.findAll('.avatar')).toHaveLength(1)
      await phase('done')
      await vi.advanceTimersByTimeAsync(4999)
      expect(wrapper.find('.match-start-showcase').exists()).toBe(true)
      await vi.advanceTimersByTimeAsync(1)
      expect(wrapper.find('.match-start-showcase').exists()).toBe(false)
    } finally {
      wrapper.unmount()
      vi.unstubAllGlobals()
      vi.useRealTimers()
    }
  })

  it('preloads the next court’s wolf and turn without fetching its player photos', async () => {
    const urls = []
    vi.stubGlobal('Image', class {
      set src(url) { urls.push(url) }
    })
    const state = reactive(sessionStatePayload('liveMatch'))
    state.players = ['vip', 'bronze', 'platinum', 'silver'].map((rank, i) => ({
      id: i + 1, rank, avatarUrl: '/qa-photo-' + i
    }))
    state.queue = [{ id: 1, a1: 1, b1: 2 }, { id: 2, a1: 3, b1: 4 }]
    const wrapper = mount(SharedQueuePage, {
      props: { state, share: { loading: false }, playerName: String, matchLevelLabel: () => '' }
    })
    try {
      for (const name of ['run-vip', 'run-platinum', 'turn-platinum']) {
        expect(urls.filter(url => url.includes(name))).toHaveLength(1)
      }
      expect(urls).toContain('/qa-photo-0')
      expect(urls).not.toContain('/qa-photo-2')
    } finally {
      wrapper.unmount()
      vi.unstubAllGlobals()
    }
  })

  it('uses one ready mascot per call, never waiting for a late sprite or replaying on rank changes', async () => {
    vi.useFakeTimers()
    const images = new Map()
    vi.stubGlobal('Image', class {
      set src(url) { images.set(url, this) }
      async decode() {}
    })
    const state = reactive(sessionStatePayload('liveMatch'))
    state.players = ['vip','platinum','bronze','gold'].map((rank,i)=>({ id:i+1, rank, name:'QA'+i }))
    const wrapper = mount(SharedQueuePage, {
      props: { state, share:{ loading:false }, playerName:String, matchLevelLabel:()=>'' }
    })
    try {
      for(const [sequence,slots,tier] of [[1,[1,0,2,0],''],[2,[1,0,2,0],'vip'],[3,[2,0,3,0],'platinum'],[4,[3,0,4,0],'']]){
        const phase = async phase => {
          state.queuePlayback={sequence,slots,phase,court:String(sequence),matchId:sequence}
          await flushPromises()
        }
        await phase('preparing')
        for(const [src,img] of images) if(!src.includes('run-vip') || sequence!==1) await img.onload()
        await flushPromises()
        expect(wrapper.emitted('photos-ready').at(-1)).toEqual([sequence])
        await phase('playing')
        for(const img of images.values()) await img.onload()
        await vi.advanceTimersByTimeAsync(700)
        expect(wrapper.findAll('.runner')).toHaveLength(tier?1:0)
        if(tier){
          const el=wrapper.get('.runner.'+tier).element
          await phase('playing')
          expect(wrapper.get('.runner').element).toBe(el)
        }
        await phase('done')
        await vi.advanceTimersByTimeAsync(4700)
      }
    } finally {
      wrapper.unmount()
      vi.unstubAllGlobals()
      vi.useRealTimers()
    }
  })

  it('centers the two player cards for a singles match showcase', async () => {
    vi.useFakeTimers()
    const queuedMatch = { id: 22, court: '-', level: 'middle', a1: 1, a2: 0, b1: 2, b2: 0 }
    const baseState = {
      session: { name: 'Singles Showcase' },
      settings: { courtNames: ['สนาม 1'], matchStartAnimationEnabled: true },
      players: [{ id: 1, name: 'Player 1' }, { id: 2, name: 'Player 2' }],
      pending: [],
      queue: [queuedMatch],
      live: [],
      queueAnnouncement: { sequence: 0, matchId: 0, court: '' }
    }
    const wrapper = mount(SharedQueuePage, {
      props: {
        state: baseState,
        share: { loading: false, error: '' },
        playerName: (id) => `Player ${id}`,
        matchLevelLabel: () => 'กลาง'
      }
    })

    await wrapper.setProps({ state: { ...baseState, queueAnnouncement: { sequence: 1, matchId: 22, court: 'สนาม 1' } } })
    await flushPromises()

    const lineup = wrapper.get('.match-showcase-lineup')
    expect(lineup.classes()).toContain('match-showcase-lineup--singles')
    expect(lineup.findAll('.match-showcase-player')).toHaveLength(2)

    wrapper.unmount()
    vi.useRealTimers()
  })

  it('does not play the showcase when a match starts without a new announcement', async () => {
    const queuedMatch = { id: 24, court: '-', level: 'middle', a1: 1, a2: 0, b1: 2, b2: 0 }
    const baseState = {
      session: { id: 'start-only', name: 'Start Only' },
      settings: { courtNames: ['สนาม 1'], matchStartAnimationEnabled: true },
      players: [{ id: 1, name: 'Player 1' }, { id: 2, name: 'Player 2' }],
      pending: [],
      queue: [queuedMatch],
      live: [],
      queueAnnouncement: { sequence: 0, matchId: 0, court: '' }
    }
    const wrapper = mount(SharedQueuePage, {
      props: {
        state: baseState,
        share: { loading: false, error: '' },
        playerName: (id) => `Player ${id}`,
        matchLevelLabel: () => 'กลาง'
      }
    })

    await wrapper.setProps({ state: { ...baseState, queue: [], live: [{ ...queuedMatch, court: 'สนาม 1', startedAt: '18:30' }] } })
    await flushPromises()

    expect(wrapper.find('[data-testid="match-start-showcase"]').exists()).toBe(false)
    expect(wrapper.get('.shared-flight-row--live').text()).toContain('Player 1')
    wrapper.unmount()
  })

  it('does not play the desktop match showcase when the session setting is disabled', async () => {
    const queuedMatch = { id: 23, court: '-', level: 'middle', a1: 1, a2: 0, b1: 2, b2: 0 }
    const baseState = {
      session: { name: 'No Showcase' },
      settings: { courtNames: ['สนาม 1'], matchStartAnimationEnabled: false },
      players: [{ id: 1, name: 'Player 1' }, { id: 2, name: 'Player 2' }],
      pending: [],
      queue: [queuedMatch],
      live: [],
      queueAnnouncement: { sequence: 0, matchId: 0, court: '' }
    }
    const wrapper = mount(SharedQueuePage, {
      props: {
        state: baseState,
        share: { loading: false, error: '' },
        playerName: (id) => `Player ${id}`,
        matchLevelLabel: () => 'กลาง'
      }
    })

    await wrapper.setProps({ state: { ...baseState, queueAnnouncement: { sequence: 1, matchId: 23, court: 'สนาม 1' } } })
    await flushPromises()

    expect(wrapper.find('[data-testid="match-start-showcase"]').exists()).toBe(false)
    expect(wrapper.get('.shared-next-fight-row').text()).toContain('Player 1')
    wrapper.unmount()
  })

  it('fades to available players after ten seconds when enabled', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-06-17T10:15:00+07:00'))
    const wrapper = mount(SharedQueuePage, {
      props: {
        state: {
          session: { name: 'Fade Session' },
          settings: { courtNames: ['สนาม 1'], showWaitingOnQueueShare: true, showWaitTimePairing: true },
          players: [
            { id: 1, name: 'คนรอจับคู่', active: true, paid: false, coupon: true, games: 1, level: 'middle', waitStartedAt: '2026-06-17T03:00:00.000Z' },
            { id: 2, name: 'คนไม่มีสิทธิ์', active: true, paid: false, coupon: false, games: 0, level: 'light' },
            { id: 3, name: 'เข้าแถวรอคิวแล้ว', active: true, paid: false, coupon: true, games: 0, level: 'heavy' },
            { id: 4, name: 'ทีมสร้างเอง', active: true, paid: false, coupon: false, games: 0, level: 'middle' }
          ],
          pending: [{ id: 10, a1: 1, a2: 4, b1: 0, b2: 0 }],
          queue: [{ id: 11, a1: 3, a2: 0, b1: 0, b2: 0 }],
          live: []
        },
        share: { loading: false, error: '' },
        playerName: (id) => `p${id}`,
        matchLevelLabel: () => 'กลาง'
      }
    })

    expect(wrapper.find('.shared-waiting-people').exists()).toBe(false)
    await vi.advanceTimersByTimeAsync(10000)
    expect(wrapper.find('.shared-flight-waiting-summary').text()).toContain('รายชื่อคนที่ยังรอจับคู่ 2 คน')
    expect(wrapper.find('.shared-waiting-people').text()).toContain('คนรอจับคู่')
    expect(wrapper.find('.shared-waiting-people').text()).toContain('ทีมสร้างเอง')
    expect(wrapper.find('.shared-waiting-people').text()).toContain('กำลังจับคู่')
    expect(wrapper.find('.shared-waiting-people').text()).toContain('เวลาที่รอ')
    expect(wrapper.find('.shared-waiting-people').text()).toContain('รอ 15 นาที')
    expect(wrapper.find('.shared-waiting-people').text()).not.toContain('คนไม่มีสิทธิ์')
    expect(wrapper.find('.shared-waiting-people').text()).not.toContain('เข้าแถวรอคิวแล้ว')
    wrapper.unmount()
    vi.useRealTimers()
  })

  it('keeps the shared players refresh interval at 30 seconds', async () => {
    vi.useFakeTimers()
    const originalUrl = window.location.href
    window.history.pushState({}, '', '/?view=players&session=test-session')
    const fetchMock = vi.fn(() => Promise.resolve({
      ok: true,
      json: () => Promise.resolve(sessionStatePayload())
    }))
    const originalFetch = globalThis.fetch
    globalThis.fetch = fetchMock

    const wrapper = mount(App)
    await flushPromises()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(29999)
    expect(fetchMock).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1)
    await flushPromises()
    expect(fetchMock).toHaveBeenCalledTimes(2)

    wrapper.unmount()
    globalThis.fetch = originalFetch
    window.history.pushState({}, '', originalUrl)
    vi.useRealTimers()
  })

  it('renders the desktop flight board and mobile QR overlay without level or shuttle metadata', async () => {
    const wrapper = mount(SharedQueuePage, {
      props: {
        state: {
          session: { id: 'queue-session', name: 'Flight Board' },
          settings: { courtNames: ['สนาม 1', 'สนาม 2'] },
          queue: [{ id: 8, court: '-', level: 'heavy', a1: 1, a2: 2, b1: 3, b2: 4, shuttles: 9 }],
          live: [{ id: 7, court: 'สนาม 2', level: 'middle', a1: 1, a2: 2, b1: 3, b2: 4, shuttles: 4, startedAt: '10:00' }]
        },
        share: { loading: false, error: '' },
        shareLink: 'http://localhost:5173/?view=queue&session=queue-session',
        playerName: (id) => `Player ${id}`,
        matchLevelLabel: () => 'ระดับห้ามแสดง'
      }
    })
    await flushPromises()

    const board = wrapper.get('.shared-flight-board')
    expect(board.classes()).toContain('md:flex')
    expect(wrapper.get('.shared-queue-shell').classes()).toContain('md:hidden')
    expect(board.findAll('.shared-flight-row')).toHaveLength(2)
    expect(board.get('.shared-next-fight-row').text()).toContain('คู่ถัดไป')
    expect(board.findAll('.shared-fighter-name')).toHaveLength(2)
    expect(board.get('.shared-fighter-name--a').attributes('title')).toBe('Player 1 + Player 2')
    expect(board.get('.shared-fighter-name--b').attributes('title')).toBe('Player 3 + Player 4')
    expect(wrapper.find('.shared-next-fight-card').exists()).toBe(false)
    expect(wrapper.find('.shared-next-bout').exists()).toBe(false)
    expect(board.text()).toContain('รอเลือกสนาม')
    expect(board.text()).not.toContain('ระดับห้ามแสดง')
    expect(board.text()).not.toContain('ลูกแบด')
    expect(wrapper.get('[data-testid="shared-queue-qr"] img').attributes('src')).toContain('data:image/png;base64,')
  })

  it('packs a long shared queue into the dense TV grid', () => {
    const queue = Array.from({ length: 18 }, (_, index) => ({
      id: index + 1,
      level: 'middle',
      a1: 1,
      a2: 2,
      b1: 3,
      b2: 4
    }))
    const wrapper = mount(SharedQueuePage, {
      props: {
        state: {
          session: { name: 'TV Session' },
          settings: { courtNames: ['สนาม 1', 'สนาม 2'] },
          queue,
          live: []
        },
        share: { loading: false, error: '' },
        playerName: (id) => `p${id}`,
        matchLevelLabel: () => 'กลาง'
      }
    })

    expect(wrapper.get('.shared-queue-page').classes()).toContain('shared-queue-page--dense')
    expect(wrapper.findAll('.shared-waiting-card')).toHaveLength(18)
    expect(wrapper.get('.shared-match-grid').attributes('style')).toContain('--tv-grid-columns: 5')
    expect(wrapper.get('.shared-match-grid').attributes('style')).toContain('--tv-grid-rows: 4')
  })

  it('locks the create session modal while a request is pending', async () => {
    const forms = reactive({
      sessionCreateType: 'liveMatch', sessionCreateName: 'Slow network',
      sessionCreateSubmitting: false, sessionCreateStatus: ''
    })
    let resolveCreate
    const createRequest = vi.fn()
    const createSession = () => {
      if (forms.sessionCreateSubmitting) return
      forms.sessionCreateSubmitting = true
      forms.sessionCreateStatus = 'กำลังสร้าง Session กรุณารอสักครู่...'
      createRequest()
      return new Promise((resolve) => { resolveCreate = resolve })
    }
    const wrapper = mount(AdminSupervisorPage, {
      props: {
        auth: { user: { coins: 10 }, sessions: [], liveMatchSessionCost: 1, liveShareSessionCost: 1, defaultSettings: {} },
        forms,
        ui: { showCreateSessionModal: true, showAdminDefaultSettingsModal: false },
        money: (value) => `${value}`,
        createSession,
        openOwnedSession: vi.fn(), refreshAdminSupervisor: vi.fn(), navigateAdminFeature: vi.fn(), saveAdminDefaultSettings: vi.fn(),
        addAdminDefaultShuttleBrand: vi.fn(), removeAdminDefaultShuttleBrand: vi.fn(), addAdminDefaultCourt: vi.fn(), removeAdminDefaultCourt: vi.fn(), addAdminDefaultLevel: vi.fn(), removeAdminDefaultLevel: vi.fn()
      }
    })
    const createButton = wrapper.findAll('button').find((button) => button.text().trim() === 'สร้าง')
    await createButton.trigger('click')
    await wrapper.vm.$nextTick()
    await createButton.trigger('click')
    expect(createRequest).toHaveBeenCalledOnce()
    expect(createButton.attributes('disabled')).toBeDefined()
    expect(wrapper.text()).toContain('กำลังสร้าง Session...')
    expect(wrapper.get('input[placeholder="ชื่อ session"]').attributes('disabled')).toBeDefined()
    resolveCreate()
  })

  it('confirms deleting a session with the exact refund shown', async () => {
    const deleteSession = vi.fn().mockResolvedValue({})
    const session = {
      id: 'session-1', name: 'Unused session', type: 'liveMatch', players: 2, matches: 0, revenue: 0,
      deletable: true, refundAvailable: true, refundDescription: 'คืน 49 Coin'
    }
    const wrapper = mount(BackofficePage, {
      props: {
        forms: {
          backofficeTab: 'members', backofficeSummary: { users: [], coinLedger: [], coinPurchaseOrders: [], activityLogs: [] },
          backofficeAdminDetail: { user: { id: 'admin-1', name: 'Admin', coins: 10 }, sessions: [session], coinLedger: [], orders: [], benefits: {}, features: {} },
          backofficeBenefitStatus: ''
        },
        ui: { showBackofficeAdminModal: true }, backoffice: { unlocked: true },
        deleteBackofficeAdminSession: deleteSession,
        loadBackoffice: vi.fn(), openBackofficeAdminDetail: vi.fn(), saveBackofficeAdminDiscount: vi.fn(), saveBackofficeAdminFeatures: vi.fn(), saveBackofficeAdminSubscription: vi.fn(), cancelBackofficeAdminSubscription: vi.fn(),
        coinOrderStatusText: () => '', coinOrderStatusClass: () => ''
      }
    })
    const refundButton = wrapper.findAll('button').find((button) => button.text().includes('ลบและคืนเงิน'))
    await refundButton.trigger('click')
    expect(wrapper.text()).toContain('คืน 49 Coin')
    const confirmButton = wrapper.findAll('button').filter((button) => button.text().trim() === 'ลบและคืนเงิน').at(-1)
    await confirmButton.trigger('click')
    await flushPromises()
    expect(deleteSession).toHaveBeenCalledWith(session, true)
  })
})
