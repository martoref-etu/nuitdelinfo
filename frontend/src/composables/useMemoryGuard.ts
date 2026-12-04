import { computed, onMounted, onUnmounted, ref, watch, type Ref } from 'vue'

const ECO_STORAGE_KEY = 'namib:eco-mode'

function detectInitialEcoMode(): boolean {
  try {
    const saved = localStorage.getItem(ECO_STORAGE_KEY)
    if (saved === 'true') return true
    if (saved === 'false') return false
  } catch {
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

const LOW_BATTERY = 0.3
const batteryLow = ref(false)
const batteryLevel = ref<number | null>(null)
const lowPower = computed(() => ecoMode.value || batteryLow.value)

interface BatteryLike extends EventTarget {
  level: number
  charging: boolean
}

function watchBattery(): void {
  const getBattery = (navigator as Navigator & { getBattery?: () => Promise<BatteryLike> }).getBattery
  if (typeof getBattery !== 'function') return
  getBattery
    .call(navigator)
    .then((b) => {
      const update = () => {
        batteryLevel.value = b.level
        batteryLow.value = !b.charging && b.level <= LOW_BATTERY
      }
      update()
      b.addEventListener('levelchange', update)
      b.addEventListener('chargingchange', update)
    })
    .catch(() => {
    })
}

function applyEcoAttribute(enabled: boolean): void {
  if (typeof document !== 'undefined') {
    document.documentElement.dataset.eco = enabled ? 'true' : 'false'
  }
}

export function useEcoMode() {
  if (!ecoInitialized && typeof window !== 'undefined') {
    ecoInitialized = true
    ecoMode.value = detectInitialEcoMode()
    watch(lowPower, applyEcoAttribute, { immediate: true })
    watchBattery()
  }

  function setEcoMode(enabled: boolean): void {
    ecoMode.value = enabled
    try {
      localStorage.setItem(ECO_STORAGE_KEY, String(enabled))
    } catch {
    }
  }

  function toggleEcoMode(): void {
    setEcoMode(!ecoMode.value)
  }

  return {
    ecoMode,
    lowPower,
    batteryLow,
    batteryLevel,
    setEcoMode,
    toggleEcoMode,
  }
}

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
