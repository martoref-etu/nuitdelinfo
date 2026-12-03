<script setup lang="ts">
import type { ServerMemoryMetrics } from '@/composables/useMemoryTelemetry'
import { formatMB, type ClientMemorySnapshot } from '@/utils/memory'

defineProps<{
  server: ServerMemoryMetrics | null
  client: ClientMemorySnapshot
  ecoMode: boolean
  pollIntervalMs: number
}>()

interface Technique {
  layer: 'Backend' | 'Frontend' | 'Build'
  name: string
  impact: string
}

const techniques: readonly Technique[] = [
  {
    layer: 'Backend',
    name: 'Image Docker scratch + binaire Go statique',
    impact: 'Empreinte conteneur bridée à 64 Mo, zéro OS superflu ni runtime interprété.',
  },
  {
    layer: 'Backend',
    name: 'GOMEMLIMIT=48MiB & GOGC=50',
    impact: 'Le ramasse-miettes Go libère plus tôt pour garder le tas serveur sous quelques Mo.',
  },
  {
    layer: 'Backend',
    name: 'Assets pré-compressés .gz (go:embed)',
    impact: 'Compression faite au build : zéro buffer gzip alloué en RAM par requête utilisateur.',
  },
  {
    layer: 'Backend',
    name: 'Cache HTTP immuable sur /assets/*',
    impact: 'Évite les re-téléchargements et le re-parsing mémoire répétés côté client.',
  },
  {
    layer: 'Build',
    name: 'Zéro dépendance UI/graphique + DevTools exclus en prod',
    impact: 'Bundle minimal (es2022, sans sourcemaps), graphiques en SVG pur sans Canvas lourd.',
  },
  {
    layer: 'Frontend',
    name: 'Code-splitting à la demande (defineAsyncComponent)',
    impact: 'Ce panneau d’audit n’est téléchargé et chargé en RAM que lorsqu’il est ouvert.',
  },
  {
    layer: 'Frontend',
    name: 'Réactivité légère (shallowRef) & RingBuffer borné',
    impact: 'Pas de Proxy profond sur la télémétrie et historique plafonné à 24 échantillons.',
  },
  {
    layer: 'Frontend',
    name: 'Polling Page Visibility + AbortController + Mode Ailes Légères',
    impact: 'Pause automatique en arrière-plan, zéro fuite au démontage et coupure des effets GPU.',
  },
]
</script>

<template>
  <section class="audit" aria-label="Audit technique mémoire">
    <div class="audit-grid" v-if="server">
      <div class="kv">
        <span class="k">Heap Go actif</span>
        <span class="v">{{ formatMB(server.allocBytes, 2) }}</span>
      </div>
      <div class="kv">
        <span class="k">Heap Go réservé</span>
        <span class="v">{{ formatMB(server.heapInuseBytes, 2) }}</span>
      </div>
      <div class="kv">
        <span class="k">Plafond Go (GOMEMLIMIT)</span>
        <span class="v">{{ formatMB(server.memLimitBytes, 0) }}</span>
      </div>
      <div class="kv">
        <span class="k">Objets Heap / Cycles GC</span>
        <span class="v">{{ server.heapObjects.toLocaleString('fr-FR') }} · {{ server.numGC }} GC</span>
      </div>
      <div class="kv">
        <span class="k">Goroutines</span>
        <span class="v">{{ server.goroutines }}</span>
      </div>
      <div class="kv">
        <span class="k">Pré-compression .gz</span>
        <span class="v">{{ server.precompressedAssets ? 'Active (prod)' : 'Mode dev Vite' }}</span>
      </div>
      <div class="kv">
        <span class="k">Polling télémétrie</span>
        <span class="v">{{ pollIntervalMs / 1000 }} s ({{ ecoMode ? 'Ailes Légères' : 'Standard' }})</span>
      </div>
      <div class="kv">
        <span class="k">RAM appareil / DOM</span>
        <span class="v">
          {{ client.deviceMemoryGB ? `${client.deviceMemoryGB} Go` : 'n/d' }} · {{ client.domNodes }} nœuds
        </span>
      </div>
    </div>

    <h3 class="audit-title">Techniques actives (Défi Red Bull ≤ 300 Mo)</h3>
    <ul class="tech-list">
      <li v-for="t in techniques" :key="t.name" class="tech-item">
        <span class="badge" :data-layer="t.layer">{{ t.layer }}</span>
        <div>
          <strong>{{ t.name }}</strong>
          <p>{{ t.impact }}</p>
        </div>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.audit {
  margin-top: 0.9rem;
  padding-top: 0.9rem;
  border-top: 1px solid var(--border);
}

.audit-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 0.5rem;
  margin-bottom: 1rem;
}

.kv {
  background: var(--surface-2);
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 0.5rem 0.65rem;
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
}

.k {
  font-size: 0.72rem;
  color: var(--muted);
}

.v {
  font-size: 0.85rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.audit-title {
  margin: 0 0 0.6rem;
  font-size: 0.85rem;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  color: var(--accent);
}

.tech-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  gap: 0.5rem;
}

.tech-item {
  display: flex;
  align-items: flex-start;
  gap: 0.6rem;
  font-size: 0.82rem;
  line-height: 1.35;
}

.tech-item p {
  margin: 0.12rem 0 0;
  color: var(--muted);
}

.badge {
  flex-shrink: 0;
  font-size: 0.68rem;
  font-weight: 700;
  padding: 0.15rem 0.42rem;
  border-radius: 999px;
  border: 1px solid var(--border);
  background: var(--surface-2);
  color: var(--text);
  margin-top: 0.1rem;
}

.badge[data-layer='Backend'] {
  color: #38bdf8;
  border-color: rgba(56, 189, 248, 0.35);
}

.badge[data-layer='Frontend'] {
  color: #34d399;
  border-color: rgba(52, 211, 153, 0.35);
}

.badge[data-layer='Build'] {
  color: #f59e0b;
  border-color: rgba(245, 158, 11, 0.35);
}
</style>
