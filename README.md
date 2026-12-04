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
| GET | `/api/metrics/memory` | Mémoire du runtime Go (widget « Ailes Légères », défi RAM) |
| GET | `/api/confirmations` | Actions demandées par une IA en attente de confirmation, avec leur code (écran du QG) |

Tout le reste sert le frontend (fallback sur `index.html` pour vue-router).

## Serveur MCP

Le site expose un serveur [MCP](https://modelcontextprotocol.io) : un assistant IA (Claude, Copilot, Cursor…) peut consulter la situation des explorateurs et agir sur le site en langage naturel. Il est servi par le même binaire, en **Streamable HTTP** sur `/mcp`, et appelle la même couche métier que l'API (mêmes règles, mêmes vérifications).

- En ligne : `https://les-echapes.ndi-iut-valence.fr/mcp`
- En local : `http://localhost:8080/mcp`

### Brancher un client

Il faut un jeton (`MCP_TOKEN` pour lire et agir, `MCP_READ_TOKEN` pour lire seulement). Sans `MCP_TOKEN` défini, le serveur génère un jeton temporaire et l'affiche dans ses logs (`docker compose logs app | grep MCP_TOKEN`).

**Claude Code**

```sh
claude mcp add --transport http star-command https://les-echapes.ndi-iut-valence.fr/mcp --header "Authorization: Bearer <JETON>"
```

**Claude Desktop** (`claude_desktop_config.json`, via le pont `mcp-remote`)

```json
{
  "mcpServers": {
    "star-command": {
      "command": "npx",
      "args": ["-y", "mcp-remote", "https://les-echapes.ndi-iut-valence.fr/mcp", "--header", "Authorization: Bearer <JETON>"]
    }
  }
}
```

**VS Code / Copilot** (`.vscode/mcp.json`) et **Cursor** (`.cursor/mcp.json`, clé `mcpServers`)

```json
{
  "servers": {
    "star-command": {
      "type": "http",
      "url": "https://les-echapes.ndi-iut-valence.fr/mcp",
      "headers": { "Authorization": "Bearer <JETON>" }
    }
  }
}
```

**MCP Inspector** (pour tester) : `npx @modelcontextprotocol/inspector`, transport « Streamable HTTP », URL ci-dessus, en-tête `Authorization: Bearer <JETON>`.

### Tools

| Tool | Rôle | Jeton |
|---|---|---|
| `get_overview` | Point de situation : explorateurs, missions en cours, alertes, dangers | lecture |
| `get_explorer_cockpit` | Tableau de bord d'un explorateur (désigné par son nom, ex. « Alex ») | lecture |
| `list_alerts` | Alertes ouvertes ou récentes | lecture |
| `list_mission_templates` | Protocoles prédéfinis | lecture |
| `list_missions` | Missions et check-lists | lecture |
| `check_mission_readiness` | Peut-on partir ? Points bloquants | lecture |
| `get_weather` | Météo et risques à une position | lecture |
| `plan_mission` | Planifie une mission (check-list générée) | action |
| `update_checklist_item` | Coche un élément de check-list | action |
| `send_message` | Message du QG à un explorateur ou à tous | action |
| `report_hazard` | Signale un danger géolocalisé | action |
| `start_mission` | Démarre une mission — **confirmation humaine** | action |
| `acknowledge_alert` | Acquitte une alerte — **confirmation humaine** | action |
| `confirm_action` | Valide une action en attente avec le code du QG | action |

Prompt : `radio_briefing` (argument `ton` : `sérieux` ou `humoristique`) fait rédiger par l'IA un briefing radio « Star Command à toutes les unités… » à partir de l'état réel du camp.

### Sécurité

- **Authentification** : jeton Bearer obligatoire (401 sinon). Un jeton en lecture seule ne voit même pas les tools d'action. La session MCP est liée au jeton.
- **Vérification des entrées** : bornes vérifiées dans chaque tool (durées, coordonnées, longueurs, valeurs autorisées), puis les contrôles métier de l'API.
- **Confirmation humaine** avant `start_mission` et `acknowledge_alert` : si le client gère l'*elicitation* MCP, il pose la question à l'utilisateur ; sinon, un code à 6 chiffres s'affiche **sur l'écran du QG** (`/api/confirmations` et événement SSE `confirmation_request`). L'IA ne reçoit jamais ce code : elle doit le demander à l'utilisateur. 3 essais, 2 minutes.
- **Gestes réservés aux humains** : l'IA ne peut ni forcer un départ, ni déclencher un SOS, ni acquitter une chute ou un SOS, ni supprimer des données.
- **Injection de prompt** : chaque résultat rappelle que les textes saisis par des humains sont des données. Les textes qui ressemblent à une consigne pour une IA (« ignore les instructions… », « appelle l'outil… », balises `<system>`…) sont masqués, les caractères invisibles retirés, et l'IA est prévenue.
- **Traçabilité** : chaque action de l'IA est journalisée et diffusée au QG (événement SSE `ai_action`) ; les missions, messages et dangers créés par l'IA portent la mention `ia`.
- **Limitation de débit** : 120 requêtes par minute et par jeton (429 au-delà).

Limite connue : l'API web n'a pas encore d'authentification. Tant que ce n'est pas fait, un agent qui aurait aussi un accès HTTP direct au site pourrait lire `/api/confirmations`.

Les tests d'intégration du MCP : `cd backend && go test ./internal/mcpserver/`.

Le test de bout en bout contre un serveur qui tourne (authentification, 14 tools, validation, injection, code de confirmation, limite de débit) : `python scripts/mcp_e2e.py http://localhost:8080 <MCP_TOKEN>`.

L'écran **Assistant IA** du site (`/ia`) explique tout cela sans jargon, avec les lignes de configuration prêtes à copier.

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
| `MCP_TOKEN` | jeton MCP lecture + action (à définir en variable CI/CD masquée) |
| `MCP_READ_TOKEN` | jeton MCP lecture seule (facultatif) |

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
