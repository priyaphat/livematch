<script setup>
import { ref,computed,watch,onUnmounted } from 'vue'
import { frames } from '../rankFrames'
import { sprites } from '../mascots'
import RankRunner from './RankRunner.vue'

const props=defineProps(['apiRequest','revision','enabled'])
const labels={bronze:'Bronze',silver:'Silver',gold:'Gold',platinum:'Platinum',vip:'VIP',none:'ไม่มีกรอบ'}
const data=ref({counts:{},items:[],total:0})
const total=computed(()=>Object.values(data.value.counts).reduce((sum,n)=>sum+n,0))
const search=ref(''), frame=ref(''), page=ref(1), loading=ref(false), error=ref('')
const preview=ref('vip'), playing=ref(false), pending=ref(false)
let ticket=0,timer,finish,previewID=0
function reset(){
  clearTimeout(timer)
  page.value=1
  load()
}
async function load(){
  const id=++ticket
  loading.value=true
  error.value=''
  try {
    const params=new URLSearchParams({q:search.value.trim(),frame:frame.value,offset:String((page.value-1)*20)})
    const result=await props.apiRequest('/api/admin/members/ranks/overview?'+params)
    if(id!==ticket)return
    if(page.value>1 && !result.items.length){reset();return}
    data.value=result
  }catch{if(id===ticket)error.value='โหลดข้อมูลไม่สำเร็จ'}
  finally{if(id===ticket)loading.value=false}
}
watch(()=>props.revision,reset,{immediate:true})
watch(search,()=>{
  ++ticket
  clearTimeout(timer)
  loading.value=true
  timer=setTimeout(reset,250)
})
function choose(key){
  frame.value=frame.value===key?'':key
  reset()
}
const failed=ref(false)
async function play(key){
  const id=++previewID
  clearTimeout(finish)
  playing.value=false
  preview.value=key
  failed.value=false
  pending.value=true
  try{
    const img=new Image()
    img.src=sprites[key]
    await img.decode()
    if(id!==previewID)return
    playing.value=true
    finish=setTimeout(()=>{playing.value=false},5000)
  }catch{if(id===previewID)failed.value=true}
  finally{if(id===previewID)pending.value=false}
}
onUnmounted(()=>{++ticket;++previewID;clearTimeout(timer);clearTimeout(finish)})
</script>
<template>
  <section class="overview">
    <div class="heading">
      <h2>กรอบที่แสดงบน VS · {{ total.toLocaleString() }} คน</h2>
      <button v-if="frame" @click="choose(frame)">ดูทุกกรอบ ×</button>
    </div>
    <p v-if="!enabled">ปิดการแสดงกรอบอยู่ คะแนนและสิทธิ์ VIP ยังคงเดิม</p>
    <div class="distribution">
      <button v-for="(label,key) in labels" :key="key" :aria-pressed="frame===key" @click="choose(key)">
        <img v-if="frames[key]" :src="frames[key]" alt="">
        <span v-else class="empty">—</span>
        <span>{{ label }}<b>{{ (data.counts[key]||0).toLocaleString() }}</b></span>
      </button>
    </div>
    <div class="content">
      <section class="panel board">
        <div class="heading">
          <h2>คะแนนสมาชิก</h2>
          <input v-model="search" type="search" placeholder="ค้นหาชื่อหรือรหัส" aria-label="ค้นหาชื่อหรือรหัส">
        </div>
        <p v-if="error" role="alert">{{ error }} <button @click="reset">ลองอีกครั้ง</button></p>
        <p v-else-if="loading" role="status">กำลังโหลด…</p>
        <p v-else-if="!data.items.length">{{ total?'ไม่พบสมาชิกตามเงื่อนไข':'ยังไม่มีสมาชิก' }}</p>
        <template v-else>
          <table>
            <thead><tr><th>สมาชิก</th><th>คะแนน</th><th>แรงค์คะแนน</th><th>กรอบ VS</th></tr></thead>
            <tbody><tr v-for="m in data.items" :key="m.id">
              <td><b>{{ m.name }}</b><small>{{ m.id }}</small></td>
              <td>{{ m.points.toLocaleString('th-TH',{maximumFractionDigits:4}) }}</td>
              <td data-label="แรงค์">{{ labels[m.tier] || 'ยังไม่มีแรงค์' }}</td>
              <td data-label="กรอบ" :class="{royal:m.frame==='vip'}">{{ labels[m.frame] }}</td>
            </tr></tbody>
          </table>
          <div class="paging">
            <span>{{ data.total }} คน · หน้า {{ page }} / {{ Math.ceil(data.total/20) }}</span>
            <button :disabled="page===1" @click="page--;load()">ก่อนหน้า</button>
            <button :disabled="page*20>=data.total" @click="page++;load()">ถัดไป</button>
          </div>
        </template>
      </section>
      <aside class="panel">
        <h2>ตัวอย่างแอนิเมชัน</h2>
        <div class="stage" :class="preview">
          <strong>{{ preview==='vip'?'สิงโตจักรพรรดิ':'หมาป่าคริสตัล' }}</strong>
          <RankRunner v-if="playing" :key="previewID" :tier="preview"/>
          <div v-else class="still" :style="{backgroundImage:'url('+sprites[preview]+')'}"></div>
        </div>
        <div class="controls">
          <button v-for="key in ['vip','platinum']" :key="key" :aria-pressed="preview===key" @click="play(key)">▷ {{ labels[key] }}</button>
        </div>
        <small v-if="failed">โหลดตัวอย่างไม่ได้ กดเพื่อเล่นอีกครั้ง</small>
        <small v-else>{{ pending?'กำลังโหลด…':'ตัวอย่างไม่มีเสียงและไม่เรียกคิวจริง' }}</small>
      </aside>
    </div>
  </section>
</template>
<style scoped>
.overview,.board,aside{min-width:0}
.heading,.controls,.paging{display:flex;flex-wrap:wrap;align-items:center;gap:8px;justify-content:space-between}
h2{font-weight:700}
button,input{border:1px solid #81968d55;border-radius:9px;padding:8px 12px;background:transparent;color:inherit;max-width:100%}
button:hover{border-color:#209a83}
button[aria-pressed=true]{background:#126752;color:white;border-color:#126752}
button:disabled{opacity:.45}
.distribution{display:grid;grid-template-columns:repeat(6,minmax(0,1fr));gap:10px;margin:12px 0 20px}
.distribution button{display:flex;align-items:center;gap:12px;text-align:left;font-size:13px;padding:13px 10px;background-color:var(--paper)}
.distribution button[aria-pressed=true]{background:#126752}
.distribution b{display:block;font-size:24px;line-height:1.25;font-variant-numeric:tabular-nums}
.distribution img,.empty{width:42px;aspect-ratio:2/3}
.empty{display:grid;place-items:center;border:1px dashed #799084;border-radius:5px}
.content{display:grid;grid-template-columns:minmax(0,1fr) 28%;align-items:start;gap:16px}
.panel{padding:18px;background:var(--paper);border:1px solid #81968d44;border-radius:14px}
table{border-collapse:collapse;width:100%;margin:12px 0;font-size:14px;table-layout:fixed}
th,td{text-align:right;padding:12px 4px;overflow-wrap:anywhere;border-bottom:1px solid #81968d33}
th:first-child,td:first-child{width:36%;text-align:left}
small,th,.paging{font-size:12px;font-weight:500;opacity:.8}
small{display:block}
.royal{color:#a57315;font-weight:800}
.paging span{margin-right:auto}
.stage{height:168px;position:relative;overflow:hidden;color:white;border-radius:10px;margin:12px 0;text-align:center;padding:14px;background:radial-gradient(ellipse at bottom,#643478,#171024 83%)}
.stage.platinum{background:radial-gradient(ellipse at bottom,#16628e,#081828 83%)}
.stage .runner{inset:32% 0 8%}
.still{position:absolute;width:88%;left:6%;bottom:12%;aspect-ratio:3;background-size:200% 400%}
.controls{margin-bottom:10px}
.controls button{flex:auto;font-size:13px}
@media(max-width:1060px){.distribution{grid-template-columns:repeat(3,minmax(0,1fr))}.content{grid-template-columns:1fr}aside{grid-row:1}.stage{height:130px}.still{width:min(88%,228px);left:50%;transform:translateX(-50%)}}
@media(max-width:640px){
.distribution{grid-template-columns:repeat(2,minmax(0,1fr))}
.distribution img,.empty{width:32px}
.panel{padding:12px}
input{width:100%}
thead{display:none}
tr{display:grid;grid-template-columns:1fr 1fr;padding:10px 0;border-bottom:1px solid #81968d44}
td,td:first-child{width:auto;padding:3px;border:none}
td:nth-child(3){text-align:left}
td:nth-child(2){font-weight:700}
td:nth-child(2)::after{content:' แต้ม'}
td[data-label]::before{content:attr(data-label) ' · ';opacity:.7;font-size:12px}
}
</style>
