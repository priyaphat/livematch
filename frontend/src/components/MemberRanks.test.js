import { mount,flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import MemberAdminPage from '../pages/MemberAdminPage.vue'
import MemberRanks from './MemberRanks.vue'
import MemberPrivate from './MemberPrivate.vue'
import { mascotFor } from '../mascots'
import QueueShowcase from './QueueShowcase.vue'

describe('rank and member settings',()=>{
  it.each([
    [['platinum','vip','vip'],'vip'],[['platinum','platinum'],'platinum'],[['gold','bronze'],''],[[],'']
  ])('selects one mascot for %j',(tiers,want)=>{
    expect(mascotFor(tiers.map(rank=>({rank})))).toBe(want)
  })
  it('loads the saved rules, blocks invalid tiers and saves a daily cap',async()=>{
    const apiRequest=vi.fn(async(url,opts)=>url.includes('overview')?{counts:{},items:[],total:0}:opts?{config:JSON.parse(opts.body)}:{})
    const w=mount(MemberRanks,{props:{apiRequest}})
    await flushPromises()
    const tiers=w.findAll('.tiers input')
    await tiers[1].setValue('0')
    await w.get('form').trigger('submit')
    expect(apiRequest).toHaveBeenCalledTimes(2)
    await tiers[1].setValue('100')
    const visit=w.findAll('.rules section')[0]
    await visit.get('input').setValue(true)
    await visit.findAll('input[type=checkbox]').at(-1).setValue(true)
    await visit.findAll('input[type=checkbox]').at(-1).setValue(true)
    await visit.findAll('input[type=number]').at(-1).setValue(3)
    await w.get('form').trigger('submit')
    expect(JSON.parse(apiRequest.mock.calls.find(([,o])=>o?.method==='PUT')[1].body).visit).toMatchObject({limited:true,limit:3})
    w.unmount()
  })
  it('keeps slot identifiers for fallback artwork but hides their text even for guests',async()=>{
    const match={players:[{name:'Guest',side:'A',slot:'A1'},{name:'Club',side:'B',slot:'B1',rank:'vip'}]}
    const w=mount(QueueShowcase,{props:{match,rankEnabled:true}})
    expect(w.find('small').exists()).toBe(false)
    expect(w.find('.avatar.A1').exists()).toBe(true)
    expect(w.find('.rank-vip .rank-frame').exists()).toBe(true)
    await w.setProps({rankEnabled:false,match:{players:match.players.slice(0,1)}})
    expect(w.get('small').text()).toBe('A1')
    w.unmount()
  })
  it('requires saved settings before manual evaluation and assigns VIP by ID', async()=>{
    const apiRequest=vi.fn(async(url,opts)=>{
      if(url.includes('overview'))return {counts:{vip:1},items:[],total:0}
      if(url.includes('/vip?')) return {items:[{id:'id-2',name:'QA',vip:false,tier:'gold'}]}
      if(url.endsWith('/evaluate')) return {count:12,manualAt:'2026-12-29T03:00:00Z'}
      return opts?{config:JSON.parse(opts.body)}:{}
    })
    const w=mount(MemberRanks,{props:{apiRequest}})
    await flushPromises()
    await w.get('.switch input').setValue(true)
    expect(w.get('.manual button').element.disabled).toBe(true)
    await w.get('form').trigger('submit')
    await flushPromises()
    await w.get('.manual button').trigger('click')
    await flushPromises()
    expect(w.get('[role=status]').text()).toContain('12')
    await w.findAll('nav button')[3].trigger('click')
    await flushPromises()
    await w.get('li button').trigger('click')
    await flushPromises()
    expect(apiRequest).toHaveBeenCalledWith('/api/admin/members/ranks/vip',{method:'PUT',body:JSON.stringify({id:'id-2',vip:true})})
    w.unmount()
  })
  it('only loads private details when opened and hides the ID by default',async()=>{
    const apiRequest=vi.fn(async()=>({national:'0000000000000'}))
    const w=mount(MemberPrivate,{props:{apiRequest,url:'/profile/fixture/private'}})
    expect(apiRequest).not.toHaveBeenCalled()
    w.element.open=true
    await w.trigger('toggle')
    await flushPromises()
    expect(w.get('input[type=password]').element.value).toBe('0000000000000')
    await w.get('input[type=password]').setValue('123')
    await w.get('button.save').trigger('click')
    expect(apiRequest).toHaveBeenCalledTimes(1)
    expect(w.get('[role=alert]').text()).toContain('13')
    w.unmount()
  })
  it('submits the filter for all pages only after confirmation',async()=>{
    const apiRequest=vi.fn(async url=>url==='/api/admin/member-types'?{items:[{id:'club',name:'ชมรม',active:true}]}:{items:[],total:150,page:1})
    const w=mount(MemberAdminPage,{props:{apiRequest,auth:{}}})
    await flushPromises()
    await w.findAll('button').find(b=>b.text().includes('จัดการสมาชิก')).trigger('click')
    await flushPromises()
    const dlg=w.get('[aria-label="จัดการประเภทสมาชิก"]')
    await dlg.get('input[type=checkbox]').setValue(true)
    await dlg.findAll('select').at(-1).setValue('club')
    const confirm=vi.spyOn(window,'confirm').mockReturnValueOnce(false).mockReturnValue(true)
    await dlg.get('footer button:last-child').trigger('click')
    expect(apiRequest.mock.calls.some(([url])=>url.endsWith('filtered-types'))).toBe(false)
    await dlg.get('footer button:last-child').trigger('click')
    expect(JSON.parse(apiRequest.mock.calls.find(([url])=>url.endsWith('filtered-types'))[1].body)).toMatchObject({target:'club',total:150})
    confirm.mockRestore()
    w.unmount()
  })
  it('keeps the frame on fallback and removes it when ranks are disabled',async()=>{
    const player={name:'QA',side:'A',slot:'A1',rank:'gold',avatarUrl:'/fixture.jpg'}
    const w=mount(QueueShowcase,{props:{match:{players:[player]}}})
    await w.get('img').trigger('error')
    expect(w.find('.avatar').exists()).toBe(true)
    expect(w.find('.rank-gold .rank-frame').exists()).toBe(true)
    await w.setProps({match:{players:[{...player,rank:''}]}})
    expect(w.find('.rank-frame').exists()).toBe(false)
    w.unmount()
  })
})
