// @vitest-environment jsdom
import { flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { setLanguage } from './i18n'
import { validateQuickTeam, validateQuickTeamSlot, quickTeamErrorMessage } from './quickTeam'
import QuickTeamModal from './components/QuickTeamModal.vue'
import LiveMatchPage from './pages/LiveMatchPage.vue'

function fixture() {
  return reactive({
    session: { id:'test-session', name:'Test', type:'liveMatch' },
    settings: { levels:['light','middle'], showWaitTimePairing:false },
    players: Array.from({length:8}, (_,i)=>({id:i+1, memberId:100+i,name:'Player '+(i+1), active:true, paid:false, games:0, coupon:false})),
    couples:[], pending:[], queue:[], live:[]
  })
}
const valid = { a1:'1', a2:'2', b1:'3', b2:'4' }

const wrappers = []
function track(wrapper) { wrappers.push(wrapper); return wrapper }
afterEach(() => {
  for (const wrapper of wrappers.splice(0)) wrapper.unmount()
  vi.useRealTimers()
  setLanguage('th')
})

describe('quick team rules', () => {
  it('uses session IDs, accepts manual teams without coupons and respects the selected level', () => {
    expect(validateQuickTeam(fixture(), valid, 'middle').match).toEqual({a1:1,a2:2,b1:3,b2:4,level:'middle'})
  })
  it.each(['','0','-1','1.2','1e2','abc','9007199254740992','100','99'])('rejects invalid or absent player number %s', value => {
    expect(validateQuickTeamSlot(fixture(), {...valid,a1:value}, 'a1')).toMatchObject({slot:'a1'})
  })
  it('rejects duplicate, inactive and paid players', () => {
    const state=fixture()
    expect(validateQuickTeamSlot(state,{...valid,a2:'1'},'a2').message).toContain('ซ้ำ')
    state.players[0].active=false
    expect(validateQuickTeamSlot(state,valid,'a1').message).toContain('ไม่ได้อยู่')
    state.players[0].active=true
    state.players[0].paid=true
    expect(validateQuickTeamSlot(state,valid,'a1').message).toContain('ชำระเงินแล้ว')
  })
  it.each(['pending','queue','live'])('rejects a busy player in %s but preserves Libero exception', phase => {
    const state=fixture()
    state[phase]=[{a1:1,a2:5,b1:6,b2:7}]
    expect(validateQuickTeamSlot(state,valid,'a1')).not.toBeNull()
    state.players[0].libero=true
    expect(validateQuickTeam(state,valid,'light').match.a1).toBe(1)
  })
  it('requires fixed pairs to be present and on the same team, and a valid level', () => {
    const state=fixture()
    state.couples=[{a:1,b:5}]
    expect(validateQuickTeam(state,valid,'light').error.message).toContain('ด้วยกัน')
    state.couples=[{a:1,b:3}]
    expect(validateQuickTeam(state,valid,'light').error.message).toContain('ทีมเดียวกัน')
    state.couples=[{a:1,b:2}]
    expect(validateQuickTeam(state,valid,'unknown').error.slot).toBe('level')
    expect(validateQuickTeam(state,valid,'light').match).toBeDefined()
  })
  it.each([401,403,409,429,500])('never exposes raw API error for HTTP %s', status => {
    const err=Object.assign(new Error('SECRET_DATABASE_ERROR'),{status})
    expect(quickTeamErrorMessage(err)).not.toContain('SECRET_DATABASE_ERROR')
  })
  it('maps known and unknown errors in both languages', () => {
    expect(quickTeamErrorMessage(new Error('ผู้เล่นในทีมต้องไม่ซ้ำกัน'))).toContain('ซ้ำ')
    expect(quickTeamErrorMessage(new TypeError('Failed to fetch'))).toContain('การเชื่อมต่อ')
    expect(quickTeamErrorMessage({code:'SESSION_VERSION_CONFLICT',message:'SESSION_VERSION_CONFLICT'})).toContain('เปลี่ยนแปลง')
    setLanguage('en')
    expect(quickTeamErrorMessage(new Error('SQL error 123'))).toBe('Could not create the team. Check pending matches and try again.')
    expect(quickTeamErrorMessage({code:'SESSION_READ_ONLY'})).toContain('read-only')
  })
})

describe('quick team modal', () => {
  const get = (wrapper, slot) => wrapper.get('[data-quick-slot="'+slot+'"]')
  async function enter(wrapper, slot, value) {
    await get(wrapper,slot).setValue(value)
    await get(wrapper,slot).trigger('keydown',{key:'Enter'})
    await flushPromises()
  }
  it('focuses four fields, submits once, closes on success and always uses the first configured level', async () => {
    const createTeam=vi.fn(async()=>{})
    const state=fixture()
    const wrapper=track(mount(QuickTeamModal,{attachTo:document.body,props:{state,createTeam}}))
    expect(document.activeElement).toBe(get(wrapper,'a1').element)
    expect(wrapper.find('select').exists()).toBe(false)
    await enter(wrapper,'a1','1')
    expect(document.activeElement).toBe(get(wrapper,'a2').element)
    await enter(wrapper,'a2','2')
    expect(document.activeElement).toBe(get(wrapper,'b1').element)
    await enter(wrapper,'b1','3')
    expect(document.activeElement).toBe(get(wrapper,'b2').element)
    await enter(wrapper,'b2','4')
    expect(createTeam).toHaveBeenCalledExactlyOnceWith({a1:1,a2:2,b1:3,b2:4,level:'light'})
    expect(wrapper.emitted('close')).toHaveLength(1)
    state.settings.levels=['middle','light']
    const reopened=track(mount(QuickTeamModal,{attachTo:document.body,props:{state,createTeam}}))
    for(const slot of ['a1','a2','b1','b2']) expect(get(reopened,slot).element.value).toBe('')
    await enter(reopened,'a1','5');await enter(reopened,'a2','6');await enter(reopened,'b1','7');await enter(reopened,'b2','8')
    expect(createTeam).toHaveBeenNthCalledWith(2,{a1:5,a2:6,b1:7,b2:8,level:'middle'})
    expect(reopened.emitted('close')).toHaveLength(1)
  })
  it('shows center alert and retains other entries and focuses invalid field', async () => {
    const createTeam=vi.fn(async()=>{})
    const wrapper=track(mount(QuickTeamModal,{attachTo:document.body,props:{state:fixture(),createTeam}}))
    await enter(wrapper,'a1','1')
    await enter(wrapper,'a2','99')
    expect(wrapper.get('.quick-team-toast[role="alert"]').text()).toContain('#99')
    expect(get(wrapper,'a1').element.value).toBe('1')
    expect(document.activeElement).toBe(get(wrapper,'a2').element)
    expect(createTeam).not.toHaveBeenCalled()
    expect(wrapper.emitted('close')).toBeUndefined()
    await enter(wrapper,'a2','2');await enter(wrapper,'b1','3');await enter(wrapper,'b2','4')
    expect(createTeam).toHaveBeenCalledTimes(1)
    expect(wrapper.emitted('close')).toHaveLength(1)
  })
  it.each([
    ['', 'กรุณากรอกเลขผู้เล่น'], ['0', 'จำนวนเต็มมากกว่า 0'], ['-1', 'จำนวนเต็มมากกว่า 0'],
    ['1.5', 'จำนวนเต็มมากกว่า 0'], ['1e2', 'จำนวนเต็มมากกว่า 0'], ['abc', 'จำนวนเต็มมากกว่า 0'],
    ['9007199254740992', 'จำนวนเต็มมากกว่า 0'], ['99', 'ไม่พบผู้เล่นเลข #99'], ['1', 'ถูกเลือกซ้ำ']
  ])('shows a readable toast, highlights and focuses the bad second field for %s', async (value,message) => {
    const createTeam=vi.fn()
    const wrapper=track(mount(QuickTeamModal,{attachTo:document.body,props:{state:fixture(),createTeam}}))
    await enter(wrapper,'a1','1')
    await enter(wrapper,'a2',value)
    expect(wrapper.get('.quick-team-toast[role="alert"]').text()).toContain(message)
    expect(get(wrapper,'a2').attributes('aria-invalid')).toBe('true')
    expect(document.activeElement).toBe(get(wrapper,'a2').element)
    expect(get(wrapper,'a1').element.value).toBe('1')
    expect(createTeam).not.toHaveBeenCalled()
    await get(wrapper,'a2').setValue('2')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(get(wrapper,'a2').attributes('aria-invalid')).toBeUndefined()
  })
  it.each([
    ['inactive', state=>{state.players[1].active=false}, 'ไม่ได้อยู่ในรายชื่อ'],
    ['paid', state=>{state.players[1].paid=true}, 'ชำระเงินแล้ว'],
    ['queue', state=>{state.queue=[{a1:2,a2:5,b1:6,b2:7}]}, 'คิวรอลงสนาม'],
    ['live', state=>{state.live=[{a1:2,a2:5,b1:6,b2:7}]}, 'กำลังแข่งขัน'],
    ['pending', state=>{state.pending=[{a1:2,a2:5,b1:6,b2:7}]}, 'ทีมรอยืนยัน'],
    ['fixed pair missing', state=>{state.couples=[{a:2,b:8}]}, 'เลือกมาด้วยกัน'],
    ['fixed pair split', state=>{state.couples=[{a:2,b:3}]}, 'อยู่ทีมเดียวกัน'],
    ['no default level', state=>{state.settings.levels=[]}, 'ไม่พบระดับมือเริ่มต้น']
  ])('shows the correct toast on submit for %s', async (name,arrange,message) => {
    const state=fixture();arrange(state)
    const createTeam=vi.fn()
    const wrapper=track(mount(QuickTeamModal,{attachTo:document.body,props:{state,createTeam}}))
    for (const [slot,value] of Object.entries(valid)) await get(wrapper,slot).setValue(value)
    await wrapper.get('form').trigger('submit');await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain(message)
    expect(createTeam).not.toHaveBeenCalled()
    expect(get(wrapper,'a2').element.value).toBe('2')
    expect(document.activeElement).not.toBe(document.body)
  })
  it.each([
    [{status:401}, 'หมดอายุ'], [{status:403}, 'ไม่มีสิทธิ์'], [{status:409}, 'เปลี่ยนแปลง'],
    [{status:409,code:'SESSION_READ_ONLY'}, 'ย้อนหลัง'], [{status:429}, 'ถี่เกินไป'],
    [{status:500}, 'สร้างทีมไม่สำเร็จ'], [{status:400,message:'ผู้เล่นในทีมต้องไม่ซ้ำกัน'}, 'ไม่ซ้ำกัน'],
    [new TypeError('Failed to fetch'), 'การเชื่อมต่อ']
  ])('shows human-friendly server error in the center and preserves input (%j)', async (error,message) => {
    const createTeam=vi.fn(async()=>{throw Object.assign(new Error('SECRET_INTERNAL_CODE'),error)})
    if (error instanceof TypeError) createTeam.mockRejectedValue(error)
    const wrapper=track(mount(QuickTeamModal,{attachTo:document.body,props:{state:fixture(),createTeam}}))
    for (const [slot,value] of Object.entries(valid)) await get(wrapper,slot).setValue(value)
    await wrapper.get('form').trigger('submit');await flushPromises()
    const toast=wrapper.get('.quick-team-toast[role="alert"]').text()
    expect(toast).toContain(message)
    expect(toast).not.toContain('SECRET_INTERNAL_CODE')
    expect(wrapper.emitted('close')).toBeUndefined()
    for (const [slot,value] of Object.entries(valid)) expect(get(wrapper,slot).element.value).toBe(value)
  })
  it('locks duplicate submissions and retains all fields on server failure', async () => {
    let reject
    const createTeam=vi.fn(()=>new Promise((resolve,fail)=>{reject=fail}))
    const wrapper=track(mount(QuickTeamModal,{attachTo:document.body,props:{state:fixture(),createTeam}}))
    for(const [slot,value] of Object.entries(valid)) await get(wrapper,slot).setValue(value)
    await get(wrapper,'b2').trigger('keydown',{key:'Enter'})
    await get(wrapper,'b2').trigger('keydown',{key:'Enter',repeat:true})
    await wrapper.get('form').trigger('submit')
    expect(createTeam).toHaveBeenCalledTimes(1)
    reject(Object.assign(new Error('ERR_INTERNAL'),{status:500}))
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).not.toContain('ERR_INTERNAL')
    expect(get(wrapper,'b2').element.value).toBe('4')
    expect(get(wrapper,'a1').element.value).toBe('1')
    expect(document.activeElement).toBe(get(wrapper,'b2').element)
  })
  it('blocks read-only submission and closes with Escape when idle', async () => {
    const createTeam=vi.fn()
    const wrapper=track(mount(QuickTeamModal,{props:{state:fixture(),createTeam,isSessionReadOnly:true}}))
    await wrapper.get('form').trigger('submit')
    expect(createTeam).not.toHaveBeenCalled()
    await wrapper.get('.lineup-overlay').trigger('keydown',{key:'Escape'})
    expect(wrapper.emitted('close')).toBeTruthy()
  })
})

describe('Spacebar shortcut in pairing page', () => {
  function mountPage(extra={}) {
    return track(mount(LiveMatchPage,{attachTo:document.body,props:{state:fixture(),ui:{},matchLevelLabel:()=>'',randomMatch:()=>{},confirmPendingMatch:()=>{},cancelPendingMatch:()=>{},playerName:()=>'',createQuickManualMatch:vi.fn(),...extra}}))
  }
  function press(key=' ',extra={}) {
    window.dispatchEvent(new KeyboardEvent('keydown',{key,code:key===' '?'Space':'KeyA',bubbles:true,cancelable:true,...extra}))
  }
  it('opens only after three distinct consecutive presses and removes listener on close/unmount', async () => {
    setLanguage('th')
    const wrapper=mountPage()
    press();press();await flushPromises()
    expect(wrapper.findComponent(QuickTeamModal).exists()).toBe(false)
    press();await flushPromises()
    expect(wrapper.findComponent(QuickTeamModal).exists()).toBe(true)
    await wrapper.findComponent(QuickTeamModal).get('.lineup-overlay').trigger('keydown',{key:'Escape'})
    expect(wrapper.findComponent(QuickTeamModal).exists()).toBe(false)
    press();press();await flushPromises()
    expect(wrapper.findComponent(QuickTeamModal).exists()).toBe(false)
  })
  it('closes the actual pairing modal after successful Enter, but keeps it open on failure', async () => {
    const createQuickManualMatch=vi.fn()
      .mockRejectedValueOnce(Object.assign(new Error('ERR_INTERNAL'),{status:500}))
      .mockResolvedValueOnce(undefined)
    const wrapper=mountPage({createQuickManualMatch})
    press();press();press();await flushPromises()
    const modal=wrapper.findComponent(QuickTeamModal)
    for (const [slot,value] of Object.entries(valid)) await modal.get(`[data-quick-slot="${slot}"]`).setValue(value)
    await modal.get('[data-quick-slot="b2"]').trigger('keydown',{key:'Enter'})
    await flushPromises()
    expect(wrapper.findComponent(QuickTeamModal).exists()).toBe(true)
    expect(modal.get('[role="alert"]').text()).toContain('สร้างทีมไม่สำเร็จ')
    await modal.get('[data-quick-slot="b2"]').trigger('keydown',{key:'Enter'})
    await flushPromises()
    expect(wrapper.findComponent(QuickTeamModal).exists()).toBe(false)
    expect(createQuickManualMatch).toHaveBeenCalledTimes(2)
  })
  it('ignores interruptions, holding Spacebar, modifiers and elapsed time', async () => {
    vi.useFakeTimers()
    const wrapper=mountPage()
    press();press();press('a');press();press(' ',{repeat:true});press(' ',{ctrlKey:true});press();press()
    vi.advanceTimersByTime(1100);press();await Promise.resolve()
    expect(wrapper.findComponent(QuickTeamModal).exists()).toBe(false)
  })
  it('ignores typing in an editable element and another modal or read-only session', async () => {
    const wrapper=mountPage()
    const input=document.createElement('input')
    document.body.appendChild(input)
    for(let i=0;i<3;i++)input.dispatchEvent(new KeyboardEvent('keydown',{key:' ',code:'Space',bubbles:true}))
    input.remove()
    await flushPromises()
    expect(wrapper.findComponent(QuickTeamModal).exists()).toBe(false)
    await wrapper.setProps({ui:{showManualTeamModal:true}})
    for(let i=0;i<3;i++)press()
    await flushPromises()
    expect(wrapper.findComponent(QuickTeamModal).exists()).toBe(false)
    await wrapper.setProps({ui:{},isSessionReadOnly:true})
    for(let i=0;i<3;i++)press()
    await flushPromises()
    expect(wrapper.findComponent(QuickTeamModal).exists()).toBe(false)
  })
})
