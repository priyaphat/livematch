<script setup>
import { ref, watch, onUnmounted, onMounted } from 'vue'
import { frames } from '../rankFrames'

const props = defineProps(['apiRequest','revision'])
const url = '/api/admin/members/ranks/vip'
const query = ref(''), items = ref([]), more = ref(false)
const loading = ref(false), saving = ref(false), error = ref('')
let request = 0, timer
async function search(append = false) {
  const current = ++request
  loading.value = true
  error.value = ''
  try {
    const offset = append ? items.value.length : 0
    const data = await props.apiRequest(url+'?q='+encodeURIComponent(query.value.trim())+'&offset='+offset)
    if (request !== current) return
    items.value = append ? items.value.concat(data.items) : data.items
    more.value = data.more
  } catch(e) {
    if (request === current) error.value = e.message || 'โหลดรายชื่อไม่ได้'
  } finally {
    if (request === current) loading.value = false
  }
}
watch(query, () => {
  ++request
  items.value = []
  more.value = false
  loading.value = true
  clearTimeout(timer)
  timer = setTimeout(search,250)
})
watch(() => props.revision, () => search())
onMounted(()=>search())
onUnmounted(() => clearTimeout(timer))
async function change(member) {
  if (saving.value || loading.value) return
  saving.value = true
  error.value = ''
  try {
    await props.apiRequest(url,{method:'PUT',body:JSON.stringify({id:member.id,vip:!member.vip})})
    member.vip = !member.vip
    if (!query.value.trim()) items.value = items.value.filter(m => m.id !== member.id)
  } catch(e) { error.value = e.message || 'บันทึกไม่สำเร็จ' }
  finally { saving.value = false }
}
</script>
<template>
  <section class="panel vip">
    <header><img :src="frames.vip" alt=""><span><b>จัดการสมาชิก VIP</b><br>ใช้กรอบ Royal Emperor โดยไม่ขึ้นกับคะแนน<br>ให้หรือถอดสิทธิ์แล้วมีผลทันที</span></header>
    <label>ค้นหาสมาชิกเพื่อให้ VIP
      <input type="search" v-model="query" :disabled="saving" placeholder="ชื่อหรือรหัสสมาชิก">
    </label>
    <p v-if="error" role="alert">{{ error }} <button @click="search()">ลองใหม่</button></p>
    <p v-else-if="loading" role="status">กำลังค้นหา…</p>
    <p v-else-if="!items.length">{{ query.trim()?'ไม่พบสมาชิก':'ยังไม่มีสมาชิก VIP' }}</p>
    <ul>
      <li v-for="m in items" :key="m.id">
        <span><b>{{ m.name }}</b> · {{ m.tier ? m.tier[0].toUpperCase()+m.tier.slice(1) : 'ยังไม่มีแรงค์' }}<small>{{ m.id }}</small></span>
        <button :class="{remove:m.vip}" :disabled="saving || loading" @click="change(m)">{{ m.vip?'ถอด VIP':'ให้ VIP' }}</button>
      </li>
    </ul>
    <button v-if="more" :disabled="loading || saving" @click="search(true)">ดูเพิ่มเติม</button>
  </section>
</template>
<style scoped>
.vip{padding:18px;background:var(--paper);border-radius:14px;border:1px solid #81968d44;min-width:0}
header,li{display:flex;align-items:center;gap:12px}
header{font-size:.9rem}
header b{font-size:1.05rem}
header img{width:48px;height:72px}
label,small{display:block}
label,p{margin-top:14px}
input{display:block;width:100%;margin-top:6px;padding:10px;border-radius:9px;border:1px solid #82958b77;background:transparent}
li{padding:12px 0;justify-content:space-between;border-bottom:1px solid #82958b55;overflow-wrap:anywhere;}
small{opacity:.8;text-transform:none}
button{background:#116450;color:white;font-weight:700;padding:9px 14px;border-radius:9px;flex-shrink:0}
.vip button.remove{background:#922e30;color:#fff;border:1px solid #922e30;transition:none}
button:disabled{opacity:.55}
</style>
