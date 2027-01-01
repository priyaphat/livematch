import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import QueuePage from './QueuePage.vue'

const baseProps = (availability) => ({
  state: {
    settings: { shuttleBrands: [{ id: 'victor', name: 'Victor No.1', priceSatang: 10000, active: true }] },
    shuttleStockAvailability: [availability],
    queue: [{ id: 7, a1: 1, a2: 2, b1: 3, b2: 4, level: 'กลาง' }],
    players: [1, 2, 3, 4].map((id) => ({ id, name: `ผู้เล่น ${id}` })),
  },
  forms: { matchCourts: { 7: 'สนาม 1' }, matchShuttleBrands: {} },
  matchLevelLabel: () => 'กลาง',
  openQueueQr: vi.fn(),
  startMatch: vi.fn(),
  announceQueuedMatch: vi.fn(),
  cancelQueuedMatch: vi.fn(),
  playerName: (id) => `ผู้เล่น ${id}`,
  availableCourtNames: ['สนาม 1'],
  activeShuttleBrands: () => [{ id: 'victor', name: 'Victor No.1', priceSatang: 10000, active: true }],
  saveSettings: vi.fn(),
  isSessionReadOnly: false,
})

describe('QueuePage shuttle stock', () => {
  it('shows remaining stock and starts a single available brand directly', async () => {
    const props = baseProps({ brandId: 'victor', linked: true, availableQuantity: 3, selectable: true })
    const wrapper = mount(QueuePage, { props })
    const start = wrapper.findAll('button').find((button) => button.text().trim() === 'เริ่ม')
    await start.trigger('click')
    expect(props.startMatch).toHaveBeenCalledWith(props.state.queue[0], 'สนาม 1')
  })

  it('opens the selector and disables a linked brand when stock is empty', async () => {
    const props = baseProps({ brandId: 'victor', linked: true, availableQuantity: 0, selectable: false, code: 'POS_SHUTTLE_OUT_OF_STOCK' })
    const wrapper = mount(QueuePage, { props })
    const start = wrapper.findAll('button').find((button) => button.text().includes('เริ่ม'))
    await start.trigger('click')
    expect(wrapper.text()).toContain('สินค้าหมด')
    const brandButton = wrapper.findAll('button').find((button) => button.text().includes('Victor No.1'))
    expect(brandButton.attributes('disabled')).toBeDefined()
    expect(props.startMatch).not.toHaveBeenCalled()
  })
})

it('shows a court prompt for a fresh queue entry and enables actions after selection', async () => {
  const props = baseProps({ brandId: 'victor', selectable: true })
  props.forms.matchCourts = {}
  props.availableCourtNames = ['สนาม 5', 'สนาม 6']
  const wrapper = mount(QueuePage, { props })
  const court = wrapper.get('select')
  const start = wrapper.findAll('button').find(button => button.text() === 'เริ่ม')
  expect(court.element.selectedOptions[0].textContent).toBe('เลือกสนาม')
  expect(start.element.disabled).toBe(true)
  await court.setValue('สนาม 6')
  expect(props.forms.matchCourts[7]).toBe('สนาม 6')
  expect(start.element.disabled).toBe(false)
  await wrapper.findAll('button').find(button => button.text() === 'ประกาศชื่อ').trigger('click')
  expect(props.announceQueuedMatch).toHaveBeenCalledWith(props.state.queue[0], 'สนาม 6')
  expect(props.startMatch).not.toHaveBeenCalled()
  await start.trigger('click')
  expect(props.startMatch).toHaveBeenCalledWith(props.state.queue[0], 'สนาม 6')
  wrapper.unmount()
})

it('shows small wait labels only for timed players when queue timing is enabled', async () => {
  const props = baseProps({ brandId: 'victor', selectable: true })
  props.state.settings.showWaitTimeQueue = false
  props.state.settings.showWaitTimePlayers = true
  props.state.players[0].waitStartedAt = new Date(Date.now() - 2056 * 60000).toISOString()
  props.state.players[1].waitStartedAt = new Date().toISOString()
  const wrapper = mount(QueuePage, { props })
  const lineup = wrapper.get('article h2')
  expect(lineup.findAll('small')).toHaveLength(0)
  for (const player of props.state.players) expect(lineup.text()).toContain(player.name)
  await wrapper.setProps({ state: { ...props.state, settings: { ...props.state.settings, showWaitTimeQueue: true } } })
  expect(lineup.findAll('small').map(label => label.text())).toEqual(['· 2056 นาที', '· 0 นาที'])
  expect(props.state.settings.showWaitTimePlayers).toBe(true)
  wrapper.unmount()
})
