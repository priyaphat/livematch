import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import BookingPricingEditor from './BookingPricingEditor.vue'

const courts = [
  { id: 'a', name: 'สนาม A', active: true, pricePerInterval: 80, slotPrices: { '1:1080': 120 } },
  { id: 'b', name: 'สนาม B', active: true, pricePerInterval: 100, slotPrices: { '1:1080': 210 } },
]

function mountEditor(settings = {}, items = courts) {
  const apiRequest = vi.fn().mockResolvedValue({ status: 'ok' })
  const wrapper = mount(BookingPricingEditor, {
    props: { courts: items, settings: { useSamePrice: false, intervalMinutes: 30, ...settings }, slots: [1080, 1110], apiRequest },
  })
  return { wrapper, apiRequest }
}

describe('BookingPricingEditor', () => {
  it('saves a single shared price without discarding individual prices', async () => {
    const { wrapper, apiRequest } = mountEditor()
    await wrapper.get('.court-mode-toggle input').setValue(true)
    await wrapper.get('.court-shared-price input').setValue(140)
    await wrapper.get('.court-save-bar .court-primary').trigger('click')
    await flushPromises()
    const [, options] = apiRequest.mock.calls[0]
    expect(JSON.parse(options.body)).toEqual({
      useSamePrice: true,
      sharedPrice: 140,
      prices: { a: { '1:1080': 120 }, b: { '1:1080': 210 } },
    })
    wrapper.unmount()
  })

  it('previews the stored original base prices when returning to separate pricing', async () => {
    const { wrapper } = mountEditor({ useSamePrice: true }, courts.map(court => ({
      ...court, pricePerInterval: 140, separatePricePerInterval: court.pricePerInterval,
    })))
    await wrapper.get('.court-mode-toggle input').setValue(false)
    const inputs = wrapper.findAll('.court-price-cell input')
    expect(inputs.map(input => input.attributes('placeholder'))).toEqual(['80', '100', '80', '100'])
    expect(inputs[0].element.value).toBe('120')
    wrapper.unmount()
  })

  it('keeps explicit zero prices distinct from the base price and supports cancelling changes', async () => {
    const { wrapper, apiRequest } = mountEditor()
    const cell = wrapper.get('.court-price-cell input')
    await cell.setValue('0')
    expect(cell.element.value).toBe('0')
    expect(wrapper.get('.court-price-cell').classes()).toContain('is-custom')
    await wrapper.get('.court-save-bar .court-secondary').trigger('click')
    expect(cell.element.value).toBe('120')
    expect(apiRequest).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})
