<script setup lang="ts">
import { computed } from 'vue'
import type { ServerMemoryMetrics } from '@/composables/useMemoryTelemetry'
import { bytesToMB, formatNumber, type ClientMemorySnapshot } from '@/utils/memory'

const props = defineProps<{
  server: ServerMemoryMetrics | null
  client: ClientMemorySnapshot
  ecoMode: boolean
  pollIntervalMs: number
}>()

type Layer = 'Serveur' | 'Build' | 'Navigateur'

interface Technique {
  layer: Layer
  name: string
  impact: string
}

const techniques: readonly Technique[] = [
  {
    layer: 'Serveur',
    name: 'Image Docker scratch et binaire Go statique',
    impact: 'Conteneur bridé à 64 Mo, sans système ni runtime interprété',
  },
  {
    layer: 'Serveur',
    name: 'GOMEMLIMIT=48MiB et GOGC=50',
    impact: 'Le ramasse-miettes libère plus tôt et garde le tas sous quelques Mo',
  },
  {
    layer: 'Serveur',
    name: 'Assets pré-compressés en .gz dans le binaire',
    impact: 'Compression faite au build, aucun buffer gzip alloué par requête',
  },
  {
    layer: 'Serveur',
    name: 'Cache HTTP immuable sur /assets',
    impact: 'Le navigateur ne retélécharge ni ne réanalyse les fichiers déjà vus',
  },
  {
    layer: 'Build',
    name: 'Aucune dépendance UI ni graphique, DevTools exclus en prod',
    impact: 'Bundle es2022 sans sourcemaps, graphiques en SVG',
  },
  {
    layer: 'Navigateur',
    name: 'Chargement à la demande (defineAsyncComponent)',
    impact: 'Ce panneau n’est téléchargé et chargé en mémoire qu’à son ouverture',
  },
  {
    layer: 'Navigateur',
    name: 'Réactivité légère (shallowRef) et historique borné',
    impact: 'Pas de proxy profond sur la télémétrie, 24 mesures au plus',
  },
  {
    layer: 'Navigateur',
    name: 'Mesures en pause quand l’onglet est masqué',
    impact: 'Page Visibility et AbortController, aucune fuite au démontage',
  },
]

const groups = computed(() => {
  const order: Layer[] = ['Serveur', 'Build', 'Navigateur']
  return order.map((layer) => ({ layer, items: techniques.filter((t) => t.layer === layer) }))
})

const runtime = computed(() => {
  const s = props.server
  const c = props.client
  return [
    { k: 'Tas Go actif', v: s ? formatNumber(bytesToMB(s.allocBytes), 2) : null, unit: 'Mo' },
    { k: 'Tas Go réservé', v: s ? formatNumber(bytesToMB(s.heapInuseBytes), 2) : null, unit: 'Mo' },
    { k: 'Plafond Go (GOMEMLIMIT)', v: s ? formatNumber(bytesToMB(s.memLimitBytes)) : null, unit: 'Mo' },
    { k: 'Objets sur le tas', v: s ? formatNumber(s.heapObjects) : null, unit: '' },
    { k: 'Cycles du ramasse-miettes', v: s ? formatNumber(s.numGC) : null, unit: '' },
    { k: 'Goroutines', v: s ? formatNumber(s.goroutines) : null, unit: '' },
    { k: 'Assets pré-compressés', v: s ? (s.precompressedAssets ? 'Oui' : 'Non, mode dev') : null, unit: '' },
    { k: 'Intervalle de mesure', v: formatNumber(props.pollIntervalMs / 1000), unit: 's' },
    { k: 'RAM de l’appareil', v: c.deviceMemoryGB ? formatNumber(c.deviceMemoryGB) : 'Non exposée', unit: c.deviceMemoryGB ? 'Go' : '' },
  ]
})
</script>

<template>
  <section class="audit" aria-labelledby="audit-title">
    <h2 id="audit-title">Audit mémoire</h2>

    <div class="cols">
      <div>
        <h3>Runtime</h3>
        <dl class="table">
          <div v-for="r in runtime" :key="r.k" class="tr">
            <dt>{{ r.k }}</dt>
            <dd>
              <template v-if="r.v !== null">{{ r.v }}<span v-if="r.unit" class="unit">{{ r.unit }}</span></template>
              <span v-else class="none">—</span>
            </dd>
          </div>
        </dl>
      </div>

      <div>
        <h3>Techniques pour rester sous 300&nbsp;Mo</h3>
        <div v-for="g in groups" :key="g.layer" class="group">
          <p class="layer">{{ g.layer }}</p>
          <ul>
            <li v-for="t in g.items" :key="t.name">
              <span class="name">{{ t.name }}</span>
              <span class="impact">{{ t.impact }}</span>
            </li>
          </ul>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.audit {
  background: var(--surface);
  border: 1px solid var(--hairline);
  border-radius: 16px;
  padding: 24px;
}

h2 {
  margin: 0;
  font-size: 16px;
  line-height: 24px;
  font-weight: 500;
}

h3 {
  margin: 0 0 8px;
  font-size: 14px;
  font-weight: 400;
  color: var(--text-2);
}

.cols {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.4fr);
  gap: 48px;
  margin-top: 24px;
}

.table {
  margin: 0;
}

.tr {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 16px;
  height: 36px;
  border-bottom: 1px solid var(--hairline);
}

dt {
  font-size: 14px;
  color: var(--text-2);
}

dd {
  margin: 0;
  font-family: var(--mono);
  font-variant-numeric: tabular-nums;
  font-size: 14px;
  color: var(--text);
  white-space: nowrap;
}

.unit {
  margin-left: 4px;
  font-size: 13px;
  color: var(--muted);
}

.none {
  color: var(--muted);
}

.group + .group {
  margin-top: 20px;
}

.layer {
  margin: 0 0 4px;
  font-family: var(--mono);
  font-size: 13px;
  color: var(--muted);
}

ul {
  list-style: none;
  margin: 0;
  padding: 0;
}

li {
  padding: 8px 0;
  border-bottom: 1px solid var(--hairline);
}

.name {
  display: block;
  font-size: 14px;
  font-weight: 500;
}

.impact {
  display: block;
  margin-top: 2px;
  font-size: 14px;
  color: var(--text-2);
}

@media (max-width: 900px) {
  .cols {
    grid-template-columns: 1fr;
    gap: 32px;
  }
}

@media (max-width: 520px) {
  .audit {
    padding: 20px 16px;
  }
}
</style>
