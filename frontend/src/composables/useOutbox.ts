import { shallowRef } from 'vue'
import { ApiError, api } from '@/api/client'

/**
 * Boîte d'envoi hors ligne : dans le désert, le réseau va et vient.
 *
 * Un envoi qui échoue faute de réseau (pas une erreur de l'API) est gardé dans
 * localStorage et renvoyé, dans l'ordre, dès que la liaison revient : SOS,
 * télémétrie, test de vigilance, check-list. La file est bornée (les plus
 * anciens points de télémétrie partent en premier), elle ne grossit jamais.
 */

export type OutboxKind = 'sos' | 'telemetry' | 'vigilance' | 'checklist'

interface Entry {
  id: string
  kind: OutboxKind
  method: 'POST' | 'PATCH'
  url: string
  body: unknown
  at: number
}

const KEY = 'namib:outbox'
const MAX_ENTRIES = 40
const RETRY_MS = 15_000

function load(): Entry[] {
  try {
    const raw = localStorage.getItem(KEY)
    const parsed: unknown = raw ? JSON.parse(raw) : []
    return Array.isArray(parsed) ? (parsed as Entry[]).slice(-MAX_ENTRIES) : []
  } catch {
    return []
  }
}

const queue = shallowRef<Entry[]>(load())
const online = shallowRef(typeof navigator === 'undefined' ? true : navigator.onLine)
let flushing = false
let retryTimer: number | null = null

function save(entries: Entry[]): void {
  queue.value = entries
  try {
    localStorage.setItem(KEY, JSON.stringify(entries))
  } catch {
    // Quota ou stockage bloqué : la file reste en mémoire.
  }
  scheduleRetry()
}

function scheduleRetry(): void {
  if (queue.value.length === 0) {
    if (retryTimer !== null) window.clearInterval(retryTimer)
    retryTimer = null
    return
  }
  if (retryTimer === null) {
    retryTimer = window.setInterval(() => {
      if (!document.hidden) void flush()
    }, RETRY_MS)
  }
}

function enqueue(e: Omit<Entry, 'id' | 'at'>): void {
  let next = [...queue.value, { ...e, id: Math.random().toString(36).slice(2), at: Date.now() }]
  if (next.length > MAX_ENTRIES) {
    // On sacrifie d'abord la télémétrie la plus ancienne, jamais un SOS.
    const i = next.findIndex((x) => x.kind === 'telemetry')
    next = i >= 0 ? next.filter((_, k) => k !== i) : next.slice(-MAX_ENTRIES)
  }
  save(next)
}

// Pas de réponse, ou passerelle sans serveur derrière (Traefik, proxy de dev) : c'est le réseau.
const isNetworkError = (e: unknown) =>
  e instanceof ApiError ? e.status >= 502 && e.status <= 504 : !(e instanceof DOMException)

async function call<T>(method: 'POST' | 'PATCH', url: string, body: unknown): Promise<T> {
  return method === 'POST' ? api.post<T>(url, body) : api.patch<T>(url, body)
}

async function flush(): Promise<void> {
  if (flushing || queue.value.length === 0) return
  flushing = true
  try {
    while (queue.value.length > 0) {
      const head = queue.value[0]!
      try {
        await call(head.method, head.url, head.body)
        online.value = true
      } catch (e) {
        if (isNetworkError(e)) {
          online.value = false
          return
        }
        // Refusé par l'API (explorateur supprimé, mission terminée…) : inutile d'insister.
      }
      save(queue.value.slice(1))
    }
  } finally {
    flushing = false
  }
}

if (typeof window !== 'undefined') {
  window.addEventListener('online', () => {
    online.value = true
    void flush()
  })
  window.addEventListener('offline', () => {
    online.value = false
  })
  scheduleRetry()
  if (queue.value.length) void flush()
}

/**
 * Envoie tout de suite si possible ; sinon met en file.
 * Renvoie `{ queued: true }` quand l'envoi attend le réseau. Les erreurs de
 * l'API (4xx, 5xx) remontent normalement.
 */
async function send<T>(
  kind: OutboxKind,
  method: 'POST' | 'PATCH',
  url: string,
  body: unknown,
): Promise<{ queued: false; data: T } | { queued: true }> {
  // File non vide : on garde l'ordre (un SOS ne doit pas doubler la position qui le précède).
  if (queue.value.length > 0) {
    enqueue({ kind, method, url, body })
    void flush()
    return { queued: true }
  }
  try {
    const data = await call<T>(method, url, body)
    online.value = true
    return { queued: false, data }
  } catch (e) {
    if (!isNetworkError(e)) throw e
    online.value = false
    enqueue({ kind, method, url, body })
    return { queued: true }
  }
}

export function useOutbox() {
  return { queue, online, send, flush }
}
