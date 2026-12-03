// Service worker du cockpit : l'application s'ouvre et affiche le dernier état
// connu même sans réseau. Écrit à la main (pas de Workbox) pour rester minuscule.
//
// - Pages : réseau d'abord, sinon la coquille index.html en cache.
// - /assets/* (noms hachés, immuables) : cache d'abord.
// - Tableau de bord, missions, explorateurs : réseau d'abord, sinon dernière réponse.
// - Flux SSE, écritures et MCP : jamais interceptés (la boîte d'envoi de l'app s'en charge).
// Chaque cache est borné : il ne grossit pas au fil des déploiements.

const VERSION = 'namib-v1'
const SHELL = `${VERSION}-shell`
const ASSETS = `${VERSION}-assets`
const API = `${VERSION}-api`
const MAX_ASSETS = 40
const MAX_API = 12

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches
      .open(SHELL)
      .then((c) => c.addAll(['/', '/favicon.ico']))
      .catch(() => undefined)
      .then(() => self.skipWaiting()),
  )
})

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.filter((k) => !k.startsWith(VERSION)).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  )
})

async function trim(name, max) {
  const cache = await caches.open(name)
  const keys = await cache.keys()
  for (let i = 0; i < keys.length - max; i++) await cache.delete(keys[i])
}

async function networkFirst(request, cacheName, max, fallbackUrl) {
  try {
    const response = await fetch(request)
    if (response.ok) {
      const copy = response.clone()
      caches
        .open(cacheName)
        .then((c) => c.put(fallbackUrl ?? request, copy))
        .then(() => trim(cacheName, max))
    }
    return response
  } catch (err) {
    const cached = await caches.match(fallbackUrl ?? request)
    if (cached) return cached
    throw err
  }
}

async function cacheFirst(request) {
  const cached = await caches.match(request)
  if (cached) return cached
  const response = await fetch(request)
  if (response.ok) {
    const copy = response.clone()
    caches
      .open(ASSETS)
      .then((c) => c.put(request, copy))
      .then(() => trim(ASSETS, MAX_ASSETS))
  }
  return response
}

const CACHED_API = [/^\/api\/explorers\/[^/]+\/cockpit$/, /^\/api\/explorers$/, /^\/api\/missions/, /^\/api\/overview$/]

self.addEventListener('fetch', (event) => {
  const { request } = event
  if (request.method !== 'GET') return
  const url = new URL(request.url)
  if (url.origin !== self.location.origin) return

  if (request.mode === 'navigate') {
    event.respondWith(networkFirst(request, SHELL, 2, '/'))
    return
  }
  if (url.pathname.startsWith('/assets/')) {
    event.respondWith(cacheFirst(request))
    return
  }
  if (CACHED_API.some((re) => re.test(url.pathname))) {
    event.respondWith(networkFirst(request, API, MAX_API))
  }
  // Tout le reste (SSE /api/events, /mcp, métriques…) passe directement.
})
