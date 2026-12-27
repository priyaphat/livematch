<script setup>
import { computed, ref, watch } from 'vue'
import { CalendarDays, CheckCircle2, Copy, Coins, RefreshCw, Save, SlidersHorizontal } from '@lucide/vue'

const props = defineProps({ courts: Array, settings: Object, slots: Array, apiRequest: Function })
const emit = defineEmits(['saved'])
const days = [{ id: 1, label: 'จันทร์' }, { id: 2, label: 'อังคาร' }, { id: 3, label: 'พุธ' }, { id: 4, label: 'พฤหัสบดี' }, { id: 5, label: 'ศุกร์' }, { id: 6, label: 'เสาร์' }, { id: 0, label: 'อาทิตย์' }]
const mode = ref(false)
const sharedPrice = ref(100)
const prices = ref({})
const day = ref(1)
const dirty = ref(false)
const busy = ref(false)
const error = ref('')
const notice = ref('')
const bulkTool = ref('')
const quickPrice = ref(100)
const quickDays = ref([1])
const quickCourts = ref([])
const first = ref(0)
const last = ref(0)
const existingCourts = computed(() => props.courts.filter(court => !court.deleted))
const courts = computed(() => existingCourts.value.filter(court => court.active))
const sharedBase = computed(() => existingCourts.value[0]?.pricePerInterval ?? 100)
const selectedDay = computed(() => days.find(item => item.id === day.value)?.label || '')
const key = (weekday, minute) => `${(weekday + Math.floor(minute / 1440)) % 7}:${minute % 1440}`
const label = minute => `${String(Math.floor(minute % 1440 / 60)).padStart(2, '0')}:${String(minute % 60).padStart(2, '0')}${minute >= 1440 ? ' (+1)' : ''}`
const validPrice = value => value !== '' && value != null && Number.isInteger(Number(value)) && Number(value) >= 0 && Number(value) <= 1000000
const basePrice = court => court.separatePricePerInterval ?? court.pricePerInterval
const overrideCount = computed(() => courts.value.reduce((count, court) => count + props.slots.filter(minute => prices.value[court.id]?.[key(day.value, minute)] !== undefined).length, 0))
const rangeSlots = computed(() => props.slots.filter(minute => minute >= first.value && minute <= last.value))
const quickTargets = computed(() => quickCourts.value.length * quickDays.value.length * rangeSlots.value.length)
const copyTargets = computed(() => quickCourts.value.length * quickDays.value.filter(value => value !== day.value).length * props.slots.length)
const canSave = computed(() => dirty.value && !busy.value && (!mode.value || !existingCourts.value.length || validPrice(sharedPrice.value)))

function resetDraft() {
  mode.value = !!props.settings.useSamePrice
  sharedPrice.value = sharedBase.value
  prices.value = Object.fromEntries(existingCourts.value.map(court => [court.id, { ...(court.slotPrices || {}) }]))
  dirty.value = false
  error.value = ''
  notice.value = ''
}
watch(() => [props.settings.useSamePrice, props.courts, props.slots], () => {
  if (!dirty.value) resetDraft()
  else {
    // Preserve draft prices while a court is added, edited or enabled.
    prices.value = Object.fromEntries(existingCourts.value.map(court => [court.id, prices.value[court.id] ?? { ...(court.slotPrices || {}) }]))
  }
  const selected = new Set(quickCourts.value)
  quickCourts.value = courts.value.filter(court => selected.has(court.id)).map(court => court.id)
  if (!quickCourts.value.length) quickCourts.value = courts.value.map(court => court.id)
  if (!props.slots.includes(first.value)) first.value = props.slots[0] ?? 0
  if (!props.slots.includes(last.value)) last.value = props.slots.at(-1) ?? 0
}, { immediate: true })

function markDirty() {
  dirty.value = true
  error.value = ''
  notice.value = ''
}
function setPrice(id, weekday, minute, value) {
  if (value !== '' && !validPrice(value)) {
    error.value = 'ราคาต้องเป็นจำนวนเต็ม 0–1,000,000 บาท'
    return
  }
  const next = prices.value[id] ||= {}
  if (value === '') delete next[key(weekday, minute)]
  else next[key(weekday, minute)] = Number(value)
  markDirty()
}
function editCell(court, minute, event) {
  const value = event.target.value
  if (event.target.validity.badInput || (value !== '' && !validPrice(value))) {
    error.value = 'ราคาต้องเป็นจำนวนเต็ม 0–1,000,000 บาท'
    event.target.value = prices.value[court.id]?.[key(day.value, minute)] ?? ''
    return
  }
  setPrice(court.id, day.value, minute, value)
}
function openBulk(tool) {
  bulkTool.value = bulkTool.value === tool ? '' : tool
  if (!bulkTool.value) return
  quickDays.value = tool === 'copy' ? days.filter(item => item.id !== day.value).map(item => item.id) : [day.value]
  quickCourts.value = courts.value.map(court => court.id)
  first.value = props.slots[0] ?? 0
  last.value = props.slots.at(-1) ?? 0
  error.value = ''
  notice.value = ''
}
function toggleAllDays() {
  const available = days.filter(item => bulkTool.value !== 'copy' || item.id !== day.value).map(item => item.id)
  quickDays.value = available.every(id => quickDays.value.includes(id)) ? [] : available
}
function toggleAllCourts() {
  quickCourts.value = quickCourts.value.length === courts.value.length ? [] : courts.value.map(court => court.id)
}
function quickFill() {
  if (!validPrice(quickPrice.value) || first.value > last.value || !quickTargets.value) {
    error.value = 'กรุณาเลือกวัน สนาม ช่วงเวลา และระบุราคาที่ถูกต้อง'
    return
  }
  const count = quickTargets.value
  for (const id of quickCourts.value) for (const weekday of quickDays.value) for (const minute of rangeSlots.value) setPrice(id, weekday, minute, quickPrice.value)
  notice.value = `ใส่ราคาให้ ${count} ช่องแล้ว กดบันทึกราคาเพื่อใช้งาน`
}
function copyDay() {
  if (!copyTargets.value) { error.value = 'กรุณาเลือกวันปลายทางและสนาม'; return }
  const count = copyTargets.value
  for (const id of quickCourts.value) {
    const source = { ...prices.value[id] }
    for (const weekday of quickDays.value.filter(value => value !== day.value)) {
      for (const minute of props.slots) setPrice(id, weekday, minute, source[key(day.value, minute)] ?? '')
    }
  }
  notice.value = `คัดลอกราคา ${count} ช่องแล้ว กดบันทึกราคาเพื่อใช้งาน`
}
async function save() {
  if (!canSave.value) return
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    const payload = { useSamePrice: mode.value, prices: prices.value }
    if (mode.value && existingCourts.value.length) payload.sharedPrice = Number(sharedPrice.value)
    await props.apiRequest('/api/admin/booking/pricing', { method: 'PUT', body: JSON.stringify(payload) })
    dirty.value = false
    emit('saved')
  } catch (err) {
    error.value = err.message || 'บันทึกราคาไม่สำเร็จ'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="court-panel court-pricing-panel" aria-labelledby="court-pricing-heading">
    <header class="court-panel-heading">
      <div class="court-heading-icon"><Coins class="h-5 w-5" /></div>
      <div class="min-w-0"><h3 id="court-pricing-heading">ราคาค่าสนาม</h3><p>กำหนดราคาที่ลูกค้าจะเห็นในหน้าจองสนาม</p></div>
      <span class="court-mode-indicator" :class="dirty && 'is-dirty'">{{ dirty ? 'ยังไม่ได้บันทึก' : 'บันทึกแล้ว' }}</span>
    </header>
    <div class="court-price-mode">
      <div class="court-mode-description">
        <label class="court-mode-toggle">
          <input v-model="mode" type="checkbox" :disabled="busy" @change="markDirty" />
          <span><strong>ใช้ราคาเดียวกันทุกสนาม</strong><small>{{ mode ? 'ทุกสนามและทุกช่วงเวลาใช้ราคากลาง' : 'กำหนดราคาแยกตามสนาม วัน และช่วงเวลา' }}</small></span>
        </label>
        <p>ราคาแยกที่ตั้งไว้จะถูกเก็บและนำกลับมาใช้เมื่อเปลี่ยนโหมด</p>
      </div>
      <div v-if="mode" class="court-shared-price">
        <label class="court-field"><span>ราคากลางต่อช่วง (บาท)</span><div class="court-price-input"><span aria-hidden="true">฿</span><input v-model.number="sharedPrice" aria-label="ราคากลางต่อช่วง (บาท)" type="number" min="0" max="1000000" step="1" :disabled="busy || !existingCourts.length" @input="markDirty" /></div></label>
        <small>{{ existingCourts.length ? `ใช้กับ ${courts.length} สนามที่เปิดใช้งาน · ช่วงละ ${settings.intervalMinutes || 60} นาที` : 'เพิ่มสนามก่อนเพื่อกำหนดราคากลาง' }}</small>
      </div>
      <div v-else class="court-split-summary"><strong>{{ courts.length }} สนาม</strong><span>{{ slots.length }} ช่วงต่อวัน · แยกได้ 7 วัน</span></div>
    </div>

    <div v-if="!mode" class="court-price-workspace">
      <div v-if="!courts.length || !slots.length" class="court-empty">เพิ่มสนามและกำหนดเวลาเปิดให้บริการเพื่อเริ่มตั้งราคา</div>
      <template v-else>
        <div class="court-price-toolbar">
          <div><h4>ตารางราคา</h4><p>เลือกวันแล้วแก้ราคาในช่องที่ต้องการ</p></div>
          <div class="court-toolbar-actions">
            <button type="button" class="court-secondary" :class="{'is-selected':bulkTool === 'fill'}" :aria-expanded="bulkTool === 'fill'" @click="openBulk('fill')"><SlidersHorizontal class="h-4 w-4" />ใส่ราคารวดเร็ว</button>
            <button type="button" class="court-secondary" :class="{'is-selected':bulkTool === 'copy'}" :aria-expanded="bulkTool === 'copy'" @click="openBulk('copy')"><Copy class="h-4 w-4" />คัดลอกราคา</button>
          </div>
        </div>
        <div class="court-day-tabs" role="group" aria-label="วันที่แสดงในตารางราคา">
          <button v-for="item in days" :key="item.id" type="button" :aria-pressed="day === item.id" :class="{'is-active': day === item.id}" @click="day = item.id">{{ item.label }}</button>
        </div>
        <div v-if="bulkTool" class="court-bulk-panel">
          <div class="court-bulk-heading"><strong>{{ bulkTool === 'fill' ? 'ใส่ราคารวดเร็ว' : 'คัดลอกราคาจากวัน' + selectedDay }}</strong><button type="button" class="court-text-button" @click="bulkTool = ''">ปิด</button></div>
          <div class="court-select-group"><div class="court-choice-heading"><span>{{ bulkTool === 'copy' ? 'วันปลายทาง' : 'วันที่ต้องการปรับราคา' }}</span><button type="button" class="court-text-button" @click="toggleAllDays">เลือกทั้งหมด / ล้าง</button></div>
            <div class="court-choice-list"><label v-for="item in days.filter(item => bulkTool !== 'copy' || item.id !== day)" :key="item.id" class="court-choice"><input v-model="quickDays" type="checkbox" :value="item.id" />{{ item.label }}</label></div>
          </div>
          <div class="court-select-group"><div class="court-choice-heading"><span>สนามที่ต้องการปรับราคา</span><button type="button" class="court-text-button" @click="toggleAllCourts">เลือกทั้งหมด / ล้าง</button></div>
            <div class="court-choice-list"><label v-for="court in courts" :key="court.id" class="court-choice"><input v-model="quickCourts" type="checkbox" :value="court.id" />{{ court.name }}</label></div>
          </div>
          <div v-if="bulkTool === 'fill'" class="court-bulk-fields">
            <label class="court-field"><span>ตั้งแต่ช่วง</span><select v-model.number="first"><option v-for="minute in slots" :key="minute" :value="minute">{{ label(minute) }}</option></select></label>
            <label class="court-field"><span>ถึงช่วง</span><select v-model.number="last"><option v-for="minute in slots" :key="minute" :value="minute">{{ label(minute) }}</option></select></label>
            <label class="court-field"><span>ราคา (บาท)</span><input v-model.number="quickPrice" type="number" min="0" max="1000000" step="1" /></label>
          </div>
          <div class="court-bulk-footer"><span>{{ bulkTool === 'fill' ? quickTargets : copyTargets }} ช่องที่จะปรับ</span><button v-if="bulkTool === 'fill'" type="button" class="court-primary" :disabled="!quickTargets || !validPrice(quickPrice) || busy" @click="quickFill">ใส่ราคา</button><button v-else type="button" class="court-primary" :disabled="!copyTargets || busy" @click="copyDay">คัดลอกราคา</button></div>
        </div>
        <div class="court-table-caption"><span><CalendarDays class="h-4 w-4" />วัน{{ selectedDay }}</span><div><span class="court-price-key"><i></i>ราคาพื้นฐาน</span><span class="court-price-key is-custom"><i></i>กำหนดเอง ({{ overrideCount }})</span></div></div>
        <div class="court-price-table-scroll" tabindex="0" aria-label="ตารางราคาค่าสนาม เลื่อนแนวนอนได้">
          <table class="court-price-table">
            <thead><tr><th scope="col">เริ่มเวลา</th><th v-for="court in courts" :key="court.id" scope="col"><strong>{{ court.name }}</strong><small>พื้นฐาน ฿{{ basePrice(court) }}</small></th></tr></thead>
            <tbody><tr v-for="minute in slots" :key="minute"><th scope="row">{{ label(minute) }}</th><td v-for="court in courts" :key="court.id"><div class="court-price-cell" :class="{'is-custom': prices[court.id]?.[key(day,minute)] !== undefined}"><span>฿</span><input :aria-label="`ราคา ${court.name} ${label(minute)}`" type="number" min="0" max="1000000" step="1" :disabled="busy" :value="prices[court.id]?.[key(day,minute)] ?? ''" :placeholder="String(basePrice(court))" @change="editCell(court, minute, $event)" /><button v-if="prices[court.id]?.[key(day,minute)] !== undefined" type="button" :aria-label="`คืนราคาพื้นฐาน ${court.name} ${label(minute)}`" title="ใช้ราคาพื้นฐาน" :disabled="busy" @click="setPrice(court.id, day, minute, '')">×</button></div></td></tr></tbody>
          </table>
        </div>
        <p class="court-help">เว้นช่องว่างเพื่อใช้ราคาพื้นฐานของสนาม หรือกด × เพื่อคืนราคาพื้นฐาน</p>
      </template>
    </div>
    <p v-if="notice" class="court-notice" role="status"><CheckCircle2 class="h-4 w-4" />{{ notice }}</p>
    <p v-if="error" role="alert" class="court-error">{{ error }}</p>
    <footer class="court-save-bar" :class="{'is-dirty': dirty}"><span>{{ dirty ? 'การเปลี่ยนแปลงจะมีผลเมื่อบันทึก' : 'ราคาที่ลูกค้าเห็นเป็นราคาที่บันทึกล่าสุด' }}</span><div><button type="button" class="court-secondary" :disabled="!dirty || busy" @click="resetDraft">ยกเลิก</button><button type="button" :disabled="!canSave" class="court-primary" @click="save"><RefreshCw v-if="busy" class="h-4 w-4 animate-spin" /><Save v-else class="h-4 w-4" />{{ busy ? 'กำลังบันทึก' : 'บันทึกราคา' }}</button></div></footer>
  </section>
</template>
