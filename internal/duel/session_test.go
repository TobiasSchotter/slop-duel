package duel_test

import (
	"testing"

	"github.com/TobiasSchotter/slop-duel/internal/ai"
	"github.com/TobiasSchotter/slop-duel/internal/catalog"
	"github.com/TobiasSchotter/slop-duel/internal/decks"
	"github.com/TobiasSchotter/slop-duel/internal/duel"
)

func getDeck(t *testing.T, id string) decks.Deck {
	t.Helper()
	for _, d := range decks.CuratedDecks() {
		if d.ID == id {
			return d
		}
	}
	t.Fatalf("deck %s not found", id)
	return decks.Deck{}
}

func TestBotVsBotMultiDeckSimulation(t *testing.T) {
	cat, err := catalog.Open("../../data/cards_i18n.db", t.TempDir())
	if err != nil {
		t.Fatalf("open catalog: %v", err)
	}
	defer cat.Close()

	matchups := [][2]string{
		{"starter-classic", "starter-synchro"},
		{"starter-xyz", "starter-link"},
		{"iconic-blue-eyes", "iconic-dark-magician"},
		{"meta-toon-ycs2026", "meta-blue-eyes-2026"},
		{"meta-branded-dracotail", "meta-maliss-ignister"},
		{"meta-ryzeal-fiendsmith", "meta-swordsoul"},
	}

	for idx, pair := range matchups {
		d0 := getDeck(t, pair[0])
		d1 := getDeck(t, pair[1])
		seed := uint64(424242 + idx*997)
		bot := ai.New(cat, "advanced", seed)

		sess, err := duel.NewSession(cat, bot, duel.Config{
			PlayerDeckMain:  d0.Main,
			PlayerDeckExtra: d0.Extra,
			BotDeckMain:     d1.Main,
			BotDeckExtra:    d1.Extra,
			Format:          "mr5",
			Difficulty:      "advanced",
			Speed:           "fast",
			Seed:            seed,
			ScriptsDir:      "../../data/scripts",
			BotControlsBoth: true,
		})
		if err != nil {
			t.Fatalf("%v: new session: %v", pair, err)
		}

		st := sess.PumpToNextStop()
		steps := 0
		for st.Winner == nil && steps < 180 {
			if !sess.NeedsBotStep() {
				break
			}
			var acted bool
			st, acted = sess.StepBot()
			if !acted {
				break
			}
			steps++
		}

		t.Logf("Matchup %s vs %s: steps=%d turn=%d LP=[%d, %d] winner=%v logs=%d",
			pair[0], pair[1], steps, st.Turn, st.Players[0].LP, st.Players[1].LP, st.Winner, len(st.RecentLogs))

		if st.Turn < 2 {
			t.Errorf("matchup %v barely progressed (turn=%d, steps=%d)", pair, st.Turn, steps)
		}
		sess.Close()
	}
}

func TestHumanActionsAndPracticeUndo(t *testing.T) {
	cat, err := catalog.Open("../../data/cards_i18n.db", t.TempDir())
	if err != nil {
		t.Fatalf("open catalog: %v", err)
	}
	defer cat.Close()

	d0 := getDeck(t, "starter-classic")
	d1 := getDeck(t, "starter-synchro")
	bot := ai.New(cat, "beginner", 123456)

	sess, err := duel.NewSession(cat, bot, duel.Config{
		PlayerDeckMain:  d0.Main,
		PlayerDeckExtra: d0.Extra,
		BotDeckMain:     d1.Main,
		BotDeckExtra:    d1.Extra,
		Format:          "mr5",
		Difficulty:      "beginner",
		Speed:           "fast",
		Seed:            123456,
		ScriptsDir:      "../../data/scripts",
	})
	if err != nil {
		t.Fatalf("new session: %v", err)
	}
	defer sess.Close()

	initial := sess.PumpToNextStop()
	if initial.Prompt == nil || initial.Prompt.Player != 0 || initial.Prompt.Kind != "idle" {
		t.Fatalf("expected player 0 idle prompt on turn 1, got %+v", initial.Prompt)
	}
	initHandLen := len(initial.Players[0].Hand)
	if initHandLen != 5 {
		t.Fatalf("expected 5 cards in opening hand, got %d", initHandLen)
	}

	// Verify opening hand is actually shuffled (starter-classic has Monsters at front, Traps at back;
	// an unshuffled deck would draw 5 Traps/Spells from the end!)
	hasMonster := false
	for _, c := range initial.Players[0].Hand {
		if c.Type&1 != 0 {
			hasMonster = true
			break
		}
	}
	if !hasMonster {
		t.Fatalf("expected shuffled opening hand to include at least 1 monster, got %+v", initial.Players[0].Hand)
	}

	// End Turn 1 as Player 0
	afterEnd, err := sess.SubmitHumanAction(duel.ActionRequest{Cmd: "to_ep"})
	if err != nil {
		t.Fatalf("submit to_ep: %v", err)
	}
	if !afterEnd.CanUndo {
		t.Fatalf("expected CanUndo=true after human action")
	}

	// Let bot take Turn 2 until Player 0 gets Turn 3 prompt (or chain prompt)
	guard := 0
	for sess.NeedsBotStep() && guard < 40 {
		afterEnd, _ = sess.StepBot()
		guard++
	}
	if afterEnd.Turn < 2 {
		t.Fatalf("expected bot to advance to turn >= 2, got turn %d", afterEnd.Turn)
	}

	// Now Undo! Should restore us right back to Turn 1 Player 0 idle prompt with exact 5-card hand
	undone, err := sess.Undo()
	if err != nil {
		t.Fatalf("undo failed: %v", err)
	}
	if undone.Turn != 1 || undone.Prompt == nil || undone.Prompt.Kind != "idle" || len(undone.Players[0].Hand) != 5 {
		t.Fatalf("undo did not restore Turn 1 state: turn=%d hand=%d prompt=%+v",
			undone.Turn, len(undone.Players[0].Hand), undone.Prompt)
	}
	if undone.Players[0].Hand[0].Code != initial.Players[0].Hand[0].Code {
		t.Fatalf("deterministic seed replay mismatch: got %d want %d",
			undone.Players[0].Hand[0].Code, initial.Players[0].Hand[0].Code)
	}
}

func TestHumanAttackEnemyMonsterTarget(t *testing.T) {
	cat, err := catalog.Open("../../data/cards_i18n.db", t.TempDir())
	if err != nil {
		t.Fatalf("open catalog: %v", err)
	}
	defer cat.Close()

	// Player 0 has Alexandrite Dragon (2000 ATK), Bot has Celtic Guardian (1400 ATK) so Bot defends/survives
	p0Deck := make([]uint32, 40)
	p1Deck := make([]uint32, 40)
	for i := range p0Deck {
		p0Deck[i] = 43096270 // Alexandrite Dragon (2000 ATK)
		p1Deck[i] = 91152256 // Celtic Guardian (1400 ATK / 1200 DEF)
	}
	bot := ai.New(cat, "normal", 77777)
	sess, err := duel.NewSession(cat, bot, duel.Config{
		PlayerDeckMain: p0Deck,
		BotDeckMain:    p1Deck,
		Format:         "mr5",
		Difficulty:     "normal",
		Speed:          "fast",
		Seed:           77777,
		ScriptsDir:     "../../data/scripts",
	})
	if err != nil {
		t.Fatalf("new session: %v", err)
	}
	defer sess.Close()

	st := sess.PumpToNextStop()
	// Turn 1: Player 0 summons Alexandrite Dragon in ATK and ends turn
	st, err = sess.SubmitHumanAction(duel.ActionRequest{Cmd: "summon", Index: 0})
	if err != nil {
		t.Fatalf("t1 summon: %v", err)
	}
	t.Logf("after t1 summon: turn=%d phase=%s prompt=%+v", st.Turn, st.PhaseName, st.Prompt)
	if st.Prompt != nil && st.Prompt.Kind == "place" {
		st, err = sess.SubmitHumanAction(duel.ActionRequest{Places: [][3]uint8{{0, 0x04, 2}}})
		if err != nil {
			t.Fatalf("t1 place: %v", err)
		}
	}
	st, err = sess.SubmitHumanAction(duel.ActionRequest{Cmd: "to_ep"})
	if err != nil {
		t.Fatalf("t1 to_ep: %v", err)
	}
	t.Logf("after t1 to_ep: turn=%d phase=%s prompt=%+v needsBot=%v", st.Turn, st.PhaseName, st.Prompt, sess.NeedsBotStep())
	// Let Bot finish Turn 2 (Bot summons Alexandrite Dragon too)
	for guard := 0; sess.NeedsBotStep() && guard < 30; guard++ {
		st, _ = sess.StepBot()
	}
	if st.Turn < 3 || st.Prompt == nil || st.Prompt.Kind != "idle" {
		t.Fatalf("expected Turn 3 Player 0 idle, got turn=%d prompt=%+v", st.Turn, st.Prompt)
	}
	// Turn 3: Player 0 summons a 2nd monster, enters BP, declares attack on Bot's monster!
	if len(st.Prompt.Summons) > 0 {
		st, err = sess.SubmitHumanAction(duel.ActionRequest{Cmd: "summon", Index: 0})
		if err != nil {
			t.Fatalf("t3 summon: %v", err)
		}
		if st.Prompt != nil && st.Prompt.Kind == "place" {
			st, err = sess.SubmitHumanAction(duel.ActionRequest{Places: [][3]uint8{{0, 0x04, 1}}})
			if err != nil {
				t.Fatalf("t3 place: %v", err)
			}
		}
	}
	st, err = sess.SubmitHumanAction(duel.ActionRequest{Cmd: "to_bp"})
	if err != nil {
		t.Fatalf("t3 to_bp: %v", err)
	}
	if st.Prompt == nil || st.Prompt.Kind != "battle" || len(st.Prompt.Attacks) == 0 {
		t.Fatalf("expected battle prompt with attacks, got %+v", st.Prompt)
	}
	st, err = sess.SubmitHumanAction(duel.ActionRequest{Cmd: "attack", Index: 0})
	if err != nil {
		t.Fatalf("t3 attack: %v", err)
	}
	t.Logf("after t3 attack: phase=%s prompt=%+v", st.PhaseName, st.Prompt)
	if st.Prompt != nil && st.Prompt.Kind == "card" {
		// Select target index 0 (Bot's monster!)
		st, err = sess.SubmitHumanAction(duel.ActionRequest{Indices: []uint32{0}})
		if err != nil {
			t.Fatalf("select attack target: %v", err)
		}
		if st.Prompt != nil && st.Prompt.Kind == "card" {
			t.Fatalf("attack target selection did not advance! still stuck on card prompt: %+v", st.Prompt)
		}
	}
	t.Logf("Attack resolved cleanly! Turn=%d Phase=%s LP=[%d,%d]", st.Turn, st.PhaseName, st.Players[0].LP, st.Players[1].LP)

	// Verify deterministic Resume / Restore (surviving browser reload & server restart!)
	if st.Resume == nil || len(st.Resume.Steps) == 0 {
		t.Fatalf("expected non-empty Resume state on active duel")
	}
	bot2 := ai.New(cat, "normal", st.Resume.Seed)
	sess2, err := duel.NewSession(cat, bot2, duel.Config{
		PlayerDeckMain: p0Deck,
		BotDeckMain:    p1Deck,
		Format:         st.Resume.Format,
		Difficulty:     st.Resume.Difficulty,
		Speed:          st.Resume.Speed,
		ChainMode:      st.Resume.ChainMode,
		Seed:           st.Resume.Seed,
		ScriptsDir:     "../../data/scripts",
	})
	if err != nil {
		t.Fatalf("new restore session: %v", err)
	}
	defer sess2.Close()
	restored := sess2.Restore(st.Resume.Steps, st.Resume.Checkpoints)
	if restored.Turn != st.Turn || restored.Players[0].LP != st.Players[0].LP || restored.Players[1].LP != st.Players[1].LP {
		t.Fatalf("restored state mismatch: got T%d LP=%d/%d want T%d LP=%d/%d",
			restored.Turn, restored.Players[0].LP, restored.Players[1].LP,
			st.Turn, st.Players[0].LP, st.Players[1].LP)
	}
}
