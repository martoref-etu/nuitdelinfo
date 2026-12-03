/**
 * Utilitaires d'optimisation mémoire (Défi Red Bull — Prends tes ailes !).
 * Réutilisables par tous les modules du cockpit pour garantir une empreinte RAM bornée.
 */

/**
 * Buffer circulaire à capacité fixe : O(1) en écriture, mémoire strictement bornée.
 * Empêche toute croissance infinie des historiques (capteurs, logs, alertes, télémétrie).
 */
export class RingBuffer<T> {
  private readonly buffer: Array<T | undefined>
  private head = 0
  private count = 0

  constructor(public readonly capacity: number) {
    if (capacity <= 0) {
      throw new Error('RingBuffer capacity must be > 0')
    }
    this.buffer = new Array<T | undefined>(capacity)
  }

  push(item: T): void {
    this.buffer[this.head] = item
    this.head = (this.head + 1) % this.capacity
    if (this.count < this.capacity) {
      this.count++
    }
  }

  get size(): number {
    return this.count
  }

  toArray(): T[] {
    const result: T[] = []
    const start = (this.head - this.count + this.capacity) % this.capacity
    for (let i = 0; i < this.count; i++) {
      const value = this.buffer[(start + i) % this.capacity]
      if (value !== undefined) {
        result.push(value)
      }
    }
    return result
  }

  clear(): void {
    this.buffer.fill(undefined)
    this.head = 0
    this.count = 0
  }
}

export interface ClientMemorySnapshot {
  supported: boolean
  usedJSHeapBytes: number
  totalJSHeapBytes: number
  jsHeapLimitBytes: number
  deviceMemoryGB: number | null
  domNodes: number
}

interface PerformanceWithMemory extends Performance {
  memory?: {
    usedJSHeapSize: number
    totalJSHeapSize: number
    jsHeapSizeLimit: number
  }
}

interface NavigatorWithDeviceMemory extends Navigator {
  deviceMemory?: number
}

export function readClientMemory(): ClientMemorySnapshot {
  const perf = performance as PerformanceWithMemory
  const nav = navigator as NavigatorWithDeviceMemory
  const domNodes = document.getElementsByTagName('*').length
  const deviceMemoryGB = typeof nav.deviceMemory === 'number' ? nav.deviceMemory : null

  if (perf.memory) {
    return {
      supported: true,
      usedJSHeapBytes: perf.memory.usedJSHeapSize,
      totalJSHeapBytes: perf.memory.totalJSHeapSize,
      jsHeapLimitBytes: perf.memory.jsHeapSizeLimit,
      deviceMemoryGB,
      domNodes,
    }
  }

  return {
    supported: false,
    usedJSHeapBytes: 0,
    totalJSHeapBytes: 0,
    jsHeapLimitBytes: 0,
    deviceMemoryGB,
    domNodes,
  }
}

const BYTES_PER_MIB = 1024 * 1024

export function bytesToMB(bytes: number): number {
  return bytes / BYTES_PER_MIB
}

// Un seul format de nombre dans toute l'interface : décimales à la française.
export function formatNumber(value: number, decimals = 0): string {
  return value.toLocaleString('fr-FR', {
    minimumFractionDigits: decimals,
    maximumFractionDigits: decimals,
  })
}

export function formatMB(bytes: number, decimals = 1): string {
  return `${formatNumber(bytesToMB(bytes), decimals)} Mo`
}
