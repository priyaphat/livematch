<script setup>
import { courtText, uiText, t } from '../i18n'
import { computed, ref } from 'vue'
import { useWaitClock, waitMinutes } from '../waitTime'
import { CheckCircle2, Clock3, Play, QrCode, Volume2, X, XCircle } from '@lucide/vue'
import LineArt from '../components/LineArt.vue'

defineOptions({ inheritAttrs: false })

const props = defineProps([
  'state',
  'forms',
  'matchLevelLabel',
  'openQueueQr',
  'startMatch',
  'announceQueuedMatch',
  'cancelQueuedMatch',
  'playerName',
  'availableCourtNames',
  'activeShuttleBrands',
  'saveSettings',
  'isSessionReadOnly'
])

const activeBrands = () => props.activeShuttleBrands?.() || props.state.settings?.shuttleBrands?.filter((brand) => brand.active) || []
const brandAvailability = (brandId) => (props.state.shuttleStockAvailability || []).find((item) => item.brandId === brandId)
const brandSelectable = (brand) => brandAvailability(brand.id)?.selectable !== false
const stockLabel = (brand) => {
  const availability = brandAvailability(brand.id)
  if (!availability?.linked) return 'ไม่เชื่อมสต็อก POS'
  if (availability.code === 'POS_SHUTTLE_OUT_OF_STOCK') return 'สินค้าหมด'
  if (!availability.selectable) return 'สินค้า POS ไม่พร้อมใช้งาน'
  return `${t('คงเหลือ ', 'Available: ')}${Number(availability.availableQuantity || 0).toLocaleString('th-TH')}${t(' ลูก', ' shuttles')}`
}
const shuttlePrice = (brand) => new Intl.NumberFormat('th-TH', { minimumFractionDigits: Number(brand.priceSatang || 0) % 100 ? 2 : 0, maximumFractionDigits: 2 }).format(Number(brand.priceSatang ?? Math.round(Number(brand.price || 0) * 100)) / 100)
if (!props.state.settings) props.state.settings = {}
if (props.state.settings.showWaitingOnQueueShare === undefined) props.state.settings.showWaitingOnQueueShare = false
const waitClock = useWaitClock()
const waitStarts = computed(() => new Map((props.state.players || []).map(player => [Number(player.id), player.waitStartedAt])))
const teamPlayers = (match, side) => (side === 'A' ? [match.a1, match.a2] : [match.b1, match.b2])
  .filter(id => Number(id) > 0)
  .map(id => ({
    id,
    name: props.playerName(id),
    minutes: props.state.settings.showWaitTimeQueue ? waitMinutes(waitStarts.value.get(Number(id)), waitClock.value) : null
  }))
if (!props.forms.matchShuttleBrands) props.forms.matchShuttleBrands = {}

const startMatchSelection = ref(null)
const startMatchBrandId = ref('')

function requestStartMatch(match) {
  if (props.isSessionReadOnly) return
  const court = props.forms.matchCourts[match.id]
  if (!court) return
  const brands = activeBrands()
  if (brands.length === 1 && brandSelectable(brands[0])) {
    props.forms.matchShuttleBrands[match.id] = brands[0]?.id || ''
    props.startMatch(match, court)
    return
  }
  startMatchSelection.value = match
  startMatchBrandId.value = props.forms.matchShuttleBrands[match.id] || ''
}

function closeStartMatchModal() {
  startMatchSelection.value = null
  startMatchBrandId.value = ''
}

function confirmStartMatch() {
  const match = startMatchSelection.value
  const selectedBrand = activeBrands().find((brand) => brand.id === startMatchBrandId.value)
  if (!match || !selectedBrand || !brandSelectable(selectedBrand)) return
  const court = props.forms.matchCourts[match.id]
  if (!court) return
  props.forms.matchShuttleBrands[match.id] = startMatchBrandId.value
  closeStartMatchModal()
  props.startMatch(match, court)
}
</script>

<template>
  <section class="match-page match-page-queue grid gap-4">
    <header class="match-page-heading">
      <div class="flex items-center gap-3">
        <span class="grid h-11 w-11 place-items-center rounded-md bg-court-500/10 text-court-700 dark:text-court-300">
          <Clock3 class="h-5 w-5" />
        </span>
        <div>
          <h1 class="text-xl font-black">{{ uiText('รอคิว') }}</h1>
          <p class="match-heading-detail">{{ state.queue.length }} {{ uiText('เกม · เลือกสนามแล้วเริ่มการแข่งขัน') }}</p>
        </div>
      </div>
      <div class="grid w-full gap-2 sm:w-auto sm:grid-cols-2">
        <label class="flex h-10 items-center justify-center gap-2 rounded-md border border-stone-200 bg-paper-50 px-3 text-sm font-bold dark:border-stone-700 dark:bg-stone-800">
          <input v-model="state.settings.showWaitingOnQueueShare" type="checkbox" :disabled="isSessionReadOnly" @change="saveSettings" />
          {{ uiText('Fade รายชื่อคนรอจับคู่') }}
        </label>
        <button class="inline-flex h-10 items-center justify-center gap-2 rounded-md bg-court-500 px-4 text-sm font-bold text-white" @click="openQueueQr">
          <QrCode class="h-4 w-4" />
          {{ uiText('QR แสดงคิว') }}
        </button>
      </div>
    </header>

    <div v-if="!state.queue.length" class="lm-empty">
      <LineArt name="queue" tone="sky" class="mx-auto mb-4 max-w-sm" />
      <p class="font-black">{{ uiText('ยังไม่มีเกมรอคิว') }}</p>
      <p class="mt-1 text-sm font-semibold text-stone-500 dark:text-stone-400">{{ uiText('ยืนยันคู่จากหน้าจัดคู่ก่อน แล้วเกมจะมาแสดงที่นี่') }}</p>
    </div>

    <div class="grid gap-3">
      <article v-for="match in state.queue" :key="match.id" class="match-queue-card relative rounded-lg border border-stone-200 bg-white p-4 dark:border-stone-700 dark:bg-stone-900">
        <div class="queue-layout">
          <div class="min-w-0">
            <p class="text-sm text-stone-500">{{ uiText('เกมที่') }} {{ match.id }} {{ uiText('· ระดับ') }} {{ matchLevelLabel(match) }}</p>
            <h2 class="mt-1 flex items-center gap-3 text-base font-bold sm:text-lg">
              <template v-for="side in ['A', 'B']" :key="side">
                <span v-if="side === 'B'" class="shrink-0 text-xs font-bold italic text-court-600 dark:text-court-300">VS</span>
                <span class="flex min-w-0 flex-wrap items-baseline gap-x-2 gap-y-1">
                  <span v-for="(player, index) in teamPlayers(match, side)" :key="player.id" class="min-w-0">
                    <span v-if="index" class="text-stone-400">+ </span>{{ player.name }}
                    <small v-if="player.minutes !== null" class="whitespace-nowrap text-xs font-medium tabular-nums text-court-700 dark:text-court-300">· {{ player.minutes }}{{ t(' นาที', ' min') }}</small>
                  </span>
                </span>
              </template>
            </h2>
          </div>
          <div class="queue-controls">
            <div class="match-queue-actions">
              <select
                :value="forms.matchCourts[match.id] || ''"
                :aria-label="uiText('เลือกสนาม') + ' · ' + uiText('เกมที่') + ' ' + match.id"
                class="h-10 rounded-md border border-stone-200 bg-paper-50 px-3 dark:border-stone-700 dark:bg-stone-800"
                :disabled="isSessionReadOnly"
                @change="forms.matchCourts[match.id] = $event.target.value"
              >
                <option disabled value="">{{ availableCourtNames.length ? uiText('เลือกสนาม') : uiText('สนามเต็ม') }}</option>
                <option v-for="court in availableCourtNames" :key="court" :value="court">{{ courtText(court) }}</option>
              </select>
              <button
                v-if="forms.matchCourts[match.id]"
                class="inline-flex h-10 items-center justify-center gap-2 rounded-md border border-court-200 bg-court-500/10 px-3 text-sm font-bold text-court-700 dark:border-court-900 dark:text-court-300"
                type="button"
                @click="announceQueuedMatch(match, forms.matchCourts[match.id])"
              >
                <Volume2 class="h-4 w-4" />
                {{ uiText('ประกาศชื่อ') }}
              </button>
              <button
                class="inline-flex h-10 items-center justify-center gap-2 rounded-md px-4 font-bold text-white transition disabled:cursor-not-allowed"
                :class="forms.matchCourts[match.id] ? 'bg-court-500' : 'bg-stone-400'"
                :disabled="isSessionReadOnly || !forms.matchCourts[match.id]"
                @click="requestStartMatch(match)"
              >
                <Play class="h-4 w-4" />
                {{ uiText('เริ่ม') }}
              </button>
              <button
                class="inline-flex h-10 items-center justify-center gap-2 rounded-md border border-rose-200 bg-rose-50 px-3 text-sm font-bold text-rose-700 transition hover:bg-rose-100 disabled:cursor-not-allowed disabled:opacity-45 dark:border-rose-900/60 dark:bg-rose-950/20 dark:text-rose-300 dark:hover:bg-rose-950/30"
                :aria-label="uiText('ยกเลิกคิวเกม')"
                :title="uiText('ยกเลิกคิวเกม')"
                :disabled="isSessionReadOnly"
                @click="cancelQueuedMatch(match)"
              >
                <XCircle class="h-4 w-4" />
                {{ uiText('ยกเลิกคิว') }}
              </button>
            </div>
            <p v-if="!forms.matchCourts[match.id]" class="mt-1.5 text-xs font-semibold text-amber-700 dark:text-shuttle-400">
              {{ uiText('ต้องเลือกสนามก่อนเริ่มการแข่งขัน') }}
            </p>
          </div>
        </div>
      </article>
    </div>
  </section>

  <div
    v-if="startMatchSelection"
    class="match-dialog-backdrop fixed inset-0 z-50 grid place-items-end bg-black/45 p-3 sm:place-items-center"
    role="dialog"
    aria-modal="true"
    :aria-label="uiText('เลือกยี่ห้อลูกแบด')"
    @click.self="closeStartMatchModal"
  >
    <section class="w-full max-w-lg overflow-hidden rounded-lg border border-stone-200 bg-white shadow-soft dark:border-stone-700 dark:bg-stone-900">
      <header class="flex items-start justify-between gap-3 border-b border-stone-200 p-4 dark:border-stone-700">
        <div>
          <p class="text-sm font-black text-court-700 dark:text-court-300">{{ uiText('เริ่มเกมที่') }} {{ forms.matchCourts[startMatchSelection.id] }}</p>
          <h2 class="mt-1 text-xl font-black">{{ uiText('เลือกลูกแบดลูกแรก') }}</h2>
          <p class="mt-1 text-sm font-semibold text-stone-500 dark:text-stone-400">{{ uiText('เกมที่') }} {{ startMatchSelection.id }} {{ uiText('· เลือกยี่ห้อก่อนเริ่มการแข่งขัน') }}</p>
        </div>
        <button class="grid h-10 w-10 shrink-0 place-items-center rounded-md border border-stone-200 dark:border-stone-700" :aria-label="uiText('ปิด modal')" @click="closeStartMatchModal">
          <X class="h-4 w-4" />
        </button>
      </header>

      <div class="grid max-h-[55vh] gap-2 overflow-y-auto p-4 sm:grid-cols-2">
        <button
          v-for="brand in activeBrands()"
          :key="brand.id"
          type="button"
          class="flex min-h-16 items-center justify-between gap-3 rounded-lg border p-3 text-left transition"
          :class="!brandSelectable(brand) ? 'cursor-not-allowed border-stone-200 bg-stone-100 opacity-55 dark:border-stone-700 dark:bg-stone-800/50' : startMatchBrandId === brand.id ? 'border-court-500 bg-court-500/10 ring-2 ring-court-500/15' : 'border-stone-200 bg-paper-50 hover:border-court-300 dark:border-stone-700 dark:bg-stone-800'"
          :disabled="!brandSelectable(brand)"
          @click="startMatchBrandId = brand.id"
        >
          <span>
            <span class="block font-black">{{ brand.name }}</span>
            <span class="mt-0.5 block text-xs font-semibold text-stone-500 dark:text-stone-400">{{ shuttlePrice(brand) }} {{ uiText('บาท / ลูก') }}</span>
            <span class="mt-1 block text-xs font-black" :class="brandSelectable(brand) ? 'text-court-700 dark:text-court-300' : 'text-rose-600 dark:text-rose-300'">{{ uiText(stockLabel(brand)) }}</span>
          </span>
          <CheckCircle2 v-if="startMatchBrandId === brand.id" class="h-5 w-5 shrink-0 text-court-600 dark:text-court-300" />
        </button>
      </div>

      <footer class="grid grid-cols-2 gap-2 border-t border-stone-200 p-3 dark:border-stone-700 sm:p-4">
        <button class="h-11 rounded-md border border-stone-200 px-4 font-black dark:border-stone-700" @click="closeStartMatchModal">{{ uiText('ยกเลิก') }}</button>
        <button class="inline-flex h-11 items-center justify-center gap-2 rounded-md px-4 font-black text-white disabled:cursor-not-allowed disabled:bg-stone-400" :class="startMatchBrandId ? 'bg-court-500' : 'bg-stone-400'" :disabled="!startMatchBrandId || !brandSelectable(activeBrands().find((brand) => brand.id === startMatchBrandId) || {})" @click="confirmStartMatch">
          <Play class="h-4 w-4" />
          {{ uiText('เริ่มเกม') }}
        </button>
      </footer>
    </section>
  </div>
</template>
