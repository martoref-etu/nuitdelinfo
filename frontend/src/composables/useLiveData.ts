import { computed, onMounted, onUnmounted, shallowRef, watch } from 'vue'
import { api, errorMessage, isAbort } from '@/api/client'
import type { StreamEvent } from '@/api/types'
import { useEcoMode, useVisibilityAwareInterval } from '@/composables/useMemoryGuard'

/** Types d'événements diffusés par /api/events. */
export const EVENT_TYPES = [
  'explorer',
  'mission',
  'alert',
  'hazard',
  'vigilance_request',
  'confirmation_request',
  'ai_action',
] as const

interface LiveOptions {
  /** URL du flux SSE (null = pas de flux). */
  stream: () => string | null
  /**
   * Appelé pour chaque événement. Renvoyer false évite de recharger la
   * ressource (l'événement a été traité sur place).
   */
  onEvent?: (e: StreamEvent) => boolean | void
}

const REFRESH_DEBOUNCE_MS = 400
// Filet de sécurité : les durées restantes avancent même sans événement.
const POLL_MS = 30_000
const ECO_POLL_MS = 60_000

/**
 * Une ressource JSON tenue à jour par le flux temps réel.
 *
 * - Un seul fetch en vol (AbortController), rechargements regroupés.
 * - Le flux SSE est fermé quand l'onglet est caché et rouvert au retour,
 *   suivi d'un rechargement : pas de connexion ni de file d'attente inutiles.
 * - shallowRef : l'objet est remplacé en bloc, pas de Proxies profonds.
 */
export function useLiveData<T>(url: () => string | null, options: LiveOptions) {
  const { lowPower: ecoMode } = useEcoMode()
  const data = shallowRef<T | null>(null)
  const error = shallowRef<string | null>(null)
  const connected = shallowRef(false)

  let controller: AbortController | null = null
  let source: EventSource | null = null
  let debounceId: number | null = null

  async function refresh(): Promise<void> {
    const target = url()
    if (!target) return
    controller?.abort()
    const c = new AbortController()
    controller = c
    try {
      data.value = await api.get<T>(target, c.signal)
      error.value = null
    } catch (e) {
      if (isAbort(e)) return
      error.value = errorMessage(e)
    } finally {
      if (controller === c) controller = null
    }
  }

  function scheduleRefresh(): void {
    if (debounceId !== null) window.clearTimeout(debounceId)
    debounceId = window.setTimeout(() => {
      debounceId = null
      void refresh()
    }, REFRESH_DEBOUNCE_MS)
  }

  function handle(raw: MessageEvent<string>): void {
    let e: StreamEvent
    try {
      e = JSON.parse(raw.data) as StreamEvent
    } catch {
      return
    }
    if (options.onEvent?.(e) === false) return
    scheduleRefresh()
  }

  function closeStream(): void {
    if (!source) return
    for (const t of EVENT_TYPES) source.removeEventListener(t, handle)
    source.close()
    source = null
    connected.value = false
  }

  function openStream(): void {
    closeStream()
    const target = options.stream()
    if (!target || document.hidden) return
    const s = new EventSource(target)
    source = s
    for (const t of EVENT_TYPES) s.addEventListener(t, handle)
    s.onopen = () => {
      connected.value = true
    }
    s.onerror = () => {
      // EventSource se reconnecte seul (retry: 3000 côté serveur).
      connected.value = false
    }
  }

  function onVisibility(): void {
    if (document.hidden) {
      closeStream()
    } else {
      openStream()
    }
  }

  useVisibilityAwareInterval(
    refresh,
    computed(() => (ecoMode.value ? ECO_POLL_MS : POLL_MS)),
    true,
  )

  watch(url, () => {
    data.value = null
    error.value = null
    void refresh()
    openStream()
  })

  onMounted(() => {
    document.addEventListener('visibilitychange', onVisibility)
    openStream()
  })

  onUnmounted(() => {
    document.removeEventListener('visibilitychange', onVisibility)
    closeStream()
    controller?.abort()
    controller = null
    if (debounceId !== null) window.clearTimeout(debounceId)
  })

  return { data, error, connected, refresh }
}
