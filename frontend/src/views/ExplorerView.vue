<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, onUnmounted, shallowRef, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { api, enc, errorMessage, isAbort } from '@/api/client'
import type { Alert, Cockpit, ExplorerView, Mission } from '@/api/types'
import { useLiveData } from '@/composables/useLiveData'
import {
  ACTIVITY_LABEL,
  LEVEL_LABEL,
  SEVERITY_LABEL,
  STATUS_LABEL,
  ago,
  clockTime,
  distance,
  duration,
} from '@/utils/format'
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

const { data, error, connected, refresh } = useLiveData<Cockpit>(
  () => (explorerId.value ? `/api/explorers/${enc(explorerId.value)}/cockpit` : null),
  {
    stream: () => (explorerId.value ? `/api/events?explorerId=${enc(explorerId.value)}` : null),
    onEvent: (e) => {
      if (e.type === 'vigilance_request') {
        const msg = (e.data as { message?: string } | null)?.message
        vigilancePrompt.value = msg ?? null
        showVigilance.value = true
        return false
      }
      // Les confirmations et actions IA concernent l'écran du QG.
      if (e.type === 'confirmation_request' || e.type === 'ai_action') return false
    },
  },
)

const cockpit = computed(() => data.value)
const mission = computed(() => cockpit.value?.mission ?? null)

const checklistDone = computed(() => mission.value?.checklist.filter((i) => i.done).length ?? 0)
const criticalLeft = computed(
  () => mission.value?.checklist.filter((i) => i.critical && !i.done).length ?? 0,
)

const nextHours = computed(() => cockpit.value?.weather.hourly.slice(1, 7) ?? [])

function severityOrder(a: Alert): number {
  return a.severity === 'critical' ? 0 : a.severity === 'warning' ? 1 : 2
}
const alerts = computed(() =>
  [...(cockpit.value?.alerts ?? [])].sort((a, b) => severityOrder(a) - severityOrder(b)),
)

// Check-list : on applique la réponse tout de suite, le flux confirmera.
const pendingItems = shallowRef<ReadonlySet<string>>(new Set())
const checklistError = shallowRef<string | null>(null)

async function toggleItem(itemId: string, done: boolean): Promise<void> {
  const m = mission.value
  if (!m || pendingItems.value.has(itemId)) return
  pendingItems.value = new Set([...pendingItems.value, itemId])
  try {
    const updated = await api.patch<Mission>(
      `/api/missions/${enc(m.id)}/checklist/${enc(itemId)}`,
      { done },
    )
    const current = data.value
    if (current?.mission?.id === updated.id) {
      data.value = { ...current, mission: { ...current.mission, checklist: updated.checklist } }
    }
    checklistError.value = null
  } catch (e) {
    checklistError.value = errorMessage(e)
  } finally {
    const next = new Set(pendingItems.value)
    next.delete(itemId)
    pendingItems.value = next
  }
}

// SOS en deux gestes : on ne déclenche pas une alerte critique par mégarde.
// Sans geste pendant 8 s, la demande retombe (la saisie du message relance le délai).
const SOS_CONFIRM_MS = 8000
const sosArmed = shallowRef(false)
const sosMessage = shallowRef('')
const sosSending = shallowRef(false)
const sosSentAt = shallowRef<string | null>(null)
const sosError = shallowRef<string | null>(null)
let sosTimer: number | null = null

function clearSosTimer(): void {
  if (sosTimer !== null) {
    window.clearTimeout(sosTimer)
    sosTimer = null
  }
}

function armSos(): void {
  sosArmed.value = true
  sosError.value = null
  clearSosTimer()
  sosTimer = window.setTimeout(() => {
    if (!sosSending.value) sosArmed.value = false
  }, SOS_CONFIRM_MS)
}

function cancelSos(): void {
  clearSosTimer()
  sosArmed.value = false
  sosMessage.value = ''
}

async function sendSos(): Promise<void> {
  if (!explorerId.value || sosSending.value) return
  clearSosTimer()
  sosSending.value = true
  try {
    const a = await api.post<Alert>(`/api/explorers/${enc(explorerId.value)}/sos`, {
      message: sosMessage.value.trim().slice(0, 280),
    })
    sosSentAt.value = a.createdAt
    sosArmed.value = false
    sosMessage.value = ''
    sosError.value = null
    void refresh()
  } catch (e) {
    sosError.value = errorMessage(e)
  } finally {
    sosSending.value = false
  }
}

function openVigilance(): void {
  vigilancePrompt.value = null
  showVigilance.value = true
}

watch(explorerId, (id) => {
  showVigilance.value = false
  sosSentAt.value = null
  cancelSos()
  if (id) {
    try {
      localStorage.setItem(LAST_KEY, id)
    } catch {
      // Stockage indisponible : rien de grave.
    }
  } else {
    void loadExplorers()
  }
}, { immediate: true })

onMounted(() => {
  try {
    lastId.value = localStorage.getItem(LAST_KEY)
  } catch {
    lastId.value = null
  }
})

onUnmounted(() => {
  clearSosTimer()
  pickerController?.abort()
})

function needleTransform(deg: number | undefined): string {
  return `rotate(${deg ?? 0} 60 60)`
}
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
            · <span :class="{ stale: !connected }">{{ connected ? 'liaison temps réel' : 'liaison interrompue' }}</span>
          </p>
        </div>
        <RouterLink to="/explorateur" class="switch-link">Changer</RouterLink>
      </header>

      <section class="headline" :data-level="cockpit.level" aria-live="polite">
        <span class="label">{{ LEVEL_LABEL[cockpit.level] }}</span>
        <p class="headline-text">{{ cockpit.headline }}</p>
        <p v-if="error" class="error-note">Dernière mise à jour en échec : {{ error }}</p>
      </section>

      <div class="grid">
        <div class="col col-main">
          <!-- Retour au camp -->
          <section class="card camp" aria-labelledby="camp-title">
            <div class="card-head">
              <h2 id="camp-title" class="card-title">Retour au camp</h2>
              <span v-if="cockpit.camp.direction" class="card-meta">{{ cockpit.camp.direction }}</span>
            </div>
            <div v-if="cockpit.camp.distanceM !== undefined" class="camp-body">
              <svg class="rose" viewBox="0 0 120 120" role="img" :aria-label="`Cap ${cockpit.camp.bearingDeg} degrés`">
                <circle cx="60" cy="60" r="54" class="rose-ring" />
                <g class="rose-ticks">
                  <line v-for="t in 12" :key="t" x1="60" y1="8" x2="60" :y2="t % 3 === 1 ? 16 : 12" :transform="`rotate(${(t - 1) * 30} 60 60)`" />
                </g>
                <text x="60" y="28" class="rose-n">N</text>
                <g :transform="needleTransform(cockpit.camp.bearingDeg)">
                  <path d="M60 22 L66 62 L60 58 L54 62 Z" class="needle" />
                </g>
                <circle cx="60" cy="60" r="3" class="hub" />
              </svg>
              <div class="camp-readouts">
                <div>
                  <span class="label">Distance</span>
                  <span class="ro big">{{ distance(cockpit.camp.distanceM).value }}<span class="unit">{{ distance(cockpit.camp.distanceM).unit }}</span></span>
                </div>
                <div>
                  <span class="label">Cap</span>
                  <span class="ro">{{ cockpit.camp.bearingDeg }}<span class="unit">°</span></span>
                </div>
              </div>
            </div>
            <p v-else class="empty-note">Position inconnue : le téléphone n'a pas encore envoyé de GPS.</p>
          </section>

          <!-- Mission -->
          <section class="card mission" aria-labelledby="mission-title">
            <div class="card-head">
              <h2 id="mission-title" class="card-title">{{ mission ? mission.title : 'Mission' }}</h2>
              <span v-if="mission" class="card-meta">{{ checklistDone }} / {{ mission.checklist.length }}</span>
            </div>
            <template v-if="mission">
              <div class="mission-times">
                <div>
                  <span class="label">Écoulé</span>
                  <span class="ro">{{ duration(mission.elapsedMin).value }}<span v-if="duration(mission.elapsedMin).unit" class="unit">{{ duration(mission.elapsedMin).unit }}</span></span>
                </div>
                <div>
                  <span class="label">{{ mission.remainingMin < 0 ? 'Retard' : 'Restant' }}</span>
                  <span class="ro" :data-level="mission.remainingMin < 0 ? 'attention' : undefined">{{ duration(mission.remainingMin).value }}<span v-if="duration(mission.remainingMin).unit" class="unit">{{ duration(mission.remainingMin).unit }}</span></span>
                </div>
                <div v-if="mission.expectedReturn">
                  <span class="label">Retour prévu</span>
                  <span class="ro">{{ clockTime(mission.expectedReturn) }}</span>
                </div>
              </div>
              <div class="bar" role="progressbar" :aria-valuenow="mission.progress" aria-valuemin="0" aria-valuemax="100" aria-label="Avancement de la mission">
                <div class="bar-fill" :data-late="mission.remainingMin < 0" :style="{ transform: `scaleX(${mission.progress / 100})` }" />
              </div>
              <p v-if="criticalLeft > 0" class="critical-left" data-level="attention">
                {{ criticalLeft }} élément{{ criticalLeft > 1 ? 's' : '' }} critique{{ criticalLeft > 1 ? 's' : '' }} à vérifier
              </p>
              <ul class="checklist">
                <li v-for="item in mission.checklist" :key="item.id">
                  <button
                    type="button"
                    class="check"
                    role="checkbox"
                    :aria-checked="item.done"
                    :disabled="pendingItems.has(item.id)"
                    @click="toggleItem(item.id, !item.done)"
                  >
                    <span class="box" :data-done="item.done" aria-hidden="true">
                      <svg v-if="item.done" viewBox="0 0 16 16"><path d="M3.5 8.5 L6.5 11.5 L12.5 4.5" /></svg>
                    </span>
                    <span class="check-text">
                      <span class="check-label" :data-done="item.done">{{ item.label }}</span>
                      <span class="label">
                        {{ item.category }}<template v-if="item.quantity"> · {{ item.quantity }}</template><template v-if="item.critical"> · critique</template><template v-if="item.auto"> · vérifié automatiquement</template>
                      </span>
                    </span>
                  </button>
                </li>
              </ul>
              <p v-if="checklistError" class="error-note">{{ checklistError }}</p>
            </template>
            <p v-else class="empty-note">Aucune mission en cours.</p>
          </section>
        </div>

        <div class="col col-side">
          <!-- Gestes d'urgence -->
          <section class="card actions" aria-label="Urgence et vigilance">
            <div v-if="!sosArmed" class="action-row">
              <button type="button" class="btn sos" @click="armSos">SOS</button>
              <button type="button" class="btn" @click="openVigilance">Test de vigilance</button>
            </div>
            <div v-else class="sos-confirm">
              <label class="label" for="sos-msg">Message pour le QG (facultatif)</label>
              <input id="sos-msg" v-model="sosMessage" class="input" @input="armSos" maxlength="280" placeholder="Ex. cheville tordue, je ne peux plus marcher" />
              <div class="action-row">
                <button type="button" class="btn sos" :disabled="sosSending" @click="sendSos">
                  {{ sosSending ? 'Envoi…' : 'Envoyer le SOS' }}
                </button>
                <button type="button" class="btn" :disabled="sosSending" @click="cancelSos">Annuler</button>
              </div>
            </div>
            <p v-if="sosSentAt" class="sos-sent">SOS reçu par le QG à {{ clockTime(sosSentAt) }}.</p>
            <p v-if="sosError" class="error-note">SOS non envoyé : {{ sosError }}</p>
          </section>

          <VigilanceTest
            v-if="showVigilance"
            class="vig"
            :explorer-id="cockpit.explorer.id"
            :prompt="vigilancePrompt ?? undefined"
            @close="showVigilance = false"
            @done="refresh"
          />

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

          <!-- Alertes et dangers -->
          <section class="card" aria-labelledby="alerts-title">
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
  padding: 14px 20px;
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
  font-size: 40px;
  line-height: 1;
  letter-spacing: -0.02em;
}

.ro.big .unit {
  margin-left: 6px;
  font-size: 15px;
  letter-spacing: 0;
}

/* Camp */
.camp-body {
  display: flex;
  align-items: center;
  gap: 28px;
}

.rose {
  width: 120px;
  height: 120px;
  flex: none;
}

.rose-ring {
  fill: none;
  stroke: var(--hairline-2);
}

.rose-ticks line {
  stroke: var(--muted);
  stroke-width: 1;
}

.rose-n {
  fill: var(--text-2);
  font-family: var(--mono);
  font-size: 11px;
  text-anchor: middle;
}

.needle {
  fill: var(--accent);
}

.hub {
  fill: var(--bg);
  stroke: var(--accent);
}

.camp-readouts {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

/* Mission */
.mission-times {
  display: flex;
  flex-wrap: wrap;
  gap: 24px;
  margin-bottom: 12px;
}

.critical-left {
  margin: 12px 0 0;
  font-size: 13px;
}

.checklist {
  list-style: none;
  margin: 16px 0 0;
  padding: 0;
}

.checklist li + li {
  border-top: 1px solid var(--hairline);
}

.check {
  appearance: none;
  width: 100%;
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 12px 0;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}

.check:disabled {
  cursor: progress;
  opacity: 0.6;
}

.box {
  flex: none;
  width: 20px;
  height: 20px;
  margin-top: 1px;
  border: 1px solid var(--hairline-2);
  border-radius: 5px;
  display: grid;
  place-items: center;
}

.box[data-done='true'] {
  border-color: var(--text-2);
  background: var(--surface-2);
}

.box svg {
  width: 14px;
  height: 14px;
  fill: none;
  stroke: var(--text);
  stroke-width: 1.8;
}

.check-text {
  min-width: 0;
}

.check-label {
  display: block;
}

.check-label[data-done='true'] {
  color: var(--muted);
}

/* Actions */
.action-row {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
}

.action-row .btn {
  flex: 1 1 140px;
  min-height: 48px;
}

.btn.sos {
  border-color: rgba(229, 72, 77, 0.6);
  color: var(--negative);
  font-weight: 600;
  letter-spacing: 0.02em;
}

.btn.sos:hover:not(:disabled) {
  border-color: var(--negative);
}

.sos-confirm {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.input {
  min-height: 40px;
  margin-bottom: 4px;
  padding: 0 12px;
  border: 1px solid var(--hairline-2);
  border-radius: 10px;
  background: var(--bg);
  color: var(--text);
  font: inherit;
}

.input:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 1px;
}

.sos-sent {
  margin: 12px 0 0;
  font-size: 13px;
  color: var(--text-2);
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

/* Téléphone : une colonne, l'urgence juste sous le message principal. */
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
    order: -2;
  }

  .camp {
    order: -1;
  }

  .headline-text {
    font-size: 19px;
    line-height: 26px;
  }
}

@media (max-width: 400px) {
  .camp-body {
    gap: 20px;
  }

  .rose {
    width: 96px;
    height: 96px;
  }
}
</style>
