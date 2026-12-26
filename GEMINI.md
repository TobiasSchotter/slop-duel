# slop-duel — Project Memory

## Architecture
- **Stack:** Go 1.22+ backend (`cmd/server`) embedding `edo9300/ygopro-core` (`libocgcore.a` v11.0, C++ + Lua 5.4) via CGO + SQLite FTS5 (`-tags fts5`) + React 18 / TypeScript / Tailwind PWA (`web/`).
- **Data Layout (gitignored, generated locally):**
  - `third_party/ocgcore/` — `edo9300/ygopro-core` + Lua submodule; compiled via `scripts/build-ocgcore.sh` to `build/ocgcore/libocgcore.a`.
  - `data/scripts/` — `ProjectIgnis/CardScripts` (23,085 Lua card scripts).
  - `data/cdb/cards.cdb` — `ProjectIgnis/BabelCDB`.
  - `data/cards_i18n.db` — 14,808 cards (12,034 DE localized via YGOPRODeck v7) + FTS5 index, built by `cmd/sync-cards`.
  - `data/art/` — rate-limited (`<= 9 req/s`) local disk cache for YGOPRODeck artwork (never hotlink).
  - `data/user_decks.db` — custom user decks (SQLite).
- **Key Packages:**
  - `internal/catalog`: in-memory nanosecond lookup for `ocgcore`, FTS5 multilingual search, local art cache.
  - `internal/ocgcore`: CGO bridge (`bridge.go`), v11.0 constants, binary message splitter & TLV location query parser.
  - `internal/decks`: 16 curated Starter / Iconic / Meta decks (all IDs verified against `cards_i18n.db`), `.ydk` import/export, SQLite custom deck CRUD.
  - `internal/duel`: live duel `Session`, bilingual DE/EN duel log, v11 prompt parser, deterministic seed-replay Practice Undo.
  - `internal/ai`: 4-difficulty tactical Bot (`beginner`, `normal`, `advanced`, `pro`) handling all prompt types including subset-sum Synchro/Ritual solver.
  - `internal/coach`: optional OpenAI-compatible Hetzner Inference API coach (`LLM_API_KEY`).
- **Build & Test Conventions:**
  - Always pass `-tags fts5` to `go test` / `go build` / `go run`.
  - Local preview & Docker Compose bind to `127.0.0.1:8002` (allowed by `nbg1` SSH `PermitOpen 8001–8004`).
  - Secrets follow SOPS/PQ-age rules: env vars only (`SITE_PASSCODE`, `LLM_API_KEY`, `LLM_BASE_URL`, `LLM_MODEL`), documented in `.env.example`.
