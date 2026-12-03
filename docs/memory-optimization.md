# Optimisation mémoire — Défi Red Bull « Prends tes ailes ! »

Objectif : garantir que **l'ensemble de l'application (serveur + navigateur)** reste très largement sous la limite de **300 Mo de RAM**, tout en servant le thème principal (**Cockpit numérique embarqué pour explorateur en conditions extrêmes**).

## Techniques mises en œuvre

### 1. Backend Go & conteneur (`backend/main.go`, `backend/Dockerfile`, `docker-compose.yml`)
- **Conteneur minimal `FROM scratch`** : un seul binaire statique compilé (`-trimpath -ldflags="-s -w"`), sans OS ni runtime interprété, bridé à **`mem_limit: 64m`**.
- **Pilotage du runtime Go** : `GOMEMLIMIT=48MiB` et `GOGC=50` (aussi appliqués par défaut via `runtime/debug` en local) pour limiter la rétention du tas Go.
- **Pré-compression gzip au build (`go:embed`)** : les fichiers `.js`, `.css`, `.html`, `.svg`, `.json` sont compressés en `.gz` dans le `Dockerfile` et servis directement en streaming (`io.Copy`) depuis la mémoire en lecture seule du binaire → **zéro allocation de buffer gzip par requête**.
- **Cache HTTP immuable** : `Cache-Control: public, max-age=31536000, immutable` sur `/assets/*` pour éviter les re-téléchargements et le re-parsing navigateur.
- **Télémétrie temps réel légère** : `GET /api/metrics/memory` expose `runtime.MemStats` sans dépendance externe.

### 2. Frontend Vue 3 & Vite (`frontend/`)
- **Zéro dépendance superflue** : aucune librairie UI, de graphiques ou de polices externes (CSS natif, police système, sparkline en SVG pur).
- **Build production épuré** (`frontend/vite.config.ts`) : `vite-plugin-vue-devtools` désactivé en production, `target: 'es2022'`, `sourcemap: false`, `cssCodeSplit: true`.
- **Code-splitting à la demande (`defineAsyncComponent`)** : le panneau détaillé `MemoryAuditDetails.vue` est chargé dans un chunk séparé uniquement lorsque l'explorateur l'ouvre.
- **Structures de données bornées (`frontend/src/utils/memory.ts`)** : classe réutilisable `RingBuffer<T>` (O(1), capacité fixe) pour empêcher les tableaux de capteurs/logs de croître sans limite sur une mission de 121 jours.
- **Réactivité légère** : utilisation de `shallowRef` pour la télémétrie (évite les Proxies profonds Vue).
- **Zéro fuite mémoire (`frontend/src/composables/useMemoryGuard.ts`)** :
  - `useVisibilityAwareInterval` met automatiquement les pollings en pause quand l'onglet est caché (Page Visibility API) et nettoie timers/listeners dans `onUnmounted`.
  - `AbortController` sur tous les `fetch` pour annuler les requêtes en vol.
- **Vues chargées à la demande (vue-router)** : QG, téléphone de l'explorateur et écran mémoire sont trois chunks séparés ; le test de vigilance est un `defineAsyncComponent`. Le téléphone ne télécharge jamais le QG.
- **Temps réel sobre (`frontend/src/composables/useLiveData.ts`)** : un seul `EventSource` par vue, fermé quand l'onglet est caché puis rouvert avec un rechargement ; les événements déclenchent un rechargement regroupé (400 ms) avec `AbortController`, et un filet de sécurité à 30 s (60 s en mode éco). Le journal des actions IA du QG est un `RingBuffer` de 8 entrées.
- **Carte tactique sans tuiles** : relief stylisé calculé une fois par carrés marchants (un `<path>` par courbe de niveau), traces tirées de `/history` (80 points, au plus toutes les 8 s). Pas de Leaflet ni d'images.
- **Hors ligne d'abord** : `public/sw.js` écrit à la main, caches bornés (40 assets, 12 réponses d'API) ; boîte d'envoi `useOutbox` bornée à 40 envois dans `localStorage` (la télémétrie la plus ancienne part en premier, jamais un SOS).
- **Mode « Ailes Légères » (`data-eco="true"`)** : désactive animations, transitions, ombres et filtres GPU, et réduit la fréquence de polling (12 s au lieu de 4 s). Activé automatiquement sur appareils à faible RAM (`deviceMemory <= 2 Go`) ou `prefers-reduced-motion`.

## Règles pour l'équipe tout au long de la nuit
1. Pour tout historique/flux capteurs (météo, santé, alertes robots), utiliser `RingBuffer` de `src/utils/memory.ts`.
2. Pour tout polling/timer, utiliser `useVisibilityAwareInterval` de `src/composables/useMemoryGuard.ts` et annuler les `fetch` avec `AbortController`.
3. Charger les vues/panneaux secondaires avec `defineAsyncComponent`.
4. Éviter les grosses dépendances npm et compresser les médias (privilégier SVG / WebP léger).
