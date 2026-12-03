<script setup lang="ts">
import { computed } from 'vue'
import type { CampInfo, ExplorerView, Hazard, Telemetry } from '@/api/types'
import { distance } from '@/utils/format'
import { contours, makeTerrain, niceCeil } from '@/utils/terrain'

/**
 * Carte tactique du QG, en SVG pur : relief stylisé, cercles de distance,
 * explorateurs, traces récentes, zones dangereuses. Aucune tuile téléchargée.
 */
const props = defineProps<{
  camp: CampInfo
  explorers: ExplorerView[]
  hazards: Hazard[]
  traces: ReadonlyMap<string, Telemetry[]>
  selectedId: string | null
}>()
const emit = defineEmits<{ select: [id: string | null] }>()

const W = 1200
const H = 760
const CX = W / 2
const CY = H / 2

const M_PER_DEG_LAT = 110_540
const mPerDegLon = computed(() => 111_320 * Math.cos((props.camp.lat * Math.PI) / 180))

/** Mètres (x vers l'est, y vers le nord) depuis le camp. */
function toMeters(lat: number, lon: number): [number, number] {
  return [(lon - props.camp.lon) * mPerDegLon.value, (lat - props.camp.lat) * M_PER_DEG_LAT]
}

// Rayon affiché : tout le monde tient sur la carte, arrondi pour ne pas sauter à chaque point.
const radiusM = computed(() => {
  let far = 600
  for (const e of props.explorers) {
    if (!e.position) continue
    const [x, y] = toMeters(e.position.lat, e.position.lon)
    far = Math.max(far, Math.hypot(x, y))
  }
  for (const h of props.hazards) {
    const [x, y] = toMeters(h.lat, h.lon)
    far = Math.max(far, Math.hypot(x, y) + h.radiusM)
  }
  return niceCeil(far * 1.15)
})

const scale = computed(() => (H / 2 - 36) / radiusM.value) // px par mètre

function px(x: number, y: number): [number, number] {
  return [CX + x * scale.value, CY - y * scale.value]
}

function project(lat: number, lon: number): [number, number] {
  const [x, y] = toMeters(lat, lon)
  return px(x, y)
}

// Relief : recalculé seulement quand le camp ou l'échelle change.
const terrain = computed(() => makeTerrain(props.camp.lat, props.camp.lon))
const relief = computed(() => {
  const halfW = W / 2 / scale.value
  const halfH = H / 2 / scale.value
  const step = radiusM.value <= 1500 ? 6 : radiusM.value <= 5000 ? 12 : 24
  return contours(
    terrain.value,
    { minX: -halfW, maxX: halfW, minY: -halfH, maxY: halfH },
    (x, y) => px(x, y),
    64,
    42,
    step,
  )
})

const ringStep = computed(() => niceCeil(radiusM.value / 3.2))
const rings = computed(() => {
  const out: { r: number; label: string }[] = []
  for (let m = ringStep.value; m <= radiusM.value * 1.4; m += ringStep.value) {
    const d = distance(m)
    out.push({ r: m * scale.value, label: `${d.value} ${d.unit}` })
  }
  return out
})

const scaleBar = computed(() => {
  const m = ringStep.value
  const d = distance(m)
  return { w: m * scale.value, label: `${d.value} ${d.unit}` }
})

const markers = computed(() =>
  props.explorers
    .filter((e) => e.position)
    .map((e) => {
      const [x, y] = project(e.position!.lat, e.position!.lon)
      return { e, x, y }
    }),
)

const unplaced = computed(() => props.explorers.filter((e) => !e.position))

const tracePaths = computed(() => {
  const out: { id: string; d: string }[] = []
  for (const [id, points] of props.traces) {
    let d = ''
    for (const p of points) {
      if (p.lat === undefined || p.lon === undefined) continue
      const [x, y] = project(p.lat, p.lon)
      d += `${d ? 'L' : 'M'}${x.toFixed(1)} ${y.toFixed(1)}`
    }
    if (d.includes('L')) out.push({ id, d })
  }
  return out
})

const zones = computed(() =>
  props.hazards.map((h) => {
    const [x, y] = project(h.lat, h.lon)
    return { h, x, y, r: Math.max(4, h.radiusM * scale.value) }
  }),
)

const selected = computed(() => markers.value.find((m) => m.e.id === props.selectedId) ?? null)

function toggle(id: string): void {
  emit('select', props.selectedId === id ? null : id)
}

const summary = computed(
  () =>
    `Carte autour du camp, rayon ${distance(radiusM.value).value} ${distance(radiusM.value).unit}. ` +
    markers.value.map((m) => `${m.e.name} à ${m.e.distanceToCampM ?? 0} mètres`).join(', '),
)
</script>

<template>
  <div class="map-wrap">
    <svg :viewBox="`0 0 ${W} ${H}`" class="map" role="img" :aria-label="summary" @click.self="emit('select', null)">
      <rect x="0" y="0" :width="W" :height="H" class="sea" @click="emit('select', null)" />

      <!-- Relief -->
      <g class="relief" aria-hidden="true">
        <path v-for="(l, i) in relief.levels" :key="i" :d="l.d" :class="{ index: l.index }" />
      </g>

      <!-- Cercles de distance et graticule -->
      <g class="rings" aria-hidden="true">
        <line :x1="CX" y1="0" :x2="CX" :y2="H" />
        <line x1="0" :y1="CY" :x2="W" :y2="CY" />
        <template v-for="r in rings" :key="r.r">
          <circle :cx="CX" :cy="CY" :r="r.r" />
          <text :x="CX + 6" :y="CY - r.r - 6" class="ring-label">{{ r.label }}</text>
        </template>
      </g>

      <!-- Dangers -->
      <g v-for="z in zones" :key="z.h.id" class="zone">
        <circle :cx="z.x" :cy="z.y" :r="z.r" />
        <text :x="z.x" :y="z.y + 4" class="zone-label">{{ z.h.type }}</text>
      </g>

      <!-- Traces -->
      <path
        v-for="t in tracePaths"
        :key="t.id"
        :d="t.d"
        class="trace"
        :class="{ selected: t.id === selectedId }"
      />

      <!-- Ligne vers le camp pour l'explorateur choisi -->
      <g v-if="selected" class="homing" aria-hidden="true">
        <line :x1="selected.x" :y1="selected.y" :x2="CX" :y2="CY" />
      </g>

      <!-- Camp -->
      <g class="camp" aria-hidden="true">
        <rect :x="CX - 6" :y="CY - 6" width="12" height="12" />
        <text :x="CX + 12" :y="CY + 18" class="camp-label">Camp</text>
      </g>

      <!-- Explorateurs -->
      <g
        v-for="m in markers"
        :key="m.e.id"
        class="marker"
        :data-level="m.e.level"
        :class="{ selected: m.e.id === selectedId, offline: !m.e.online }"
        @click.stop="toggle(m.e.id)"
      >
        <circle :cx="m.x" :cy="m.y" r="18" class="hit" />
        <circle :cx="m.x" :cy="m.y" r="11" class="halo" />
        <circle :cx="m.x" :cy="m.y" r="5" class="dot" />
        <text :x="m.x + 16" :y="m.y - 8" class="name">{{ m.e.name }}</text>
        <text :x="m.x + 16" :y="m.y + 10" class="meta">
          <template v-if="m.e.distanceToCampM !== undefined">{{ distance(m.e.distanceToCampM).value }} {{ distance(m.e.distanceToCampM).unit }}</template>
          <template v-if="m.e.battery !== undefined"> · {{ m.e.battery }} %</template>
          <template v-if="!m.e.online"> · hors ligne</template>
        </text>
      </g>

      <!-- Nord et échelle -->
      <g class="north" aria-hidden="true" transform="translate(40 52)">
        <path d="M0 -22 L7 6 L0 1 L-7 6 Z" />
        <text x="0" y="24">N</text>
      </g>
      <g class="scalebar" aria-hidden="true" :transform="`translate(28 ${H - 28})`">
        <line x1="0" y1="0" :x2="scaleBar.w" y2="0" />
        <line x1="0" y1="-5" x2="0" y2="5" />
        <line :x1="scaleBar.w" y1="-5" :x2="scaleBar.w" y2="5" />
        <text :x="scaleBar.w + 10" y="4">{{ scaleBar.label }}</text>
      </g>
    </svg>

    <div class="legend">
      <span class="label">Choisir sur la carte :</span>
      <button
        v-for="e in explorers"
        :key="e.id"
        type="button"
        class="chip"
        :aria-pressed="e.id === selectedId"
        :disabled="!e.position"
        @click="toggle(e.id)"
      >
        {{ e.name }}
      </button>
      <span v-if="unplaced.length" class="label">· sans position : {{ unplaced.map((e) => e.name).join(', ') }}</span>
    </div>
  </div>
</template>

<style scoped>
.map-wrap {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.map {
  display: block;
  width: 100%;
  height: auto;
  border-radius: 12px;
  border: 1px solid var(--hairline);
  user-select: none;
}

.sea {
  fill: var(--bg);
}

.relief path {
  fill: none;
  stroke: var(--text);
  stroke-opacity: 0.07;
  stroke-width: 1;
}

.relief path.index {
  stroke-opacity: 0.14;
  stroke-width: 1.4;
}

.rings line,
.rings circle {
  fill: none;
  stroke: var(--hairline-2);
  stroke-dasharray: 2 6;
}

.ring-label,
.scalebar text,
.north text,
.camp-label,
.meta,
.zone-label {
  font-family: var(--mono);
  font-size: 14px;
  fill: var(--muted);
}

.zone circle {
  fill: var(--negative);
  fill-opacity: 0.07;
  stroke: var(--negative);
  stroke-opacity: 0.6;
  stroke-dasharray: 5 4;
}

.zone-label {
  text-anchor: middle;
  fill: var(--negative);
}

.trace {
  fill: none;
  stroke: var(--text-2);
  stroke-opacity: 0.6;
  stroke-width: 1.5;
  stroke-linejoin: round;
}

.trace.selected {
  stroke: var(--accent);
  stroke-opacity: 1;
  stroke-width: 2;
}

.homing line {
  stroke: var(--accent);
  stroke-width: 1.5;
  stroke-dasharray: 6 5;
}

.camp rect {
  fill: var(--bg);
  stroke: var(--text);
  stroke-width: 2;
}

.camp-label {
  fill: var(--text-2);
}

.marker {
  cursor: pointer;
}

.hit {
  fill: transparent;
}

.halo {
  fill: none;
  stroke: var(--text);
  stroke-opacity: 0.35;
}

.dot {
  fill: var(--text);
}

.name {
  font-size: 18px;
  fill: var(--text);
}

.marker[data-level='attention'] .dot {
  fill: var(--accent);
}

.marker[data-level='danger'] .dot {
  fill: var(--negative);
}

.marker[data-level='danger'] .halo {
  stroke: var(--negative);
  stroke-opacity: 0.8;
  stroke-width: 2;
}

.marker.selected .halo {
  stroke: var(--accent);
  stroke-opacity: 1;
  stroke-width: 2;
}

.marker.offline .dot {
  fill: var(--bg);
  stroke: var(--muted);
  stroke-width: 1.5;
}

.north path {
  fill: var(--text-2);
}

.north text {
  text-anchor: middle;
}

.scalebar line {
  stroke: var(--text-2);
  stroke-width: 1.5;
}

/* Téléphone : la carte est réduite à un tiers, on grossit ce qui doit se lire. */
@media (max-width: 640px) {
  .name {
    font-size: 40px;
  }

  .meta {
    display: none;
  }

  .ring-label,
  .scalebar text,
  .north text,
  .camp-label,
  .zone-label {
    font-size: 30px;
  }

  .dot {
    r: 12px;
  }

  .halo {
    r: 24px;
    stroke-width: 3;
  }

  .hit {
    r: 40px;
  }
}

.legend {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.legend .label {
  display: inline;
}

.chip {
  appearance: none;
  min-height: 32px;
  padding: 0 12px;
  border: 1px solid var(--hairline);
  border-radius: 8px;
  background: none;
  color: var(--text-2);
  font: inherit;
  font-size: 13px;
  cursor: pointer;
}

.chip[aria-pressed='true'] {
  border-color: var(--accent);
  color: var(--text);
}

.chip:disabled {
  opacity: 0.4;
  cursor: default;
}
</style>
