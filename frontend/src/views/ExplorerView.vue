<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, onUnmounted, shallowRef, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { api, enc, errorMessage, isAbort } from '@/api/client'
import type { Alert, Cockpit, ExplorerView } from '@/api/types'
import GuidedTour from '@/components/GuidedTour.vue'
import HoldButton from '@/components/HoldButton.vue'
import MissionPanel from '@/components/MissionPanel.vue'
import { useAlertVoice } from '@/composables/useAlertVoice'
import { useCompass } from '@/composables/useCompass'
import { useLiveData } from '@/composables/useLiveData'
import { useEcoMode } from '@/composables/useMemoryGuard'
import { useOutbox } from '@/composables/useOutbox'
import { useSharePref, useVoicePref } from '@/composables/usePrefs'
import { useTelemetrySender } from '@/composables/useTelemetrySender'
import { useTour, type TourStep } from '@/composables/useTour'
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
const { flag: shareOn, toggle: toggleShare, set: setShare } = useSharePref()
// Économie de batterie : choisie à la main, ou automatique sous 30 %.
const { ecoMode: saverOn, toggleEcoMode: toggleSaver, lowPower, batteryLow } = useEcoMode()
const { lastSentAt, gpsError, fallDetected, saving } = useTelemetrySender(explorerId, shareOn, lowPower)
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
  if (!online.value) return 'pas de réseau, vos envois attendent'
  return connected.value ? 'le QG vous suit en direct' : 'liaison avec le QG en cours…'
})

// Visite guidée : à la première ouverture du téléphone, une fois l'écran chargé.
const tourReady = computed(() => cockpit.value !== null)
const tour = useTour('explorateur', tourReady)
const tourSteps = computed<TourStep[]>(() => [
  {
    title: `Bonjour ${cockpit.value?.explorer.name ?? ''}`.trim(),
    text: "Ce téléphone vous relie au QG pendant vos sorties. Voici l'essentiel en six étapes, ça prend une minute.",
  },
  {
    target: 'headline',
    title: 'Ce qui compte maintenant',
    text: 'Ce bandeau résume votre situation en une phrase. Vert : tout va bien. Ambre : restez attentif. Rouge : agissez.',
  },
  {
    target: 'sos',
    title: 'En cas de problème, maintenez SOS',
    text: "Gardez le doigt appuyé deux secondes, l'anneau se remplit. Le QG reçoit votre position. Sans réseau, l'appel part dès qu'il revient.",
  },
  {
    target: 'camp',
    title: 'Retrouver le camp',
    text: 'La flèche montre le camp et la distance qui reste. Activez la boussole pour que la flèche suive le téléphone.',
  },
  {
    target: 'mission',
    title: 'Préparer une sortie',
    text: "Cochez la check-list avant de partir. Le départ se débloque quand tout est prêt : eau, batterie, météo, vigilance.",
  },
  {
    target: 'settings',
    title: 'Laissez le QG vous suivre',
    text: "Partagez votre position pour qu'on puisse vous retrouver. Sous 30 % de batterie, le téléphone passe seul en économie.",
  },
])

function shareFromCamp(): void {
  setShare(true)
}

const isoOf = (ms: number) => new Date(ms).toISOString()
</script>

<template>
  <!-- Choix de l'explorateur -->
  <section v-if="!explorerId" class="picker" aria-labelledby="picker-title">
    <h1 id="picker-title" class="page-title">Qui êtes-vous ?</h1>
    <p class="page-sub">Touchez votre nom. Ce téléphone s'en souviendra la prochaine fois.</p>
    <p v-if="pickerError" class="error-note">Liste indisponible : {{ pickerError }}</p>
    <p v-else-if="!explorers" class="empty-note">Chargement…</p>
    <p v-else-if="explorers.length === 0" class="empty-note">Personne n'est encore inscrit. Le QG peut ajouter un explorateur.</p>
    <ul v-else class="picker-list">
      <li v-for="e in explorers" :key="e.id">
        <RouterLink :to="`/explorateur/${e.id}`" class="picker-item">
          <span>
            <span class="picker-name">{{ e.name }}</span>
            <span class="label">{{ e.role || STATUS_LABEL[e.status] }}<template v-if="e.id === lastId"> · dernière fois sur ce téléphone</template></span>
          </span>
          <span class="level" :data-level="e.level">{{ LEVEL_LABEL[e.level] }}</span>
        </RouterLink>
      </li>
    </ul>
  </section>

  <!-- Tableau de bord du téléphone -->
  <div v-else class="cockpit">
    <p v-if="error && !cockpit" class="error-note">Tableau de bord indisponible : {{ error }}</p>
    <p v-else-if="!cockpit" class="empty-note">Chargement…</p>

    <template v-if="cockpit">
      <header class="who">
        <div>
          <h1 class="page-title">{{ cockpit.explorer.name }}</h1>
          <p class="page-sub">
            {{ STATUS_LABEL[cockpit.explorer.status] }}<template v-if="cockpit.explorer.role"> · {{ cockpit.explorer.role }}</template>
            · <span :class="{ stale: !connected || !online }">{{ linkLabel }}</span>
            <template v-if="queue.length"> · {{ queue.length }} envoi{{ queue.length > 1 ? 's' : '' }} en attente</template>
            <template v-if="lowPower"> · économie de batterie</template>
          </p>
        </div>
        <RouterLink to="/explorateur" class="switch-link">Ce n'est pas moi</RouterLink>
      </header>

      <!-- Ce qu'il faut savoir tout de suite, et le geste d'urgence à côté -->
      <div class="now">
        <section class="headline" data-tour="headline" :data-level="cockpit.level" aria-live="polite">
          <span class="headline-level">{{ LEVEL_LABEL[cockpit.level] }}</span>
          <p class="headline-text">{{ cockpit.headline.replace(/\.$/, '') }}</p>
          <p v-if="error" class="error-note">Pas de nouvelles du QG depuis un moment : voici le dernier état connu</p>
        </section>

        <section class="urgent" data-tour="sos" aria-label="Urgence et vigilance">
          <HoldButton label="SOS" :disabled="sosState === 'sending'" @complete="sendSos" />
          <div class="urgent-side">
            <p v-if="sosState === 'sent' && sosSentAt" class="sos-note">SOS reçu par le QG à {{ clockTime(sosSentAt) }}</p>
            <p v-else-if="sosState === 'queued'" class="sos-note queued">Pas de réseau : SOS gardé, renvoyé dès que la liaison revient</p>
            <p v-else-if="sosState === 'sending'" class="sos-note">Envoi du SOS…</p>
            <p v-else class="sos-note">Un problème ? Maintenez 2 s, le QG reçoit votre position</p>
            <p v-if="sosError" class="error-note">SOS refusé : {{ sosError }}</p>
            <button type="button" class="btn" @click="openVigilance">Faire le test de vigilance</button>
          </div>
        </section>
      </div>

      <VigilanceTest
        v-if="showVigilance"
        :explorer-id="cockpit.explorer.id"
        :prompt="vigilancePrompt ?? undefined"
        @close="showVigilance = false"
        @done="refresh"
      />

      <div class="grid">
        <!-- Alertes et dangers -->
        <section class="card alerts" aria-labelledby="alerts-title">
          <h2 id="alerts-title" class="card-title">Alertes<span class="count">{{ alerts.length }}</span></h2>
          <ul v-if="alerts.length" class="rows">
            <li v-for="a in alerts" :key="a.id">
              <span class="sev" :data-severity="a.severity">{{ SEVERITY_LABEL[a.severity] }} · {{ clockTime(a.createdAt) }}<template v-if="!a.explorerId"> · à tous</template><template v-if="a.source === 'ia'"> · par une IA</template></span>
              <span class="row-title">{{ a.title }}</span>
              <p class="row-text">{{ a.message }}</p>
            </li>
          </ul>
          <p v-else class="empty-note">Rien à signaler, bonne route</p>

          <template v-if="cockpit.nearbyHazards.length">
            <h3 class="sub-title">Dangers à moins de 3 km</h3>
            <ul class="rows">
              <li v-for="h in cockpit.nearbyHazards" :key="h.id">
                <div class="row-top">
                  <span class="row-title">{{ h.type }}</span>
                  <span v-if="h.inside" class="sev" data-level="danger">Vous êtes dans la zone</span>
                  <span v-else class="ro">{{ distance(h.distanceM).value }}<span class="unit">{{ distance(h.distanceM).unit }} {{ h.direction }}</span></span>
                </div>
                <p v-if="h.note" class="row-text">{{ h.note }}</p>
              </li>
            </ul>
          </template>
        </section>

        <!-- Retour au camp : le grand cadran -->
        <section class="card camp" data-tour="camp" aria-labelledby="camp-title">
          <div class="card-head">
            <h2 id="camp-title" class="card-title">Retour au camp</h2>
            <span class="card-meta">{{ heading !== null ? 'La flèche suit le téléphone' : 'Nord en haut' }}</span>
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
                <text v-for="(c, i) in ['N', 'E', 'S', 'O']" :key="c" x="120" y="46" class="dial-card" :transform="`rotate(${i * 90} 120 120)`">{{ c }}</text>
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
              <p v-else-if="compassState === 'denied'" class="empty-note">Boussole refusée : la flèche reste nord en haut</p>
              <p v-else-if="compassState === 'on' && heading === null" class="empty-note">Tournez un peu le téléphone…</p>
              <button v-else-if="compassState === 'on'" type="button" class="link-btn" @click="compass.disable">Couper la boussole (économise la batterie)</button>
            </div>
          </div>
          <div v-else class="camp-empty">
            <p class="empty-note">Le QG ne sait pas encore où vous êtes, la flèche ne peut pas vous guider.</p>
            <button v-if="!shareOn" type="button" class="btn primary" @click="shareFromCamp">Partager ma position</button>
            <p v-else class="empty-note">{{ gpsError ?? 'Recherche du GPS…' }}</p>
          </div>
        </section>

        <MissionPanel
          class="mission"
          data-tour="mission"
          :explorer-id="cockpit.explorer.id"
          :active="cockpit.mission ?? null"
          :refresh-key="refreshKey"
          @changed="refresh"
        />

        <!-- Constantes et météo -->
        <section class="card status" aria-labelledby="vitals-title">
          <div class="card-head">
            <h2 id="vitals-title" class="card-title">Vous et la météo</h2>
            <span class="card-meta">{{ cockpit.explorer.lastSeenAt ? `Dernier signal ${ago(cockpit.explorer.lastSeenAt)}` : 'Aucun signal reçu' }}</span>
          </div>
          <dl class="vitals">
            <div>
              <dt class="label">Batterie{{ cockpit.explorer.charging ? ', en charge' : '' }}</dt>
              <dd v-if="cockpit.explorer.battery !== undefined" class="ro" :data-level="cockpit.explorer.battery < 20 ? 'attention' : undefined">{{ cockpit.explorer.battery }}<span class="unit">%</span></dd>
              <dd v-else class="unknown">Inconnue</dd>
            </div>
            <div>
              <dt class="label">Pouls</dt>
              <dd v-if="cockpit.explorer.heartRate !== undefined" class="ro">{{ cockpit.explorer.heartRate }}<span class="unit">bpm</span></dd>
              <dd v-else class="unknown">Pas de capteur</dd>
            </div>
            <div>
              <dt class="label">Vigilance</dt>
              <dd v-if="cockpit.explorer.vigilance" class="ro">{{ cockpit.explorer.vigilance.score }}<span class="unit">/ 100</span></dd>
              <dd v-else class="unknown">Pas encore testée</dd>
            </div>
            <div>
              <dt class="label">Activité</dt>
              <dd v-if="cockpit.explorer.activity" class="value-text">{{ ACTIVITY_LABEL[cockpit.explorer.activity] ?? cockpit.explorer.activity }}</dd>
              <dd v-else class="unknown">Inconnue</dd>
            </div>
          </dl>

          <h3 class="sub-title">Météo<span class="sub-meta">{{ cockpit.weather.source === 'open-meteo' ? 'Open-Meteo' : 'simulation hors ligne' }}</span></h3>
          <div class="weather-now">
            <span class="ro big">{{ formatNumber(cockpit.weather.current.temperature) }}<span class="unit">°C</span></span>
            <span class="weather-desc">{{ cockpit.weather.current.description }}</span>
          </div>
          <dl class="vitals">
            <div>
              <dt class="label">Vent</dt>
              <dd class="ro">{{ formatNumber(cockpit.weather.current.windSpeed) }}<span class="unit">km/h</span></dd>
            </div>
            <div>
              <dt class="label">Risque de pluie</dt>
              <dd class="ro">{{ cockpit.weather.current.precipitationProbability }}<span class="unit">%</span></dd>
            </div>
          </dl>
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

      <!-- Réglages : utiles, mais jamais au même niveau que l'urgence -->
      <section class="settings" data-tour="settings" aria-labelledby="phone-title">
        <h2 id="phone-title" class="settings-title">Ce téléphone<span class="sub-meta">{{ online ? 'réseau présent' : 'sans réseau' }}</span></h2>
        <div class="toggles">
          <button type="button" class="toggle-row" role="switch" :aria-checked="shareOn" @click="toggleShare">
            <span>
              <span class="toggle-label">Partager ma position</span>
              <span class="label">
                <template v-if="!shareOn">Le QG voit où vous êtes et est prévenu si vous chutez</template>
                <template v-else-if="gpsError">{{ gpsError }}</template>
                <template v-else-if="lastSentAt">Envoyée {{ ago(isoOf(lastSentAt)) }}, puis toutes les {{ saving ? '2 min' : '30 s' }}</template>
                <template v-else>Recherche du GPS…</template>
              </span>
            </span>
            <span class="switch" :data-on="shareOn" aria-hidden="true"><span class="knob" /></span>
          </button>
          <button type="button" class="toggle-row" role="switch" :aria-checked="voiceOn" :disabled="!canSpeak" @click="toggleVoice">
            <span>
              <span class="toggle-label">Lire les alertes à voix haute</span>
              <span class="label">{{ canSpeak ? 'En français, avec vibration selon la gravité' : 'Synthèse vocale absente sur cet appareil' }}</span>
            </span>
            <span class="switch" :data-on="voiceOn" aria-hidden="true"><span class="knob" /></span>
          </button>
          <button type="button" class="toggle-row" role="switch" :aria-checked="lowPower" :disabled="batteryLow && !saverOn" @click="toggleSaver">
            <span>
              <span class="toggle-label">Économiser la batterie</span>
              <span class="label">
                <template v-if="batteryLow && !saverOn">Activée d'office : batterie sous 30 %</template>
                <template v-else>Position toutes les 2 min au lieu de 30 s, sans animation. S'active seule sous 30 %</template>
              </span>
            </span>
            <span class="switch" :data-on="lowPower" aria-hidden="true"><span class="knob" /></span>
          </button>
        </div>
        <p v-if="fallDetected" class="sos-note queued">Chute détectée à {{ clockTime(isoOf(fallDetected)) }}. Le QG est prévenu. Si tout va bien, faites le test de vigilance pour le rassurer.</p>
        <button v-if="canSpeak && voiceOn" type="button" class="btn" @click="testVoice">Essayer la voix</button>
      </section>
    </template>
  </div>

  <GuidedTour :steps="tourSteps" :open="tour.open.value && !!cockpit" @close="tour.finish" />
</template>

<style scoped>
.page-title {
  margin: 0;
  font-size: 28px;
  line-height: 32px;
  font-weight: 500;
}

.page-sub {
  margin: 4px 0 0;
  font-size: 14px;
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
  overflow: hidden;
}

.picker-list li + li {
  border-top: 1px solid var(--hairline);
}

.picker-item {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 16px;
  min-height: 72px;
  padding: 12px 20px;
  color: var(--text);
  text-decoration: none;
  transition: background-color 160ms var(--ease);
}

.picker-item:hover {
  background: var(--bg);
}

.picker-name {
  display: block;
  font-size: 17px;
  font-weight: 500;
}

.level {
  font-size: 15px;
  color: var(--text-2);
}

/* Tableau de bord */
.cockpit {
  display: flex;
  flex-direction: column;
  gap: 24px;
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
  min-height: 44px;
  font-size: 14px;
  color: var(--text-2);
  white-space: nowrap;
  text-underline-offset: 3px;
}

/* Maintenant : l'état en grand, le SOS à portée de pouce */
.now {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 24px;
  align-items: stretch;
}

.headline {
  display: flex;
  flex-direction: column;
  justify-content: center;
  padding: 20px 24px;
  background: var(--surface);
  border: 1px solid var(--hairline);
  border-left: 6px solid var(--positive);
  border-radius: 16px;
}

.headline[data-level='attention'] {
  border-left-color: var(--accent);
  background: var(--accent-soft);
}

.headline[data-level='danger'] {
  border-left-color: var(--negative);
  background: var(--negative-soft);
}

.headline-level {
  font-size: 14px;
  font-weight: 500;
  color: var(--positive);
}

.headline[data-level='attention'] .headline-level {
  color: var(--accent);
}

.headline[data-level='danger'] .headline-level {
  color: var(--negative);
}

.headline-text {
  margin: 4px 0 0;
  font-size: 26px;
  line-height: 34px;
  color: var(--text);
  text-wrap: balance;
}

.urgent {
  display: flex;
  align-items: center;
  gap: 20px;
  padding: 16px 24px 16px 16px;
  background: var(--surface);
  border: 1px solid var(--hairline);
  border-radius: 16px;
  max-width: 440px;
}

.urgent-side {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
}

.sos-note {
  margin: 0;
  font-size: 14px;
  color: var(--text-2);
}

.sos-note.queued {
  color: var(--accent);
}

/* Grille : alertes et cadran en haut, mission et état en dessous */
.grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 24px;
  align-items: start;
}

.ro.big {
  font-size: 48px;
  line-height: 1;
  letter-spacing: -0.02em;
}

.ro.big .unit {
  margin-left: 6px;
  font-size: 16px;
  letter-spacing: 0;
}

.alerts .card-title {
  margin-bottom: 16px;
}

/* Cadran */
.camp-body {
  display: flex;
  align-items: center;
  gap: 32px;
}

.dial {
  width: 220px;
  height: 220px;
  flex: none;
}

.dial-ring {
  fill: var(--map-bg);
  stroke: var(--hairline-2);
}

.dial-ticks line {
  stroke: var(--muted);
  stroke-width: 1;
}

.dial-ticks line.major {
  stroke: var(--text);
  stroke-width: 1.5;
}

.dial-card {
  fill: var(--text);
  font-family: var(--mono);
  font-size: 16px;
  text-anchor: middle;
}

.needle {
  fill: var(--accent);
}

.hub {
  fill: var(--surface);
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

.camp-empty {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 12px;
}

.link-btn {
  appearance: none;
  align-self: flex-start;
  min-height: 44px;
  padding: 0;
  border: 0;
  background: none;
  color: var(--text-2);
  font: inherit;
  font-size: 14px;
  text-align: left;
  text-decoration: underline;
  text-underline-offset: 3px;
  cursor: pointer;
}

.pair {
  display: flex;
  flex-wrap: wrap;
  gap: 24px;
}

/* Listes */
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

.rows li:last-child {
  padding-bottom: 0;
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
  display: block;
  min-width: 0;
  font-weight: 500;
}

.sev {
  display: block;
  font-size: 13px;
  color: var(--muted);
}

.sev[data-severity='warning'],
.sev[data-level='attention'] {
  color: var(--accent);
}

.sev[data-severity='critical'],
.sev[data-level='danger'] {
  color: var(--negative);
  font-weight: 500;
}

.row-top .sev {
  flex: none;
}

.row-text {
  margin: 2px 0 0;
  font-size: 14px;
  line-height: 20px;
  color: var(--text-2);
}

.sub-title {
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  margin: 24px 0 12px;
  padding-top: 20px;
  border-top: 1px solid var(--hairline);
  font-size: 15px;
  font-weight: 500;
}

.sub-meta {
  margin-left: 8px;
  font-size: 13px;
  font-weight: 400;
  color: var(--muted);
}

/* État et météo */
.vitals {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(120px, 1fr));
  gap: 16px;
  margin: 0;
}

.vitals dd {
  margin: 2px 0 0;
}

.value-text {
  font-size: 16px;
}

.unknown {
  font-size: 14px;
  color: var(--muted);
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

/* Réglages du téléphone : une section calme, sans carte */
.settings {
  padding-top: 24px;
  border-top: 1px solid var(--hairline-2);
}

.settings-title {
  margin: 0 0 8px;
  font-size: 15px;
  font-weight: 500;
  color: var(--text-2);
}

.toggles {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0 32px;
  margin-bottom: 12px;
}

.toggle-row {
  appearance: none;
  width: 100%;
  min-height: 64px;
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
  font-weight: 500;
}

.switch {
  flex: none;
  position: relative;
  width: 44px;
  height: 26px;
  border-radius: 13px;
  border: 1px solid var(--hairline-2);
  background: var(--surface-2);
  transition: background-color 160ms var(--ease);
}

.knob {
  position: absolute;
  top: 3px;
  left: 3px;
  width: 18px;
  height: 18px;
  border-radius: 9px;
  background: var(--surface);
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.2);
  transition: transform 160ms var(--ease);
}

.switch[data-on='true'] {
  border-color: var(--text);
  background: var(--text);
}

.switch[data-on='true'] .knob {
  transform: translateX(18px);
}

/* Téléphone : une colonne, dans l'ordre de l'urgence */
@media (max-width: 900px) {
  .now {
    grid-template-columns: minmax(0, 1fr);
  }

  .urgent {
    max-width: none;
  }

  .grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .toggles {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 640px) {
  .cockpit {
    gap: 16px;
  }

  .page-title {
    font-size: 24px;
    line-height: 30px;
  }

  .headline {
    padding: 16px 20px;
  }

  .headline-text {
    font-size: 21px;
    line-height: 28px;
  }

  .urgent {
    padding: 12px 16px 12px 12px;
    gap: 16px;
  }

  .camp-body {
    flex-direction: column;
    align-items: stretch;
    gap: 20px;
  }

  .dial {
    width: min(260px, 100%);
    height: auto;
    aspect-ratio: 1;
    align-self: center;
  }

}
</style>
