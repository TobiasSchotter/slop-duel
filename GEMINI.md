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
  - `internal/decks`: 22 curated Starter / Iconic / Meta decks (incl. Giuseppe Mincione Toon Meta & Julián Jiménez Elfnote Ars Magna; all IDs verified 100% DE in `cards_i18n.db`), `.ydk` import/export, SQLite custom deck CRUD.
  - `internal/duel`: live duel `Session` supporting both Solo-vs-Bot and 2-Human PvP (`SnapshotFor(viewer)` with zero-leak hidden-info masking & perspective flipping, per-player `chainModes`), deterministic Fisher-Yates deck shuffle, smart `Chain: AUTO` (`shouldAutoPassChain` + `shouldAutoPassEffectYN` for *Perfekte Toon-Welt*), `MSG_HINT` (`HINT_SELECTMSG`) prompt titles, `MSG_RETRY` rollback recovery, bilingual DE/EN duel log, byte-exact v11 prompt parser, persistent duel/turn activation stats, deterministic seed-replay Practice Undo & reload Auto-Resume, and automated regression suites (`stress_audit_test.go`, `pvp_test.go`).
  - `internal/pvp`: thread-safe 1v1 PvP Room Manager supporting Single (Bo1) and **Best-of-3 (Bo3)** series (loser-goes-first rule, between-games deck swapping, 6-char room codes, HMAC invite links with scoped guest cookie `slop_duel_guest`, per-turn clock + timeout, seamless WS reconnect).
  - `internal/accounts`: optional SQLite user accounts (`data/users.db`, `bcrypt` + Google OAuth 2.0 / OIDC), SHA-256 `HttpOnly` sessions, automatic Solo & PvP match history, deck winrates, streaks, K=24 PvP Elo, leaderboard, and cloud-synced favorite decks (Guest/non-login mode remains 100% open).
  - `internal/ai`: 4-difficulty tactical Bot (`beginner`, `normal`, `advanced`, `pro`) handling all prompt types including subset-sum Synchro/Ritual solver and non-suicidal battle targeting.
  - `internal/coach`: optional OpenAI-compatible Hetzner Inference API coach (`zai-org/GLM-5.3-Flash`, `reasoning_effort: "low"` + automatic `none` retry fallback) with full Extra Deck awareness and cached `/api/coach/card-tldr` endpoint.
  - `web/`: Installable React PWA (`manifest.json`, supersampled PNG/maskable icons, auth-safe `sw.js`, `InstallPwaButton`, S26 Ultra touch/safe-area CSS) with Solo + PvP Lobby (`PvPRoomPanel`), Favorites & Deck Preview modal, Master-Duel-style High-Rarity Foil shaders (`rarityData.ts`), zero-scroll 3-column MR5 board, `Kurz (Punkte)` / `Originaltext` card reader (`psct.ts`) + on-demand `✨ KI-Kurz`, full keyboard shortcuts (`1–9`/`Enter`/`Esc`), Web Audio BGM/SFX (`sound.ts`), attack/damage animations, and searchable `Regelbuch`.
- **Build & Test Conventions:**
  - Always pass `-tags fts5` to `go test` / `go build` / `go run`.
  - Deploy via `./scripts/deploy.sh` (decrypts `secrets.enc.env` via SOPS + PQ-age into `sudo docker compose up -d --build`).
  - Local preview & Docker Compose bind to `127.0.0.1:8002` (allowed by `nbg1` SSH `PermitOpen 8001–8004`).
  - Secrets follow SOPS/PQ-age rules: env vars only (`SITE_PASSCODE`, `LLM_API_KEY`, `LLM_BASE_URL`, `LLM_MODEL`), documented in `.env.example`.
