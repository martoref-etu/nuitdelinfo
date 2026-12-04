import { onUnmounted, shallowRef, watch, type Ref } from 'vue'

export interface TourStep {
  target?: string
  title: string
  text: string
}

const KEY = (name: string) => `namib:tour:${name}`

const available = shallowRef<string | null>(null)
const open = shallowRef(false)

function seen(name: string): boolean {
  try {
    return localStorage.getItem(KEY(name)) === 'done'
  } catch {
    return true
  }
}

export function useTourButton() {
  return { available, start: () => (open.value = available.value !== null) }
}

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
    }
  }

  onUnmounted(() => {
    if (available.value === name) available.value = null
    open.value = false
  })

  return { open, finish }
}
