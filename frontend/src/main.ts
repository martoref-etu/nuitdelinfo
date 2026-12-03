import { createApp } from 'vue'
import App from './App.vue'
import { router } from './router'

createApp(App).use(router).mount('#app')

// Hors ligne d'abord : en production, l'application reste utilisable sans réseau.
if (import.meta.env.PROD && 'serviceWorker' in navigator) {
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js').catch(() => {
      // Navigateur sans service worker (navigation privée…) : l'app marche quand même.
    })
  })
}
