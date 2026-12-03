# Nuit de l'Info

- `backend/` : API Go ([Goyave](https://goyave.dev)), qui embarque aussi le frontend compilé.
- `frontend/` : application Vue 3 + Vite.

En production il n'y a qu'un seul conteneur (image `scratch`, ~10 Mo) : le build Vite est intégré au binaire Go via `go:embed`.

## Routes

- `GET /api/status` → `{"message":"OK"}`
- Tout le reste → fichiers du frontend (fallback sur `index.html` pour vue-router).

## Déploiement

Le réseau Traefik doit exister (par défaut `traefik`). Variables (dans un `.env` à la racine si besoin) :

| Variable | Défaut |
|---|---|
| `DOMAIN` | `les-echapes.ndi-iut-valence.fr` |
| `TRAEFIK_NETWORK` | `traefik` |
| `TRAEFIK_ENTRYPOINT` | `websecure` |
| `TRAEFIK_CERTRESOLVER` | `letsencrypt` |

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
