// Keep keyboard focus inside a Sport Editorial modal and restore its opener on close.
const focusable = 'button:not([disabled]), input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled]), a[href], [tabindex]:not([tabindex="-1"])'
const dialogs = new WeakMap()

function controls(panel) {
  return Array.from(panel.querySelectorAll(focusable)).filter((element) =>
    element.tabIndex >= 0 && element.getClientRects().length > 0 && !element.closest('[inert]') && !element.matches(':disabled')
  )
}

export const sportModalFocus = {
  beforeMount(panel) {
    dialogs.set(panel, { opener: document.activeElement })
  },
  mounted(panel) {
    const state = dialogs.get(panel)
    state.onKeydown = (event) => {
      if (event.key !== 'Tab' || event.defaultPrevented) return
      const items = controls(panel)
      if (!items.length) {
        event.preventDefault()
        panel.focus({ preventScroll: true })
        return
      }
      const index = items.indexOf(document.activeElement)
      if (index === -1 || (event.shiftKey ? index === 0 : index === items.length - 1)) {
        event.preventDefault()
        items[event.shiftKey ? items.length - 1 : 0].focus()
      }
    }
    panel.addEventListener('keydown', state.onKeydown)
    panel.setAttribute('tabindex', '-1')
    const initial = panel.querySelector('.sport-modal-header button[aria-label]:not([disabled])') || controls(panel)[0] || panel
    initial.focus({ preventScroll: true })
  },
  beforeUnmount(panel) {
    const state = dialogs.get(panel)
    if (state?.onKeydown) panel.removeEventListener('keydown', state.onKeydown)
  },
  unmounted(panel) {
    const opener = dialogs.get(panel)?.opener
    dialogs.delete(panel)
    if (opener?.isConnected && opener !== document.body && document.activeElement === document.body) {
      opener.focus({ preventScroll: true })
    }
  }
}
