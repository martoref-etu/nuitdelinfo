<script setup lang="ts">
import { onMounted, onUnmounted, shallowRef } from 'vue'
import MemoryWingsWidget from '@/components/MemoryWingsWidget.vue'
import { useEcoMode } from '@/composables/useMemoryGuard'

const apiMessage = shallowRef<string>('Connexion…')
const apiError = shallowRef<string | null>(null)
const { ecoMode } = useEcoMode()

let statusController: AbortController | null = null

onMounted(async () => {
  statusController = new AbortController()
  try {
    const res = await fetch('/api/status', { signal: statusController.signal })
    if (!res.ok) throw new Error(`HTTP ${res.status}`)
    const data: { message: string } = await res.json()
    apiMessage.value = data.message
  } catch (e) {
    if (e instanceof DOMException && e.name === 'AbortError') return
    apiError.value = e instanceof Error ? e.message : String(e)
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
      <div>
        <p class="mission">Mission Seul dans le Namib · Jour 1 / 121</p>
        <h1>Cockpit Explorateur</h1>
      </div>
      <div class="status-badges">
        <span class="chip" :data-ok="!apiError && apiMessage === 'OK'">
          QG Star Command : {{ apiError ? 'Hors ligne' : apiMessage }}
        </span>
        <span v-if="ecoMode" class="chip eco">Ailes Légères</span>
      </div>
    </header>

    <main class="grid">
      <MemoryWingsWidget />
    </main>
  </div>
</template>

<style>
:root {
  --bg: #0b0f14;
  --surface: #131a23;
  --surface-2: #0f151d;
  --border: #243041;
  --text: #eef2f6;
  --muted: #93a4b8;
  --accent: #f59e0b;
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
  font-family: system-ui, -apple-system, Segoe UI, Roboto, sans-serif;
  -webkit-font-smoothing: antialiased;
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
  max-width: 56rem;
  margin: 0 auto;
  padding: 1.25rem 1rem 2.5rem;
}

.topbar {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: center;
  gap: 0.75rem;
  margin-bottom: 1.25rem;
  padding-bottom: 0.9rem;
  border-bottom: 1px solid var(--border);
}

.mission {
  margin: 0;
  font-size: 0.76rem;
  text-transform: uppercase;
  letter-spacing: 0.08em;
  color: var(--accent);
}

h1 {
  margin: 0.15rem 0 0;
  font-size: 1.45rem;
}

.status-badges {
  display: flex;
  flex-wrap: wrap;
  gap: 0.45rem;
}

.chip {
  font-size: 0.76rem;
  font-weight: 600;
  padding: 0.3rem 0.65rem;
  border-radius: 999px;
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--muted);
}

.chip[data-ok='true'] {
  color: #34d399;
  border-color: rgba(52, 211, 153, 0.35);
}

.chip.eco {
  color: #fbbf24;
  border-color: rgba(251, 191, 36, 0.45);
}

.grid {
  display: grid;
  gap: 1rem;
}
</style>
