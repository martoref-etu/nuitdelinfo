# Contexte de build : la racine du dépôt (voir docker-compose.yml).

# 1. Build du frontend Vue
FROM node:24-alpine AS frontend
WORKDIR /app
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

# 2. Build du binaire Go, avec le frontend embarqué
FROM golang:1.26-alpine AS backend
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=frontend /app/dist ./dist
# Pré-compression gzip des assets texte pour éviter toute allocation CPU/RAM à la volée.
RUN find ./dist -type f \( -name '*.js' -o -name '*.css' -o -name '*.html' -o -name '*.svg' -o -name '*.json' \) -exec sh -c 'for f; do gzip -9 -c "$f" > "$f.gz" && [ "$(wc -c < "$f.gz")" -lt "$(wc -c < "$f")" ] || rm -f "$f.gz"; done' _ {} +
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /server .

# 3. Image finale minimale : uniquement le binaire
FROM scratch
COPY --from=backend /server /server
EXPOSE 8080
USER 65534:65534
ENTRYPOINT ["/server"]
