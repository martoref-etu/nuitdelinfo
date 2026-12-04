<script setup lang="ts">
import { computed, onUnmounted, shallowRef, triggerRef } from 'vue'
import { api, enc, errorMessage } from '@/api/client'
import type { CampInfo, ExplorerView, Mission } from '@/api/types'

/**
 * Simulateur de terrain : fait vivre la démo sans vrais téléphones.
 * Il envoie de la vraie télémétrie à l'API, donc toute la chaîne réagit :
 * alertes automatiques, carte, cockpit du téléphone, MCP.
 * Un seul minuteur pour tous les explorateurs simulés, arrêté à la fermeture.
 */
const props = defineProps<{ explorers: ExplorerView[]; camp: CampInfo }>()

interface Sim {
  lat: number
  lon: number
  heading: number // degrés, 0 = nord
  battery: number
  mode: 'walk' | 'home'
  silent: boolean
}

const TICK_MS = 2000
const STEP_M = 28 // un pas de démo : ~50 km/h en accéléré, pour voir bouger la carte
const M_PER_DEG_LAT = 110_540

const selectedId = shallowRef<string>(props.explorers[0]?.id ?? '')
const sims = shallowRef(new Map<string, Sim>())
const busy = shallowRef(false)
const log = shallowRef<string | null>(null)
const errorText = shallowRef<string | null>(null)
let timer: number | null = null

const selected = computed(() => props.explorers.find((e) => e.id === selectedId.value) ?? null)
const sim = computed(() => sims.value.get(selectedId.value) ?? null)

function mPerDegLon(lat: number): number {
  return 111_320 * Math.cos((lat * Math.PI) / 180)
}

function ensureSim(e: ExplorerView): Sim {
  let s = sims.value.get(e.id)
  if (!s) {
    s = {
      lat: e.position?.lat ?? props.camp.lat,
      lon: e.position?.lon ?? props.camp.lon,
      heading: Math.random() * 360,
      battery: e.battery ?? 90,
      mode: 'walk',
      silent: false,
    }
    sims.value.set(e.id, s)
  }
  return s
}

async function telemetry(id: string, body: Record<string, unknown>): Promise<void> {
  await api.post(`/api/explorers/${enc(id)}/telemetry`, body)
}

function bearingToCamp(s: Sim): { deg: number; m: number } {
  const dx = (props.camp.lon - s.lon) * mPerDegLon(s.lat)
  const dy = (props.camp.lat - s.lat) * M_PER_DEG_LAT
  return { deg: ((Math.atan2(dx, dy) * 180) / Math.PI + 360) % 360, m: Math.hypot(dx, dy) }
}

async function tick(): Promise<void> {
  for (const [id, s] of sims.value) {
    if (s.silent) continue
    if (s.mode === 'home') {
      const b = bearingToCamp(s)
      if (b.m < STEP_M) {
        s.lat = props.camp.lat
        s.lon = props.camp.lon
        sims.value.delete(id)
        triggerRef(sims)
        void telemetry(id, { lat: s.lat, lon: s.lon, accuracy: 5, battery: Math.round(s.battery), activity: 'immobile', heartRate: 78 }).catch(() => undefined)
        continue
      }
      s.heading = b.deg
    } else {
      // Marche en ballade : le cap dérive doucement.
      s.heading = (s.heading + (Math.random() - 0.5) * 40 + 360) % 360
    }
    const rad = (s.heading * Math.PI) / 180
    s.lat += (Math.cos(rad) * STEP_M) / M_PER_DEG_LAT
    s.lon += (Math.sin(rad) * STEP_M) / mPerDegLon(s.lat)
    s.battery = Math.max(1, s.battery - 0.25)
    void telemetry(id, {
      lat: Number(s.lat.toFixed(6)),
      lon: Number(s.lon.toFixed(6)),
      accuracy: 6,
      battery: Math.round(s.battery),
      activity: 'marche',
      heartRate: 95 + Math.round(Math.random() * 20),
    }).catch((e) => {
      errorText.value = errorMessage(e)
    })
  }
  triggerRef(sims)
  if (sims.value.size === 0) stopTimer()
}

function startTimer(): void {
  if (timer === null) timer = window.setInterval(() => void tick(), TICK_MS)
}

function stopTimer(): void {
  if (timer !== null) window.clearInterval(timer)
  timer = null
}

function walk(): void {
  const e = selected.value
  if (!e) return
  const s = ensureSim(e)
  s.mode = 'walk'
  s.silent = false
  triggerRef(sims)
  startTimer()
  log.value = `${e.name} marche (un point toutes les 2 s).`
}

function goHome(): void {
  const e = selected.value
  if (!e) return
  const s = ensureSim(e)
  s.mode = 'home'
  s.silent = false
  triggerRef(sims)
  startTimer()
  log.value = `${e.name} rentre au camp.`
}

function stop(): void {
  sims.value.delete(selectedId.value)
  triggerRef(sims)
  log.value = `${selected.value?.name ?? ''} s'arrête.`
}

async function run(label: string, fn: () => Promise<unknown>): Promise<void> {
  if (busy.value) return
  busy.value = true
  errorText.value = null
  try {
    await fn()
    log.value = label
  } catch (e) {
    errorText.value = errorMessage(e)
  } finally {
    busy.value = false
    triggerRef(sims)
  }
}

function fall(): void {
  const e = selected.value
  if (!e) return
  const s = ensureSim(e)
  sims.value.delete(e.id)
  triggerRef(sims)
  void run(`Chute simulée pour ${e.name} : le QG reçoit une alerte critique.`, () =>
    telemetry(e.id, { lat: s.lat, lon: s.lon, activity: 'immobile', fall: true, heartRate: 128 }),
  )
}

function lowBattery(): void {
  const e = selected.value
  if (!e) return
  const s = ensureSim(e)
  s.battery = 7
  void run(`Batterie de ${e.name} à 7 %.`, () =>
    telemetry(e.id, { battery: 7, charging: false }),
  )
}

function silence(): void {
  const e = selected.value
  if (!e) return
  const s = ensureSim(e)
  s.silent = true
  triggerRef(sims)
  log.value = `${e.name} ne répond plus. Le QG lèvera « Silence radio » après 5 min sans nouvelles, puis une alerte critique à 15 min.`
}

function hazardAhead(): void {
  const e = selected.value
  if (!e) return
  const s = ensureSim(e)
  const rad = (s.heading * Math.PI) / 180
  const lat = s.lat + (Math.cos(rad) * 150) / M_PER_DEG_LAT
  const lon = s.lon + (Math.sin(rad) * 150) / mPerDegLon(s.lat)
  void run(`Serpent signalé 150 m devant ${e.name}.`, () =>
    api.post('/api/hazards', {
      type: 'serpent',
      lat: Number(lat.toFixed(6)),
      lon: Number(lon.toFixed(6)),
      radiusM: 180,
      note: 'Signalé par le simulateur de terrain',
      ttlMinutes: 60,
    }),
  )
}

function launchOuting(): void {
  const e = selected.value
  if (!e) return
  void run(`Sortie lancée pour ${e.name} (départ forcé, le QG est alerté).`, async () => {
    const m = await api.post<Mission>('/api/missions', {
      templateId: 'sortie-extravehiculaire',
      explorerId: e.id,
      durationMin: 45,
    })
    await api.post(`/api/missions/${enc(m.id)}/start`, { force: true, reason: 'Simulation de démonstration' })
  })
}

onUnmounted(() => {
  stopTimer()
  sims.value.clear()
})

const status = computed(() => {
  const s = sim.value
  if (!s) return 'À l’arrêt'
  if (s.silent) return 'Silence radio'
  return s.mode === 'home' ? 'Rentre au camp' : 'En marche'
})
</script>

<template>
  <section class="card sim" aria-labelledby="sim-title">
    <div class="card-head">
      <h2 id="sim-title" class="card-title">Simulateur de terrain</h2>
      <span class="card-meta">Vraie télémétrie envoyée à l'API : toute la chaîne réagit.</span>
    </div>

    <div class="sim-top">
      <label class="field">
        <span class="label">Explorateur</span>
        <select v-model="selectedId" class="select">
          <option v-for="e in explorers" :key="e.id" :value="e.id">{{ e.name }}</option>
        </select>
      </label>
      <div>
        <span class="label">État simulé</span>
        <span class="state">{{ status }}<template v-if="sim"> · <span class="ro">{{ Math.round(sim.battery) }}<span class="unit">%</span></span></template></span>
      </div>
    </div>

    <div class="buttons">
      <button type="button" class="btn" :disabled="busy || !!selected?.missionId" @click="launchOuting">Lancer une sortie</button>
      <button type="button" class="btn" :disabled="!selected" @click="walk">Faire marcher</button>
      <button type="button" class="btn" :disabled="!selected" @click="goHome">Rentrer au camp</button>
      <button type="button" class="btn" :disabled="!sim" @click="stop">Arrêter</button>
      <button type="button" class="btn" :disabled="busy || !selected" @click="hazardAhead">Danger devant</button>
      <button type="button" class="btn" :disabled="busy || !selected" @click="lowBattery">Batterie faible</button>
      <button type="button" class="btn" :disabled="!selected" @click="silence">Silence radio</button>
      <button type="button" class="btn danger" :disabled="busy || !selected" @click="fall">Chute</button>
    </div>

    <p v-if="log" class="log">{{ log }}</p>
    <p v-if="errorText" class="error-note">{{ errorText }}</p>
  </section>
</template>

<style scoped>
.sim {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.sim .card-head {
  flex-wrap: wrap;
  margin-bottom: 0;
}

.sim-top {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 24px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.select {
  min-height: 40px;
  min-width: 180px;
  padding: 0 12px;
  border: 1px solid var(--hairline-2);
  border-radius: 10px;
  background: var(--bg);
  color: var(--text);
  font: inherit;
}

.state {
  display: block;
  min-height: 40px;
  line-height: 40px;
}

.buttons {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
  gap: 8px;
}

.btn.danger {
  color: var(--negative);
  border-color: var(--negative-soft);
}

.log {
  margin: 0;
  font-size: 14px;
  color: var(--text-2);
}
</style>
