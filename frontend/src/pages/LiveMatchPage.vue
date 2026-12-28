<script setup>
import { uiText, t } from '../i18n'
import { Check, ClipboardList, Plus, Shuffle, Users, X } from '@lucide/vue'
import { useWaitClock, waitMinutes } from '../waitTime'

const props = defineProps([
  'state',
  'ui',
  'matchLevelLabel',
  'randomMatch',
  'confirmPendingMatch',
  'cancelPendingMatch',
  'playerName',
  'isSessionReadOnly'
])
const waitClock = useWaitClock()
const playerLabel = (id) => {
  const name = props.playerName(id)
  if (!props.state.settings?.showWaitTimePairing) return name
  const player = props.state.players.find((item) => item.id === Number(id))
  const minutes = waitMinutes(player?.waitStartedAt, waitClock.value)
  return minutes === null ? name : `${name} · ${minutes}${t(' นาที', ' min')}`
}
const playerById = (id) => (props.state.players || []).find((item) => item.id === Number(id))
const teamPlayerIds = (match, side) => (side === 'A' ? [match.a1, match.a2] : [match.b1, match.b2]).filter((id) => Number(id) > 0)
</script>

<template>
  <section class="match-page match-page-live-match grid gap-4">
    <header class="match-page-heading">
      <div><p class="match-section-kicker">{{ state.session?.name || 'Session' }}</p><h1>{{ uiText('จัดคู่แข่งขัน') }}</h1><p class="match-heading-detail">{{ state.pending.length }} {{ uiText('คู่รอยืนยัน · จัดทีมและสุ่มคู่ก่อนลงคิว') }}</p></div>
      <div class="match-heading-actions">
      <button class="inline-flex h-11 items-center gap-2 rounded-md border border-stone-200 bg-white px-4 font-semibold disabled:cursor-not-allowed disabled:opacity-45 dark:border-stone-700 dark:bg-stone-900" :disabled="isSessionReadOnly" @click="ui.showManualTeamModal = true">
        <Plus class="h-4 w-4" />
        {{ uiText('สร้างทีม') }}
      </button>
      <button class="inline-flex h-11 items-center gap-2 rounded-md border border-stone-200 bg-white px-4 font-semibold disabled:cursor-not-allowed disabled:opacity-45 dark:border-stone-700 dark:bg-stone-900" :disabled="isSessionReadOnly" @click="ui.showCoupleModal = true">
        <Users class="h-4 w-4" />
        {{ uiText('จับคู่') }}
      </button>
      <button class="inline-flex h-11 items-center gap-2 rounded-md border border-stone-200 bg-white px-4 font-semibold disabled:cursor-not-allowed disabled:opacity-45 dark:border-stone-700 dark:bg-stone-900" :disabled="isSessionReadOnly" @click="ui.showCouponModal = true">
        <ClipboardList class="h-4 w-4" />
        {{ uiText('คูปองระดับมือ') }}
      </button>
      <button class="inline-flex h-11 items-center gap-2 rounded-md bg-court-500 px-4 font-semibold text-white disabled:cursor-not-allowed disabled:opacity-45" :disabled="isSessionReadOnly" @click="randomMatch">
        <Shuffle class="h-4 w-4" />
        {{ t('สุ่มคู่', 'Random') }}
      </button>
      </div>
    </header>

    <div v-if="!state.pending.length" class="lm-empty text-center">
      <p class="font-black">{{ uiText('ยังไม่มีคู่ที่รอยืนยัน') }}</p>
      <p class="mt-1 text-sm font-semibold text-stone-500 dark:text-stone-400">{{ uiText('เลือกสิทธิ์สุ่มแล้วกดสุ่มคู่เพื่อสร้างคู่ก่อนส่งไปรอคิว') }}</p>
    </div>

    <div class="grid gap-3">
      <article v-for="match in state.pending" :key="match.id" class="match-pair-card rounded-lg border border-stone-200 bg-white p-4 shadow-soft dark:border-stone-700 dark:bg-stone-900">
        <div class="grid gap-4">
          <div class="match-card-meta">
            <p class="font-semibold">{{ uiText('ระดับ') }} {{ matchLevelLabel(match) }}</p>
            <span class="match-status-label">{{ uiText('รอยืนยันคู่') }}</span>
          </div>
          <div class="match-team-grid">
            <div class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
              <p class="text-xs font-black text-stone-500 dark:text-stone-400">{{ uiText('ทีม A') }}</p>
              <p class="mt-1 flex flex-wrap items-center gap-1.5 font-black"><template v-for="(id, index) in teamPlayerIds(match, 'A')" :key="`a-${id}`"><span v-if="index">+</span><span>{{ playerLabel(id) }}</span><span v-if="playerById(id)?.libero" class="rounded bg-sky-100 px-1.5 py-0.5 text-[11px] font-black text-sky-700 dark:bg-sky-900/50 dark:text-sky-200">{{ uiText('ริโบโร่') }}</span></template></p>
            </div>
            <div class="rounded-md bg-paper-100 p-3 dark:bg-stone-800">
              <p class="text-xs font-black text-stone-500 dark:text-stone-400">{{ uiText('ทีม B') }}</p>
              <p class="mt-1 flex flex-wrap items-center gap-1.5 font-black"><template v-for="(id, index) in teamPlayerIds(match, 'B')" :key="`b-${id}`"><span v-if="index">+</span><span>{{ playerLabel(id) }}</span><span v-if="playerById(id)?.libero" class="rounded bg-sky-100 px-1.5 py-0.5 text-[11px] font-black text-sky-700 dark:bg-sky-900/50 dark:text-sky-200">{{ uiText('ริโบโร่') }}</span></template></p>
            </div>
          </div>

          <div class="grid grid-cols-2 gap-2">
            <button class="inline-flex h-10 items-center justify-center gap-2 rounded-md border border-stone-200 font-bold disabled:cursor-not-allowed disabled:opacity-45 dark:border-stone-700" :disabled="isSessionReadOnly" @click="cancelPendingMatch(match)">
              <X class="h-4 w-4" />
              {{ uiText('ยกเลิกจับคู่') }}
            </button>
            <button class="inline-flex h-10 items-center justify-center gap-2 rounded-md bg-court-500 font-bold text-white disabled:cursor-not-allowed disabled:opacity-45" :disabled="isSessionReadOnly" @click="confirmPendingMatch(match)">
              <Check class="h-4 w-4" />
              {{ uiText('ยืนยัน') }}
            </button>
          </div>
        </div>
      </article>
    </div>
  </section>
</template>
