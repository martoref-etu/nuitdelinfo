import { computed, onUnmounted, shallowRef } from 'vue'
import {
  RingBuffer,
  bytesToMB,
  readClientMemory,
  type ClientMemorySnapshot,
} from '@/utils/memory'
import { useEcoMode, useVisibilityAwareInterval } from '@/composables/useMemoryGuard'

export interface ServerMemoryMetrics {
  allocBytes: number
  heapInuseBytes: number
  sysBytes: number
  heapObjects: number
  numGC: number
  goroutines: number
  memLimitBytes: number
  budgetMB: number
  precompressedAssets: boolean
}

const HISTORY_CAPACITY = 24
const NORMAL_INTERVAL_MS = 4000
const ECO_INTERVAL_MS = 12000

export function useMemoryTelemetry() {
  const { lowPower: ecoMode } = useEcoMode()

  // shallowRef évite les Proxies réactifs profonds sur des objets de télémétrie remplacés en bloc.
  const server = shallowRef<ServerMemoryMetrics | null>(null)
  const client = shallowRef<ClientMemorySnapshot>(readClientMemory())
  const historyMB = shallowRef<number[]>([])
  const error = shallowRef<string | null>(null)

  const ring = new RingBuffer<number>(HISTORY_CAPACITY)
  let activeController: AbortController | null = null

  const pollIntervalMs = computed(() => (ecoMode.value ? ECO_INTERVAL_MS : NORMAL_INTERVAL_MS))

  async function sample(): Promise<void> {
    activeController?.abort()
    const controller = new AbortController()
    activeController = controller

    const clientSnap = readClientMemory()
    client.value = clientSnap

    try {
      const res = await fetch('/api/metrics/memory', {
        signal: controller.signal,
        cache: 'no-store',
      })
      if (!res.ok) throw new Error(`HTTP ${res.status}`)
      const data: ServerMemoryMetrics = await res.json()
      server.value = data
      error.value = null

      const combinedBytes = data.sysBytes + clientSnap.usedJSHeapBytes
      ring.push(Number(bytesToMB(combinedBytes).toFixed(2)))
      historyMB.value = ring.toArray()
    } catch (e) {
      if (e instanceof DOMException && e.name === 'AbortError') return
      error.value = e instanceof Error ? e.message : String(e)
    }
  }

  useVisibilityAwareInterval(sample, pollIntervalMs, true)

  onUnmounted(() => {
    activeController?.abort()
    activeController = null
    ring.clear()
  })

  const budgetMB = computed(() => server.value?.budgetMB ?? 300)

  const totalObservedBytes = computed(() => {
    const serverSys = server.value?.sysBytes ?? 0
    const clientHeap = client.value.usedJSHeapBytes
    return serverSys + clientHeap
  })

  const totalObservedMB = computed(() => bytesToMB(totalObservedBytes.value))

  const budgetPercent = computed(() =>
    Math.min(100, Number(((totalObservedMB.value / budgetMB.value) * 100).toFixed(1))),
  )

  const statusLevel = computed<'optimal' | 'warning' | 'critical'>(() => {
    if (totalObservedMB.value >= budgetMB.value * 0.85) return 'critical'
    if (totalObservedMB.value >= budgetMB.value * 0.5) return 'warning'
    return 'optimal'
  })

  return {
    server,
    client,
    historyMB,
    error,
    budgetMB,
    totalObservedBytes,
    totalObservedMB,
    budgetPercent,
    statusLevel,
    pollIntervalMs,
    refresh: sample,
  }
}
