import { createApp } from 'vue'
import App from './App.vue'
import './styles/log-console.css'
import router, { preloadInitialRoute } from './router'

performance.mark('fonu:entry')
const app = createApp(App)

app.config.errorHandler = (err, _instance, info) => {
  console.error('[fonu]', info, err)
}

app.use(router)
preloadInitialRoute()
router.isReady().then(() => {
  performance.mark('fonu:route-ready')
  app.mount('#app')
  // Keep the standalone retry UI if Vue handled an initial render error internally.
  const root = document.getElementById('app')
  const startup = document.getElementById('fonu-startup')
  if (root && startup) {
    const ready = () => root.textContent?.trim() || root.querySelector('input, button, svg, canvas, img')
    if (ready()) startup.remove()
    else {
      const observer = new MutationObserver(() => {
        if (ready()) {
          observer.disconnect()
          startup.remove()
        }
      })
      observer.observe(root, { childList: true, subtree: true, characterData: true })
    }
  }
  performance.mark('fonu:mounted')
  performance.measure('fonu:route-init', 'fonu:entry', 'fonu:route-ready')
  performance.measure('fonu:mount', 'fonu:route-ready', 'fonu:mounted')
}).catch((err: unknown) => {
  console.error('[fonu] startup', err)
  const text = document.getElementById('fonu-boot-text')
  const retry = document.getElementById('fonu-boot-retry')
  if (text) text.textContent = 'Fonu 初始化失败，请重新加载。'
  if (retry) retry.hidden = false
})
