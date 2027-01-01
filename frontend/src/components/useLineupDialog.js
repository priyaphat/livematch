import { onMounted, onBeforeUnmount, ref } from 'vue'

export function useLineupDialog(initialFocus = 'header button') {
  const overlay = ref(null)
  let opener
  function resize() {
    const viewport = window.visualViewport
    if (!viewport || !overlay.value) return
    overlay.value.style.setProperty('--visible-height', viewport.height + 'px')
    overlay.value.style.setProperty('--visible-top', viewport.offsetTop + 'px')
  }
  onMounted(() => {
    opener = document.activeElement
    overlay.value?.querySelector(initialFocus)?.focus({ preventScroll: true })
    resize()
    window.visualViewport?.addEventListener('resize', resize)
    window.visualViewport?.addEventListener('scroll', resize)
  })
  onBeforeUnmount(() => {
    window.visualViewport?.removeEventListener('resize', resize)
    window.visualViewport?.removeEventListener('scroll', resize)
    if (opener?.isConnected) opener.focus({ preventScroll: true })
  })
  return overlay
}
