<script setup>
import { useLineupDialog } from './useLineupDialog'
import { levelText, courtText, uiText, t } from '../i18n'
import { computed, reactive, ref } from 'vue'
import { Check, Users, X } from '@lucide/vue'
import { useWaitClock, waitMinutes } from '../waitTime'

const overlay = useLineupDialog()
const props = defineProps({
  state: { type: Object, required: true },
  players: { type: Array, default: () => [] },
  createManualMatch: { type: Function, required: true },
  isSessionReadOnly: { type: Boolean, default: false }
})

const emit = defineEmits(['close'])
const selected = reactive({ a1: '', a2: '', b1: '', b2: '' })
const matchFormat = ref('singles')
const level = ref(props.state.settings.levels?.[0] || '')
const submitting = ref(false)
const error = ref('')
const waitClock = useWaitClock()
const slots = ['a1', 'a2', 'b1', 'b2']

const selectedIds = computed(() => slots.map((slot) => Number(selected[slot])).filter(Boolean))
const canSubmit = computed(() => Boolean(selected.a1) && Boolean(selected.b1) && (matchFormat.value === 'singles' || Boolean(selected.a2) && Boolean(selected.b2)) && new Set(selectedIds.value).size === selectedIds.value.length && Boolean(level.value) && !props.isSessionReadOnly && !submitting.value)

function setMatchFormat(format) {
  matchFormat.value = format
  if (format === 'singles') {
    selected.a2 = ''
    selected.b2 = ''
  }
}

function optionsFor(slot) {
  const current = Number(selected[slot])
  const usedElsewhere = new Set(slots.filter((item) => item !== slot).map((item) => Number(selected[item])).filter(Boolean))
  return props.players
    .filter((player) => player.id === current || !usedElsewhere.has(player.id))
    .sort((a, b) => a.id - b.id)
}

function optionLabel(player) {
  const couponLabel = player.coupon ? ` · ${levelText(player.level) || '-'}` : ''
  const hasPlayer = (match) => [match.a1, match.a2, match.b1, match.b2].map(Number).includes(Number(player.id))
  const liveMatch = (props.state.live || []).find(hasPlayer)
  const pendingCount = (props.state.pending || []).filter(hasPlayer).length
  const queueCount = (props.state.queue || []).filter(hasPlayer).length
  const liberoStatuses = []
  if (liveMatch) liberoStatuses.push(liveMatch.court && liveMatch.court !== '-' ? `${t('กำลังแข่ง ', 'Playing on ')}${courtText(liveMatch.court)}` : uiText('กำลังแข่ง'))
  if (pendingCount) liberoStatuses.push(`Pending ${pendingCount}`)
  if (queueCount) liberoStatuses.push(`${t('รอคิว ', 'Queued: ')}${queueCount}`)
  const liberoLabel = player.libero ? `${t(' · ริโบโร่', ' · Libero')}${liberoStatuses.length ? ` · ${liberoStatuses.join(' · ')}` : ''}` : ''
  const minutes = props.state.settings?.showWaitTimePairing ? waitMinutes(player.waitStartedAt, waitClock.value) : null
  const waitLabel = minutes === null ? '' : ` · ${minutes}${t(' นาที', ' min')}`
  return `#${player.id} ${player.name}${liberoLabel}${waitLabel}${couponLabel} · ${player.games || 0} ${t('เกม', player.games === 1 ? 'game' : 'games')}`
}

async function submit() {
  if (!canSubmit.value) return
  error.value = ''
  submitting.value = true
  try {
    await props.createManualMatch({
      a1: Number(selected.a1),
      a2: Number(selected.a2),
      b1: Number(selected.b1),
      b2: Number(selected.b2),
      level: level.value
    })
    emit('close')
  } catch (submitError) {
    error.value = submitError?.message || 'สร้างทีมไม่สำเร็จ'
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div ref="overlay" class="lineup-overlay match-dialog-backdrop fixed inset-0 z-50 grid place-items-end bg-black/45 p-3 sm:place-items-center" @click.self="emit('close')">
    <section role="dialog" aria-modal="true" :aria-label="uiText('สร้างทีมแบบอิสระ')" class="lineup-panel w-full max-w-2xl overflow-hidden rounded-xl border border-stone-200 bg-white shadow-xl dark:border-stone-700 dark:bg-stone-900">
      <header class="flex items-start justify-between gap-3 border-b border-stone-200 px-4 py-4 dark:border-stone-700 sm:px-5">
        <div>
          <div class="flex items-center gap-2 text-court-700 dark:text-court-300">
            <Users class="h-5 w-5" />
            <p class="text-sm font-black">{{ uiText('จัดทีมด้วยตัวเอง') }}</p>
          </div>
          <h2 class="mt-1 text-xl font-black">{{ uiText('สร้างทีมแบบอิสระ') }}</h2>
          <p class="mt-1 text-sm font-semibold text-stone-500 dark:text-stone-400">{{ uiText('เลือกการแข่งขันแบบ 1 ต่อ 1 หรือ 2 ต่อ 2 เท่านั้น') }}</p>
        </div>
        <button class="grid h-10 w-10 shrink-0 place-items-center rounded-md border border-stone-200 dark:border-stone-700" :aria-label="uiText('ปิด')" @click="emit('close')">
          <X class="h-4 w-4" />
        </button>
      </header>

      <form @submit.prevent="submit">
        <div class="lineup-content grid gap-4">
        <div class="grid grid-cols-2 overflow-hidden rounded-lg border border-stone-200 dark:border-stone-700" :aria-label="uiText('รูปแบบการแข่งขัน')">
          <button type="button" class="h-11 border-r border-stone-200 text-sm font-black transition dark:border-stone-700" :class="matchFormat === 'singles' ? 'bg-court-600 text-white' : 'bg-paper-50 text-stone-600 dark:bg-stone-800 dark:text-stone-300'" @click="setMatchFormat('singles')">{{ uiText('1 ต่อ 1') }}</button>
          <button type="button" class="h-11 text-sm font-black transition" :class="matchFormat === 'doubles' ? 'bg-court-600 text-white' : 'bg-paper-50 text-stone-600 dark:bg-stone-800 dark:text-stone-300'" @click="setMatchFormat('doubles')">{{ uiText('2 ต่อ 2') }}</button>
        </div>
        <div class="grid gap-3 sm:grid-cols-2">
          <fieldset class="grid gap-3 rounded-lg border border-court-200 bg-court-50/60 p-3 dark:border-court-900/60 dark:bg-court-950/20">
            <legend class="px-1 text-sm font-black text-court-700 dark:text-court-300">{{ uiText('ทีม A') }}</legend>
            <label class="grid gap-1.5 text-sm font-bold">
              <span>A1</span>
              <select v-model="selected.a1" class="h-11 w-full rounded-md border border-stone-300 bg-white px-3 font-semibold outline-none focus:border-court-500 focus:ring-2 focus:ring-court-500/20 dark:border-stone-700 dark:bg-stone-950">
                <option value="">{{ uiText('เลือกผู้เล่น A1') }}</option>
                <option v-for="player in optionsFor('a1')" :key="player.id" :value="player.id">{{ optionLabel(player) }}</option>
              </select>
            </label>
            <label v-if="matchFormat === 'doubles'" class="grid gap-1.5 text-sm font-bold">
              <span>A2</span>
              <select v-model="selected.a2" class="h-11 w-full rounded-md border border-stone-300 bg-white px-3 font-semibold outline-none focus:border-court-500 focus:ring-2 focus:ring-court-500/20 dark:border-stone-700 dark:bg-stone-950">
                <option value="">{{ uiText('เลือกผู้เล่น A2') }}</option>
                <option v-for="player in optionsFor('a2')" :key="player.id" :value="player.id">{{ optionLabel(player) }}</option>
              </select>
            </label>
          </fieldset>

          <fieldset class="grid gap-3 rounded-lg border border-sky-200 bg-sky-50/60 p-3 dark:border-sky-900/60 dark:bg-sky-950/20">
            <legend class="px-1 text-sm font-black text-sky-700 dark:text-sky-300">{{ uiText('ทีม B') }}</legend>
            <label class="grid gap-1.5 text-sm font-bold">
              <span>B1</span>
              <select v-model="selected.b1" class="h-11 w-full rounded-md border border-stone-300 bg-white px-3 font-semibold outline-none focus:border-sky-500 focus:ring-2 focus:ring-sky-500/20 dark:border-stone-700 dark:bg-stone-950">
                <option value="">{{ uiText('เลือกผู้เล่น B1') }}</option>
                <option v-for="player in optionsFor('b1')" :key="player.id" :value="player.id">{{ optionLabel(player) }}</option>
              </select>
            </label>
            <label v-if="matchFormat === 'doubles'" class="grid gap-1.5 text-sm font-bold">
              <span>B2</span>
              <select v-model="selected.b2" class="h-11 w-full rounded-md border border-stone-300 bg-white px-3 font-semibold outline-none focus:border-sky-500 focus:ring-2 focus:ring-sky-500/20 dark:border-stone-700 dark:bg-stone-950">
                <option value="">{{ uiText('เลือกผู้เล่น B2') }}</option>
                <option v-for="player in optionsFor('b2')" :key="player.id" :value="player.id">{{ optionLabel(player) }}</option>
              </select>
            </label>
          </fieldset>
        </div>

        <label class="grid gap-1.5 text-sm font-bold">
          <span>{{ uiText('ระดับมือของเกม') }}</span>
          <select v-model="level" class="h-11 rounded-md border border-stone-300 bg-white px-3 font-semibold outline-none focus:border-court-500 focus:ring-2 focus:ring-court-500/20 dark:border-stone-700 dark:bg-stone-950">
            <option v-for="item in state.settings.levels" :key="item" :value="item">{{ levelText(item) }}</option>
          </select>
        </label>

        <p class="rounded-md bg-stone-100 px-3 py-2 text-xs font-semibold text-stone-600 dark:bg-stone-800 dark:text-stone-300">{{ uiText('ผู้เล่นที่จ่ายแล้วหรืออยู่ในคิวจะไม่แสดง · ริโบโร่ที่กำลังแข่งยังเลือกเตรียมเกมถัดไปได้ แต่เริ่มเกมซ้อนไม่ได้ · คู่ที่กำหนดไว้ต้องเลือกมาด้วยกันและอยู่ทีมเดียวกัน') }}</p>
        <p v-if="players.length < 2" class="text-sm font-bold text-amber-700 dark:text-amber-300">{{ uiText('ต้องมีผู้เล่นว่างอย่างน้อย 2 คน') }}</p>
        <p v-if="error" class="text-sm font-bold text-red-600 dark:text-red-400">{{ uiText(error) }}</p>

        </div>
        <footer class="grid grid-cols-2 gap-2 border-t border-stone-200 pt-4 dark:border-stone-700">
          <button type="button" class="h-11 rounded-md border border-stone-300 font-bold dark:border-stone-700" @click="emit('close')">{{ uiText('กลับ') }}</button>
          <button type="submit" class="inline-flex h-11 items-center justify-center gap-2 rounded-md bg-court-500 font-bold text-white disabled:cursor-not-allowed disabled:opacity-45" :disabled="!canSubmit">
            <Check class="h-4 w-4" />
            {{ submitting ? uiText('กำลังสร้าง...') : uiText('สร้างทีม') }}
          </button>
        </footer>
      </form>
    </section>
  </div>
</template>

<style scoped src="./lineupDialog.css"></style>
