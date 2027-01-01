import { createApp } from 'vue'
import App from './App.vue'
import './style.css'
import './matchRenew.css'
import './matchWorkspace.css'
import './sportModals.css'
import { applyStoredTheme } from './theme'
import { installImageFallback } from './imageFallback'

applyStoredTheme()
installImageFallback()
createApp(App).mount('#app')

if ('serviceWorker' in navigator) {
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js').catch((error) => {
      console.warn('LiveMatch service worker registration failed', error)
    })
  })
}
