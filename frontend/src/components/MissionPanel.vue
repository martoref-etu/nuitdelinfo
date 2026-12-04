<script setup lang="ts">
import { computed, onUnmounted, shallowRef, watch } from 'vue'
import { ApiError, api, enc, errorMessage, isAbort } from '@/api/client'
import type { ChecklistItem, Mission, MissionProgress, MissionTemplate, Readiness } from '@/api/types'
import { useOutbox } from '@/composables/useOutbox'
import { clockTime, duration, CATEGORY_LABEL } from '@/utils/format'

/**
 * La mission, façon pré-vol d'avion :
 * - avant le départ, les vérifications automatiques sont des voyants, les
 *   éléments à vérifier soi-même des interrupteurs, et « Départ » reste
 *   verrouillé tant que le QG ne dit pas que tout est prêt ;
 * - pendant la sortie, la check-list et le retour au camp.
 */
const props = defineProps<{ explorerId: string; active: MissionProgress | null; refreshKey: number }>()
const emit = defineEmits<{ changed: [] }>()

const AUTO_LABEL: Record<string, string> = {
  batterie: 'Batterie',
  gps: 'GPS',
  reseau: 'Liaison',
  meteo: 'Météo',
  vigilance: 'Vigilance',
}

const { send } = useOutbox()

const planned = shallowRef<Mission | null>(null)
const readiness = shallowRef<Readiness | null>(null)
const loadError = shallowRef<string | null>(null)
const loaded = shallowRef(false)
let controller: AbortController | null = null

async function load(): Promise<void> {
  controller?.abort()
  const c = new AbortController()
  controller = c
  if (props.active) {
    planned.value = null
    readiness.value = null
    loaded.value = true
    return
  }
  try {
    const list = await api.get<Mission[]>(
      `/api/missions?status=planifiee&explorerId=${enc(props.explorerId)}`,
      c.signal,
    )
    const next = [...list].sort((a, b) =>
      (a.plannedStart ?? a.createdAt).localeCompare(b.plannedStart ?? b.createdAt),
    )[0]
    planned.value = next ?? null
    readiness.value = next
      ? await api.get<Readiness>(`/api/missions/${enc(next.id)}/readiness`, c.signal)
      : null
    loadError.value = null
  } catch (e) {
    if (!isAbort(e)) loadError.value = errorMessage(e)
  } finally {
    if (controller === c) controller = null
    loaded.value = true
  }
}

watch(() => [props.explorerId, props.active?.id ?? null, props.refreshKey], load, { immediate: true })

onUnmounted(() => controller?.abort())

// ---------------------------------------------------------------------------
// Check-list

const mission = computed<Mission | null>(() => props.active ?? planned.value)
const pending = shallowRef<ReadonlySet<string>>(new Set())
const actionError = shallowRef<string | null>(null)
const queuedNote = shallowRef<string | null>(null)
// Coches faites hors ligne, affichées en attendant la confirmation du serveur.
const local = shallowRef<ReadonlyMap<string, boolean>>(new Map())

function isDone(item: ChecklistItem): boolean {
  return local.value.get(item.id) ?? item.done
}

watch(mission, () => {
  local.value = new Map()
})

const checksByItem = computed(() => {
  const m = new Map<string, Readiness['checks'][number]>()
  for (const c of readiness.value?.checks ?? []) m.set(c.itemId, c)
  return m
})

const autoChecks = computed(() => (mission.value?.checklist ?? []).filter((i) => i.auto))
const manualItems = computed(() => (mission.value?.checklist ?? []).filter((i) => !i.auto))
const doneCount = computed(() => (mission.value?.checklist ?? []).filter(isDone).length)

async function toggle(item: ChecklistItem): Promise<void> {
  const m = mission.value
  if (!m || pending.value.has(item.id)) return
  const done = !isDone(item)
  pending.value = new Set([...pending.value, item.id])
  try {
    const res = await send<Mission>('checklist', 'PATCH', `/api/missions/${enc(m.id)}/checklist/${enc(item.id)}`, {
      done,
    })
    local.value = new Map([...local.value, [item.id, done]])
    if (res.queued) {
      queuedNote.value = 'Hors ligne : les coches partiront au retour du réseau.'
    } else {
      queuedNote.value = null
      if (!props.active) void load()
      emit('changed')
    }
    actionError.value = null
  } catch (e) {
    actionError.value = errorMessage(e)
  } finally {
    const next = new Set(pending.value)
    next.delete(item.id)
    pending.value = next
  }
}

// ---------------------------------------------------------------------------
// Départ, retour

const busy = shallowRef(false)
const startBlockers = shallowRef<Readiness['blockers']>([])

async function depart(): Promise<void> {
  const m = planned.value
  if (!m || busy.value) return
  busy.value = true
  startBlockers.value = []
  try {
    await api.post(`/api/missions/${enc(m.id)}/start`, {})
    navigator.vibrate?.(80)
    actionError.value = null
    emit('changed')
  } catch (e) {
    if (e instanceof ApiError && e.status === 409) {
      const r = e.details as Readiness | undefined
      startBlockers.value = r?.blockers ?? []
      if (r) readiness.value = r
    }
    actionError.value = errorMessage(e)
  } finally {
    busy.value = false
  }
}

async function backAtCamp(): Promise<void> {
  const m = props.active
  if (!m || busy.value) return
  busy.value = true
  try {
    await api.post(`/api/missions/${enc(m.id)}/complete`, {})
    actionError.value = null
    emit('changed')
  } catch (e) {
    actionError.value = errorMessage(e)
  } finally {
    busy.value = false
  }
}

// ---------------------------------------------------------------------------
// Préparer une sortie quand rien n'est prévu

const templates = shallowRef<MissionTemplate[] | null>(null)
const templateId = shallowRef('')

async function openPlanner(): Promise<void> {
  if (templates.value) return
  try {
    templates.value = await api.get<MissionTemplate[]>('/api/templates')
    templateId.value = templates.value.find((t) => t.kind === 'sortie')?.id ?? templates.value[0]?.id ?? ''
  } catch (e) {
    actionError.value = errorMessage(e)
  }
}

async function plan(): Promise<void> {
  if (!templateId.value || busy.value) return
  busy.value = true
  try {
    await api.post('/api/missions', { templateId: templateId.value, explorerId: props.explorerId })
    templates.value = null
    actionError.value = null
    await load()
  } catch (e) {
    actionError.value = errorMessage(e)
  } finally {
    busy.value = false
  }
}

function lamp(item: ChecklistItem): 'on' | 'off' | 'fault' {
  const c = checksByItem.value.get(item.id)
  const ok = c ? c.ok : isDone(item)
  if (ok) return 'on'
  return item.critical ? 'fault' : 'off'
}
</script>

<template>
  <section class="card mission" aria-labelledby="mission-title">
    <!-- En sortie -->
    <template v-if="active">
      <div class="card-head">
        <h2 id="mission-title" class="card-title">{{ active.title }}</h2>
        <span class="card-meta">{{ doneCount }} / {{ active.checklist.length }}</span>
      </div>
      <div class="times">
        <div>
          <span class="label">Écoulé</span>
          <span class="ro">{{ duration(active.elapsedMin).value }}<span v-if="duration(active.elapsedMin).unit" class="unit">{{ duration(active.elapsedMin).unit }}</span></span>
        </div>
        <div>
          <span class="label">{{ active.remainingMin < 0 ? 'Retard' : 'Restant' }}</span>
          <span class="ro" :data-level="active.remainingMin < 0 ? 'attention' : undefined">{{ duration(active.remainingMin).value }}<span v-if="duration(active.remainingMin).unit" class="unit">{{ duration(active.remainingMin).unit }}</span></span>
        </div>
        <div v-if="active.expectedReturn">
          <span class="label">Retour prévu</span>
          <span class="ro">{{ clockTime(active.expectedReturn) }}</span>
        </div>
      </div>
      <div class="bar" role="progressbar" :aria-valuenow="active.progress" aria-valuemin="0" aria-valuemax="100" aria-label="Avancement de la mission">
        <div class="bar-fill" :data-late="active.remainingMin < 0" :style="{ transform: `scaleX(${active.progress / 100})` }" />
      </div>
    </template>

    <!-- Pré-vol -->
    <template v-else-if="planned">
      <div class="card-head">
        <h2 id="mission-title" class="card-title">Pré-vol · {{ planned.title }}</h2>
        <span class="card-meta">{{ duration(planned.durationMin).value }} {{ duration(planned.durationMin).unit }}</span>
      </div>
      <ul class="lamps" aria-label="Vérifications automatiques">
        <li v-for="item in autoChecks" :key="item.id" :data-state="lamp(item)">
          <span class="lamp" aria-hidden="true" />
          <span class="lamp-name">{{ AUTO_LABEL[item.auto ?? ''] ?? item.label }}</span>
          <span class="sr-only">{{ lamp(item) === 'on' ? 'prêt' : 'non prêt' }}</span>
        </li>
      </ul>
      <p v-if="readiness" class="summary" :data-level="readiness.ready ? undefined : 'attention'">{{ readiness.summary }}</p>
    </template>

    <!-- Rien de prévu -->
    <template v-else-if="loaded">
      <div class="card-head">
        <h2 id="mission-title" class="card-title">Mission</h2>
      </div>
      <p v-if="loadError" class="error-note">Missions indisponibles : {{ loadError }}</p>
      <p v-else class="empty-note">Aucune sortie prévue.</p>
      <div v-if="templates" class="planner">
        <label class="label" for="tpl">Protocole</label>
        <select id="tpl" v-model="templateId" class="select">
          <option v-for="t in templates" :key="t.id" :value="t.id">{{ t.name }} · {{ t.defaultDurationMin }} min</option>
        </select>
        <button type="button" class="btn big" :disabled="busy || !templateId" @click="plan">Préparer cette sortie</button>
      </div>
      <button v-else type="button" class="btn big plan-open" @click="openPlanner">Préparer une sortie</button>
    </template>

    <!-- Éléments à vérifier soi-même : interrupteurs -->
    <ul v-if="mission" class="switches">
      <li v-for="item in active ? mission.checklist : manualItems" :key="item.id">
        <button
          type="button"
          class="row"
          role="switch"
          :aria-checked="isDone(item)"
          :disabled="pending.has(item.id)"
          @click="toggle(item)"
        >
          <span class="row-text">
            <span class="row-label" :data-done="isDone(item)">{{ item.label }}</span>
            <span class="label">
              <template v-if="item.quantity">{{ item.quantity }} · </template>{{ CATEGORY_LABEL[item.category] ?? item.category }}<template v-if="item.critical"> · indispensable</template><template v-if="item.auto && active"> · vérifié automatiquement</template>
            </span>
          </span>
          <span class="switch" :data-on="isDone(item)" aria-hidden="true"><span class="knob" /></span>
        </button>
      </li>
    </ul>

    <p v-if="queuedNote" class="queued">{{ queuedNote }}</p>
    <ul v-if="startBlockers.length" class="blockers">
      <li v-for="b in startBlockers" :key="b.itemId">
        <span>{{ b.label }}</span><span v-if="b.detail" class="label">{{ b.detail }}</span>
      </li>
    </ul>
    <p v-if="actionError" class="error-note">{{ actionError }}</p>

    <button
      v-if="planned && !active"
      type="button"
      class="btn big go"
      :data-ready="readiness?.ready === true"
      :disabled="busy || readiness?.ready !== true"
      @click="depart"
    >
      {{ readiness?.ready ? 'Départ' : 'Départ verrouillé' }}
    </button>
    <button v-if="active" type="button" class="btn big" :disabled="busy" @click="backAtCamp">Je suis rentré au camp</button>
  </section>
</template>

<style scoped>
.mission {
  display: flex;
  flex-direction: column;
}

.mission .card-meta {
  white-space: nowrap;
}

.times {
  display: flex;
  flex-wrap: wrap;
  gap: 24px;
  margin-bottom: 12px;
}

/* Voyants : un carré allumé, éteint, ou cerclé de rouge si critique. */
.lamps {
  list-style: none;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(96px, 1fr));
  gap: 8px;
  margin: 0;
  padding: 0;
}

.lamps li {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 44px;
  padding: 0 12px;
  border: 1px solid var(--hairline);
  border-radius: 10px;
  background: var(--bg);
  color: var(--text-2);
  font-size: 14px;
}

.lamp {
  flex: none;
  width: 10px;
  height: 10px;
  border-radius: 2px;
  border: 1.5px solid var(--muted);
}

[data-state='on'] .lamp {
  border-color: var(--positive);
  background: var(--positive);
}

[data-state='on'] {
  color: var(--text);
}

[data-state='fault'] .lamp {
  border-color: var(--negative);
}

[data-state='fault'] {
  border-color: var(--negative-soft);
}

.summary {
  margin: 12px 0 0;
  font-size: 14px;
  color: var(--text-2);
}

.switches {
  list-style: none;
  margin: 12px 0 0;
  padding: 0;
}

.switches li + li {
  border-top: 1px solid var(--hairline);
}

/* Lignes de 56 px : se manipulent avec des gants. */
.row {
  appearance: none;
  width: 100%;
  min-height: 56px;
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

.row:disabled {
  cursor: progress;
  opacity: 0.6;
}

.row-text {
  min-width: 0;
}

.row-label {
  display: block;
}

.row-label[data-done='true'] {
  color: var(--text-2);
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

.btn.big {
  min-height: 52px;
  margin-top: 16px;
  font-size: 15px;
}

.plan-open {
  align-self: flex-start;
}

.go[data-ready='true'] {
  border-color: var(--accent);
  color: var(--accent);
  font-weight: 600;
}

.planner {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 16px;
}

.select {
  min-height: 48px;
  padding: 0 12px;
  border: 1px solid var(--hairline-2);
  border-radius: 10px;
  background: var(--bg);
  color: var(--text);
  font: inherit;
}

.queued {
  margin: 12px 0 0;
  font-size: 14px;
  color: var(--accent);
}

.blockers {
  margin: 12px 0 0;
  padding: 0 0 0 18px;
  font-size: 14px;
  color: var(--text-2);
}

.blockers li + li {
  margin-top: 4px;
}

.blockers .label {
  display: inline;
  margin-left: 6px;
}

.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0 0 0 0);
}
</style>
