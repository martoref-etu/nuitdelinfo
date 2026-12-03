<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, onUnmounted, shallowRef, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { api, enc, errorMessage, isAbort } from '@/api/client'
import type { Alert, Cockpit, ExplorerView } from '@/api/types'
import HoldButton from '@/components/HoldButton.vue'
import MissionPanel from '@/components/MissionPanel.vue'
import { useAlertVoice } from '@/composables/useAlertVoice'
import { useCompass } from '@/composables/useCompass'
import { useLiveData } from '@/composables/useLiveData'
import { useOutbox } from '@/composables/useOutbox'
import { useSharePref, useVoicePref } from '@/composables/usePrefs'
import { useTelemetrySender } from '@/composables/useTelemetrySender'
import { ACTIVITY_LABEL, LEVEL_LABEL, SEVERITY_LABEL, STATUS_LABEL, ago, clockTime, distance } from '@/utils/format'
import { formatNumber } from '@/utils/memory'

// Le test n'est téléchargé que lorsqu'on l'ouvre.
const VigilanceTest = defineAsyncComponent(() => import('@/components/VigilanceTest.vue'))

const LAST_KEY = 'namib:explorer-id'

const route = useRoute()
const explorerId = computed(() => {
  const id = route.params.id
  return typeof id === 'string' && id ? id : null
})

// ---------------------------------------------------------------------------
// Choix de l'explorateur (quand l'URL n'en donne pas)

const explorers = shallowRef<ExplorerView[] | null>(null)
const pickerError = shallowRef<string | null>(null)
const lastId = shallowRef<string | null>(null)
let pickerController: AbortController | null = null

async function loadExplorers(): Promise<void> {
  pickerController?.abort()
  pickerController = new AbortController()
  try {
    explorers.value = await api.get<ExplorerView[]>('/api/explorers', pickerController.signal)
    pickerError.value = null
  } catch (e) {
    if (!isAbort(e)) pickerError.value = errorMessage(e)
  }
}

// ---------------------------------------------------------------------------
// Tableau de bord

const vigilancePrompt = shallowRef<string | null>(null)
const showVigilance = shallowRef(false)
// Incrémenté à chaque événement : le panneau mission relit sa préparation.
const refreshKey = shallowRef(0)

const { data, error, connected, refresh } = useLiveData<Cockpit>(
  () => (explorerId.value ? `/api/explorers/${enc(explorerId.value)}/cockpit` : null),
  {
    stream: () => (explorerId.value ? `/api/events?explorerId=${enc(explorerId.value)}` : null),
    onEvent: (e) => {
      if (e.type === 'vigilance_request') {
        const msg = (e.data as { message?: string } | null)?.message
        vigilancePrompt.value = msg ?? null
        showVigilance.value = true
        navigator.vibrate?.([120, 80, 120])
        return false
      }
      // Les confirmations et actions IA concernent l'écran du QG.
      if (e.type === 'confirmation_request' || e.type === 'ai_action') return false
      refreshKey.value++
    },
  },
)

const cockpit = computed(() => data.value)

function severityOrder(a: Alert): number {
  return a.severity === 'critical' ? 0 : a.severity === 'warning' ? 1 : 2
}
const alerts = computed(() =>
  [...(cockpit.value?.alerts ?? [])].sort((a, b) => severityOrder(a) - severityOrder(b)),
)
const nextHours = computed(() => cockpit.value?.weather.hourly.slice(1, 7) ?? [])

// Voix et vibration pour chaque nouvelle alerte.
const { flag: voiceOn, toggle: toggleVoice } = useVoicePref()
const { canSpeak, test: testVoice } = useAlertVoice(computed(() => cockpit.value?.alerts))

// Le téléphone rend compte au QG (position, batterie, chute), hors ligne compris.
const { flag: shareOn, toggle: toggleShare } = useSharePref()
const { lastSentAt, gpsError, fallDetected } = useTelemetrySender(explorerId, shareOn)
const { queue, online, send } = useOutbox()

// Boussole : capteur du téléphone, sinon cap calculé nord en haut.
const compass = useCompass()
const heading = compass.heading
const compassState = compass.state
const bearing = computed(() => cockpit.value?.camp.bearingDeg ?? null)
const dialRotation = computed(() => (heading.value === null ? 0 : -heading.value))
const needleRotation = computed(() => (bearing.value ?? 0) + dialRotation.value)
const turnHint = computed(() => {
  if (heading.value === null || bearing.value === null) return null
  const d = ((bearing.value - heading.value + 540) % 360) - 180
  if (Math.abs(d) <= 10) return 'Droit devant'
  return d > 0 ? `${Math.round(d)}° à droite` : `${Math.round(-d)}° à gauche`
})

// SOS : maintenu 2 s, mis en file s'il n'y a pas de réseau.
const sosState = shallowRef<'idle' | 'sending' | 'sent' | 'queued'>('idle')
const sosSentAt = shallowRef<string | null>(null)
const sosError = shallowRef<string | null>(null)

async function sendSos(): Promise<void> {
  if (!explorerId.value || sosState.value === 'sending') return
  sosState.value = 'sending'
  try {
    const res = await send<Alert>('sos', 'POST', `/api/explorers/${enc(explorerId.value)}/sos`, {})
    if (res.queued) {
      sosState.value = 'queued'
    } else {
      sosState.value = 'sent'
      sosSentAt.value = res.data.createdAt
      void refresh()
    }
    sosError.value = null
  } catch (e) {
    sosState.value = 'idle'
    sosError.value = errorMessage(e)
  }
}

// Le SOS mis en file est parti : on le signale dès que la file se vide.
watch(
  () => queue.value.some((q) => q.kind === 'sos'),
  (has, had) => {
    if (had && !has && sosState.value === 'queued') {
      sosState.value = 'sent'
      sosSentAt.value = new Date().toISOString()
      void refresh()
    }
  },
)

function openVigilance(): void {
  vigilancePrompt.value = null
  showVigilance.value = true
}

watch(
  explorerId,
  (id) => {
    showVigilance.value = false
    sosState.value = 'idle'
    sosSentAt.value = null
    if (id) {
      try {
        localStorage.setItem(LAST_KEY, id)
      } catch {
        // Stockage indisponible : rien de grave.
      }
    } else {
      void loadExplorers()
    }
  },
  { immediate: true },
)

onMounted(() => {
  try {
    lastId.value = localStorage.getItem(LAST_KEY)
  } catch {
    lastId.value = null
  }
})

onUnmounted(() => pickerController?.abort())

const linkLabel = computed(() => {
  if (!online.value) return 'hors ligne'
  return connected.value ? 'liaison temps réel' : 'liaison interrompue'
})

const isoOf = (ms: number) => new Date(ms).toISOString()
</script>

<template>
  <!-- Choix de l'explorateur -->
  <section v-if="!explorerId" class="picker" aria-labelledby="picker-title">
    <h1 id="picker-title" class="page-title">Quel explorateur ?</h1>
    <p class="page-sub">Ouvrez cet écran sur le téléphone de l'explorateur.</p>
    <p v-if="pickerError" class="error-note">Liste indisponible : {{ pickerError }}</p>
    <p v-else-if="!explorers" class="empty-note">Chargement…</p>
    <p v-else-if="explorers.length === 0" class="empty-note">Aucun explorateur enregistré.</p>
    <ul v-else class="picker-list">
      <li v-for="e in explorers" :key="e.id">
        <RouterLink :to="`/explorateur/${e.id}`" class="picker-item">
          <span>
            <span class="picker-name">{{ e.name }}</span>
            <span class="label">{{ e.role || STATUS_LABEL[e.status] }}<template v-if="e.id === lastId"> · dernier ouvert</template></span>
          </span>
          <span class="level" :data-level="e.level">{{ LEVEL_LABEL[e.level] }}</span>
        </RouterLink>
      </li>
    </ul>
  </section>

  <!-- Tableau de bord du téléphone -->
  <div v-else class="cockpit">
    <p v-if="error && !cockpit" class="error-note">Tableau de bord indisponible : {{ error }}</p>
    <p v-else-if="!cockpit" class="empty-note">Chargement du tableau de bord…</p>

    <template v-if="cockpit">
      <header class="who">
        <div>
          <h1 class="page-title">{{ cockpit.explorer.name }}</h1>
          <p class="page-sub">
            {{ STATUS_LABEL[cockpit.explorer.status] }}<template v-if="cockpit.explorer.role"> · {{ cockpit.explorer.role }}</template>
            · <span :class="{ stale: !connected || !online }">{{ linkLabel }}</span>
            <template v-if="queue.length"> · {{ queue.length }} envoi{{ queue.length > 1 ? 's' : '' }} en attente</template>
          </p>
        </div>
        <RouterLink to="/explorateur" class="switch-link">Changer</RouterLink>
      </header>

      <section class="headline" :data-level="cockpit.level" aria-live="polite">
        <span class="label">{{ LEVEL_LABEL[cockpit.level] }}</span>
        <p class="headline-text">{{ cockpit.headline }}</p>
        <p v-if="error" class="error-note">Hors ligne, dernier état connu. ({{ error }})</p>
      </section>

      <div class="grid">
        <div class="col col-main">
          <!-- Retour au camp : le grand cadran -->
          <section class="card camp" aria-labelledby="camp-title">
            <div class="card-head">
              <h2 id="camp-title" class="card-title">Retour au camp</h2>
              <span class="card-meta">{{ heading !== null ? 'boussole du téléphone' : 'cap calculé, nord en haut' }}</span>
            </div>
            <div v-if="cockpit.camp.distanceM !== undefined" class="camp-body">
              <svg class="dial" viewBox="0 0 240 240" role="img" :aria-label="`Camp à ${cockpit.camp.bearingDeg} degrés, ${cockpit.camp.direction}`">
                <g :transform="`rotate(${dialRotation} 120 120)`">
                  <circle cx="120" cy="120" r="112" class="dial-ring" />
                  <g class="dial-ticks">
                    <line
                      v-for="t in 72"
                      :key="t"
                      x1="120"
                      y1="10"
                      x2="120"
                      :y2="(t - 1) % 18 === 0 ? 26 : (t - 1) % 6 === 0 ? 20 : 15"
                      :class="{ major: (t - 1) % 6 === 0 }"
                      :transform="`rotate(${(t - 1) * 5} 120 120)`"
                    />
                  </g>
                  <text v-for="(c, i) in ['N', 'E', 'S', 'O']" :key="c" x="120" y="44" class="dial-card" :transform="`rotate(${i * 90} 120 120)`">{{ c }}</text>
                </g>
                <g :transform="`rotate(${needleRotation} 120 120)`">
                  <path d="M120 40 L131 124 L120 116 L109 124 Z" class="needle" />
                </g>
                <circle cx="120" cy="120" r="5" class="hub" />
                <path d="M120 2 L126 10 L114 10 Z" class="lubber" />
              </svg>
              <div class="camp-readouts">
                <div>
                  <span class="label">Distance</span>
                  <span class="ro big">{{ distance(cockpit.camp.distanceM).value }}<span class="unit">{{ distance(cockpit.camp.distanceM).unit }}</span></span>
                </div>
                <div class="pair">
                  <div>
                    <span class="label">Cap</span>
                    <span class="ro">{{ cockpit.camp.bearingDeg }}<span class="unit">° {{ cockpit.camp.direction }}</span></span>
                  </div>
                  <div v-if="turnHint">
                    <span class="label">Tourner</span>
                    <span class="ro">{{ turnHint }}</span>
                  </div>
                </div>
                <button v-if="compassState === 'off'" type="button" class="btn" @click="compass.enable">Activer la boussole</button>
                <p v-else-if="compassState === 'denied'" class="empty-note">Capteur refusé : cap calculé.</p>
                <p v-else-if="compassState === 'on' && heading === null" class="empty-note">En attente du magnétomètre…</p>
              </div>
            </div>
            <p v-else class="empty-note">Position inconnue : activez le partage de position plus bas.</p>
          </section>

          <MissionPanel
            :explorer-id="cockpit.explorer.id"
            :active="cockpit.mission ?? null"
            :refresh-key="refreshKey"
            @changed="refresh"
          />
        </div>

        <div class="col col-side">
          <!-- Gestes d'urgence -->
          <section class="card actions" aria-label="Urgence et vigilance">
            <HoldButton label="SOS" :disabled="sosState === 'sending'" @complete="sendSos" />
            <div class="actions-side">
              <p v-if="sosState === 'sent' && sosSentAt" class="sos-note">SOS reçu par le QG à {{ clockTime(sosSentAt) }}.</p>
              <p v-else-if="sosState === 'queued'" class="sos-note queued">Pas de réseau : SOS gardé, renvoyé dès que la liaison revient.</p>
              <p v-else-if="sosState === 'sending'" class="sos-note">Envoi du SOS…</p>
              <p v-else class="sos-note">Maintenez 2 s pour alerter le QG avec votre position.</p>
              <p v-if="sosError" class="error-note">SOS refusé : {{ sosError }}</p>
              <button type="button" class="btn wide" @click="openVigilance">Test de vigilance</button>
            </div>
          </section>

          <VigilanceTest
            v-if="showVigilance"
            class="vig"
            :explorer-id="cockpit.explorer.id"
            :prompt="vigilancePrompt ?? undefined"
            @close="showVigilance = false"
            @done="refresh"
          />

          <!-- Alertes et dangers -->
          <section class="card alerts" aria-labelledby="alerts-title">
            <div class="card-head">
              <h2 id="alerts-title" class="card-title">Alertes</h2>
              <span class="card-meta">{{ alerts.length }} ouverte{{ alerts.length > 1 ? 's' : '' }}</span>
            </div>
            <ul v-if="alerts.length" class="rows">
              <li v-for="a in alerts" :key="a.id">
                <div class="row-top">
                  <span class="row-title">{{ a.title }}</span>
                  <span class="sev" :data-severity="a.severity">{{ SEVERITY_LABEL[a.severity] }}</span>
                </div>
                <p class="row-text">{{ a.message }}</p>
                <span class="label">{{ clockTime(a.createdAt) }}<template v-if="!a.explorerId"> · à tous</template><template v-if="a.source === 'ia'"> · via IA</template></span>
              </li>
            </ul>
            <p v-else class="empty-note">Aucune alerte.</p>

            <template v-if="cockpit.nearbyHazards.length">
              <h3 class="sub-title">Dangers à moins de 3 km</h3>
              <ul class="rows">
                <li v-for="h in cockpit.nearbyHazards" :key="h.id">
                  <div class="row-top">
                    <span class="row-title">{{ h.type }}</span>
                    <span v-if="h.inside" class="sev" data-level="attention">vous êtes dans la zone</span>
                    <span v-else class="ro">{{ distance(h.distanceM).value }}<span class="unit">{{ distance(h.distanceM).unit }} {{ h.direction }}</span></span>
                  </div>
                  <p v-if="h.note" class="row-text">{{ h.note }}</p>
                </li>
              </ul>
            </template>
          </section>

          <!-- Constantes -->
          <section class="card" aria-labelledby="vitals-title">
            <div class="card-head">
              <h2 id="vitals-title" class="card-title">État</h2>
              <span class="card-meta">vu {{ ago(cockpit.explorer.lastSeenAt) }}</span>
            </div>
            <div class="vitals">
              <div>
                <span class="label">Batterie{{ cockpit.explorer.charging ? ' · en charge' : '' }}</span>
                <span v-if="cockpit.explorer.battery !== undefined" class="ro" :data-level="cockpit.explorer.battery < 20 ? 'attention' : undefined">{{ cockpit.explorer.battery }}<span class="unit">%</span></span>
                <span v-else class="ro none">—</span>
              </div>
              <div>
                <span class="label">Pouls</span>
                <span v-if="cockpit.explorer.heartRate !== undefined" class="ro">{{ cockpit.explorer.heartRate }}<span class="unit">bpm</span></span>
                <span v-else class="ro none">—</span>
              </div>
              <div>
                <span class="label">Vigilance</span>
                <span v-if="cockpit.explorer.vigilance" class="ro">{{ cockpit.explorer.vigilance.score }}<span class="unit">/ 100</span></span>
                <span v-else class="ro none">—</span>
              </div>
              <div>
                <span class="label">Activité</span>
                <span class="value-text">{{ cockpit.explorer.activity ? ACTIVITY_LABEL[cockpit.explorer.activity] ?? cockpit.explorer.activity : '—' }}</span>
              </div>
            </div>
          </section>

          <!-- Téléphone -->
          <section class="card" aria-labelledby="phone-title">
            <div class="card-head">
              <h2 id="phone-title" class="card-title">Ce téléphone</h2>
              <span class="card-meta">{{ online ? 'réseau présent' : 'sans réseau' }}</span>
            </div>
            <ul class="toggles">
              <li>
                <button type="button" class="toggle-row" role="switch" :aria-checked="shareOn" @click="toggleShare">
                  <span>
                    <span class="toggle-label">Partager ma position</span>
                    <span class="label">
                      <template v-if="!shareOn">GPS, batterie et détection de chute, toutes les 30 s</template>
                      <template v-else-if="gpsError">{{ gpsError }}</template>
                      <template v-else-if="lastSentAt">Dernier envoi {{ ago(isoOf(lastSentAt)) }}</template>
                      <template v-else>Recherche du GPS…</template>
                    </span>
                  </span>
                  <span class="switch" :data-on="shareOn" aria-hidden="true"><span class="knob" /></span>
                </button>
              </li>
              <li>
                <button type="button" class="toggle-row" role="switch" :aria-checked="voiceOn" :disabled="!canSpeak" @click="toggleVoice">
                  <span>
                    <span class="toggle-label">Lire les alertes à voix haute</span>
                    <span class="label">{{ canSpeak ? 'En français, avec vibration selon la gravité' : 'Synthèse vocale absente sur cet appareil' }}</span>
                  </span>
                  <span class="switch" :data-on="voiceOn" aria-hidden="true"><span class="knob" /></span>
                </button>
              </li>
            </ul>
            <p v-if="fallDetected" class="sos-note queued">Chute détectée à {{ clockTime(isoOf(fallDetected)) }}, le QG est prévenu.</p>
            <button v-if="canSpeak && voiceOn" type="button" class="btn" @click="testVoice">Essayer la voix</button>
          </section>

          <!-- Météo -->
          <section class="card" aria-labelledby="weather-title">
            <div class="card-head">
              <h2 id="weather-title" class="card-title">Météo</h2>
              <span class="card-meta">{{ cockpit.weather.source === 'open-meteo' ? 'Open-Meteo' : 'simulation hors ligne' }}</span>
            </div>
            <div class="weather-now">
              <span class="ro big">{{ formatNumber(cockpit.weather.current.temperature) }}<span class="unit">°C</span></span>
              <span class="weather-desc">{{ cockpit.weather.current.description }}</span>
            </div>
            <div class="vitals">
              <div>
                <span class="label">Vent</span>
                <span class="ro">{{ formatNumber(cockpit.weather.current.windSpeed) }}<span class="unit">km/h</span></span>
              </div>
              <div>
                <span class="label">Pluie</span>
                <span class="ro">{{ cockpit.weather.current.precipitationProbability }}<span class="unit">%</span></span>
              </div>
            </div>
            <ol v-if="nextHours.length" class="hours" aria-label="Prochaines heures">
              <li v-for="h in nextHours" :key="h.time">
                <span class="label">{{ clockTime(h.time) }}</span>
                <span class="ro">{{ formatNumber(h.temperature) }}<span class="unit">°</span></span>
              </li>
            </ol>
            <ul v-if="cockpit.weather.risks.length" class="rows risks">
              <li v-for="r in cockpit.weather.risks" :key="r.type + r.at">
                <div class="row-top">
                  <span class="row-title">{{ r.message }}</span>
                  <span class="sev" :data-severity="r.severity">{{ clockTime(r.at) }}</span>
                </div>
              </li>
            </ul>
          </section>
        </div>
      </div>
    </template>
  </div>
</template>

<style scoped>
.page-title {
  margin: 0;
  font-size: 20px;
  line-height: 28px;
  font-weight: 500;
}

.page-sub {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--text-2);
}

.stale {
  color: var(--accent);
}

/* Choix */
.picker {
  max-width: 560px;
}

.picker .page-sub {
  margin-bottom: 24px;
}

.picker-list {
  list-style: none;
  margin: 0;
  padding: 0;
  border: 1px solid var(--hairline);
  border-radius: 16px;
  background: var(--surface);
}

.picker-list li + li {
  border-top: 1px solid var(--hairline);
}

.picker-item {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 16px;
  min-height: 64px;
  padding: 12px 20px;
  color: var(--text);
  text-decoration: none;
}

.picker-item:hover .picker-name {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.picker-name {
  display: block;
  font-size: 15px;
}

.level {
  font-size: 13px;
  color: var(--text-2);
}

/* Tableau de bord */
.cockpit {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.who {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 16px;
}

.switch-link {
  display: inline-flex;
  align-items: center;
  min-height: 40px;
  font-size: 13px;
  color: var(--text-2);
  white-space: nowrap;
}

.headline {
  padding: 4px 0 4px 16px;
  border-left: 2px solid var(--hairline-2);
  color: var(--text);
}

.headline[data-level='attention'] {
  border-left-color: var(--accent);
}

.headline[data-level='danger'] {
  border-left-color: var(--negative);
}

.headline .label {
  color: inherit;
}

.headline[data-level='ok'] .label {
  color: var(--muted);
}

.headline-text {
  margin: 4px 0 0;
  font-size: 22px;
  line-height: 30px;
  color: var(--text);
  text-wrap: balance;
}

.grid {
  display: grid;
  grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
  gap: 20px;
  align-items: start;
}

.col {
  display: flex;
  flex-direction: column;
  gap: 20px;
  min-width: 0;
}

.ro.big {
  font-size: 44px;
  line-height: 1;
  letter-spacing: -0.02em;
}

.ro.big .unit {
  margin-left: 6px;
  font-size: 15px;
  letter-spacing: 0;
}

/* Cadran */
.camp-body {
  display: flex;
  align-items: center;
  gap: 32px;
}

.dial {
  width: 240px;
  height: 240px;
  flex: none;
}

.dial-ring {
  fill: var(--bg);
  stroke: var(--hairline-2);
}

.dial-ticks line {
  stroke: var(--muted);
  stroke-width: 1;
}

.dial-ticks line.major {
  stroke: var(--text-2);
  stroke-width: 1.5;
}

.dial-card {
  fill: var(--text-2);
  font-family: var(--mono);
  font-size: 13px;
  text-anchor: middle;
}

.needle {
  fill: var(--accent);
}

.hub {
  fill: var(--bg);
  stroke: var(--accent);
  stroke-width: 2;
}

.lubber {
  fill: var(--text);
}

.camp-readouts {
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-width: 0;
}

.pair {
  display: flex;
  flex-wrap: wrap;
  gap: 24px;
}

/* Urgence */
.actions {
  display: flex;
  align-items: center;
  gap: 20px;
}

.actions-side {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
  flex: 1;
}

.sos-note {
  margin: 0;
  font-size: 13px;
  color: var(--text-2);
}

.sos-note.queued {
  color: var(--accent);
}

.btn.wide {
  min-height: 52px;
  font-size: 15px;
}

/* Réglages du téléphone */
.toggles {
  list-style: none;
  margin: 0 0 12px;
  padding: 0;
}

.toggles li + li {
  border-top: 1px solid var(--hairline);
}

.toggle-row {
  appearance: none;
  width: 100%;
  min-height: 60px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 8px 0;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}

.toggle-row:disabled {
  opacity: 0.5;
  cursor: default;
}

.toggle-label {
  display: block;
}

.switch {
  flex: none;
  position: relative;
  width: 44px;
  height: 26px;
  border-radius: 13px;
  border: 1px solid var(--hairline-2);
  background: var(--bg);
}

.knob {
  position: absolute;
  top: 3px;
  left: 3px;
  width: 18px;
  height: 18px;
  border-radius: 9px;
  background: var(--muted);
  transition: transform 160ms var(--ease);
}

.switch[data-on='true'] {
  border-color: var(--text-2);
  background: var(--surface-2);
}

.switch[data-on='true'] .knob {
  transform: translateX(18px);
  background: var(--text);
}

/* État, alertes, météo */
.vitals {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(100px, 1fr));
  gap: 16px;
}

.value-text {
  font-size: 15px;
}

.rows {
  list-style: none;
  margin: 0;
  padding: 0;
}

.rows li {
  padding: 12px 0;
}

.rows li:first-child {
  padding-top: 0;
}

.rows li + li {
  border-top: 1px solid var(--hairline);
}

.row-top {
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  gap: 12px;
}

.row-title {
  min-width: 0;
}

.sev {
  flex: none;
  font-size: 12px;
  color: var(--muted);
}

.row-text {
  margin: 4px 0;
  font-size: 13px;
  color: var(--text-2);
}

.sub-title {
  margin: 20px 0 12px;
  font-size: 13px;
  font-weight: 500;
  color: var(--text-2);
}

.weather-now {
  display: flex;
  align-items: baseline;
  gap: 12px;
  margin-bottom: 16px;
}

.weather-desc {
  color: var(--text-2);
}

.hours {
  list-style: none;
  display: flex;
  justify-content: space-between;
  gap: 8px;
  margin: 16px 0 0;
  padding: 16px 0 0;
  border-top: 1px solid var(--hairline);
}

.hours li {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
}

.risks {
  margin-top: 16px;
  padding-top: 12px;
  border-top: 1px solid var(--hairline);
}

/* Téléphone : une colonne, l'urgence et le cap juste sous le message principal. */
@media (max-width: 860px) {
  .grid {
    display: flex;
    flex-direction: column;
    align-items: stretch;
  }

  .col {
    display: contents;
  }

  .actions,
  .vig {
    order: -3;
  }

  .camp {
    order: -2;
  }

  .alerts {
    order: -1;
  }

  .headline-text {
    font-size: 19px;
    line-height: 26px;
  }

  .camp-body {
    flex-direction: column;
    align-items: stretch;
    gap: 20px;
  }

  .dial {
    width: min(280px, 100%);
    height: auto;
    aspect-ratio: 1;
    align-self: center;
  }
}

@media (max-width: 400px) {
  .actions {
    gap: 16px;
  }
}
</style>
