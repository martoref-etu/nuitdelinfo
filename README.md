# Nuit de l'Info

- `backend/` : API Go ([Goyave](https://goyave.dev)), qui embarque aussi le frontend compilé.
- `frontend/` : application Vue 3 + Vite.

En production il n'y a qu'un seul conteneur (image `scratch`, ~13 Mo) : le build Vite est intégré au binaire Go via `go:embed`. Pas de base de données : l'état tient en mémoire et est sauvegardé dans `/data/state.json`.

## Architecture du backend

- `internal/model` : types métier (explorateurs, missions, alertes, dangers, météo).
- `internal/service` : toute la logique métier, partagée par l'API REST et le futur serveur MCP.
  - check-lists générées selon la durée et la difficulté de la mission ;
  - vérifications automatiques avant départ (batterie, GPS, liaison, météo, vigilance) ;
  - surveillance en continu (silence radio, immobilité, chute, retard, batterie, orage, zone dangereuse) ;
  - météo Open-Meteo, avec une simulation déterministe quand il n'y a pas d'Internet.
- `http/controller` : contrôleurs Goyave (validation des entrées), `http/route` : déclaration des routes.

## API

| Méthode | Route | Rôle |
|---|---|---|
| GET | `/api/status` | Santé de l'API |
| GET | `/api/overview` | Vue d'ensemble du QG (explorateurs, missions en cours, alertes, dangers) |
| GET | `/api/events?explorerId=` | Flux temps réel (SSE) : `explorer`, `mission`, `alert`, `hazard`, `vigilance_request` |
| GET | `/api/weather?lat=&lon=` | Météo et risques (position du camp par défaut) |
| GET / POST | `/api/explorers` | Lister / créer un explorateur (`name`, `role`) |
| GET | `/api/explorers/{id}` | Un explorateur |
| GET | `/api/explorers/{id}/cockpit` | Tableau de bord complet : état, message principal, mission, météo, alertes, dangers proches, cap vers le camp |
| GET | `/api/explorers/{id}/history?limit=` | Derniers points de télémétrie |
| POST | `/api/explorers/{id}/telemetry` | Envoi du téléphone : `lat`, `lon`, `accuracy`, `altitude`, `battery`, `charging`, `activity` (`immobile`/`marche`/`course`), `heartRate`, `fall` |
| POST | `/api/explorers/{id}/vigilance` | Résultat d'un test de réaction : `reactionMs` ou `missed: true` |
| POST | `/api/explorers/{id}/sos` | SOS (`message` facultatif) |
| GET | `/api/templates`, `/api/templates/{id}` | Protocoles prédéfinis (sortie, maintenance, ronde, bilan de santé) |
| GET / POST | `/api/missions` | Lister (`?status=&explorerId=`) / planifier (`templateId`, `explorerId`, `durationMin`, `difficulty`, `title`, `plannedStart`) |
| GET | `/api/missions/{id}` | Une mission et sa check-list |
| GET | `/api/missions/{id}/readiness` | Peut-on partir ? Points bloquants et avertissements |
| PATCH | `/api/missions/{id}/checklist/{itemId}` | Cocher un élément (`done`, `note`) |
| POST | `/api/missions/{id}/start` | Démarrer (409 si points critiques ; `force` + `reason` pour passer outre, le QG est alerté) |
| POST | `/api/missions/{id}/complete` | Retour au camp |
| POST | `/api/missions/{id}/abort` | Annuler (`reason`) |
| GET / POST | `/api/alerts` | Lister (`?open=&explorerId=&limit=`) / message du QG (`severity`, `title`, `message`, `explorerId`) |
| POST | `/api/alerts/{id}/ack` | Acquitter une alerte (`by`) |
| GET / POST | `/api/hazards` | Dangers signalés (`type`, `lat`, `lon`, `radiusM`, `note`, `ttlMinutes`) |
| DELETE | `/api/hazards/{id}` | Supprimer un danger |

Tout le reste sert le frontend (fallback sur `index.html` pour vue-router).

## Déploiement

Le réseau Traefik doit exister (par défaut `proxy`). Variables (dans un `.env` à la racine si besoin) :

| Variable | Défaut |
|---|---|
| `DOMAIN` | `les-echapes.ndi-iut-valence.fr` |
| `TRAEFIK_NETWORK` | `proxy` |
| `TRAEFIK_ENTRYPOINT` | `websecure` |
| `TRAEFIK_CERTRESOLVER` | `letsencrypt` |
| `CAMP_LAT` / `CAMP_LON` | `44.9137` / `4.9155` (IUT de Valence) |
| `WEATHER_MODE` | `auto` (Open-Meteo puis simulation), `online` ou `offline` |
| `SEED_DEMO` | `true` (3 explorateurs de démo au premier démarrage) |

```sh
docker compose up -d --build
```

La CI GitLab (`.gitlab-ci.yml`) fait la même chose sur le runner taggé `nuitdelinfo` à chaque push sur `master`.

## Développement

```sh
# Backend
cd backend && go run .
# Frontend (proxy /api vers localhost:8080)
cd frontend && npm install && npm run dev
```

Ou avec Docker : `docker compose --profile dev up` (frontend sur http://localhost:5173).
