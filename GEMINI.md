# slop-duel — Project Memory

## Architecture
- **Stack:** Go 1.22+ backend (`cmd/server`) embedding `edo9300/ygopro-core` (`libocgcore.a` v11.0, C++ + Lua 5.4) via CGO + SQLite FTS5 (`-tags fts5`) + React 18 / TypeScript / Tailwind PWA (`web/`).
- **Data Layout (gitignored, generated locally):**
  - `third_party/ocgcore/` — `edo9300/ygopro-core` + Lua submodule; compiled via `scripts/build-ocgcore.sh` to `build/ocgcore/libocgcore.a`.
  - `data/scripts/` — `ProjectIgnis/CardScripts` (23,085 Lua card scripts).
  - `data/cdb/cards.cdb` — `ProjectIgnis/BabelCDB`.
  - `data/cards_i18n.db` — 15,203 cards (13,193 DE localized; 100% of curated decks in DE) + FTS5 index, built by `cmd/sync-cards` from all `cards.cdb`, `release-*.cdb`, and `prerelease-*.cdb`.
  - `data/art/` — rate-limited (`<= 9 req/s`) local disk cache for YGOPRODeck artwork (never hotlink).
  - `data/user_decks.db` — custom user decks (SQLite).
- **Key Packages:**
  - `internal/catalog`: in-memory nanosecond lookup for `ocgcore`, FTS5 multilingual search, local art cache.
  - `internal/ocgcore`: CGO bridge (`bridge.go`), v11.0 constants, binary message splitter & TLV location query parser.
  - `internal/decks`: 21 curated Starter / Iconic / Meta decks (incl. 2026 tournament `.ydk` lists; all IDs verified against `cards_i18n.db`), `.ydk` import/export, SQLite custom deck CRUD.
  - `internal/duel`: live duel `Session`, deterministic Fisher-Yates deck shuffle, smart `Chain: AUTO` (`shouldAutoPassChain`), `MSG_HINT` (`HINT_SELECTMSG`) prompt titles, `MSG_RETRY` rollback recovery, bilingual DE/EN duel log, byte-exact v11 prompt parser (incl. `MSG_ANNOUNCE_CARD` RPN opcodes & `MSG_ROCK_PAPER_SCISSORS`), persistent duel/turn activation stats, deterministic seed-replay Practice Undo & reload Auto-Resume (`seed` JSON string), and 37-duel automated regression stress suite (`stress_audit_test.go`).
  - `internal/ai`: 4-difficulty tactical Bot (`beginner`, `normal`, `advanced`, `pro`) handling all prompt types including subset-sum Synchro/Ritual solver and non-suicidal battle targeting.
  - `internal/coach`: optional OpenAI-compatible Hetzner Inference API coach (`zai-org/GLM-5.3-Flash`, `reasoning_effort: "low"`) with full Extra Deck awareness and cached `/api/coach/card-tldr` endpoint.
  - `web/`: React PWA with zero-scroll 3-column MR5 board, `Kurz (Punkte)` / `Originaltext` card reader (`psct.ts`) + on-demand `✨ KI-Kurz`, keyboard shortcuts, Web Audio BGM/SFX (`sound.ts`), attack/damage animations, and searchable `Regelbuch`.
- **Build & Test Conventions:**
  - Always pass `-tags fts5` to `go test` / `go build` / `go run`.
  - Deploy via `./scripts/deploy.sh` (decrypts `secrets.enc.env` via SOPS + PQ-age into `sudo docker compose up -d --build`).
  - Local preview & Docker Compose bind to `127.0.0.1:8002` (allowed by `nbg1` SSH `PermitOpen 8001–8004`).
  - Secrets follow SOPS/PQ-age rules: env vars only (`SITE_PASSCODE`, `LLM_API_KEY`, `LLM_BASE_URL`, `LLM_MODEL`), documented in `.env.example`.
