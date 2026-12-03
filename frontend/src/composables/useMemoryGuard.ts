import { onMounted, onUnmounted, ref, watch, type Ref } from 'vue'

const ECO_STORAGE_KEY = 'namib:eco-mode'

function detectInitialEcoMode(): boolean {
  try {
    const saved = localStorage.getItem(ECO_STORAGE_KEY)
    if (saved === 'true') return true
    if (saved === 'false') return false
  } catch {
    // Stockage indisponible (navigation privée stricte)
  }

  const nav = navigator as Navigator & { deviceMemory?: number }
  const lowRamDevice = typeof nav.deviceMemory === 'number' && nav.deviceMemory <= 2
  const reducedMotion =
    typeof window !== 'undefined' &&
    window.matchMedia?.('(prefers-reduced-motion: reduce)').matches === true

  return lowRamDevice || reducedMotion
}

const ecoMode = ref<boolean>(false)
let ecoInitialized = false

function applyEcoAttribute(enabled: boolean): void {
  if (typeof document !== 'undefined') {
    document.documentElement.dataset.eco = enabled ? 'true' : 'false'
  }
}

/**
 * Mode "Ailes Légères" (basse consommation RAM/GPU/batterie).
 * Désactive animations, ombres coûteuses et réduit la fréquence de rafraîchissement.
 */
export function useEcoMode() {
  if (!ecoInitialized && typeof window !== 'undefined') {
    ecoInitialized = true
    ecoMode.value = detectInitialEcoMode()
    applyEcoAttribute(ecoMode.value)
  }

  function setEcoMode(enabled: boolean): void {
    ecoMode.value = enabled
    applyEcoAttribute(enabled)
    try {
      localStorage.setItem(ECO_STORAGE_KEY, String(enabled))
    } catch {
      // Ignore si stockage bloqué
    }
  }

  function toggleEcoMode(): void {
    setEcoMode(!ecoMode.value)
  }

  return {
    ecoMode,
    setEcoMode,
    toggleEcoMode,
  }
}

/**
 * Polling résistant aux fuites mémoire :
 * - Met automatiquement en pause lorsque l'onglet est caché (Page Visibility API).
 * - Nettoie le timer et les écouteurs dans onUnmounted.
 * - S'adapte dynamiquement si l'intervalle change (ex. activation du mode éco).
 */
export function useVisibilityAwareInterval(
  callback: () => void | Promise<void>,
  intervalMs: Ref<number>,
  immediate = true,
) {
  let timerId: number | null = null

  function clearTimer(): void {
    if (timerId !== null) {
      window.clearInterval(timerId)
      timerId = null
    }
  }

  function startTimer(): void {
    clearTimer()
    if (document.hidden) return
    timerId = window.setInterval(() => {
      void callback()
    }, intervalMs.value)
  }

  function onVisibilityChange(): void {
    if (document.hidden) {
      clearTimer()
    } else {
      void callback()
      startTimer()
    }
  }

  watch(intervalMs, () => {
    if (!document.hidden) {
      startTimer()
    }
  })

  onMounted(() => {
    document.addEventListener('visibilitychange', onVisibilityChange)
    if (immediate && !document.hidden) {
      void callback()
    }
    startTimer()
  })

  onUnmounted(() => {
    clearTimer()
    document.removeEventListener('visibilitychange', onVisibilityChange)
  })
}
