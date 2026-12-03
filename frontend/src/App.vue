<script setup lang="ts">
import { onMounted, onUnmounted, shallowRef } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'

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
  color-scheme: dark;
  /* Graphite légèrement chaud : les instruments, la nuit, dans le désert. */
  --bg: #141414;
  --surface: #1a1a19;
  --surface-2: #232322;
  --hairline: rgba(237, 236, 232, 0.08);
  --hairline-2: rgba(237, 236, 232, 0.16);
  --text: #edece8;
  --text-2: #a3a29d;
  --muted: #878681;
  --accent: #f0a030;
  --positive: #4cc38a;
  --negative: #e5484d;
  --mono: ui-monospace, 'SF Mono', 'Cascadia Mono', 'Segoe UI Mono', Consolas, monospace;
  --ease: cubic-bezier(0.22, 1, 0.36, 1);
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
  font-size: 14px;
  line-height: 20px;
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
  padding: 20px;
  min-width: 0;
}

.card-head {
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  gap: 12px;
  margin-bottom: 16px;
}

.card-title {
  margin: 0;
  font-size: 15px;
  line-height: 20px;
  font-weight: 500;
}

.card-meta {
  font-size: 13px;
  color: var(--muted);
}

/* Valeurs d'afficheur : chiffres en mono, unité en petit. */
.ro {
  font-family: var(--mono);
  font-variant-numeric: tabular-nums;
  font-size: 15px;
  color: var(--text);
  white-space: nowrap;
}

.ro .unit {
  margin-left: 4px;
  font-size: 12px;
  color: var(--muted);
}

.ro.none {
  color: var(--muted);
}

.label {
  display: block;
  font-size: 12px;
  line-height: 16px;
  color: var(--muted);
}

.empty-note {
  margin: 0;
  font-size: 13px;
  color: var(--muted);
}

.error-note {
  margin: 0;
  font-size: 13px;
  color: var(--negative);
}

.btn {
  appearance: none;
  min-height: 40px;
  padding: 0 16px;
  border: 1px solid var(--hairline-2);
  border-radius: 10px;
  background: var(--surface-2);
  color: var(--text);
  font: inherit;
  font-size: 13px;
  cursor: pointer;
}

.btn:hover:not(:disabled) {
  border-color: rgba(237, 236, 232, 0.28);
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
  height: 6px;
  border-radius: 3px;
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
  font-size: 13px;
  color: var(--muted);
  white-space: nowrap;
}

.nav {
  display: flex;
  gap: 4px;
  margin-left: auto;
}

.nav-link {
  padding: 6px 10px;
  border-radius: 8px;
  font-size: 13px;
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

.link {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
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
  .link-text {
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

@media (max-width: 400px) {
  .wordmark {
    display: none;
  }

  .nav {
    margin-left: 0;
  }

  .link {
    margin-left: auto;
  }
}
</style>
