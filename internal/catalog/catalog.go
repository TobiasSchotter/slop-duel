package catalog

import (
	"bufio"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// CardMeta holds bilingual metadata and engine stats for a single Yu-Gi-Oh! card.
type CardMeta struct {
	ID              uint32   `json:"id"`
	Alias           uint32   `json:"alias"`
	Setcode         uint64   `json:"setcode"`
	Setcodes        []uint16 `json:"setcodes,omitempty"`
	Type            uint32   `json:"type"`
	ATK             int32    `json:"atk"`
	DEF             int32    `json:"def"`
	Level           uint32   `json:"level"`
	Race            uint64   `json:"race"`
	Attribute       uint32   `json:"attribute"`
	Category        uint32   `json:"category"`
	LScale          uint32   `json:"lscale"`
	RScale          uint32   `json:"rscale"`
	LinkMarker      uint32   `json:"link_marker"`
	NameDE          string   `json:"name_de"`
	DescDE          string   `json:"desc_de"`
	NameEN          string   `json:"name_en"`
	DescEN          string   `json:"desc_en"`
	Archetype       string   `json:"archetype"`
	FrameType       string   `json:"frame_type"`
	HasDE           bool     `json:"has_de"`
	ImageURL        string   `json:"-"`
	ImageURLSmall   string   `json:"-"`
	ImageURLCropped string   `json:"-"`
}

func (c *CardMeta) Name(lang string) string {
	if lang == "en" && c.NameEN != "" {
		return c.NameEN
	}
	if c.NameDE != "" {
		return c.NameDE
	}
	return c.NameEN
}

// SearchParams filters the 14,800+ card catalog via SQLite FTS5.
type SearchParams struct {
	Query     string
	Archetype string
	Category  string // "monster", "spell", "trap", "extra"
	Subtype   string // "normal", "effect", "fusion", "synchro", "xyz", "link", "ritual", "pendulum", "tuner", "quickplay", "continuous", "field", "counter"
	Attribute uint32
	Level     int
	MinATK    int
	MaxATK    int
	Limit     int
	Offset    int
}

type SearchResult struct {
	Total int        `json:"total"`
	Cards []CardMeta `json:"cards"`
}

// Catalog provides nanosecond in-memory lookup for ocgcore, FTS5 search, and cached card artwork.
type Catalog struct {
	db         *sql.DB
	artDir     string
	byID       map[uint32]*CardMeta
	strings    map[uint32][16]string
	sysStrings map[uint64]string

	artMu      sync.Mutex
	artLimiter <-chan time.Time
	httpClient *http.Client
}

func unpackSetcodes(packed uint64) []uint16 {
	var out []uint16
	for i := 0; i < 4; i++ {
		sc := uint16((packed >> (i * 16)) & 0xffff)
		if sc != 0 {
			out = append(out, sc)
		}
	}
	return out
}

func Open(dbPath, artDir string) (*Catalog, error) {
	db, err := sql.Open("sqlite3", dbPath+"?mode=ro&_busy_timeout=5000")
	if err != nil {
		return nil, fmt.Errorf("open cards_i18n.db: %w", err)
	}
	if err := os.MkdirAll(artDir, 0o755); err != nil {
		db.Close()
		return nil, fmt.Errorf("mkdir artDir: %w", err)
	}

	c := &Catalog{
		db:         db,
		artDir:     artDir,
		byID:       make(map[uint32]*CardMeta, 16000),
		strings:    make(map[uint32][16]string, 10000),
		sysStrings: make(map[uint64]string, 800),
		artLimiter: time.Tick(110 * time.Millisecond), // <= 9 req/s (well below YGOPRODeck 20/s limit)
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}

	if err := c.preload(); err != nil {
		db.Close()
		return nil, err
	}
	c.loadSystemStrings(filepath.Join(filepath.Dir(dbPath), "cdb-de", "strings.conf"))
	return c, nil
}

// loadSystemStrings parses ProjectIgnis/EDOPro German strings.conf (!system <id> <text>)
// so bare system IDs like 573 ("Nimm die Karte auf die Hand") and 574 ("Lege die Karte auf den Friedhof")
// resolve cleanly in all Option / YesNo / EffectYN prompts.
func (c *Catalog) loadSystemStrings(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "!system ") {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line, "!system "))
		sp := strings.IndexByte(rest, ' ')
		if sp <= 0 {
			continue
		}
		id, err := strconv.ParseUint(rest[:sp], 0, 64)
		if err != nil {
			continue
		}
		txt := strings.TrimSpace(rest[sp+1:])
		if txt == "" {
			continue
		}
		// Clean up non-breaking spaces and raw C format placeholders if shown standalone
		txt = strings.ReplaceAll(txt, "\u00a0", " ")
		txt = strings.ReplaceAll(txt, "\"%ls\"", "diese Karte")
		txt = strings.ReplaceAll(txt, "[%ls]", "diese Karte")
		txt = strings.ReplaceAll(txt, "%ls", "diese Karte")
		c.sysStrings[id] = txt
	}
}

func (c *Catalog) Close() error {
	return c.db.Close()
}

func (c *Catalog) preload() error {
	rows, err := c.db.Query(`
		SELECT id, alias, setcode, type, atk, def, level, race, attribute, category,
		       lscale, rscale, link_marker,
		       name_de, desc_de, name_en, desc_en, archetype, frame_type,
		       image_url, image_url_small, image_url_cropped, has_de
		FROM cards
	`)
	if err != nil {
		return fmt.Errorf("preload cards: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var m CardMeta
		var hasDE int
		var id, alias, ctype, level, attr, cat, lsc, rsc, lm int64
		var setcode, race int64
		var atk, def int64
		if err := rows.Scan(
			&id, &alias, &setcode, &ctype, &atk, &def, &level, &race, &attr, &cat,
			&lsc, &rsc, &lm,
			&m.NameDE, &m.DescDE, &m.NameEN, &m.DescEN, &m.Archetype, &m.FrameType,
			&m.ImageURL, &m.ImageURLSmall, &m.ImageURLCropped, &hasDE,
		); err != nil {
			return fmt.Errorf("scan card: %w", err)
		}
		m.ID = uint32(id)
		m.Alias = uint32(alias)
		m.Setcode = uint64(setcode)
		m.Setcodes = unpackSetcodes(m.Setcode)
		m.Type = uint32(ctype)
		m.ATK = int32(atk)
		m.DEF = int32(def)
		m.Level = uint32(level)
		m.Race = uint64(race)
		m.Attribute = uint32(attr)
		m.Category = uint32(cat)
		m.LScale = uint32(lsc)
		m.RScale = uint32(rsc)
		m.LinkMarker = uint32(lm)
		m.HasDE = hasDE != 0
		cp := m
		c.byID[m.ID] = &cp
	}

	srows, err := c.db.Query(`
		SELECT id, str0, str1, str2, str3, str4, str5, str6, str7,
		       str8, str9, str10, str11, str12, str13, str14, str15
		FROM card_strings
	`)
	if err == nil {
		defer srows.Close()
		for srows.Next() {
			var id int64
			var s [16]string
			if err := srows.Scan(
				&id, &s[0], &s[1], &s[2], &s[3], &s[4], &s[5], &s[6], &s[7],
				&s[8], &s[9], &s[10], &s[11], &s[12], &s[13], &s[14], &s[15],
			); err == nil {
				c.strings[uint32(id)] = s
			}
		}
	}
	return nil
}

func (c *Catalog) Count() int {
	return len(c.byID)
}

func (c *Catalog) Get(id uint32) (*CardMeta, bool) {
	m, ok := c.byID[id]
	return m, ok
}

func (c *Catalog) GetBatch(ids []uint32) map[uint32]*CardMeta {
	out := make(map[uint32]*CardMeta, len(ids))
	for _, id := range ids {
		if m, ok := c.byID[id]; ok {
			out[id] = m
		}
	}
	return out
}

// Common YGOPro/EDOPro system string IDs (strings.conf) used when scripts pass bare integers
// instead of aux.Stringid(code, idx).
var systemEffectStrings = map[uint64]string{
	60:   "Kopf / Heads",
	61:   "Zahl / Tails",
	70:   "Monster",
	71:   "Zauber / Spell",
	72:   "Falle / Trap",
	92:   "Auf das Spielfeld legen / Place on field",
	93:   "Als Material anhängen / Attach as material",
	94:   "Effekt aktivieren / Activate effect",
	200:  "Kette aktivieren? / Activate chain?",
	210:  "Effekt fortsetzen? / Continue?",
	500:  "Als Tribut anbieten / Tribute",
	501:  "Abwerfen / Discard",
	502:  "Zerstören / Destroy",
	503:  "Verbannen / Banish",
	504:  "Auf den Friedhof legen / Send to GY",
	505:  "Auf die Hand zurückgeben / Return to hand",
	506:  "Der Hand hinzufügen / Add to hand",
	507:  "Ins Deck zurücklegen / Return to Deck",
	508:  "Normalbeschwören / Normal Summon",
	509:  "Spezialbeschwören / Special Summon",
	510:  "Verdeckt setzen / Set",
	514:  "Offen / Face-up",
	515:  "Verdeckt / Face-down",
	516:  "Angriffsposition / Attack Position",
	517:  "Verteidigungsposition / Defense Position",
	520:  "Kontrolle übernehmen / Take control",
	527:  "Auf das Spielfeld legen / Place on field",
	528:  "Kampfposition ändern / Change position",
	529:  "Eigenes Feld / Your field",
	530:  "Gegnerisches Feld / Opponent's field",
	575:  "Annullieren / Negate",
	1050: "Monster",
	1051: "Zauber / Spell",
	1052: "Falle / Trap",
	1074: "Pendelbeschwören / Pendulum Summon",
	1150: "Aktivieren / Activate",
	1151: "Normalbeschwören / Normal Summon",
	1152: "Spezialbeschwören / Special Summon",
	1153: "Setzen / Set",
	1154: "Flippbeschwören / Flip Summon",
	1155: "Position ändern / Change Position",
	1156: "Effekt aktivieren / Activate Effect",
	1157: "Angreifen / Attack",
	1159: "In Zauber-/Fallenzone setzen / Set in S/T Zone",
	1160: "In Pendelzone legen / Place in Pendulum Zone",
	1161: "Effekt anwenden / Apply Effect",
	1163: "Linkbeschwören / Link Summon",
	1164: "Ritualbeschwören / Ritual Summon",
	1165: "Synchrobeschwören / Synchro Summon",
	1166: "Xyz-Beschwörung / Xyz Summon",
	1167: "Pendelbeschwörung / Pendulum Summon",
	1168: "Fusionsbeschwörung / Fusion Summon",
	1190: "Der Hand hinzufügen / Add to hand",
	1191: "Auf den Friedhof legen / Send to GY",
	1192: "Verbannen / Banish",
	1193: "Ins Deck mischen / Shuffle into Deck",
	1194: "Vom Deck suchen / Search Deck",
	1213: "Ja / Yes",
	1214: "Nein / No",
}

// ResolveEffectString resolves ocgcore v11's uint64 effect description into readable text.
// EDOPro / ProjectIgnis encodes aux.Stringid(code, idx) as: (code << 20) | (idx & 0xfffff).
func (c *Catalog) ResolveEffectString(desc uint64) string {
	if desc == 0 {
		return ""
	}
	// EDOPro v11 64-bit Stringid format: code << 20 | (idx & 0xfffff)
	if cardID := uint32(desc >> 20); cardID > 0 {
		idx := int(desc & 0xfffff)
		if strs, ok := c.strings[cardID]; ok && idx >= 0 && idx < 16 && strs[idx] != "" {
			return strs[idx]
		}
	}
	// Bare system string IDs (< 0x100000) — check full German strings.conf first, then built-in fallback
	if sys, ok := c.sysStrings[desc]; ok && sys != "" {
		return sys
	}
	if sys, ok := systemEffectStrings[desc]; ok {
		return sys
	}
	// Legacy YGOPro v10 32-bit fallback: code << 4 | (idx & 0xf)
	if desc >= 16 && (desc>>20) == 0 {
		cardID := uint32(desc >> 4)
		idx := int(desc & 0xf)
		if strs, ok := c.strings[cardID]; ok && idx >= 0 && idx < 16 && strs[idx] != "" {
			return strs[idx]
		}
	}
	return ""
}

func (c *Catalog) ListArchetypes() []string {
	rows, err := c.db.Query(`
		SELECT DISTINCT archetype FROM cards
		WHERE archetype != ''
		ORDER BY archetype ASC
	`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err == nil && a != "" {
			out = append(out, a)
		}
	}
	return out
}

func (c *Catalog) Search(p SearchParams) (SearchResult, error) {
	if p.Limit <= 0 || p.Limit > 100 {
		p.Limit = 48
	}
	if p.Offset < 0 {
		p.Offset = 0
	}

	var where []string
	var args []any

	// Exclude tokens (0x4000) from deck builder search
	where = append(where, "(c.type & 16384) = 0")

	q := strings.TrimSpace(p.Query)
	useFTS := false
	if q != "" {
		// Sanitize into FTS5 prefix terms
		tokens := strings.FieldsFunc(q, func(r rune) bool {
			return !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r >= 0xC0)
		})
		if len(tokens) > 0 {
			useFTS = true
			var parts []string
			for _, t := range tokens {
				parts = append(parts, `"`+t+`"*`)
			}
			where = append(where, "cards_fts MATCH ?")
			args = append(args, strings.Join(parts, " AND "))
		}
	}

	if p.Archetype != "" {
		where = append(where, "c.archetype = ?")
		args = append(args, p.Archetype)
	}

	switch strings.ToLower(p.Category) {
	case "monster":
		where = append(where, "(c.type & 1) != 0 AND (c.type & (64 | 8192 | 8388608 | 67108864)) = 0")
	case "extra":
		where = append(where, "(c.type & (64 | 8192 | 8388608 | 67108864)) != 0")
	case "spell":
		where = append(where, "(c.type & 2) != 0")
	case "trap":
		where = append(where, "(c.type & 4) != 0")
	}

	subtypeBits := map[string]uint32{
		"normal":     0x10,
		"effect":     0x20,
		"fusion":     0x40,
		"ritual":     0x80,
		"tuner":      0x1000,
		"synchro":    0x2000,
		"quickplay":  0x10000,
		"continuous": 0x20000,
		"equip":      0x40000,
		"field":      0x80000,
		"counter":    0x100000,
		"flip":       0x200000,
		"toon":       0x400000,
		"xyz":        0x800000,
		"pendulum":   0x1000000,
		"link":       0x4000000,
	}
	if bit, ok := subtypeBits[strings.ToLower(p.Subtype)]; ok {
		where = append(where, "(c.type & ?) != 0")
		args = append(args, bit)
	}

	if p.Attribute != 0 {
		where = append(where, "c.attribute = ?")
		args = append(args, p.Attribute)
	}
	if p.Level > 0 {
		where = append(where, "c.level = ?")
		args = append(args, p.Level)
	}
	if p.MinATK > 0 {
		where = append(where, "(c.type & 1) != 0 AND c.atk >= ?")
		args = append(args, p.MinATK)
	}
	if p.MaxATK > 0 {
		where = append(where, "(c.type & 1) != 0 AND c.atk <= ?")
		args = append(args, p.MaxATK)
	}

	fromClause := "FROM cards c"
	if useFTS {
		fromClause = "FROM cards_fts JOIN cards c ON c.id = cards_fts.rowid"
	}
	whereClause := "WHERE " + strings.Join(where, " AND ")

	var total int
	if err := c.db.QueryRow("SELECT COUNT(*) "+fromClause+" "+whereClause, args...).Scan(&total); err != nil {
		return SearchResult{}, err
	}

	orderClause := "ORDER BY c.has_de DESC, c.name_de ASC"
	if useFTS {
		orderClause = "ORDER BY bm25(cards_fts, 10.0, 8.0, 2.0, 1.5, 4.0), c.has_de DESC"
	}

	querySQL := "SELECT c.id " + fromClause + " " + whereClause + " " + orderClause + " LIMIT ? OFFSET ?"
	qArgs := append(append([]any{}, args...), p.Limit, p.Offset)
	rows, err := c.db.Query(querySQL, qArgs...)
	if err != nil {
		return SearchResult{}, err
	}
	defer rows.Close()

	cards := make([]CardMeta, 0, p.Limit)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return SearchResult{}, err
		}
		if m, ok := c.byID[uint32(id)]; ok {
			cards = append(cards, *m)
		}
	}
	return SearchResult{Total: total, Cards: cards}, nil
}

// EnsureArt fetches and caches card artwork on local disk (rate-limited, zero hotlinking).
func (c *Catalog) EnsureArt(id uint32, variant string) (string, error) {
	if variant != "small" && variant != "cropped" {
		variant = "full"
	}
	sub := filepath.Join(c.artDir, variant)
	if err := os.MkdirAll(sub, 0o755); err != nil {
		return "", err
	}
	localPath := filepath.Join(sub, fmt.Sprintf("%d.jpg", id))
	if st, err := os.Stat(localPath); err == nil && st.Size() > 500 {
		return localPath, nil
	}

	meta, ok := c.byID[id]
	var remoteURL string
	if ok {
		switch variant {
		case "small":
			remoteURL = meta.ImageURLSmall
		case "cropped":
			remoteURL = meta.ImageURLCropped
		default:
			remoteURL = meta.ImageURL
		}
	}
	if remoteURL == "" {
		switch variant {
		case "small":
			remoteURL = fmt.Sprintf("https://images.ygoprodeck.com/images/cards_small/%d.jpg", id)
		case "cropped":
			remoteURL = fmt.Sprintf("https://images.ygoprodeck.com/images/cards_cropped/%d.jpg", id)
		default:
			remoteURL = fmt.Sprintf("https://images.ygoprodeck.com/images/cards/%d.jpg", id)
		}
	}

	c.artMu.Lock()
	// Double-check after acquiring lock
	if st, err := os.Stat(localPath); err == nil && st.Size() > 500 {
		c.artMu.Unlock()
		return localPath, nil
	}
	<-c.artLimiter
	c.artMu.Unlock()

	req, err := http.NewRequest("GET", remoteURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "slop-duel-cache/0.1 (personal local cache)")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("art fetch HTTP %d for %d", resp.StatusCode, id)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	tmpPath := localPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmpPath, localPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return localPath, nil
}
