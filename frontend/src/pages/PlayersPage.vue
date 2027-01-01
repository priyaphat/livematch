<script setup>
import { courtText, uiText, t, memberTypeText, levelText } from '../i18n'
import { computed, ref, watch } from 'vue'
import QRCode from 'qrcode'
import { ChevronRight, ArrowDown, ArrowUp, Check, Copy, Download, Pencil, Play, Plus, QrCode, Save, Search, Trash2, X } from '@lucide/vue'
import { exportMembersExcel } from '../excelExport'
import { useWaitClock, waitMinutes } from '../waitTime'

const expanded = ref(new Set())
const props = defineProps([
  'state',
  'forms',
  'money',
  'playerCost',
  'playerSettledCost',
  'playerOutstandingCost',
  'playerLiveShareHours',
  'levelLabel',
  'playerDeleteBlockReasons',
  'addPlayer',
  'renamePlayer',
  'deletePlayer',
  'sharePlayers',
  'openPlayersQr',
  'saveSettings',
  'togglePayment',
  'resumePlayer',
  'withdrawPlayer',
  'restoreWithdrawnPlayer',
  'isSessionReadOnly',
  'apiRequest'
])
const waitClock = useWaitClock()
const playerWaitMinutes = (player) => waitMinutes(player.waitStartedAt, waitClock.value)
const settledCost = (player) => props.playerSettledCost
  ? props.playerSettledCost(player)
  : Math.min(Number(props.playerCost(player) || 0), Math.max(0, Number(player?.settledAmountSatang || 0)) / 100 || (player?.paid ? Number(props.playerCost(player) || 0) : 0))
const outstandingCost = (player) => {
  const matchOutstanding = props.playerOutstandingCost
    ? props.playerOutstandingCost(player)
    : Math.max(0, Number(props.playerCost(player) || 0) - settledCost(player))
  const syncedCombinedOutstanding = Math.max(0, Number(player?.billingTotalSatang || 0)) / 100
  return Math.max(matchOutstanding, syncedCombinedOutstanding)
}

const filteredPlayers = computed(() => {
  const keyword = props.forms.playerSearch.trim().toLocaleLowerCase('th-TH')
  const paymentFilter = props.forms.playerPaymentFilter || 'all'
  return props.state.players.filter((player) => player.active && (
    !keyword || player.name.toLocaleLowerCase('th-TH').includes(keyword) || String(player.id).includes(keyword)
  ) && (
    paymentFilter === 'all' ||
    (paymentFilter === 'paid' && outstandingCost(player) <= 0) ||
    (paymentFilter === 'unpaid' && outstandingCost(player) > 0)
  ))
})
const withdrawnPlayers = computed(() => props.state.players.filter((player) => player.withdrawn && !player.active))

const playerSortKey = ref('')
const playerSortDirection = ref('desc')
const sortedPlayers = computed(() => {
  const sortKey = playerSortKey.value
  if (!sortKey) return filteredPlayers.value
  const direction = playerSortDirection.value === 'desc' ? -1 : 1
  return [...filteredPlayers.value].sort((left, right) => {
    let compared = 0
    if (sortKey === 'name') {
      compared = left.name.localeCompare(right.name, 'th', { numeric: true, sensitivity: 'base' })
    } else if (sortKey === 'games') {
      compared = Number(left.games || 0) - Number(right.games || 0)
    } else if (sortKey === 'shuttles') {
      compared = Number(left.shuttles || 0) - Number(right.shuttles || 0)
    } else if (sortKey === 'cost') {
      compared = Number(props.playerCost(left) || 0) - Number(props.playerCost(right) || 0)
    }
    if (compared !== 0) return compared * direction
    const byName = left.name.localeCompare(right.name, 'th', { numeric: true, sensitivity: 'base' })
    return byName || Number(left.id || 0) - Number(right.id || 0)
  })
})

const totalPages = computed(() => Math.max(1, Math.ceil(filteredPlayers.value.length / props.forms.playerPageSize)))
const pagedPlayers = computed(() => {
  const start = (props.forms.playerPage - 1) * props.forms.playerPageSize
  return sortedPlayers.value.slice(start, start + props.forms.playerPageSize)
})
const editingPlayer = ref(null)
const editingName = ref('')
const editingMemberTypeId = ref('')
const editingPhone = ref('')
const editingMemberId = ref('')
const editingMemberOptions = ref([])
const memberOptions = ref([])
const memberLoading = ref(false)
const memberDropdownOpen = ref(false)
const memberSearchCompleted = ref('')
const memberSearchError = ref('')
const showCreateMember = ref(false)
const newMemberName = ref('')
const newMemberPhone = ref('')
const newMemberType = ref('')
const createMemberError = ref('')
const createMemberSaving = ref(false)
const addingMemberId = ref('')
let memberSearchTimer
let memberSearchSequence = 0
const memberSearchCache = new Map()
let memberSearchBlockedUntil = 0
let memberBlurTimer
let editingMemberSearchTimer
const exportLoading = ref(false)
const exportError = ref('')
const paymentPlayer = ref(null)
const paymentSummary = ref(null)
const paymentLoading = ref(false)
const paymentSaving = ref(false)
const paymentError = ref('')
const paymentMethod = ref('cash')
const paymentQr = ref('')
const paymentConfirmOpen = ref(false)
const resumePlayerTarget = ref(null)
const resumeSaving = ref(false)
const resumeError = ref('')
const combinedShuttleBreakdown = computed(() => (
  paymentSummary.value?.matchBreakdownItems?.find((item) => item.label === 'ค่าลูกแบด (หารตามจำนวนผู้เล่นจริง)') || null
))
const deleteBlockReasons = computed(() => (
  editingPlayer.value ? props.playerDeleteBlockReasons(editingPlayer.value.id) : []
))
const newPlayerPhoneDigits = computed(() => String(props.forms.newPlayerPhone || '').replace(/\D/g, ''))
const newPlayerEntry = computed(() => String(props.forms.newPlayerPhone || '').trim())
const isPhoneEntry = computed(() => /^[\d\s()+-]+$/.test(newPlayerEntry.value))
const isPhoneLookup = computed(() => (
  isPhoneEntry.value && newPlayerPhoneDigits.value.length >= 1
))
const isNameLookup = computed(() => !isPhoneEntry.value && [...newPlayerEntry.value].length >= 1)
const isMemberLookup = computed(() => isPhoneLookup.value || isNameLookup.value)
const memberSearchKey = computed(() => (
  isPhoneLookup.value ? newPlayerPhoneDigits.value : newPlayerEntry.value.toLocaleLowerCase('th-TH')
))
const canAddPlayer = computed(() => (
  !props.isSessionReadOnly &&
  Boolean(props.forms.newPlayerMemberId || (props.state.session?.allowMatchGuestEntry && newPlayerEntry.value && !isPhoneLookup.value))
))
const canCreateMissingMember = computed(() => (
  !memberLoading.value &&
  memberSearchCompleted.value === memberSearchKey.value &&
  (isNameLookup.value || (newPlayerPhoneDigits.value.length >= 10 && !memberOptions.value.length))
))
const newMemberPhoneDigits = computed(() => String(newMemberPhone.value || '').replace(/\D/g, ''))
const canSubmitNewMember = computed(() => (
  !createMemberSaving.value &&
  Boolean(newMemberName.value.trim()) &&
  newMemberPhoneDigits.value.length === 10
))

function changePlayerSort(key) {
  const sameColumn = playerSortKey.value === key
  playerSortDirection.value = sameColumn && playerSortDirection.value === 'desc' ? 'asc' : 'desc'
  playerSortKey.value = key
  props.forms.playerPage = 1
}

function playerSortAria(key) {
  if (playerSortKey.value !== key) return 'none'
  return playerSortDirection.value === 'asc' ? 'ascending' : 'descending'
}

async function openPaymentModal(player) {
  if (props.isSessionReadOnly || paymentSaving.value) return
  if (player.paid && player.memberId) return
  if (!player.paid && settledCost(player) > 0 && outstandingCost(player) <= 0) return
  paymentConfirmOpen.value = false
  paymentPlayer.value = player
  paymentSummary.value = null
  paymentError.value = ''
  if (player.paid) return
  paymentLoading.value = true
  try {
    paymentSummary.value = await props.apiRequest(`/api/sessions/${props.state.session.id}/players/${player.id}/payment-summary`)
    paymentMethod.value = 'cash'
    paymentQr.value = paymentSummary.value.promptPayPayload
      ? await QRCode.toDataURL(paymentSummary.value.promptPayPayload, { width: 260, margin: 1 })
      : ''
  } catch (error) {
    paymentError.value = error.message || 'โหลดรายละเอียดค่าใช้จ่ายไม่สำเร็จ'
  } finally {
    paymentLoading.value = false
  }
}

function closePaymentModal() {
  if (paymentSaving.value) return
  paymentConfirmOpen.value = false
  paymentPlayer.value = null
  paymentSummary.value = null
  paymentError.value = ''
  paymentQr.value = ''
}

function openResumeConfirmation(player) {
  if (props.isSessionReadOnly || resumeSaving.value || !player.paid) return
  resumeError.value = ''
  resumePlayerTarget.value = player
}

function closeResumeConfirmation() {
  if (resumeSaving.value) return
  resumePlayerTarget.value = null
  resumeError.value = ''
}

async function confirmResumePlayer() {
  if (!resumePlayerTarget.value || resumeSaving.value) return
  resumeSaving.value = true
  resumeError.value = ''
  try {
    await props.resumePlayer(resumePlayerTarget.value)
  } catch (error) {
    resumeError.value = error.message || 'เปิดให้กลับมาเล่นไม่สำเร็จ'
  } finally {
    resumeSaving.value = false
    if (!resumeError.value) resumePlayerTarget.value = null
  }
}

function requestPaymentConfirmation() {
  if (!paymentPlayer.value || paymentSaving.value || paymentLoading.value || (!paymentPlayer.value.paid && !paymentSummary.value)) return
  paymentConfirmOpen.value = true
}

async function confirmPaymentChange() {
  if (!paymentPlayer.value || paymentSaving.value || (!paymentPlayer.value.paid && !paymentSummary.value)) return
  paymentConfirmOpen.value = false
  paymentSaving.value = true
  paymentError.value = ''
  let saved = false
  try {
    await props.togglePayment(paymentPlayer.value, paymentSummary.value, paymentMethod.value)
    saved = true
  } catch (error) {
    paymentError.value = error.message || 'บันทึกสถานะชำระเงินไม่สำเร็จ'
	if (error?.status === 409 && paymentPlayer.value && !paymentPlayer.value.paid) {
	  try {
		paymentSummary.value = await props.apiRequest(`/api/sessions/${props.state.session.id}/players/${paymentPlayer.value.id}/payment-summary`)
		paymentQr.value = paymentSummary.value.promptPayPayload ? await QRCode.toDataURL(paymentSummary.value.promptPayPayload, { width: 260, margin: 1 }) : ''
		paymentError.value = 'ยอดมีการเปลี่ยนแปลง ระบบคำนวณยอดล่าสุดแล้ว กรุณาตรวจสอบและกดยืนยันอีกครั้ง'
	  } catch { /* Keep the settlement error visible. */ }
	}
  } finally {
    paymentSaving.value = false
  }
  if (saved) closePaymentModal()
}

function openEditPlayer(player) {
  if (props.isSessionReadOnly) return
  editingPlayer.value = player
  editingName.value = player.name
  editingMemberTypeId.value = player.memberTypeId || props.state.memberTypes?.find((item) => item.code === (player.clubMember ? 'club' : 'general'))?.id || ''
  editingPhone.value = ''
  editingMemberId.value = player.memberId || ''
  editingMemberOptions.value = []
}

function closeEditPlayer() {
  editingPlayer.value = null
  editingName.value = ''
  editingMemberTypeId.value = ''
  editingPhone.value = ''
  editingMemberId.value = ''
  editingMemberOptions.value = []
}

async function saveEditPlayer() {
  if (!editingPlayer.value || editingPlayer.value.memberId || !editingName.value.trim()) return
  await props.renamePlayer(editingPlayer.value, editingName.value, editingMemberTypeId.value, editingMemberId.value)
  closeEditPlayer()
}

function searchEditingMember() {
  clearTimeout(editingMemberSearchTimer)
  if (editingPlayer.value?.memberId || String(editingPhone.value || '').replace(/\D/g, '').length < 1) {
    editingMemberOptions.value = []
    return
  }
  editingMemberSearchTimer = setTimeout(async () => {
    const payload = await props.apiRequest(`/api/admin/members/search?phone=${encodeURIComponent(editingPhone.value)}`)
    editingMemberOptions.value = payload.items || []
  }, 700)
}

function selectEditingMember() {
  const member = editingMemberOptions.value.find((item) => item.id === editingMemberId.value)
  if (member) editingName.value = member.name
}

async function deleteEditPlayer() {
  if (!editingPlayer.value) return
  try {
    await props.deletePlayer(editingPlayer.value)
    closeEditPlayer()
  } catch {
    // The app-level toast explains why deletion was blocked.
  }
}

watch(() => props.forms.playerSearch, () => {
  props.forms.playerPage = 1
})

watch(() => props.forms.playerPaymentFilter, () => {
  props.forms.playerPage = 1
})

watch(() => props.forms.newPlayerPhone, (phone) => {
  clearTimeout(memberSearchTimer)
  const digits = String(phone || '').replace(/\D/g, '')
  const selectedMember = memberOptions.value.find((item) => item.id === props.forms.newPlayerMemberId)
  if (selectedMember && String(selectedMember.phone || '').replace(/\D/g, '') === digits) {
    memberDropdownOpen.value = false
    return
  }
  props.forms.newPlayerMemberId = ''
  memberOptions.value = []
  memberSearchCompleted.value = ''
  memberSearchError.value = ''
  memberLoading.value = false
  memberSearchSequence += 1
  if (!isMemberLookup.value) {
    memberDropdownOpen.value = false
    return
  }
  memberDropdownOpen.value = true
  memberLoading.value = true
  const searchSequence = memberSearchSequence
  memberSearchTimer = setTimeout(async () => {
    try {
      if (Date.now() < memberSearchBlockedUntil) {
        memberSearchError.value = `${t('ค้นหาได้อีกครั้งใน ', 'Search again in ')}${Math.ceil((memberSearchBlockedUntil - Date.now()) / 1000)}${t(' วินาที', ' seconds')}`
        return
      }
      const parameter = isPhoneLookup.value
        ? `phone=${encodeURIComponent(phone)}`
        : `q=${encodeURIComponent(newPlayerEntry.value)}`
      const cacheKey = memberSearchKey.value
      const payload = memberSearchCache.get(cacheKey) || await props.apiRequest(`/api/admin/members/search?${parameter}`)
      if (searchSequence !== memberSearchSequence) return
      memberOptions.value = payload.items || []
      memberSearchCache.set(cacheKey, payload)
      memberSearchCompleted.value = memberSearchKey.value
    } catch (error) {
      if (error?.status === 429 || error?.retryAfter) memberSearchBlockedUntil = Date.now() + Math.max(1, Number(error.retryAfter || 60)) * 1000
      if (searchSequence === memberSearchSequence) memberSearchError.value = error.message || 'ค้นหาสมาชิกไม่สำเร็จ'
    } finally {
      if (searchSequence === memberSearchSequence) memberLoading.value = false
    }
  }, 700)
})

async function addPlayerFromEntry() {
  if (!canAddPlayer.value || addingMemberId.value) return
  if (!props.forms.newPlayerMemberId) {
    props.forms.newPlayerName = newPlayerEntry.value
  }
  await props.addPlayer()
}

function memberAlreadyInMatch(member) {
  return props.state.players.some((player) =>
    player.active && player.memberId && player.memberId === member.id
  )
}

async function withdrawPlayer(player) {
  if (Number(player.games || 0) >= 1) return
  if (!window.confirm(`${t('ยืนยันให้ ', 'Withdraw ')}${player.name}${t(' ถอนตัวโดยไม่คิดเงิน?\nประวัติเกมที่ยกเลิกจะยังคงอยู่', ' at no charge?\nCancelled games will stay in history.')}`)) return
  const note = window.prompt(uiText('หมายเหตุการถอนตัว'), 'ไม่ได้เล่น')
  if (note === null) return
  await props.withdrawPlayer(player, note.trim() || 'ถอนตัวโดยผู้ดูแล')
}

async function restoreWithdrawnPlayer(player) {
  if (!window.confirm(`${t('คืน ', 'Restore ')}${player.name}${t(' กลับเข้าสู่รายชื่อผู้เล่น?', ' to the roster?')}`)) return
  await props.restoreWithdrawnPlayer(player)
}

function withdrawnMeta(player) {
  const at = player.withdrawnAt
    ? new Intl.DateTimeFormat(t('th-TH', 'en-GB'), { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Asia/Bangkok' }).format(new Date(player.withdrawnAt))
    : ''
  return [at, player.withdrawnBy ? `${t('โดย ', 'by ')}${player.withdrawnBy}` : ''].filter(Boolean).join(' · ')
}

async function selectMember(member) {
  if (memberAlreadyInMatch(member) || addingMemberId.value) return
  clearTimeout(memberBlurTimer)
  props.forms.newPlayerMemberId = member.id
  props.forms.newPlayerPhone = member.phone
  props.forms.newPlayerName = member.name
  props.forms.newPlayerMemberTypeId = member.memberTypeId || ''
  memberOptions.value = [member]
  memberSearchCompleted.value = String(member.phone || '').replace(/\D/g, '')
  memberDropdownOpen.value = false
  addingMemberId.value = member.id
  try {
    await props.addPlayer()
  } finally {
    addingMemberId.value = ''
  }
}

function closeMemberDropdownLater() {
  clearTimeout(memberBlurTimer)
  memberBlurTimer = window.setTimeout(() => { memberDropdownOpen.value = false }, 120)
}

function openCreateMemberModal() {
  newMemberName.value = isNameLookup.value ? newPlayerEntry.value : ''
  newMemberPhone.value = isPhoneLookup.value ? newPlayerEntry.value : ''
  newMemberType.value = props.state.memberTypes?.find((item) => item.code === 'general')?.id || props.state.memberTypes?.find((item) => item.active)?.id || ''
  createMemberError.value = ''
  showCreateMember.value = true
  memberDropdownOpen.value = false
}

function matchHistoryTooltip(match) {
  return [
    `${t('เกม #', 'Game #')}${match.matchId} · ${uiText(match.result)}`,
    `${t('ทีม: ', 'Team: ')}${match.team || '-'}`,
    `${t('พบ: ', 'Against: ')}${match.opponent || '-'}`,
    `${t('สนาม: ', 'Court: ')}${courtText(match.court) || '-'}${t(' · ระดับ: ', ' · Level: ')}${levelText(match.level) || '-'}`,
    `${t('เวลา: ', 'Time: ')}${match.startedAt || '-'}${match.endedAt ? `${t(' ถึง ', ' to ')}${match.endedAt}` : ''}`,
    `${t('ลูกแบด: ', 'Shuttles: ')}${match.shuttles || 0}${t(' ลูก', ' shuttles')}`,
    match.note ? `${t('หมายเหตุ: ', 'Note: ')}${match.note}` : '',
  ].filter(Boolean).join('\n')
}

async function createAndSelectMember() {
  if (!canSubmitNewMember.value) return
  createMemberSaving.value = true
  createMemberError.value = ''
  try {
    const created = await props.apiRequest('/api/admin/members', {
      method: 'POST',
      body: JSON.stringify({ name: newMemberName.value.trim(), phone: newMemberPhone.value, memberTypeId: newMemberType.value })
    })
    memberOptions.value = [created]
    props.forms.newPlayerMemberId = created.id
    props.forms.newPlayerName = created.name
    props.forms.newPlayerPhone = created.phone
    props.forms.newPlayerMemberTypeId = created.memberTypeId || newMemberType.value
    memberSearchCompleted.value = String(created.phone || '').replace(/\D/g, '')
    memberDropdownOpen.value = false
    await props.addPlayer()
    showCreateMember.value = false
  } catch (error) {
    createMemberError.value = error.message || 'เพิ่มสมาชิกไม่สำเร็จ'
  } finally {
    createMemberSaving.value = false
  }
}

async function exportExcel() {
  if (exportLoading.value) return
  exportLoading.value = true
  exportError.value = ''
  try {
    await exportMembersExcel(props)
  } catch (error) {
    exportError.value = error?.message || 'สร้างไฟล์ Excel ไม่สำเร็จ'
  } finally {
    exportLoading.value = false
  }
}
</script>

<template>
  <section class="match-page match-page-players grid gap-4">
    <header class="match-page-heading">
      <div><p class="match-section-kicker">{{ state.session?.name || 'Session' }}</p><h1>{{ uiText('สมาชิกใน Session') }}</h1><p class="match-heading-detail">{{ uiText('เพิ่มผู้เล่น ตรวจยอดค่าใช้จ่ายและชำระเงิน') }}</p></div>
      <div class="match-heading-count"><strong>{{ state.players.filter(player => player.active).length }}</strong> {{ uiText('คนที่เข้าร่วม') }}</div>
    </header>
    <div data-testid="member-combobox-row" class="match-member-entry grid gap-3 rounded-lg border border-stone-200 bg-white p-4 dark:border-stone-700 dark:bg-stone-900 md:grid-cols-[1fr_auto]">
      <div class="relative">
        <div class="relative">
          <input
            v-model="forms.newPlayerPhone"
            inputmode="text"
            autocomplete="off"
            role="combobox"
            :aria-label="uiText('ชื่อขาจรหรือค้นหาสมาชิกด้วยชื่อหรือเบอร์โทร')"
            :aria-expanded="memberDropdownOpen"
            aria-controls="new-player-member-options"
            class="h-11 w-full rounded-md border border-stone-200 bg-paper-50 px-3 pr-10 outline-none transition focus:border-court-500 dark:border-stone-700 dark:bg-stone-800"
            :placeholder="uiText('พิมพ์ชื่อหรือเบอร์สมาชิกเพื่อค้นหาตั้งแต่ตัวแรก')"
            :disabled="isSessionReadOnly"
            @focus="memberDropdownOpen = isMemberLookup"
            @blur="closeMemberDropdownLater"
            @keydown.esc="memberDropdownOpen = false"
            @keydown.enter.prevent="addPlayerFromEntry"
          />
          <span v-if="memberLoading" class="absolute right-3 top-1/2 h-4 w-4 -translate-y-1/2 animate-spin rounded-full border-2 border-court-500 border-t-transparent" :aria-label="uiText('กำลังค้นหา')" />
        </div>
        <div
          v-if="memberDropdownOpen"
          id="new-player-member-options"
          role="listbox"
          class="absolute inset-x-0 top-full z-40 mt-1 max-h-64 overflow-auto rounded-md border border-stone-200 bg-white p-1 shadow-lg dark:border-stone-700 dark:bg-stone-900"
        >
          <p v-if="memberLoading" class="px-3 py-3 text-sm font-semibold text-stone-500">{{ uiText('กำลังค้นหาสมาชิก...') }}</p>
          <template v-else>
            <button
              v-for="member in memberOptions"
              :key="member.id"
              type="button"
              role="option"
              :aria-selected="forms.newPlayerMemberId === member.id"
              :disabled="memberAlreadyInMatch(member) || Boolean(addingMemberId)"
              class="flex w-full items-center justify-between gap-3 rounded-md px-3 py-2 text-left hover:bg-paper-100 disabled:cursor-not-allowed disabled:opacity-50 dark:hover:bg-stone-800"
              @mousedown.prevent
              @click="selectMember(member)"
            >
              <span><b class="block">{{ member.name }}</b><small class="text-stone-500">{{ member.phone }}</small></span>
              <span v-if="memberAlreadyInMatch(member)" class="shrink-0 text-xs font-black text-stone-500">{{ uiText('อยู่ใน Match แล้ว') }}</span>
              <span v-else-if="addingMemberId === member.id" class="h-4 w-4 shrink-0 animate-spin rounded-full border-2 border-court-500 border-t-transparent" />
              <Check v-else-if="forms.newPlayerMemberId === member.id" class="h-4 w-4 shrink-0 text-court-600" />
            </button>
          </template>
          <p v-if="!memberLoading && memberSearchError" class="px-3 py-3 text-sm font-bold text-red-600">{{ uiText(memberSearchError) }}</p>
          <div v-else-if="!memberLoading && memberSearchCompleted === memberSearchKey" class="p-2">
            <p v-if="!memberOptions.length" class="px-1 pb-2 text-sm font-semibold text-stone-500">{{ isPhoneLookup ? uiText('ไม่พบสมาชิกจากเบอร์นี้') : props.state.session?.allowMatchGuestEntry ? uiText('ไม่พบสมาชิกจากชื่อนี้ สามารถเพิ่มเป็นสมาชิกใหม่หรือขาจรได้') : uiText('ไม่พบสมาชิกจากชื่อนี้ กรุณาเพิ่มเป็นสมาชิกใหม่ก่อน') }}</p>
            <p v-else-if="isNameLookup" class="px-1 pb-2 text-sm font-semibold text-stone-500">{{ uiText('หากไม่ใช่คนในรายชื่อ สามารถเพิ่มสมาชิกใหม่ด้วยชื่อซ้ำได้') }}</p>
            <button v-if="canCreateMissingMember" type="button" class="flex h-10 w-full items-center justify-center gap-2 rounded-md bg-court-500 px-3 text-sm font-black text-white" @mousedown.prevent @click="openCreateMemberModal"><Plus class="h-4 w-4" />{{ uiText('เพิ่มสมาชิกใหม่') }}</button>
          </div>
        </div>
      </div>
      <button class="inline-flex h-11 items-center justify-center gap-2 rounded-md bg-court-500 px-4 font-semibold text-white disabled:cursor-not-allowed disabled:opacity-45" :disabled="!canAddPlayer" @click="addPlayerFromEntry">
        <Plus class="h-4 w-4" />
        {{ uiText('เพิ่ม') }}
      </button>
      <p class="text-xs font-medium text-stone-500 md:col-span-2">
        {{ state.session?.allowMatchGuestEntry ? uiText('พิมพ์ชื่อแล้วกด Enter เพื่อเพิ่มขาจรได้') : uiText('ปิดการเพิ่มขาจรอยู่ ต้องเลือกหรือสร้างสมาชิกก่อน') }}
      </p>
    </div>

    <div class="match-member-share grid gap-3 rounded-lg border border-stone-200 bg-white p-4 dark:border-stone-700 dark:bg-stone-900">
      <div class="grid gap-2 text-sm">
        <label class="flex items-center gap-2">
          <input v-model="state.settings.showPaymentOnShare" type="checkbox" :disabled="isSessionReadOnly" @change="saveSettings" />
          {{ uiText('แสดงสถานะจ่ายเงินในลิงก์แชร์') }}
        </label>
        <label class="flex items-center gap-2">
          <input v-model="state.settings.showTotalOnShare" type="checkbox" :disabled="isSessionReadOnly" @change="saveSettings" />
          {{ uiText('แสดงยอดรวมในลิงก์แชร์') }}
        </label>
      </div>
      <div class="match-member-share-actions">
        <button class="inline-flex h-10 items-center justify-center gap-2 rounded-md bg-stone-900 px-4 text-sm font-semibold text-white dark:bg-white dark:text-stone-900" @click="sharePlayers">
          <Copy class="h-4 w-4" />
          {{ uiText('คัดลอกลิงก์สมาชิก') }}
        </button>
        <button class="inline-flex h-10 items-center justify-center gap-2 rounded-md bg-court-500 px-4 text-sm font-semibold text-white" @click="openPlayersQr">
          <QrCode class="h-4 w-4" />
          {{ uiText('QR ลิงก์สมาชิก') }}
        </button>
        <button
          class="inline-flex h-10 items-center justify-center gap-2 rounded-md border border-court-200 bg-court-500/10 px-4 text-sm font-semibold text-court-700 disabled:cursor-wait disabled:opacity-60 dark:border-court-900/60 dark:text-court-300 sm:col-span-2"
          :disabled="exportLoading"
          data-testid="export-members"
          @click="exportExcel"
        >
          <Download class="h-4 w-4" />
          {{ exportLoading ? uiText('กำลังสร้าง Excel...') : 'Export Excel' }}
        </button>
      </div>
      <input
        v-if="forms.shareLink"
        :value="forms.shareLink"
        readonly
        class="h-10 rounded-md border border-stone-200 bg-paper-50 px-3 text-xs text-stone-500 dark:border-stone-700 dark:bg-stone-800"
      />
      <p v-if="forms.shareStatus" class="text-sm font-semibold text-court-700 dark:text-court-500">{{ uiText(forms.shareStatus) }}</p>
      <p v-if="exportError" class="text-sm font-semibold text-rose-700 dark:text-rose-300">{{ uiText(exportError) }}</p>
    </div>

    <div class="match-member-list overflow-hidden rounded-lg border border-stone-200 bg-white dark:border-stone-700 dark:bg-stone-900">
      <div class="grid gap-3 border-b border-stone-200 bg-paper-100 p-3 dark:border-stone-800 dark:bg-stone-800 lg:grid-cols-[1fr_auto_auto]">
        <label class="flex h-11 items-center gap-2 rounded-md border border-stone-200 bg-white px-3 dark:border-stone-700 dark:bg-stone-900">
          <Search class="h-4 w-4 text-court-600" />
          <input v-model="forms.playerSearch" class="min-w-0 flex-1 bg-transparent outline-none" :placeholder="uiText('ค้นหาชื่อหรือเลขสมาชิก')" />
        </label>
        <select v-model="forms.playerPaymentFilter" class="h-11 rounded-md border border-stone-200 bg-white px-3 font-bold dark:border-stone-700 dark:bg-stone-900">
          <option value="all">{{ uiText('ทั้งหมด') }}</option>
          <option value="paid">{{ uiText('ชำระครบ') }}</option>
          <option value="unpaid">{{ uiText('มียอดค้าง') }}</option>
        </select>
        <select v-model.number="forms.playerPageSize" class="h-11 rounded-md border border-stone-200 bg-white px-3 dark:border-stone-700 dark:bg-stone-900">
          <option :value="8">{{ uiText('8 แถว') }}</option>
          <option :value="16">{{ uiText('16 แถว') }}</option>
          <option :value="32">{{ uiText('32 แถว') }}</option>
        </select>
      </div>

      <div class="roster-line roster-head border-b border-stone-200 bg-paper-100 p-3 text-sm font-black text-stone-600 dark:border-stone-800 dark:bg-stone-800 dark:text-stone-200" role="row">
        <span role="columnheader" :aria-sort="playerSortAria('name')">
          <button class="flex w-full items-center gap-1 text-left" type="button" :aria-label="uiText('เรียงตามชื่อ')" @click="changePlayerSort('name')">
            {{ uiText('ชื่อ') }}<ArrowDown v-if="playerSortKey === 'name' && playerSortDirection === 'asc'" class="h-3.5 w-3.5" /><ArrowUp v-else-if="playerSortKey === 'name'" class="h-3.5 w-3.5" />
          </button>
        </span>
        <span role="columnheader" :aria-sort="playerSortAria('games')" class="text-right">
          <button class="flex w-full items-center justify-end gap-1" type="button" :aria-label="uiText('เรียงตามจำนวนเกม')" @click="changePlayerSort('games')">
            {{ uiText('เกม') }}<ArrowDown v-if="playerSortKey === 'games' && playerSortDirection === 'asc'" class="h-3.5 w-3.5" /><ArrowUp v-else-if="playerSortKey === 'games'" class="h-3.5 w-3.5" />
          </button>
        </span>
        <span role="columnheader" :aria-sort="playerSortAria('shuttles')" class="text-right">
          <button class="flex w-full items-center justify-end gap-1" type="button" :aria-label="uiText('เรียงตามจำนวนลูก')" @click="changePlayerSort('shuttles')">
            {{ uiText('ลูก') }}<ArrowDown v-if="playerSortKey === 'shuttles' && playerSortDirection === 'asc'" class="h-3.5 w-3.5" /><ArrowUp v-else-if="playerSortKey === 'shuttles'" class="h-3.5 w-3.5" />
          </button>
        </span>
        <span role="columnheader" :aria-sort="playerSortAria('cost')" class="text-right">
          <button class="flex w-full items-center justify-end gap-1" type="button" :aria-label="uiText('เรียงตามค่าใช้จ่าย')" @click="changePlayerSort('cost')">
            {{ uiText('ค่าใช้จ่าย') }}<ArrowDown v-if="playerSortKey === 'cost' && playerSortDirection === 'asc'" class="h-3.5 w-3.5" /><ArrowUp v-else-if="playerSortKey === 'cost'" class="h-3.5 w-3.5" />
          </button>
        </span>
        <span class="text-right" role="columnheader">{{ t('การชำระเงิน / จัดการ', 'Payment / Actions') }}</span>
      </div>

      <div v-if="!pagedPlayers.length" class="p-4 text-sm text-stone-500">
        {{ uiText('ไม่พบสมาชิก') }}
      </div>

      <article
        v-for="player in pagedPlayers"
        :key="player.id"
        data-testid="player-row"
        class="block w-full border-b border-stone-100 text-left last:border-b-0 dark:border-stone-800"
        @click="forms.selectedPlayerId = player.id"
      >
        <div class="roster-line">
          <span class="flex min-w-0 items-center gap-1.5 font-bold"><button type="button" class="disclose" :aria-label="t('รายละเอียด', 'Details') + ' ' + player.name" :aria-expanded="expanded.has(player.id)" @click.stop="expanded.has(player.id) ? expanded.delete(player.id) : expanded.add(player.id)"><ChevronRight class="size-4" /></button><span class="tabular-nums text-stone-500 dark:text-stone-400">#{{ player.id }}</span>
            <span class="flex min-w-0 flex-wrap items-center gap-x-1.5">
              <span class="truncate">{{ player.name }}</span>
              <small v-if="state.settings?.showWaitTimePlayers && playerWaitMinutes(player) !== null" class="whitespace-nowrap text-xs font-bold tabular-nums text-court-600 dark:text-court-300">· {{ playerWaitMinutes(player) }} {{ uiText('นาที') }}</small>
              <span v-if="player.libero" class="shrink-0 rounded bg-sky-100 px-1.5 py-0.5 text-xs font-black text-sky-700 dark:bg-sky-900/50 dark:text-sky-200">{{ uiText('ริโบโร่') }}</span>
            </span>
          </span>
          <span class="text-right font-bold">{{ player.games }}</span>
          <span class="text-right font-bold">{{ player.shuttles }}</span>
          <span class="text-right font-black tabular-nums text-court-700 dark:text-court-300">{{ money(playerCost(player)) }}</span>
          <div class="ml-auto flex max-w-full flex-wrap items-center justify-end gap-2" data-testid="player-actions">
            <button
              v-if="!player.memberId"
              class="inline-flex h-8 items-center gap-1 rounded-md border border-court-200 bg-court-500/10 px-2 text-xs font-bold text-court-700 dark:border-court-900/60 dark:text-court-300"
              :disabled="isSessionReadOnly"
              :aria-label="uiText('แก้ไขสมาชิก')"
              @click.stop="openEditPlayer(player)"
            >
              <Pencil class="h-3.5 w-3.5" />
              {{ uiText('แก้ไข') }}
            </button>
            <button
              v-if="Number(player.games || 0) === 0"
              class="inline-flex h-8 items-center gap-1 rounded-md border border-rose-200 bg-rose-50 px-2 text-xs font-bold text-rose-700 dark:border-rose-900/60 dark:bg-rose-950/20 dark:text-rose-300"
              :disabled="isSessionReadOnly"
              :aria-label="uiText('ถอนตัวโดยไม่คิดเงิน')"
              data-testid="withdraw-player"
              @click.stop="withdrawPlayer(player)"
            >
              <X class="h-3.5 w-3.5" /> {{ uiText('ถอนตัว') }}
            </button>
            <button
              class="inline-flex h-8 items-center gap-1 rounded-md px-2 text-xs font-bold"
              :class="player.paid && player.memberId ? 'text-court-700 dark:text-court-300' : player.paid ? 'border border-rose-200 bg-rose-50 text-rose-700 dark:border-rose-900/60 dark:bg-rose-950/20 dark:text-rose-300' : 'bg-shuttle-400 text-stone-900'"
              :disabled="isSessionReadOnly || (player.paid && player.memberId) || (!player.paid && settledCost(player) > 0 && outstandingCost(player) <= 0)"
              @click.stop="openPaymentModal(player)"
            >
              <Check v-if="player.paid" class="h-3.5 w-3.5" />
              {{ player.paid ? (player.memberId ? uiText('ชำระแล้ว') : uiText('ยกเลิกการชำระ')) : settledCost(player) > 0 ? (outstandingCost(player) > 0 ? uiText('ชำระยอดเพิ่ม') : uiText('ยังไม่มียอดเพิ่ม')) : uiText('ชำระเงิน') }}
            </button>
            <button
              v-if="player.paid"
              type="button"
              class="inline-flex h-8 items-center gap-1 rounded-md bg-court-600 px-2 text-xs font-black text-white disabled:opacity-40"
              :disabled="isSessionReadOnly"
              @click.stop="openResumeConfirmation(player)"
            >
              <Play class="h-3.5 w-3.5" /> {{ uiText('กลับมาเล่น') }}
            </button>
          </div>
        </div>
        <div v-show="expanded.has(player.id)" class="roster-detail">
          <b>{{ player.name }}</b><span v-if="player.memberTypeName || player.clubMember" class="rounded bg-court-500/10 px-1.5 py-0.5 text-xs text-court-700 dark:text-court-300">{{ memberTypeText(player.memberTypeName) || uiText('สมาชิกชมรม') }}</span>
          <span v-if="settledCost(player) > 0" class="font-semibold text-court-700 dark:text-court-300">{{ uiText('ชำระแล้ว') }} {{ money(settledCost(player)) }}</span>
            <span v-if="!player.paid && settledCost(player) > 0 && outstandingCost(player) <= 0" class="rounded bg-sky-50 px-2 py-1 text-xs font-black text-sky-700 dark:bg-sky-950/30 dark:text-sky-300">{{ uiText('กลับมาเล่นแล้ว · ยังไม่มียอดเพิ่ม') }}</span>
            <span class="font-semibold text-stone-600 dark:text-stone-300">{{ uiText('ชนะ') }} {{ player.wins || 0 }} {{ uiText('· เสมอ') }} {{ player.draws || 0 }} {{ uiText('· แพ้') }} {{ player.losses || 0 }}</span>
          </div>
      </article>

      <div class="flex items-center justify-between gap-3 border-t border-stone-200 p-3 text-sm dark:border-stone-800">
        <button class="h-9 rounded-md border border-stone-200 px-3 font-bold disabled:opacity-40 dark:border-stone-700" :disabled="forms.playerPage <= 1" @click="forms.playerPage--">
          {{ uiText('ก่อนหน้า') }}
        </button>
        <span class="font-bold">{{ uiText('หน้า') }} {{ forms.playerPage }} / {{ totalPages }}</span>
        <button class="h-9 rounded-md border border-stone-200 px-3 font-bold disabled:opacity-40 dark:border-stone-700" :disabled="forms.playerPage >= totalPages" @click="forms.playerPage++">
          {{ uiText('ถัดไป') }}
        </button>
      </div>
    </div>

    <div
      v-if="paymentPlayer"
      class="match-dialog-backdrop fixed inset-0 z-[60] grid place-items-end bg-stone-950/50 p-3 sm:place-items-center"
      role="dialog"
      aria-modal="true"
      aria-labelledby="player-payment-title"
      @click.self="closePaymentModal"
    >
      <div class="w-full max-w-md overflow-hidden rounded-lg border border-stone-200 bg-white shadow-soft dark:border-stone-700 dark:bg-stone-900">
        <div class="flex items-start justify-between gap-3 border-b border-stone-100 p-4 dark:border-stone-800">
          <div>
            <p class="text-xs font-black uppercase tracking-wider text-court-600 dark:text-court-300">{{ paymentPlayer.name }}</p>
            <h2 id="player-payment-title" class="mt-1 text-xl font-black">{{ paymentPlayer.paid ? uiText('ยกเลิกการชำระเงิน') : uiText('รายละเอียดการชำระเงิน') }}</h2>
          </div>
          <button class="grid h-9 w-9 place-items-center rounded-md hover:bg-stone-100 disabled:opacity-40 dark:hover:bg-stone-800" :aria-label="uiText('ปิด')" :disabled="paymentSaving" @click="closePaymentModal">
            <X class="h-4 w-4" />
          </button>
        </div>

        <div class="max-h-[60vh] overflow-y-auto p-4">
          <template v-if="paymentPlayer.paid">
            <p class="rounded-lg bg-rose-50 p-4 text-sm font-bold text-rose-800 dark:bg-rose-950/25 dark:text-rose-200">{{ uiText('ต้องการยกเลิกสถานะชำระเงินของ') }} {{ paymentPlayer.name }} {{ uiText('ใช่หรือไม่') }}</p>
          </template>
          <template v-else>
            <div v-if="paymentLoading" class="rounded-lg bg-paper-100 p-5 text-center text-sm font-bold text-stone-500 dark:bg-stone-800">{{ uiText('กำลังคำนวณค่าใช้จ่ายล่าสุด...') }}</div>
            <div v-else-if="paymentSummary" class="grid gap-2">
              <div v-for="item in paymentSummary.items" :key="item.key" class="rounded-lg bg-paper-100 p-3 dark:bg-stone-800">
                <div class="flex items-start justify-between gap-3">
                  <div class="min-w-0">
                    <p class="font-black">{{ uiText(item.label) }}</p>
                    <p v-if="item.description" class="mt-0.5 text-xs font-semibold text-stone-500 dark:text-stone-400">{{ uiText(item.description) }}</p>
                    <p v-if="item.quantity > 1" class="mt-0.5 text-xs font-semibold text-stone-500 dark:text-stone-400">{{ item.quantity }} × {{ money(item.unitAmountThb) }}</p>
                  </div>
                  <p class="shrink-0 font-black tabular-nums">{{ money(item.amountThb) }}</p>
                </div>
                <div v-if="item.details?.length" class="mt-3 grid gap-1.5 border-t border-stone-200 pt-2 dark:border-stone-700" data-testid="shuttle-brand-details">
                  <div v-for="detail in item.details" :key="detail.key" class="flex items-center justify-between gap-3 text-sm">
                    <span class="font-bold">↳ {{ detail.label }}</span>
                    <span class="shrink-0 text-xs font-semibold text-stone-500">{{ detail.quantity }} {{ uiText('ลูก ×') }} {{ money(detail.unitAmountThb) }}</span>
                  </div>
                </div>
              </div>
              <div v-if="combinedShuttleBreakdown?.details?.length" class="rounded-lg bg-paper-100 p-3 dark:bg-stone-800">
                <div class="flex items-center justify-between gap-3">
                  <p class="font-black">{{ uiText(combinedShuttleBreakdown.label) }}</p>
                  <p class="font-black tabular-nums">{{ money(combinedShuttleBreakdown.amountThb) }}</p>
                </div>
                <div class="mt-3 grid gap-1.5 border-t border-stone-200 pt-2 dark:border-stone-700" data-testid="shuttle-brand-details">
                  <div v-for="detail in combinedShuttleBreakdown.details" :key="detail.key" class="flex items-center justify-between gap-3 text-sm">
                    <span class="font-bold">↳ {{ detail.label }}</span>
                    <span class="shrink-0 text-xs font-semibold text-stone-500">{{ detail.quantity }} {{ uiText('ลูก ×') }} {{ money(detail.unitAmountThb) }}</span>
                  </div>
                </div>
              </div>
              <section v-if="paymentSummary.matchHistory?.length" class="mt-2 rounded-lg border border-stone-200 p-3 dark:border-stone-700" data-testid="payment-match-history">
                <div class="flex items-center justify-between gap-3">
                  <h3 class="font-black">{{ uiText('ประวัติการเล่นแบบย่อ') }}</h3>
                  <span class="text-xs font-semibold text-stone-500">{{ uiText('วางเมาส์เพื่อดูรายละเอียด') }}</span>
                </div>
                <div class="mt-2 grid gap-1.5">
                  <div
                    v-for="match in paymentSummary.matchHistory"
                    :key="match.matchId"
                    class="group relative flex cursor-help items-center justify-between gap-3 rounded-md bg-paper-50 px-3 py-2 text-sm outline-none ring-court-500/30 focus:ring-2 dark:bg-stone-900"
                    tabindex="0"
                    :title="matchHistoryTooltip(match)"
                  >
                    <span class="min-w-0 truncate font-bold">{{ uiText('เกม #') }}{{ match.matchId }} · {{ courtText(match.court) || uiText('ไม่ระบุสนาม') }}</span>
                    <span class="shrink-0 rounded px-2 py-0.5 text-xs font-black" :class="match.result === 'ชนะ' ? 'bg-green-100 text-green-700 dark:bg-green-950/40 dark:text-green-300' : match.result === 'แพ้' ? 'bg-rose-100 text-rose-700 dark:bg-rose-950/40 dark:text-rose-300' : 'bg-stone-200 text-stone-700 dark:bg-stone-700 dark:text-stone-200'">{{ uiText(match.result) }}</span>
                    <div class="pointer-events-none invisible absolute bottom-full left-0 z-40 mb-2 w-72 rounded-lg bg-stone-950 p-3 text-xs font-semibold leading-5 text-white opacity-0 shadow-xl transition group-hover:visible group-hover:opacity-100 group-focus:visible group-focus:opacity-100">
                      <p class="font-black">{{ uiText('เกม #') }}{{ match.matchId }} · {{ uiText(match.result) }}</p>
                      <p>{{ uiText('ทีม:') }} {{ match.team || '-' }}</p>
                      <p>{{ uiText('พบ:') }} {{ match.opponent || '-' }}</p>
                      <p>{{ uiText('สนาม:') }} {{ courtText(match.court) || '-' }} {{ uiText('· ระดับ:') }} {{ levelText(match.level) || '-' }}</p>
                      <p>{{ uiText('เวลา:') }} {{ match.startedAt || '-' }}<template v-if="match.endedAt"> {{ uiText('ถึง') }} {{ match.endedAt }}</template></p>
                      <p>{{ uiText('ลูกแบด:') }} {{ match.shuttles || 0 }} {{ uiText('ลูก') }}</p>
                      <p v-if="match.note">{{ uiText('หมายเหตุ:') }} {{ match.note }}</p>
                    </div>
                  </div>
                </div>
              </section>
              <div v-if="Number(paymentSummary.settledAmountSatang || 0) > 0" class="mt-2 grid gap-1 rounded-lg bg-court-50 p-3 text-sm dark:bg-court-950/20">
                <div class="flex justify-between gap-3"><span>{{ uiText('ยอด Match ปัจจุบัน') }}</span><b>{{ money(paymentSummary.fullTotalThb) }}</b></div>
                <div class="flex justify-between gap-3 text-court-700 dark:text-court-300"><span>{{ uiText('ยอด Match ที่ชำระแล้ว') }}</span><b>− {{ money(paymentSummary.settledAmountThb) }}</b></div>
                <div class="flex justify-between gap-3 border-t border-court-200 pt-1 font-black dark:border-court-900"><span>{{ uiText('ยอด Match เพิ่ม') }}</span><b>{{ money(paymentSummary.matchTotalThb ?? paymentSummary.totalThb) }}</b></div>
              </div>
              <div class="mt-2 flex items-center justify-between border-t border-stone-200 pt-4 text-lg font-black dark:border-stone-700">
                <span>{{ uiText('ยอดรวม') }}</span>
                <span class="text-court-700 dark:text-court-300">{{ money(paymentSummary.totalThb) }}</span>
              </div>
              <div v-if="paymentSummary.posEnabled" class="mt-2 grid gap-2 rounded-lg bg-sky-50 p-3 text-sm dark:bg-sky-950/30">
                <div class="flex justify-between"><span>{{ uiText('ยอด Match ทั้งหมด') }}</span><b>{{ money(paymentSummary.matchTotalThb) }}</b></div>
                <div class="flex justify-between"><span>{{ uiText('ยอดสินค้า POS') }}</span><b>{{ money(paymentSummary.posTotalThb) }}</b></div>
              </div>
              <fieldset class="mt-2 grid gap-2 text-sm font-black">
                <legend class="mb-1">{{ uiText('ช่องทางชำระ') }}</legend>
                <div class="grid grid-cols-2 gap-2">
                  <label class="flex h-11 items-center gap-2 rounded-lg border px-3" :class="paymentMethod === 'cash' ? 'border-court-500 bg-court-500/10' : 'border-stone-200 dark:border-stone-700'"><input v-model="paymentMethod" type="radio" value="cash" /> {{ uiText('เงินสด') }}</label>
                  <label class="flex h-11 items-center gap-2 rounded-lg border px-3" :class="paymentMethod === 'promptpay' ? 'border-court-500 bg-court-500/10' : 'border-stone-200 dark:border-stone-700'"><input v-model="paymentMethod" type="radio" value="promptpay" /> {{ uiText('สแกน') }}</label>
                </div>
              </fieldset>
              <div v-if="paymentMethod==='promptpay'" class="mt-2 grid place-items-center rounded-lg bg-paper-100 p-3 dark:bg-stone-800"><img v-if="paymentQr" :src="paymentQr" alt="Match PromptPay QR" class="h-44 w-44 rounded bg-white p-1" /><p v-else class="text-center text-sm font-bold text-stone-500">{{ uiText('บันทึกเป็นการชำระแบบสแกน · ยังไม่ได้ตั้งค่า PromptPay QR') }}</p></div>
              <p class="text-xs font-semibold text-stone-500">{{ uiText('คำนวณใหม่จากข้อมูลล่าสุดของระบบก่อนแสดงรายการนี้') }}</p>
            </div>
          </template>
          <p v-if="paymentError" class="mt-3 rounded-lg bg-rose-50 p-3 text-sm font-bold text-rose-700 dark:bg-rose-950/30 dark:text-rose-200">{{ uiText(paymentError) }}</p>
        </div>

        <div class="grid grid-cols-2 gap-2 border-t border-stone-100 p-4 dark:border-stone-800">
          <button class="h-11 rounded-md border border-stone-200 font-bold disabled:opacity-40 dark:border-stone-700" :disabled="paymentSaving" @click="closePaymentModal">{{ paymentPlayer.paid ? uiText('ยกเลิก') : uiText('ปิด') }}</button>
          <button
            class="h-11 rounded-md font-black text-white disabled:cursor-not-allowed disabled:opacity-40"
            :class="paymentPlayer.paid ? 'bg-rose-600' : 'bg-court-500'"
            :disabled="paymentSaving || paymentLoading || (!paymentPlayer.paid && !paymentSummary)"
            @click="requestPaymentConfirmation"
          >
            {{ paymentSaving ? uiText('กำลังบันทึก...') : paymentPlayer.paid ? uiText('ตกลง') : uiText('ชำระ') }}
          </button>
        </div>
      </div>
    </div>

    <section v-if="withdrawnPlayers.length" class="rounded-lg border border-stone-200 bg-white p-4 dark:border-stone-700 dark:bg-stone-900" data-testid="withdrawn-players">
      <h2 class="font-black">{{ uiText('ผู้เล่นที่ถอนตัว') }}</h2>
      <p class="mt-1 text-xs font-semibold text-stone-500">{{ uiText('เก็บไว้เป็นประวัติ แต่ไม่ถูกนำไปคิดค่าใช้จ่ายหรือแสดงเป็นบิลค้าง POS') }}</p>
      <div class="mt-3 divide-y divide-stone-100 dark:divide-stone-800">
        <div v-for="player in withdrawnPlayers" :key="player.id" class="flex items-center justify-between gap-3 py-3">
          <div class="min-w-0">
            <p class="truncate font-black">#{{ player.id }} {{ player.name }}</p>
            <p class="text-xs font-semibold text-stone-500">{{ player.withdrawalNote || uiText('ถอนตัวโดยผู้ดูแล') }}</p>
            <p v-if="withdrawnMeta(player)" class="mt-0.5 text-xs text-stone-400">{{ withdrawnMeta(player) }}</p>
          </div>
          <button type="button" class="h-9 shrink-0 rounded-md border border-court-200 px-3 text-xs font-black text-court-700 disabled:opacity-40 dark:border-court-900 dark:text-court-300" :disabled="isSessionReadOnly" @click="restoreWithdrawnPlayer(player)">{{ uiText('คืนสถานะ') }}</button>
        </div>
      </div>
    </section>

    <div
      v-if="paymentConfirmOpen && paymentPlayer"
      class="match-dialog-backdrop fixed inset-0 z-[70] grid place-items-center bg-stone-950/60 p-4"
      role="alertdialog"
      aria-modal="true"
      aria-labelledby="payment-confirm-title"
      @click.self="paymentConfirmOpen = false"
    >
      <div class="w-full max-w-sm rounded-lg border border-stone-200 bg-white p-5 shadow-soft dark:border-stone-700 dark:bg-stone-900">
        <p class="text-xs font-black uppercase tracking-wider" :class="paymentPlayer.paid ? 'text-rose-600' : 'text-court-600 dark:text-court-300'">{{ uiText('กรุณายืนยัน') }}</p>
        <h2 id="payment-confirm-title" class="mt-1 text-xl font-black">{{ paymentPlayer.paid ? uiText('ยกเลิกการชำระเงิน?') : uiText('ยืนยันการชำระเงิน?') }}</h2>
        <p class="mt-3 text-sm font-semibold text-stone-600 dark:text-stone-300">
          {{ paymentPlayer.paid
            ? t(`ต้องการยกเลิกสถานะชำระเงินของ ${paymentPlayer.name} ใช่หรือไม่`, `Reverse the payment for ${paymentPlayer.name}?`)
            : t(`ยืนยันว่าได้รับชำระเงินจาก ${paymentPlayer.name} แล้วใช่หรือไม่`, `Confirm payment from ${paymentPlayer.name}?`) }}
        </p>
        <div class="mt-5 grid grid-cols-2 gap-2">
          <button type="button" class="h-11 rounded-md border border-stone-200 font-black dark:border-stone-700" @click="paymentConfirmOpen = false">{{ uiText('ไม่') }}</button>
          <button type="button" class="h-11 rounded-md font-black text-white" :class="paymentPlayer.paid ? 'bg-rose-600' : 'bg-court-500'" @click="confirmPaymentChange">{{ uiText('ใช่') }}</button>
        </div>
      </div>
    </div>

    <div
      v-if="resumePlayerTarget"
      class="match-dialog-backdrop fixed inset-0 z-[75] grid place-items-center bg-stone-950/60 p-4"
      role="alertdialog"
      aria-modal="true"
      aria-labelledby="resume-player-title"
      @click.self="closeResumeConfirmation"
    >
      <div class="w-full max-w-sm rounded-lg border border-stone-200 bg-white p-5 shadow-soft dark:border-stone-700 dark:bg-stone-900">
        <p class="text-xs font-black uppercase tracking-wider text-court-600 dark:text-court-300">{{ uiText('กรุณายืนยัน') }}</p>
        <h2 id="resume-player-title" class="mt-1 text-xl font-black">{{ uiText('ให้กลับมาเล่นอีกครั้ง?') }}</h2>
        <p class="mt-3 text-sm font-semibold text-stone-600 dark:text-stone-300">
          {{ resumePlayerTarget.name }} {{ uiText('จะกลับเข้าสู่รายชื่อผู้เล่น โดยยอดที่ชำระแล้วจะยังคงเดิม และคิดเฉพาะค่าใช้จ่ายที่เพิ่มขึ้น') }}
        </p>
        <p class="mt-2 text-xs font-semibold text-stone-500">{{ uiText('ระบบจะปิดสิทธิ์สุ่มไว้ก่อน กรุณาเปิดอีกครั้งเมื่อต้องการจัดลงสนาม') }}</p>
        <p v-if="resumeError" class="mt-3 rounded-lg bg-rose-50 p-3 text-sm font-bold text-rose-700 dark:bg-rose-950/30 dark:text-rose-200">{{ uiText(resumeError) }}</p>
        <div class="mt-5 grid grid-cols-2 gap-2">
          <button type="button" class="h-11 rounded-md border border-stone-200 font-black disabled:opacity-40 dark:border-stone-700" :disabled="resumeSaving" @click="closeResumeConfirmation">{{ uiText('ไม่') }}</button>
          <button type="button" class="h-11 rounded-md bg-court-600 font-black text-white disabled:opacity-40" :disabled="resumeSaving" @click="confirmResumePlayer">{{ resumeSaving ? uiText('กำลังบันทึก...') : uiText('ใช่') }}</button>
        </div>
      </div>
    </div>

    <div
      v-if="editingPlayer"
      class="match-dialog-backdrop fixed inset-0 z-50 grid place-items-end bg-stone-950/45 p-3 sm:place-items-center"
      role="dialog"
      aria-modal="true"
      :aria-label="uiText('แก้ไข')"
      @click.self="closeEditPlayer"
    >
      <div class="w-full max-w-md rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
        <div class="flex items-start justify-between gap-3">
          <div>
            <p class="text-sm font-semibold text-court-600 dark:text-court-300">{{ uiText('สมาชิก #') }}{{ editingPlayer.id }}</p>
            <h2 class="mt-1 text-xl font-black">{{ uiText('แก้ไข') }}</h2>
          </div>
          <button class="grid h-9 w-9 place-items-center rounded-md hover:bg-stone-100 dark:hover:bg-stone-800" :aria-label="uiText('ปิด')" @click="closeEditPlayer">
            <X class="h-4 w-4" />
          </button>
        </div>

        <label class="mt-4 grid gap-2 text-sm font-bold">
          {{ uiText('ชื่อสมาชิก') }}
          <input
            v-model="editingName"
            class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 text-base font-black outline-none focus:border-court-500 dark:border-stone-700 dark:bg-stone-800"
            :disabled="isSessionReadOnly || Boolean(editingPlayer.memberId)"
            :aria-label="uiText('แก้ชื่อสมาชิก')"
            @keyup.enter="saveEditPlayer"
          />
        </label>

        <label class="mt-3 grid gap-2 text-sm font-bold" :class="editingPlayer.memberId ? 'opacity-60' : ''">
          {{ uiText('ผูกสมาชิกด้วยเบอร์โทร') }}
          <input v-model="editingPhone" inputmode="tel" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" :disabled="isSessionReadOnly || Boolean(editingPlayer.memberId)" :placeholder="editingPlayer.memberId ? uiText('จัดการข้อมูลที่ระบบสมาชิก') : uiText('พิมพ์เบอร์เพื่อค้นหาตั้งแต่ตัวแรก')" @input="searchEditingMember" />
        </label>
        <select v-if="editingMemberOptions.length && !editingPlayer.memberId" v-model="editingMemberId" class="mt-2 h-11 w-full rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800" @change="selectEditingMember">
          <option value="">{{ uiText('ไม่ผูกสมาชิก') }}</option>
          <option v-for="member in editingMemberOptions" :key="member.id" :value="member.id">{{ member.phone }} · {{ member.name }}</option>
        </select>
        <p v-else-if="editingMemberId" class="mt-2 rounded-md bg-court-500/10 p-3 text-xs font-bold text-court-700 dark:text-court-300">{{ uiText('เชื่อมกับระบบสมาชิกแล้ว ชื่อและเบอร์โทรต้องแก้ไขจากระบบสมาชิกเท่านั้น') }}</p>
        <label v-if="!editingPlayer.memberId" class="mt-3 grid gap-2 text-sm font-bold">{{ uiText('ประเภทสมาชิก') }}<select v-model="editingMemberTypeId" class="h-11 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800"><option v-for="type in (state.memberTypes || []).filter(type => type.active || type.id === editingMemberTypeId)" :key="type.id" :value="type.id">{{ memberTypeText(type.name) }}</option></select></label>

        <div class="mt-4 grid gap-2 sm:grid-cols-2">
          <button v-if="!editingPlayer.memberId" class="inline-flex h-11 items-center justify-center gap-2 rounded-md bg-court-500 px-4 text-sm font-bold text-white disabled:cursor-not-allowed disabled:opacity-45" :disabled="isSessionReadOnly" @click="saveEditPlayer">
            <Save class="h-4 w-4" />
            {{ uiText('บันทึกชื่อ') }}
          </button>
          <button
            class="inline-flex h-11 items-center justify-center gap-2 rounded-md border border-rose-200 bg-rose-50 px-4 text-sm font-bold text-rose-700 disabled:cursor-not-allowed disabled:opacity-45 dark:border-rose-900/60 dark:bg-rose-950/20 dark:text-rose-300"
            :class="editingPlayer.memberId ? 'sm:col-span-2' : ''"
            :disabled="isSessionReadOnly || deleteBlockReasons.length > 0"
            @click="deleteEditPlayer"
          >
            <Trash2 class="h-4 w-4" />
            {{ uiText('ลบชื่อ') }}
          </button>
        </div>
        <p v-if="deleteBlockReasons.length" class="mt-3 rounded-md bg-amber-50 p-3 text-sm font-bold text-amber-800 dark:bg-amber-950/30 dark:text-amber-300">
          {{ uiText('ลบไม่ได้:') }} {{ deleteBlockReasons.map(uiText).join(', ') }}
        </p>
      </div>
    </div>
    <div v-if="showCreateMember" class="match-dialog-backdrop fixed inset-0 z-[60] grid place-items-center bg-black/50 p-3" @click.self="showCreateMember=false">
      <form class="w-full max-w-md rounded-lg bg-white p-4 dark:bg-stone-900" @submit.prevent="createAndSelectMember">
        <h2 class="text-xl font-black">{{ uiText('เพิ่มสมาชิกใหม่') }}</h2>
        <div class="mt-3 grid gap-3">
          <input v-model="newMemberName" required :aria-label="uiText('ชื่อสมาชิกใหม่')" :placeholder="uiText('ชื่อ')" class="h-11 rounded-md border bg-transparent px-3" />
          <p class="rounded-md bg-amber-50 px-3 py-2 text-sm font-bold text-amber-800 dark:bg-amber-950/30 dark:text-amber-300">{{ uiText('** ชื่อซ้ำจะมีผลตอนเรียกชื่อ') }}</p>
          <div class="grid gap-1">
            <input v-model="newMemberPhone" required inputmode="tel" autocomplete="tel" :aria-label="uiText('เบอร์โทรสมาชิกใหม่')" :placeholder="uiText('เบอร์โทร 10 หลัก')" class="h-11 rounded-md border bg-transparent px-3" />
            <p class="text-xs font-semibold" :class="newMemberPhoneDigits.length > 0 && newMemberPhoneDigits.length !== 10 ? 'text-red-600' : 'text-stone-500'">{{ uiText('กรอกเบอร์โทรให้ครบ 10 หลัก') }}</p>
          </div>
          <div class="relative">
            <select v-model="newMemberType" :aria-label="uiText('ประเภทสมาชิก')" class="h-11 w-full appearance-none rounded-md border bg-transparent px-3 pr-10">
              <option v-for="type in (state.memberTypes || []).filter(type => type.active)" :key="type.id" :value="type.id">{{ memberTypeText(type.name) }}</option>
            </select>
            <ArrowDown class="pointer-events-none absolute right-3 top-1/2 h-4 w-4 -translate-y-1/2 text-stone-500" aria-hidden="true" />
          </div>
          <p v-if="createMemberError" class="rounded-md bg-red-50 p-3 text-sm font-bold text-red-700 dark:bg-red-950/40 dark:text-red-200">{{ uiText(createMemberError) }}</p>
          <div class="grid grid-cols-2 gap-2">
            <button type="button" class="h-11 rounded-md border" :disabled="createMemberSaving" @click="showCreateMember=false">{{ uiText('ยกเลิก') }}</button>
            <button class="h-11 rounded-md bg-court-500 font-black text-white disabled:cursor-not-allowed disabled:opacity-45" :disabled="!canSubmitNewMember">{{ createMemberSaving ? uiText('กำลังเพิ่ม...') : uiText('เพิ่มสมาชิก') }}</button>
          </div>
        </div>
      </form>
    </div>
  </section>
</template>

<style scoped>
.match-member-list { container-type:inline-size }
html:not(.dark) .match-member-list { border-color:#b9c9c0 !important }
.roster-line { display:grid; grid-template-columns:minmax(0,1fr) 4rem 4rem 6rem minmax(19rem,36%); align-items:center; gap:.6rem; padding:8px 14px; font-size:14px; font-variant-numeric:tabular-nums }
.roster-head { font-size:12px; padding-block:11px; padding-left:14px }
.roster-head span:first-child { padding-left:38px }
.disclose { display:grid; place-items:center; flex:none; width:32px; height:36px; color:var(--lm-ink); border-radius:6px }
.disclose:hover,.disclose[aria-expanded=true],.roster-detail { background:var(--lm-bg-soft,#eef4f0) }
.disclose[aria-expanded=true] svg { transform:rotate(90deg) }
.roster-detail { display:flex; flex-wrap:wrap; align-items:center; gap:8px 16px; padding:10px 16px; font-size:13px; overflow-wrap:anywhere }
.roster-line [data-testid=player-actions] { gap:5px }
@container (max-width: 820px) {
 .roster-line { grid-template-columns:minmax(0,1fr) 12% 12% 23%; gap:4px; padding:6px 8px; font-size:13px }
 .roster-head { font-size:12px }
 .roster-head span:last-child { display:none }
 .roster-line [data-testid=player-actions] { grid-column:1/-1; margin-top:-3px; }
 .roster-line [data-testid=player-actions] button { min-height:36px; height:auto }
}
</style>
