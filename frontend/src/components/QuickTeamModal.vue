<script setup>
import { nextTick, onBeforeUnmount, reactive, ref } from 'vue'
import { Check, Keyboard, X } from '@lucide/vue'
import { t, uiText } from '../i18n'
import { useLineupDialog } from './useLineupDialog'
import { quickTeamSlots, quickTeamPlayer, validateQuickTeamSlot, validateQuickTeam, quickTeamErrorMessage } from '../quickTeam'

const props = defineProps({
  state: { type: Object, required: true },
  createTeam: { type: Function, required: true },
  isSessionReadOnly: { type: Boolean, default: false }
})
const emit = defineEmits(['close'])
const overlay = useLineupDialog('[data-quick-slot="a1"]')
const values = reactive({ a1: '', a2: '', b1: '', b2: '' })
const submitting = ref(false)
const toast = ref('')
const invalidSlot = ref('')
let toastTimer
let disposed = false

function focusSlot(slot) {
  nextTick(() => {
    const field = overlay.value?.querySelector('[data-quick-slot="' + slot + '"]')
    field?.focus()
    field?.select?.()
  })
}
function clearToast() {
  window.clearTimeout(toastTimer)
  toast.value = ''
}
function showError(error) {
  clearToast()
  toast.value = error.message
  invalidSlot.value = quickTeamSlots.includes(error.slot) ? error.slot : ''
  toastTimer = window.setTimeout(() => { toast.value = '' }, 4200)
  focusSlot(invalidSlot.value || 'b2')
}
function close() {
  if (!submitting.value) emit('close')
}
function onInput(slot) {
  clearToast()
  if (invalidSlot.value === slot) invalidSlot.value = ''
}
function advance(event, slot) {
  if (event.repeat || event.isComposing || submitting.value) return
  const error = validateQuickTeamSlot(props.state, values, slot)
  if (error) { showError(error); return }
  const index = quickTeamSlots.indexOf(slot)
  if (index === quickTeamSlots.length - 1) { void submit(); return }
  focusSlot(quickTeamSlots[index + 1])
}
async function submit() {
  if (submitting.value) return
  if (props.isSessionReadOnly) {
    showError({ message: t('Session นี้เปิดดูย้อนหลังได้เท่านั้น', 'This session is read-only.') })
    return
  }
  const level = props.state.settings?.levels?.[0] || ''
  const { error, match } = validateQuickTeam(props.state, values, level)
  if (error) { showError(error); return }
  clearToast()
  invalidSlot.value = ''
  submitting.value = true
  try {
    await props.createTeam(match)
    if (disposed) return
    emit('close')
  } catch (submitError) {
    if (disposed) return
    const current = validateQuickTeam(props.state, values, props.state.settings?.levels?.[0] || '').error
    showError({ slot: current?.slot || 'b2', message: current?.message || quickTeamErrorMessage(submitError) })
  } finally {
    submitting.value = false
  }
}
onBeforeUnmount(() => { disposed = true; window.clearTimeout(toastTimer) })
</script>

<template>
  <div ref="overlay" class="lineup-overlay match-dialog-backdrop fixed inset-0 z-50 grid place-items-end bg-black/45 p-3 sm:place-items-center" @click.self="close" @keydown.esc.stop.prevent="close">
    <section role="dialog" aria-modal="true" :aria-label="t('สร้างทีมรวดเร็ว', 'Quick team')" class="lineup-panel quick-team-panel w-full max-w-2xl overflow-hidden rounded-xl border border-stone-200 bg-white dark:border-stone-700 dark:bg-stone-900">
      <header class="quick-team-header">
        <div class="min-w-0">
          <h2><Keyboard class="h-6 w-6 shrink-0" />{{ t('สร้างทีมรวดเร็ว', 'Quick team') }}</h2>
          <p>{{ t('กรอกเลขสมาชิก แล้วกด Enter ทีละช่อง', 'Enter each player number and press Enter.') }}</p>
        </div>
        <button type="button" class="quick-team-close" :aria-label="uiText('ปิด')" :disabled="submitting" @click="close"><X class="h-5 w-5" /></button>
      </header>
      <form @submit.prevent="submit">
        <div class="lineup-content grid gap-4">
          <div class="quick-team-grid">
            <fieldset v-for="side in ['a','b']" :key="side" class="quick-team-side" :class="`quick-team-side-${side}`">
              <legend>{{ uiText(side === 'a' ? 'ทีม A' : 'ทีม B') }}</legend>
              <div class="quick-team-fields">
                <label v-for="slot in quickTeamSlots.filter(item => item.startsWith(side))" :key="slot" class="quick-team-field">
                  <span class="quick-team-slot">{{ slot.toUpperCase() }}</span>
                  <input v-model="values[slot]" :data-quick-slot="slot" :aria-label="slot.toUpperCase()" :aria-invalid="invalidSlot === slot ? 'true' : undefined" type="text" inputmode="numeric" autocomplete="off" placeholder="#" :disabled="submitting" @input="onInput(slot)" @keydown.enter.stop.prevent="advance($event,slot)" />
                  <span class="quick-team-name" :class="{ 'has-player': quickTeamPlayer(state, values[slot]) }">{{ quickTeamPlayer(state, values[slot])?.name || t('เลขผู้เล่น', 'Player number') }}</span>
                </label>
              </div>
            </fieldset>
          </div>
        </div>
        <footer class="quick-team-footer">
          <button type="button" class="quick-team-cancel" :disabled="submitting" @click="close">{{ uiText('กลับ') }}</button>
          <button type="submit" class="quick-team-submit" :disabled="submitting || isSessionReadOnly"><Check class="h-5 w-5" />{{ submitting ? uiText('กำลังสร้าง...') : uiText('สร้างทีม') }}<kbd v-if="!submitting">Enter ↵</kbd></button>
        </footer>
      </form>
    </section>
    <aside v-if="toast" role="alert" class="quick-team-toast"><span class="quick-team-toast-mark" aria-hidden="true">!</span><div><strong>{{ t('สร้างทีมยังไม่ได้', 'Cannot create team yet') }}</strong><p>{{ toast }}</p></div></aside>
  </div>
</template>

<style scoped src="./lineupDialog.css"></style>
<style scoped>
.match-dialog-backdrop.lineup-overlay > .quick-team-panel {
  --quick-paper:#faf9f1;
  --quick-ink:#103732;
  --quick-line:#b6c7ba;
  --quick-muted:#536d60;
  --quick-input:#fffef9;
  background:var(--quick-paper);
  color:var(--quick-ink);
  border-radius:8px;
  max-width:31rem;
}
:global(html.dark .match-dialog-backdrop.lineup-overlay > .quick-team-panel) {
  --quick-paper:#142623;
  --quick-ink:#f4f4e9;
  --quick-line:#49695d;
  --quick-muted:#b4c8bd;
  --quick-input:#1e3630;
}
.quick-team-panel > .quick-team-header {
  display:flex; align-items:flex-start; justify-content:space-between; gap:16px;
  padding:18px 22px; color:#faf9f1; border:0;
  background:repeating-linear-gradient(119deg,transparent 0 25px,#cfe5b92a 25px 26px,transparent 26px 52px) right top / 42% 100% no-repeat,#073a35;
}
.quick-team-header h2 { display:flex; align-items:center; gap:10px; font-size:clamp(20px,4vw,26px); font-weight:850; letter-spacing:-.025em; line-height:1.25; }
.quick-team-header h2 svg { color:#dcfc65; }
.quick-team-header p { margin-top:7px; color:#d7e7da; font-size:13px; line-height:1.5; }
.quick-team-panel .quick-team-close { display:grid; flex:none; place-items:center; width:40px; height:40px; color:#faf9f1; background:#163e38; border:1px solid #789082; border-radius:5px; }
.quick-team-panel .lineup-content { padding:18px 22px; gap:0; }
.quick-team-grid { display:grid; gap:14px; }
.lineup-content .quick-team-side { padding:0; border:0; min-width:0; }
.quick-team-side legend { display:block; width:100%; padding:5px 8px; margin-bottom:8px; color:var(--quick-ink); background:color-mix(in srgb,#15937f 12%,var(--quick-paper)); border-inline-start:3px solid #15937f; font-size:14px; font-weight:850; }
.quick-team-side-b legend { border-color:#7799b9; background:color-mix(in srgb,#7799b9 15%,var(--quick-paper)); }
.quick-team-fields { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:12px; }
.quick-team-field { display:grid; grid-template-columns:1fr; align-content:start; gap:4px; min-width:0; position:relative; }
.quick-team-slot { color:var(--quick-muted); font-size:11px; font-weight:750; }
.quick-team-panel .quick-team-field input { width:100%; height:48px; min-height:44px; font-size:26px; font-weight:850; font-variant-numeric:tabular-nums; background:var(--quick-input); color:var(--quick-ink); padding:3px 10px; border:1px solid var(--quick-line); border-radius:3px; text-align:center; }
.quick-team-panel .quick-team-field input:focus { outline:2px solid #279d85; outline-offset:1px; }
.quick-team-field:focus-within .quick-team-slot { color:var(--quick-ink); }
.quick-team-panel .quick-team-field input[aria-invalid=true] { border-color:#d55d51; outline:2px solid #d55d51; outline-offset:1px; }
.quick-team-name { min-height:20px; font-size:12px; font-weight:500; color:var(--quick-muted); overflow-wrap:anywhere; line-height:1.4; text-align:center; }
.quick-team-name.has-player { font-size:14px; font-weight:750; color:var(--quick-ink); }
.quick-team-panel .quick-team-footer { display:grid; grid-template-columns:1fr 2fr; gap:10px; padding:12px 24px max(12px,env(safe-area-inset-bottom)); background:var(--quick-paper); border-color:var(--quick-line); }
.quick-team-panel .quick-team-footer button { display:flex; align-items:center; justify-content:center; gap:6px; min-height:46px; border-radius:4px; font-weight:800; }
.quick-team-panel .quick-team-cancel { border:1px solid var(--quick-line); background:var(--quick-input); color:var(--quick-ink); }
.quick-team-panel .quick-team-submit { background:#dcfc65; color:#103732; border:1px solid #bedc55; }
.quick-team-submit kbd { font-size:11px; line-height:1.4; padding:2px 5px; border:1px solid #97b349; border-radius:3px; margin-inline-start:4px; }
.quick-team-panel .quick-team-footer button:disabled { opacity:.5; }
.quick-team-toast { position:absolute; top:50%; left:50%; transform:translate(-50%,-50%); display:flex; align-items:center; gap:12px; max-width:min(90vw,480px); width:max-content; z-index:100; pointer-events:none; padding:15px 18px; border:1px solid #e99188; border-radius:6px; background:#842c28; color:#fff; box-shadow:0 12px 32px #0006; overflow-wrap:anywhere; }
.quick-team-toast-mark { flex:none; display:grid; place-items:center; width:32px; height:32px; border:1px solid #ffb5a7; border-radius:50%; font-size:22px; font-weight:850; }
.quick-team-toast strong { display:block; font-size:14px; color:#ffded5; }
.quick-team-toast p { margin-top:3px; font-size:16px; font-weight:750; line-height:1.5; color:#fff; }
@media(max-width:639px) {
  .quick-team-panel > .quick-team-header { padding:16px 14px; gap:10px; }
  .quick-team-panel .lineup-content { padding:16px 14px; }
  .quick-team-grid { gap:14px; }
  .quick-team-fields { gap:10px; }
  .quick-team-panel .quick-team-footer { padding-inline:14px; }
}
</style>
