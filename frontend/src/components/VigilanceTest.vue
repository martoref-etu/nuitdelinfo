<script setup lang="ts">
import { onUnmounted, shallowRef } from 'vue'
import { enc, errorMessage } from '@/api/client'
import { useOutbox } from '@/composables/useOutbox'
import type { VigilanceResult } from '@/api/types'
import { formatNumber } from '@/utils/memory'

const props = defineProps<{ explorerId: string; prompt?: string }>()
const emit = defineEmits<{ close: []; done: [result: VigilanceResult] }>()

type Phase = 'ready' | 'waiting' | 'target' | 'early' | 'sending' | 'result' | 'error'

const MISS_AFTER_MS = 5000
const { send: outboxSend } = useOutbox()
const queued = shallowRef(false)

const phase = shallowRef<Phase>('ready')
const result = shallowRef<VigilanceResult | null>(null)
const reactionMs = shallowRef<number | null>(null)
const errorText = shallowRef('')

let timer: number | null = null
let shownAt = 0

function clearTimer(): void {
  if (timer !== null) {
    window.clearTimeout(timer)
    timer = null
  }
}

function start(): void {
  clearTimer()
  phase.value = 'waiting'
  // Délai aléatoire : impossible d'anticiper la cible.
  timer = window.setTimeout(showTarget, 1500 + Math.random() * 2500)
}

function showTarget(): void {
  phase.value = 'target'
  shownAt = performance.now()
  timer = window.setTimeout(() => void send(null), MISS_AFTER_MS)
}

function press(): void {
  if (phase.value === 'waiting') {
    clearTimer()
    phase.value = 'early'
  } else if (phase.value === 'target') {
    clearTimer()
    void send(Math.round(performance.now() - shownAt))
  }
}

async function send(ms: number | null): Promise<void> {
  clearTimer()
  reactionMs.value = ms
  phase.value = 'sending'
  const body = ms === null ? { missed: true } : { reactionMs: Math.min(10000, Math.max(80, ms)) }
  try {
    const res = await outboxSend<VigilanceResult>(
      'vigilance',
      'POST',
      `/api/explorers/${enc(props.explorerId)}/vigilance`,
      body,
    )
    if (res.queued) {
      queued.value = true
      result.value = null
      phase.value = 'result'
      return
    }
    queued.value = false
    result.value = res.data
    phase.value = 'result'
    emit('done', res.data)
  } catch (e) {
    errorText.value = errorMessage(e)
    phase.value = 'error'
  }
}

onUnmounted(() => {
  clearTimer()
})
</script>

<template>
  <section class="card vigilance" aria-labelledby="vig-title">
    <div class="card-head">
      <h2 id="vig-title" class="card-title">Test de vigilance</h2>
      <button type="button" class="close" aria-label="Fermer le test" @click="emit('close')">Fermer</button>
    </div>

    <p v-if="phase === 'ready'" class="hint">
      {{ prompt || 'Un voyant va passer à l’ambre. Touchez l’écran dès qu’il s’allume.' }}
    </p>

    <button
      v-if="phase === 'waiting' || phase === 'target'"
      type="button"
      class="pad"
      :data-phase="phase"
      :aria-label="phase === 'target' ? 'Toucher maintenant' : 'Attendez le voyant ambre'"
      @pointerdown.prevent="press"
      @keydown.space.prevent="press"
      @keydown.enter.prevent="press"
    >
      <span class="lamp" :data-lit="phase === 'target'" aria-hidden="true" />
      <span class="pad-text">{{ phase === 'target' ? 'Touchez !' : 'Touchez quand le voyant passe à l’ambre' }}</span>
    </button>

    <p v-if="phase === 'early'" class="hint">Trop tôt : le voyant n’était pas encore allumé.</p>
    <p v-if="phase === 'result' && queued" class="hint">Hors ligne : le résultat partira au retour du réseau.</p>
    <p v-if="phase === 'sending'" class="hint">Envoi du résultat…</p>

    <div v-if="phase === 'result' && result" class="outcome">
      <div class="readouts">
        <div>
          <span class="label">Réaction</span>
          <span v-if="reactionMs !== null" class="ro">{{ formatNumber(reactionMs) }}<span class="unit">ms</span></span>
          <span v-else class="ro none">manquée</span>
        </div>
        <div>
          <span class="label">Score</span>
          <span class="ro">{{ result.vigilance.score }}<span class="unit">/ 100</span></span>
        </div>
        <div>
          <span class="label">Référence</span>
          <span class="ro">{{ formatNumber(result.vigilance.baselineMs) }}<span class="unit">ms</span></span>
        </div>
      </div>
      <p class="verdict" :data-severity="result.alert?.severity">{{ result.verdict }}</p>
    </div>

    <p v-if="phase === 'error'" class="error-note">Envoi impossible : {{ errorText }}</p>

    <button
      v-if="phase === 'ready' || phase === 'early' || phase === 'result' || phase === 'error'"
      type="button"
      class="btn"
      @click="start"
    >
      {{ phase === 'ready' ? 'Commencer' : 'Recommencer' }}
    </button>
  </section>
</template>

<style scoped>
.vigilance {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.vigilance .card-head {
  margin-bottom: 0;
}

.close {
  appearance: none;
  border: 0;
  background: none;
  color: var(--text-2);
  font: inherit;
  font-size: 13px;
  cursor: pointer;
}

.hint {
  margin: 0;
  color: var(--text-2);
}

.pad {
  appearance: none;
  width: 100%;
  height: 240px;
  display: grid;
  place-items: center;
  border: 1px solid var(--hairline-2);
  border-radius: 12px;
  background: var(--bg);
  color: var(--muted);
  font: inherit;
  cursor: pointer;
  touch-action: manipulation;
  user-select: none;
}

.pad {
  align-content: center;
  gap: 16px;
}

.lamp {
  width: 88px;
  height: 88px;
  border-radius: 44px;
  border: 2px solid var(--hairline-2);
  background: var(--surface-2);
}

.lamp[data-lit='true'] {
  border-color: var(--accent);
  background: var(--accent);
}

.pad-text {
  font-size: 13px;
  color: var(--text-2);
}

.readouts {
  display: flex;
  flex-wrap: wrap;
  gap: 24px;
}

.verdict {
  margin: 12px 0 0;
}

.btn {
  align-self: flex-start;
}
</style>
