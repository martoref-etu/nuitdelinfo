<script setup lang="ts">
import { computed, defineAsyncComponent, onUnmounted, shallowRef, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { api, enc, errorMessage, isAbort } from '@/api/client'
import type { Alert, Hazard, Mission, Overview, PendingAction, StreamEvent, Telemetry } from '@/api/types'
import GuidedTour from '@/components/GuidedTour.vue'
import TacticalMap from '@/components/TacticalMap.vue'
import { useLiveData } from '@/composables/useLiveData'
import { useVisibilityAwareInterval } from '@/composables/useMemoryGuard'
import { useTour, type TourStep } from '@/composables/useTour'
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

// Visite guidée : à la première ouverture du QG.
const tour = useTour('qg', computed(() => overview.value !== null))
const tourSteps: TourStep[] = [
  {
    title: 'Bienvenue au QG Star Command',
    text: "D'ici, vous veillez sur les explorateurs partis dans le désert : où ils sont, comment ils vont, ce qui les attend. Petit tour en six étapes.",
  },
  {
    target: 'counts',
    title: "L'essentiel d'un coup d'œil",
    text: 'Quatre chiffres. Les alertes passent en ambre, les personnes en danger en rouge. Tant que tout reste noir, tout va bien.',
  },
  {
    target: 'map',
    title: 'La carte',
    text: "Le camp au centre, chaque explorateur à sa position, les dangers signalés autour. Touchez une ligne du tableau pour retrouver quelqu'un.",
  },
  {
    target: 'alerts',
    title: 'Les alertes',
    text: "Les plus graves en premier. Acquittez une alerte quand quelqu'un s'en occupe, pour que les autres le sachent.",
  },
  {
    target: 'ai',
    title: "L'assistant IA",
    text: "Une IA peut lire la situation et agir via MCP. Pour toute action sensible, elle doit vous demander un code qui s'affiche en haut de cet écran. L'onglet Assistant IA explique comment la brancher.",
  },
  {
    target: 'sim',
    title: 'Pas de terrain sous la main ?',
    text: 'Le simulateur fait marcher un explorateur, simule une chute ou une batterie faible. Idéal pour une démonstration.',
  },
]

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

const severityRank = { critical: 0, warning: 1, info: 2 } as Record<string, number>
const sortedAlerts = computed(() =>
  [...(overview.value?.openAlerts ?? [])].sort(
    (a, b) => (severityRank[a.severity] ?? 3) - (severityRank[b.severity] ?? 3) || b.createdAt.localeCompare(a.createdAt),
  ),
)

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
      <div class="title-block">
        <h1 class="page-title">QG Star Command</h1>
        <p class="page-sub">
          <span class="live" :data-on="connected" aria-hidden="true" />
          {{ connected ? 'En direct' : 'Flux interrompu, nouvelle tentative…' }}
          <template v-if="error"> · <span class="err-inline">mise à jour en échec</span></template>
        </p>
      </div>
      <dl v-if="overview" class="counts" data-tour="counts">
        <div>
          <dt>Explorateurs</dt>
          <dd class="ro">{{ counts.explorers ?? 0 }}</dd>
        </div>
        <div>
          <dt>En sortie</dt>
          <dd class="ro">{{ counts.en_sortie ?? 0 }}</dd>
        </div>
        <div>
          <dt>Alertes</dt>
          <dd class="ro" :data-level="(counts.openAlerts ?? 0) > 0 ? 'attention' : undefined">{{ counts.openAlerts ?? 0 }}</dd>
        </div>
        <div>
          <dt>En danger</dt>
          <dd class="ro" :data-level="(counts.danger ?? 0) > 0 ? 'danger' : undefined">{{ counts.danger ?? 0 }}</dd>
        </div>
      </dl>
      <button type="button" class="btn" data-tour="sim" :aria-expanded="simVisible" @click="toggleSim">
        {{ simVisible ? 'Fermer le simulateur' : 'Simulateur de terrain' }}
      </button>
    </header>

    <!-- Une IA attend un humain : c'est la seule chose qui passe devant tout. -->
    <section v-if="liveConfirmations.length" class="confirm" aria-labelledby="confirm-title" aria-live="polite">
      <h2 id="confirm-title" class="confirm-title">Une IA demande votre accord</h2>
      <ul class="confirm-list">
        <li v-for="c in liveConfirmations" :key="c.id">
          <span class="code" :aria-label="`Code ${c.code.split('').join(' ')}`">{{ c.code.slice(0, 3) }}&#8201;{{ c.code.slice(3) }}</span>
          <div class="confirm-text">
            <span class="confirm-action">{{ c.summary }}</span>
            <span class="label">
              Donnez ce code à la personne qui pilote l'IA si l'action est voulue
              · expire dans <span class="ro small">{{ countdown(c.expiresAt) }}</span>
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
    <p v-else-if="!overview" class="empty-note">Chargement…</p>

    <div v-if="overview" class="layout">
      <div class="main">
        <!-- La carte : l'élément fort de l'écran -->
        <section class="map-panel" data-tour="map" aria-labelledby="map-title">
          <div class="card-head">
            <h2 id="map-title" class="card-title">Carte tactique</h2>
            <span class="card-meta mono">{{ overview.camp.lat.toFixed(4) }} N · {{ overview.camp.lon.toFixed(4) }} E</span>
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

        <!-- Explorateurs -->
        <section class="section" aria-labelledby="explorers-title">
          <div class="card-head">
            <h2 id="explorers-title" class="card-title">Explorateurs<span class="count">{{ explorers.length }}</span></h2>
            <span class="card-meta">Cliquez une ligne pour la voir sur la carte</span>
          </div>
          <div class="table-wrap">
            <table v-if="explorers.length" class="table">
              <thead>
                <tr>
                  <th scope="col">Nom</th>
                  <th scope="col">État</th>
                  <th scope="col">Où</th>
                  <th scope="col" class="num">Batterie</th>
                  <th scope="col" class="num">Vigilance</th>
                  <th scope="col" class="num">Du camp</th>
                  <th scope="col" class="num">Dernier signal</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="e in explorers"
                  :key="e.id"
                  :class="{ picked: e.id === selectedId }"
                  @click="selectedId = selectedId === e.id ? null : e.id"
                >
                  <th scope="row">
                    <RouterLink :to="`/explorateur/${e.id}`" class="name-link" @click.stop>{{ e.name }}</RouterLink>
                    <span v-if="e.role" class="label">{{ e.role }}</span>
                  </th>
                  <td :data-level="e.level">
                    {{ LEVEL_LABEL[e.level] }}<span v-if="e.openAlerts" class="label">{{ e.openAlerts }} alerte{{ e.openAlerts > 1 ? 's' : '' }}</span>
                  </td>
                  <td>{{ STATUS_LABEL[e.status] }}<span v-if="!e.online" class="label">hors ligne</span></td>
                  <td class="num">
                    <span v-if="e.battery !== undefined" class="ro" :data-level="e.battery < 20 ? 'attention' : undefined">{{ e.battery }}<span class="unit">%</span></span>
                    <span v-else class="unknown">inconnue</span>
                  </td>
                  <td class="num">
                    <span v-if="e.vigilance" class="ro">{{ e.vigilance.score }}<span class="unit">/ 100</span></span>
                    <span v-else class="unknown">pas de test</span>
                  </td>
                  <td class="num">
                    <span v-if="e.distanceToCampM !== undefined" class="ro">{{ distance(e.distanceToCampM).value }}<span class="unit">{{ distance(e.distanceToCampM).unit }}</span></span>
                    <span v-else class="unknown">inconnue</span>
                  </td>
                  <td class="num">
                    <span v-if="e.lastSeenAt" class="seen">{{ ago(e.lastSeenAt, now) }}</span>
                    <span v-else class="unknown">aucun</span>
                  </td>
                </tr>
              </tbody>
            </table>
            <p v-else class="empty-note">Aucun explorateur enregistré.</p>
          </div>
        </section>
      </div>

      <!-- À traiter : ce qui demande une décision, du plus urgent au moins urgent -->
      <aside class="rail" aria-label="À traiter">
        <section class="rail-section" data-tour="alerts" aria-labelledby="alerts-title">
          <h2 id="alerts-title" class="card-title">Alertes<span class="count">{{ overview.openAlerts.length }}</span></h2>
          <ul v-if="overview.openAlerts.length" class="rows">
            <li v-for="a in sortedAlerts" :key="a.id" class="alert-row" :data-severity-row="a.severity">
              <div class="alert-main">
                <span class="sev" :data-severity="a.severity">{{ SEVERITY_LABEL[a.severity] }} · {{ nameOf(a.explorerId) }}</span>
                <span class="row-title">{{ a.title }}</span>
                <p class="row-text">{{ a.message }}</p>
                <span class="label">{{ clockTime(a.createdAt) }}, {{ ago(a.createdAt, now) }}<template v-if="a.source === 'ia'"> · envoyée par une IA</template></span>
              </div>
              <button type="button" class="btn ack" :disabled="acking.has(a.id)" @click="ack(a)">
                {{ acking.has(a.id) ? 'Envoi…' : 'Acquitter' }}
              </button>
            </li>
          </ul>
          <p v-else class="empty-note">Rien à signaler</p>
          <p v-if="ackError" class="error-note">{{ ackError }}</p>
        </section>

        <section class="rail-section" aria-labelledby="missions-title">
          <h2 id="missions-title" class="card-title">Sorties en cours<span class="count">{{ overview.activeMissions.length }}</span></h2>
          <ul v-if="overview.activeMissions.length" class="rows">
            <li v-for="m in overview.activeMissions" :key="m.id">
              <div class="row-top">
                <span class="row-title">{{ nameOf(m.explorerId) }} · {{ m.title }}</span>
                <span class="ro" :data-level="m.remainingMin < 0 ? 'attention' : undefined">
                  <template v-if="m.remainingMin < 0">retard </template>{{ duration(m.remainingMin).value }}<span v-if="duration(m.remainingMin).unit" class="unit">{{ duration(m.remainingMin).unit }}</span>
                </span>
              </div>
              <div class="bar" role="progressbar" :aria-valuenow="m.progress" aria-valuemin="0" aria-valuemax="100" :aria-label="`Avancement de ${m.title}`">
                <div class="bar-fill" :data-late="m.remainingMin < 0" :style="{ transform: `scaleX(${m.progress / 100})` }" />
              </div>
              <span class="label">
                <template v-if="m.expectedReturn">Retour prévu {{ clockTime(m.expectedReturn) }}</template><template v-if="m.forcedStart"> · départ forcé</template><template v-if="m.createdBy === 'ia'"> · planifiée par une IA</template>
              </span>
            </li>
          </ul>
          <p v-else class="empty-note">Tout le monde est au camp</p>
        </section>

        <section class="rail-section" aria-labelledby="hazards-title">
          <h2 id="hazards-title" class="card-title">Dangers<span class="count">{{ overview.hazards.length }}</span></h2>
          <ul v-if="overview.hazards.length" class="rows">
            <li v-for="h in overview.hazards" :key="h.id">
              <div class="row-top">
                <span class="row-title">{{ h.type }}</span>
                <span class="ro">{{ distance(h.radiusM).value }}<span class="unit">{{ distance(h.radiusM).unit }} de rayon</span></span>
              </div>
              <p v-if="h.note" class="row-text">{{ h.note }}</p>
              <span class="label">Jusqu'à {{ clockTime(h.expiresAt) }}<template v-if="h.reportedBy"> · signalé par {{ nameOf(h.reportedBy) }}</template><template v-if="h.source === 'ia'"> · par une IA</template></span>
            </li>
          </ul>
          <p v-else class="empty-note">Aucun danger signalé</p>
        </section>

        <section class="rail-section" data-tour="ai" aria-labelledby="ai-title">
          <h2 id="ai-title" class="card-title">Assistant IA<span class="count">MCP</span></h2>
          <ul v-if="aiLog.length" class="rows">
            <li v-for="(l, i) in aiLog" :key="l.at + i">
              <div class="row-top">
                <span class="row-title">{{ l.summary }}</span>
                <time class="log-time" :datetime="l.at">{{ clockSeconds(l.at) }}</time>
              </div>
              <span class="label mono">{{ l.tool }}</span>
            </li>
          </ul>
          <p v-else class="empty-note">Aucune action pour l'instant</p>
          <RouterLink to="/ia" class="more-link">Comment brancher une IA</RouterLink>
        </section>

        <section class="rail-section" aria-labelledby="journal-title">
          <h2 id="journal-title" class="card-title">Journal de bord</h2>
          <ol v-if="journal.length" class="log" aria-live="polite">
            <li v-for="(l, i) in journal" :key="l.at + i" :data-tone="l.tone">
              <time class="log-time" :datetime="l.at">{{ clockSeconds(l.at) }}</time>
              <span class="log-text"><span class="log-kind">{{ l.kind }}</span>{{ l.text }}</span>
            </li>
          </ol>
          <p v-else class="empty-note">En écoute</p>
        </section>
      </aside>
    </div>
  </div>
  <GuidedTour :steps="tourSteps" :open="tour.open.value && !!overview" @close="tour.finish" />
</template>

<style scoped>
.more-link {
  display: inline-flex;
  align-items: center;
  min-height: 44px;
  margin-top: 4px;
  font-size: 14px;
  color: var(--text-2);
  text-underline-offset: 3px;
}

.hq {
  display: flex;
  flex-direction: column;
  gap: 24px;
}

.hq-head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 24px 40px;
}

.page-title {
  margin: 0;
  font-size: 28px;
  line-height: 32px;
  font-weight: 500;
}

.page-sub {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 4px 0 0;
  font-size: 14px;
  color: var(--text-2);
}

.live {
  width: 8px;
  height: 8px;
  border-radius: 4px;
  background: var(--accent);
}

.live[data-on='true'] {
  background: var(--positive);
}

.err-inline {
  color: var(--negative);
}

.counts {
  display: flex;
  gap: 40px;
  margin: 0 0 0 auto;
}

.counts dt {
  font-size: 13px;
  color: var(--muted);
}

.counts dd {
  display: block;
  margin: 2px 0 0;
  font-size: 32px;
  line-height: 36px;
}

.mono {
  font-family: var(--mono);
}

/* Confirmation demandée par une IA */
.confirm {
  padding: 20px 24px;
  border: 1px solid var(--accent);
  border-radius: 16px;
  background: var(--surface);
}

.confirm-title {
  margin: 0 0 8px;
  font-size: 15px;
  font-weight: 500;
  color: var(--accent);
}

.confirm-list {
  list-style: none;
  margin: 0;
  padding: 0;
}

.confirm-list li {
  display: flex;
  align-items: center;
  gap: 32px;
  padding: 8px 0;
}

.confirm-list li + li {
  border-top: 1px solid var(--hairline);
}

.code {
  flex: none;
  font-family: var(--mono);
  font-variant-numeric: tabular-nums;
  font-size: 56px;
  line-height: 1;
  color: var(--text);
}

.confirm-text {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.confirm-action {
  font-size: 18px;
  line-height: 26px;
}

.ro.small {
  font-size: 13px;
  color: var(--text-2);
}

/* Mise en page : la carte et les explorateurs à gauche, « à traiter » à droite */
.layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 400px;
  gap: 24px;
  align-items: start;
}

.main {
  display: flex;
  flex-direction: column;
  gap: 24px;
  min-width: 0;
}

.map-panel,
.section,
.rail {
  background: var(--surface);
  border: 1px solid var(--hairline);
  border-radius: 16px;
  min-width: 0;
}

.map-panel {
  padding: 20px 20px 16px;
}

.map-panel .card-head {
  padding: 0 4px;
}

.section {
  padding: 24px;
}

.rail {
  position: sticky;
  top: 24px;
  max-height: calc(100vh - 48px);
  overflow-y: auto;
}

.rail-section {
  padding: 20px 24px;
}

.rail-section + .rail-section {
  border-top: 1px solid var(--hairline);
}

.rail-section .card-title {
  margin-bottom: 12px;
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
  display: block;
  min-width: 0;
  font-weight: 500;
}

.row-text {
  margin: 2px 0 4px;
  font-size: 14px;
  line-height: 20px;
  color: var(--text-2);
  overflow-wrap: anywhere;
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
  font-size: 14px;
}

.rows .bar {
  margin: 8px 0 6px;
}

.log {
  list-style: none;
  margin: 0;
  padding: 0;
  max-height: 320px;
  overflow-y: auto;
}

.log li {
  display: grid;
  grid-template-columns: auto 1fr;
  gap: 12px;
  padding: 6px 0;
  font-size: 14px;
  line-height: 20px;
}

.log li + li {
  border-top: 1px solid var(--hairline);
}

.log-time {
  flex: none;
  font-family: var(--mono);
  font-size: 13px;
  font-variant-numeric: tabular-nums;
  color: var(--muted);
}

.log-kind {
  margin-right: 8px;
  color: var(--muted);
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

/* Tableau des explorateurs */
.table-wrap {
  overflow-x: auto;
}

.table {
  width: 100%;
  border-collapse: collapse;
}

.table th,
.table td {
  padding: 12px 16px 12px 0;
  text-align: left;
  vertical-align: top;
  font-weight: 400;
  white-space: nowrap;
}

.table thead th {
  padding-top: 0;
  font-size: 13px;
  color: var(--muted);
  border-bottom: 1px solid var(--hairline-2);
}

.table tbody tr {
  cursor: pointer;
}

.table tbody tr:hover {
  background: var(--bg);
}

.table tbody tr + tr th,
.table tbody tr + tr td {
  border-top: 1px solid var(--hairline);
}

.table tr.picked {
  background: var(--accent-soft);
}

.table tr.picked:hover {
  background: var(--accent-soft);
}

.table tbody th {
  padding-left: 8px;
}

.table thead th:first-child {
  padding-left: 8px;
}

.table .num {
  text-align: right;
}

.table th:last-child,
.table td:last-child {
  padding-right: 8px;
}

.table .label {
  margin-top: 2px;
}

.name-link {
  color: var(--text);
  font-weight: 500;
  text-decoration: none;
}

.name-link:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.unknown,
.seen {
  font-size: 14px;
  color: var(--muted);
}

.seen {
  color: var(--text-2);
}

@media (max-width: 1180px) {
  .layout {
    grid-template-columns: minmax(0, 1fr);
  }

  .rail {
    position: static;
    max-height: none;
  }
}

@media (max-width: 640px) {
  .hq {
    gap: 16px;
  }

  .page-title {
    font-size: 22px;
    line-height: 28px;
  }

  .counts {
    width: 100%;
    justify-content: space-between;
    gap: 12px;
    margin: 0;
  }

  .counts dd {
    font-size: 24px;
    line-height: 28px;
  }

  .hq-head .btn {
    width: 100%;
  }

  .code {
    font-size: 40px;
  }

  .confirm-list li {
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
  }

  .map-panel {
    padding: 16px 12px 12px;
  }

  .section,
  .rail-section {
    padding: 16px;
  }

  .alert-row {
    flex-direction: column;
    gap: 8px;
  }
}
</style>
