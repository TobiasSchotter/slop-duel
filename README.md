# SLOP-DUEL — Yu-Gi-Oh! Master Rule 5 Simulator & Lern-App

Privater, vollwertiger **Yu-Gi-Oh!** Simulator, Deck-Builder (14.800+ Karten) und interaktives Regelbuch — optimiert auf **Deutsch** (mit DE/EN-Umschalter), gebaut für **MacBook** und **Samsung Galaxy S26 Ultra (PWA)**.

## Architektur
- **Rules Engine:** Offizielles `edo9300/ygopro-core` (`libocgcore` v11.0, C++/Lua) + `ProjectIgnis/CardScripts` (23.000+ offizielle Kartenskripte) — statisch eingebettet via CGO in eine einzige Go-Binary.
- **Kartendatenbank (`data/cards_i18n.db`):** 14.808 Karten (davon 12.034 mit offiziellem deutschen Namen & Effekttext via YGOPRODeck v7, englischer Fallback) + SQLite FTS5 Volltextsuche + lokalem Artwork-Cache (`data/art/`, kein Hotlinking).
- **Bot-Gegner (`internal/ai`):** 4 Schwierigkeitsgrade (`beginner`, `normal`, `advanced`, `pro`), wählbares Bot-Deck, regulierbares Tempo (`Lernmodus`, `Normal`, `Schnell`), Pause/Einzelschritt und deterministisches **Übungs-Undo** (Seed-Replay).
- **Optionaler KI-Coach (`internal/coach`):** OpenAI-kompatible Anbindung (Hetzner Inference) für Erklärungen und Zugtipps.
- **Frontend (`web/`):** React + TypeScript + Tailwind PWA mit PSCT-Keyword-Tooltips, leuchtenden legalen Zügen, visueller Ketten-Anzeige und jederzeit im Duell aufrufbarem **Regelbuch**.

## Lokaler Start (ohne Docker)
```bash
./scripts/build-ocgcore.sh
go run -tags fts5 ./cmd/sync-cards
cd web && npm install && npm run build && cd ..
go build -tags fts5 -o build/slop-duel ./cmd/server
PORT=8002 BIND_HOST=127.0.0.1 ./build/slop-duel
```

## Tests
```bash
go test -v -tags fts5 ./...
```

## Hinweis zu Lizenzen & Privater Nutzung
`ocgcore` steht unter **AGPL-3.0-or-later**. Dieses Projekt ist ausschließlich für den privaten Lern- und Spielgebrauch gedacht (`noindex, nofollow`, optionaler `/unlock`-Zugangsschutz über `SITE_PASSCODE`).
