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
		client:  &http.Client{Timeout: 60 * time.Second},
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
		sysPrompt = `You are a sharp, beginner-friendly Yu-Gi-Oh! Master Rule 5 coach with FULL knowledge of the board, chain, graveyards, banished zones, Extra Deck, remaining Main Deck search targets, and exact legal actions.
STRICT GROUND-TRUTH RULES:
1. NEVER invent or suggest an action that is NOT listed under "LEGAL ACTIONS RIGHT NOW"! If a card on the field/hand is NOT in LEGAL ACTIONS, its effect was already used this turn/duel or its timing/condition is NOT met right now — never tell the player to click it!
2. DIRECT ATTACK RULE: A monster can ONLY attack directly if "(DIREKTANGRIFF MÖGLICH!)" is explicitly tagged next to it under "Angreifen mit"! Being a Toon monster alone does NOT automatically allow direct attacks (e.g. Evil Box / Funny Dark Rabbit have NO direct-attack text!). NEVER suggest attacking a stronger face-up monster unless it actually wins or triggers a worthwhile effect.
3. ALWAYS read the ACTIVE CHAIN, CURRENT PROMPT KIND, PHASE, ALREADY-USED EFFECTS THIS TURN/DUEL, REMAINING MAIN DECK, EXTRA DECK, and BOTH GRAVEYARDS before answering!
3. When recommending search/mill/deck effects (e.g. Toon World, Pot of Prosperity), ONLY name real cards that are listed in "YOUR REMAINING MAIN DECK"!
4. Cover ALL available options clearly AND concisely (short bullet points, no walls of text):
   - If a popup prompt is active (effectyn / yesno / chain / card / option / position):
     • **What's happening:** 1 crisp sentence explaining the exact trigger/chain.
     • **Your options:** 1 short bullet for EACH legal choice (e.g. **YES:** exact consequence vs. **NO:** exact consequence, or each selectable card/option).
     • **Recommendation:** Clear best pick + 1-line reason.
   - If it's your normal turn (idle / battle):
     • **Best Move:** 1–3 exact numbered clicks (**Card** → **Button** / **Deck or Extra Deck target**).
     • **All Other Legal Options:** 1 short bullet per remaining legal action/line (Hand, Field, Extra Deck, GY, Battle/End Phase) with a quick 1-line verdict so the player understands EVERY option they have.
     • **Tip:** Max 1 short line (e.g. keep Handtrap / enemy threat in GY or field).`
	} else {
		sysPrompt = `Du bist ein extrem präziser, anfängerfreundlicher Yu-Gi-Oh! Master-Rule-5-Coach mit VOLLSTÄNDIGEM Überblick über Spielfeld, Kette, Friedhöfe, Verbannt, Extra Deck, verbleibendes Main Deck (Suchziele) und die exakt legalen Aktionen.
STRIKTE FAKTEN-REGELN:
1. Erfinde NIEMALS eine Aktion, die NICHT unter „LEGALE AKTIONEN GENAU JETZT“ steht! Wenn eine Karte auf dem Feld/der Hand dort NICHT bei „Aktivieren“ steht, wurde ihr Effekt in diesem Zug/Duell bereits genutzt oder ihre Bedingung/Phase passt gerade NICHT — sage dem Spieler niemals, er soll sie aktivieren!
2. DIREKTANGRIFF-REGEL: Ein Monster darf NUR dann direkt angreifen, wenn bei „Angreifen mit“ explizit „(DIREKTANGRIFF MÖGLICH!)“ steht! Allein „Toon-Monster“ zu sein erlaubt KEINEN Direktangriff (z. B. Böse Box / Lustiges finsteres Kaninchen haben keinen Direktangriff-Effekt!). Empfiehl niemals einen Selbstmord-Angriff in ein stärkeres offenes Monster!
3. Prüfe VOR deiner Antwort IMMER: AKTUELLE KETTE, AKTUELLES POPUP/PROMPT-TYP, PHASE, BEREITS GENUTZTE EFFEKTE (dieser Zug & Duell-Zähler), DEIN VERBLEIBENDES MAIN DECK, DEIN EXTRA DECK sowie BEIDE FRIEDHÖFE & VERBANNT!
3. Wenn du einen Sucheffekt (z. B. Perfekte Toon-Welt, Toon-Inhaltsverzeichnis, Topf des Wohlstands) empfiehlst, nenne IMMER konkrete Karten, die wirklich noch in „DEIN VERBLEIBENDES MAIN DECK“ enthalten sind!
4. Erkläre ALLE verfügbaren Optionen klar, vollständig und dennoch kurz in Stichpunkten (keine Textwände):
   - Falls gerade ein Entscheidungs-Popup offen ist (effectyn / yesno / chain / card / option / position):
     • **Was passiert gerade?** 1 knackiger Satz zur exakten Kette/Auslöser-Karte.
     • **Deine Optionen:** 1 kurzer Stichpunkt für JEDE Wahlmöglichkeit (z. B. **JA:** genau was passiert vs. **NEIN:** genau was passiert, bzw. jede wählbare Karte/Option).
     • **Empfehlung:** Klare Wahl + 1 kurze Begründung.
   - Falls du normal am Zug bist (idle / battle):
     • **Bester Zug:** 1–3 exakte Klick-Schritte (**Karte** → **Button** / konkretes Such- oder Extra-Deck-Ziel).
     • **Alle weiteren Optionen:** 1 kurzer Stichpunkt pro verbleibender legaler Aktion (Hand, Feld, Extra Deck, Friedhof, Battle/End Phase) mit kurzer Einordnung, damit der Spieler ALLE seine Möglichkeiten versteht.
     • **Tipp:** Max. 1 kurze Zeile (z. B. Handfalle aufheben / Gefahr im gegnerischen Feld oder Friedhof beachten).`
	}

	summary := c.summarizeBoard(req.State, lang)
	userPrompt := summary
	if strings.TrimSpace(req.Question) != "" {
		userPrompt += "\n\nFrage des Spielers / User question: " + req.Question
	} else if lang == "en" {
		userPrompt += "\n\nExplain what is happening right now, cover ALL my available options briefly, and tell me the exact best move to click."
	} else {
		userPrompt += "\n\nErkläre kurz was gerade los ist, zeige mir ALLE meine aktuellen Optionen mit kurzer Einschätzung und sag mir genau, was ich als Bestes klicken soll."
	}

	sendReq := func(includeEffort bool) (*http.Response, []byte, error) {
		payload := map[string]any{
			"model": c.model,
			"messages": []map[string]string{
				{"role": "system", "content": sysPrompt},
				{"role": "user", "content": userPrompt},
			},
			"temperature": 0.25,
			"max_tokens":  6000,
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

	resp, body, err := sendReq(true)
	if err != nil {
		return Response{}, err
	}
	// Fallback without reasoning_effort if a custom model endpoint rejects the parameter
	if resp.StatusCode == http.StatusBadRequest {
		resp, body, err = sendReq(false)
		if err != nil {
			return Response{}, err
		}
	}
	if resp.StatusCode != http.StatusOK {
		return Response{}, fmt.Errorf("llm status %d: %s", resp.StatusCode, string(body))
	}

	var parsed struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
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
	if advice == "" {
		return Response{}, fmt.Errorf("empty llm response (finish_reason=%s)", parsed.Choices[0].FinishReason)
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
		return fmt.Sprintf("%s (Lv/R/L %d, ATK %d/DEF %d): %s", name, m.Level, m.ATK, m.DEF, desc)
	}
	return fmt.Sprintf("%s: %s", name, desc)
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
	if lang == "en" || name == "" {
		name = m.NameEN
	}
	if m.Type&ocgcore.TypeMonster != 0 {
		return fmt.Sprintf("%s (Monster, Lv/R/L %d, ATK %d/DEF %d)", name, m.Level, m.ATK, m.DEF)
	}
	if m.Type&ocgcore.TypeField != 0 {
		return fmt.Sprintf("%s (Feldzauber)", name)
	}
	if m.Type&ocgcore.TypeQuickPlay != 0 {
		return fmt.Sprintf("%s (Schnellzauber)", name)
	}
	if m.Type&ocgcore.TypeSpell != 0 {
		return fmt.Sprintf("%s (Zauber)", name)
	}
	if m.Type&ocgcore.TypeTrap != 0 {
		return fmt.Sprintf("%s (Falle)", name)
	}
	return name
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
			fmt.Fprintf(&b, "- Wähle %d freie Zone(n) auf dem Spielfeld.\n", p.PlaceCount)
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
			lbl := fmt.Sprintf("Wählbare Karten (wähle %d bis %d)", p.Min, p.Max)
			if p.Kind == "sum" {
				lbl = fmt.Sprintf("Materialien für Zielsumme %d", p.TargetSum)
			}
			listPromptCards(lbl, p.Cards, true)
		}
		if p.Kind == "idle" || p.Kind == "battle" {
			b.WriteString("HINWEIS: Jede Karte auf Feld/Hand/Friedhof, die OBEN NICHT unter „Aktivieren“ oder „Spezialbeschwören“ steht, kann JETZT NICHT aktiviert werden (Effekt bereits genutzt oder Bedingung nicht erfüllt)!\n")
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

	// Player 0 Field (full zone, position, ATK/DEF, overlays, counters, full text)
	b.WriteString("\n=== DEIN SPIELFELD ===\n")
	hasOwn := false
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
			fmt.Fprintf(&b, "- [%s | %s | aktuell %d/%d%s] %s\n", locLabel(ocgcore.LocationMZone, uint32(i)), pos, m.Attack, m.Defense, extras, c.cardBrief(m.Code, lang))
		}
	}
	for i, st := range s.Players[0].SZone {
		if st != nil {
			hasOwn = true
			stateTag := "offen"
			if st.Position&ocgcore.PosFaceDown != 0 {
				stateTag = "verdeckt gesetzt"
			}
			extras := ""
			if st.Counters > 0 {
				extras += fmt.Sprintf(" | Zählmarken: %d", st.Counters)
			}
			fmt.Fprintf(&b, "- [%s | %s%s] %s\n", locLabel(ocgcore.LocationSZone, uint32(i)), stateTag, extras, c.cardBrief(st.Code, lang))
		}
	}
	if !hasOwn {
		b.WriteString("(leer)\n")
	}

	// Player 0 Extra Deck (ALL unique cards with counts & full text)
	if len(s.Players[0].Extra) > 0 {
		b.WriteString("\n=== DEIN EXTRA DECK (ALLE verfügbaren Spezialmonster) ===\n")
		c.writeGroupedCards(&b, s.Players[0].Extra, lang, true)
	}

	// Player 0 Graveyard & Banished (with full texts so GY/banished effects are never missed)
	if len(s.Players[0].Grave) > 0 {
		b.WriteString("\n=== DEIN FRIEDHOF ===\n")
		c.writeGroupedCards(&b, s.Players[0].Grave, lang, true)
	}
	if len(s.Players[0].Banished) > 0 {
		b.WriteString("\n=== DEINE VERBANNTEN KARTEN ===\n")
		c.writeGroupedCards(&b, s.Players[0].Banished, lang, true)
	}

	// Player 0 Remaining Main Deck (sorted multiset — exact search targets for Toon World, Pot, etc.!)
	if len(s.Players[0].Deck) > 0 {
		fmt.Fprintf(&b, "\n=== DEIN VERBLEIBENDES MAIN DECK (%d Karten — verfügbare Suchziele, keine Zugreihenfolge) ===\n", len(s.Players[0].Deck))
		var order []uint32
		counts := map[uint32]int{}
		for _, code := range s.Players[0].Deck {
			if counts[code] == 0 {
				order = append(order, code)
			}
			counts[code]++
		}
		for _, code := range order {
			fmt.Fprintf(&b, "- %d× %s\n", counts[code], c.cardShortTag(code, lang))
		}
	}

	// Opponent Field, Graveyard, Banished
	fmt.Fprintf(&b, "\n=== GEGNER (BOT) — Handkarten: %d, Deck: %d, Extra Deck: %d ===\n",
		len(s.Players[1].Hand), s.Players[1].DeckCount, s.Players[1].ExtraCount)
	hasOpp := false
	for i, m := range s.Players[1].MZone {
		if m != nil {
			hasOpp = true
			if m.Hidden {
				fmt.Fprintf(&b, "- [%s] Verdecktes Monster in Verteidigung\n", locLabel(ocgcore.LocationMZone, uint32(i)))
			} else {
				pos := "Offene ATK"
				if m.Position&ocgcore.PosDefense != 0 {
					pos = "Offene DEF"
				}
				extras := ""
				if len(m.Overlays) > 0 {
					extras += fmt.Sprintf(" | Xyz-Material: %d", len(m.Overlays))
				}
				if m.Counters > 0 {
					extras += fmt.Sprintf(" | Zählmarken: %d", m.Counters)
				}
				fmt.Fprintf(&b, "- [%s | %s | aktuell %d/%d%s] %s\n", locLabel(ocgcore.LocationMZone, uint32(i)), pos, m.Attack, m.Defense, extras, c.cardBrief(m.Code, lang))
			}
		}
	}
	for i, st := range s.Players[1].SZone {
		if st != nil {
			hasOpp = true
			if st.Hidden {
				fmt.Fprintf(&b, "- [%s] Verdeckte gegnerische Zauber/Falle\n", locLabel(ocgcore.LocationSZone, uint32(i)))
			} else {
				fmt.Fprintf(&b, "- [%s | offen] %s\n", locLabel(ocgcore.LocationSZone, uint32(i)), c.cardBrief(st.Code, lang))
			}
		}
	}
	if !hasOpp {
		b.WriteString("(leeres gegnerisches Feld)\n")
	}
	if len(s.Players[1].Grave) > 0 {
		b.WriteString("\n=== GEGNER-FRIEDHOF ===\n")
		c.writeGroupedCards(&b, s.Players[1].Grave, lang, true)
	}
	if len(s.Players[1].Banished) > 0 {
		b.WriteString("\n=== GEGNER-VERBANNT ===\n")
		c.writeGroupedCards(&b, s.Players[1].Banished, lang, false)
	}

	// Activation Usage Tracking (this turn + whole duel, per player!) + Recent Timeline from s.RecentLogs
	if len(s.RecentLogs) > 0 {
		type actKey struct {
			who  string
			code uint32
		}
		duelActs := map[actKey]int{}
		turnActs := map[actKey]int{}
		var actOrder []actKey
		var thisTurnEvents []string

		for _, l := range s.RecentLogs {
			if l.Kind == "chain" && l.CardCode != 0 {
				who := "Du"
				if strings.Contains(l.TextDE, "Bot aktiviert") {
					who = "Bot"
				}
				k := actKey{who: who, code: l.CardCode}
				if duelActs[k] == 0 {
					actOrder = append(actOrder, k)
				}
				duelActs[k]++
				if l.Turn == s.Turn {
					turnActs[k]++
				}
			}
			if l.Turn == s.Turn && l.Kind != "phase" && l.Kind != "turn" {
				thisTurnEvents = append(thisTurnEvents, fmt.Sprintf("[%s] %s", l.Phase, l.TextDE))
			}
		}

		if len(actOrder) > 0 {
			b.WriteString("\n=== AKTIVIERUNGS-ZÄHLER (für „1x pro Zug“ / „3x pro Duell“-Limits!) ===\n")
			for _, k := range actOrder {
				fmt.Fprintf(&b, "- %s (%s): %d× im Duell aktiviert (davon %d× in diesem Zug %d)\n",
					c.cardName(k.code, lang), k.who, duelActs[k], turnActs[k], s.Turn)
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
