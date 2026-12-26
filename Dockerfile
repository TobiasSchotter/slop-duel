# Multi-stage Dockerfile for slop-duel (Go + native libocgcore.a + React PWA)

FROM node:20-alpine AS web-builder
WORKDIR /app/web
COPY web/package.json web/package-lock.json* ./
RUN npm ci || npm install
COPY web/ ./
RUN npm run build

FROM ubuntu:24.04 AS go-builder
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential cmake pkg-config libsqlite3-dev golang-go ca-certificates \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY third_party/ocgcore ./third_party/ocgcore
COPY scripts/build-ocgcore.sh ./scripts/build-ocgcore.sh
RUN chmod +x ./scripts/build-ocgcore.sh && ./scripts/build-ocgcore.sh

COPY cmd ./cmd
COPY internal ./internal
RUN go build -tags fts5 -o /out/slop-duel ./cmd/server

FROM ubuntu:24.04
RUN apt-get update && apt-get install -y --no-install-recommends \
    libstdc++6 libsqlite3-0 ca-certificates \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=go-builder /out/slop-duel /app/slop-duel
COPY --from=web-builder /app/web/dist /app/web/dist

ENV PORT=8000
ENV CARDS_DB_PATH=/app/data/cards_i18n.db
ENV ART_CACHE_DIR=/app/data/art
ENV USER_DB_PATH=/app/data/user_decks.db
ENV SCRIPTS_DIR=/app/data/scripts
ENV WEB_DIST_DIR=/app/web/dist

EXPOSE 8000
CMD ["/app/slop-duel"]
