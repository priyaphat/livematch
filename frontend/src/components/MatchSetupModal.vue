<script setup>
import { useLineupDialog } from './useLineupDialog'
import { courtText, uiText, t } from '../i18n'
import { computed, ref, watch } from 'vue'
import { Plus, Search, X } from '@lucide/vue'
import { useWaitClock, waitMinutes } from '../waitTime'

const overlay = useLineupDialog()
const props = defineProps([
  'state',
  'forms',
  'ui',
  'couponGroups',
  'levelLabel',
  'playerName',
  'addCouple',
  'removeCouple',
  'updatePlayerRandomStatus',
  'isSessionReadOnly'
])

const coupleAQuery = ref('')
const coupleBQuery = ref('')
const openCoupleSelect = ref('')
const waitClock = useWaitClock()

function playerLabel(player) {
  if (!player) return ''
  if (!props.state.settings?.showWaitTimePairing) return player.name
  const minutes = waitMinutes(player.waitStartedAt, waitClock.value)
  return minutes === null ? player.name : `${player.name} · ${minutes}${t(' นาที', ' min')}`
}

const activePlayers = computed(() => props.state.players.filter((player) => player.active))
const couponFiltered = computed(() => {
  const keyword = (props.forms.couponSearch || '').trim().toLocaleLowerCase('th-TH')
  return props.couponGroups
    .filter((group) => (
      !keyword || group.name.toLocaleLowerCase('th-TH').includes(keyword) || group.ids.join('/').includes(keyword)
    ))
    .sort((a, b) => Math.min(...a.ids) - Math.min(...b.ids))
})
const couponPages = computed(() => Math.max(1, Math.ceil(couponFiltered.value.length / props.forms.couponPageSize)))
const pagedCouponGroups = computed(() => {
  const page = props.forms.couponPage || 1
  const pageSize = props.forms.couponPageSize || 8
  const start = (page - 1) * pageSize
  return couponFiltered.value.slice(start, start + pageSize)
})

watch(() => props.forms.couponSearch, () => {
  props.forms.couponPage = 1
})

watch(
  () => props.ui.showCouponModal,
  (showCoupon, oldShowCoupon) => {
    if (showCoupon && !oldShowCoupon) props.forms.couponPage = 1
  },
  { immediate: true }
)

function optionLabel(player) {
  return player ? `${player.id}. ${player.name}` : ''
}

function selectedPlayer(id) {
  return activePlayers.value.find((player) => player.id === Number(id))
}

function isLibero(id) {
  return Boolean(selectedPlayer(id)?.libero)
}

function liberoScheduleLabel(id) {
  if (!isLibero(id)) return ''
  const hasPlayer = (match) => [match.a1, match.a2, match.b1, match.b2].map(Number).includes(Number(id))
  const pendingCount = (props.state.pending || []).filter(hasPlayer).length
  const queueCount = (props.state.queue || []).filter(hasPlayer).length
  const liveMatch = (props.state.live || []).find(hasPlayer)
  const parts = []
  if (liveMatch) parts.push(liveMatch.court && liveMatch.court !== '-' ? `${t('กำลังแข่ง ', 'Playing on ')}${courtText(liveMatch.court)}` : uiText('กำลังแข่ง'))
  if (pendingCount) parts.push(`Pending ${pendingCount}`)
  if (queueCount) parts.push(`${t('รอคิว ', 'Queued: ')}${queueCount}`)
  return parts.join(' · ')
}

watch(
  () => props.ui.showCoupleModal,
  (showCouple, oldShowCouple) => {
    if (showCouple && !oldShowCouple) {
      props.forms.coupleAId = ''
      props.forms.coupleBId = ''
      coupleAQuery.value = ''
      coupleBQuery.value = ''
      openCoupleSelect.value = ''
    }
  },
  { immediate: true }
)

function filteredCouplePlayers(query, otherSelectedId) {
  const keyword = (query || '').trim().toLocaleLowerCase('th-TH')
  return activePlayers.value
    .filter((player) => player.id !== Number(otherSelectedId))
    .filter((player) => !keyword || player.name.toLocaleLowerCase('th-TH').includes(keyword) || String(player.id).includes(keyword))
}

function updateCoupleInput(slot, value) {
  if (props.isSessionReadOnly) return
  if (slot === 'a') {
    coupleAQuery.value = value
    if (optionLabel(selectedPlayer(props.forms.coupleAId)) !== value) props.forms.coupleAId = ''
  } else {
    coupleBQuery.value = value
    if (optionLabel(selectedPlayer(props.forms.coupleBId)) !== value) props.forms.coupleBId = ''
  }
}

function selectCouplePlayer(slot, player) {
  if (props.isSessionReadOnly) return
  if (slot === 'a') {
    props.forms.coupleAId = player.id
    coupleAQuery.value = optionLabel(player)
  } else {
    props.forms.coupleBId = player.id
    coupleBQuery.value = optionLabel(player)
  }
  openCoupleSelect.value = ''
}

async function submitCouple() {
  if (props.isSessionReadOnly) return
  await props.addCouple()
  if (!props.forms.coupleAId && !props.forms.coupleBId) {
    coupleAQuery.value = ''
    coupleBQuery.value = ''
  }
}

function closeModal() {
  props.ui.showCouponModal = false
  props.ui.showCoupleModal = false
}

function groupValue(group) {
  return group.coupon ? group.level : 'not-ready'
}

function changeGroupStatus(group, event) {
  if (props.isSessionReadOnly) return
  const level = event.target.value
  // One player update also synchronizes their partner on the server and in local state.
  props.updatePlayerRandomStatus(group.ids[0], level)
}
</script>

<template>
  <div ref="overlay" class="lineup-overlay match-dialog-backdrop fixed inset-0 z-40 grid place-items-end bg-black/40 p-3 sm:place-items-center">
    <div role="dialog" aria-modal="true" aria-labelledby="setup-heading" class="lineup-panel rounded-lg bg-white shadow-soft dark:bg-stone-900">
      <header class="flex items-center justify-between gap-2">
        <h2 id="setup-heading" class="text-lg font-bold">{{ ui.showCouponModal ? uiText('คูปองระดับมือ / สิทธิ์สุ่ม') : uiText('จับคู่') }}</h2>
        <button
          class="grid h-9 w-9 place-items-center rounded-md border border-stone-200 dark:border-stone-700"
          :aria-label="uiText('ปิด modal')"
          @click="closeModal"
        >
          <X class="h-4 w-4" />
        </button>
      </header>

      <div v-if="ui.showCouponModal" class="lineup-content">
        <p class="mb-3 text-sm">{{ t('เปลี่ยนระดับได้ทันที คู่ที่จับไว้จะเปลี่ยนพร้อมกัน', 'Changes apply immediately to both partners.') }}</p>
        <label class="flex h-11 items-center gap-2 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800">
          <Search class="h-4 w-4 text-court-600" />
          <input v-model="forms.couponSearch" class="min-w-0 flex-1 bg-transparent outline-none" :placeholder="uiText('ค้นหาชื่อหรือเลขสมาชิก')" />
        </label>

        <div
          v-for="group in pagedCouponGroups"
          :key="group.ids.join('-')"
          class="pass-row grid grid-cols-[auto_1fr_auto] items-center gap-3"
        >
          <span class="font-bold">{{ group.ids.join('/') }}</span>
          <span class="flex min-w-0 flex-wrap items-center gap-1.5">
            <template v-for="(id, index) in group.ids" :key="id">
              <span v-if="index" class="font-bold text-stone-400">+</span>
              <span class="truncate">{{ playerLabel(selectedPlayer(id)) }}</span>
              <span v-if="isLibero(id)" class="shrink-0 rounded bg-sky-100 px-1.5 py-0.5 text-[11px] font-black text-sky-700 dark:bg-sky-900/50 dark:text-sky-200">{{ uiText('ริโบโร่') }}</span>
              <span v-if="liberoScheduleLabel(id)" class="text-[11px] font-bold text-sky-700 dark:text-sky-300">{{ liberoScheduleLabel(id) }}</span>
            </template>
          </span>
          <select
            class="h-10 rounded-md border border-stone-200 bg-white px-2 text-sm font-semibold dark:border-stone-700 dark:bg-stone-900"
            :value="groupValue(group)"
            :disabled="isSessionReadOnly"
            @change="changeGroupStatus(group, $event)"
          >
            <option value="not-ready">{{ uiText('ยังไม่พร้อม') }}</option>
            <option v-for="level in state.settings.levels" :key="level" :value="level">
              {{ levelLabel(level) }}
            </option>
          </select>
        </div>

        <p v-if="!pagedCouponGroups.length" class="rounded-md bg-paper-100 p-4 text-sm font-semibold text-stone-500 dark:bg-stone-800 dark:text-stone-400">
          {{ uiText('ไม่พบสมาชิกว่างให้เลือก') }}
        </p>


      </div>

      <div v-else class="lineup-content space-y-3">
        <div class="grid items-start gap-3 rounded-md bg-paper-100 p-3 dark:bg-stone-800 sm:grid-cols-2">
          <div>
            <p class="mb-2 text-sm font-bold">{{ t('ผู้เล่นคนที่ 1', 'Player 1') }}</p>
            <input
              :value="coupleAQuery"
              class="h-11 w-full rounded-md border border-stone-200 bg-white px-3 font-semibold outline-none transition focus:border-court-500 focus:ring-2 focus:ring-court-500/20 dark:border-stone-700 dark:bg-stone-900"
              :placeholder="uiText('เลือกสมาชิกคนที่ 1')"
              autocomplete="off"
              :disabled="isSessionReadOnly"
              @focus="openCoupleSelect = 'a'"
              @input="updateCoupleInput('a', $event.target.value); openCoupleSelect = 'a'"
              @blur="setTimeout(() => { openCoupleSelect = '' }, 120)"
            />
            <div v-if="openCoupleSelect === 'a'" data-testid="couple-a-options" class="mt-2 max-h-72 overflow-y-auto rounded-md border border-stone-200 bg-white p-1 shadow-soft dark:border-stone-700 dark:bg-stone-900">
              <button
                v-for="player in filteredCouplePlayers(coupleAQuery, forms.coupleBId)"
                :key="player.id"
                type="button"
                class="flex w-full items-center justify-between rounded-md px-3 py-2 text-left text-sm font-semibold hover:bg-paper-100 dark:hover:bg-stone-800"
                @mousedown.prevent="selectCouplePlayer('a', player)"
              >
                <span class="flex min-w-0 items-center gap-1.5"><span class="truncate">{{ playerLabel(player) }}</span><span v-if="player.libero" class="shrink-0 rounded bg-sky-100 px-1.5 py-0.5 text-[11px] font-black text-sky-700 dark:bg-sky-900/50 dark:text-sky-200">{{ uiText('ริโบโร่') }}</span></span>
                <span class="text-xs text-stone-500">#{{ player.id }}</span>
              </button>
              <p v-if="!filteredCouplePlayers(coupleAQuery, forms.coupleBId).length" class="px-3 py-2 text-sm font-semibold text-stone-500">{{ uiText('ไม่พบสมาชิก') }}</p>
            </div>
          </div>

          <div>
            <p class="mb-2 text-sm font-bold">{{ t('ผู้เล่นคนที่ 2', 'Player 2') }}</p>
            <input
              :value="coupleBQuery"
              class="h-11 w-full rounded-md border border-stone-200 bg-white px-3 font-semibold outline-none transition focus:border-court-500 focus:ring-2 focus:ring-court-500/20 dark:border-stone-700 dark:bg-stone-900"
              :placeholder="uiText('เลือกสมาชิกคนที่ 2')"
              autocomplete="off"
              :disabled="isSessionReadOnly"
              @focus="openCoupleSelect = 'b'"
              @input="updateCoupleInput('b', $event.target.value); openCoupleSelect = 'b'"
              @blur="setTimeout(() => { openCoupleSelect = '' }, 120)"
            />
            <div v-if="openCoupleSelect === 'b'" data-testid="couple-b-options" class="mt-2 max-h-72 overflow-y-auto rounded-md border border-stone-200 bg-white p-1 shadow-soft dark:border-stone-700 dark:bg-stone-900">
              <button
                v-for="player in filteredCouplePlayers(coupleBQuery, forms.coupleAId)"
                :key="player.id"
                type="button"
                class="flex w-full items-center justify-between rounded-md px-3 py-2 text-left text-sm font-semibold hover:bg-paper-100 dark:hover:bg-stone-800"
                @mousedown.prevent="selectCouplePlayer('b', player)"
              >
                <span class="flex min-w-0 items-center gap-1.5"><span class="truncate">{{ playerLabel(player) }}</span><span v-if="player.libero" class="shrink-0 rounded bg-sky-100 px-1.5 py-0.5 text-[11px] font-black text-sky-700 dark:bg-sky-900/50 dark:text-sky-200">{{ uiText('ริโบโร่') }}</span></span>
                <span class="text-xs text-stone-500">#{{ player.id }}</span>
              </button>
              <p v-if="!filteredCouplePlayers(coupleBQuery, forms.coupleAId).length" class="px-3 py-2 text-sm font-semibold text-stone-500">{{ uiText('ไม่พบสมาชิก') }}</p>
            </div>
          </div>


        </div>

        <h3 class="text-sm font-bold">{{ t('คู่ที่จับไว้', 'Saved pairs') }} · {{ state.couples.length }}</h3>
        <div
          v-for="couple in state.couples"
          :key="couple.id"
          class="flex items-center justify-between rounded-md bg-paper-100 p-3 dark:bg-stone-800"
        >
          <span class="flex min-w-0 flex-wrap items-center gap-1.5">
            <span>{{ playerLabel(selectedPlayer(couple.a)) }}</span><span v-if="isLibero(couple.a)" class="rounded bg-sky-100 px-1.5 py-0.5 text-[11px] font-black text-sky-700 dark:bg-sky-900/50 dark:text-sky-200">{{ uiText('ริโบโร่') }}</span>
            <span class="font-bold text-stone-400">+</span>
            <span>{{ playerLabel(selectedPlayer(couple.b)) }}</span><span v-if="isLibero(couple.b)" class="rounded bg-sky-100 px-1.5 py-0.5 text-[11px] font-black text-sky-700 dark:bg-sky-900/50 dark:text-sky-200">{{ uiText('ริโบโร่') }}</span>
          </span>
          <button class="grid h-9 w-9 place-items-center rounded-md border border-stone-200 disabled:cursor-not-allowed disabled:opacity-45 dark:border-stone-700" :disabled="isSessionReadOnly" :aria-label="uiText('ลบคู่')" @click="removeCouple(couple.id)">
            <X class="h-4 w-4" />
          </button>
        </div>

        <p v-if="!state.couples.length" class="rounded-md bg-paper-100 p-4 text-sm font-semibold text-stone-500 dark:bg-stone-800 dark:text-stone-400">
          {{ uiText('ยังไม่มีคู่จับ') }}
        </p>
      </div>
      <footer v-if="ui.showCouponModal">
        <div class="flex items-center justify-between gap-3 text-sm">
          <button class="h-9 rounded-md border border-stone-200 px-3 font-bold disabled:opacity-40 dark:border-stone-700" :disabled="forms.couponPage <= 1" @click="forms.couponPage--">{{ uiText('ก่อนหน้า') }}</button>
          <span class="font-bold">{{ uiText('หน้า') }} {{ forms.couponPage }} / {{ couponPages }}</span>
          <button class="h-9 rounded-md border border-stone-200 px-3 font-bold disabled:opacity-40 dark:border-stone-700" :disabled="forms.couponPage >= couponPages" @click="forms.couponPage++">{{ uiText('ถัดไป') }}</button>
        </div>
      </footer>
      <footer v-else class="grid grid-cols-2 gap-3">
        <button type="button" class="rounded-md border border-stone-300 dark:border-stone-600" @click="closeModal">{{ uiText('ปิด') }}</button>
        <button class="inline-flex h-11 items-center justify-center gap-2 rounded-md bg-court-500 px-4 font-semibold text-white disabled:cursor-not-allowed disabled:opacity-45" :disabled="isSessionReadOnly" @click="submitCouple">
            <Plus class="h-4 w-4" />
            {{ uiText('สร้างคู่') }}
          </button>
      </footer>
    </div>
  </div>
</template>

<style scoped src="./lineupDialog.css"></style>
