<script setup>
import {ref,onMounted,computed} from 'vue'
import { frames } from '../rankFrames'
import RankOverview from './RankOverview.vue'
import RankVIP from './RankVIP.vue'
const tabs=['ภาพรวม','เกณฑ์คะแนน','กติกา','สมาชิก VIP']
const tab=ref(0), revision=ref(0), active=ref(false)
const timeFormat=new Intl.DateTimeFormat('th-TH',{timeZone:'Asia/Bangkok',day:'numeric',month:'short',hour:'2-digit',minute:'2-digit'})
const nextRun=computed(()=>{
  if(!active.value)return 'ปิดใช้งาน'
  // Monday 03:00 Bangkok is Sunday 20:00 UTC.
  const now=new Date(), next=new Date(now)
  next.setUTCHours(20,0,0,0)
  next.setUTCDate(next.getUTCDate()-next.getUTCDay()+(next<=now||next.getUTCDay()!==0?7:0))
  return timeFormat.format(next)
})
const saved = ref(''), manualAt = ref(''), evaluating = ref(false)
const dirty = computed(() => saved.value !== JSON.stringify(config.value))
function remember(data){
  saved.value = JSON.stringify(config.value)
  active.value=config.value.enabled
  revision.value++
  const at=new Date(data.lastRun || data.manualAt)
  manualAt.value=at.getFullYear()>1 ? timeFormat.format(at) : ''
}
async function evaluate(){
  if (busy.value || dirty.value || !config.value.enabled) return
  busy.value = evaluating.value = true
  message.value = ''
  try {
    const result = await props.apiRequest(url+'/evaluate',{method:'POST'})
    remember(result)
    message.value = 'ประเมินแล้ว '+result.count+' คน'
  } catch(e) { message.value = e.message || 'ประเมินไม่สำเร็จ' }
  finally { busy.value = evaluating.value = false }
}
const props = defineProps(['apiRequest'])
const url = '/api/admin/members/ranks'
const rules = {visit:'มาสนาม', booking:'จองสนาม · ต่อชุด', game:'LiveMatch · ต่อเกม', pay:'ยอดชำระเงิน'}
const tiers = ['Bronze','Silver','Gold','Platinum']
const config = ref(null), message = ref(''), busy = ref(false), rolling = ref(false)
function defaults(){
  const rule = () => ({on:false,points:1,limited:false,limit:1})
  return {enabled:false,start:new Date().toLocaleDateString('en-CA',{timeZone:'Asia/Bangkok'}),days:0,
    tiers:[0,500,1000,3000],visit:rule(),booking:rule(),game:rule(),pay:rule(),baht:100,
    sources:['game','pos','booking'],visitMode:'once',payMode:'day'}
}
async function load(){
  try{
    const data = await props.apiRequest(url)
    config.value = data.config || defaults()
    rolling.value = config.value.days>0
    remember(data)
  }catch{message.value='โหลดการตั้งค่าไม่ได้'}
}
async function save(){
  const c = config.value
  if (c.tiers.some((v,i)=>i && v<=c.tiers[i-1])) {tab.value=1;message.value='คะแนนขั้นต่ำต้องเพิ่มขึ้นตามระดับ';return}
  if (c.visit.on && !c.sources.length){tab.value=2;message.value='เลือกกิจกรรมที่นับเป็นการมาสนาม';return}
  busy.value=true
  try{
    const data=await props.apiRequest(url,{method:'PUT',body:JSON.stringify({...c,days:rolling.value?c.days:0})})
    config.value=data.config
    remember(data)
    message.value='บันทึกการตั้งค่าแรงค์แล้ว'
  }catch(e){message.value=e.message||'บันทึกไม่สำเร็จ'}
  finally{busy.value=false}
}
onMounted(load)
</script>
<template>
<section class="ranks">
  <div class="top">
    <h1 class="workspace-page-title">แรงค์สมาชิก</h1>
    <label v-if="config" class="title switch"><input form="rank-form" type="checkbox" :disabled="busy" v-model="config.enabled" @change="message=''"> เปิดใช้งานกรอบ VS</label>
  </div>
  <section v-if="config" class="panel manual">
    <div><small>ประเมินล่าสุด</small><b>{{ manualAt || 'ยังไม่มีข้อมูล' }}</b></div>
    <div><small>รอบถัดไป · จันทร์ 03.00 น. เวลาไทย</small><b>{{ nextRun }}</b></div>
    <button :disabled="busy || dirty || !config.enabled" @click="evaluate">{{ evaluating?'กำลังประเมิน…':'ประเมินแรงค์ตอนนี้' }}</button>
  </section>
  <p role="status">{{ message }}</p>
  <button v-if="!config && message" @click="load">ลองอีกครั้ง</button>
  <nav v-if="config" aria-label="จัดการแรงค์">
    <button v-for="(item,i) in tabs" :key="item" :aria-current="i===tab?'page':null" @click="tab=i">{{ item }}</button>
  </nav>
  <RankOverview v-if="config && tab===0" :api-request="apiRequest" :revision="revision" :enabled="active"/>
  <RankVIP v-if="config && tab===3" :api-request="apiRequest" :revision="revision" />
  <form v-if="config" id="rank-form" @submit.prevent="save" @input="message=''" @invalid.capture="tab=$event.target.closest('.tiers')?1:2">
    <fieldset :disabled="busy">
      <section v-show="tab===2" class="panel">
        <h2>ระยะเวลาสะสมคะแนน</h2>
        <div class="fields">
          <label>เริ่มสะสม<input required type="date" v-model="config.start"></label>
          <label>ช่วงคะแนน<select v-model="rolling" @change="config.days=rolling?(config.days||30):0"><option :value="false">สะสมตั้งแต่วันเริ่ม</option><option :value="true">ย้อนหลัง</option></select></label>
          <label v-if="rolling">จำนวนวันย้อนหลัง<input type="number" required min="1" max="36500" v-model.number="config.days"></label>
        </div>
      </section>
      <section v-show="tab===1" class="panel">
        <h2>คะแนนขั้นต่ำของกรอบ</h2>
        <div class="tiers"><label v-for="(name,i) in tiers" :key="name">
          <img class="frame" :src="frames[name.toLowerCase()]" alt="">{{ name }}
          <input type="number" min="0" max="1000000000" required v-model.number="config.tiers[i]">
        </label></div>
        <p>ตั้ง Bronze เป็น 0 เพื่อให้สมาชิกใหม่มีกรอบทันที · สิทธิ์ VIP กำหนดในแท็บสมาชิก VIP</p>
      </section>
      <div v-show="tab===2" class="rules">
        <section class="panel" v-for="(name,key) in rules" :key="key">
          <label class="title"><input type="checkbox" v-model="config[key].on">{{ name }}</label>
          <template v-if="config[key].on">
            <template v-if="key==='visit'">
              <div class="checks"><label v-for="(s,id) in {game:'LiveMatch',booking:'จองสนาม',pos:'POS'}" :key="id"><input type="checkbox" :value="id" v-model="config.sources">{{ s }}</label></div>
              <label><input type="checkbox" :checked="config.visitMode!=='once'" @change="config.visitMode=$event.target.checked?'each':'once'"> นับซ้ำในวันเดียวกัน</label>
              <select v-if="config.visitMode!=='once'" v-model="config.visitMode" aria-label="วิธีนับซ้ำ"><option value="source">ครั้งเดียวต่อระบบ</option><option value="each">ทุกกิจกรรม</option></select>
            </template>
            <template v-if="key==='pay'">
              <select aria-label="วิธีคิดยอดชำระ" v-model="config.payMode"><option value="day">รวมยอดรายวัน</option><option value="bill">แยกแต่ละบิล</option><option value="carry">สะสมเศษข้ามวัน</option><option value="ratio">ตามสัดส่วนเงินจริง</option></select>
              <label>ทุกจำนวนเงิน (บาท)<input type="number" min="1" required v-model.number="config.baht"></label>
            </template>
            <p v-if="key==='booking'">ได้แต้มเมื่อจองสำเร็จและชำระแล้ว หักตามสัดส่วนเมื่อคืนเงิน</p>
            <label>{{ key==='booking'?'แต้มต่อชุด':key==='game'?'แต้มต่อเกม':'แต้มต่อครั้ง' }}<input type="number" min="0.01" max="1000000" required step="0.01" v-model.number="config[key].points"></label>
            <template v-if="key!=='visit'||config.visitMode!=='once'">
              <label><input type="checkbox" v-model="config[key].limited"> จำกัดต่อวัน</label>
              <label v-if="config[key].limited">จำนวนครั้งสูงสุด<input type="number" required min="1" max="1000000" v-model.number="config[key].limit"></label>
            </template>
          </template>
        </section>
      </div>
      <div v-if="dirty" class="savebar panel">
        <span>บันทึกการเปลี่ยนแปลงก่อนประเมิน</span>
        <button type="button" class="cancel" @click="config=JSON.parse(saved);rolling=config.days>0;message=''">ยกเลิก</button>
        <button :disabled="busy">บันทึกการตั้งค่าแรงค์</button>
      </div>
    </fieldset>
  </form>

</section>
</template>
<style scoped>
.ranks{--paper:white;max-width:1180px;margin:auto;padding-bottom:5rem}
p{font-size:13px;opacity:.85;margin:6px 0}
fieldset,.panel{display:grid;gap:14px;min-width:0}
fieldset{margin-top:20px}
.panel{border-radius:16px;background:#fff;padding:18px;border:1px solid #88998f38;align-content:start}
:global(.dark .ranks .panel){background:#192823;color:#f0faf5}
:global(html.dark body .ranks .panel input:not([type=checkbox])),:global(html.dark body .ranks .panel select){background:#11201d!important;color:#ecfaf2!important}
.title,h2{font-weight:750}
.fields,.checks{display:flex;flex-wrap:wrap;gap:14px}
.fields label{flex:1 1 160px;min-width:0}
.rules,.tiers{display:grid;gap:12px;grid-template-columns:repeat(2,minmax(0,1fr))}
.tiers{grid-template-columns:repeat(4,minmax(0,1fr));text-align:center;font-weight:700}
input:not([type=checkbox]),select{display:block;padding:9px;border:1px solid #82958b77;border-radius:9px;background:transparent;color:inherit;min-width:0;width:100%;margin-top:4px}
option{color:#14221d;background:white}
input[type=checkbox]{accent-color:#187762;width:18px;height:18px;vertical-align:middle;margin-right:7px}
button{background:#116450;color:white;font-weight:bold;padding:12px 20px;border-radius:10px;justify-self:end}
.frame{display:block;margin:0 auto 6px;height:138px;width:92px}
.manual{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;margin-top:16px}
button:disabled{opacity:.55;cursor:not-allowed}
[role=status]:not(:empty){position:sticky;top:8px;z-index:2;padding:12px;background:#145441;color:white;border-radius:10px}
@media(max-width:640px){.tiers{grid-template-columns:repeat(2,minmax(0,1fr))}.rules{grid-template-columns:1fr}}

:global(.dark .ranks){--paper:#192823}
.top,.savebar{display:flex;align-items:center;gap:12px;justify-content:space-between;flex-wrap:wrap}
.switch{font-size:14px}
.manual b,.manual small{display:block}
.manual small{font-size:12px;opacity:.78;margin-bottom:4px}
nav{display:flex;gap:16px;overflow-x:auto;border-bottom:1px solid #83988b55;margin:16px 0 22px}
nav button,.cancel{background:none;color:inherit;border-radius:0;padding:12px 4px;border-bottom:3px solid transparent;white-space:nowrap;font-size:14px}
nav button[aria-current]{color:#139479;border-color:currentColor}
.savebar{position:sticky;bottom:8px;background:var(--paper);display:flex;box-shadow:0 5px 26px #0d332419;font-size:14px}
.savebar span{margin-right:auto}
.rules .panel{gap:16px}
@media(max-width:640px){
  .manual button{width:100%}
  .savebar{padding:12px;gap:6px}
  .savebar span{width:100%}
  nav{gap:10px}
  nav button{font-size:13px}
}
</style>
