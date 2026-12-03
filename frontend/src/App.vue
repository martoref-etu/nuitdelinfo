<script setup lang="ts">
import { onMounted, onUnmounted, shallowRef } from 'vue'
import MemoryWingsWidget from '@/components/MemoryWingsWidget.vue'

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
      <span class="link" :data-state="online === null ? 'pending' : online ? 'up' : 'down'">
        <span class="dot" aria-hidden="true" />
        {{ online === null ? 'Liaison QG…' : online ? 'QG Star Command en ligne' : 'QG Star Command hors ligne' }}
      </span>
    </header>

    <main class="page">
      <MemoryWingsWidget />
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

button:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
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
  justify-content: space-between;
  gap: 16px;
  padding: 0 32px;
  border-bottom: 1px solid var(--hairline);
}

.brand {
  display: flex;
  align-items: baseline;
  gap: 12px;
}

.wordmark {
  font-size: 16px;
  font-weight: 500;
}

.mission {
  font-size: 13px;
  color: var(--muted);
}

.link {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--text-2);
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

@media (max-width: 640px) {
  .topbar {
    padding: 0 16px;
  }

  .mission {
    display: none;
  }

  .page {
    padding: 24px 16px;
  }
}
</style>
