<script setup>
import { courtText, uiText, t } from '../i18n'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { ChevronRight, CreditCard, Download, Plus, Search, Trophy, X } from '@lucide/vue'
import { exportHistoryExcel, exportPaymentHistoryExcel } from '../excelExport'
import { emptyMatchScores, matchScoreSummary, validateMatchScores } from '../matchScores.js'

const expanded = ref(new Set())
const props = defineProps([
  'state',
  'playerName',
  'matchLevelLabel',
  'shuttleBrandName',
  'matchShuttleSummary',
  'matchShuttleSequenceText',
  'updateHistoryWinner',
  'loadMatchHistory',
  'isSessionReadOnly',
  'apiRequest',
  'compactMatch'
])

const historyView = computed(() => props.state.historyView || {
  items: props.state.history || [],
  page: 1,
  pageSize: Math.max(1, props.state.history?.length || 20),
  total: props.state.history?.length || 0,
  totalPages: props.state.history?.length ? 1 : 0,
  search: ''
})
const sortedHistory = computed(() => [...(historyView.value.items || [])].sort((a, b) => a.id - b.id))
const activeTab = ref('matches')
const paymentEvents = ref([])
const historyNameFilter = ref('')
const normalizedNameFilter = computed(() => historyNameFilter.value.trim().toLocaleLowerCase('th-TH'))
const filteredHistory = computed(() => {
  if (props.loadMatchHistory) return sortedHistory.value
  if (!normalizedNameFilter.value) return sortedHistory.value
  return sortedHistory.value.filter((match) => (
    [match.a1, match.a2, match.b1, match.b2]
      .filter((id) => Number(id) > 0)
      .some((id) => props.playerName(id).toLocaleLowerCase('th-TH').includes(normalizedNameFilter.value))
  ))
})
let searchTimer
watch(historyNameFilter, (value) => {
  if (props.compactMatch && activeTab.value === 'payments') {
    window.clearTimeout(searchTimer)
    searchTimer = window.setTimeout(() => { void loadPaymentEvents(true, 1) }, 350)
    return
  }
  if (!props.loadMatchHistory || activeTab.value !== 'matches') return
  window.clearTimeout(searchTimer)
  searchTimer = window.setTimeout(() => {
    void props.loadMatchHistory(1, value)
  }, 350)
})
const filteredPaymentEvents = computed(() => {
  if (props.compactMatch) return paymentEvents.value
  if (!normalizedNameFilter.value) return paymentEvents.value
  return paymentEvents.value.filter((event) => String(event.playerName || '').toLocaleLowerCase('th-TH').includes(normalizedNameFilter.value))
})
const paymentLoading = ref(false)
const paymentLoaded = ref(false)
const paymentPagination = ref({ page: 1, totalPages: 0, total: 0 })
const paymentError = ref('')
const selectedPayment = ref(null)
const paymentDetailLoading = ref(false)
const paymentDetailError = ref('')
const exportLoading = ref(false)
const exportError = ref('')
const editingMatch = ref(null)
const editScores = ref(emptyMatchScores())
const editWinner = ref('')
const editError = ref('')
const editSaving = ref(false)
const brandName = (brandId) => props.shuttleBrandName?.(brandId) || props.state.settings?.shuttleBrands?.find((brand) => brand.id === brandId)?.name || 'ลูกแบดทั่วไป'
const shuttleSummary = (match) => props.matchShuttleSummary?.(match) || ''
const shuttleSequenceText = (match) => props.matchShuttleSequenceText?.(match) || match?.shuttleSequence || '-'
const teamText = (match, side) => (side === 'A' ? [match.a1, match.a2] : [match.b1, match.b2]).filter((id) => Number(id) > 0).map((id) => props.playerName(id)).join(' + ')
const formatAmount = (value) => {
  const amount = Number(value || 0)
  const hasSatang = Math.round(amount * 100) % 100 !== 0
  return amount.toLocaleString('th-TH', { minimumFractionDigits: hasSatang ? 2 : 0, maximumFractionDigits: 2 })
}

function winnerText(match) {
  if (!match.winner) return '-'
  if (match.winner === 'draw') return uiText('เสมอ')
  return teamText(match, match.winner)
}

function resultScoreText(match) {
  if (isCancelled(match)) return 'ยกเลิก'
  if (match.winner === 'A') return 'ทีม A +1 · ทีม B +0'
  if (match.winner === 'B') return 'ทีม A +0 · ทีม B +1'
  if (match.winner === 'draw') return 'ทีม A +0.5 · ทีม B +0.5'
  return '-'
}

function isCancelled(match) {
  return match.status === 'cancelled'
}

function openResultEditor(match) {
  editingMatch.value = match
  editScores.value = Array.isArray(match.scores) && match.scores.length
    ? match.scores.map((score) => ({ a: String(score.a), b: String(score.b) }))
    : emptyMatchScores()
  editWinner.value = match.winner || ''
  editError.value = ''
}

function closeResultEditor() {
  editingMatch.value = null
  editScores.value = emptyMatchScores()
  editWinner.value = ''
  editError.value = ''
}

function addEditSet() {
  if (editScores.value.length < 3) editScores.value.push({ a: '', b: '' })
  editError.value = ''
}

function removeEditSet() {
  if (editScores.value.length === 3) editScores.value.pop()
  editError.value = ''
}

async function saveEditedResult() {
  if (!editingMatch.value || editSaving.value) return
  const result = validateMatchScores(editScores.value)
  editError.value = result.error
  if (result.error) return
  editSaving.value = true
  try {
    await props.updateHistoryWinner(editingMatch.value, result.scores.length ? result.winner : editWinner.value, result.scores)
    closeResultEditor()
  } catch (error) {
    editError.value = error?.message || 'บันทึกคะแนนไม่สำเร็จ'
  } finally {
    editSaving.value = false
  }
}

let paymentRequest = 0
function paymentHistoryURL(page, pageSize) {
  const params = new URLSearchParams({ page: String(page), pageSize: String(pageSize) })
  if (props.compactMatch && historyNameFilter.value.trim()) params.set('search', historyNameFilter.value.trim())
  return `/api/sessions/${props.state.session.id}/payment-events?${params}`
}

async function loadPaymentEvents(force = false, page = paymentPagination.value.page, silent = false) {
  if ((!force && paymentLoaded.value) || (paymentLoading.value && silent)) return
  const request = ++paymentRequest
  paymentLoading.value = true
  paymentError.value = ''
  try {
    const payload = await props.apiRequest(paymentHistoryURL(props.compactMatch ? page : 1, props.compactMatch ? 20 : 100))
    if (request !== paymentRequest) return
    paymentEvents.value = payload?.items || []
    paymentPagination.value = payload?.pagination || { page: 1, totalPages: 1, total: paymentEvents.value.length }
    paymentLoaded.value = true
  } catch (error) {
    if (request === paymentRequest) paymentError.value = error?.message || 'โหลดประวัติการชำระเงินไม่สำเร็จ'
  } finally {
    if (request === paymentRequest) paymentLoading.value = false
  }
}

async function openPaymentDetail(event) {
  selectedPayment.value = event
  paymentDetailError.value = ''
  paymentDetailLoading.value = false
  if (!props.compactMatch || !event.paymentId) return
  paymentDetailLoading.value = true
  try {
    const payload = await props.apiRequest(`/api/sessions/${props.state.session.id}/payment-events/${encodeURIComponent(event.paymentId)}`)
    if (selectedPayment.value === event) selectedPayment.value = { ...event, lines: payload.lines || [] }
  } catch (error) { if (selectedPayment.value === event) paymentDetailError.value = error.message || 'โหลดรายละเอียดไม่สำเร็จ' }
  finally { if (selectedPayment.value?.id === event.id) paymentDetailLoading.value = false }
}

function handleBillingSync(event) {
  const items = event?.detail?.paymentHistory
  if (!Array.isArray(items)) {
    const signature = JSON.stringify((event?.detail?.players || []).map(player => [player.playerId, player.paid, player.totalSatang]))
    if (signature !== lastBillingSignature && activeTab.value === 'payments' && props.apiRequest) void loadPaymentEvents(true, paymentPagination.value.page, true)
    lastBillingSignature = signature
    return
  }
  paymentEvents.value = items
  paymentLoaded.value = true
  paymentError.value = ''
}
let lastBillingSignature = ''

onMounted(() => window.addEventListener('livematch:billing-sync', handleBillingSync))
onUnmounted(() => {
  window.removeEventListener('livematch:billing-sync', handleBillingSync)
  window.clearTimeout(searchTimer)
})

function selectTab(tab) {
  activeTab.value = tab
  if (tab === 'payments') void loadPaymentEvents(props.compactMatch, 1)
}

async function exportExcel() {
  if (exportLoading.value) return
  exportLoading.value = true
  exportError.value = ''
  try {
    if (activeTab.value === 'payments') {
      if (props.compactMatch) {
        const all = []
        let page = 1, pages = 1
        do {
          const payload = await props.apiRequest(paymentHistoryURL(page, 100))
          all.push(...(payload.items || []))
          pages = Number(payload.pagination?.totalPages || 1)
          page++
        } while (page <= pages)
        await exportPaymentHistoryExcel(props, all)
      } else {
        await loadPaymentEvents(true)
        if (paymentError.value) throw new Error(paymentError.value)
        await exportPaymentHistoryExcel(props, filteredPaymentEvents.value)
      }
    } else {
      if (props.compactMatch) {
        const all = []
        let page = 1, pages = 1
        do {
          const params = new URLSearchParams({ page: String(page), pageSize: '100', search: historyNameFilter.value })
          const payload = await props.apiRequest(`/api/sessions/${props.state.session.id}/history?${params}`)
          all.push(...(payload.history || []))
          pages = Number(payload.pagination?.totalPages || 1)
          page++
        } while (page <= pages)
        await exportHistoryExcel({ ...props, state: { ...props.state, history: all } })
      } else await exportHistoryExcel({ ...props, state: { ...props.state, history: filteredHistory.value } })
    }
  } catch (error) {
    exportError.value = error?.message || 'สร้างไฟล์ Excel ไม่สำเร็จ'
  } finally {
    exportLoading.value = false
  }
}
</script>

<template>
  <section class="match-page match-page-history grid gap-3">
    <header class="match-page-heading">
      <div>
        <p class="match-section-kicker">{{ state.session?.name || 'Session' }}</p><h1>{{ uiText('ประวัติ') }}</h1>
        <p class="text-xs font-semibold text-stone-500 dark:text-stone-400">{{ activeTab === 'matches' ? historyView.total : compactMatch ? paymentPagination.total : filteredPaymentEvents.length }} {{ uiText('รายการ') }}</p>
      </div>
      <button
        class="inline-flex h-10 items-center justify-center gap-2 rounded-md border border-court-200 bg-court-500/10 px-4 text-sm font-bold text-court-700 disabled:cursor-wait disabled:opacity-60 dark:border-court-900/60 dark:text-court-300"
        :disabled="exportLoading"
        data-testid="export-history"
        @click="exportExcel"
      >
        <Download class="h-4 w-4" />
        {{ exportLoading ? uiText('กำลังสร้าง Excel...') : 'Export Excel' }}
      </button>
      <p v-if="exportError" class="w-full text-right text-xs font-bold text-rose-700 dark:text-rose-300">{{ uiText(exportError) }}</p>
    </header>

    <nav class="match-history-tabs grid grid-cols-2 gap-1" :aria-label="uiText('ประเภทประวัติ')">
      <button
        type="button"
        class="inline-flex h-11 items-center justify-center gap-2 rounded-md px-3 text-sm font-black transition"
        :class="activeTab === 'matches' ? 'bg-court-500 text-white' : 'text-stone-500 hover:bg-paper-100 dark:text-stone-300 dark:hover:bg-stone-800'"
         :aria-pressed="activeTab === 'matches'" @click="selectTab('matches')"
      >
        <Trophy class="h-4 w-4" />
        {{ uiText('ประวัติการแข่งขัน') }}
      </button>
      <button
        type="button"
        class="inline-flex h-11 items-center justify-center gap-2 rounded-md px-3 text-sm font-black transition"
        :class="activeTab === 'payments' ? 'bg-court-500 text-white' : 'text-stone-500 hover:bg-paper-100 dark:text-stone-300 dark:hover:bg-stone-800'"
         :aria-pressed="activeTab === 'payments'" @click="selectTab('payments')"
      >
        <CreditCard class="h-4 w-4" />
        {{ uiText('ประวัติการชำระเงิน') }}
      </button>
    </nav>

    <label class="relative block">
      <Search class="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-stone-400" />
      <input
        v-model="historyNameFilter"
        type="search"
        :aria-label="uiText('กรองประวัติด้วยชื่อ')"
        :placeholder="uiText('ค้นหาชื่อผู้เล่น...')"
        class="h-11 w-full rounded-lg border border-stone-200 bg-white pl-10 pr-3 text-sm font-bold outline-none transition focus:border-court-500 focus:ring-2 focus:ring-court-500/15 dark:border-stone-700 dark:bg-stone-900"
      />
    </label>

    <div v-if="activeTab === 'payments'" class="payment-log overflow-hidden rounded-lg border border-stone-200 bg-white dark:border-stone-700 dark:bg-stone-900">
      <p v-if="paymentLoading && !paymentEvents.length" class="p-5 text-center text-sm font-bold text-stone-500">{{ uiText('กำลังโหลดประวัติการชำระเงิน...') }}</p>
      <p v-else-if="paymentError" class="p-5 text-center text-sm font-bold text-rose-700 dark:text-rose-300">{{ uiText(paymentError) }}</p>
      <p v-else-if="!filteredPaymentEvents.length" class="p-5 text-center text-sm font-bold text-stone-500">{{ paymentEvents.length ? uiText('ไม่พบชื่อที่ค้นหา') : uiText('ยังไม่มีประวัติการชำระเงิน') }}</p>
      <div v-else class="divide-y divide-stone-100 dark:divide-stone-800">
		<article v-for="event in filteredPaymentEvents" :key="event.id" data-testid="payment-history-item" tabindex="0" role="button" @keydown.enter.self="openPaymentDetail(event)" @keydown.space.self.prevent="openPaymentDetail(event)" class="grid cursor-pointer grid-cols-[minmax(0,1fr)_auto] gap-2 p-3 hover:bg-paper-50 sm:grid-cols-[1fr_auto_auto] sm:items-center sm:gap-5 dark:hover:bg-stone-800/50" @click="openPaymentDetail(event)">
          <div class="min-w-0">
            <p class="truncate font-black">{{ event.playerName }}</p>
            <p class="mt-1 text-xs font-semibold text-stone-500 dark:text-stone-400">{{ event.createdAt }}</p>
			<p class="mt-1 text-xs font-black text-stone-600 dark:text-stone-300">{{ event.paid ? (event.paymentMethod === 'promptpay' ? uiText('สแกน') : uiText('เงินสด')) : '—' }} <span v-if="event.originSystem" class="ml-1 rounded px-1.5 py-0.5" :class="event.originSystem === 'pos' ? 'bg-amber-100 text-amber-800 dark:bg-amber-950/40 dark:text-amber-200' : 'bg-sky-100 text-sky-800 dark:bg-sky-950/40 dark:text-sky-200'">{{ uiText('รับที่') }} {{ event.originSystem === 'pos' ? 'POS' : 'Match' }}</span></p>
          </div>
          <span class="w-fit rounded-md px-2 py-1 text-xs font-black" :class="event.paid ? 'bg-court-500/10 text-court-700 dark:text-court-300' : 'bg-rose-100 text-rose-700 dark:bg-rose-950/40 dark:text-rose-300'">
            {{ event.paid ? uiText('ชำระเงิน') : uiText('ยกเลิกการชำระเงิน') }}
          </span>
		  <div class="text-right"><p class="font-black tabular-nums text-court-700 dark:text-court-300">฿{{ formatAmount(event.amount) }}</p><p v-if="event.matchTotalSatang !== undefined" class="mt-1 text-[10px] font-bold text-stone-400">{{ uiText('Match ฿') }}{{ formatAmount(Number(event.matchTotalSatang || 0) / 100) }} {{ uiText('· POS ฿') }}{{ formatAmount(Number(event.posTotalSatang || 0) / 100) }}</p></div>
		</article>
	</div>

	<div v-if="selectedPayment" class="match-dialog-backdrop fixed inset-0 z-[70] grid place-items-end bg-stone-950/50 p-3 sm:place-items-center" role="dialog" aria-modal="true" @click.self="selectedPayment = null">
	  <div class="w-full max-w-lg overflow-hidden rounded-lg border border-stone-200 bg-white shadow-soft dark:border-stone-700 dark:bg-stone-900">
		<div class="flex items-start justify-between border-b border-stone-100 p-4 dark:border-stone-800"><div><p class="text-xs font-black text-court-600">{{ selectedPayment.paymentId || selectedPayment.id }}</p><h2 class="mt-1 text-lg font-black">{{ uiText('รายละเอียดการชำระเงิน ·') }} {{ selectedPayment.playerName }}</h2></div><button class="grid h-9 w-9 place-items-center rounded-md hover:bg-stone-100 dark:hover:bg-stone-800" @click="selectedPayment = null"><X class="h-4 w-4" /></button></div>
		<div class="max-h-[65vh] space-y-3 overflow-y-auto p-4">
		  <p v-if="paymentDetailLoading" class="text-sm text-stone-500">{{ uiText('กำลังโหลดรายละเอียด...') }}</p>
		  <p v-if="paymentDetailError" class="text-sm text-red-600">{{ uiText(paymentDetailError) }}</p>
		  <div class="grid grid-cols-3 gap-2 text-center text-sm"><div class="rounded-lg bg-paper-100 p-3 dark:bg-stone-800"><p class="text-xs font-bold text-stone-500">Match</p><b>฿{{ formatAmount(Number(selectedPayment.matchTotalSatang || 0) / 100) }}</b></div><div class="rounded-lg bg-paper-100 p-3 dark:bg-stone-800"><p class="text-xs font-bold text-stone-500">POS</p><b>฿{{ formatAmount(Number(selectedPayment.posTotalSatang || 0) / 100) }}</b></div><div class="rounded-lg bg-court-500/10 p-3"><p class="text-xs font-bold text-stone-500">{{ uiText('รวม') }}</p><b class="text-court-700">฿{{ formatAmount(selectedPayment.amount) }}</b></div></div>
		  <section v-for="line in (selectedPayment.lines || [])" :key="`${line.sourceType}-${line.sourceId}`" class="rounded-lg border border-stone-200 p-3 dark:border-stone-700"><div class="flex items-center justify-between gap-3"><div><span class="rounded px-1.5 py-0.5 text-[10px] font-black" :class="line.sourceType === 'pos' ? 'bg-amber-100 text-amber-800' : 'bg-sky-100 text-sky-800'">{{ line.sourceType.toUpperCase() }}</span><p class="mt-1 font-black">{{ line.label }}</p></div><b>฿{{ formatAmount(Number(line.amountSatang || 0) / 100) }}</b></div><div v-if="Array.isArray(line.snapshot?.items)" class="mt-2 grid gap-1 border-t border-stone-100 pt-2 text-xs dark:border-stone-800"><div v-for="(item, index) in line.snapshot.items" :key="index" class="flex justify-between gap-3"><span>{{ item.quantity || 1 }} × {{ item.name || item.productName || item.label || uiText('รายการ') }}</span><b>฿{{ formatAmount(Number(item.amountSatang ?? item.lineTotalSatang ?? 0) / 100) }}</b></div></div></section>
		</div>
	  </div>
	</div>
    </div>
    <nav v-if="activeTab === 'payments' && compactMatch && paymentPagination.totalPages > 1" class="flex items-center justify-between gap-3 rounded-lg border border-stone-200 bg-white p-3 dark:border-stone-700 dark:bg-stone-900" :aria-label="uiText('เปลี่ยนหน้าประวัติการชำระเงิน')">
      <button class="rounded-md border px-4 py-2 font-bold disabled:opacity-40" :disabled="paymentLoading || paymentPagination.page <= 1" @click="loadPaymentEvents(true, paymentPagination.page - 1)">{{ uiText('ก่อนหน้า') }}</button>
      <span class="text-sm font-black">{{ uiText('หน้า') }} {{ paymentPagination.page }} / {{ paymentPagination.totalPages }}</span>
      <button class="rounded-md border px-4 py-2 font-bold disabled:opacity-40" :disabled="paymentLoading || paymentPagination.page >= paymentPagination.totalPages" @click="loadPaymentEvents(true, paymentPagination.page + 1)">{{ uiText('ถัดไป') }}</button>
    </nav>
    <p v-if="activeTab === 'matches' && !filteredHistory.length" class="rounded-lg border border-stone-200 bg-white p-5 text-center text-sm font-bold text-stone-500 dark:border-stone-700 dark:bg-stone-900">{{ sortedHistory.length ? uiText('ไม่พบชื่อที่ค้นหา') : uiText('ยังไม่มีประวัติการแข่งขัน') }}</p>
    <article
      v-for="match in filteredHistory"
      v-show="activeTab === 'matches'"
      :key="match.id"
      data-testid="match-history-item"
      class="overflow-hidden rounded-lg border border-stone-200 bg-white shadow-soft dark:border-stone-700 dark:bg-stone-900"
    >
      <button class="score-line" type="button" :aria-expanded="expanded.has(match.id)"
        @click="expanded.has(match.id) ? expanded.delete(match.id) : expanded.add(match.id)">
        <ChevronRight class="size-4" />
        <span class="text-left"><span class="sr-only">{{ uiText('เกมที่') }}</span>#{{ match.id }} <small>{{ uiText('สนาม') }} {{ courtText(match.court) }}</small></span>
        <span class="side text-right" :title="teamText(match,'A')">{{ teamText(match, 'A') }}</span>
        <strong :class="isCancelled(match) ? 'text-rose-600 dark:text-rose-300' : 'text-court-700 dark:text-court-300'">
          {{ isCancelled(match) ? t('ยกเลิก','Void') : match.scores?.length ? uiText(matchScoreSummary(match.scores)) : match.winner === 'A' ? uiText('ทีม A ชนะ') : match.winner === 'B' ? uiText('ทีม B ชนะ') : match.winner === 'draw' ? uiText('เสมอ') : uiText('ไม่ระบุผล') }}
        </strong>
        <span class="side text-left" :title="teamText(match,'B')">{{ teamText(match, 'B') }}</span>
        <span>{{ match.shuttles }} <small>{{ uiText('ลูก') }}</small></span>
      </button>
      <div v-show="expanded.has(match.id)" class="score-detail grid gap-3 border-t border-stone-200 p-3 dark:border-stone-700">
        <div class="flex flex-wrap gap-3 text-sm font-bold [overflow-wrap:anywhere]">
          <span>{{ uiText('ทีม A') }} · {{ teamText(match,'A') }}</span>
          <span>{{ uiText('ทีม B') }} · {{ teamText(match,'B') }}</span>
          <span>{{ isCancelled(match) ? uiText('สถานะ ยกเลิก') : uiText('สถานะ บันทึกผล') }}</span>
          <span
            v-if="isCancelled(match) && match.shuttleReturned"
            class="ml-2 mt-2 inline-flex rounded-md bg-shuttle-400/20 px-2 py-1 text-xs font-black text-amber-800 dark:text-shuttle-400"
          >
            {{ uiText('คืนลูกแล้ว') }}
            <span v-if="match.returnedShuttleNumber"> · {{ brandName(match.returnedShuttleBrandId) }} #{{ match.returnedShuttleNumber }}</span>
          </span>
        </div>
        <div v-if="match.scores?.length" class="rounded-md border border-court-200 bg-court-500/5 p-3 dark:border-court-900/60">
          <div class="flex items-center justify-between gap-3">
            <p class="text-sm font-black">{{ uiText('คะแนนรายเซต') }}</p>
            <span class="rounded-md bg-white px-2.5 py-1 text-xs font-black text-court-700 dark:bg-stone-900 dark:text-court-300">{{ uiText(matchScoreSummary(match.scores)) }}</span>
          </div>
          <div class="mt-3 grid gap-2" :class="match.scores.length === 3 ? 'grid-cols-3' : 'grid-cols-2'">
            <div v-for="(score, index) in match.scores" :key="index" class="rounded-md bg-white p-2 text-center dark:bg-stone-900">
              <p class="text-[11px] font-bold text-stone-500">{{ uiText('เซต') }} {{ index + 1 }}</p>
              <p class="mt-1 text-xl font-black tabular-nums">{{ score.a }}–{{ score.b }}</p>
            </div>
          </div>
        </div>

        <div class="grid grid-cols-2 gap-2 text-sm sm:grid-cols-4">
          <div class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
            <p class="text-xs text-stone-500 dark:text-stone-400">{{ uiText('เริ่ม') }}</p>
            <p class="font-black">{{ match.startedAt || '-' }}</p>
          </div>
          <div class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
            <p class="text-xs text-stone-500 dark:text-stone-400">{{ uiText('จบ') }}</p>
            <p class="font-black">{{ match.endedAt || '-' }}</p>
          </div>
          <div class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
            <p class="text-xs text-stone-500 dark:text-stone-400">{{ uiText('ลูกแบด') }}</p>
            <p class="font-black">{{ match.shuttles }}</p>
            <p v-if="shuttleSummary(match)" class="text-[11px] font-bold text-stone-500 dark:text-stone-400">{{ shuttleSummary(match) }}</p>
          </div>
          <div class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
            <p class="text-xs text-stone-500 dark:text-stone-400">{{ t('ลำดับ', 'Sequence') }}</p>
            <p class="font-black">{{ shuttleSequenceText(match) }}</p>
          </div>
        </div>

        <div class="rounded-md bg-paper-100 p-3 text-sm dark:bg-stone-800">
          <div class="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
            <div>
              <p class="text-xs text-stone-500 dark:text-stone-400">{{ uiText('ผลการแข่งขัน / แก้ย้อนหลัง') }}</p>
              <p class="mt-1 font-bold">{{ isCancelled(match) ? uiText('ยกเลิกคิว') : winnerText(match) }}</p>
            </div>
            <select
              :value="match.winner || ''"
              class="h-10 rounded-md border border-stone-200 bg-white px-3 text-sm font-bold disabled:opacity-60 dark:border-stone-700 dark:bg-stone-900"
              :disabled="isSessionReadOnly || isCancelled(match) || match.scores?.length"
              :aria-label="uiText('เปลี่ยนผลการแข่งขัน')"
              @change="updateHistoryWinner(match, $event.target.value)"
            >
              <option value="">{{ uiText('ไม่ระบุผล') }}</option>
              <option value="A">{{ uiText('ทีม A ชนะ') }}</option>
              <option value="B">{{ uiText('ทีม B ชนะ') }}</option>
              <option value="draw">{{ uiText('เสมอ') }}</option>
            </select>
            <button
              type="button"
              class="h-10 rounded-md border border-court-200 bg-court-500/10 px-3 text-sm font-black text-court-700 disabled:opacity-50 dark:border-court-900 dark:text-court-300"
              :disabled="isSessionReadOnly || isCancelled(match)"
              @click="openResultEditor(match)"
            >
              {{ match.scores?.length ? uiText('แก้คะแนน') : uiText('เพิ่มคะแนน') }}
            </button>
          </div>
          <p class="mt-1 text-xs font-black text-court-700 dark:text-court-300">{{ uiText('สกอร์') }} {{ uiText(resultScoreText(match)) }}</p>
          <p v-if="match.note" class="mt-2 text-stone-600 dark:text-stone-300">{{ match.note }}</p>
        </div>
      </div>
    </article>

    <nav
      v-if="activeTab === 'matches' && historyView.totalPages > 1"
      class="flex items-center justify-between gap-3 rounded-lg border border-stone-200 bg-white p-3 dark:border-stone-700 dark:bg-stone-900"
      :aria-label="uiText('เปลี่ยนหน้าประวัติการแข่งขัน')"
      data-testid="match-history-pagination"
    >
      <button type="button" class="h-10 rounded-md border border-stone-200 px-4 text-sm font-black disabled:opacity-40 dark:border-stone-700" :disabled="historyView.page <= 1" @click="loadMatchHistory(historyView.page - 1, historyNameFilter)">{{ uiText('ก่อนหน้า') }}</button>
      <span class="text-sm font-black">{{ uiText('หน้า') }} {{ historyView.page }} / {{ historyView.totalPages }}</span>
      <button type="button" class="h-10 rounded-md border border-stone-200 px-4 text-sm font-black disabled:opacity-40 dark:border-stone-700" :disabled="historyView.page >= historyView.totalPages" @click="loadMatchHistory(historyView.page + 1, historyNameFilter)">{{ uiText('ถัดไป') }}</button>
    </nav>

    <div v-if="editingMatch" class="match-dialog-backdrop fixed inset-0 z-50 grid place-items-end bg-black/50 p-3 sm:place-items-center" role="dialog" aria-modal="true" aria-labelledby="edit-match-score-title">
      <section class="max-h-[92dvh] w-full max-w-md overflow-y-auto rounded-lg bg-white p-4 shadow-2xl dark:bg-stone-900">
        <div class="flex items-start justify-between gap-3">
          <div><p class="text-xs font-bold text-court-600">{{ uiText('เกมที่') }} {{ editingMatch.id }}</p><h2 id="edit-match-score-title" class="mt-1 text-xl font-black">{{ uiText('แก้คะแนนการแข่งขัน') }}</h2></div>
          <button class="grid h-10 w-10 place-items-center rounded-md border border-stone-200 dark:border-stone-700" :aria-label="uiText('ปิดแก้คะแนน')" @click="closeResultEditor"><X class="h-4 w-4" /></button>
        </div>

        <div class="mt-4 grid grid-cols-[3rem_1fr_1fr] items-start gap-2 text-center text-xs font-black text-stone-500">
          <span class="pt-1">{{ uiText('เซต') }}</span>
          <div class="min-w-0"><span>{{ uiText('ทีม A') }}</span><small class="mt-0.5 block break-words text-[10px] font-semibold leading-tight text-stone-400">{{ teamText(editingMatch, 'A') }}</small></div>
          <div class="min-w-0"><span>{{ uiText('ทีม B') }}</span><small class="mt-0.5 block break-words text-[10px] font-semibold leading-tight text-stone-400">{{ teamText(editingMatch, 'B') }}</small></div>
        </div>
        <div v-for="(score, index) in editScores" :key="index" class="mt-2 grid grid-cols-[3rem_1fr_1fr] items-center gap-2">
          <span class="text-center font-black">{{ index + 1 }}</span>
          <input v-model="score.a" type="number" min="0" max="99" step="1" inputmode="numeric" :aria-label="`${t('แก้คะแนนทีม A เซต ', 'Edit team A score, set ')}${index + 1}`" class="h-12 min-w-0 rounded-md border border-stone-200 bg-paper-50 text-center text-xl font-black dark:border-stone-700 dark:bg-stone-800" @input="editError = ''" />
          <input v-model="score.b" type="number" min="0" max="99" step="1" inputmode="numeric" :aria-label="`${t('แก้คะแนนทีม B เซต ', 'Edit team B score, set ')}${index + 1}`" class="h-12 min-w-0 rounded-md border border-stone-200 bg-paper-50 text-center text-xl font-black dark:border-stone-700 dark:bg-stone-800" @input="editError = ''" />
        </div>
        <div class="mt-3 flex justify-end">
          <button v-if="editScores.length < 3" class="inline-flex h-9 items-center gap-1 rounded-md border border-court-200 px-3 text-xs font-black text-court-700" @click="addEditSet"><Plus class="h-3.5 w-3.5" />{{ uiText('เพิ่มเซตที่ 3') }}</button>
          <button v-else class="h-9 rounded-md border border-rose-200 px-3 text-xs font-black text-rose-700" @click="removeEditSet">{{ uiText('ลบเซตที่ 3') }}</button>
        </div>

        <div v-if="!editScores.some((score) => score.a !== '' || score.b !== '')" class="mt-4 grid gap-2">
          <p class="text-xs font-bold text-stone-500">{{ uiText('ไม่กรอกคะแนน — เลือกผลเอง') }}</p>
          <select v-model="editWinner" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 font-bold dark:border-stone-700 dark:bg-stone-800">
            <option value="">{{ uiText('ไม่ระบุผล') }}</option><option value="A">{{ uiText('ทีม A ชนะ') }}</option><option value="B">{{ uiText('ทีม B ชนะ') }}</option><option value="draw">{{ uiText('เสมอ') }}</option>
          </select>
        </div>
        <p v-if="editError" class="mt-3 rounded-md bg-rose-50 px-3 py-2 text-sm font-bold text-rose-700 dark:bg-rose-950/30 dark:text-rose-300">{{ uiText(editError) }}</p>
        <div class="mt-5 grid grid-cols-2 gap-2">
          <button class="h-11 rounded-md border border-stone-200 font-black dark:border-stone-700" @click="closeResultEditor">{{ uiText('ยกเลิก') }}</button>
          <button class="h-11 rounded-md bg-court-500 font-black text-white disabled:opacity-50" :disabled="editSaving" @click="saveEditedResult">{{ editSaving ? uiText('กำลังบันทึก...') : uiText('บันทึกคะแนน') }}</button>
        </div>
      </section>
    </div>
  </section>
</template>

<style scoped>
.payment-log article { font-size:14px; font-variant-numeric:tabular-nums }
.payment-log article > :last-child { text-align:right }
@media(max-width:639px) {
 .payment-log article > :first-child { grid-row:span 2 }
 .payment-log article > :nth-child(2) { justify-self:end }
}

html:not(.dark) .match-page-history > :is(article,div.border) { border-color:#b9c9c0 !important }
.score-line { display:grid; width:100%; align-items:center; grid-template-columns:18px 7rem minmax(0,1fr) 8rem minmax(0,1fr) 5rem; gap:10px; padding:13px 16px; font-size:14px; font-weight:650; font-variant-numeric:tabular-nums }
.score-line small { opacity:.76; font-weight:500 }
.score-line strong { font-size:15px; line-height:1.4 }
.score-line:hover,.score-line[aria-expanded=true] { background:var(--lm-bg-soft) }
.score-line[aria-expanded=true] svg { transform:rotate(90deg) }
.side { white-space:nowrap; overflow:hidden; text-overflow:ellipsis }
.match-page-history { container-type:inline-size }
@container (max-width:740px) {
 .score-line { grid-template-columns:15px 3.6rem minmax(0,1fr) 4.5rem 2rem; gap:3px 5px; padding:9px 7px; font-size:13px }
 .score-line > * { grid-row:1/3 }
 .score-line small { display:block }
 .score-line .side { grid-column:3; grid-row:1; text-align:left }
 .score-line .side + strong + .side { grid-row:2 }
 .score-line strong { font-size:12px; overflow-wrap:anywhere }
}
</style>
