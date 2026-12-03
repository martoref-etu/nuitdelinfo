<script setup lang="ts">
import { computed, defineAsyncComponent, ref } from 'vue'
import { useEcoMode } from '@/composables/useMemoryGuard'
import { useMemoryTelemetry } from '@/composables/useMemoryTelemetry'
import { bytesToMB, formatNumber } from '@/utils/memory'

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

const statusLabel = computed(() => {
  if (statusLevel.value === 'critical') return 'Critique'
  if (statusLevel.value === 'warning') return 'Surveillance'
  return 'Nominal'
})

// Graduations de la jauge : tous les 50 Mo jusqu'au budget.
const ticks = computed(() => {
  const out: number[] = []
  for (let v = 0; v <= budgetMB.value; v += 50) out.push(v)
  return out
})

const pollSeconds = computed(() => pollIntervalMs.value / 1000)

// Courbe des dernières mesures (serveur + navigateur).
const CHART_W = 600
const CHART_H = 160

const chartMax = computed(() => {
  const peak = Math.max(10, ...historyMB.value)
  return Math.ceil((peak * 1.25) / 10) * 10
})

const chartPoints = computed(() => {
  const values = historyMB.value
  if (values.length < 2) return ''
  const step = CHART_W / (values.length - 1)
  return values
    .map((v, i) => `${(i * step).toFixed(1)},${(CHART_H - (v / chartMax.value) * CHART_H).toFixed(1)}`)
    .join(' ')
})

const historySpan = computed(() => Math.max(0, historyMB.value.length - 1) * pollSeconds.value)
</script>

<template>
  <div class="layout">
    <section class="instrument" aria-labelledby="budget-title">
      <header class="head">
        <div>
          <h1 id="budget-title">Budget mémoire</h1>
          <p class="sub">Serveur et navigateur réunis, plafond du défi à {{ budgetMB }}&nbsp;Mo</p>
        </div>
        <span class="state" :data-level="statusLevel">
          <span class="dot" aria-hidden="true" />{{ statusLabel }}
        </span>
      </header>

      <div class="readout-main">
        <span class="ro big">{{ formatNumber(totalObservedMB, 1) }}<span class="unit">Mo</span></span>
        <span class="of">sur {{ budgetMB }}&nbsp;Mo · {{ formatNumber(budgetPercent, 1) }}&nbsp;%</span>
      </div>

      <div
        class="gauge"
        role="progressbar"
        :aria-valuenow="Math.round(totalObservedMB)"
        aria-valuemin="0"
        :aria-valuemax="budgetMB"
        aria-label="Mémoire utilisée par rapport au budget"
      >
        <div class="track">
          <div
            class="fill"
            :data-level="statusLevel"
            :style="{ transform: `scaleX(${Math.max(0.005, budgetPercent / 100)})` }"
          />
        </div>
        <div class="scale" aria-hidden="true">
          <span
            v-for="t in ticks"
            :key="t"
            class="tick"
            :style="{ left: `${(t / budgetMB) * 100}%` }"
          >
            <span class="mark" />
            <span class="tick-label">{{ t }}</span>
          </span>
        </div>
      </div>

      <p v-if="error" class="err">Télémétrie serveur indisponible ({{ error }})</p>

      <figure class="chart">
        <figcaption>
          <span>Dernières mesures</span>
          <span class="meta">une toutes les {{ pollSeconds }}&nbsp;s</span>
        </figcaption>
        <div class="plot">
          <div class="grid" aria-hidden="true">
            <span v-for="f in [1, 0.5, 0]" :key="f" class="grid-line" :style="{ top: `${(1 - f) * 100}%` }">
              <span class="grid-label">{{ formatNumber(chartMax * f) }}</span>
            </span>
          </div>
          <svg
            :viewBox="`0 0 ${CHART_W} ${CHART_H}`"
            preserveAspectRatio="none"
            role="img"
            aria-label="Évolution récente de la mémoire utilisée, en mégaoctets"
          >
            <polyline v-if="chartPoints" :points="chartPoints" class="line" />
          </svg>
          <p v-if="!chartPoints" class="empty">Première mesure en cours</p>
        </div>
        <div class="axis" aria-hidden="true">
          <span>il y a {{ historySpan }}&nbsp;s</span>
          <span>maintenant</span>
        </div>
      </figure>
    </section>

    <aside class="panel" aria-label="Détail de la mémoire">
      <ul class="rows">
        <li>
          <div>
            <span class="row-label">Serveur Go</span>
            <span class="row-meta">Mémoire réservée par le runtime</span>
          </div>
          <span v-if="server" class="ro">{{ formatNumber(bytesToMB(server.sysBytes), 1) }}<span class="unit">Mo</span></span>
          <span v-else class="ro none">—</span>
        </li>
        <li>
          <div>
            <span class="row-label">Navigateur</span>
            <span class="row-meta">{{ client.supported ? 'Tas JavaScript' : 'Non exposé par ce navigateur' }}</span>
          </div>
          <span v-if="client.supported" class="ro">{{ formatNumber(bytesToMB(client.usedJSHeapBytes), 1) }}<span class="unit">Mo</span></span>
          <span v-else class="ro none">—</span>
        </li>
        <li>
          <div>
            <span class="row-label">Page</span>
            <span class="row-meta">Éléments affichés</span>
          </div>
          <span class="ro">{{ formatNumber(client.domNodes) }}</span>
        </li>
      </ul>

      <div class="eco">
        <div>
          <span class="row-label">Mode Ailes Légères</span>
          <span class="row-meta">Sans animations, une mesure toutes les 12&nbsp;s</span>
        </div>
        <button
          type="button"
          class="switch"
          role="switch"
          :aria-checked="ecoMode"
          aria-label="Mode Ailes Légères"
          @click="toggleEcoMode"
        >
          <span class="knob" />
        </button>
      </div>

      <button
        type="button"
        class="btn"
        :aria-expanded="showAudit"
        aria-controls="memory-audit"
        @click="showAudit = !showAudit"
      >
        {{ showAudit ? 'Masquer l’audit mémoire' : 'Voir l’audit mémoire' }}
      </button>
    </aside>

    <MemoryAuditDetails
      v-if="showAudit"
      id="memory-audit"
      class="audit-slot"
      :server="server"
      :client="client"
      :eco-mode="ecoMode"
      :poll-interval-ms="pollIntervalMs"
    />
  </div>
</template>

<style scoped>
.layout {
  display: grid;
  grid-template-columns: minmax(0, 2fr) minmax(280px, 1fr);
  gap: 24px;
  align-items: start;
}

.instrument,
.panel {
  background: var(--surface);
  border: 1px solid var(--hairline);
  border-radius: 16px;
}

.instrument {
  padding: 24px;
}

.head {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 16px;
}

h1 {
  margin: 0;
  font-size: 20px;
  line-height: 28px;
  font-weight: 500;
}

.sub {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--text-2);
}

.state {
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
  background: var(--positive);
}

.state[data-level='warning'] .dot {
  background: var(--accent);
}

.state[data-level='critical'] .dot {
  background: var(--negative);
}

/* Signature : valeurs d'afficheur, chiffres en mono et unité en petit. */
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

.readout-main {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 12px;
  margin-top: 32px;
}

.ro.big {
  font-size: 48px;
  line-height: 1;
  letter-spacing: -0.02em;
}

.ro.big .unit {
  margin-left: 8px;
  font-size: 16px;
  letter-spacing: 0;
}

.of {
  font-family: var(--mono);
  font-variant-numeric: tabular-nums;
  font-size: 13px;
  color: var(--muted);
}

.gauge {
  margin-top: 20px;
}

.track {
  height: 12px;
  border-radius: 4px;
  background: var(--surface-2);
  overflow: hidden;
}

.fill {
  height: 100%;
  background: var(--accent);
  transform-origin: left center;
  transition: transform 400ms var(--ease);
}

.fill[data-level='critical'] {
  background: var(--negative);
}

.scale {
  position: relative;
  height: 24px;
  margin: 0 12px 0 0;
}

.tick {
  position: absolute;
  top: 0;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  transform: translateX(-0.5px);
}

.mark {
  width: 1px;
  height: 6px;
  background: rgba(237, 236, 232, 0.24);
}

.tick-label {
  margin-top: 4px;
  font-family: var(--mono);
  font-size: 11px;
  line-height: 12px;
  color: var(--muted);
  transform: translateX(-50%);
}

.tick:first-child .tick-label {
  transform: none;
}

.err {
  margin: 16px 0 0;
  font-size: 13px;
  color: var(--negative);
}

.chart {
  margin: 32px 0 0;
  padding-top: 24px;
  border-top: 1px solid var(--hairline);
}

figcaption {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  font-size: 13px;
  color: var(--text-2);
}

.meta {
  font-family: var(--mono);
  font-size: 12px;
  color: var(--muted);
}

.plot {
  position: relative;
  height: 280px;
  margin: 16px 0 0 40px;
}

.grid-line {
  position: absolute;
  left: 0;
  right: 0;
  height: 1px;
  background: var(--hairline);
}

.grid-label {
  position: absolute;
  right: calc(100% + 8px);
  top: -6px;
  font-family: var(--mono);
  font-size: 11px;
  line-height: 12px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}

.plot svg {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  overflow: visible;
}

.line {
  fill: none;
  stroke: var(--accent);
  stroke-width: 2;
  stroke-linejoin: round;
  stroke-linecap: round;
  vector-effect: non-scaling-stroke;
}

.empty {
  position: absolute;
  inset: 0;
  margin: 0;
  display: grid;
  place-items: center;
  font-size: 13px;
  color: var(--muted);
}

.axis {
  display: flex;
  justify-content: space-between;
  margin: 8px 0 0 40px;
  font-family: var(--mono);
  font-size: 11px;
  line-height: 12px;
  color: var(--muted);
}

.panel {
  padding: 8px 24px 24px;
}

.rows {
  list-style: none;
  margin: 0;
  padding: 0;
}

.rows li,
.eco {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  min-height: 64px;
  border-bottom: 1px solid var(--hairline);
}

.row-label {
  display: block;
  font-size: 14px;
  font-weight: 500;
}

.row-meta {
  display: block;
  margin-top: 2px;
  font-size: 13px;
  color: var(--muted);
}

.eco {
  border-bottom: 0;
  margin-top: 8px;
}

.switch {
  flex-shrink: 0;
  position: relative;
  width: 36px;
  height: 20px;
  padding: 0;
  border: 1px solid var(--hairline);
  border-radius: 10px;
  background: var(--surface-2);
  cursor: pointer;
  transition: background-color 160ms var(--ease);
}

.knob {
  position: absolute;
  top: 2px;
  left: 2px;
  width: 14px;
  height: 14px;
  border-radius: 7px;
  background: var(--text-2);
  transition: transform 160ms var(--ease), background-color 160ms var(--ease);
}

.switch[aria-checked='true'] {
  background: var(--accent);
}

.switch[aria-checked='true'] .knob {
  transform: translateX(16px);
  background: #1a1408;
}

.btn {
  width: 100%;
  height: 40px;
  margin-top: 16px;
  padding: 0 16px;
  font: inherit;
  font-size: 14px;
  font-weight: 500;
  color: var(--text);
  background: var(--surface-2);
  border: 1px solid var(--hairline);
  border-radius: 8px;
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.06);
  cursor: pointer;
  transition: background-color 160ms var(--ease), transform 120ms var(--ease);
}

.btn:hover {
  background: #2b2b2a;
}

.btn:active {
  transform: scale(0.98);
}

.audit-slot {
  grid-column: 1 / -1;
}

@media (max-width: 900px) {
  .layout {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 520px) {
  .instrument {
    padding: 20px 16px;
  }

  .panel {
    padding: 8px 16px 16px;
  }

  .ro.big {
    font-size: 40px;
  }

  .plot {
    height: 160px;
  }
}
</style>
