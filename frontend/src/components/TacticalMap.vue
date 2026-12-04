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

// Rayon affiché : cadré au plus près pour que tout le monde tienne et reste
// lisible, arrondi pour ne pas sauter à chaque point.
const radiusM = computed(() => {
  let far = 120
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
  const step = radiusM.value <= 300 ? 1.5 : radiusM.value <= 700 ? 3 : radiusM.value <= 1500 ? 6 : radiusM.value <= 5000 ? 12 : 24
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

// Étiquettes : on essaie plusieurs positions autour du point et on garde la
// première qui ne chevauche ni une autre étiquette ni le camp.
const LABEL_H = 48
type Box = { x: number; y: number; w: number; h: number }
const overlaps = (a: Box, b: Box) => a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h

const markers = computed(() => {
  const placed: Box[] = [{ x: CX - 12, y: CY - 12, w: 90, h: 40 }]
  const list = props.explorers
    .filter((e) => e.position)
    .map((e) => {
      const [x, y] = project(e.position!.lat, e.position!.lon)
      return { e, x, y }
    })
    .sort((a, b) => a.y - b.y)
  return list.map((m) => {
    const w = Math.max(m.e.name.length * 13, 120) + 8
    const candidates: [number, number, 'start' | 'end'][] = [
      [m.x + 18, m.y - 30, 'start'],
      [m.x + 18, m.y + 2, 'start'],
      [m.x - 18 - w, m.y - 30, 'end'],
      [m.x - 18 - w, m.y + 2, 'end'],
      [m.x + 18, m.y - 62, 'start'],
      [m.x + 18, m.y + 34, 'start'],
      [m.x - 18 - w, m.y - 62, 'end'],
      [m.x - 18 - w, m.y + 34, 'end'],
    ]
    let pick = candidates[0]!
    for (const c of candidates) {
      const box = { x: c[0], y: c[1], w, h: LABEL_H }
      if (!placed.some((p) => overlaps(p, box))) {
        pick = c
        break
      }
    }
    placed.push({ x: pick[0], y: pick[1], w, h: LABEL_H })
    const anchor = pick[2]
    return { ...m, lx: anchor === 'start' ? pick[0] : pick[0] + w, ly: pick[1], anchor }
  })
})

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
        <text :x="CX + 14" :y="CY + 26" class="camp-label">Camp</text>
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
        <circle :cx="m.x" :cy="m.y" r="22" class="hit" />
        <circle :cx="m.x" :cy="m.y" r="13" class="halo" />
        <circle :cx="m.x" :cy="m.y" r="7" class="dot" />
        <text :x="m.lx" :y="m.ly + 20" class="name" :text-anchor="m.anchor">{{ m.e.name }}</text>
        <text :x="m.lx" :y="m.ly + 42" class="meta" :text-anchor="m.anchor">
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

    <p v-if="unplaced.length" class="legend">Sans position : {{ unplaced.map((e) => e.name).join(', ') }}</p>
  </div>
</template>

<style scoped>
.map-wrap {
  display: flex;
  flex-direction: column;
  gap: 8px;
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
  fill: var(--map-bg);
}

.relief path {
  fill: none;
  stroke: var(--topo);
  stroke-opacity: 0.28;
  stroke-width: 1;
}

.relief path.index {
  stroke-opacity: 0.5;
  stroke-width: 1.5;
}

.rings line,
.rings circle {
  fill: none;
  stroke: var(--text);
  stroke-opacity: 0.18;
  stroke-dasharray: 2 6;
}

.ring-label,
.scalebar text,
.north text,
.camp-label,
.meta,
.zone-label {
  font-family: var(--mono);
  font-size: 18px;
  fill: var(--text-2);
}

.ring-label {
  fill: var(--muted);
}

.zone circle {
  fill: var(--negative);
  fill-opacity: 0.08;
  stroke: var(--negative);
  stroke-opacity: 0.7;
  stroke-width: 1.5;
  stroke-dasharray: 6 4;
}

.zone-label {
  text-anchor: middle;
  fill: var(--negative);
}

.trace {
  fill: none;
  stroke: var(--text-2);
  stroke-opacity: 0.55;
  stroke-width: 2;
  stroke-linejoin: round;
}

.trace.selected {
  stroke: var(--accent);
  stroke-opacity: 1;
  stroke-width: 3;
}

.homing line {
  stroke: var(--accent);
  stroke-width: 2;
  stroke-dasharray: 8 6;
}

.camp rect {
  fill: var(--surface);
  stroke: var(--text);
  stroke-width: 2.5;
}

.camp-label {
  fill: var(--text);
}

.marker {
  cursor: pointer;
}

.hit {
  fill: transparent;
}

.halo {
  fill: var(--surface);
  fill-opacity: 0.7;
  stroke: var(--text);
  stroke-opacity: 0.5;
  stroke-width: 1.5;
}

.dot {
  fill: var(--text);
}

.name {
  font-size: 24px;
  font-weight: 500;
  fill: var(--text);
  paint-order: stroke;
  stroke: var(--map-bg);
  stroke-width: 6px;
  stroke-linejoin: round;
}

.meta {
  paint-order: stroke;
  stroke: var(--map-bg);
  stroke-width: 6px;
  stroke-linejoin: round;
}

.marker[data-level='attention'] .dot {
  fill: var(--accent);
}

.marker[data-level='attention'] .halo {
  stroke: var(--accent);
  stroke-opacity: 1;
}

.marker[data-level='danger'] .dot {
  fill: var(--negative);
}

.marker[data-level='danger'] .halo {
  stroke: var(--negative);
  stroke-opacity: 1;
  stroke-width: 3;
}

.marker[data-level='danger'] .name {
  fill: var(--negative);
}

.marker.selected .halo {
  stroke: var(--accent);
  stroke-opacity: 1;
  stroke-width: 3;
}

.marker.offline .dot {
  fill: var(--surface);
  stroke: var(--muted);
  stroke-width: 2;
}

.north path {
  fill: var(--text);
}

.north text {
  text-anchor: middle;
}

.scalebar line {
  stroke: var(--text);
  stroke-width: 2;
}

/* Téléphone : la carte est réduite à un tiers, on grossit ce qui doit se lire. */
@media (max-width: 640px) {
  .name {
    font-size: 44px;
    stroke-width: 10px;
  }

  .meta {
    display: none;
  }

  .ring-label,
  .scalebar text,
  .north text,
  .camp-label,
  .zone-label {
    font-size: 32px;
  }

  .dot {
    r: 14px;
  }

  .halo {
    r: 26px;
    stroke-width: 3;
  }

  .hit {
    r: 44px;
  }
}

.legend {
  margin: 0;
  padding: 0 4px;
  font-size: 13px;
  color: var(--muted);
}
</style>
