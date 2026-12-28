<script setup>
import { courtText, uiText } from '../i18n'
import { computed, ref } from 'vue'
import { Activity, BarChart3, CircleDollarSign, ClipboardList, Clock3, CreditCard, Download, Medal, RefreshCw, Shuffle, Trophy, Users } from '@lucide/vue'
import { exportDashboardExcel } from '../excelExport'

const props = defineProps([
  'state',
  'activePlayerCount',
  'totalRecordedMatches',
  'pairingPatternSummary',
  'cancelledMatches',
  'averageGames',
  'minGames',
  'maxGames',
  'totalShuttles',
  'paymentPercent',
  'money',
  'totalRevenue',
  'paidRevenue',
  'unpaidRevenue',
  'liveShareCourtHours',
  'liveSharePlayerHours',
  'liveShareCourtCost',
  'liveShareShuttleCost',
  'liveShareSessionCost',
  'unpaidPlayers',
  'topPlayers',
  'quietPlayers',
  'topWinners',
  'playerCost',
  'playerOutstandingCost',
  'playerScore',
  'levelLabel',
  'selectAdminTab'
])
const outstandingCost = (player) => props.playerOutstandingCost ? props.playerOutstandingCost(player) : (player.paid ? 0 : Number(props.playerCost(player) || 0))

const exportLoading = ref(false)
const exportError = ref('')
const playerReportPage = ref(1)
const playerReportPageSize = ref(10)

const shuttleBrandSummary = computed(() => {
  const counts = new Map()
  const brandName = (brandId) => props.state.settings.shuttleBrands?.find((brand) => brand.id === brandId)?.name || 'ลูกแบดทั่วไป'
  for (const match of [...(props.state.live || []), ...(props.state.history || [])]) {
    if (match.status === 'cancelled' && match.shuttleReturned) continue
    const items = Array.isArray(match.shuttleSequenceItems) && match.shuttleSequenceItems.length
      ? match.shuttleSequenceItems
      : String(match.shuttleSequence || '').split(',').filter(Boolean).map((part) => ({ brandId: 'default', number: Number(part) }))
    for (const item of items) {
      const id = item.brandId || 'default'
      counts.set(id, (counts.get(id) || 0) + 1)
    }
  }
  return Array.from(counts.entries()).map(([brandId, count]) => ({ brandId, name: brandName(brandId), count }))
})

const activePlayers = computed(() => (props.state.players || []).filter((player) => player.active !== false))
const completedMatches = computed(() => (props.state.history || []).filter((match) => match.status !== 'cancelled'))
const reportMatches = computed(() => [
  ...(props.state.queue || []).map((match) => ({ ...match, reportPhase: 'queue' })),
  ...(props.state.live || []).map((match) => ({ ...match, reportPhase: 'live' })),
  ...completedMatches.value.map((match) => ({ ...match, reportPhase: 'history' }))
])
const pairingPatternDefinitions = [
  { id: 'pair_pair', name: 'คู่ พบ คู่', detail: 'ผู้เล่นมาเป็นคู่ทั้ง 2 ฝั่ง', tone: 'bg-court-500' },
  { id: 'pair_two_singles', name: 'คู่และคนเดี่ยว', detail: '1 คู่ รวมกับผู้เล่นเดี่ยว 2 คน', tone: 'bg-sky-500' },
  { id: 'four_singles', name: 'คนเดี่ยว 4 คน', detail: 'ผู้เล่นส่งชื่อแยกกันทั้งหมด', tone: 'bg-amber-500' },
  { id: 'one_one', name: 'เกมเดี่ยว', detail: 'ผู้เล่นเดี่ยวพบกัน 2 คน', tone: 'bg-violet-500' },
  { id: 'manual_four', name: 'สร้างทีม 4 คนเอง', detail: 'ผู้ดูแลจัดผู้เล่นทั้ง 2 ทีมเอง', tone: 'bg-rose-500' }
]
const pairingPatternReport = computed(() => {
  const source = props.pairingPatternSummary && typeof props.pairingPatternSummary === 'object'
    ? props.pairingPatternSummary
    : [...(props.state.live || []), ...completedMatches.value].reduce((counts, match) => {
        const pattern = pairingPatternDefinitions.some((item) => item.id === match.pairingPattern)
          ? match.pairingPattern
          : 'legacy_unknown'
        counts[pattern] = (counts[pattern] || 0) + 1
        return counts
      }, {})
  const total = pairingPatternDefinitions.reduce((sum, item) => sum + Number(source[item.id] || 0), 0)
  return pairingPatternDefinitions.map((item) => {
    const count = Number(source[item.id] || 0)
    return { ...item, count, percent: total ? Math.round((count / total) * 100) : 0 }
  })
})
const pairingPatternTotal = computed(() => pairingPatternReport.value.reduce((sum, item) => sum + item.count, 0))

function matchDurationMinutes(match) {
  if (!match?.startedAt || !match?.endedAt) return 0
  const start = Date.parse(match.startedAt)
  const end = Date.parse(match.endedAt)
  if (Number.isFinite(start) && Number.isFinite(end) && end >= start) return Math.round((end - start) / 60000)
  const toMinute = (value) => {
    const part = String(value).match(/(\d{1,2}):(\d{2})/)
    return part ? Number(part[1]) * 60 + Number(part[2]) : 0
  }
  const startMinute = toMinute(match.startedAt)
  let endMinute = toMinute(match.endedAt)
  if (endMinute < startMinute) endMinute += 1440
  return Math.max(0, endMinute - startMinute)
}

const matchDurations = computed(() => completedMatches.value.map(matchDurationMinutes).filter((minute) => minute > 0))
const averageMatchMinutes = computed(() => matchDurations.value.length
  ? Math.round(matchDurations.value.reduce((sum, minute) => sum + minute, 0) / matchDurations.value.length)
  : 0)
const totalPlays = computed(() => activePlayers.value.reduce((sum, player) => sum + Number(player.games || 0), 0))
const resultSummary = computed(() => {
  const result = { A: 0, B: 0, draw: 0, noResult: 0 }
  for (const match of completedMatches.value) {
    if (match.winner === 'A') result.A += 1
    else if (match.winner === 'B') result.B += 1
    else if (match.winner === 'draw') result.draw += 1
    else result.noResult += 1
  }
  return result
})
const courtReport = computed(() => {
  const names = new Set(props.state.settings?.courtNames || [])
  reportMatches.value.forEach((match) => {
    if (match.court && match.court !== '-') names.add(match.court)
  })
  return [...names].map((name) => {
    const queue = (props.state.queue || []).filter((match) => match.court === name).length
    const live = (props.state.live || []).filter((match) => match.court === name).length
    const finished = completedMatches.value.filter((match) => match.court === name)
    const cancelled = (props.state.history || []).filter((match) => match.court === name && match.status === 'cancelled').length
    return {
      name,
      queue,
      live,
      finished: finished.length,
      cancelled,
      total: queue + live + finished.length,
      shuttles: finished.reduce((sum, match) => sum + Number(match.shuttles || 0), 0)
    }
  }).sort((a, b) => b.total - a.total || a.name.localeCompare(b.name, 'th'))
})
const maxCourtMatches = computed(() => Math.max(1, ...courtReport.value.map((court) => court.total)))
const levelReport = computed(() => {
  const groups = new Map()
  for (const match of reportMatches.value) {
    const key = match.level || 'unknown'
    const current = groups.get(key) || { level: key, queue: 0, live: 0, finished: 0, total: 0 }
    current[match.reportPhase === 'history' ? 'finished' : match.reportPhase] += 1
    current.total += 1
    groups.set(key, current)
  }
  return [...groups.values()].sort((a, b) => b.total - a.total)
})
const playerReport = computed(() => [...activePlayers.value]
  .sort((a, b) => Number(b.games || 0) - Number(a.games || 0) || String(a.name).localeCompare(String(b.name), 'th')))
const playerReportTotalPages = computed(() => Math.max(1, Math.ceil(playerReport.value.length / playerReportPageSize.value)))
const currentPlayerReportPage = computed(() => Math.min(playerReportPage.value, playerReportTotalPages.value))
const paginatedPlayerReport = computed(() => {
  const start = (currentPlayerReportPage.value - 1) * playerReportPageSize.value
  return playerReport.value.slice(start, start + playerReportPageSize.value)
})
const playerReportFrom = computed(() => playerReport.value.length ? (currentPlayerReportPage.value - 1) * playerReportPageSize.value + 1 : 0)
const playerReportTo = computed(() => Math.min(currentPlayerReportPage.value * playerReportPageSize.value, playerReport.value.length))

function changePlayerReportPage(page) {
  playerReportPage.value = Math.max(1, Math.min(Number(page) || 1, playerReportTotalPages.value))
}
const completedPercent = computed(() => {
  const decided = completedMatches.value.length + (props.cancelledMatches || []).length
  return decided ? Math.round((completedMatches.value.length / decided) * 100) : 0
})

async function exportExcel() {
  if (exportLoading.value) return
  exportLoading.value = true
  exportError.value = ''
  try {
    await exportDashboardExcel(props)
  } catch (error) {
    exportError.value = error?.message || 'สร้างไฟล์ Excel ไม่สำเร็จ'
  } finally {
    exportLoading.value = false
  }
}
</script>

<template>
  <section class="match-page match-page-dashboard grid gap-4">
    <div class="match-overview-panel rounded-lg border border-stone-200 bg-white p-4 dark:border-stone-700 dark:bg-stone-900 sm:p-5">
      <div class="match-page-heading">
        <div>
          <p class="text-sm font-semibold text-court-600 dark:text-court-500">{{ uiText('ภาพรวมวันนี้') }}</p>
          <h1 class="mt-1 text-2xl font-black leading-tight sm:text-3xl">{{ state.session.name }}</h1>
          <p class="mt-1 text-sm text-stone-500 dark:text-stone-400">{{ uiText('อัปเดตจากสมาชิก คิว สนามที่กำลังเล่น และประวัติการแข่งขัน') }}</p>
        </div>
        <div class="grid grid-cols-2 gap-2 sm:min-w-64">
          <button class="inline-flex h-11 items-center justify-center gap-2 rounded-md bg-court-500 px-3 text-sm font-bold text-white" @click="selectAdminTab('livematch')">
            <Shuffle class="h-4 w-4" />
            {{ uiText('จัดคู่') }}
          </button>
          <button class="inline-flex h-11 items-center justify-center gap-2 rounded-md border border-stone-200 bg-paper-50 px-3 text-sm font-bold dark:border-stone-700 dark:bg-stone-800" @click="selectAdminTab('players')">
            <Users class="h-4 w-4" />
            {{ uiText('สมาชิก') }}
          </button>
          <button
            class="col-span-2 inline-flex h-11 items-center justify-center gap-2 rounded-md border border-court-200 bg-court-500/10 px-3 text-sm font-bold text-court-700 disabled:cursor-wait disabled:opacity-60 dark:border-court-900/60 dark:text-court-300"
            :disabled="exportLoading"
            data-testid="export-dashboard"
            @click="exportExcel"
          >
            <Download class="h-4 w-4" />
            {{ exportLoading ? uiText('กำลังสร้าง Excel...') : 'Export Excel' }}
          </button>
          <p v-if="exportError" class="col-span-2 text-right text-xs font-bold text-rose-700 dark:text-rose-300">{{ uiText(exportError) }}</p>
        </div>
      </div>

      <div class="match-dashboard-primary mt-5 grid grid-cols-2 gap-2 sm:gap-3 lg:grid-cols-4">
        <div class="rounded-md bg-paper-100 p-4 dark:bg-stone-800">
          <div class="flex items-center justify-between gap-3">
            <p class="text-sm text-stone-500 dark:text-stone-400">{{ uiText('ผู้เล่นวันนี้') }}</p>
            <Users class="h-5 w-5 text-court-500" />
          </div>
          <p class="mt-2 text-3xl font-black">{{ activePlayerCount }}</p>
        </div>
        <div class="rounded-md bg-paper-100 p-4 dark:bg-stone-800">
          <div class="flex items-center justify-between gap-3">
            <p class="text-sm text-stone-500 dark:text-stone-400">{{ uiText('เกมทั้งหมด') }}</p>
            <ClipboardList class="h-5 w-5 text-court-500" />
          </div>
          <p class="mt-2 text-3xl font-black">{{ totalRecordedMatches }}</p>
          <p class="text-xs text-stone-500 dark:text-stone-400">{{ uiText('คิว') }} {{ state.queue.length }} {{ uiText('· กำลังเล่น') }} {{ state.live.length }} {{ uiText('· เกมจริง') }} {{ state.history.length - cancelledMatches.length }} {{ uiText('· ยกเลิก') }} {{ cancelledMatches.length }}</p>
        </div>
        <div class="rounded-md bg-paper-100 p-4 dark:bg-stone-800">
          <div class="flex items-center justify-between gap-3">
            <p class="text-sm text-stone-500 dark:text-stone-400">{{ uiText('เฉลี่ยเกมต่อคน') }}</p>
            <BarChart3 class="h-5 w-5 text-court-500" />
          </div>
          <p class="mt-2 text-3xl font-black">{{ averageGames.toFixed(2) }}</p>
          <p class="text-xs text-stone-500 dark:text-stone-400">{{ uiText('ต่ำสุด') }} {{ minGames }} {{ uiText('· สูงสุด') }} {{ maxGames }}</p>
        </div>
        <div class="rounded-md bg-paper-100 p-4 dark:bg-stone-800">
          <div class="flex items-center justify-between gap-3">
            <p class="text-sm text-stone-500 dark:text-stone-400">{{ uiText('ลูกแบดใช้จริง') }}</p>
            <RefreshCw class="h-5 w-5 text-court-500" />
          </div>
          <p class="mt-2 text-3xl font-black">{{ totalShuttles }}</p>
          <p class="text-xs text-stone-500 dark:text-stone-400">{{ uiText('ลูกแบดรวม') }} {{ totalShuttles * 4 }} {{ uiText('ลูก') }}</p>
        </div>
      </div>

      <div class="match-dashboard-status mt-4 grid grid-cols-3 gap-2 sm:gap-3">
        <div class="rounded-md border border-court-200 bg-court-500/10 p-4 dark:border-court-900/60 dark:bg-court-500/10">
          <p class="text-sm font-bold text-court-700 dark:text-court-300">{{ uiText('ยอดเกมจริง') }}</p>
          <p class="mt-1 text-3xl font-black">{{ totalRecordedMatches }}</p>
          <p class="text-xs font-semibold text-stone-500 dark:text-stone-400">{{ uiText('กำลังเล่น + ประวัติที่ไม่ยกเลิก') }}</p>
        </div>
        <div class="rounded-md border border-amber-200 bg-amber-50 p-4 dark:border-amber-900/60 dark:bg-amber-950/20">
          <p class="text-sm font-bold text-amber-800 dark:text-amber-300">{{ uiText('รอคิว') }}</p>
          <p class="mt-1 text-3xl font-black">{{ state.queue.length }}</p>
          <p class="text-xs font-semibold text-stone-500 dark:text-stone-400">{{ uiText('ยังไม่รวมในยอดเกมจริง') }}</p>
        </div>
        <div class="rounded-md border border-rose-200 bg-rose-50 p-4 dark:border-rose-900/60 dark:bg-rose-950/20">
          <p class="text-sm font-bold text-rose-700 dark:text-rose-300">{{ uiText('ยกเลิก') }}</p>
          <p class="mt-1 text-3xl font-black">{{ cancelledMatches.length }}</p>
          <p class="text-xs font-semibold text-stone-500 dark:text-stone-400">{{ uiText('หักออกจากเกมทั้งหมดแล้ว') }}</p>
        </div>
      </div>

      <div class="match-dashboard-payments mt-4 grid grid-cols-2 gap-2 sm:gap-3 lg:grid-cols-3">
        <div v-if="shuttleBrandSummary.length" class="col-span-2 lg:col-span-1 rounded-md border border-shuttle-400/50 bg-shuttle-400/10 p-4">
          <p class="text-sm font-black text-amber-800 dark:text-shuttle-400">{{ uiText('ลูกแบดตามยี่ห้อ') }}</p>
          <div class="mt-2 flex flex-wrap gap-2">
            <span v-for="item in shuttleBrandSummary" :key="item.brandId" class="rounded-md bg-white px-2.5 py-1 text-xs font-black text-stone-700 dark:bg-stone-900 dark:text-stone-200">
              {{ item.name }} {{ item.count }} {{ uiText('ลูก') }}
            </span>
          </div>
        </div>

        <div class="rounded-md border border-court-200 bg-court-500/10 p-4 dark:border-court-900/60">
          <div class="flex items-center justify-between gap-3">
            <p class="text-sm font-black text-court-700 dark:text-court-300">{{ uiText('ชำระแล้ว') }}</p>
            <CreditCard class="h-5 w-5 text-court-500" />
          </div>
          <p class="mt-1 text-3xl font-black text-court-700 dark:text-court-300">{{ activePlayerCount - unpaidPlayers.length }}</p>
          <p class="text-xs font-semibold text-stone-500 dark:text-stone-400">{{ uiText('จากสมาชิก') }} {{ activePlayerCount }} {{ uiText('คน') }}</p>
        </div>

        <div class="rounded-md border border-amber-200 bg-amber-50 p-4 dark:border-amber-900/60 dark:bg-amber-950/20">
          <div class="flex items-center justify-between gap-3">
            <p class="text-sm font-black text-amber-800 dark:text-amber-300">{{ uiText('ยังไม่ชำระ') }}</p>
            <CreditCard class="h-5 w-5 text-amber-600 dark:text-amber-300" />
          </div>
          <p class="mt-1 text-3xl font-black text-amber-800 dark:text-amber-300">{{ unpaidPlayers.length }}</p>
          <p class="text-xs font-semibold text-stone-500 dark:text-stone-400">{{ uiText('จากสมาชิก') }} {{ activePlayerCount }} {{ uiText('คน') }}</p>
        </div>
      </div>
    </div>

    <section class="grid gap-4" aria-labelledby="match-report-title">
      <div class="flex flex-col gap-2 px-1 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <p class="text-sm font-semibold text-court-600 dark:text-court-400">{{ uiText('รายงาน Match') }}</p>
          <h2 id="match-report-title" class="text-2xl font-black">{{ uiText('สรุปการแข่งขันทั้งหมด') }}</h2>
        </div>
        <p class="text-xs font-bold text-stone-500 dark:text-stone-400">{{ uiText('ข้อมูลคิว · เกมสด · ประวัติ · สมาชิก · การชำระเงิน') }}</p>
      </div>

      <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <article class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
          <div class="flex items-center justify-between gap-2"><p class="text-xs font-bold text-stone-500">{{ uiText('รวมการลงเล่น') }}</p><Users class="h-4 w-4 text-court-500" /></div>
          <p class="mt-2 text-2xl font-black sm:text-3xl">{{ totalPlays }}</p>
          <p class="mt-1 text-xs font-semibold text-stone-500">{{ uiText('จากผู้เล่น') }} {{ activePlayerCount }} {{ uiText('คน') }}</p>
        </article>
        <article class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
          <div class="flex items-center justify-between gap-2"><p class="text-xs font-bold text-stone-500">{{ uiText('เกมจบสมบูรณ์') }}</p><Medal class="h-4 w-4 text-court-500" /></div>
          <p class="mt-2 text-2xl font-black sm:text-3xl">{{ completedMatches.length }}</p>
          <p class="mt-1 text-xs font-semibold text-stone-500">{{ uiText('สำเร็จ') }} {{ completedPercent }}{{ uiText('% ของเกมที่ปิดแล้ว') }}</p>
        </article>
        <article class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
          <div class="flex items-center justify-between gap-2"><p class="text-xs font-bold text-stone-500">{{ uiText('เวลาเฉลี่ยต่อเกม') }}</p><Clock3 class="h-4 w-4 text-court-500" /></div>
          <p class="mt-2 text-2xl font-black sm:text-3xl">{{ averageMatchMinutes || '-' }}<small v-if="averageMatchMinutes" class="ml-1 text-sm">{{ uiText('นาที') }}</small></p>
          <p class="mt-1 text-xs font-semibold text-stone-500">{{ uiText('จาก') }} {{ matchDurations.length }} {{ uiText('เกมที่มีเวลา') }}</p>
        </article>
        <article class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
          <div class="flex items-center justify-between gap-2"><p class="text-xs font-bold text-stone-500">{{ uiText('ยอดค้างรับ') }}</p><CircleDollarSign class="h-4 w-4 text-amber-600" /></div>
          <p class="mt-2 text-2xl font-black text-amber-700 dark:text-amber-300 sm:text-3xl">{{ money(unpaidRevenue) }}</p>
          <p class="mt-1 text-xs font-semibold text-stone-500">{{ unpaidPlayers.length }} {{ uiText('คนยังไม่ชำระ') }}</p>
        </article>
      </div>

      <article class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900 sm:p-5" data-testid="pairing-pattern-report">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div>
            <p class="text-sm font-semibold text-stone-500">{{ uiText('รูปแบบต้นทางของผู้เล่น') }}</p>
            <h3 class="mt-1 text-xl font-black">{{ uiText('การจับคู่ที่เกิดขึ้น') }}</h3>
            <p class="mt-1 text-xs font-semibold text-stone-500">{{ uiText('นับเกมกำลังแข่งและเกมที่จบแล้ว · ไม่รวมรอคิวและเกมยกเลิก') }}</p>
          </div>
          <div class="flex items-center gap-2 rounded-md bg-paper-100 px-3 py-2 dark:bg-stone-800">
            <Shuffle class="h-5 w-5 text-court-500" />
            <span class="text-sm font-black">{{ uiText('รวม') }} {{ pairingPatternTotal }} {{ uiText('เกม') }}</span>
          </div>
        </div>
        <div class="mt-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-5">
          <div v-for="item in pairingPatternReport" :key="item.id" class="rounded-md border border-stone-200 p-3 dark:border-stone-700" :data-testid="`pairing-pattern-${item.id}`">
            <div class="flex items-start justify-between gap-2">
              <div class="min-w-0"><p class="text-base font-black sm:text-lg">{{ uiText(item.name) }}</p><p class="mt-0.5 text-xs font-semibold text-stone-500">{{ uiText(item.detail) }}</p></div>
              <span class="text-2xl font-black">{{ item.count }}</span>
            </div>
            <div class="mt-3 h-1.5 overflow-hidden rounded-full bg-stone-100 dark:bg-stone-800"><div class="h-full rounded-full" :class="item.tone" :style="{ width: `${item.percent}%` }" /></div>
            <p class="mt-1 text-right text-xs font-bold text-stone-500">{{ item.percent }}%</p>
          </div>
        </div>
      </article>

      <div class="grid gap-4 lg:grid-cols-[1.1fr_0.9fr]">
        <article class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900 sm:p-5">
          <div class="flex items-center justify-between gap-3">
            <div><p class="text-sm font-semibold text-stone-500">{{ uiText('การใช้งานรายสนาม') }}</p><h3 class="mt-1 text-xl font-black">{{ uiText('ประสิทธิภาพสนาม') }}</h3></div>
            <Activity class="h-6 w-6 text-court-500" />
          </div>
          <div v-if="courtReport.length" class="mt-4 grid gap-3">
            <div v-for="court in courtReport" :key="court.name" class="rounded-md border border-stone-200 p-3 dark:border-stone-700">
              <div class="flex items-start justify-between gap-3">
                <div><p class="font-black">{{ courtText(court.name) }}</p><p class="text-xs font-semibold text-stone-500">{{ uiText('จบ') }} {{ court.finished }} {{ uiText('· สด') }} {{ court.live }} {{ uiText('· รอ') }} {{ court.queue }} {{ uiText('· ยกเลิก') }} {{ court.cancelled }}</p></div>
                <span class="rounded-md bg-paper-100 px-2.5 py-1 text-sm font-black dark:bg-stone-800">{{ court.total }} {{ uiText('เกม') }}</span>
              </div>
              <div class="mt-3 h-2 overflow-hidden rounded-full bg-stone-100 dark:bg-stone-800"><div class="h-full rounded-full bg-court-500" :style="{ width: `${(court.total / maxCourtMatches) * 100}%` }" /></div>
            </div>
          </div>
          <p v-else class="mt-4 rounded-md bg-paper-100 p-4 text-center text-sm font-bold text-stone-500 dark:bg-stone-800">{{ uiText('ยังไม่มีข้อมูลสนาม') }}</p>
        </article>

        <article class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900 sm:p-5">
          <div class="flex items-center justify-between gap-3">
            <div><p class="text-sm font-semibold text-stone-500">{{ uiText('ผลและระดับมือ') }}</p><h3 class="mt-1 text-xl font-black">{{ uiText('รูปแบบการแข่งขัน') }}</h3></div>
            <BarChart3 class="h-6 w-6 text-court-500" />
          </div>
          <div class="mt-4 grid grid-cols-2 gap-2">
            <div class="rounded-md bg-paper-100 p-3 dark:bg-stone-800"><p class="text-xs font-bold text-stone-500">{{ uiText('ทีม A ชนะ') }}</p><p class="mt-1 text-2xl font-black">{{ resultSummary.A }}</p></div>
            <div class="rounded-md bg-paper-100 p-3 dark:bg-stone-800"><p class="text-xs font-bold text-stone-500">{{ uiText('ทีม B ชนะ') }}</p><p class="mt-1 text-2xl font-black">{{ resultSummary.B }}</p></div>
            <div class="rounded-md bg-paper-100 p-3 dark:bg-stone-800"><p class="text-xs font-bold text-stone-500">{{ uiText('เสมอ') }}</p><p class="mt-1 text-2xl font-black">{{ resultSummary.draw }}</p></div>
            <div class="rounded-md bg-paper-100 p-3 dark:bg-stone-800"><p class="text-xs font-bold text-stone-500">{{ uiText('ไม่ระบุผล') }}</p><p class="mt-1 text-2xl font-black">{{ resultSummary.noResult }}</p></div>
          </div>
          <div class="mt-4 border-t border-stone-200 pt-4 dark:border-stone-700">
            <p class="text-sm font-black">{{ uiText('จำนวนเกมตามระดับมือ') }}</p>
            <div v-if="levelReport.length" class="mt-3 grid gap-2">
              <div v-for="item in levelReport" :key="item.level" class="flex items-center justify-between gap-3 rounded-md border border-stone-200 px-3 py-2 dark:border-stone-700">
                <div><p class="font-bold">{{ levelLabel(item.level) }}</p><p class="text-xs text-stone-500">{{ uiText('จบ') }} {{ item.finished }} {{ uiText('· สด') }} {{ item.live }} {{ uiText('· รอ') }} {{ item.queue }}</p></div>
                <span class="text-lg font-black">{{ item.total }}</span>
              </div>
            </div>
            <p v-else class="mt-3 text-sm font-bold text-stone-500">{{ uiText('ยังไม่มีข้อมูลระดับมือ') }}</p>
          </div>
        </article>
      </div>
    </section>

    <div class="grid gap-4 lg:grid-cols-[1.15fr_0.85fr]">
      <div class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900 sm:p-5">
        <div class="flex items-start justify-between gap-3">
          <div>
            <p class="text-sm font-semibold text-stone-500 dark:text-stone-400">{{ uiText('การเงิน') }}</p>
            <h2 class="mt-1 text-xl font-black">{{ uiText('รับแล้ว') }} {{ paymentPercent }}%</h2>
          </div>
          <CreditCard class="h-6 w-6 text-court-500" />
        </div>
        <div class="mt-4 grid gap-3 sm:grid-cols-3">
          <div v-if="state.session.type === 'liveShare'" class="rounded-md border border-stone-200 p-3 dark:border-stone-700">
            <p class="text-xs text-stone-500 dark:text-stone-400">{{ uiText('ค่าคอร์ด/ค่าสนาม') }}</p>
            <p class="mt-1 text-xl font-black">{{ money(liveShareCourtCost) }}</p>
            <p class="mt-1 text-xs font-semibold text-stone-500 dark:text-stone-400">{{ liveShareCourtHours }} {{ uiText('ชม.สนาม · session') }} {{ money(liveShareSessionCost) }}</p>
          </div>
          <div class="rounded-md border border-stone-200 p-3 dark:border-stone-700">
            <p class="text-xs text-stone-500 dark:text-stone-400">{{ uiText('รายรับรวม') }}</p>
            <p class="mt-1 text-xl font-black">{{ money(totalRevenue) }}</p>
          </div>
          <div class="rounded-md border border-stone-200 p-3 dark:border-stone-700">
            <p class="text-xs text-stone-500 dark:text-stone-400">{{ uiText('รับแล้ว') }}</p>
            <p class="mt-1 text-xl font-black text-court-600 dark:text-court-500">{{ money(paidRevenue) }}</p>
          </div>
          <div class="rounded-md border border-stone-200 p-3 dark:border-stone-700">
            <p class="text-xs text-stone-500 dark:text-stone-400">{{ uiText('ค้างชำระ') }}</p>
            <p class="mt-1 text-xl font-black text-amber-700 dark:text-shuttle-400">{{ money(unpaidRevenue) }}</p>
          </div>
        </div>
        <div class="mt-4 h-3 overflow-hidden rounded-full bg-stone-100 dark:bg-stone-800">
          <div class="h-full rounded-full bg-court-500" :style="{ width: `${paymentPercent}%` }" />
        </div>
        <p class="mt-2 text-xs font-semibold text-stone-500 dark:text-stone-400">{{ unpaidPlayers.length }} {{ uiText('คนค้างจ่าย') }}</p>
      </div>

      <div class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900 sm:p-5">
        <div class="flex items-start justify-between gap-3">
          <div>
            <p class="text-sm font-semibold text-stone-500 dark:text-stone-400">{{ uiText('สถานะสนาม') }}</p>
            <h2 class="mt-1 text-xl font-black">{{ state.live.length }} {{ uiText('เกมกำลังเล่น') }}</h2>
          </div>
          <Activity class="h-6 w-6 text-court-500" />
        </div>
        <div class="mt-4 grid grid-cols-3 gap-2 text-center">
          <div class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
            <p class="text-2xl font-black">{{ state.queue.length }}</p>
            <p class="text-xs text-stone-500 dark:text-stone-400">{{ uiText('รอลง') }}</p>
          </div>
          <div class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
            <p class="text-2xl font-black">{{ state.live.length }}</p>
            <p class="text-xs text-stone-500 dark:text-stone-400">{{ uiText('กำลังเล่น') }}</p>
          </div>
          <div class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
            <p class="text-2xl font-black">{{ state.settings.courtNames.length }}</p>
            <p class="text-xs text-stone-500 dark:text-stone-400">{{ uiText('สนาม') }}</p>
          </div>
        </div>
        <div class="mt-3 rounded-md border border-rose-100 bg-rose-50 p-3 text-sm font-bold text-rose-700 dark:border-rose-900/60 dark:bg-rose-950/20 dark:text-rose-300">
          {{ uiText('ยกเลิก') }} {{ cancelledMatches.length }} {{ uiText('เกม · ไม่รวมในเกมทั้งหมด') }}
        </div>
      </div>
    </div>

    <div class="grid gap-4 lg:grid-cols-3">
      <div class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900 sm:p-5">
        <div class="flex items-center justify-between">
          <h2 class="font-black">{{ uiText('ผู้ชนะมากสุด') }}</h2>
          <Trophy class="h-5 w-5 text-court-500" />
        </div>
        <div class="mt-4 space-y-3">
          <div v-for="(player, index) in topWinners" :key="player.id" class="flex items-center justify-between gap-3">
            <div class="min-w-0">
              <p class="truncate font-bold">{{ index + 1 }}. {{ player.name }}</p>
              <p class="text-xs text-stone-500 dark:text-stone-400">{{ uiText('เสมอ') }} {{ player.draws || 0 }} {{ uiText('· แพ้') }} {{ player.losses || 0 }} {{ uiText('· เล่น') }} {{ player.games }} {{ uiText('เกม') }}</p>
            </div>
            <span class="rounded-md bg-paper-100 px-3 py-1 text-sm font-black dark:bg-stone-800">{{ playerScore(player) }} {{ uiText('แต้ม') }}</span>
          </div>
        </div>
      </div>

      <div class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900 sm:p-5">
        <h2 class="font-black">{{ uiText('ลงเล่นมากสุด') }}</h2>
        <div class="mt-4 space-y-3">
          <div v-for="player in topPlayers" :key="player.id" class="flex items-center justify-between gap-3">
            <p class="truncate font-bold">{{ player.name }}</p>
            <span class="rounded-md bg-paper-100 px-3 py-1 text-sm font-black dark:bg-stone-800">{{ player.games }} {{ uiText('เกม') }}</span>
          </div>
        </div>
      </div>

      <div class="rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900 sm:p-5">
        <h2 class="font-black">{{ uiText('ควรได้ลงรอบถัดไป') }}</h2>
        <div class="mt-4 space-y-3">
          <div v-for="player in quietPlayers" :key="player.id" class="flex items-center justify-between gap-3">
            <div class="min-w-0">
              <p class="truncate font-bold">{{ player.name }}</p>
              <p class="text-xs text-stone-500 dark:text-stone-400">{{ uiText('ระดับ') }} {{ levelLabel(player.level) }}</p>
            </div>
            <span class="rounded-md bg-paper-100 px-3 py-1 text-sm font-black dark:bg-stone-800">{{ player.games }} {{ uiText('เกม') }}</span>
          </div>
        </div>
      </div>
    </div>

    <section class="overflow-hidden rounded-lg border border-stone-200 bg-white shadow-soft dark:border-stone-700 dark:bg-stone-900" aria-labelledby="player-report-title">
      <div class="flex flex-wrap items-end justify-between gap-3 border-b border-stone-200 p-4 dark:border-stone-700 sm:p-5">
        <div><p class="text-sm font-semibold text-stone-500">{{ uiText('รายงานสมาชิก') }}</p><h2 id="player-report-title" class="mt-1 text-xl font-black">{{ uiText('ผลงานและสถานะชำระทั้งหมด') }}</h2></div>
        <div class="flex items-center gap-2">
          <label class="flex items-center gap-2 text-xs font-bold text-stone-500">
            {{ uiText('แสดง') }}
            <select v-model.number="playerReportPageSize" :aria-label="uiText('จำนวนสมาชิกต่อหน้า')" class="h-9 rounded-md border border-stone-200 bg-paper-50 px-2 font-black text-stone-900 dark:border-stone-700 dark:bg-stone-800 dark:text-stone-100" @change="changePlayerReportPage(1)">
              <option :value="10">10</option>
              <option :value="20">20</option>
              <option :value="50">50</option>
            </select>
          </label>
          <span class="rounded-md bg-paper-100 px-3 py-1 text-sm font-black dark:bg-stone-800">{{ playerReport.length }} {{ uiText('คน') }}</span>
        </div>
      </div>
      <div v-if="playerReport.length" class="overflow-x-auto">
        <table class="w-full min-w-[760px] text-left text-sm">
          <thead class="bg-paper-100 text-xs text-stone-500 dark:bg-stone-800 dark:text-stone-400">
            <tr><th class="px-4 py-3">{{ uiText('ผู้เล่น') }}</th><th class="px-3 py-3">{{ uiText('ระดับมือ') }}</th><th class="px-3 py-3 text-center">{{ uiText('เกม') }}</th><th class="px-3 py-3 text-center">{{ uiText('ชนะ') }}</th><th class="px-3 py-3 text-center">{{ uiText('เสมอ') }}</th><th class="px-3 py-3 text-center">{{ uiText('แพ้') }}</th><th class="px-3 py-3 text-right">{{ uiText('ค่าใช้จ่าย') }}</th><th class="px-4 py-3 text-right">{{ uiText('ชำระเงิน') }}</th></tr>
          </thead>
          <tbody class="divide-y divide-stone-100 dark:divide-stone-800">
            <tr v-for="player in paginatedPlayerReport" :key="player.id" data-testid="dashboard-player-report-row">
              <td class="px-4 py-3 font-black">{{ player.name }}</td>
              <td class="px-3 py-3 font-bold text-stone-500">{{ levelLabel(player.level) }}</td>
              <td class="px-3 py-3 text-center font-black">{{ player.games || 0 }}</td>
              <td class="px-3 py-3 text-center">{{ player.wins || 0 }}</td>
              <td class="px-3 py-3 text-center">{{ player.draws || 0 }}</td>
              <td class="px-3 py-3 text-center">{{ player.losses || 0 }}</td>
              <td class="px-3 py-3 text-right font-black">{{ money(playerCost(player)) }}</td>
              <td class="px-4 py-3 text-right"><span class="rounded-full px-2.5 py-1 text-xs font-black" :class="outstandingCost(player) <= 0 ? 'bg-court-100 text-court-800 dark:bg-court-900/50 dark:text-court-200' : 'bg-amber-100 text-amber-800 dark:bg-amber-900/40 dark:text-amber-200'">{{ outstandingCost(player) <= 0 ? (player.paid ? uiText('จ่ายแล้ว') : uiText('ยังไม่มียอดเพิ่ม')) : uiText('ค้างชำระ') }}</span></td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-else class="p-6 text-center text-sm font-bold text-stone-500">{{ uiText('ยังไม่มีข้อมูลสมาชิกสำหรับรายงาน') }}</p>
      <footer v-if="playerReport.length" class="flex flex-wrap items-center justify-between gap-3 border-t border-stone-200 px-4 py-3 text-sm dark:border-stone-700 sm:px-5" data-testid="dashboard-player-report-pagination">
        <span class="font-semibold text-stone-500">{{ uiText('แสดง') }} {{ playerReportFrom }}–{{ playerReportTo }} {{ uiText('จาก') }} {{ playerReport.length }} {{ uiText('คน') }}</span>
        <div class="flex items-center gap-2">
          <button type="button" class="h-9 rounded-md border border-stone-200 px-3 font-black disabled:opacity-40 dark:border-stone-700" :disabled="currentPlayerReportPage <= 1" @click="changePlayerReportPage(currentPlayerReportPage - 1)">{{ uiText('ก่อนหน้า') }}</button>
          <span class="min-w-20 text-center font-black">{{ uiText('หน้า') }} {{ currentPlayerReportPage }} / {{ playerReportTotalPages }}</span>
          <button type="button" class="h-9 rounded-md border border-stone-200 px-3 font-black disabled:opacity-40 dark:border-stone-700" :disabled="currentPlayerReportPage >= playerReportTotalPages" @click="changePlayerReportPage(currentPlayerReportPage + 1)">{{ uiText('ถัดไป') }}</button>
        </div>
      </footer>
    </section>
  </section>
</template>
