<script setup lang="ts">
import { onMounted, onUnmounted, shallowRef } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'
import { useNightMode } from '@/composables/usePrefs'

const { flag: night, toggle: toggleNight } = useNightMode()

const route = useRoute()

// Actif selon la route et non selon l'URL : /explorateur/:id garde « Explorateur » allumé.
const NAV = [
  { name: 'qg', to: '/', label: 'QG' },
  { name: 'explorateur', to: '/explorateur', label: 'Explorateur' },
  { name: 'memoire', to: '/memoire', label: 'Mémoire' },
] as const

const online = shallowRef<boolean | null>(null)

let statusController: AbortController | null = null

onMounted(async () => {
  statusController = new AbortController()
  try {
    const res = await fetch('/api/status', { signal: statusController.signal })
    if (!res.ok) throw new Error(`HTTP ${res.status}`)
    const data: { message: string } = await res.json()
    online.value = data.message === 'OK'
  } catch (e) {
    if (e instanceof DOMException && e.name === 'AbortError') return
    online.value = false
  }
})

onUnmounted(() => {
  statusController?.abort()
  statusController = null
})
</script>

<template>
  <div class="shell">
    <header class="topbar">
      <div class="brand">
        <span class="wordmark">Cockpit explorateur</span>
        <span class="mission">Seul dans le Namib · 121 jours</span>
      </div>
      <nav class="nav" aria-label="Écrans">
        <RouterLink
          v-for="l in NAV"
          :key="l.name"
          :to="l.to"
          class="nav-link"
          :class="{ active: route.name === l.name }"
          :aria-current="route.name === l.name ? 'page' : undefined"
        >
          {{ l.label }}
        </RouterLink>
      </nav>
      <button
        type="button"
        class="night"
        :aria-pressed="night"
        title="Lampe rouge : préserve la vision de nuit"
        @click="toggleNight"
      >
        <svg viewBox="0 0 16 16" aria-hidden="true"><path d="M12.5 10.2A5.5 5.5 0 0 1 5.8 3.5a5.5 5.5 0 1 0 6.7 6.7Z" /></svg>
        <span class="night-text">Lampe rouge</span>
      </button>
      <span
        class="link"
        :data-state="online === null ? 'pending' : online ? 'up' : 'down'"
        :title="online === null ? 'Liaison QG…' : online ? 'QG Star Command en ligne' : 'QG Star Command hors ligne'"
      >
        <span class="dot" aria-hidden="true" />
        <span class="link-text">{{
          online === null ? 'Liaison QG…' : online ? 'QG Star Command en ligne' : 'QG Star Command hors ligne'
        }}</span>
      </span>
    </header>

    <main class="page">
      <RouterView />
    </main>
  </div>
</template>

<style>
:root {
  color-scheme: light;
  /* Papier de carte topographique : clair, lisible au vidéoprojecteur comme en plein jour. */
  --bg: #f5f3ee;
  --surface: #fffefb;
  --surface-2: #eeebe4;
  --hairline: rgba(31, 27, 22, 0.1);
  --hairline-2: rgba(31, 27, 22, 0.2);
  --text: #1f1b16;
  --text-2: #544b40;
  --muted: #6f665b;
  /* Ambre foncé : lisible aussi comme texte sur le papier (≥ 4,5:1). */
  --accent: #b25f00;
  --positive: #15803d;
  --negative: #c8261d;
  --accent-soft: rgba(178, 95, 0, 0.1);
  --negative-soft: rgba(200, 38, 29, 0.08);
  --map-bg: #f1ebdd;
  --topo: #9c7046;
  --mono: ui-monospace, 'SF Mono', 'Cascadia Mono', 'Segoe UI Mono', Consolas, monospace;
  --ease: cubic-bezier(0.22, 1, 0.36, 1);
}

/* Lampe rouge : tout en rouge sur noir, la vision de nuit reste intacte.
   Les voyants se lisent alors par la forme (plein / vide), plus par la couleur. */
html[data-night='true'] {
  color-scheme: dark;
  --map-bg: #050000;
  --topo: #8c2a1c;
  --bg: #000;
  --surface: #0b0101;
  --surface-2: #170303;
  --hairline: rgba(255, 64, 40, 0.14);
  --hairline-2: rgba(255, 64, 40, 0.3);
  --text: #ff5a44;
  --text-2: #c23a28;
  --muted: #8c2a1c;
  --accent: #ff3b24;
  --positive: #d8412c;
  --negative: #ff2410;
  --accent-soft: rgba(255, 59, 36, 0.16);
  --negative-soft: rgba(255, 36, 16, 0.5);
}

* {
  box-sizing: border-box;
}

html,
body {
  margin: 0;
  padding: 0;
  background: var(--bg);
  color: var(--text);
  font-family: system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif;
  font-size: 15px;
  line-height: 22px;
  -webkit-font-smoothing: antialiased;
}

button:focus-visible,
a:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}

/* Briques partagées par les vues QG et explorateur. */
.card {
  background: var(--surface);
  border: 1px solid var(--hairline);
  border-radius: 16px;
  padding: 24px;
  min-width: 0;
}

/* Titre de section : le nom, puis le nombre en petit, jamais de boîte autour. */
.card-head {
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  gap: 12px;
  margin-bottom: 16px;
}

.card-title {
  margin: 0;
  font-size: 17px;
  line-height: 24px;
  font-weight: 500;
}

.card-title .count {
  margin-left: 8px;
  font-family: var(--mono);
  font-size: 14px;
  font-weight: 400;
  color: var(--muted);
}

.card-meta {
  font-size: 13px;
  color: var(--muted);
  text-align: right;
}

/* Valeurs d'afficheur : chiffres en mono, unité en petit. */
.ro {
  font-family: var(--mono);
  font-variant-numeric: tabular-nums;
  font-size: 16px;
  color: var(--text);
  white-space: nowrap;
}

.ro .unit {
  margin-left: 4px;
  font-size: 13px;
  color: var(--muted);
}

.ro.none {
  color: var(--muted);
}

.label {
  display: block;
  font-size: 13px;
  line-height: 18px;
  color: var(--muted);
}

.empty-note {
  margin: 0;
  font-size: 14px;
  color: var(--muted);
}

.error-note {
  margin: 0;
  font-size: 14px;
  color: var(--negative);
}

.btn {
  appearance: none;
  min-height: 44px;
  padding: 0 16px;
  border: 1px solid var(--hairline-2);
  border-radius: 10px;
  background: var(--surface);
  color: var(--text);
  font: inherit;
  font-size: 15px;
  font-weight: 500;
  cursor: pointer;
  transition: background-color 160ms var(--ease), transform 120ms var(--ease);
}

.btn:hover:not(:disabled) {
  background: var(--surface-2);
}

.btn:active:not(:disabled) {
  transform: scale(0.98);
}

.btn.primary {
  background: var(--text);
  border-color: var(--text);
  color: var(--surface);
}

.btn.primary:hover:not(:disabled) {
  background: var(--text-2);
}

.btn:disabled {
  opacity: 0.5;
  cursor: default;
}

/* Texte coloré selon le niveau : jamais de pastille, seulement le mot. */
[data-level='attention'],
[data-severity='warning'] {
  color: var(--accent);
}

[data-level='danger'],
[data-severity='critical'] {
  color: var(--negative);
}

.bar {
  height: 8px;
  border-radius: 4px;
  background: var(--surface-2);
  overflow: hidden;
}

.bar-fill {
  height: 100%;
  background: var(--text-2);
  transform-origin: left center;
  transition: transform 400ms var(--ease);
}

.bar-fill[data-late='true'] {
  background: var(--accent);
}

/* Mode Ailes Légères : coupe les transitions, animations et effets coûteux en RAM/GPU */
html[data-eco='true'] *,
html[data-eco='true'] *::before,
html[data-eco='true'] *::after {
  animation: none !important;
  transition: none !important;
  box-shadow: none !important;
  backdrop-filter: none !important;
}
</style>

<style scoped>
.shell {
  min-height: 100vh;
}

.topbar {
  height: 56px;
  display: flex;
  align-items: center;
  gap: 24px;
  padding: 0 32px;
  background: var(--surface);
  border-bottom: 1px solid var(--hairline);
}

.brand {
  display: flex;
  align-items: baseline;
  gap: 12px;
  min-width: 0;
}

.wordmark {
  font-size: 16px;
  font-weight: 500;
  white-space: nowrap;
}

.mission {
  font-size: 14px;
  color: var(--muted);
  white-space: nowrap;
}

.nav {
  display: flex;
  gap: 4px;
  margin-left: auto;
}

.nav-link {
  padding: 6px 12px;
  border-radius: 8px;
  font-size: 15px;
  color: var(--text-2);
  text-decoration: none;
}

.nav-link:hover {
  color: var(--text);
}

.nav-link.active {
  color: var(--text);
  background: var(--surface-2);
}

.night {
  appearance: none;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 32px;
  padding: 0 10px;
  border: 1px solid var(--hairline-2);
  border-radius: 8px;
  background: none;
  color: var(--text-2);
  font: inherit;
  font-size: 14px;
  cursor: pointer;
}

.night svg {
  width: 14px;
  height: 14px;
  fill: currentColor;
}

.night[aria-pressed='true'] {
  border-color: var(--hairline-2);
  color: var(--text);
}

.link {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 14px;
  color: var(--text-2);
  white-space: nowrap;
}

.dot {
  width: 8px;
  height: 8px;
  border-radius: 4px;
  background: var(--muted);
}

.link[data-state='up'] .dot {
  background: var(--positive);
}

.link[data-state='down'] .dot {
  background: var(--negative);
}

.page {
  max-width: 1440px;
  margin: 0 auto;
  padding: 32px;
}

@media (max-width: 1100px) {
  .mission {
    display: none;
  }
}

@media (max-width: 760px) {
  .link-text,
  .night-text {
    display: none;
  }
}

@media (max-width: 640px) {
  .topbar {
    gap: 12px;
    padding: 0 16px;
  }

  .wordmark {
    font-size: 15px;
  }

  .nav-link {
    padding: 6px 8px;
  }

  .page {
    padding: 20px 16px;
  }
}

@media (max-width: 480px) {
  .wordmark {
    display: none;
  }

  .nav {
    margin-left: 0;
  }

  .night {
    margin-left: auto;
  }
}
</style>
