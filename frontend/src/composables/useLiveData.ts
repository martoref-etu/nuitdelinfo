import { computed, onMounted, onUnmounted, shallowRef, watch } from 'vue'
import { api, errorMessage, isAbort } from '@/api/client'
import type { StreamEvent } from '@/api/types'
import { useEcoMode, useVisibilityAwareInterval } from '@/composables/useMemoryGuard'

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
  stream: () => string | null
  onEvent?: (e: StreamEvent) => boolean | void
}

const REFRESH_DEBOUNCE_MS = 400
const POLL_MS = 30_000
const ECO_POLL_MS = 60_000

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
