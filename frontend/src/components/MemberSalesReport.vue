<script setup>
import { computed, reactive, ref } from 'vue'
import { BarChart3, Search } from '@lucide/vue'

const props = defineProps({ apiRequest: { type: Function, required: true } })
const categories = [
  { id: 'productsRegular', label: 'POS ปกติ', unit: 'ชิ้น' },
  { id: 'productsSplit', label: 'POS หารบิล', unit: 'ชิ้น' },
  { id: 'shuttlesRegular', label: 'ลูกแบดไม่หาร', unit: 'ลูก' },
  { id: 'shuttlesSplit', label: 'ลูกแบดหาร', unit: 'ลูก' },
  { id: 'shuttlesUnknown', label: 'ลูกแบดไม่ระบุการหาร', unit: 'ลูก' },
  { id: 'entry', label: 'ค่าเข้าสนาม', unit: 'ครั้ง' },
  { id: 'booking', label: 'จองสนามสำเร็จ', unit: 'รายการ' },
]
const dateParts = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Bangkok', year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(new Date())
const date = Object.fromEntries(dateParts.map(part => [part.type, part.value]))
const today = `${date.year}-${date.month}-${date.day}`
const form = reactive({ start: today.slice(0, 8) + '01', end: today, categories: categories.map(c => c.id), order: 'desc', limit: 'all', customLimit: 10 })
const loading = ref(false)
const error = ref('')
const report = ref(null)
const selected = computed(() => categories.filter(c => {
  if (!(report.value?.categories || form.categories).includes(c.id)) return false
  return c.id !== 'shuttlesUnknown' || !report.value || report.value.categories.length === 1 || report.value.items.some(row => row.shuttlesUnknown?.amountSatang || row.shuttlesUnknown?.quantityIncomplete || (row.shuttlesUnknown?.quantity && row.shuttlesUnknown.quantity !== '0'))
}))
const money = (satang) => (Number(satang || 0) / 100).toLocaleString('th-TH', { style: 'currency', currency: 'THB' })
function quantityText(component) {
  if (component?.quantityIncomplete) return '—'
  const value = component?.quantity || '0'
  const parts = /^(-?\d+)\/(\d+)$/.exec(value)
  if (!parts) return value
  const numerator = BigInt(parts[1]), denominator = BigInt(parts[2])
  if (denominator === 0n || numerator < denominator && numerator > -denominator) return value
  const whole = numerator / denominator, remainder = numerator % denominator
  return remainder === 0n ? String(whole) : `${whole} ${remainder < 0n ? -remainder : remainder}/${denominator}`
}

async function runReport() {
  if (!form.start || !form.end || form.start > form.end || !form.categories.length) {
    error.value = 'กรุณาเลือกช่วงวันที่และหมวดรายงานให้ถูกต้อง'
    return
  }
  const limit = form.limit === 'custom' ? String(form.customLimit) : form.limit
  if (limit !== 'all' && (!Number.isInteger(Number(limit)) || Number(limit) < 1 || Number(limit) > 10000)) { error.value = 'จำนวนสมาชิกไม่ถูกต้อง'; return }
  loading.value = true
  error.value = ''
  report.value = null
  try {
    const params = new URLSearchParams({ start: form.start, end: form.end, categories: form.categories.join(','), order: form.order, limit })
    report.value = await props.apiRequest(`/api/admin/members/sales-report?${params}`)
  } catch (e) {
    error.value = e.message || 'ไม่สามารถโหลดรายงานได้'
  } finally { loading.value = false }
}
</script>

<template>
  <div class="workspace-report">
    <div class="workspace-page-heading"><div><h1 class="workspace-page-title">ยอดขายตามสมาชิก</h1><p>ยอดสุทธิจากรายการที่ชำระเงินจริง</p></div></div>
    <form class="workspace-panel workspace-report-filter" @submit.prevent="runReport">
      <div class="workspace-filter-grid">
        <label>วันที่เริ่มต้น<input v-model="form.start" type="date" required class="workspace-input" /></label>
        <label>วันที่สิ้นสุด<input v-model="form.end" type="date" required class="workspace-input" /></label>
        <label>เรียงยอดเงิน<select v-model="form.order" class="workspace-input"><option value="desc">มากที่สุด</option><option value="asc">น้อยที่สุด</option></select></label>
        <label>จำนวนสมาชิก<select v-model="form.limit" class="workspace-input"><option value="all">ทั้งหมด</option><option v-for="n in [5,10,20,50,100]" :key="n" :value="String(n)">{{ n }} คน</option><option value="custom">กำหนดจำนวน</option></select></label>
      </div>
      <label v-if="form.limit==='custom'" class="max-w-xs">ระบุจำนวนสมาชิก<input v-model.number="form.customLimit" type="number" min="1" max="10000" required class="workspace-input" /></label>
      <div class="workspace-filter-bottom">
        <fieldset><legend class="workspace-panel-caption mb-2">หมวดรายงาน</legend><div class="workspace-filter-options"><label v-for="category in categories" :key="category.id" :class="{'is-selected':form.categories.includes(category.id)}"><input v-model="form.categories" type="checkbox" :value="category.id" />{{ category.label }}</label></div></fieldset>
        <button :disabled="loading" class="workspace-button workspace-button-primary"><Search :size="15" />{{ loading ? 'กำลังโหลด...' : 'แสดงรายงาน' }}</button>
      </div>
    </form>
    <p v-if="error" role="alert" class="mt-3 rounded-md bg-red-50 p-3 text-red-700 dark:bg-red-950 dark:text-red-200">{{ error }}</p>
    <template v-if="report">
      <div class="workspace-report-summary">
        <article class="workspace-panel workspace-stat workspace-stat-primary"><span class="workspace-stat-label">ยอดสุทธิของสมาชิกที่แสดง</span><strong class="workspace-stat-value">{{ money(report.items.reduce((sum, row) => sum + row.totalSatang, 0)) }}</strong></article>
        <article class="workspace-panel workspace-stat"><span class="workspace-stat-label">สมาชิกที่แสดง</span><strong class="workspace-stat-value">{{ report.items.length }} <span class="text-base font-normal" style="color:var(--ws-muted)">/ {{ report.total }} คน</span></strong></article>
      </div>
      <p v-if="report.incomplete" class="mb-3 rounded-md bg-amber-50 p-3 text-xs text-amber-800 dark:bg-amber-950 dark:text-amber-200">ข้อมูลย้อนหลังบางรายการไม่มีหลักฐานเพียงพอสำหรับแยกหมวดหรือจำนวน รายงานจึงแสดงเฉพาะข้อมูลที่ตรวจสอบได้</p>
      <section class="workspace-panel workspace-report-table">
        <h2 class="workspace-panel-title px-2 pb-2">รายงานยอดขาย</h2>
        <div v-if="report.items.length" class="workspace-table-wrap !p-0"><table class="workspace-table"><thead><tr><th>สมาชิก</th><th v-for="category in selected" :key="category.id" class="text-right">{{ category.label }}</th><th class="text-right">ยอดสุทธิ</th></tr></thead><tbody><tr v-for="row in report.items" :key="row.memberId"><td class="font-semibold"><div class="workspace-person"><span class="workspace-person-avatar">{{ Array.from(row.name || '')[0] || '—' }}</span><span class="workspace-person-name">{{ row.name }}</span></div></td><td v-for="category in selected" :key="category.id" class="text-right tabular-nums"><b>{{ quantityText(row[category.id]) }} {{ category.unit }}</b><div class="workspace-panel-caption">{{ money(row[category.id]?.amountSatang) }}</div></td><td class="text-right font-semibold tabular-nums" style="color:var(--ws-deep)">{{ money(row.totalSatang) }}</td></tr></tbody></table></div>
        <div class="workspace-report-mobile"><article v-for="row in report.items" :key="row.memberId"><div class="flex items-center justify-between gap-2"><div class="workspace-person"><span class="workspace-person-avatar">{{ Array.from(row.name || '')[0] || '—' }}</span><span class="workspace-person-name">{{ row.name }}</span></div><b style="color:var(--ws-deep)">{{ money(row.totalSatang) }}</b></div><div v-for="category in selected" :key="category.id" class="workspace-legend"><span>{{ category.label }}</span><b>{{ quantityText(row[category.id]) }} {{ category.unit }} · {{ money(row[category.id]?.amountSatang) }}</b></div></article></div>
        <div v-if="!report.items.length" class="workspace-empty"><BarChart3 :size="28" />ไม่พบสมาชิกที่มียอดสุทธิในช่วงวันที่เลือก</div>
      </section>
    </template>
  </div>
</template>
