import { onUnmounted, shallowRef, watch, type Ref } from 'vue'

export interface TourStep {
  /** Valeur de l'attribut data-tour de l'élément à montrer (absent : carte centrée). */
  target?: string
  title: string
  text: string
}

const KEY = (name: string) => `namib:tour:${name}`

// L'écran qui propose une visite en ce moment, et si elle est ouverte.
// Partagé entre la vue (qui la déclare) et la barre du haut (qui la relance).
const available = shallowRef<string | null>(null)
const open = shallowRef(false)

function seen(name: string): boolean {
  try {
    return localStorage.getItem(KEY(name)) === 'done'
  } catch {
    return true // Stockage bloqué : on n'impose pas la visite à chaque chargement.
  }
}

/** Pour la barre du haut : « Visite guidée » n'apparaît que si l'écran en a une. */
export function useTourButton() {
  return { available, start: () => (open.value = available.value !== null) }
}

/**
 * Déclare la visite guidée d'un écran. Elle s'ouvre seule à la première
 * visite, dès que l'écran est prêt (`ready`), puis à la demande.
 */
export function useTour(name: string, ready: Ref<boolean>) {
  watch(
    ready,
    (r) => {
      available.value = r ? name : available.value === name ? null : available.value
      if (r && !seen(name)) open.value = true
    },
    { immediate: true },
  )

  function finish(): void {
    open.value = false
    try {
      localStorage.setItem(KEY(name), 'done')
    } catch {
      // Ignoré.
    }
  }

  onUnmounted(() => {
    if (available.value === name) available.value = null
    open.value = false
  })

  return { open, finish }
}
