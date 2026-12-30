<script setup>
import { ref, watch } from 'vue'
const props = defineProps(['apiRequest','url'])
const info = ref(null), error = ref(''), status = ref(''), busy = ref(false), reveal = ref(false)
watch(() => props.url, () => { info.value = null; reveal.value = false; error.value = ''; status.value = '' })
async function load() {
  if (info.value || busy.value) return
  const url = props.url
  busy.value = true
  error.value = ''
  try {
    const data = await props.apiRequest(url)
    if (props.url === url) info.value = data
  } catch { error.value = 'โหลดข้อมูลส่วนตัวไม่ได้ กรุณาลองใหม่' }
  finally { busy.value = false }
}
async function save() {
  error.value = ''; status.value = ''
  if (info.value.national && !/^\d{13}$/.test(info.value.national)) {
    error.value = 'กรุณาระบุเลขบัตร 13 หลัก หรือเว้นว่าง'
    return
  }
  busy.value = true
  try {
    await props.apiRequest(props.url, { method:'PUT', body:JSON.stringify(info.value) })
    reveal.value = false
    status.value = 'บันทึกข้อมูลส่วนตัวแล้ว'
  } catch { error.value = 'บันทึกข้อมูลส่วนตัวไม่สำเร็จ' }
  finally { busy.value = false }
}
</script>
<template>
  <details class="personal" @toggle="($event.target.open && load())">
    <summary>ข้อมูลส่วนตัวเพิ่มเติม · ไม่บังคับ</summary>
    <p>เห็นเฉพาะเจ้าของสนามและสมาชิกเจ้าของข้อมูล</p>
    <fieldset v-if="info" :disabled="busy" @input="status=''" @keydown.enter.prevent="save">
      <label>ชื่อจริง<input v-model.trim="info.first" maxlength="120" autocomplete="off"></label>
      <label>นามสกุล<input v-model.trim="info.last" maxlength="120" autocomplete="off"></label>
      <label>ที่อยู่<textarea v-model.trim="info.address" maxlength="600" rows="2" @keydown.enter.stop /></label>
      <label>เลขบัตรประชาชน<input v-model.trim="info.national" :type="reveal?'text':'password'" maxlength="13" inputmode="numeric" autocomplete="off"></label>
      <button type="button" @click="reveal=!reveal">{{ reveal?'ซ่อน':'แสดง' }}เลขบัตร</button>
      <button type="button" class="save" @click="save">บันทึกข้อมูลส่วนตัว</button>
    </fieldset>
    <p v-if="busy">กำลังดำเนินการ…</p>
    <p v-if="error" role="alert">{{ error }}</p><p role="status">{{ status }}</p>
  </details>
</template>
<style scoped>
.personal{padding:14px;border:1px solid #81978e55;border-radius:12px;font-size:14px;min-width:0}
summary,button{cursor:pointer;font-weight:700}
p{font-size:12px;margin:6px 0}
fieldset{display:grid;gap:10px;min-width:0}
input,textarea{background:transparent;border:1px solid #81978e88;border-radius:8px;padding:8px;display:block;width:100%;color:inherit}
.save{padding:10px;background:#145b4b;color:white;border-radius:8px}
</style>
