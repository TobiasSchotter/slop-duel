# Third-Party Notices & Attributions

This project (**YGO-DUEL** / `slop-duel`) is licensed under the **GNU Affero General Public License v3.0 or later (AGPL-3.0-or-later)** (see [LICENSE](./LICENSE)) and incorporates or relies on the following open-source projects, data sources, and libraries:

---

## Core Duel Engine & Card Scripts

### 1. edo9300/ygopro-core (`third_party/ocgcore`)
- **License:** GNU Affero General Public License v3.0 or later (`AGPL-3.0-or-later`)
- **Copyright:** Copyright (C) 2019–2026 Edoardo Lolletti (`edo9300`) and contributors
- **Repository:** https://github.com/edo9300/ygopro-core
- **Notice:** Embedded as the C++ duel rules engine (`libocgcore`) via CGo. Full license text is provided in [LICENSE](./LICENSE) and `third_party/ocgcore/COPYING`.

### 2. Fluorohydride/ygopro-core
- **License:** MIT License
- **Copyright:** Copyright (c) 2015 Argon Sun (`Fluorohydride`), lead maintainers DailyShana and mercury233
- **Repository:** https://github.com/Fluorohydride/ygopro-core
- **Notice:** Upstream predecessor of `edo9300/ygopro-core`.

### 3. Lua 5.4
- **License:** MIT License
- **Copyright:** Copyright © 1994–2024 Lua.org, PUC-Rio
- **Website:** https://www.lua.org/license.html
- **Notice:** Embedded Lua scripting runtime compiled with `ocgcore` to execute card effect scripts.

### 4. ProjectIgnis/CardScripts
- **License:** GNU Affero General Public License v3.0 or later (`AGPL-3.0-or-later`)
- **Repository:** https://github.com/ProjectIgnis/CardScripts
- **Notice:** Community-maintained Lua card effect scripts loaded at runtime by `ocgcore`.

---

## Card Databases & Artwork

### 5. ProjectIgnis/BabelCDB & BabelCDB-Deutsch
- **Contributors:** ProjectIgnis / EDOPro BabelCDB and BabelCDB-Deutsch community contributors
- **Repositories:**
  - https://github.com/ProjectIgnis/BabelCDB
  - https://github.com/ProjectIgnis/BabelCDB-Deutsch
- **Notice:** Bilingual (German/English) card metadata, effect strings, and system UI strings (`strings.conf`) used to build the local card catalog database.

### 6. YGOPRODeck API
- **Website:** https://ygoprodeck.com / https://ygoprodeck.com/api-guide/
- **Notice:** Used to supplement card metadata (archetypes, frame types) and to fetch card artwork into a rate-limited local disk cache (no direct browser hotlinking).

---

## Go Backend Dependencies (`go.mod`)

| Package | License |
| --- | --- |
| `github.com/mattn/go-sqlite3` | MIT License |
| `github.com/gorilla/websocket` | BSD-2-Clause License |
| `golang.org/x/crypto` | BSD-3-Clause License |

---

## Frontend / Web Dependencies (`web/package.json`)

| Package | License |
| --- | --- |
| `react`, `react-dom` | MIT License |
| `lucide-react` | ISC License |
| `vite`, `@vitejs/plugin-react` | MIT License |
| `tailwindcss`, `postcss`, `autoprefixer` | MIT License |
| `typescript` | Apache-2.0 License |

---

## Non-Commercial Fan Project Disclaimer

YGO-DUEL (`slop-duel`) is an **unofficial, non-commercial, open-source fan project** created strictly for personal educational and entertainment purposes. It is **not affiliated with, endorsed, sponsored, or approved by** Konami Digital Entertainment Co., Ltd., Studio Dice, Shueisha, or TV Tokyo.

*Yu-Gi-Oh!* and all related card names, texts, logos, characters, and artwork are trademarks and/or copyrights of Konami Digital Entertainment Co., Ltd., Studio Dice, Shueisha, and TV Tokyo. No copyright or trademark infringement is intended.
