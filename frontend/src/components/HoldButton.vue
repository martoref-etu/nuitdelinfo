<script setup lang="ts">
import { onUnmounted, shallowRef } from 'vue'

/**
 * Bouton à maintenir appuyé : un anneau se remplit, l'action part à la fin.
 * Évite le SOS déclenché par une poche ou un gant. Clavier : maintenir Espace ou Entrée.
 */
const props = withDefaults(defineProps<{ label: string; hint?: string; durationMs?: number; disabled?: boolean }>(), {
  hint: 'Maintenir 2 s',
  durationMs: 2000,
  disabled: false,
})
const emit = defineEmits<{ complete: [] }>()

const progress = shallowRef(0)
let startedAt = 0
let frame: number | null = null

const R = 44
const CIRC = 2 * Math.PI * R

function tick(t: number): void {
  const p = Math.min(1, (t - startedAt) / props.durationMs)
  progress.value = p
  if (p >= 1) {
    frame = null
    progress.value = 0
    navigator.vibrate?.([200, 80, 200])
    emit('complete')
    return
  }
  frame = requestAnimationFrame(tick)
}

function begin(): void {
  if (props.disabled || frame !== null) return
  navigator.vibrate?.(30)
  startedAt = performance.now()
  frame = requestAnimationFrame(tick)
}

function cancel(): void {
  if (frame !== null) cancelAnimationFrame(frame)
  frame = null
  progress.value = 0
}

onUnmounted(cancel)
</script>

<template>
  <button
    type="button"
    class="hold"
    :class="{ holding: progress > 0 }"
    :disabled="disabled"
    :aria-label="`${label}, ${hint.toLowerCase()}`"
    @pointerdown.prevent="begin"
    @pointerup="cancel"
    @pointerleave="cancel"
    @pointercancel="cancel"
    @contextmenu.prevent
    @keydown.space.prevent="begin"
    @keydown.enter.prevent="begin"
    @keyup.space="cancel"
    @keyup.enter="cancel"
    @blur="cancel"
  >
    <svg viewBox="0 0 100 100" class="ring" aria-hidden="true">
      <circle cx="50" cy="50" :r="R" class="ring-track" />
      <circle
        cx="50"
        cy="50"
        :r="R"
        class="ring-fill"
        :stroke-dasharray="CIRC"
        :stroke-dashoffset="CIRC * (1 - progress)"
        transform="rotate(-90 50 50)"
      />
    </svg>
    <span class="hold-text">
      <span class="hold-label">{{ label }}</span>
      <span class="hold-hint">{{ progress > 0 ? 'Tenez…' : hint }}</span>
    </span>
  </button>
</template>

<style scoped>
.hold {
  appearance: none;
  position: relative;
  width: 132px;
  height: 132px;
  flex: none;
  display: grid;
  place-items: center;
  padding: 0;
  border: 0;
  border-radius: 66px;
  background: var(--surface-2);
  color: var(--negative);
  font: inherit;
  cursor: pointer;
  touch-action: none;
  user-select: none;
  -webkit-user-select: none;
  -webkit-touch-callout: none;
}

.hold:disabled {
  opacity: 0.5;
  cursor: default;
}

.ring {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
}

.ring-track {
  fill: none;
  stroke: var(--negative-soft);
  stroke-width: 3;
}

.ring-fill {
  fill: none;
  stroke: var(--negative);
  stroke-width: 6;
  stroke-linecap: round;
}

.hold-text {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
}

.hold-label {
  font-size: 26px;
  line-height: 30px;
  font-weight: 600;
  letter-spacing: 0.04em;
}

.hold-hint {
  font-size: 12px;
  color: var(--text-2);
}
</style>
