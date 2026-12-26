package main

import (
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type ygoResp struct {
	Data []ygoCard `json:"data"`
}

type ygoCard struct {
	ID         uint32     `json:"id"`
	Name       string     `json:"name"`
	Desc       string     `json:"desc"`
	Archetype  string     `json:"archetype"`
	FrameType  string     `json:"frameType"`
	CardImages []ygoImage `json:"card_images"`
}

type ygoImage struct {
	ID               uint32 `json:"id"`
	ImageURL         string `json:"image_url"`
	ImageURLSmall    string `json:"image_url_small"`
	ImageURLCropped  string `json:"image_url_cropped"`
}

const schemaSQL = `
PRAGMA journal_mode = WAL;
PRAGMA synchronous = NORMAL;

CREATE TABLE IF NOT EXISTS cards (
	id INTEGER PRIMARY KEY,
	alias INTEGER NOT NULL DEFAULT 0,
	setcode INTEGER NOT NULL DEFAULT 0,
	type INTEGER NOT NULL DEFAULT 0,
	atk INTEGER NOT NULL DEFAULT 0,
	def INTEGER NOT NULL DEFAULT 0,
	level INTEGER NOT NULL DEFAULT 0,
	race INTEGER NOT NULL DEFAULT 0,
	attribute INTEGER NOT NULL DEFAULT 0,
	category INTEGER NOT NULL DEFAULT 0,
	lscale INTEGER NOT NULL DEFAULT 0,
	rscale INTEGER NOT NULL DEFAULT 0,
	link_marker INTEGER NOT NULL DEFAULT 0,
	name_de TEXT NOT NULL DEFAULT '',
	desc_de TEXT NOT NULL DEFAULT '',
	name_en TEXT NOT NULL DEFAULT '',
	desc_en TEXT NOT NULL DEFAULT '',
	archetype TEXT NOT NULL DEFAULT '',
	frame_type TEXT NOT NULL DEFAULT '',
	image_url TEXT NOT NULL DEFAULT '',
	image_url_small TEXT NOT NULL DEFAULT '',
	image_url_cropped TEXT NOT NULL DEFAULT '',
	has_de INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_cards_type ON cards(type);
CREATE INDEX IF NOT EXISTS idx_cards_archetype ON cards(archetype);
CREATE INDEX IF NOT EXISTS idx_cards_alias ON cards(alias);

CREATE VIRTUAL TABLE IF NOT EXISTS cards_fts USING fts5(
	name_de,
	name_en,
	desc_de,
	desc_en,
	archetype,
	content='cards',
	content_rowid='id',
	tokenize='unicode61 remove_diacritics 2'
);

CREATE TABLE IF NOT EXISTS card_strings (
	id INTEGER PRIMARY KEY,
	str0 TEXT NOT NULL DEFAULT '',
	str1 TEXT NOT NULL DEFAULT '',
	str2 TEXT NOT NULL DEFAULT '',
	str3 TEXT NOT NULL DEFAULT '',
	str4 TEXT NOT NULL DEFAULT '',
	str5 TEXT NOT NULL DEFAULT '',
	str6 TEXT NOT NULL DEFAULT '',
	str7 TEXT NOT NULL DEFAULT '',
	str8 TEXT NOT NULL DEFAULT '',
	str9 TEXT NOT NULL DEFAULT '',
	str10 TEXT NOT NULL DEFAULT '',
	str11 TEXT NOT NULL DEFAULT '',
	str12 TEXT NOT NULL DEFAULT '',
	str13 TEXT NOT NULL DEFAULT '',
	str14 TEXT NOT NULL DEFAULT '',
	str15 TEXT NOT NULL DEFAULT ''
);
`

func fetchYGOPRODeck(lang string) (map[uint32]ygoCard, error) {
	url := "https://db.ygoprodeck.com/api/v7/cardinfo.php"
	if lang != "" && lang != "en" {
		url += "?language=" + lang
	}
	client := &http.Client{Timeout: 60 * time.Second}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "slop-duel-sync/0.1 (personal local cache)")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("YGOPRODeck %s returned HTTP %d", url, resp.StatusCode)
	}
	var payload ygoResp
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	out := make(map[uint32]ygoCard, len(payload.Data))
	for _, c := range payload.Data {
		out[c.ID] = c
		for _, img := range c.CardImages {
			if img.ID != 0 && img.ID != c.ID {
				if _, exists := out[img.ID]; !exists {
					cp := c
					cp.ID = img.ID
					cp.CardImages = []ygoImage{img}
					out[img.ID] = cp
				}
			}
		}
	}
	return out, nil
}

func main() {
	cdbPath := flag.String("cdb", "data/cdb/cards.cdb", "Path to BabelCDB cards.cdb")
	outPath := flag.String("out", "data/cards_i18n.db", "Output SQLite FTS5 catalog path")
	skipRemote := flag.Bool("skip-remote", false, "Skip fetching YGOPRODeck DE/EN API (offline CDB only)")
	flag.Parse()

	if _, err := os.Stat(*cdbPath); err != nil {
		log.Fatalf("cards.cdb not found at %s: %v", *cdbPath, err)
	}
	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		log.Fatalf("mkdir output dir: %v", err)
	}

	var deCards, enCards map[uint32]ygoCard
	if !*skipRemote {
		log.Printf("Fetching YGOPRODeck API (German)...")
		var err error
		deCards, err = fetchYGOPRODeck("de")
		if err != nil {
			log.Printf("Warning: YGOPRODeck DE fetch failed (%v); continuing with EN fallback", err)
			deCards = map[uint32]ygoCard{}
		} else {
			log.Printf("Loaded %d German card entries from YGOPRODeck", len(deCards))
		}
		time.Sleep(500 * time.Millisecond)

		log.Printf("Fetching YGOPRODeck API (English metadata & artwork URLs)...")
		enCards, err = fetchYGOPRODeck("en")
		if err != nil {
			log.Printf("Warning: YGOPRODeck EN fetch failed (%v); using BabelCDB EN text", err)
			enCards = map[uint32]ygoCard{}
		} else {
			log.Printf("Loaded %d English card entries from YGOPRODeck", len(enCards))
		}
	} else {
		deCards = map[uint32]ygoCard{}
		enCards = map[uint32]ygoCard{}
	}

	srcDB, err := sql.Open("sqlite3", *cdbPath+"?mode=ro")
	if err != nil {
		log.Fatalf("open cards.cdb: %v", err)
	}
	defer srcDB.Close()

	// Collect cards.cdb plus all official release-*.cdb and prerelease-*.cdb in the same directory
	// (skipping rush/skills/unofficial databases) so brand-new 2026 cards are always included.
	cdbDir := filepath.Dir(*cdbPath)
	cdbPaths := []string{*cdbPath}
	if entries, err := os.ReadDir(cdbDir); err == nil {
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".cdb") {
				continue
			}
			if name == filepath.Base(*cdbPath) || strings.Contains(name, "rush") || strings.Contains(name, "skills") || strings.Contains(name, "unofficial") || strings.Contains(name, "goat") {
				continue
			}
			if strings.HasPrefix(name, "release-") || strings.HasPrefix(name, "prerelease-") {
				cdbPaths = append(cdbPaths, filepath.Join(cdbDir, name))
			}
		}
	}
	log.Printf("Merging %d CDB files: %v", len(cdbPaths), cdbPaths)

	_ = os.Remove(*outPath)
	outDB, err := sql.Open("sqlite3", *outPath)
	if err != nil {
		log.Fatalf("open output db: %v", err)
	}
	defer outDB.Close()

	if _, err := outDB.Exec(schemaSQL); err != nil {
		log.Fatalf("init schema: %v", err)
	}

	tx, err := outDB.Begin()
	if err != nil {
		log.Fatalf("begin tx: %v", err)
	}

	stmtCard, err := tx.Prepare(`
		INSERT OR REPLACE INTO cards (
			id, alias, setcode, type, atk, def, level, race, attribute, category,
			lscale, rscale, link_marker,
			name_de, desc_de, name_en, desc_en, archetype, frame_type,
			image_url, image_url_small, image_url_cropped, has_de
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		log.Fatalf("prepare card insert: %v", err)
	}
	defer stmtCard.Close()

	stmtStr, err := tx.Prepare(`
		INSERT OR REPLACE INTO card_strings (
			id, str0, str1, str2, str3, str4, str5, str6, str7,
			str8, str9, str10, str11, str12, str13, str14, str15
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		log.Fatalf("prepare str insert: %v", err)
	}
	defer stmtStr.Close()

	const typeLink = 0x4000000
	const typePendulum = 0x1000000

	seen := map[int64]bool{}
	total := 0
	deMatched := 0

	for _, onePath := range cdbPaths {
		oneDB, err := sql.Open("sqlite3", onePath+"?mode=ro")
		if err != nil {
			log.Printf("warn: skipping %s: %v", onePath, err)
			continue
		}
		rows, err := oneDB.Query(`
			SELECT d.id, d.alias, d.setcode, d.type, d.atk, d.def, d.level, d.race, d.attribute, d.category,
			       COALESCE(t.name, ''), COALESCE(t.desc, ''),
			       COALESCE(t.str1,''), COALESCE(t.str2,''), COALESCE(t.str3,''), COALESCE(t.str4,''),
			       COALESCE(t.str5,''), COALESCE(t.str6,''), COALESCE(t.str7,''), COALESCE(t.str8,''),
			       COALESCE(t.str9,''), COALESCE(t.str10,''), COALESCE(t.str11,''), COALESCE(t.str12,''),
			       COALESCE(t.str13,''), COALESCE(t.str14,''), COALESCE(t.str15,''), COALESCE(t.str16,'')
			FROM datas d
			LEFT JOIN texts t ON t.id = d.id
		`)
		if err != nil {
			oneDB.Close()
			log.Printf("warn: query %s: %v", onePath, err)
			continue
		}
		for rows.Next() {
			var (
				id, alias, setcode, ctype, level, race, attr, category int64
				atk, def                                               int64
				cdbName, cdbDesc                                       string
				strs                                                   [16]string
			)
			if err := rows.Scan(
				&id, &alias, &setcode, &ctype, &atk, &def, &level, &race, &attr, &category,
				&cdbName, &cdbDesc,
				&strs[0], &strs[1], &strs[2], &strs[3],
				&strs[4], &strs[5], &strs[6], &strs[7],
				&strs[8], &strs[9], &strs[10], &strs[11],
				&strs[12], &strs[13], &strs[14], &strs[15],
			); err != nil {
				log.Fatalf("scan row in %s: %v", onePath, err)
			}

			// Decode pendulum scales and link markers from BabelCDB packed fields
			actualLevel := level & 0xff
			var lscale, rscale, linkMarker int64
			if ctype&typePendulum != 0 {
				lscale = (level >> 24) & 0xff
				rscale = (level >> 16) & 0xff
			}
			if ctype&typeLink != 0 {
				linkMarker = def
				def = 0
			}

			uid := uint32(id)
			aliasUID := uint32(alias)

			lookup := func(m map[uint32]ygoCard) (ygoCard, bool) {
				if v, ok := m[uid]; ok {
					return v, true
				}
				if aliasUID != 0 {
					if v, ok := m[aliasUID]; ok {
						return v, true
					}
				}
				return ygoCard{}, false
			}

			nameEN := strings.TrimSpace(cdbName)
			descEN := strings.TrimSpace(cdbDesc)
			archetype := ""
			frameType := ""
			imgURL, imgSmall, imgCropped := "", "", ""

			if en, ok := lookup(enCards); ok {
				if nameEN == "" || strings.HasPrefix(filepath.Base(onePath), "release-") || strings.HasPrefix(filepath.Base(onePath), "prerelease-") {
					if en.Name != "" {
						nameEN = en.Name
					}
				}
				if descEN == "" || strings.HasPrefix(filepath.Base(onePath), "release-") || strings.HasPrefix(filepath.Base(onePath), "prerelease-") {
					if en.Desc != "" {
						descEN = en.Desc
					}
				}
				archetype = en.Archetype
				frameType = en.FrameType
				if len(en.CardImages) > 0 {
					imgURL = en.CardImages[0].ImageURL
					imgSmall = en.CardImages[0].ImageURLSmall
					imgCropped = en.CardImages[0].ImageURLCropped
				}
			}

			nameDE := nameEN
			descDE := descEN
			hasDE := 0
			if de, ok := lookup(deCards); ok && strings.TrimSpace(de.Name) != "" {
				nameDE = strings.TrimSpace(de.Name)
				if strings.TrimSpace(de.Desc) != "" {
					descDE = strings.TrimSpace(de.Desc)
				}
				if archetype == "" {
					archetype = de.Archetype
				}
				if frameType == "" {
					frameType = de.FrameType
				}
				if imgURL == "" && len(de.CardImages) > 0 {
					imgURL = de.CardImages[0].ImageURL
					imgSmall = de.CardImages[0].ImageURLSmall
					imgCropped = de.CardImages[0].ImageURLCropped
				}
				hasDE = 1
				if !seen[id] {
					deMatched++
				}
			}

			if imgURL == "" {
				imgURL = fmt.Sprintf("https://images.ygoprodeck.com/images/cards/%d.jpg", id)
				imgSmall = fmt.Sprintf("https://images.ygoprodeck.com/images/cards_small/%d.jpg", id)
				imgCropped = fmt.Sprintf("https://images.ygoprodeck.com/images/cards_cropped/%d.jpg", id)
			}

			if _, err := stmtCard.Exec(
				id, alias, setcode, ctype, atk, def, actualLevel, race, attr, category,
				lscale, rscale, linkMarker,
				nameDE, descDE, nameEN, descEN, archetype, frameType,
				imgURL, imgSmall, imgCropped, hasDE,
			); err != nil {
				log.Fatalf("insert card %d: %v", id, err)
			}

			hasStr := false
			for _, s := range strs {
				if s != "" {
					hasStr = true
					break
				}
			}
			if hasStr {
				if _, err := stmtStr.Exec(
					id, strs[0], strs[1], strs[2], strs[3], strs[4], strs[5], strs[6], strs[7],
					strs[8], strs[9], strs[10], strs[11], strs[12], strs[13], strs[14], strs[15],
				); err != nil {
					log.Fatalf("insert strings %d: %v", id, err)
				}
			}

			if !seen[id] {
				seen[id] = true
				total++
			}
		}
		rows.Close()
		oneDB.Close()
	}

	if _, err := tx.Exec(`INSERT INTO cards_fts(cards_fts) VALUES('rebuild')`); err != nil {
		log.Fatalf("rebuild fts5 index: %v", err)
	}
	if err := tx.Commit(); err != nil {
		log.Fatalf("commit tx: %v", err)
	}

	log.Printf("Synced %d cards into %s (%d with German localization)", total, *outPath, deMatched)
}
