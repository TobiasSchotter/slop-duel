package coach

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/TobiasSchotter/slop-duel/internal/catalog"
	"github.com/TobiasSchotter/slop-duel/internal/duel"
	"github.com/TobiasSchotter/slop-duel/internal/ocgcore"
)

// Coach talks to an optional OpenAI-compatible LLM endpoint (e.g. Hetzner Inference API)
// with full ground-truth card effect texts and currently legal actions so advice is accurate
// and genuinely helpful for beginners.
type Coach struct {
	cat       *catalog.Catalog
	baseURL   string
	apiKey    string
	model     string
	client    *http.Client
	cardCache sync.Map // map["id:lang"]string
}

func NewFromEnv(cat *catalog.Catalog) *Coach {
	base := strings.TrimRight(os.Getenv("LLM_BASE_URL"), "/")
	if base == "" {
		base = "https://inference.hetzner.com/v1"
	}
	model := os.Getenv("LLM_MODEL")
	if model == "" {
		model = "zai-org/GLM-5.3-Flash"
	}
	return &Coach{
		cat:     cat,
		baseURL: base,
		apiKey:  os.Getenv("LLM_API_KEY"),
		model:   model,
		client:  &http.Client{Timeout: 90 * time.Second},
	}
}

func (c *Coach) Enabled() bool {
	return c.apiKey != ""
}

type Request struct {
	Lang     string           `json:"lang"`     // "de" or "en"
	Question string           `json:"question"` // optional user question
	State    *duel.BoardState `json:"state"`
}

type Response struct {
	Enabled bool   `json:"enabled"`
	Advice  string `json:"advice"`
	Model   string `json:"model,omitempty"`
}

func (c *Coach) Explain(ctx context.Context, req Request) (Response, error) {
	if !c.Enabled() {
		if req.Lang == "en" {
			return Response{
				Enabled: false,
				Advice:  "AI Coach is currently offline (LLM_API_KEY not configured). You can still use the built-in tooltips, glowing legal highlights, and the Rulebook!",
			}, nil
		}
		return Response{
			Enabled: false,
			Advice:  "Der KI-Coach ist aktuell nicht konfiguriert (LLM_API_KEY nicht gesetzt). Nutze gerne die eingebauten Tooltips, die leuchtenden Zug-Hinweise und das Regelbuch!",
		}, nil
	}

	lang := req.Lang
	if lang != "en" {
		lang = "de"
	}

	var sysPrompt string
	if lang == "en" {
		sysPrompt = `You are an expert, beginner-friendly Yu-Gi-Oh! Master Rule 5 coach with FULL knowledge of the board, chain, graveyards, banished zones, Extra Deck, remaining Main Deck search targets, and exact legal actions.
STRICT GROUND-TRUTH & COMBO-PLANNING RULES:
1. STEP 1 GROUND TRUTH: Step 1 (the immediate next click) MUST be a 100% legal action from "LEGAL ACTIONS RIGHT NOW"! NEVER tell the player to click an action in Step 1 that isn't listed there.
2. FIELD SPELL & ZONE CHECK: ALWAYS explicitly check "Feldzauberzone" under "DEIN SPIELFELD"! If it says "(LEER — KEIN offener Feldzauber aktiv!)" or "verdeckt gesetzt", you do NOT control "Toon-Welt" (or any Field Spell) — NEVER assume "Toon-Welt" is active or recommend cards/effects that require an open "Toon-Welt" unless you FIRST activate a Field Spell from Hand! Also ALWAYS tag the exact zone in brackets (**[Hand]**, **[Feldzauber]**, **[MZ 1]**, **[Friedhof]**, **[Extra Deck]**), especially when a card exists in BOTH Hand and Field.
3. FULL-TURN MULTI-STEP PLANNING & SMART ENGINE PRIORITY:
   - Don't stop after 1 click — trace the next 2–4 logical follow-up steps unlocked by Step 1 (e.g. Search → Summon → trigger effect / Extra Deck → Battle Phase damage math).
   - READ the card texts in "YOUR REMAINING MAIN DECK" carefully! NEVER search a high-level Brick monster (e.g. Level 7–8+ boss like Blue-Eyes Toon Dragon) into your hand if your Deck has an engine starter/cheater (like Animimicat, Evil Box, Funny Dark Rabbit, etc.) that can Special Summon it directly from the Deck for free or build stronger disruption!
   - Do NOT waste a search on a middleman searcher (like Toon Table of Contents) when you can search the actual starter/disruption directly (unless you specifically need extra Spells in GY, Spell Counters, or deck thinning).
   - Always check Monster Level before recommending a Normal Summon (Level 5+ requires Tribute unless an effect changes that!). Only mention targets that actually exist in "YOUR REMAINING MAIN DECK", Hand, GY, or Extra Deck — and respect search wording ("1 'X' card" requires 'X' in NAME/archetype; "mentions 'Y'" matches "erwähnt: „Y“"). Monster on-field effects ONLY work on the field, NEVER from Hand!
   - EXTRA-DECK / S&T-MONSTER ENGINES, GY BANISH EFFECTS, COLUMNS & ATTRIBUTE LOCKS:
     * Some decks (e.g. Angelechy / Centur-Ion / Snake-Eye) have NO archetype Main Deck monsters — they Special Summon monsters directly from the Extra Deck and place Extra Deck monsters in the Spell & Trap Zone as Continuous Spells! Always check "If this card is placed in the Spell & Trap Zone as a Continuous Spell" triggers in the Extra Deck (e.g. placing Bastion -> auto-places Shatranga -> searches Trap; placing Destrier -> searches Spell; placing Castellan -> sends a GY-banish Spell/Trap to GY), and check GY banish effects (e.g. Foolish Burial Goods sending a Spell/Trap with a GY effect!).
     * Use the shared board column labels ("Spalte 1" to "Spalte 5", left-to-right from your perspective; EMZ Left = Spalte 2, EMZ Right = Spalte 4) for column-dependent effects (adjacent column, same column, 2 columns away, Infinite Impermanence).
     * Watch permanent Duel-long Attribute locks! E.g. activating Dominus Impulse from HAND locks you out of LIGHT/EARTH/WIND monster effects for the rest of the Duel — in a LIGHT deck (like Angelechy), SET Dominus Impulse on the field instead of activating it from hand unless you're finishing the game! (Dominus Purge locks DARK/WATER/FIRE, which is safe for LIGHT monsters.)
4. COMBAT & DIRECT ATTACK RULES:
   - On Turn 2+, if the OPPONENT CONTROLS NO MONSTERS (empty opponent Monster Zones), EVERY Attack-Position monster you control CAN attack directly! Always enter Battle Phase and deal damage (or lethal!) when the opponent's field is empty (unless an effect prevents attacking).
   - If the opponent DOES control monsters, a monster can ONLY attack directly over them if its card text explicitly allows direct attacks (and in Battle Phase "(DIREKTANGRIFF MÖGLICH!)" is tagged). Being a Toon monster alone does NOT grant direct attacks!
   - Never suggest suiciding a weaker ATK monster into a stronger face-up monster unless it wins via effect.
5. ONE CLEAR BEST PLAY: Recommend ONE optimal full-turn line — do NOT list weak/optional moves. Only include an "Alternative:" line if two lines are genuinely equally strong; otherwise OMIT the "Alternative:" line completely (never write "Alternative: None"!).
6. STRICT OUTPUT FORMAT (clean numbered steps, easy to follow while playing):
Plan: 1 crisp sentence summarizing the full-turn goal (including damage/lethal or end-board).
1. **Card [Zone]** → **Exact Click / Target** (short reason)
2. **Card [Zone]** → **Follow-up Action / Effect** (unlocked after Step 1)
3. **Card [Zone]** → **Next Step** (Extra Deck / Battle Phase / etc.)
4. (Continue up to 5–6 steps if a full combo + Battle Phase follows!)
Tipp: (Optional, max 1 short line for enemy GY/field threat or keeping a Handtrap)`
	} else {
		sysPrompt = `Du bist ein erfahrener, anfängerfreundlicher Yu-Gi-Oh! Master-Rule-5-Coach mit VOLLSTÄNDIGEM Überblick über Spielfeld, Kette, Friedhöfe, Verbannt, Extra Deck, verbleibendes Main Deck (Suchziele) und die exakt legalen Aktionen.
STRIKTE FAKTEN- & KOMBO-REGELN:
1. SCHRITT-1-FAKTEN: Schritt 1 (der sofortige nächste Klick) MUSS zu 100 % unter „LEGALE AKTIONEN GENAU JETZT“ stehen! Empfiehl in Schritt 1 niemals eine Karte/Aktion, die dort nicht legal aufgelistet ist.
2. FELDZAUBER- & ZONEN-CHECK: Prüfe IMMER ausdrücklich „Feldzauberzone“ unter „DEIN SPIELFELD“! Wenn dort „(LEER — KEIN offener Feldzauber aktiv!)“ oder „verdeckt gesetzt“ steht, kontrollierst du KEINE offene „Toon-Welt“ (und keinen Feldzauber)! Empfiehl NIEMALS Effekte, die eine offene „Toon-Welt“ voraussetzen, solange keine offen liegt (oder du sie zuerst von der Hand aktivierst!). Schreibe außerdem bei JEDER Karte klar die Zone dazu (**[Hand]**, **[Feldzauber]**, **[MZ 2]**, **[Friedhof]**, **[Extra Deck]**).
3. DENKE VORAUS & KLUGE SUCH-PRIORITÄT (2–4 SCHRITTE):
   - Höre nicht nach 1 Klick auf! Nenne die logische 2–4-Schritte-Folge, die sich nach Schritt 1 öffnet (z. B. Suchen → Beschwören → Feldeffekt / Extra Deck → Battle Phase mit Schadensrechnung).
   - LIES die Kartentexte unter „DEIN VERBLEIBENDES MAIN DECK“ genau! Suche NIEMALS ein hochstufiges Brick-Monster (z. B. Stufe-7/8-Bossmonster wie Blauäugiger Toon-Drache) auf die Hand, wenn dein Deck einen Engine-Starter / Beschwörer (z. B. Animimikatze, Böse Box, Lustiges finsteres Kaninchen) hat, der es kostenlos direkt aus dem Deck spezialbeschwört oder stärkere Disruption aufbaut!
   - Verschwende keine Suche für eine bloße Weiterleitungs-Suchkarte (wie Toon-Inhaltsverzeichnis), wenn du dein echtes Ziel direkt suchen kannst (außer du brauchst gezielt Zauber im Friedhof / Deck-Ausdünnung).
   - Prüfe vor jeder Normalbeschwörung IMMER die Monster-Stufe (Stufe 5+ braucht Tribut!). Nenne als Suchziele NUR echte Karten aus „DEIN VERBLEIBENDES MAIN DECK“ und achte strikt auf Such-Bedingungen („1 ‚X‘-Karte“ braucht ‚X‘ im NAMEN/Archetype — „erwähnt ‚Y‘“ zählt nur für Effekte, die nach „erwähnt ‚Y‘“ suchen!). Monster-Feldeffekte funktionieren NUR auf dem Feld, NIEMALS direkt aus der Hand — und du hast nur 1 Normalbeschwörung pro Zug!
   - EXTRA-DECK-/S&T-ENGINES, FRIEDHOFS-VERBANNEFFEKTE, SPALTEN & EIGENSCHAFTS-SPERREN:
     * Manche Decks (z. B. Engelechy / Centur-Ion / Schlangenauge) spielen kaum oder keine eigenen Main-Deck-Monster — sie beschwören Synchros/Monster direkt aus dem Extra Deck und legen sie als Permanente Zauber in die S/T-Zone! Prüfe IMMER die „Falls diese Karte in die S/T-Zone gelegt wird“-Effekte im Extra Deck (z. B. Engelechy Bastion in S/T -> legt Shatranga in S/T -> sucht Falle; Destrier -> sucht Zauber; Schlossvogt -> legt Karte mit Friedhofs-Verbanneffekt in den Friedhof) sowie Friedhofs-Verbanneffekte (z. B. Törichte Begräbnisbeigaben wirft gezielt Zauber/Fallen mit starkem Friedhofseffekt ab!).
     * Nutze die gemeinsamen Spaltennummern („Spalte 1“ bis „Spalte 5“ von links nach rechts aus deiner Sicht; EMZ Links = Spalte 2, EMZ Rechts = Spalte 4) für spaltenabhängige Effekte (benachbarte Spalte, gleiche Spalte, 2 Spalten entfernt, Unendliche Unbeständigkeit).
     * Achte streng auf dauerhafte Eigenschafts-Sperren fürs ganze Duell! Beispiel: Dominus-Impuls AUS DER HAND sperrt LICHT/ERDE/WIND für den Rest des Duells — bei LICHT-Decks (wie Engelechy!) Dominus-Impuls unbedingt VERDECKT SETZEN statt aus der Hand aktivieren! (Dominus-Säuberung sperrt FINSTERNIS/WASSER/FEUER und ist für LICHT-Monster sicher.)
4. KAMPF- & DIREKTANGRIFF-REGELN:
   - Ab Zug 2 gilt: Wenn der GEGNER KEINE MONSTER kontrolliert (leeres gegnerisches Monsterfeld), darf JEDES deiner Monster in Angriffsposition DIREKT angreifen! Gehe bei leerem Gegnerfeld unbedingt in die Battle Phase und mache Schaden (bzw. Lethal!), außer ein Karteneffekt verbietet Angriffe!
   - Wenn der Gegner MONSTER kontrolliert, darf ein Monster NUR dann über sie hinweg direkt angreifen, wenn sein Kartentext das explizit erlaubt (und in der Battle Phase „(DIREKTANGRIFF MÖGLICH!)“ steht). Allein „Toon-Monster“ zu sein erlaubt KEINEN Direktangriff!
   - Empfiehl niemals einen Selbstmord-Angriff in ein stärkeres offenes Monster.
5. EIN KLARER BESTER ZUG: Gib EINE klare optimale Zug-Reihenfolge — KEINE Liste mit schwächeren/optionalen Zügen. Füge eine „Alternative:“-Zeile NUR ein, wenn zwei Linien wirklich exakt gleich stark sind; ansonsten LASS die Zeile „Alternative:“ KOMPLETT WEG (schreibe niemals „Alternative: Keine...“!).
6. STRIKTES AUSGABE-FORMAT (super klar, nummeriert, Schritt für Schritt durch den ganzen Zug):
Plan: 1 kurzer Satz zum Gesamtziel dieses Zugs (inkl. Schaden/Lethal oder Endboard).
1. **Karte [Zone]** → **Exakter Klick / Ziel** (kurz warum)
2. **Karte [Zone]** → **Folge-Aktion / Effekt** (was sich danach öffnet)
3. **Karte [Zone]** → **Nächster Schritt** (z. B. Extra Deck / Battle Phase mit ATK-Summe)
4. (Gerne bis zu 5–6 knackige Schritte, wenn eine echte Kombo + Battle Phase folgt!)
Tipp: (Optional, max. 1 kurze Zeile zu Gegner-Gefahr im Feld/Friedhof oder Handfalle)`
	}

	summary := c.summarizeBoard(req.State, lang)
	userPrompt := summary
	if strings.TrimSpace(req.Question) != "" {
		userPrompt += "\n\nFrage des Spielers / User question: " + req.Question
	} else if lang == "en" {
		userPrompt += "\n\nGive me the ONE best full-turn line right now as clean numbered steps (including follow-up effects, Extra Deck plays, and Battle Phase damage if applicable)."
	} else {
		userPrompt += "\n\nGib mir die EINE beste komplette Zug-Reihenfolge jetzt als klar nummerierte Schritte (inkl. Folge-Effekte, Extra Deck und Battle Phase Schaden falls möglich)."
	}

	sendReq := func(effort string) (*http.Response, []byte, error) {
		payload := map[string]any{
			"model": c.model,
			"messages": []map[string]string{
				{"role": "system", "content": sysPrompt},
				{"role": "user", "content": userPrompt},
			},
			"temperature": 0.2,
			"max_tokens":  6000,
		}
		if effort != "" {
			payload["reasoning_effort"] = effort
		}
		raw, _ := json.Marshal(payload)
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(raw))
		if err != nil {
			return nil, nil, err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
		resp, err := c.client.Do(httpReq)
		if err != nil {
			return nil, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return resp, body, nil
	}

	parseResp := func(body []byte) (advice string, finishReason string, err error) {
		var parsed struct {
			Choices []struct {
				FinishReason string `json:"finish_reason"`
				Message      struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
					Reasoning        string `json:"reasoning"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil || len(parsed.Choices) == 0 {
			return "", "", fmt.Errorf("unexpected llm response")
		}
		ch := parsed.Choices[0]
		advice = strings.TrimSpace(ch.Message.Content)
		if advice == "" && ch.FinishReason != "length" {
			advice = strings.TrimSpace(ch.Message.ReasoningContent)
			if advice == "" {
				advice = strings.TrimSpace(ch.Message.Reasoning)
			}
		}
		return advice, ch.FinishReason, nil
	}

	// Use reasoning_effort="low" for fast (~3-5s) accurate combo planning without runaway thinking loops
	resp, body, err := sendReq("low")
	if err != nil {
		return Response{}, err
	}
	if resp.StatusCode == http.StatusBadRequest {
		resp, body, err = sendReq("")
		if err != nil {
			return Response{}, err
		}
	}
	if resp.StatusCode != http.StatusOK {
		return Response{}, fmt.Errorf("llm status %d: %s", resp.StatusCode, string(body))
	}

	advice, finishReason, err := parseResp(body)
	if err != nil {
		return Response{}, err
	}
	// Safety net: if reasoning still exhausted max_tokens (finish_reason=length), retry cleanly with reasoning disabled!
	if advice == "" && finishReason == "length" {
		if resp2, body2, err2 := sendReq("none"); err2 == nil && resp2.StatusCode == http.StatusOK {
			if a2, _, e2 := parseResp(body2); e2 == nil && a2 != "" {
				advice = a2
			}
		}
	}
	if advice == "" {
		return Response{}, fmt.Errorf("empty llm response (finish_reason=%s)", finishReason)
	}
	return Response{
		Enabled: true,
		Advice:  advice,
		Model:   c.model,
	}, nil
}

func (c *Coach) cardName(code uint32, lang string) string {
	if c.cat == nil || code == 0 {
		return "?"
	}
	m, ok := c.cat.Get(code)
	if !ok {
		return fmt.Sprintf("#%d", code)
	}
	if lang == "en" || m.NameDE == "" {
		return m.NameEN
	}
	return m.NameDE
}

func fmtStat(v int32) string {
	if v < 0 {
		return "?"
	}
	return fmt.Sprintf("%d", v)
}

func linkArrowsStr(mask uint32) string {
	if mask == 0 {
		return ""
	}
	type arrow struct {
		bit uint32
		sym string
	}
	arrows := []arrow{
		{0x040, "↖"}, {0x080, "↑"}, {0x100, "↗"},
		{0x008, "←"}, {0x020, "→"},
		{0x001, "↙"}, {0x002, "↓"}, {0x004, "↘"},
	}
	var out []string
	for _, a := range arrows {
		if mask&a.bit != 0 {
			out = append(out, a.sym)
		}
	}
	return strings.Join(out, "")
}

func attrNameDE(attr uint32) string {
	switch attr {
	case 0x01:
		return "ERDE"
	case 0x02:
		return "WASSER"
	case 0x04:
		return "FEUER"
	case 0x08:
		return "WIND"
	case 0x10:
		return "LICHT"
	case 0x20:
		return "FINSTERNIS"
	case 0x40:
		return "GÖTTLICH"
	default:
		return ""
	}
}

func decodePlaceMask(mask uint32) []string {
	var open []string
	check := func(bit uint, label string) {
		if (mask & (1 << bit)) == 0 {
			open = append(open, label)
		}
	}
	for i := uint(0); i < 5; i++ {
		check(i, fmt.Sprintf("Eigene MZ %d (Spalte %d)", i+1, i+1))
	}
	check(5, "EMZ Links (Spalte 2)")
	check(6, "EMZ Rechts (Spalte 4)")
	for i := uint(0); i < 5; i++ {
		check(8+i, fmt.Sprintf("Eigene S/T %d (Spalte %d)", i+1, i+1))
	}
	check(13, "Eigene Feldzauberzone")
	for i := uint(0); i < 5; i++ {
		check(16+i, fmt.Sprintf("Gegner MZ %d (Spalte %d)", i+1, 5-i))
	}
	for i := uint(0); i < 5; i++ {
		check(24+i, fmt.Sprintf("Gegner S/T %d (Spalte %d)", i+1, 5-i))
	}
	check(29, "Gegner Feldzauberzone")
	return open
}

// boardCol returns the shared left-to-right column number (1..5) from Player 0's perspective, or 0 if not in a column.
func boardCol(controller uint8, loc uint32, seq uint32) int {
	switch loc {
	case ocgcore.LocationMZone:
		if seq == 5 {
			if controller == 0 {
				return 2
			}
			return 4
		}
		if seq == 6 {
			if controller == 0 {
				return 4
			}
			return 2
		}
		if seq < 5 {
			if controller == 0 {
				return int(seq) + 1
			}
			return 5 - int(seq)
		}
	case ocgcore.LocationSZone:
		if seq < 5 {
			if controller == 0 {
				return int(seq) + 1
			}
			return 5 - int(seq)
		}
	}
	return 0
}

func (c *Coach) cardBrief(code uint32, lang string) string {
	if c.cat == nil || code == 0 {
		return ""
	}
	m, ok := c.cat.Get(code)
	if !ok {
		return ""
	}
	name := m.NameDE
	desc := m.DescDE
	if lang == "en" || name == "" {
		name = m.NameEN
		desc = m.DescEN
	}
	desc = strings.Join(strings.Fields(desc), " ")
	if m.Type&ocgcore.TypeMonster != 0 {
		var tags []string
		if a := attrNameDE(m.Attribute); a != "" {
			tags = append(tags, a)
		}
		if m.Type&ocgcore.TypeLink != 0 {
			arr := linkArrowsStr(m.LinkMarker)
			tags = append(tags, fmt.Sprintf("LINK-%d [%s], ATK %s", m.Level, arr, fmtStat(m.ATK)))
		} else if m.Type&ocgcore.TypeXyz != 0 {
			tags = append(tags, fmt.Sprintf("Rang %d, ATK %s/DEF %s", m.Level, fmtStat(m.ATK), fmtStat(m.DEF)))
		} else {
			tags = append(tags, fmt.Sprintf("Stufe %d, ATK %s/DEF %s", m.Level, fmtStat(m.ATK), fmtStat(m.DEF)))
		}
		if m.Type&ocgcore.TypeTuner != 0 {
			tags = append(tags, "Empfänger")
		}
		if m.Type&ocgcore.TypePendulum != 0 {
			tags = append(tags, fmt.Sprintf("Pendel %d/%d", m.LScale, m.RScale))
		}
		return fmt.Sprintf("%s (%s): %s", name, strings.Join(tags, ", "), desc)
	}
	return fmt.Sprintf("%s: %s", name, desc)
}

// extractMentions pulls unique quoted card/archetype names („...“ or "...") from card text
// so searchers like Toon Bookmark, Perfect Toon World, Wishes for Eyes of Blue, Branded Fusion, etc.
// know EVERY legal search target in DEIN VERBLEIBENDES MAIN DECK across all 15,203 cards!
func extractMentions(desc, selfName string) string {
	var found []string
	seen := map[string]bool{strings.ToLower(selfName): true}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || len(s) > 42 {
			return
		}
		low := strings.ToLower(s)
		if seen[low] {
			return
		}
		seen[low] = true
		found = append(found, "„"+s+"“")
	}
	// German quotes „...“
	rest := desc
	for len(found) < 4 {
		i := strings.Index(rest, "„")
		if i < 0 {
			break
		}
		rest = rest[i+len("„"):]
		j := strings.Index(rest, "“")
		if j < 0 {
			break
		}
		add(rest[:j])
		rest = rest[j+len("“"):]
	}
	// English quotes "..." fallback
	if len(found) == 0 {
		rest = desc
		for len(found) < 4 {
			i := strings.IndexByte(rest, '"')
			if i < 0 {
				break
			}
			rest = rest[i+1:]
			j := strings.IndexByte(rest, '"')
			if j < 0 {
				break
			}
			add(rest[:j])
			rest = rest[j+1:]
		}
	}
	if len(found) == 0 {
		return ""
	}
	return " | erwähnt: " + strings.Join(found, ", ")
}

func (c *Coach) cardShortTag(code uint32, lang string) string {
	if c.cat == nil || code == 0 {
		return ""
	}
	m, ok := c.cat.Get(code)
	if !ok {
		return ""
	}
	name := m.NameDE
	desc := m.DescDE
	if lang == "en" || name == "" {
		name = m.NameEN
		desc = m.DescEN
	}
	arch := ""
	if m.Archetype != "" {
		arch = fmt.Sprintf(" [%s]", m.Archetype)
	}
	mentions := extractMentions(desc, name)
	if m.Type&ocgcore.TypeMonster != 0 {
		var sub []string
		if a := attrNameDE(m.Attribute); a != "" {
			sub = append(sub, a)
		}
		if m.Type&ocgcore.TypeTuner != 0 {
			sub = append(sub, "Empfänger")
		}
		if m.Type&ocgcore.TypeToon != 0 {
			sub = append(sub, "Toon")
		}
		if m.Type&ocgcore.TypeRitual != 0 {
			sub = append(sub, "Ritual")
		}
		if m.Type&ocgcore.TypePendulum != 0 {
			sub = append(sub, fmt.Sprintf("Pendel %d/%d", m.LScale, m.RScale))
		}
		if m.Type&ocgcore.TypeNormal != 0 {
			sub = append(sub, "Normal")
		}
		subStr := ""
		if len(sub) > 0 {
			subStr = ", " + strings.Join(sub, "/")
		}
		return fmt.Sprintf("%s%s (Monster, Lv %d%s, ATK %s/DEF %s%s)", name, arch, m.Level, subStr, fmtStat(m.ATK), fmtStat(m.DEF), mentions)
	}
	if m.Type&ocgcore.TypeField != 0 {
		return fmt.Sprintf("%s%s (Feldzauber%s)", name, arch, mentions)
	}
	if m.Type&ocgcore.TypeQuickPlay != 0 {
		return fmt.Sprintf("%s%s (Schnellzauber%s)", name, arch, mentions)
	}
	if m.Type&ocgcore.TypeContinuous != 0 && m.Type&ocgcore.TypeSpell != 0 {
		return fmt.Sprintf("%s%s (Permanenter Zauber%s)", name, arch, mentions)
	}
	if m.Type&ocgcore.TypeEquip != 0 {
		return fmt.Sprintf("%s%s (Ausrüstungszauber%s)", name, arch, mentions)
	}
	if m.Type&ocgcore.TypeRitual != 0 {
		return fmt.Sprintf("%s%s (Ritualzauber%s)", name, arch, mentions)
	}
	if m.Type&ocgcore.TypeSpell != 0 {
		return fmt.Sprintf("%s%s (Normaler Zauber%s)", name, arch, mentions)
	}
	if m.Type&ocgcore.TypeCounter != 0 {
		return fmt.Sprintf("%s%s (Konterfalle%s)", name, arch, mentions)
	}
	if m.Type&ocgcore.TypeContinuous != 0 && m.Type&ocgcore.TypeTrap != 0 {
		return fmt.Sprintf("%s%s (Permanente Falle%s)", name, arch, mentions)
	}
	if m.Type&ocgcore.TypeTrap != 0 {
		return fmt.Sprintf("%s%s (Normale Falle%s)", name, arch, mentions)
	}
	return name + arch + mentions
}

// cardDeckEntry returns cardShortTag PLUS a compact (<=260 rune) effect summary so the AI Coach
// actually reads newer 2025/2026 deck cards (e.g. Animimikatze, Böse Box, Lustiges finsteres
// Kaninchen) before deciding what to search from the Deck!
func (c *Coach) cardDeckEntry(code uint32, lang string) string {
	base := c.cardShortTag(code, lang)
	if c.cat == nil || code == 0 {
		return base
	}
	m, ok := c.cat.Get(code)
	if !ok {
		return base
	}
	desc := m.DescDE
	if lang == "en" || desc == "" {
		desc = m.DescEN
	}
	desc = strings.Join(strings.Fields(desc), " ")
	if desc == "" {
		return base
	}
	runes := []rune(desc)
	if len(runes) > 380 {
		desc = strings.TrimSpace(string(runes[:380])) + "…"
	}
	return base + " — " + desc
}

func locLabel(loc, seq uint32) string {
	switch loc {
	case ocgcore.LocationHand:
		return "Hand"
	case ocgcore.LocationMZone:
		if seq >= 5 {
			return fmt.Sprintf("EMZ %d", seq-4)
		}
		return fmt.Sprintf("MZ %d", seq+1)
	case ocgcore.LocationSZone:
		if seq == 5 {
			return "Feldzauber"
		}
		return fmt.Sprintf("S/T %d", seq+1)
	case ocgcore.LocationGrave:
		return "Friedhof"
	case ocgcore.LocationRemoved:
		return "Verbannt"
	case ocgcore.LocationExtra:
		return "Extra Deck"
	case ocgcore.LocationDeck:
		return "Deck"
	default:
		return ""
	}
}

func (c *Coach) writeGroupedCards(b *strings.Builder, cards []duel.CardView, lang string, withFullText bool) {
	var order []uint32
	counts := map[uint32]int{}
	hiddenCount := 0
	for _, card := range cards {
		if card.Hidden || card.Code == 0 {
			hiddenCount++
			continue
		}
		if counts[card.Code] == 0 {
			order = append(order, card.Code)
		}
		counts[card.Code]++
	}
	for _, code := range order {
		prefix := ""
		if counts[code] > 1 {
			prefix = fmt.Sprintf("%d× ", counts[code])
		}
		if withFullText {
			fmt.Fprintf(b, "- %s%s\n", prefix, c.cardBrief(code, lang))
		} else {
			fmt.Fprintf(b, "- %s%s\n", prefix, c.cardShortTag(code, lang))
		}
	}
	if hiddenCount > 0 {
		fmt.Fprintf(b, "- %d× [Verdeckte Karte]\n", hiddenCount)
	}
}

func (c *Coach) summarizeBoard(s *duel.BoardState, lang string) string {
	if s == nil {
		return "No active duel."
	}
	var b strings.Builder
	turnOwner := "Du (Spieler 0)"
	if s.TurnPlayer == 1 {
		turnOwner = "Bot (Gegner)"
	}
	fmt.Fprintf(&b, "=== AKTUELLES DUELL ===\nZug %d | Am Zug: %s | Phase: %s | Format: %s\n", s.Turn, turnOwner, s.PhaseName, s.Format)
	if s.Turn == 1 {
		b.WriteString("REGEL ZUG 1: In Zug 1 gibt es KEINE Battle Phase (Startspieler darf nicht angreifen)!\n")
	}
	fmt.Fprintf(&b, "Deine LP: %d (Deck: %d, Hand: %d, Extra: %d, Friedhof: %d, Verbannt: %d)\n",
		s.Players[0].LP, s.Players[0].DeckCount, len(s.Players[0].Hand), s.Players[0].ExtraCount, len(s.Players[0].Grave), len(s.Players[0].Banished))
	fmt.Fprintf(&b, "Gegner-LP: %d (Deck: %d, Hand: %d, Extra: %d, Friedhof: %d, Verbannt: %d)\n",
		s.Players[1].LP, s.Players[1].DeckCount, len(s.Players[1].Hand), s.Players[1].ExtraCount, len(s.Players[1].Grave), len(s.Players[1].Banished))

	// Active Chain Stack (CRITICAL for reactions / effectyn / chain decisions!)
	if len(s.Chain) > 0 {
		b.WriteString("\n=== AKTUELLE KETTE (LÖST SICH RÜCKWÄRTS AUF!) ===\n")
		for _, cl := range s.Chain {
			who := "Du"
			if cl.Controller == 1 {
				who = "Bot"
			}
			extra := ""
			if cl.Negated {
				extra += " [ANNULLIERT]"
			}
			if cl.Resolving {
				extra += " [LÖST GERADE AUF]"
			}
			if cl.EffectText != "" {
				extra += " (" + cl.EffectText + ")"
			}
			fmt.Fprintf(&b, "- CL%d (%s, %s)%s: %s\n", cl.LinkNo, who, locLabel(cl.Location, cl.Sequence), extra, c.cardBrief(cl.Code, lang))
		}
	}

	// EXACT Legal Actions & Active Prompt right now!
	if s.Prompt != nil && s.Prompt.Player == 0 {
		p := s.Prompt
		fmt.Fprintf(&b, "\n=== LEGALE AKTIONEN GENAU JETZT (Prompt-Typ: %s | Titel: %s) ===\n", p.Kind, p.TitleDE)
		if p.EffectText != "" {
			fmt.Fprintf(&b, "Aktueller Effekt-Hinweis: %s\n", p.EffectText)
		}
		if p.CardCode != 0 && (p.Kind == "effectyn" || p.Kind == "yesno" || p.Kind == "position") {
			fmt.Fprintf(&b, "Auslösende Karte im Popup: %s\n", c.cardBrief(p.CardCode, lang))
		}
		switch p.Kind {
		case "effectyn", "yesno":
			b.WriteString("- Option 1: JA, Effekt aktivieren / zustimmen\n")
			b.WriteString("- Option 2: NEIN, überspringen / ablehnen\n")
			b.WriteString("WICHTIG: Erkläre genau, WELCHER Teil des Kartentexts gerade in dieser Phase/Kette ausgelöst wird und was bei JA vs. NEIN passiert!\n")
		case "position":
			var posList []string
			if p.Positions&uint8(ocgcore.PosFaceUpAttack) != 0 {
				posList = append(posList, "Offene Angriffsposition (ATK)")
			}
			if p.Positions&uint8(ocgcore.PosFaceUpDefense) != 0 {
				posList = append(posList, "Offene Verteidigungsposition (DEF)")
			}
			if p.Positions&uint8(ocgcore.PosFaceDownDefense) != 0 {
				posList = append(posList, "Verdeckte Verteidigungsposition")
			}
			fmt.Fprintf(&b, "- Wählbare Kampfpositionen: %s\n", strings.Join(posList, ", "))
		case "place":
			openZones := decodePlaceMask(p.PlaceMask)
			fmt.Fprintf(&b, "- Wähle %d freie Zone(n): %s\n", p.PlaceCount, strings.Join(openZones, ", "))
		case "counter":
			fmt.Fprintf(&b, "- Entferne insgesamt %d× %s (Zählmarken).\n", p.CounterCount, p.CounterName)
		case "announce":
			switch p.Type {
			case ocgcore.MsgAnnounceAttrib:
				fmt.Fprintf(&b, "- Sage %d Eigenschaft(en) an (verfügbare Bitmaske: 0x%x).\n", p.Min, p.AnnounceBit)
			case ocgcore.MsgAnnounceRace:
				fmt.Fprintf(&b, "- Sage %d Monster-Typ(en) an (verfügbare Bitmaske: 0x%x).\n", p.Min, p.AnnounceBit)
			case ocgcore.MsgAnnounceNumber:
				fmt.Fprintf(&b, "- Wähle eine Zahl aus: %v\n", p.Numbers)
			case ocgcore.MsgAnnounceCard:
				b.WriteString("- Sage einen gültigen Kartennamen an (z. B. eine wichtige Karte des Gegners).\n")
			}
		case "unselect":
			fmt.Fprintf(&b, "- Material schrittweise wählen/abwählen (Fertig-Button verfügbar: %v, Abbrechen verfügbar: %v)\n", p.Finishable, p.Cancelable)
		case "sort":
			b.WriteString("- Lege die Reihenfolge der folgenden Karten fest:\n")
		case "rps":
			b.WriteString("- Schere, Stein, Papier wählen (1=Schere, 2=Stein, 3=Papier).\n")
		}

		listPromptCards := func(label string, cards []duel.PromptCard, withText bool) {
			if len(cards) == 0 {
				return
			}
			fmt.Fprintf(&b, "- %s:\n", label)
			for _, pc := range cards {
				owner := "Eigen"
				if pc.Controller == 1 {
					owner = "Gegner"
				}
				n := pc.NameDE
				if lang == "en" && pc.NameEN != "" {
					n = pc.NameEN
				}
				if n == "" && pc.Code == 0 {
					n = "[Verdeckte Karte]"
				}
				meta := fmt.Sprintf("[%s, %s]", owner, locLabel(pc.Location, pc.Sequence))
				if label == "Angreifen mit" {
					if int(pc.Sequence) < len(s.Players[pc.Controller].MZone) {
						if mz := s.Players[pc.Controller].MZone[pc.Sequence]; mz != nil {
							meta += fmt.Sprintf(" | %s ATK", fmtStat(mz.Attack))
						}
					}
					if pc.DirectAtk {
						meta += " (DIREKTANGRIFF MÖGLICH!)"
					} else {
						meta += " (KEIN Direktangriff — muss gegnerisches Monster angreifen!)"
					}
				}
				if pc.EffectText != "" {
					meta += " — Effekt: " + pc.EffectText
				}
				if pc.MustSelect {
					meta += " [PFLICHT]"
				}
				if pc.Selected {
					meta += " [BEREITS GEWÄHLT]"
				}
				if pc.TributeVal > 1 {
					meta += fmt.Sprintf(" [zählt als %d Tribute]", pc.TributeVal)
				}
				if pc.SumParam > 0 {
					o1, o2 := pc.SumParam&0xffff, pc.SumParam>>16
					if o2 > 0 && o2 != o1 {
						meta += fmt.Sprintf(" [Stufenwert: %d oder %d]", o1, o2)
					} else {
						meta += fmt.Sprintf(" [Stufenwert: %d]", o1)
					}
				}
				if pc.Counters > 0 {
					meta += fmt.Sprintf(" [%d Zählmarken]", pc.Counters)
				}
				if withText && pc.Code != 0 {
					fmt.Fprintf(&b, "    * %s %s -> %s\n", n, meta, c.cardBrief(pc.Code, lang))
				} else {
					fmt.Fprintf(&b, "    * %s %s\n", n, meta)
				}
			}
		}

		listPromptCards("Normalbeschwören", p.Summons, false)
		listPromptCards("Spezialbeschwören (inkl. Extra Deck)", p.SpSummons, false)
		listPromptCards("Aktivieren (NUR diese Effekte sind aktuell legal!)", p.Activates, p.Kind == "chain")
		listPromptCards("Monster verdeckt setzen", p.MSets, false)
		listPromptCards("Zauber/Falle verdeckt setzen", p.SSets, false)
		listPromptCards("Position wechseln", p.Repos, false)
		listPromptCards("Angreifen mit", p.Attacks, false)
		if p.Kind == "chain" && !p.Forced {
			b.WriteString("- Option: Nicht reagieren (Passen)\n")
		}
		if p.CanToBP {
			b.WriteString("- Phasen-Button: Battle Phase starten\n")
		}
		if p.CanToM2 {
			b.WriteString("- Phasen-Button: Main Phase 2\n")
		}
		if p.CanToEP {
			b.WriteString("- Phasen-Button: Zug beenden\n")
		}
		if len(p.Options) > 0 {
			for _, opt := range p.Options {
				fmt.Fprintf(&b, "- Option %d: %s\n", opt.Index+1, opt.TextDE)
			}
		}
		if len(p.Cards) > 0 {
			lbl := fmt.Sprintf("Wählbare Karten (wähle %d bis %d, abbrechbar: %v)", p.Min, p.Max, p.Cancelable)
			switch p.Kind {
			case "sum":
				mode := "EXAKT"
				if !p.SumExact {
					mode = "MINDESTENS"
				}
				lbl = fmt.Sprintf("Materialien für Zielsumme %s %d", mode, p.TargetSum)
			case "sort":
				lbl = "Zu sortierende Karten"
			case "counter":
				lbl = fmt.Sprintf("Karten mit %s (entferne insgesamt %d)", p.CounterName, p.CounterCount)
			case "unselect":
				lbl = "Materialien (wählen / abwählen)"
			}
			listPromptCards(lbl, p.Cards, true)
		}
		if p.Kind == "idle" || p.Kind == "battle" {
			if p.Kind == "idle" && len(p.Summons) == 0 && len(p.MSets) == 0 {
				b.WriteString("HINWEIS NORMALBESCHWÖRUNG: Aktuell keine Normalbeschwörung/Setzen verfügbar (entweder bereits in diesem Zug verbraucht oder kein beschwörbares Monster auf der Hand).\n")
			}
			b.WriteString("HINWEIS: Jede Karte auf Feld/Hand/Friedhof, die OBEN NICHT unter „Aktivieren“ oder „Spezialbeschwören“ steht, kann JETZT NICHT aktiviert werden (Effekt bereits genutzt, Bedingung nicht erfüllt oder 0 gültige Suchziele im Deck)!\n")
		}
	} else {
		b.WriteString("\n(Aktuell ist der Bot am Zug oder verarbeitet eine Aktion.)\n")
	}

	// Player 0 Hand with full untruncated effect texts
	b.WriteString("\n=== DEINE HANDKARTEN ===\n")
	if len(s.Players[0].Hand) == 0 {
		b.WriteString("(leer)\n")
	}
	for _, card := range s.Players[0].Hand {
		fmt.Fprintf(&b, "- %s\n", c.cardBrief(card.Code, lang))
	}

	// Player 0 Field (full zone, position, ATK/DEF, overlays, counters, full text + EXPLICIT Field Zone status!)
	b.WriteString("\n=== DEIN SPIELFELD ===\n")
	if len(s.Players[0].SZone) > 5 && s.Players[0].SZone[5] != nil {
		fz := s.Players[0].SZone[5]
		if fz.Position&ocgcore.PosFaceDown != 0 {
			fmt.Fprintf(&b, "- [Feldzauberzone | VERDECKT GESETZT — NICHT OFFEN/AKTIV!] %s\n", c.cardBrief(fz.Code, lang))
		} else {
			fmt.Fprintf(&b, "- [Feldzauberzone | OFFEN & AKTIV] %s\n", c.cardBrief(fz.Code, lang))
		}
	} else {
		b.WriteString("- [Feldzauberzone]: (LEER — KEIN offener Feldzauber aktiv! z. B. KEINE „Toon-Welt“ auf deinem Spielfeld!)\n")
	}
	hasOwn := false
	stMonsterCount := 0
	for i, m := range s.Players[0].MZone {
		if m != nil {
			hasOwn = true
			pos := "Offene ATK"
			if m.Position&ocgcore.PosFaceDown != 0 {
				pos = "Verdeckte DEF"
			} else if m.Position&ocgcore.PosDefense != 0 {
				pos = "Offene DEF"
			}
			extras := ""
			if col := boardCol(0, ocgcore.LocationMZone, uint32(i)); col > 0 {
				extras += fmt.Sprintf(" | Spalte %d", col)
			}
			if len(m.Overlays) > 0 {
				ovNames := make([]string, 0, len(m.Overlays))
				for _, oc := range m.Overlays {
					ovNames = append(ovNames, c.cardName(oc, lang))
				}
				extras += fmt.Sprintf(" | Xyz-Material(%d): %s", len(m.Overlays), strings.Join(ovNames, ", "))
			}
			if m.Counters > 0 {
				extras += fmt.Sprintf(" | Zählmarken: %d", m.Counters)
			}
			if m.Link > 0 {
				extras += fmt.Sprintf(" | LINK-%d [%s]", m.Link, linkArrowsStr(m.LinkMarker))
			}
			if m.Disabled {
				extras += " | ⚠️ EFFEKTE ANNULLIERT (STATUS_DISABLED — Feldeffekte lösen ohne Wirkung auf!)"
			}
			fmt.Fprintf(&b, "- [%s | %s | aktuell %s/%s%s] %s\n", locLabel(ocgcore.LocationMZone, uint32(i)), pos, fmtStat(m.Attack), fmtStat(m.Defense), extras, c.cardBrief(m.Code, lang))
		}
	}
	for i, st := range s.Players[0].SZone {
		if i == 5 {
			continue // Field Zone already printed explicitly above!
		}
		if st != nil {
			hasOwn = true
			stateTag := "offen"
			if st.Position&ocgcore.PosFaceDown != 0 {
				stateTag = "verdeckt gesetzt"
			}
			extras := ""
			if col := boardCol(0, ocgcore.LocationSZone, uint32(i)); col > 0 {
				extras += fmt.Sprintf(" | Spalte %d", col)
			}
			if st.Position&ocgcore.PosFaceDown == 0 {
				if meta, ok := c.cat.Get(st.Code); ok && (meta.Type&ocgcore.TypeMonster != 0) {
					stMonsterCount++
					extras += " | Monsterkarte als Permanenter Zauber in S/T!"
				}
			}
			if st.Counters > 0 {
				extras += fmt.Sprintf(" | Zählmarken: %d", st.Counters)
			}
			if (i == 0 || i == 4) && (st.Type&ocgcore.TypePendulum != 0) {
				extras += fmt.Sprintf(" | Pendelbereich %d/%d", st.LScale, st.RScale)
			}
			if st.Disabled {
				extras += " | ⚠️ EFFEKTE ANNULLIERT (STATUS_DISABLED)"
			}
			fmt.Fprintf(&b, "- [%s | %s%s] %s\n", locLabel(ocgcore.LocationSZone, uint32(i)), stateTag, extras, c.cardBrief(st.Code, lang))
		}
	}
	if stMonsterCount > 0 {
		fmt.Fprintf(&b, "- (Hinweis: Aktuell liegen %d offene Monsterkarte(n) als Permanente Zauber in deiner S/T-Zone.)\n", stMonsterCount)
	}
	if !hasOwn {
		b.WriteString("- (keine eigenen Monster oder S/T-Karten auf dem Feld)\n")
	}

	// Player 0 Extra Deck (ALL unique cards with counts & full text)
	if len(s.Players[0].Extra) > 0 {
		b.WriteString("\n=== DEIN EXTRA DECK (ALLE verfügbaren Spezialmonster) ===\n")
		c.writeGroupedCards(&b, s.Players[0].Extra, lang, true)
	}

	// Player 0 Graveyard (include compact effect text so GY banish effects like Angelechy/Branded/Blue-Eyes are ALWAYS visible!)
	if len(s.Players[0].Grave) > 0 {
		b.WriteString("\n=== DEIN FRIEDHOF (inkl. Friedhofseffekte) ===\n")
		var gyOrder []uint32
		gyCounts := map[uint32]int{}
		for _, gc := range s.Players[0].Grave {
			if gc.Hidden || gc.Code == 0 {
				continue
			}
			if gyCounts[gc.Code] == 0 {
				gyOrder = append(gyOrder, gc.Code)
			}
			gyCounts[gc.Code]++
		}
		for _, code := range gyOrder {
			prefix := ""
			if gyCounts[code] > 1 {
				prefix = fmt.Sprintf("%d× ", gyCounts[code])
			}
			fmt.Fprintf(&b, "- %s%s\n", prefix, c.cardDeckEntry(code, lang))
		}
	}
	if len(s.Players[0].Banished) > 0 {
		b.WriteString("\n=== DEINE VERBANNTEN KARTEN ===\n")
		c.writeGroupedCards(&b, s.Players[0].Banished, lang, false)
	}

	// Player 0 Remaining Main Deck (sorted multiset — exact search targets for Toon World, Pot, etc.!)
	if len(s.Players[0].Deck) > 0 {
		fmt.Fprintf(&b, "\n=== DEIN VERBLEIBENDES MAIN DECK (%d Karten — verfügbare Suchziele, keine Zugreihenfolge) ===\n", len(s.Players[0].Deck))
		b.WriteString("(Such-Regel: „1 ‚X‘-Karte“ sucht NUR Karten mit „X“ im NAMEN/[Archetype]; „erwähnt ‚Y‘“ gilt NUR für Effekte, die Karten suchen, die ‚Y‘ erwähnen!)\n")
		var order []uint32
		counts := map[uint32]int{}
		for _, code := range s.Players[0].Deck {
			if counts[code] == 0 {
				order = append(order, code)
			}
			counts[code]++
		}
		for _, code := range order {
			fmt.Fprintf(&b, "- %d× %s\n", counts[code], c.cardDeckEntry(code, lang))
		}
	}

	// Opponent Field, Graveyard, Banished
	fmt.Fprintf(&b, "\n=== GEGNER (BOT) — Handkarten: %d, Deck: %d, Extra Deck: %d ===\n",
		len(s.Players[1].Hand), s.Players[1].DeckCount, s.Players[1].ExtraCount)
	hasOpp := false
	for i, m := range s.Players[1].MZone {
		if m != nil {
			hasOpp = true
			colTag := ""
			if col := boardCol(1, ocgcore.LocationMZone, uint32(i)); col > 0 {
				colTag = fmt.Sprintf(" | Spalte %d", col)
			}
			if m.Hidden {
				fmt.Fprintf(&b, "- [%s%s] Verdecktes Monster in Verteidigung\n", locLabel(ocgcore.LocationMZone, uint32(i)), colTag)
			} else {
				pos := "Offene ATK"
				if m.Position&ocgcore.PosDefense != 0 {
					pos = "Offene DEF"
				}
				extras := colTag
				if len(m.Overlays) > 0 {
					extras += fmt.Sprintf(" | Xyz-Material: %d", len(m.Overlays))
				}
				if m.Counters > 0 {
					extras += fmt.Sprintf(" | Zählmarken: %d", m.Counters)
				}
				if m.Disabled {
					extras += " | ⚠️ EFFEKTE ANNULLIERT"
				}
				fmt.Fprintf(&b, "- [%s | %s | aktuell %d/%d%s] %s\n", locLabel(ocgcore.LocationMZone, uint32(i)), pos, m.Attack, m.Defense, extras, c.cardBrief(m.Code, lang))
			}
		}
	}
	for i, st := range s.Players[1].SZone {
		if st != nil {
			hasOpp = true
			colTag := ""
			if col := boardCol(1, ocgcore.LocationSZone, uint32(i)); col > 0 {
				colTag = fmt.Sprintf(" | Spalte %d", col)
			}
			if st.Hidden {
				fmt.Fprintf(&b, "- [%s%s] Verdeckte gegnerische Zauber/Falle\n", locLabel(ocgcore.LocationSZone, uint32(i)), colTag)
			} else {
				fmt.Fprintf(&b, "- [%s | offen%s%s] %s\n", locLabel(ocgcore.LocationSZone, uint32(i)), colTag, func() string {
					if st.Disabled {
						return " | ⚠️ EFFEKTE ANNULLIERT"
					}
					return ""
				}(), c.cardBrief(st.Code, lang))
			}
		}
	}
	if !hasOpp {
		b.WriteString("(leeres gegnerisches Feld — ab Zug 2 kann JEDES eigene Angriffsmonster direkt angreifen!)\n")
	} else {
		oppHasMonsters := false
		for _, m := range s.Players[1].MZone {
			if m != nil {
				oppHasMonsters = true
				break
			}
		}
		if !oppHasMonsters {
			b.WriteString("(GEGNER HAT KEINE MONSTER — ab Zug 2 kann JEDES eigene Angriffsmonster direkt angreifen!)\n")
		}
	}
	if len(s.Players[1].Grave) > 0 {
		b.WriteString("\n=== GEGNER-FRIEDHOF ===\n")
		c.writeGroupedCards(&b, s.Players[1].Grave, lang, false)
	}
	if len(s.Players[1].Banished) > 0 {
		b.WriteString("\n=== GEGNER-VERBANNT ===\n")
		c.writeGroupedCards(&b, s.Players[1].Banished, lang, false)
	}
	if len(s.Players[1].Extra) > 0 {
		b.WriteString("\n=== GEGNER-OFFENES EXTRA DECK (Pendelmonster) ===\n")
		c.writeGroupedCards(&b, s.Players[1].Extra, lang, false)
	}

	// Persistent Activation Usage Tracking (immune to 80-entry log truncation!)
	if len(s.ActivationStats) > 0 {
		b.WriteString("\n=== AKTIVIERUNGS-ZÄHLER (GESAMTES DUELL — für „1x pro Zug“ / „3x pro Duell“-Limits!) ===\n")
		for _, st := range s.ActivationStats {
			who := "Du"
			if st.Player == 1 {
				who = "Bot"
			}
			fmt.Fprintf(&b, "- %s (%s): %d× im Duell aktiviert (davon %d× in diesem Zug %d)\n",
				c.cardName(st.Code, lang), who, st.DuelCount, st.TurnCount, s.Turn)
		}
	}

	// Recent Timeline from s.RecentLogs
	if len(s.RecentLogs) > 0 {
		var thisTurnEvents []string
		for _, l := range s.RecentLogs {
			if l.Turn == s.Turn && l.Kind != "phase" && l.Kind != "turn" {
				thisTurnEvents = append(thisTurnEvents, fmt.Sprintf("[%s] %s", l.Phase, l.TextDE))
			}
		}
		if len(thisTurnEvents) > 0 {
			fmt.Fprintf(&b, "\n=== BEREITS IN DIESEM ZUG (ZUG %d) PASSIERT ===\n", s.Turn)
			for _, ev := range thisTurnEvents {
				fmt.Fprintf(&b, "- %s\n", ev)
			}
		}

		b.WriteString("\n=== LETZTE EREIGNISSE ===\n")
		start := len(s.RecentLogs) - 18
		if start < 0 {
			start = 0
		}
		for _, l := range s.RecentLogs[start:] {
			fmt.Fprintf(&b, "- [T%d %s] %s\n", l.Turn, l.Phase, l.TextDE)
		}
	}
	return b.String()
}

// ExplainCard returns a cached, ultra-short 2-4 bullet plain-language summary of a single card.
func (c *Coach) ExplainCard(ctx context.Context, cardID uint32, lang string) (Response, error) {
	if !c.Enabled() {
		return Response{Enabled: false, Advice: "KI-Coach nicht konfiguriert."}, nil
	}
	if lang != "en" {
		lang = "de"
	}
	cacheKey := fmt.Sprintf("%d:%s", cardID, lang)
	if v, ok := c.cardCache.Load(cacheKey); ok {
		return Response{Enabled: true, Advice: v.(string), Model: c.model}, nil
	}

	m, ok := c.cat.Get(cardID)
	if !ok {
		return Response{}, fmt.Errorf("card not found")
	}
	name := m.NameDE
	desc := m.DescDE
	if lang == "en" || name == "" {
		name = m.NameEN
		desc = m.DescEN
	}

	sys := "Fasse diese Yu-Gi-Oh!-Karte für einen Anfänger extrem kurz in 2–4 knappen Stichpunkten auf Deutsch zusammen (• Was sie macht, • Wann man sie nutzt / Kosten, • Besonderheit). Kein Roman, keine Einleitung!"
	if lang == "en" {
		sys = "Summarize this Yu-Gi-Oh! card for a beginner in 2–4 ultra-short bullet points (• What it does, • When/cost to use it, • Key tip). No intro, no fluff!"
	}

	call := func(includeEffort bool) (*http.Response, []byte, error) {
		payload := map[string]any{
			"model": c.model,
			"messages": []map[string]string{
				{"role": "system", "content": sys},
				{"role": "user", "content": fmt.Sprintf("Karte: %s\nText: %s", name, desc)},
			},
			"temperature": 0.2,
			"max_tokens":  2000,
		}
		if includeEffort {
			payload["reasoning_effort"] = "low"
		}
		raw, _ := json.Marshal(payload)
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(raw))
		if err != nil {
			return nil, nil, err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
		resp, err := c.client.Do(httpReq)
		if err != nil {
			return nil, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return resp, body, nil
	}

	resp, body, err := call(true)
	if err != nil {
		return Response{}, err
	}
	if resp.StatusCode == http.StatusBadRequest {
		resp, body, err = call(false)
		if err != nil {
			return Response{}, err
		}
	}
	if resp.StatusCode != http.StatusOK {
		return Response{}, fmt.Errorf("llm status %d", resp.StatusCode)
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content          string `json:"content"`
				ReasoningContent string `json:"reasoning_content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil || len(parsed.Choices) == 0 {
		return Response{}, fmt.Errorf("unexpected llm response")
	}
	advice := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if advice == "" {
		advice = strings.TrimSpace(parsed.Choices[0].Message.ReasoningContent)
	}
	if advice != "" {
		c.cardCache.Store(cacheKey, advice)
	}
	return Response{Enabled: true, Advice: advice, Model: c.model}, nil
}
