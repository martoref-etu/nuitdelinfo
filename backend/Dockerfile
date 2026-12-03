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
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /server .

# 3. Image finale minimale : uniquement le binaire
FROM scratch
COPY --from=backend /server /server
EXPOSE 8080
USER 65534:65534
ENTRYPOINT ["/server"]
