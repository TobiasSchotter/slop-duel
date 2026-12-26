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

	"github.com/TobiasSchotter/slop-duel/internal/duel"
)

// Coach talks to an optional OpenAI-compatible LLM endpoint (e.g. Hetzner Inference API)
// to explain the current board state, recent plays, or recommended beginner moves.
type Coach struct {
	baseURL string
	apiKey  string
	model   string
	client  *http.Client
}

func NewFromEnv() *Coach {
	base := strings.TrimRight(os.Getenv("LLM_BASE_URL"), "/")
	if base == "" {
		base = "https://inference.hetzner.com/v1"
	}
	model := os.Getenv("LLM_MODEL")
	if model == "" {
		model = "zai-org/GLM-5.3-Flash"
	}
	return &Coach{
		baseURL: base,
		apiKey:  os.Getenv("LLM_API_KEY"),
		model:   model,
		client:  &http.Client{Timeout: 25 * time.Second},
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

	langInstr := "Antworte auf Deutsch, freundlich, anfängerfreundlich und sehr kompakt (max. 5 kurze Stichpunkte oder Sätze)."
	if req.Lang == "en" {
		langInstr = "Reply in English, friendly, beginner-oriented, and very concise (max 5 short bullet points or sentences)."
	}

	sysPrompt := "You are a patient Yu-Gi-Oh! Master Rule 5 coach helping a returning beginner understand the current duel board and pick good plays. Never invent cards that aren't in the provided board state. " + langInstr
	summary := summarizeBoard(req.State)
	userPrompt := summary
	if strings.TrimSpace(req.Question) != "" {
		userPrompt += "\n\nUser question: " + req.Question
	} else if req.Lang == "en" {
		userPrompt += "\n\nExplain briefly what is happening right now and suggest my best next move."
	} else {
		userPrompt += "\n\nErkläre kurz was gerade passiert und schlage meinen besten nächsten Zug vor."
	}

	payload := map[string]any{
		"model": c.model,
		"messages": []map[string]string{
			{"role": "system", "content": sysPrompt},
			{"role": "user", "content": userPrompt},
		},
		"temperature": 0.3,
		"max_tokens":  350,
	}
	raw, _ := json.Marshal(payload)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return Response{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return Response{}, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return Response{}, fmt.Errorf("llm status %d: %s", resp.StatusCode, string(body))
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil || len(parsed.Choices) == 0 {
		return Response{}, fmt.Errorf("unexpected llm response")
	}
	return Response{
		Enabled: true,
		Advice:  strings.TrimSpace(parsed.Choices[0].Message.Content),
		Model:   c.model,
	}, nil
}

func summarizeBoard(s *duel.BoardState) string {
	if s == nil {
		return "No active duel."
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Turn %d (Active Player: %d, Phase: %s)\n", s.Turn, s.TurnPlayer, s.PhaseName)
	fmt.Fprintf(&b, "Player 0 (Human) LP: %d | Hand: ", s.Players[0].LP)
	for _, c := range s.Players[0].Hand {
		fmt.Fprintf(&b, "[%s (%s)] ", c.NameDE, c.NameEN)
	}
	b.WriteString("\nPlayer 0 Monsters: ")
	for _, m := range s.Players[0].MZone {
		if m != nil {
			fmt.Fprintf(&b, "%s (ATK %d / DEF %d, pos=%d); ", m.NameDE, m.Attack, m.Defense, m.Position)
		}
	}
	b.WriteString("\nPlayer 0 Spells/Traps: ")
	for _, st := range s.Players[0].SZone {
		if st != nil {
			fmt.Fprintf(&b, "%s; ", st.NameDE)
		}
	}
	fmt.Fprintf(&b, "\nPlayer 1 (Bot) LP: %d | Hand cards: %d\nPlayer 1 Monsters: ", s.Players[1].LP, len(s.Players[1].Hand))
	for _, m := range s.Players[1].MZone {
		if m != nil {
			if m.Hidden {
				b.WriteString("[Face-down Monster]; ")
			} else {
				fmt.Fprintf(&b, "%s (ATK %d / DEF %d); ", m.NameDE, m.Attack, m.Defense)
			}
		}
	}
	if s.Prompt != nil {
		fmt.Fprintf(&b, "\nCurrent Prompt (%s): %s", s.Prompt.Kind, s.Prompt.TitleDE)
	}
	if len(s.RecentLogs) > 0 {
		b.WriteString("\nRecent events:\n")
		start := len(s.RecentLogs) - 5
		if start < 0 {
			start = 0
		}
		for _, l := range s.RecentLogs[start:] {
			fmt.Fprintf(&b, "- %s\n", l.TextDE)
		}
	}
	return b.String()
}
