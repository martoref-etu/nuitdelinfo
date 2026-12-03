<script setup lang="ts">
import { computed, defineAsyncComponent, ref } from 'vue'
import { useEcoMode } from '@/composables/useMemoryGuard'
import { useMemoryTelemetry } from '@/composables/useMemoryTelemetry'
import { formatMB } from '@/utils/memory'

// Chargé uniquement à la demande pour garder le bundle initial et la RAM au strict minimum.
const MemoryAuditDetails = defineAsyncComponent(
  () => import('@/components/MemoryAuditDetails.vue'),
)

const { ecoMode, toggleEcoMode } = useEcoMode()
const {
  server,
  client,
  historyMB,
  error,
  budgetMB,
  totalObservedMB,
  budgetPercent,
  statusLevel,
  pollIntervalMs,
} = useMemoryTelemetry()

const showAudit = ref(false)

const sparklinePoints = computed(() => {
  const values = historyMB.value
  if (values.length === 0) return ''
  const width = 180
  const height = 34
  const maxVal = Math.max(10, ...values)
  if (values.length === 1) {
    const first = values[0] ?? 0
    const y = height - (first / maxVal) * (height - 6) - 3
    return `0,${y.toFixed(1)} ${width},${y.toFixed(1)}`
  }
  const step = width / (values.length - 1)
  return values
    .map((val, idx) => {
      const x = idx * step
      const y = height - (val / maxVal) * (height - 6) - 3
      return `${x.toFixed(1)},${y.toFixed(1)}`
    })
    .join(' ')
})

const statusLabel = computed(() => {
  if (statusLevel.value === 'critical') return 'Critique'
  if (statusLevel.value === 'warning') return 'Surveillance'
  return 'Ultra-léger'
})
</script>

<template>
  <article class="card" aria-labelledby="wings-title">
    <header class="card-head">
      <div>
        <p class="eyebrow">Système Embarqué · Optimisation Mémoire</p>
        <h2 id="wings-title">Ailes Légères</h2>
      </div>
      <span class="pill" :data-level="statusLevel">{{ statusLabel }}</span>
    </header>

    <div class="budget-row">
      <div class="budget-value">
        <strong>{{ totalObservedMB.toFixed(1) }} Mo</strong>
        <span>/ {{ budgetMB }} Mo max</span>
      </div>
      <span class="budget-pct">{{ budgetPercent }} % du budget</span>
    </div>

    <div
      class="meter"
      role="progressbar"
      :aria-valuenow="Math.round(totalObservedMB)"
      aria-valuemin="0"
      :aria-valuemax="budgetMB"
      aria-label="Mémoire utilisée par rapport à la limite de 300 Mo"
    >
      <div class="meter-fill" :data-level="statusLevel" :style="{ width: `${Math.max(2, budgetPercent)}%` }" />
    </div>

    <p v-if="error" class="err">Télémétrie serveur indisponible : {{ error }}</p>

    <div class="stats-grid">
      <div class="stat">
        <span class="label">Serveur Go (Sys)</span>
        <span class="num">{{ server ? formatMB(server.sysBytes) : '—' }}</span>
      </div>
      <div class="stat">
        <span class="label">Navigateur (JS Heap)</span>
        <span class="num">
          {{ client.supported ? formatMB(client.usedJSHeapBytes) : 'API non exposée' }}
        </span>
      </div>
      <div class="stat">
        <span class="label">Nœuds DOM</span>
        <span class="num">{{ client.domNodes }}</span>
      </div>
    </div>

    <div class="spark-row">
      <div class="spark-meta">
        <span>Historique borné (24 pts)</span>
        <span>Pause auto si onglet masqué</span>
      </div>
      <svg
        class="sparkline"
        viewBox="0 0 180 34"
        width="180"
        height="34"
        role="img"
        aria-label="Évolution récente de la consommation mémoire"
      >
        <polyline
          v-if="sparklinePoints"
          :points="sparklinePoints"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
      </svg>
    </div>

    <div class="actions">
      <button
        type="button"
        class="btn"
        :class="{ active: ecoMode }"
        :aria-pressed="ecoMode"
        @click="toggleEcoMode"
      >
        {{ ecoMode ? 'Mode Ailes Légères : ACTIF' : 'Activer Mode Ailes Légères' }}
      </button>

      <button
        type="button"
        class="btn ghost"
        :aria-expanded="showAudit"
        @click="showAudit = !showAudit"
      >
        {{ showAudit ? 'Masquer l’audit mémoire' : 'Audit & techniques (lazy)' }}
      </button>
    </div>

    <MemoryAuditDetails
      v-if="showAudit"
      :server="server"
      :client="client"
      :eco-mode="ecoMode"
      :poll-interval-ms="pollIntervalMs"
    />
  </article>
</template>

<style scoped>
.card {
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 14px;
  padding: 1rem 1.1rem;
}

.card-head {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 0.75rem;
}

.eyebrow {
  margin: 0;
  font-size: 0.72rem;
  text-transform: uppercase;
  letter-spacing: 0.08em;
  color: var(--muted);
}

h2 {
  margin: 0.15rem 0 0;
  font-size: 1.15rem;
}

.pill {
  font-size: 0.74rem;
  font-weight: 700;
  padding: 0.22rem 0.6rem;
  border-radius: 999px;
  border: 1px solid var(--border);
}

.pill[data-level='optimal'] {
  color: #34d399;
  background: rgba(52, 211, 153, 0.12);
  border-color: rgba(52, 211, 153, 0.35);
}

.pill[data-level='warning'] {
  color: #fbbf24;
  background: rgba(251, 191, 36, 0.12);
  border-color: rgba(251, 191, 36, 0.35);
}

.pill[data-level='critical'] {
  color: #f87171;
  background: rgba(248, 113, 113, 0.14);
  border-color: rgba(248, 113, 113, 0.4);
}

.budget-row {
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  margin-top: 0.9rem;
  gap: 0.5rem;
}

.budget-value strong {
  font-size: 1.5rem;
  font-variant-numeric: tabular-nums;
}

.budget-value span,
.budget-pct {
  font-size: 0.82rem;
  color: var(--muted);
  margin-left: 0.3rem;
}

.meter {
  margin-top: 0.45rem;
  height: 8px;
  border-radius: 999px;
  background: var(--surface-2);
  overflow: hidden;
  border: 1px solid var(--border);
}

.meter-fill {
  height: 100%;
  border-radius: 999px;
  transition: width 220ms ease;
}

.meter-fill[data-level='optimal'] {
  background: #34d399;
}

.meter-fill[data-level='warning'] {
  background: #fbbf24;
}

.meter-fill[data-level='critical'] {
  background: #f87171;
}

.err {
  margin: 0.6rem 0 0;
  font-size: 0.82rem;
  color: #f87171;
}

.stats-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0.55rem;
  margin-top: 0.85rem;
}

.stat {
  background: var(--surface-2);
  border: 1px solid var(--border);
  border-radius: 10px;
  padding: 0.55rem 0.65rem;
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
}

.label {
  font-size: 0.72rem;
  color: var(--muted);
}

.num {
  font-size: 0.92rem;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}

.spark-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  margin-top: 0.8rem;
  padding: 0.5rem 0.7rem;
  background: var(--surface-2);
  border: 1px solid var(--border);
  border-radius: 10px;
}

.spark-meta {
  display: flex;
  flex-direction: column;
  gap: 0.12rem;
  font-size: 0.74rem;
  color: var(--muted);
}

.sparkline {
  color: var(--accent);
  flex-shrink: 0;
}

.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 0.55rem;
  margin-top: 0.9rem;
}

.btn {
  cursor: pointer;
  font: inherit;
  font-size: 0.82rem;
  font-weight: 600;
  padding: 0.5rem 0.85rem;
  border-radius: 9px;
  border: 1px solid var(--border);
  background: var(--surface-2);
  color: var(--text);
}

.btn.active {
  background: rgba(245, 158, 11, 0.18);
  border-color: rgba(245, 158, 11, 0.6);
  color: #fbbf24;
}

.btn.ghost {
  background: transparent;
  color: var(--muted);
}

.btn:hover {
  border-color: var(--accent);
  color: var(--text);
}

@media (max-width: 520px) {
  .stats-grid {
    grid-template-columns: 1fr;
  }

  .spark-row {
    flex-direction: column;
    align-items: flex-start;
  }
}
</style>
