import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import MemberSalesReport from './MemberSalesReport.vue'

describe('MemberSalesReport', () => {
  it('requests selected filters and renders fraction and net paid total', async () => {
    const apiRequest = vi.fn(async () => ({ categories: ['shuttlesSplit'], total: 1, items: [{ memberId: 'a', name: 'สมาชิกหนึ่ง', shuttlesSplit: { quantity: '1/4', amountSatang: 2000 }, totalSatang: 2000 }] }))
    const wrapper = mount(MemberSalesReport, { props: { apiRequest } })
    const dates = wrapper.findAll('input[type=date]')
    await dates[0].setValue('2026-09-01')
    await dates[1].setValue('2026-09-03')
    for (const category of ['productsRegular','productsSplit','shuttlesRegular','shuttlesUnknown','entry','booking']) await wrapper.get(`input[value=${category}]`).setValue(false)
    await wrapper.findAll('select')[0].setValue('asc')
    await wrapper.findAll('select')[1].setValue('5')
    await wrapper.get('form').trigger('submit')
    await vi.waitFor(() => expect(wrapper.text()).toContain('1/4 ลูก'))
    expect(apiRequest).toHaveBeenCalledWith('/api/admin/members/sales-report?start=2026-09-01&end=2026-09-03&categories=shuttlesSplit&order=asc&limit=5')
    expect(wrapper.text()).toContain('สมาชิกหนึ่ง')
    expect(wrapper.text()).toContain('20.00')
    expect(wrapper.findAll('th').map(th => th.text())).toEqual(['สมาชิก','ลูกแบดหาร','ยอดสุทธิ'])
  })
})
