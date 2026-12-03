import { shallowRef, type Ref } from 'vue'

/** Booléen gardé dans localStorage, partagé par toute l'application. */
function persistedFlag(key: string, initial: boolean, apply?: (v: boolean) => void) {
  let value = initial
  try {
    const saved = localStorage.getItem(key)
    if (saved === 'true') value = true
    if (saved === 'false') value = false
  } catch {
    // Stockage bloqué : valeur par défaut.
  }
  const flag = shallowRef(value)
  apply?.(value)

  function set(v: boolean): void {
    flag.value = v
    apply?.(v)
    try {
      localStorage.setItem(key, String(v))
    } catch {
      // Ignoré.
    }
  }
  return { flag: flag as Readonly<Ref<boolean>>, set, toggle: () => set(!flag.value) }
}

function applyNight(on: boolean): void {
  document.documentElement.dataset.night = on ? 'true' : 'false'
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', on ? '#000000' : '#141414')
}

// Lampe rouge : préserve la vision de nuit (comme les frontales des explorateurs et des astronomes).
const night = persistedFlag('namib:night', false, applyNight)
// Lecture des alertes à voix haute.
const voice = persistedFlag('namib:voice', true)
// Partage de la position et de l'état du téléphone.
const share = persistedFlag('namib:share-telemetry', false)

export const useNightMode = () => night
export const useVoicePref = () => voice
export const useSharePref = () => share
