<script setup lang="ts">
import { computed, nextTick, onUnmounted, shallowRef, watch } from 'vue'
import type { TourStep } from '@/composables/useTour'

/**
 * Visite guidée : un halo autour de l'élément présenté, une carte qui explique.
 * Clavier : flèches pour avancer et reculer, Échap pour quitter.
 * Rien ne tourne quand elle est fermée (pas d'écouteur, pas d'image par seconde).
 */
const props = defineProps<{ steps: readonly TourStep[]; open: boolean }>()
const emit = defineEmits<{ close: [] }>()

const index = shallowRef(0)
const rect = shallowRef<DOMRect | null>(null)
const card = shallowRef<HTMLElement | null>(null)
const primary = shallowRef<HTMLButtonElement | null>(null)
const viewport = shallowRef({ w: 0, h: 0 })
const cardH = shallowRef(220)

const step = computed(() => props.steps[index.value])
const last = computed(() => index.value === props.steps.length - 1)

let frame: number | null = null
let returnFocus: HTMLElement | null = null

function target(): HTMLElement | null {
  const t = step.value?.target
  return t ? document.querySelector<HTMLElement>(`[data-tour="${t}"]`) : null
}

function measure(): void {
  frame = null
  viewport.value = { w: window.innerWidth, h: window.innerHeight }
  rect.value = target()?.getBoundingClientRect() ?? null
  if (card.value) cardH.value = card.value.offsetHeight
}

function schedule(): void {
  if (frame === null) frame = requestAnimationFrame(measure)
}

async function show(): Promise<void> {
  await nextTick()
  const el = target()
  if (el) {
    const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches || document.documentElement.dataset.eco === 'true'
    el.scrollIntoView({ block: 'center', behavior: reduce ? 'auto' : 'smooth' })
  }
  measure()
  primary.value?.focus({ preventScroll: true })
}

function next(): void {
  if (last.value) close()
  else index.value++
}

function prev(): void {
  if (index.value > 0) index.value--
}

function close(): void {
  emit('close')
}

function onKey(e: KeyboardEvent): void {
  if (e.key === 'Escape') close()
  else if (e.key === 'ArrowRight') next()
  else if (e.key === 'ArrowLeft') prev()
  else if (e.key === 'Tab' && card.value) {
    // La carte garde le focus : on ne tabule pas dans la page grisée.
    const items = [...card.value.querySelectorAll<HTMLElement>('button')]
    const i = items.indexOf(document.activeElement as HTMLElement)
    const j = e.shiftKey ? (i <= 0 ? items.length - 1 : i - 1) : (i + 1) % items.length
    items[j]?.focus()
    e.preventDefault()
  }
}

function attach(): void {
  window.addEventListener('scroll', schedule, { passive: true, capture: true })
  window.addEventListener('resize', schedule, { passive: true })
  document.addEventListener('keydown', onKey)
}

function detach(): void {
  window.removeEventListener('scroll', schedule, { capture: true })
  window.removeEventListener('resize', schedule)
  document.removeEventListener('keydown', onKey)
  if (frame !== null) cancelAnimationFrame(frame)
  frame = null
}

watch(
  () => props.open,
  (o) => {
    if (o) {
      returnFocus = document.activeElement as HTMLElement | null
      index.value = 0
      attach()
      void show()
    } else {
      detach()
      returnFocus?.focus?.({ preventScroll: true })
      returnFocus = null
    }
  },
  { immediate: true },
)

watch(index, () => void show())

onUnmounted(detach)

const PAD = 8
const GAP = 16
const MARGIN = 12

/** Le halo, borné à l'écran (une grande carte peut dépasser). */
const halo = computed(() => {
  const r = rect.value
  if (!r) return null
  const { w, h } = viewport.value
  const top = Math.max(MARGIN, r.top - PAD)
  const left = Math.max(MARGIN, r.left - PAD)
  const bottom = Math.min(h - MARGIN, r.bottom + PAD)
  const right = Math.min(w - MARGIN, r.right + PAD)
  if (bottom <= top || right <= left) return null
  return { top, left, width: right - left, height: bottom - top }
})

/** Quatre panneaux sombres autour du halo (un contour géant n'est pas fiable partout). */
const shades = computed(() => {
  const hl = halo.value
  if (!hl) return []
  const px = (n: number) => `${n}px`
  return [
    { top: '0', left: '0', right: '0', height: px(hl.top) },
    { top: px(hl.top + hl.height), left: '0', right: '0', bottom: '0' },
    { top: px(hl.top), left: '0', width: px(hl.left), height: px(hl.height) },
    { top: px(hl.top), left: px(hl.left + hl.width), right: '0', height: px(hl.height) },
  ]
})

/** La carte : sous l'élément, sinon au-dessus, sinon en bas de l'écran. */
const cardStyle = computed(() => {
  const { w, h } = viewport.value
  const ch = cardH.value
  const hl = halo.value
  if (!hl) {
    const top = `${Math.max(MARGIN, (h - ch) / 2)}px`
    return w < 640 ? { top, left: `${MARGIN}px`, right: `${MARGIN}px` } : { top, left: `${(w - 380) / 2}px` }
  }
  if (w < 640) {
    // Téléphone : en haut ou en bas, du côté où l'élément n'est pas.
    const lower = hl.top + hl.height / 2 > h / 2
    return lower ? { top: `${MARGIN}px`, left: `${MARGIN}px`, right: `${MARGIN}px` } : { bottom: `${MARGIN}px`, left: `${MARGIN}px`, right: `${MARGIN}px` }
  }
  const width = 380
  const left = Math.min(Math.max(MARGIN, hl.left), w - width - MARGIN)
  if (hl.top + hl.height + GAP + ch <= h - MARGIN) return { top: `${hl.top + hl.height + GAP}px`, left: `${left}px` }
  if (hl.top - GAP - ch >= MARGIN) return { top: `${hl.top - GAP - ch}px`, left: `${left}px` }
  return { bottom: `${MARGIN * 2}px`, right: `${MARGIN * 2}px` }
})
</script>

<template>
  <Teleport to="body">
    <div v-if="open && step" class="tour">
      <!-- Capte les clics : la page ne réagit pas pendant la visite. -->
      <div class="catcher" :class="{ dim: !halo }" @click="primary?.focus()" />
      <div v-for="(sh, i) in shades" :key="i" class="shade" :style="sh" aria-hidden="true" />
      <div
        v-if="halo"
        class="halo"
        :style="{ top: `${halo.top}px`, left: `${halo.left}px`, width: `${halo.width}px`, height: `${halo.height}px` }"
        aria-hidden="true"
      />
      <section
        ref="card"
        class="tour-card"
        :style="cardStyle"
        role="dialog"
        aria-modal="true"
        aria-labelledby="tour-title"
        aria-describedby="tour-text"
      >
        <p class="tour-count">{{ index + 1 }} / {{ steps.length }}</p>
        <h2 id="tour-title" class="tour-title">{{ step.title }}</h2>
        <p id="tour-text" class="tour-text">{{ step.text }}</p>
        <div class="tour-actions">
          <button v-if="!last" type="button" class="skip" @click="close">Passer</button>
          <span class="spacer" />
          <button v-if="index > 0" type="button" class="btn" @click="prev">Retour</button>
          <button ref="primary" type="button" class="btn primary" @click="next">
            {{ last ? "C'est parti" : index === 0 ? 'Me guider' : 'Suivant' }}
          </button>
        </div>
      </section>
    </div>
  </Teleport>
</template>

<style scoped>
.tour {
  position: fixed;
  inset: 0;
  z-index: 100;
}

.catcher {
  position: absolute;
  inset: 0;
}

.catcher.dim {
  background: var(--scrim);
}

.shade {
  position: fixed;
  background: var(--scrim);
  pointer-events: none;
}

.halo {
  position: fixed;
  border: 2px solid var(--accent);
  border-radius: 12px;
  pointer-events: none;
}

.tour-card {
  position: fixed;
  width: 380px;
  max-width: calc(100vw - 24px);
  padding: 20px;
  background: var(--surface);
  border: 1px solid var(--hairline-2);
  border-radius: 16px;
  box-shadow: 0 12px 32px rgba(0, 0, 0, 0.18);
}

.tour-count {
  margin: 0;
  font-family: var(--mono);
  font-size: 13px;
  color: var(--muted);
}

.tour-title {
  margin: 4px 0 0;
  font-size: 18px;
  line-height: 24px;
  font-weight: 500;
}

.tour-text {
  margin: 8px 0 0;
  font-size: 15px;
  line-height: 22px;
  color: var(--text-2);
}

.tour-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 20px;
}

.spacer {
  flex: 1;
}

.skip {
  appearance: none;
  min-height: 44px;
  padding: 0 4px;
  border: 0;
  background: none;
  color: var(--text-2);
  font: inherit;
  font-size: 14px;
  text-decoration: underline;
  text-underline-offset: 3px;
  cursor: pointer;
}

@media (max-width: 640px) {
  .tour-card {
    width: auto;
    max-width: none;
  }
}
</style>
