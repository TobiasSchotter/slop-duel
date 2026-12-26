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
	"time"

	"github.com/TobiasSchotter/slop-duel/internal/catalog"
	"github.com/TobiasSchotter/slop-duel/internal/duel"
	"github.com/TobiasSchotter/slop-duel/internal/ocgcore"
)

// Coach talks to an optional OpenAI-compatible LLM endpoint (e.g. Hetzner Inference API)
// with full ground-truth card effect texts and currently legal actions so advice is accurate
// and genuinely helpful for beginners.
type Coach struct {
	cat     *catalog.Catalog
	baseURL string
	apiKey  string
	model   string
	client  *http.Client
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
		sysPrompt = `You are a friendly, super-clear Yu-Gi-Oh! Master Rule 5 coach guiding a returning beginner.
Rules for your reply:
- ONLY reference cards and actions that actually exist in the provided BOARD STATE and LEGAL ACTIONS list! Never invent cards or illegal plays.
- Be concrete and actionable: tell the player EXACTLY which card to click and which action button to pick (e.g., "1. Click **Sage with Eyes of Blue** in your hand -> **Normal Summon** to search...").
- Explain briefly WHY in simple terms (no jargon without explaining it).
- Keep answers clearly structured with short numbered steps (1–5), thorough enough so multi-step combos and Extra Deck summons make complete sense.`
	} else {
		sysPrompt = `Du bist ein freundlicher, geduldiger Yu-Gi-Oh! Master-Rule-5-Coach für einen Wiedereinsteiger.
Wichtige Regeln für deine Antwort:
- Nenne NUR Karten und Aktionen, die wirklich im gelieferten SPIELFELD-ZUSTAND und unter LEGALE AKTIONEN stehen! Erfinde niemals Karten oder illegale Züge.
- Sei super konkret und Schritt-für-Schritt: Sag genau, auf welche Karte der Spieler klicken und welchen Button er wählen soll (z. B. „1. Klicke auf **Weiser mit den blauen Augen** auf deiner Hand → **Normalbeschwören**, um...“).
- Erkläre kurz und verständlich WARUM (ohne unverständlichen Profi-Jargon).
- Antworte auf Deutsch, klar strukturiert mit kurzen Stichpunkten oder konkreten Schritten (1–5), gerne ausführlich genug, damit auch mehrstufige Kombos und Extra-Deck-Beschwörungen verständlich sind.`
	}

	summary := c.summarizeBoard(req.State, lang)
	userPrompt := summary
	if strings.TrimSpace(req.Question) != "" {
		userPrompt += "\n\nFrage des Spielers / User question: " + req.Question
	} else if lang == "en" {
		userPrompt += "\n\nWhat is the current situation and what exact move(s) should I make right now?"
	} else {
		userPrompt += "\n\nWas ist gerade los und welche genauen Züge soll ich jetzt als Nächstes machen?"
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
	desc = strings.ReplaceAll(desc, "\n", " ")
	if len(desc) > 260 {
		desc = desc[:260] + "…"
	}
	if m.Type&ocgcore.TypeMonster != 0 {
		return fmt.Sprintf("%s (Lv/R/L %d, ATK %d/DEF %d): %s", name, m.Level, m.ATK, m.DEF, desc)
	}
	return fmt.Sprintf("%s: %s", name, desc)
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
	fmt.Fprintf(&b, "Deine LP: %d | Gegner-LP: %d\n", s.Players[0].LP, s.Players[1].LP)

	// Player 0 Hand with full effect texts
	b.WriteString("\n=== DEINE HANDKARTEN ===\n")
	if len(s.Players[0].Hand) == 0 {
		b.WriteString("(leer)\n")
	}
	for _, card := range s.Players[0].Hand {
		fmt.Fprintf(&b, "- %s\n", c.cardBrief(card.Code, lang))
	}

	// Player 0 Field
	b.WriteString("\n=== DEIN SPIELFELD ===\n")
	hasOwn := false
	for _, m := range s.Players[0].MZone {
		if m != nil {
			hasOwn = true
			pos := "ATK"
			if m.Position&ocgcore.PosDefense != 0 {
				pos = "DEF"
			}
			fmt.Fprintf(&b, "- Monster [%s %d/%d]: %s\n", pos, m.Attack, m.Defense, c.cardBrief(m.Code, lang))
		}
	}
	for _, st := range s.Players[0].SZone {
		if st != nil {
			hasOwn = true
			stateTag := "offen"
			if st.Position&ocgcore.PosFaceDown != 0 {
				stateTag = "verdeckt gesetzt"
			}
			fmt.Fprintf(&b, "- Zauber/Falle (%s): %s\n", stateTag, c.cardBrief(st.Code, lang))
		}
	}
	if !hasOwn {
		b.WriteString("(leer)\n")
	}

	// Player 0 Extra Deck (summary of unique bosses)
	if len(s.Players[0].Extra) > 0 {
		b.WriteString("\n=== DEIN EXTRA DECK (verfügbare Spezialmonster) ===\n")
		seen := map[uint32]bool{}
		count := 0
		for _, ex := range s.Players[0].Extra {
			if seen[ex.Code] || count >= 8 {
				continue
			}
			seen[ex.Code] = true
			count++
			fmt.Fprintf(&b, "- %s\n", c.cardBrief(ex.Code, lang))
		}
	}

	// Player 0 Graveyard
	if len(s.Players[0].Grave) > 0 {
		b.WriteString("\n=== DEIN FRIEDHOF ===\n")
		for _, g := range s.Players[0].Grave {
			fmt.Fprintf(&b, "- %s\n", g.NameDE)
		}
	}

	// Opponent Field
	fmt.Fprintf(&b, "\n=== GEGNER (BOT) — Handkarten: %d, Extra Deck: %d ===\n", len(s.Players[1].Hand), s.Players[1].ExtraCount)
	hasOpp := false
	for _, m := range s.Players[1].MZone {
		if m != nil {
			hasOpp = true
			if m.Hidden {
				b.WriteString("- [Verdecktes Monster in Verteidigung]\n")
			} else {
				pos := "ATK"
				if m.Position&ocgcore.PosDefense != 0 {
					pos = "DEF"
				}
				fmt.Fprintf(&b, "- Gegner-Monster [%s %d/%d]: %s\n", pos, m.Attack, m.Defense, c.cardBrief(m.Code, lang))
			}
		}
	}
	for _, st := range s.Players[1].SZone {
		if st != nil {
			hasOpp = true
			if st.Hidden {
				b.WriteString("- [Verdeckte gegnerische Zauber/Falle]\n")
			} else {
				fmt.Fprintf(&b, "- Gegner-Zauber/Falle: %s\n", c.cardBrief(st.Code, lang))
			}
		}
	}
	if !hasOpp {
		b.WriteString("(leeres gegnerisches Feld)\n")
	}

	// EXACT Legal Actions right now!
	if s.Prompt != nil && s.Prompt.Player == 0 {
		p := s.Prompt
		fmt.Fprintf(&b, "\n=== LEGALE AKTIONEN, DIE DU GENAU JETZT KLICKEN KANNST (Prompt: %s) ===\n", p.Kind)
		listNames := func(label string, cards []duel.PromptCard) {
			if len(cards) == 0 {
				return
			}
			names := make([]string, 0, len(cards))
			for _, pc := range cards {
				n := pc.NameDE
				if lang == "en" {
					n = pc.NameEN
				}
				if pc.EffectText != "" {
					n += " (" + pc.EffectText + ")"
				}
				names = append(names, n)
			}
			fmt.Fprintf(&b, "- %s: %s\n", label, strings.Join(names, ", "))
		}
		listNames("Normalbeschwören", p.Summons)
		listNames("Spezialbeschwören (inkl. Extra Deck)", p.SpSummons)
		listNames("Aktivieren", p.Activates)
		listNames("Monster verdeckt setzen", p.MSets)
		listNames("Zauber/Falle verdeckt setzen", p.SSets)
		listNames("Position wechseln", p.Repos)
		listNames("Angreifen mit", p.Attacks)
		if p.CanToBP {
			b.WriteString("- Button verfügbar: Battle Phase starten\n")
		}
		if p.CanToM2 {
			b.WriteString("- Button verfügbar: Main Phase 2\n")
		}
		if p.CanToEP {
			b.WriteString("- Button verfügbar: Zug beenden\n")
		}
		if len(p.Options) > 0 {
			for _, opt := range p.Options {
				fmt.Fprintf(&b, "- Option %d: %s\n", opt.Index+1, opt.TextDE)
			}
		}
		if len(p.Cards) > 0 {
			listNames("Auswählbare Zielkarten", p.Cards)
		}
	} else {
		b.WriteString("\n(Aktuell ist der Bot am Zug oder verarbeitet eine Aktion.)\n")
	}

	// Recent log events
	if len(s.RecentLogs) > 0 {
		b.WriteString("\n=== LETZTE EREIGNISSE ===\n")
		start := len(s.RecentLogs) - 8
		if start < 0 {
			start = 0
		}
		for _, l := range s.RecentLogs[start:] {
			fmt.Fprintf(&b, "- [T%d %s] %s\n", l.Turn, l.Phase, l.TextDE)
		}
	}
	return b.String()
}
