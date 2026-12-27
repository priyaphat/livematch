import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import PublicProfilePage from './PublicProfilePage.vue'

describe('PublicProfilePage', () => {
  it('shows logout for an authenticated member', async () => {
    const apiRequest = vi.fn().mockResolvedValue({
      member: { name: 'ผู้ทดสอบ', email: 'user@example.com', active: true },
      bookingToken: 'tenant-token',
      bookings: [],
      payments: [],
      matches: [],
      serverNow: new Date().toISOString(),
    })
    const wrapper = mount(PublicProfilePage, {
      props: { apiRequest, token: 'profile-token', theme: 'light' },
    })
    await flushPromises()
    expect(wrapper.get('button.booking-secondary-button').text()).toContain('ออกจากระบบ')
    wrapper.unmount()
  })

  it('loads profile history one page at a time', async () => {
    const apiRequest = vi.fn((url) => {
      const page = Number(new URL(url, 'http://localhost').searchParams.get('bookingPage') || 1)
      return Promise.resolve({
        member: { name: 'ผู้ทดสอบ', email: 'user@example.com', active: true },
        bookingToken: 'tenant-token',
        bookings: [{ id: `booking-${page}`, courtName: `สนามหน้า ${page}`, startAt: '2026-07-23T18:00:00+07:00', endAt: '2026-07-23T19:00:00+07:00', status: 'confirmed', totalPriceThb: 100 }],
        payments: [],
        matches: [],
        pagination: {
          bookings: { page, pageSize: 10, total: 11 },
          payments: { page: 1, pageSize: 10, total: 0 },
          matches: { page: 1, pageSize: 10, total: 0 },
        },
        serverNow: new Date().toISOString(),
      })
    })
    const wrapper = mount(PublicProfilePage, {
      props: { apiRequest, token: 'profile-token', theme: 'light' },
    })
    await flushPromises()
    expect(wrapper.text()).toContain('สนามหน้า 1')
    const next = wrapper.find('.profile-pager').findAll('button').find((button) => button.text() === 'ถัดไป')
    await next.trigger('click')
    await flushPromises()
    expect(apiRequest.mock.calls.at(-1)[0]).toContain('bookingPage=2')
    expect(wrapper.text()).toContain('สนามหน้า 2')
    wrapper.unmount()
  })

  it('keeps an existing long Google name while saving another field and limits a changed name', async () => {
    const legacyName = 'ชื่อสมาชิกจาก Google ที่ยาวเกินสามสิบตัวอักษรและต้องเก็บไว้'
    const apiRequest = vi.fn((url, options = {}) => {
      if (options.method === 'PATCH') return Promise.resolve({ status: 'ok' })
      return Promise.resolve({
        member: { name: legacyName, phone: '0812345678', email: 'user@example.com', active: true },
        bookings: [], payments: [], matches: [], pagination: {}, serverNow: new Date().toISOString(),
      })
    })
    const wrapper = mount(PublicProfilePage, { props: { apiRequest, token: 'profile-token', theme: 'light' } })
    await flushPromises()
    const fields = wrapper.findAll('.booking-field input')
    await fields[1].setValue('0899999999')
    await wrapper.get('form.profile-editor').trigger('submit')
    await flushPromises()
    const patchCall = apiRequest.mock.calls.find(([, options]) => options?.method === 'PATCH')
    expect(JSON.parse(patchCall[1].body).name).toBe(legacyName)

    await fields[0].setValue('ก'.repeat(31))
    expect(wrapper.text()).toContain('ชื่อสมาชิกต้องไม่เกิน 30 ตัวอักษร')
    expect(wrapper.find('button.booking-primary-button').attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('keeps an unsaved profile edit when changing history pages', async () => {
    const apiRequest = vi.fn().mockResolvedValue({
      member: { id: 'member-1', name: 'ชื่อเดิม', phone: '0812345678', email: 'user@example.com' },
      bookings: [], payments: [], matches: [],
      pagination: { bookings: { total: 11, pageSize: 10 } },
    })
    const wrapper = mount(PublicProfilePage, { props: { apiRequest, token: 'profile-token', theme: 'light' } })
    await flushPromises()
    const name = wrapper.findAll('.booking-field input')[0]
    await name.setValue('กำลังแก้ไข')
    await wrapper.find('.profile-pager').findAll('button')[1].trigger('click')
    await flushPromises()
    expect(name.element.value).toBe('กำลังแก้ไข')
    await wrapper.find('.profile-form-actions button').trigger('click')
    expect(name.element.value).toBe('ชื่อเดิม')
    wrapper.unmount()
  })

  it('uploads a booking slip using the same multipart request as public booking', async () => {
    vi.stubGlobal('createImageBitmap', vi.fn(async () => ({ width: 320, height: 420, close: vi.fn() })))
    const apiRequest = vi.fn((url, options = {}) => {
      if (options.method === 'POST') return Promise.resolve({ status: 'pending_review' })
      return Promise.resolve({
        member: { id: 'member-1', name: 'ผู้ทดสอบ', phone: '0812345678', email: 'user@example.com' },
        bookingToken: 'tenant-token',
        bookings: [{ id: 'booking-1', courtName: 'สนาม 1', status: 'hold', totalPriceThb: 120, holdExpiresAt: new Date(Date.now() + 300000).toISOString() }],
        payments: [], matches: [],
      })
    })
    const wrapper = mount(PublicProfilePage, { props: { apiRequest, token: 'profile-token', theme: 'light' } })
    await flushPromises()
    const input = wrapper.get('.profile-booking-row input[type=file]')
    const file = new File([new Uint8Array([1, 2, 3])], 'slip.png', { type: 'image/png' })
    Object.defineProperty(input.element, 'files', { value: [file], configurable: true })
    await input.trigger('change')
    await flushPromises()
    const [url, options] = apiRequest.mock.calls.find(([, opts]) => opts?.method === 'POST')
    expect(url).toBe('/api/public-booking/tenant-token/slip/booking-1')
    expect(options.body).toBeInstanceOf(FormData)
    expect(options.body.get('slip').name).toBe('slip.png')
    wrapper.unmount()
    vi.unstubAllGlobals()
  })
})
