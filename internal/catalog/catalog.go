package catalog

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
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

type artKey struct {
	id      uint32
	variant string
}

type artCall struct {
	done chan struct{}
	path string
	err  error
}

const (
	artTokenBurst       = 12
	artTokenRefillEvery = 60 * time.Millisecond // ~16.5 req/s (below YGOPRODeck 20/s limit)
	artNegCacheTTL      = 5 * time.Minute
	artPrewarmDelay     = 120 * time.Millisecond
)

// Catalog provides nanosecond in-memory lookup for ocgcore, FTS5 search, and cached card artwork.
type Catalog struct {
	db           *sql.DB
	artDir       string
	byID         map[uint32]*CardMeta
	strings      map[uint32][16]string
	sysStrings   map[uint64]string
	counterNames map[uint16]string
	archetypes   []string

	artMu       sync.Mutex
	artInFlight map[artKey]*artCall
	artNegCache map[artKey]time.Time
	artTokens   chan struct{}
	done        chan struct{}
	closeOnce   sync.Once
	httpClient  *http.Client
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
	db, err := sql.Open("sqlite3", dbPath+"?mode=ro&_query_only=1&_busy_timeout=5000")
	if err != nil {
		return nil, fmt.Errorf("open cards_i18n.db: %w", err)
	}
	for _, sub := range []string{"small", "full", "cropped"} {
		if err := os.MkdirAll(filepath.Join(artDir, sub), 0o755); err != nil {
			db.Close()
			return nil, fmt.Errorf("mkdir artDir/%s: %w", sub, err)
		}
	}

	tokens := make(chan struct{}, artTokenBurst)
	for i := 0; i < artTokenBurst; i++ {
		tokens <- struct{}{}
	}

	c := &Catalog{
		db:           db,
		artDir:       artDir,
		byID:         make(map[uint32]*CardMeta, 16000),
		strings:      make(map[uint32][16]string, 10000),
		sysStrings:   make(map[uint64]string, 800),
		counterNames: make(map[uint16]string, 128),
		artInFlight:  make(map[artKey]*artCall),
		artNegCache:  make(map[artKey]time.Time),
		artTokens:    tokens,
		done:         make(chan struct{}),
		httpClient:   &http.Client{Timeout: 15 * time.Second},
	}

	if err := c.preload(); err != nil {
		db.Close()
		return nil, err
	}
	c.loadSystemStrings(filepath.Join(filepath.Dir(dbPath), "cdb-de", "strings.conf"))

	go func() {
		ticker := time.NewTicker(artTokenRefillEvery)
		defer ticker.Stop()
		for {
			select {
			case <-c.done:
				return
			case <-ticker.C:
				select {
				case c.artTokens <- struct{}{}:
				default:
				}
			}
		}
	}()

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
		if strings.HasPrefix(line, "!counter ") {
			rest := strings.TrimSpace(strings.TrimPrefix(line, "!counter "))
			sp := strings.IndexByte(rest, ' ')
			if sp > 0 {
				if id, err := strconv.ParseUint(rest[:sp], 0, 16); err == nil {
					if txt := strings.TrimSpace(rest[sp+1:]); txt != "" {
						c.counterNames[uint16(id)] = strings.ReplaceAll(txt, "\u00a0", " ")
					}
				}
			}
			continue
		}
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
		if id == 200 {
			txt = "Effekt dieser Karte aktivieren?"
		} else {
			txt = strings.ReplaceAll(txt, "\"%ls\"", "diese Karte")
			txt = strings.ReplaceAll(txt, "[%ls]", "diese Karte")
			txt = strings.ReplaceAll(txt, "%ls", "diese Karte")
		}
		c.sysStrings[id] = txt
	}
}

// ResolveCounterName resolves an ocgcore counter type ID (from !counter in strings.conf).
func (c *Catalog) ResolveCounterName(counterType uint16) string {
	if name, ok := c.counterNames[counterType]; ok && name != "" {
		return name
	}
	return fmt.Sprintf("Zählmarke (0x%x)", counterType)
}

// IsDeclarable mirrors ocgcore's is_declarable() RPN evaluator (playerop.cpp:1009-1072)
// so MSG_ANNOUNCE_CARD (Mind Scan, Crossout Designator, Prohibition, Black Goat Laughs, etc.)
// only accepts cards that ocgcore itself will accept without MSG_RETRY.
func IsDeclarable(cd *CardMeta, opcodes []uint64) bool {
	if cd == nil {
		return false
	}
	// Empty filter allows any non-alias, non-token card
	if len(opcodes) == 0 {
		return cd.ID == 78734254 || cd.ID == 13857930 ||
			(cd.Alias == 0 && (cd.Type&0x4001) != 0x4001)
	}
	var stack []int64
	alias, token := false, false
	pop := func() (int64, bool) {
		if len(stack) == 0 {
			return 0, false
		}
		v := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		return v, true
	}
	boolI := func(b bool) int64 {
		if b {
			return 1
		}
		return 0
	}
	for _, op := range opcodes {
		switch op {
		case 0x4000000000000000: // ADD
			if len(stack) >= 2 {
				rhs, _ := pop()
				lhs, _ := pop()
				stack = append(stack, lhs+rhs)
			}
		case 0x4000000100000000: // SUB
			if len(stack) >= 2 {
				rhs, _ := pop()
				lhs, _ := pop()
				stack = append(stack, lhs-rhs)
			}
		case 0x4000000200000000: // MUL
			if len(stack) >= 2 {
				rhs, _ := pop()
				lhs, _ := pop()
				stack = append(stack, lhs*rhs)
			}
		case 0x4000000300000000: // DIV
			if len(stack) >= 2 {
				rhs, _ := pop()
				lhs, _ := pop()
				if rhs != 0 {
					stack = append(stack, lhs/rhs)
				} else {
					stack = append(stack, 0)
				}
			}
		case 0x4000000400000000: // AND
			if len(stack) >= 2 {
				rhs, _ := pop()
				lhs, _ := pop()
				stack = append(stack, boolI(lhs != 0 && rhs != 0))
			}
		case 0x4000000500000000: // OR
			if len(stack) >= 2 {
				rhs, _ := pop()
				lhs, _ := pop()
				stack = append(stack, boolI(lhs != 0 || rhs != 0))
			}
		case 0x4000000600000000: // NEG
			if v, ok := pop(); ok {
				stack = append(stack, -v)
			}
		case 0x4000000700000000: // NOT
			if v, ok := pop(); ok {
				stack = append(stack, boolI(v == 0))
			}
		case 0x4000000800000000: // BAND
			if len(stack) >= 2 {
				rhs, _ := pop()
				lhs, _ := pop()
				stack = append(stack, lhs&rhs)
			}
		case 0x4000000900000000: // BOR
			if len(stack) >= 2 {
				rhs, _ := pop()
				lhs, _ := pop()
				stack = append(stack, lhs|rhs)
			}
		case 0x4000001000000000: // BNOT
			if v, ok := pop(); ok {
				stack = append(stack, ^v)
			}
		case 0x4000001100000000: // BXOR
			if len(stack) >= 2 {
				rhs, _ := pop()
				lhs, _ := pop()
				stack = append(stack, lhs^rhs)
			}
		case 0x4000001200000000: // LSHIFT
			if len(stack) >= 2 {
				rhs, _ := pop()
				lhs, _ := pop()
				stack = append(stack, lhs<<uint(rhs))
			}
		case 0x4000001300000000: // RSHIFT
			if len(stack) >= 2 {
				rhs, _ := pop()
				lhs, _ := pop()
				stack = append(stack, lhs>>uint(rhs))
			}
		case 0x4000001400000000: // ALLOW_ALIASES
			alias = true
		case 0x4000001500000000: // ALLOW_TOKENS
			token = true
		case 0x4000010000000000: // ISCODE
			if v, ok := pop(); ok {
				stack = append(stack, boolI(cd.ID == uint32(v)))
			}
		case 0x4000010100000000: // ISSETCARD
			if v, ok := pop(); ok {
				setCode := uint16(v)
				setType := setCode & 0x0fff
				setSub := setCode & 0xf000
				res := false
				for _, sc := range cd.Setcodes {
					if (sc&0x0fff) == setType && (sc&0xf000&setSub) == setSub {
						res = true
						break
					}
				}
				stack = append(stack, boolI(res))
			}
		case 0x4000010200000000: // ISTYPE
			if v, ok := pop(); ok {
				stack = append(stack, int64(cd.Type)&v)
			}
		case 0x4000010300000000: // ISRACE
			if v, ok := pop(); ok {
				stack = append(stack, int64(cd.Race)&v)
			}
		case 0x4000010400000000: // ISATTRIBUTE
			if v, ok := pop(); ok {
				stack = append(stack, int64(cd.Attribute)&v)
			}
		case 0x4000010500000000: // GETCODE
			stack = append(stack, int64(cd.ID))
		case 0x4000010700000000: // GETTYPE
			stack = append(stack, int64(cd.Type))
		case 0x4000010800000000: // GETRACE
			stack = append(stack, int64(cd.Race))
		case 0x4000010900000000: // GETATTRIBUTE
			stack = append(stack, int64(cd.Attribute))
		default:
			stack = append(stack, int64(op))
		}
	}
	if len(stack) != 1 || stack[0] == 0 {
		return false
	}
	// CARD_MARINE_DOLPHIN (78734254) & CARD_TWINKLE_MOSS (13857930) are always declarable
	if cd.ID == 78734254 || cd.ID == 13857930 {
		return true
	}
	return (alias || cd.Alias == 0) && (token || (cd.Type&0x4001) != 0x4001)
}

// FindDeclarableCards searches the catalog for cards satisfying an MSG_ANNOUNCE_CARD RPN filter.
// Optional preferred IDs are checked first (e.g. for Bot AI or quick suggestions).
func (c *Catalog) FindDeclarableCards(query string, opcodes []uint64, preferred []uint32, limit int) []CardMeta {
	if limit <= 0 || limit > 60 {
		limit = 24
	}
	q := strings.ToLower(strings.TrimSpace(query))
	matchesQuery := func(m *CardMeta) bool {
		if q == "" {
			return true
		}
		return strings.Contains(strings.ToLower(m.NameDE), q) ||
			strings.Contains(strings.ToLower(m.NameEN), q)
	}
	seen := make(map[uint32]bool, limit)
	out := make([]CardMeta, 0, limit)
	for _, id := range preferred {
		if seen[id] {
			continue
		}
		if m, ok := c.byID[id]; ok && IsDeclarable(m, opcodes) && matchesQuery(m) {
			seen[id] = true
			out = append(out, *m)
			if len(out) >= limit {
				return out
			}
		}
	}
	// If query is empty and preferred didn't fill, scan famous staples first then catalog
	if q == "" {
		staples := []uint32{
			14558127, 10045474, 24224830, 27204311, 97268402, 59438930, 84192580,
			46986414, 89631139, 48680970, 84211599, 65681983, 15259703,
		}
		for _, id := range staples {
			if seen[id] {
				continue
			}
			if m, ok := c.byID[id]; ok && IsDeclarable(m, opcodes) {
				seen[id] = true
				out = append(out, *m)
				if len(out) >= limit {
					return out
				}
			}
		}
	}
	for _, m := range c.byID {
		if seen[m.ID] {
			continue
		}
		if matchesQuery(m) && IsDeclarable(m, opcodes) {
			seen[m.ID] = true
			out = append(out, *m)
			if len(out) >= limit {
				return out
			}
		}
	}
	return out
}

func (c *Catalog) Close() error {
	c.closeOnce.Do(func() {
		if c.done != nil {
			close(c.done)
		}
	})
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

	archSet := make(map[string]struct{}, 512)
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
		if m.Archetype != "" {
			archSet[m.Archetype] = struct{}{}
		}
	}

	c.archetypes = make([]string, 0, len(archSet))
	for a := range archSet {
		c.archetypes = append(c.archetypes, a)
	}
	sort.Strings(c.archetypes)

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
	30:   "Replay: Angriff fortsetzen? / Replay: Continue attack?",
	31:   "Direkt angreifen? / Attack directly?",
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
	if len(c.archetypes) == 0 {
		return nil
	}
	out := make([]string, len(c.archetypes))
	copy(out, c.archetypes)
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

// prereleaseArtID maps ProjectIgnis beta/prerelease IDs to their official YGOPRODeck passcodes
// so card artwork fetches and caches cleanly even before BabelCDB migrates the prerelease CDB.
func prereleaseArtID(id uint32) uint32 {
	switch id {
	case 101402090:
		return 50284408 // Angelechy Castellan
	case 101402091:
		return 86673403 // Angelechy Seneschal
	case 101402092:
		return 13068112 // Angelechy Strategy Score
	case 101402093:
		return 59062857 // Angelechy Brilliant Move
	case 101402094:
		return 86457955 // Angelechy Opposition
	case 101402095:
		return 12845564 // Angelechy Endgame Problem
	case 101402096:
		return 48340269 // Angelechy Verdict
	default:
		return id
	}
}

func normalizeArtVariant(variant string) string {
	if variant != "small" && variant != "cropped" {
		return "full"
	}
	return variant
}

func (c *Catalog) artLocalPath(id uint32, variant string) string {
	return filepath.Join(c.artDir, variant, fmt.Sprintf("%d.jpg", id))
}

func (c *Catalog) isArtNegCachedLocked(key artKey, now time.Time) bool {
	exp, ok := c.artNegCache[key]
	if !ok {
		return false
	}
	if now.Before(exp) {
		return true
	}
	delete(c.artNegCache, key)
	return false
}

// EnsureArt fetches and caches card artwork on local disk (burst-capable rate-limited,
// deduplicated per (id, variant), context-cancellable, zero hotlinking).
func (c *Catalog) EnsureArt(ctx context.Context, id uint32, variant string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	variant = normalizeArtVariant(variant)

	// Validate card exists in catalog before touching disk or remote API (prevents cache-amplification scraping).
	meta, ok := c.byID[id]
	if !ok {
		return "", fmt.Errorf("unknown card id %d", id)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}

	sub := filepath.Join(c.artDir, variant)
	localPath := c.artLocalPath(id, variant)
	if st, err := os.Stat(localPath); err == nil && st.Size() > 500 {
		return localPath, nil
	}

	key := artKey{id: id, variant: variant}
	c.artMu.Lock()
	if c.isArtNegCachedLocked(key, time.Now()) {
		c.artMu.Unlock()
		return "", fmt.Errorf("art not found (cached 404) for %d", id)
	}
	if existing, inFlight := c.artInFlight[key]; inFlight {
		c.artMu.Unlock()
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-existing.done:
			return existing.path, existing.err
		}
	}
	call := &artCall{done: make(chan struct{})}
	c.artInFlight[key] = call
	c.artMu.Unlock()

	var (
		resPath string
		resErr  error
	)
	defer func() {
		call.path = resPath
		call.err = resErr
		c.artMu.Lock()
		delete(c.artInFlight, key)
		c.artMu.Unlock()
		close(call.done)
	}()

	// Double-check local cache after becoming leader
	if st, err := os.Stat(localPath); err == nil && st.Size() > 500 {
		resPath = localPath
		return resPath, nil
	}

	artID := prereleaseArtID(id)
	var remoteURL string
	if artID == id {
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
			remoteURL = fmt.Sprintf("https://images.ygoprodeck.com/images/cards_small/%d.jpg", artID)
		case "cropped":
			remoteURL = fmt.Sprintf("https://images.ygoprodeck.com/images/cards_cropped/%d.jpg", artID)
		default:
			remoteURL = fmt.Sprintf("https://images.ygoprodeck.com/images/cards/%d.jpg", artID)
		}
	}

	// Check ctx.Done() BEFORE consuming a token bucket slot
	select {
	case <-ctx.Done():
		resErr = ctx.Err()
		return "", resErr
	default:
	}
	select {
	case <-ctx.Done():
		resErr = ctx.Err()
		return "", resErr
	case <-c.done:
		resErr = errors.New("catalog closed")
		return "", resErr
	case <-c.artTokens:
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, remoteURL, nil)
	if err != nil {
		resErr = err
		return "", resErr
	}
	req.Header.Set("User-Agent", "slop-duel-cache/0.1 (personal local cache)")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		resErr = err
		return "", resErr
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		c.artMu.Lock()
		c.artNegCache[key] = time.Now().Add(artNegCacheTTL)
		c.artMu.Unlock()
		resErr = fmt.Errorf("art fetch HTTP 404 for %d", id)
		return "", resErr
	}
	if resp.StatusCode != http.StatusOK {
		resErr = fmt.Errorf("art fetch HTTP %d for %d", resp.StatusCode, id)
		return "", resErr
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		resErr = err
		return "", resErr
	}

	tmpFile, err := os.CreateTemp(sub, fmt.Sprintf("%d-*.tmp", id))
	if err != nil {
		resErr = err
		return "", resErr
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		resErr = err
		return "", resErr
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		resErr = err
		return "", resErr
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		_ = os.Remove(tmpPath)
		resErr = err
		return "", resErr
	}
	if err := os.Rename(tmpPath, localPath); err != nil {
		_ = os.Remove(tmpPath)
		resErr = err
		return "", resErr
	}
	resPath = localPath
	return resPath, nil
}

// PrewarmArt warms the local disk cache for the given card IDs ("small" variant) at low priority.
func (c *Catalog) PrewarmArt(ctx context.Context, ids []uint32) {
	c.PrewarmArtVariant(ctx, "small", ids)
}

// PrewarmArtVariant warms the local disk cache for the given card IDs and variant at low priority,
// skipping already-cached files without delay.
func (c *Catalog) PrewarmArtVariant(ctx context.Context, variant string, ids []uint32) {
	if ctx == nil {
		ctx = context.Background()
	}
	variant = normalizeArtVariant(variant)
	seen := make(map[uint32]struct{}, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}

		if ctx.Err() != nil {
			return
		}
		select {
		case <-c.done:
			return
		default:
		}
		if _, ok := c.byID[id]; !ok {
			continue
		}
		if st, err := os.Stat(c.artLocalPath(id, variant)); err == nil && st.Size() > 500 {
			continue
		}
		c.artMu.Lock()
		neg := c.isArtNegCachedLocked(artKey{id: id, variant: variant}, time.Now())
		c.artMu.Unlock()
		if neg {
			continue
		}

		// Low-priority pacing so prewarm never crowds out interactive requests
		timer := time.NewTimer(artPrewarmDelay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-c.done:
			timer.Stop()
			return
		case <-timer.C:
		}

		_, _ = c.EnsureArt(ctx, id, variant)
	}
}
