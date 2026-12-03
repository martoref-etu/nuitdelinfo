/**
 * Accès à l'API REST. Chaque appel accepte un AbortSignal : les vues annulent
 * les requêtes en vol quand elles se démontent ou relancent un chargement.
 */

export class ApiError extends Error {
  constructor(
    public readonly status: number,
    message: string,
    public readonly details?: unknown,
  ) {
    super(message)
  }
}

export function isAbort(e: unknown): boolean {
  return e instanceof DOMException && e.name === 'AbortError'
}

export function errorMessage(e: unknown): string {
  return e instanceof Error ? e.message : String(e)
}

async function request<T>(method: string, url: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const res = await fetch(url, {
    method,
    signal,
    cache: 'no-store',
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (!res.ok) {
    let msg = `HTTP ${res.status}`
    let details: unknown
    try {
      const data: { error?: unknown; details?: unknown } = await res.json()
      if (typeof data.error === 'string') msg = data.error
      details = data.details
    } catch {
      // Corps vide ou non JSON : on garde le code HTTP.
    }
    throw new ApiError(res.status, msg, details)
  }
  return (await res.json()) as T
}

export const api = {
  get: <T>(url: string, signal?: AbortSignal) => request<T>('GET', url, undefined, signal),
  post: <T>(url: string, body: unknown = {}, signal?: AbortSignal) => request<T>('POST', url, body, signal),
  patch: <T>(url: string, body: unknown, signal?: AbortSignal) => request<T>('PATCH', url, body, signal),
}

export const enc = encodeURIComponent
