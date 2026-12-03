<script setup lang="ts">
import { computed, defineAsyncComponent, onUnmounted, shallowRef, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { api, enc, errorMessage, isAbort } from '@/api/client'
import type { Alert, Hazard, Mission, Overview, PendingAction, StreamEvent, Telemetry } from '@/api/types'
import TacticalMap from '@/components/TacticalMap.vue'
import { useLiveData } from '@/composables/useLiveData'
import { useVisibilityAwareInterval } from '@/composables/useMemoryGuard'
import {
  LEVEL_LABEL,
  SEVERITY_LABEL,
  STATUS_LABEL,
  ago,
  clockTime,
  distance,
  duration,
  secondsLeft,
} from '@/utils/format'
import { RingBuffer } from '@/utils/memory'

// Le simulateur n'est téléchargé que si on l'ouvre.
const FieldSimulator = defineAsyncComponent(() => import('@/components/FieldSimulator.vue'))

// ---------------------------------------------------------------------------
// Confirmations demandées par une IA (code à lire à l'utilisateur)

const confirmations = shallowRef<PendingAction[]>([])
let confirmController: AbortController | null = null
let confirmDebounce: number | null = null

async function loadConfirmations(): Promise<void> {
  confirmController?.abort()
  const c = new AbortController()
  confirmController = c
  try {
    confirmations.value = await api.get<PendingAction[]>('/api/confirmations', c.signal)
  } catch {
    // Pas bloquant : la vue d'ensemble affiche déjà l'état de la liaison.
  }
}

function scheduleConfirmations(): void {
  if (confirmDebounce !== null) window.clearTimeout(confirmDebounce)
  confirmDebounce = window.setTimeout(() => {
    confirmDebounce = null
    void loadConfirmations()
  }, 400)
}

// ---------------------------------------------------------------------------
// Journal de bord et actions IA : bornés, ils ne grossissent jamais.

interface LogLine {
  at: string
  kind: string
  text: string
  tone?: 'warning' | 'critical' | 'ai'
}

const journalRing = new RingBuffer<LogLine>(40)
const journal = shallowRef<LogLine[]>([])
const aiRing = new RingBuffer<{ at: string; tool: string; summary: string }>(8)
const aiLog = shallowRef<{ at: string; tool: string; summary: string }[]>([])

const MISSION_VERB: Record<string, string> = {
  planifiee: 'planifiée',
  en_cours: 'démarrée',
  terminee: 'terminée, retour au camp',
  annulee: 'annulée',
}

function describe(e: StreamEvent): LogLine | null {
  const who = e.explorerId ? nameOf(e.explorerId) : ''
  switch (e.type) {
    case 'alert': {
      const a = e.data as Alert
      if (a.acknowledgedAt) {
        return { at: e.at, kind: 'Alerte', text: `Acquittée : ${a.title}${a.acknowledgedBy ? ` (${a.acknowledgedBy})` : ''}` }
      }
      return {
        at: e.at,
        kind: 'Alerte',
        text: `${a.title}${who ? ` · ${who}` : ''}`,
        tone: a.severity === 'critical' ? 'critical' : a.severity === 'warning' ? 'warning' : undefined,
      }
    }
    case 'mission': {
      const m = e.data as Mission
      return { at: e.at, kind: 'Mission', text: `${m.title} ${MISSION_VERB[m.status] ?? m.status}${m.createdBy === 'ia' ? ' (par IA)' : ''}` }
    }
    case 'hazard': {
      const h = e.data as Hazard
      const gone = new Date(h.expiresAt).getTime() <= Date.now()
      return { at: e.at, kind: 'Danger', text: `${gone ? 'Levé' : 'Signalé'} : ${h.type}${h.source === 'ia' ? ' (par IA)' : ''}`, tone: gone ? undefined : 'warning' }
    }
    case 'vigilance_request':
      return { at: e.at, kind: 'Vigilance', text: `Test demandé à ${who || 'un explorateur'}` }
    case 'confirmation_request':
      return { at: e.at, kind: 'IA', text: `Demande une confirmation : ${(e.data as PendingAction).summary}`, tone: 'ai' }
    case 'ai_action': {
      const d = e.data as { summary?: string }
      return { at: e.at, kind: 'IA', text: d.summary ?? 'Action', tone: 'ai' }
    }
    default:
      // Les événements « explorer » (chaque point de télémétrie) noieraient le journal.
      return null
  }
}

function onEvent(e: StreamEvent): boolean | void {
  const line = describe(e)
  if (line) {
    journalRing.push(line)
    journal.value = journalRing.toArray().reverse()
  }
  if (e.type === 'confirmation_request') {
    const p = e.data as PendingAction
    confirmations.value = [...confirmations.value.filter((c) => c.id !== p.id), p]
    return false
  }
  if (e.type === 'ai_action') {
    const d = e.data as { tool?: string; summary?: string }
    aiRing.push({ at: e.at, tool: d.tool ?? '', summary: d.summary ?? '' })
    aiLog.value = aiRing.toArray().reverse()
  }
  // Une action confirmée produit un événement mission ou alerte : on relit la liste.
  scheduleConfirmations()
}

const { data, error, connected } = useLiveData<Overview>(() => '/api/overview', {
  stream: () => '/api/events',
  onEvent,
})

// Horloge à la seconde pour les comptes à rebours ; rien ne tourne si l'onglet est caché.
const now = shallowRef(Date.now())
useVisibilityAwareInterval(
  () => {
    now.value = Date.now()
  },
  shallowRef(1000),
  false,
)
useVisibilityAwareInterval(loadConfirmations, shallowRef(30_000), true)

const liveConfirmations = computed(() =>
  confirmations.value
    .filter((c) => secondsLeft(c.expiresAt, now.value) > 0)
    .sort((a, b) => a.expiresAt.localeCompare(b.expiresAt)),
)

function countdown(iso: string): string {
  const s = secondsLeft(iso, now.value)
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
}

function clockSeconds(iso: string): string {
  return new Date(iso).toLocaleTimeString('fr-FR', { hour: '2-digit', minute: '2-digit', second: '2-digit' })
}

// ---------------------------------------------------------------------------
// Vue d'ensemble

const overview = computed(() => data.value)

const names = computed(() => {
  const m = new Map<string, string>()
  for (const e of overview.value?.explorers ?? []) m.set(e.id, e.name)
  return m
})

function nameOf(id: string | undefined): string {
  if (!id) return 'Tous'
  return names.value.get(id) ?? id
}

const levelRank = { danger: 0, attention: 1, ok: 2 } as const
const explorers = computed(() =>
  [...(overview.value?.explorers ?? [])].sort(
    (a, b) => levelRank[a.level] - levelRank[b.level] || a.name.localeCompare(b.name, 'fr'),
  ),
)

const counts = computed(() => overview.value?.counts ?? {})

// ---------------------------------------------------------------------------
// Carte : traces récentes des explorateurs dehors

const selectedId = shallowRef<string | null>(null)
const traces = shallowRef<ReadonlyMap<string, Telemetry[]>>(new Map())
const TRACE_POINTS = 80
const TRACE_MIN_INTERVAL_MS = 8000
let traceController: AbortController | null = null
let lastTraceAt = 0
let traceTimer: number | null = null

async function loadTraces(): Promise<void> {
  const list = (overview.value?.explorers ?? []).filter((e) => e.position && (e.status === 'en_sortie' || e.id === selectedId.value || e.online))
  traceController?.abort()
  const c = new AbortController()
  traceController = c
  lastTraceAt = Date.now()
  try {
    const entries = await Promise.all(
      list.map(async (e) => {
        const points = await api.get<Telemetry[]>(`/api/explorers/${enc(e.id)}/history?limit=${TRACE_POINTS}`, c.signal)
        return [e.id, points] as const
      }),
    )
    traces.value = new Map(entries)
  } catch (e) {
    if (!isAbort(e)) {
      // La carte garde les traces précédentes.
    }
  }
}

// Les traces suivent la vue d'ensemble, au plus une fois toutes les 8 s.
watch(overview, () => {
  if (traceTimer !== null) return
  const wait = Math.max(0, TRACE_MIN_INTERVAL_MS - (Date.now() - lastTraceAt))
  traceTimer = window.setTimeout(() => {
    traceTimer = null
    void loadTraces()
  }, wait)
})

// ---------------------------------------------------------------------------
// Acquittement

const acking = shallowRef<ReadonlySet<string>>(new Set())
const ackError = shallowRef<string | null>(null)

async function ack(alert: Alert): Promise<void> {
  if (acking.value.has(alert.id)) return
  acking.value = new Set([...acking.value, alert.id])
  try {
    await api.post<Alert>(`/api/alerts/${enc(alert.id)}/ack`, { by: 'QG' })
    const o = data.value
    if (o) data.value = { ...o, openAlerts: o.openAlerts.filter((a) => a.id !== alert.id) }
    ackError.value = null
  } catch (e) {
    ackError.value = `${alert.title} : ${errorMessage(e)}`
  } finally {
    const next = new Set(acking.value)
    next.delete(alert.id)
    acking.value = next
  }
}

// Simulateur : monté à la première ouverture puis seulement masqué, pour que
// les explorateurs simulés continuent de marcher quand on replie le panneau.
const simOpened = shallowRef(false)
const simVisible = shallowRef(false)
function toggleSim(): void {
  simOpened.value = true
  simVisible.value = !simVisible.value
}

onUnmounted(() => {
  confirmController?.abort()
  traceController?.abort()
  if (confirmDebounce !== null) window.clearTimeout(confirmDebounce)
  if (traceTimer !== null) window.clearTimeout(traceTimer)
  aiRing.clear()
  journalRing.clear()
})
</script>

<template>
  <div class="hq">
    <header class="hq-head">
      <div>
        <h1 class="page-title">QG Star Command</h1>
        <p class="page-sub">
          <span :class="{ stale: !connected }">{{ connected ? 'Flux temps réel actif' : 'Flux temps réel interrompu' }}</span>
          <template v-if="error"> · <span class="err-inline">dernière mise à jour en échec ({{ error }})</span></template>
        </p>
      </div>
      <dl v-if="overview" class="counts">
        <div>
          <dt class="label">Explorateurs</dt>
          <dd class="ro">{{ counts.explorers ?? 0 }}</dd>
        </div>
        <div>
          <dt class="label">En sortie</dt>
          <dd class="ro">{{ counts.en_sortie ?? 0 }}</dd>
        </div>
        <div>
          <dt class="label">Alertes ouvertes</dt>
          <dd class="ro">{{ counts.openAlerts ?? 0 }}</dd>
        </div>
        <div>
          <dt class="label">En danger</dt>
          <dd class="ro" :data-level="(counts.danger ?? 0) > 0 ? 'danger' : undefined">{{ counts.danger ?? 0 }}</dd>
        </div>
      </dl>
      <button type="button" class="btn sim-toggle" :aria-expanded="simVisible" @click="toggleSim">
        {{ simVisible ? 'Masquer le simulateur' : 'Simulateur de terrain' }}
      </button>
    </header>

    <!-- Confirmations : l'élément qui compte quand une IA attend un humain. -->
    <section v-if="liveConfirmations.length" class="card confirm" aria-labelledby="confirm-title" aria-live="polite">
      <div class="card-head">
        <h2 id="confirm-title" class="card-title">Une IA demande votre accord</h2>
        <span class="card-meta">Donnez ce code à la personne qui pilote l'IA, seulement si l'action est voulue.</span>
      </div>
      <ul class="confirm-list">
        <li v-for="c in liveConfirmations" :key="c.id">
          <span class="code" :aria-label="`Code ${c.code.split('').join(' ')}`">{{ c.code.slice(0, 3) }}&#8201;{{ c.code.slice(3) }}</span>
          <div class="confirm-text">
            <span>{{ c.summary }}</span>
            <span class="label">
              <template v-if="c.explorerId">{{ nameOf(c.explorerId) }} · </template>expire dans <span class="ro small">{{ countdown(c.expiresAt) }}</span> · 3 essais
            </span>
          </div>
        </li>
      </ul>
    </section>

    <FieldSimulator
      v-if="simOpened && overview"
      v-show="simVisible"
      :explorers="overview.explorers"
      :camp="overview.camp"
    />

    <p v-if="!overview && error" class="error-note">Vue d'ensemble indisponible : {{ error }}</p>
    <p v-else-if="!overview" class="empty-note">Chargement de la vue d'ensemble…</p>

    <div v-if="overview" class="top">
      <!-- Carte tactique -->
      <section class="card map-card" aria-labelledby="map-title">
        <div class="card-head">
          <h2 id="map-title" class="card-title">Carte tactique</h2>
          <span class="card-meta">{{ overview.camp.lat.toFixed(4) }}, {{ overview.camp.lon.toFixed(4) }} · relief stylisé</span>
        </div>
        <TacticalMap
          :camp="overview.camp"
          :explorers="overview.explorers"
          :hazards="overview.hazards"
          :traces="traces"
          :selected-id="selectedId"
          @select="selectedId = $event"
        />
      </section>

      <div class="side">
        <!-- Assistant IA (MCP) -->
        <section class="card ai" aria-labelledby="ai-title">
          <div class="card-head">
            <h2 id="ai-title" class="card-title">Assistant IA</h2>
            <span class="card-meta mono">MCP · /mcp</span>
          </div>
          <ul v-if="aiLog.length" class="rows">
            <li v-for="(l, i) in aiLog" :key="l.at + i">
              <div class="row-top">
                <span class="row-title">{{ l.summary }}</span>
                <span class="sev mono">{{ clockSeconds(l.at) }}</span>
              </div>
              <span class="label mono">{{ l.tool }}</span>
            </li>
          </ul>
          <p v-else class="empty-note">
            Aucune action d'IA depuis l'ouverture de cet écran. Les assistants branchés sur le serveur MCP
            apparaissent ici ; démarrer une mission ou acquitter une alerte leur demande un code affiché au QG.
          </p>
        </section>

        <!-- Journal de bord -->
        <section class="card journal" aria-labelledby="journal-title">
          <div class="card-head">
            <h2 id="journal-title" class="card-title">Journal de bord</h2>
            <span class="card-meta">{{ journal.length }} / 40</span>
          </div>
          <ol v-if="journal.length" class="log" aria-live="polite">
            <li v-for="(l, i) in journal" :key="l.at + i" :data-tone="l.tone">
              <time class="log-time" :datetime="l.at">{{ clockSeconds(l.at) }}</time>
              <span class="log-kind">{{ l.kind }}</span>
              <span class="log-text">{{ l.text }}</span>
            </li>
          </ol>
          <p v-else class="empty-note">En écoute. Chaque alerte, mission, danger ou action d'IA s'inscrit ici.</p>
        </section>
      </div>
    </div>

    <div v-if="overview" class="grid">
      <!-- Alertes -->
      <section class="card alerts" aria-labelledby="alerts-title">
        <div class="card-head">
          <h2 id="alerts-title" class="card-title">Alertes ouvertes</h2>
          <span class="card-meta">{{ overview.openAlerts.length }}</span>
        </div>
        <ul v-if="overview.openAlerts.length" class="rows">
          <li v-for="a in overview.openAlerts" :key="a.id" class="alert-row">
            <div class="alert-main">
              <div class="row-top">
                <span class="row-title">{{ a.title }}</span>
                <span class="sev" :data-severity="a.severity">{{ SEVERITY_LABEL[a.severity] }}</span>
              </div>
              <p class="row-text">{{ a.message }}</p>
              <span class="label">
                {{ nameOf(a.explorerId) }} · {{ clockTime(a.createdAt) }}, {{ ago(a.createdAt, now) }}<template v-if="a.source === 'ia'"> · via IA</template>
              </span>
            </div>
            <button type="button" class="btn ack" :disabled="acking.has(a.id)" @click="ack(a)">
              {{ acking.has(a.id) ? 'Envoi…' : 'Acquitter' }}
            </button>
          </li>
        </ul>
        <p v-else class="empty-note">Aucune alerte ouverte.</p>
        <p v-if="ackError" class="error-note ack-error">{{ ackError }}</p>
      </section>

      <!-- Explorateurs -->
      <section class="card explorers" aria-labelledby="explorers-title">
        <div class="card-head">
          <h2 id="explorers-title" class="card-title">Explorateurs</h2>
          <span class="card-meta">{{ explorers.length }}</span>
        </div>
        <div class="table-wrap">
          <table v-if="explorers.length" class="table">
            <thead>
              <tr>
                <th scope="col">Nom</th>
                <th scope="col">Niveau</th>
                <th scope="col">Où</th>
                <th scope="col" class="num">Batterie</th>
                <th scope="col" class="num">Vigilance</th>
                <th scope="col" class="num">Camp</th>
                <th scope="col" class="num">Vu</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="e in explorers" :key="e.id" :class="{ picked: e.id === selectedId }">
                <th scope="row">
                  <RouterLink :to="`/explorateur/${e.id}`" class="name-link">{{ e.name }}</RouterLink>
                  <span v-if="e.role" class="label">{{ e.role }}</span>
                </th>
                <td :data-level="e.level">
                  {{ LEVEL_LABEL[e.level] }}<span v-if="e.openAlerts" class="label">{{ e.openAlerts }} alerte{{ e.openAlerts > 1 ? 's' : '' }}</span>
                </td>
                <td>{{ STATUS_LABEL[e.status] }}<span v-if="!e.online" class="label">hors ligne</span></td>
                <td class="num">
                  <span v-if="e.battery !== undefined" class="ro">{{ e.battery }}<span class="unit">%</span></span>
                  <span v-else class="ro none">—</span>
                </td>
                <td class="num">
                  <span v-if="e.vigilance" class="ro">{{ e.vigilance.score }}<span class="unit">/ 100</span></span>
                  <span v-else class="ro none">—</span>
                </td>
                <td class="num">
                  <span v-if="e.distanceToCampM !== undefined" class="ro">{{ distance(e.distanceToCampM).value }}<span class="unit">{{ distance(e.distanceToCampM).unit }}</span></span>
                  <span v-else class="ro none">—</span>
                </td>
                <td class="num muted">{{ ago(e.lastSeenAt, now) }}</td>
              </tr>
            </tbody>
          </table>
          <p v-else class="empty-note">Aucun explorateur.</p>
        </div>
      </section>

      <!-- Missions -->
      <section class="card missions" aria-labelledby="missions-title">
        <div class="card-head">
          <h2 id="missions-title" class="card-title">Missions en cours</h2>
          <span class="card-meta">{{ overview.activeMissions.length }}</span>
        </div>
        <ul v-if="overview.activeMissions.length" class="rows">
          <li v-for="m in overview.activeMissions" :key="m.id">
            <div class="row-top">
              <span class="row-title">{{ m.title }}</span>
              <span class="ro" :data-level="m.remainingMin < 0 ? 'attention' : undefined">
                <template v-if="m.remainingMin < 0">retard </template>{{ duration(m.remainingMin).value }}<span v-if="duration(m.remainingMin).unit" class="unit">{{ duration(m.remainingMin).unit }}</span>
              </span>
            </div>
            <span class="label mission-meta">
              {{ nameOf(m.explorerId) }} · {{ m.checklist.filter((i) => i.done).length }} / {{ m.checklist.length }} vérifiés<template v-if="m.expectedReturn"> · retour {{ clockTime(m.expectedReturn) }}</template><template v-if="m.forcedStart"> · départ forcé</template><template v-if="m.createdBy === 'ia'"> · planifiée par IA</template>
            </span>
            <div class="bar" role="progressbar" :aria-valuenow="m.progress" aria-valuemin="0" aria-valuemax="100" :aria-label="`Avancement de ${m.title}`">
              <div class="bar-fill" :data-late="m.remainingMin < 0" :style="{ transform: `scaleX(${m.progress / 100})` }" />
            </div>
          </li>
        </ul>
        <p v-else class="empty-note">Aucune mission en cours.</p>
      </section>

      <!-- Dangers -->
      <section class="card hazards" aria-labelledby="hazards-title">
        <div class="card-head">
          <h2 id="hazards-title" class="card-title">Dangers signalés</h2>
          <span class="card-meta">{{ overview.hazards.length }}</span>
        </div>
        <ul v-if="overview.hazards.length" class="rows">
          <li v-for="h in overview.hazards" :key="h.id">
            <div class="row-top">
              <span class="row-title">{{ h.type }}</span>
              <span class="ro">{{ distance(h.radiusM).value }}<span class="unit">{{ distance(h.radiusM).unit }} de rayon</span></span>
            </div>
            <p v-if="h.note" class="row-text">{{ h.note }}</p>
            <span class="label">
              {{ h.lat.toFixed(4) }}, {{ h.lon.toFixed(4) }} · jusqu'à {{ clockTime(h.expiresAt) }}<template v-if="h.reportedBy"> · {{ nameOf(h.reportedBy) }}</template><template v-if="h.source === 'ia'"> · via IA</template>
            </span>
          </li>
        </ul>
        <p v-else class="empty-note">Aucun danger actif.</p>
      </section>
    </div>
  </div>
</template>

<style scoped>
.hq {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.hq-head {
  display: flex;
  justify-content: space-between;
  align-items: flex-end;
  flex-wrap: wrap;
  gap: 20px;
}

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

.err-inline {
  color: var(--negative);
}

.counts {
  display: flex;
  gap: 32px;
  margin: 0 0 0 auto;
}

.counts dd {
  display: block;
  margin: 2px 0 0;
  font-size: 24px;
  line-height: 28px;
}

.mono {
  font-family: var(--mono);
}

/* Confirmation IA */
.confirm {
  border-color: var(--accent);
}

.confirm .card-head {
  flex-wrap: wrap;
}

.confirm-list {
  list-style: none;
  margin: 0;
  padding: 0;
}

.confirm-list li {
  display: flex;
  align-items: center;
  gap: 24px;
  padding: 12px 0;
}

.confirm-list li + li {
  border-top: 1px solid var(--hairline);
}

.code {
  flex: none;
  font-family: var(--mono);
  font-variant-numeric: tabular-nums;
  font-size: 44px;
  line-height: 1;
  letter-spacing: 0.04em;
  color: var(--accent);
}

.confirm-text {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.ro.small {
  font-size: 12px;
  color: var(--text-2);
}

/* Carte et colonne latérale */
.top {
  display: grid;
  grid-template-columns: minmax(0, 2.2fr) minmax(300px, 1fr);
  gap: 20px;
  align-items: start;
}

.side {
  display: flex;
  flex-direction: column;
  gap: 20px;
  min-width: 0;
}

.log {
  list-style: none;
  margin: 0;
  padding: 0;
  max-height: 360px;
  overflow-y: auto;
}

.log li {
  display: grid;
  grid-template-columns: auto auto 1fr;
  gap: 10px;
  padding: 6px 0;
  font-size: 13px;
  line-height: 18px;
  border-top: 1px solid var(--hairline);
}

.log li:first-child {
  border-top: 0;
}

.log-time {
  font-family: var(--mono);
  font-variant-numeric: tabular-nums;
  color: var(--muted);
}

.log-kind {
  min-width: 64px;
  color: var(--text-2);
}

.log-text {
  min-width: 0;
  overflow-wrap: anywhere;
}

.log li[data-tone='warning'] .log-text {
  color: var(--accent);
}

.log li[data-tone='critical'] .log-text {
  color: var(--negative);
}

.log li[data-tone='ai'] .log-kind {
  color: var(--text);
}

/* Grille du bas */
.grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 20px;
  align-items: start;
}

.alerts,
.explorers {
  grid-column: 1 / -1;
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
  overflow-wrap: anywhere;
}

.alert-row {
  display: flex;
  align-items: flex-start;
  gap: 16px;
}

.alert-main {
  flex: 1;
  min-width: 0;
}

.ack {
  flex: none;
  min-height: 36px;
}

.ack-error {
  margin-top: 12px;
}

.mission-meta {
  margin: 4px 0 10px;
}

/* Tableau des explorateurs */
.table-wrap {
  overflow-x: auto;
  margin: 0 -20px;
  padding: 0 20px;
}

.table {
  width: 100%;
  border-collapse: collapse;
  font-size: 14px;
}

.table th,
.table td {
  padding: 10px 16px 10px 0;
  text-align: left;
  vertical-align: top;
  font-weight: 400;
  white-space: nowrap;
}

.table thead th {
  padding-top: 0;
  font-size: 12px;
  color: var(--muted);
  border-bottom: 1px solid var(--hairline);
}

.table tbody tr + tr th,
.table tbody tr + tr td {
  border-top: 1px solid var(--hairline);
}

.table tr.picked th:first-child {
  box-shadow: inset 2px 0 0 var(--accent);
  padding-left: 10px;
}

.table .num {
  text-align: right;
}

.table th:last-child,
.table td:last-child {
  padding-right: 0;
}

.table .label {
  margin-top: 2px;
}

.name-link {
  color: var(--text);
  text-decoration: none;
}

.name-link:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.muted {
  color: var(--muted);
  font-size: 13px;
}

@media (max-width: 1100px) {
  .top {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 900px) {
  .grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 640px) {
  .counts {
    width: 100%;
    justify-content: space-between;
    gap: 12px;
    margin: 0;
  }

  .counts dd {
    font-size: 20px;
  }

  .sim-toggle {
    width: 100%;
  }

  .code {
    font-size: 34px;
  }

  .confirm-list li {
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
  }

  .alert-row {
    flex-direction: column;
    gap: 10px;
  }

  .card {
    padding: 16px;
  }

  .table-wrap {
    margin: 0 -16px;
    padding: 0 16px;
  }
}
</style>
