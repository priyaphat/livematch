import { mount } from '@vue/test-utils'
import { expect, it, vi } from 'vitest'
import HistoryPage from './HistoryPage.vue'

it.each(['scores', 'cancelled', 'readonly', 'editable'])('keeps result controls protected for %s', async mode => {
  const match = { id: 7, court: 1, a1: 1, b1: 2, shuttles: 2, note: 'Check this game',
    status: mode === 'cancelled' ? 'cancelled' : 'finished',
    scores: mode === 'scores' ? [{ a: 21, b: 9 }, { a: 21, b: 18 }] : [] }
  const updateHistoryWinner = vi.fn()
  const wrapper = mount(HistoryPage, { props: {
    state: { session: { name: 'Test' }, history: [match], settings: {} },
    isSessionReadOnly: mode === 'readonly', playerName: String, updateHistoryWinner
  } })
  const row = wrapper.get('[data-testid="match-history-item"]')
  const toggle = row.get('.score-line')
  expect(toggle.attributes('aria-expanded')).toBe('false')
  await toggle.trigger('click')
  expect(row.get('select').isVisible()).toBe(true)
  expect(row.get('select').element.disabled).toBe(mode !== 'editable')
  expect(row.get('.score-detail button').element.disabled).toBe(['cancelled','readonly'].includes(mode))
  await toggle.trigger('click')
  expect(toggle.attributes('aria-expanded')).toBe('false')
  expect(row.get('.score-detail').element.style.display).toBe('none')
  expect(updateHistoryWinner).not.toHaveBeenCalled()
  wrapper.unmount()
})
