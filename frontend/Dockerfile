# Image de développement du frontend (Vite + hot reload).
# En production le frontend n'a PAS de conteneur à lui : il est compilé
# puis embarqué dans le binaire Go (voir backend/Dockerfile).
FROM node:24-alpine

WORKDIR /app

COPY package.json package-lock.json ./
RUN npm ci

COPY . .

EXPOSE 5173
CMD ["npm", "run", "dev"]
