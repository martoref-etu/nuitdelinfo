import { shallowRef, type Ref } from 'vue'

function persistedFlag(key: string, initial: boolean, apply?: (v: boolean) => void) {
  let value = initial
  try {
    const saved = localStorage.getItem(key)
    if (saved === 'true') value = true
    if (saved === 'false') value = false
  } catch {
  }
  const flag = shallowRef(value)
  apply?.(value)

  function set(v: boolean): void {
    flag.value = v
    apply?.(v)
    try {
      localStorage.setItem(key, String(v))
    } catch {
    }
  }
  return { flag: flag as Readonly<Ref<boolean>>, set, toggle: () => set(!flag.value) }
}

function applyNight(on: boolean): void {
  document.documentElement.dataset.night = on ? 'true' : 'false'
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', on ? '#000000' : '#141414')
}

const night = persistedFlag('namib:night', false, applyNight)
const voice = persistedFlag('namib:voice', true)
const share = persistedFlag('namib:share-telemetry', false)

export const useNightMode = () => night
export const useVoicePref = () => voice
export const useSharePref = () => share
