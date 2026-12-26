package ocgcore

import (
	"path/filepath"
	"testing"

	"github.com/TobiasSchotter/slop-duel/internal/catalog"
)

func TestLiveOCGCoreDuelEndToEnd(t *testing.T) {
	root := filepath.Join("..", "..")
	cat, err := catalog.Open(filepath.Join(root, "data", "cards_i18n.db"), filepath.Join(root, "data", "art"))
	if err != nil {
		t.Fatalf("open catalog: %v", err)
	}
	defer cat.Close()

	if cat.Count() < 10000 {
		t.Fatalf("expected >10000 cards, got %d", cat.Count())
	}

	// Verify German localization for Blue-Eyes White Dragon (89631139)
	bewd, ok := cat.Get(89631139)
	if !ok {
		t.Fatalf("Blue-Eyes White Dragon not found in catalog")
	}
	if !bewd.HasDE {
		t.Fatalf("expected German localization for Blue-Eyes, got NameDE=%q", bewd.NameDE)
	}
	t.Logf("Blue-Eyes DE: %s (ATK %d, DEF %d)", bewd.NameDE, bewd.ATK, bewd.DEF)

	// Verify FTS5 German search works
	sr, err := cat.Search(catalog.SearchParams{Query: "Blauäugiger", Limit: 10})
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}
	if sr.Total == 0 {
		t.Fatalf("expected matches for German FTS5 search 'Blauäugiger'")
	}

	maj, min := Version()
	t.Logf("libocgcore version %d.%d", maj, min)

	duel, err := NewDuel(cat, DuelConfig{
		Flags:      DuelModeMR5,
		StartingLP: 8000,
		StartDraw:  5,
		DrawPerTrn: 1,
		ScriptsDir: filepath.Join(root, "data", "scripts"),
	})
	if err != nil {
		t.Fatalf("NewDuel failed: %v", err)
	}
	defer duel.Destroy()

	// Build two valid 40-card decks (Mix of Lv4 normal monsters + Blue-Eyes + Spells)
	deckCodes := []uint32{
		// 4-star beatsticks & iconic cards
		71625222, // Time Wizard
		89631139, // Blue-Eyes White Dragon
		46986414, // Dark Magician
		74677422, // Red-Eyes Black Dragon
		53129443, // Dark Hole
		83764718, // Monster Reborn
		12580477, // Raigeki
		24094653, // Polymerization
	}
	for team := uint8(0); team < 2; team++ {
		for i := 0; i < 40; i++ {
			code := deckCodes[i%len(deckCodes)]
			duel.AddCard(team, code, LocationDeck, uint32(i), PosFaceDownDefense)
		}
	}

	duel.Start()

	status, msgs := duel.ProcessUntilWait()
	if status != StatusAwaiting {
		t.Fatalf("expected StatusAwaiting (%d), got %d (logs=%v)", StatusAwaiting, status, duel.Logs)
	}
	if len(msgs) == 0 {
		t.Fatalf("expected initial duel messages, got 0")
	}

	// Verify player 0 drew 5 cards and has idle commands ready
	handRaw := duel.QueryLocationRaw(0, LocationHand, QueryBoardFlags)
	hand := ParseLocationQuery(handRaw)
	if len(hand) != 5 {
		t.Fatalf("expected 5 cards in player 0 hand, got %d", len(hand))
	}
	t.Logf("Player 0 opening hand (%d cards), first card code=%d, initial msgs=%d", len(hand), hand[0].Code, len(msgs))

	// Send End Phase command (cmdType=7, idx=0) and advance (answering any chain prompt with pass=-1)
	duel.SetResponse(RespIdleCmd(7, 0))
	sawNewTurn := false
	for step := 0; step < 6 && !sawNewTurn; step++ {
		st, stepMsgs := duel.ProcessUntilWait()
		if st != StatusAwaiting {
			t.Fatalf("expected StatusAwaiting, got %d", st)
		}
		var lastType uint8
		for _, m := range stepMsgs {
			lastType = m.Type
			if m.Type == MsgNewTurn {
				sawNewTurn = true
			}
		}
		t.Logf("step %d: %d msgs, lastType=%d", step, len(stepMsgs), lastType)
		if !sawNewTurn && lastType == MsgSelectChain {
			duel.SetResponse(RespInt32(-1))
		} else if !sawNewTurn {
			break
		}
	}
	if !sawNewTurn {
		t.Fatalf("expected MSG_NEW_TURN after ending turn 1")
	}
}
