package duel_test

import (
	"strings"
	"testing"

	"github.com/TobiasSchotter/slop-duel/internal/catalog"
	"github.com/TobiasSchotter/slop-duel/internal/duel"
	"github.com/TobiasSchotter/slop-duel/internal/ocgcore"
)

func openTestCatalog(t *testing.T) *catalog.Catalog {
	t.Helper()
	cat, err := catalog.Open("../../data/cards_i18n.db", t.TempDir())
	if err != nil {
		t.Fatalf("open catalog: %v", err)
	}
	t.Cleanup(func() { cat.Close() })
	return cat
}

func findActivateIndex(p *duel.Prompt, code uint32) (int32, bool) {
	if p == nil {
		return 0, false
	}
	for _, a := range p.Activates {
		if a.Code == code {
			return int32(a.Index), true
		}
	}
	return 0, false
}

func findSummonIndex(p *duel.Prompt, code uint32) (int32, bool) {
	if p == nil {
		return 0, false
	}
	for _, s := range p.Summons {
		if s.Code == code {
			return int32(s.Index), true
		}
	}
	return 0, false
}

func findSSetIndex(p *duel.Prompt, code uint32) (int32, bool) {
	if p == nil {
		return 0, false
	}
	for _, s := range p.SSets {
		if s.Code == code {
			return int32(s.Index), true
		}
	}
	return 0, false
}

// TestPerfekteToonWeltAutoPassEffectYN verifies that Perfekte Toon-Welt (7293697):
// 1) Auto-passes on your own harmless activation (Upstart Goblin) in Chain: AUTO
// 2) Prompts on your own self-board-wipe (Dark Hole) even in Chain: AUTO
// 3) Prompts on your own harmless activation when Chain: ON
// 4) Prompts on an opponent activation (Upstart Goblin / Raigeki) in Chain: AUTO
func TestPerfekteToonWeltAutoPassEffectYN(t *testing.T) {
	cat := openTestCatalog(t)

	const (
		perfekteToonWelt = 7293697
		toonGeminiElf    = 42386471
		upstartGoblin    = 70368879
		darkHole         = 53129443
	)

	// Build a P0 deck containing Perfekte Toon-Welt, Toon Gemini Elf, Upstart Goblin, and Dark Hole,
	// then pick a seed where P0 draws all 4 in the opening 5-card hand!
	var p0Deck []uint32
	for i := 0; i < 10; i++ {
		p0Deck = append(p0Deck, perfekteToonWelt, toonGeminiElf, upstartGoblin, darkHole)
	}
	p1Deck := make([]uint32, 40)
	for i := range p1Deck {
		p1Deck[i] = upstartGoblin
	}

	var sess *duel.Session
	var st0 duel.BoardState
	for seed := uint64(1); seed < 500; seed++ {
		s, err := duel.NewSession(cat, nil, duel.Config{
			PlayerDeckMain: p0Deck,
			BotDeckMain:    p1Deck,
			Format:         "mr5",
			ChainMode:      "auto",
			Seed:           seed,
			ScriptsDir:     "../../data/scripts",
			PvP:            true,
			PlayerNames:    [2]string{"Tobias", "Gegner"},
		})
		if err != nil {
			t.Fatalf("new session: %v", err)
		}
		s.PumpToNextStop()
		snap := s.SnapshotFor(0)
		has := map[uint32]int{}
		for _, c := range snap.Players[0].Hand {
			has[c.Code]++
		}
		if has[perfekteToonWelt] >= 1 && has[toonGeminiElf] >= 1 && has[upstartGoblin] >= 2 && has[darkHole] >= 1 {
			sess = s
			st0 = snap
			break
		}
		s.Close()
	}
	if sess == nil {
		t.Fatalf("could not find seed with opening hand containing Toon World, Toon Gemini Elf, 2x Upstart, Dark Hole")
	}
	defer sess.Close()

	// Step 1: Activate Perfekte Toon-Welt (7293697)
	idx, ok := findActivateIndex(st0.Prompt, perfekteToonWelt)
	if !ok {
		t.Fatalf("expected Perfekte Toon-Welt activatable, got %+v", st0.Prompt)
	}
	st0, err := sess.SubmitPlayerAction(0, duel.ActionRequest{Cmd: "activate", Index: idx})
	if err != nil {
		t.Fatalf("activate Perfekte Toon-Welt: %v", err)
	}

	// Step 2: Normal Summon Toon Gemini Elf (42386471)
	sIdx, ok := findSummonIndex(st0.Prompt, toonGeminiElf)
	if !ok {
		t.Fatalf("expected Toon Gemini Elf summonable, got %+v", st0.Prompt)
	}
	st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Cmd: "summon", Index: sIdx})
	if err != nil {
		t.Fatalf("summon Toon Gemini Elf: %v", err)
	}
	if st0.Prompt != nil && st0.Prompt.Kind == "place" {
		st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Places: [][3]uint8{{0, uint8(ocgcore.LocationMZone), 2}}})
		if err != nil {
			t.Fatalf("place Toon Gemini Elf: %v", err)
		}
	}
	if st0.Prompt == nil || st0.Prompt.Kind != "idle" {
		t.Fatalf("expected idle after summoning Toon Gemini Elf, got %+v", st0.Prompt)
	}

	// CASE 1: Chain: AUTO + own harmless Upstart Goblin -> MUST auto-pass Perfekte Toon-Welt!
	uIdx, ok := findActivateIndex(st0.Prompt, upstartGoblin)
	if !ok {
		t.Fatalf("expected Upstart Goblin activatable")
	}
	st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Cmd: "activate", Index: uIdx})
	if err != nil {
		t.Fatalf("activate Upstart Goblin in AUTO: %v", err)
	}
	if st0.Prompt != nil && st0.Prompt.Kind == "place" {
		st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Places: [][3]uint8{{0, uint8(ocgcore.LocationSZone), 2}}})
		if err != nil {
			t.Fatalf("place Upstart Goblin in AUTO: %v", err)
		}
	}
	if st0.Prompt == nil || st0.Prompt.Kind != "idle" {
		t.Fatalf("CASE 1 FAILED: expected Perfekte Toon-Welt effectyn to auto-pass on own Upstart Goblin in Chain: AUTO, but got prompt kind=%v code=%v",
			st0.Prompt.Kind, st0.Prompt.CardCode)
	}

	// CASE 2: Chain: ON + own harmless Upstart Goblin -> MUST prompt effectyn for 7293697!
	sess.UpdatePlayerChainMode(0, "on")
	uIdx, ok = findActivateIndex(st0.Prompt, upstartGoblin)
	if !ok {
		t.Fatalf("expected 2nd Upstart Goblin activatable")
	}
	st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Cmd: "activate", Index: uIdx})
	if err != nil {
		t.Fatalf("activate Upstart Goblin in ON: %v", err)
	}
	if st0.Prompt != nil && st0.Prompt.Kind == "place" {
		st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Places: [][3]uint8{{0, uint8(ocgcore.LocationSZone), 2}}})
		if err != nil {
			t.Fatalf("place Upstart Goblin in ON: %v", err)
		}
	}
	// In Chain: ON, P0 may also get an optional chain prompt before resolution
	for guard := 0; st0.Prompt != nil && st0.Prompt.Kind == "chain" && guard < 5; guard++ {
		st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Cancel: true})
		if err != nil {
			t.Fatalf("cancel chain in ON: %v", err)
		}
	}
	if st0.Prompt == nil || st0.Prompt.Kind != "effectyn" || st0.Prompt.CardCode != perfekteToonWelt {
		t.Fatalf("CASE 2 FAILED: expected effectyn prompt for 7293697 in Chain: ON, got %+v", st0.Prompt)
	}
	// Decline effectyn -> returns to idle
	st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Yes: false})
	if err != nil {
		t.Fatalf("decline effectyn in ON: %v", err)
	}
	// If any optional chain prompt fires in Chain: ON, pass it cleanly
	for guard := 0; st0.Prompt != nil && st0.Prompt.Kind == "chain" && guard < 5; guard++ {
		st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Cancel: true})
		if err != nil {
			t.Fatalf("cancel chain: %v", err)
		}
	}
	if st0.Prompt == nil || st0.Prompt.Kind != "idle" {
		t.Fatalf("expected idle after declining effectyn, got %+v", st0.Prompt)
	}

	// CASE 3: Chain: AUTO + opponent activation -> MUST prompt P0 with effectyn for 7293697!
	sess.UpdatePlayerChainMode(0, "auto")
	st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Cmd: "to_ep"})
	if err != nil {
		t.Fatalf("P0 to_ep: %v", err)
	}
	// Now it's Turn 2, Player 1's turn!
	st1 := sess.SnapshotFor(1)
	if st1.Turn != 2 || st1.Prompt == nil || st1.Prompt.Kind != "idle" {
		t.Fatalf("expected Turn 2 Player 1 idle prompt, got turn=%d prompt=%+v", st1.Turn, st1.Prompt)
	}
	oppUIdx, ok := findActivateIndex(st1.Prompt, upstartGoblin)
	if !ok {
		t.Fatalf("expected Player 1 Upstart Goblin activatable")
	}
	st1, err = sess.SubmitPlayerAction(1, duel.ActionRequest{Cmd: "activate", Index: oppUIdx})
	if err != nil {
		t.Fatalf("P1 activate Upstart Goblin: %v", err)
	}
	if st1.Prompt != nil && st1.Prompt.Kind == "place" {
		_, err = sess.SubmitPlayerAction(1, duel.ActionRequest{Places: [][3]uint8{{0, uint8(ocgcore.LocationSZone), 2}}})
		if err != nil {
			t.Fatalf("P1 place Upstart Goblin: %v", err)
		}
	}
	st0 = sess.SnapshotFor(0)
	if st0.Prompt == nil || st0.Prompt.Kind != "effectyn" || st0.Prompt.CardCode != perfekteToonWelt {
		t.Fatalf("CASE 3 FAILED: expected P0 effectyn prompt for 7293697 on opponent's Upstart Goblin in Chain: AUTO, got %+v", st0.Prompt)
	}
	// Decline and let P1 end Turn 2 -> back to P0 Turn 3
	_, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Yes: false})
	if err != nil {
		t.Fatalf("P0 decline on opp activation: %v", err)
	}
	_, err = sess.SubmitPlayerAction(1, duel.ActionRequest{Cmd: "to_ep"})
	if err != nil {
		t.Fatalf("P1 to_ep: %v", err)
	}

	// CASE 4: Chain: AUTO + own self-board-wipe Dark Hole (53129443) -> MUST prompt effectyn so P0 can dodge!
	st0 = sess.SnapshotFor(0)
	if st0.Turn != 3 || st0.Prompt == nil || st0.Prompt.Kind != "idle" {
		t.Fatalf("expected Turn 3 P0 idle, got turn=%d prompt=%+v", st0.Turn, st0.Prompt)
	}
	dhIdx, ok := findActivateIndex(st0.Prompt, darkHole)
	if !ok {
		t.Fatalf("expected Dark Hole activatable on Turn 3")
	}
	st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Cmd: "activate", Index: dhIdx})
	if err != nil {
		t.Fatalf("activate Dark Hole: %v", err)
	}
	if st0.Prompt != nil && st0.Prompt.Kind == "place" {
		st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Places: [][3]uint8{{0, uint8(ocgcore.LocationSZone), 2}}})
		if err != nil {
			t.Fatalf("place Dark Hole: %v", err)
		}
	}
	if st0.Prompt == nil || st0.Prompt.Kind != "effectyn" || st0.Prompt.CardCode != perfekteToonWelt {
		t.Fatalf("CASE 4 FAILED: expected effectyn prompt for 7293697 on own Dark Hole in Chain: AUTO, got %+v", st0.Prompt)
	}
}

// TestPvPFullMatchAndZeroHiddenInfoLeak tests a full 2-human PvP duel including:
// - Strict zero-leak hidden info masking for BOTH Player 0 and Player 1
// - Opponent NEVER receives active prompt (Prompt == nil, WaitingForOpponent == true)
// - Player 1 MSG_SELECT_PLACE bitmask & viewer-relative places response flipping
// - Set cards face-down masking, Chain prompt perspective remapping, Battle Phase attack, Surrender
func TestPvPFullMatchAndZeroHiddenInfoLeak(t *testing.T) {
	cat := openTestCatalog(t)

	const (
		alexandriteDragon = 43096270 // 2000 ATK
		celticGuardian    = 91152256 // 1400 ATK
		bookOfMoon        = 14087893 // Quick-Play Spell
		mst               = 5318639  // Quick-Play Spell
		utopia            = 84013237 // Extra Deck Xyz
		linkuriboh        = 41999284 // Extra Deck Link
	)

	var p0Deck, p1Deck []uint32
	for i := 0; i < 20; i++ {
		p0Deck = append(p0Deck, alexandriteDragon, bookOfMoon)
		p1Deck = append(p1Deck, celticGuardian, mst)
	}
	p0Extra := []uint32{utopia, utopia}
	p1Extra := []uint32{linkuriboh, linkuriboh}

	sess, err := duel.NewSession(cat, nil, duel.Config{
		PlayerDeckMain:  p0Deck,
		PlayerDeckExtra: p0Extra,
		BotDeckMain:     p1Deck,
		BotDeckExtra:    p1Extra,
		Format:          "mr5",
		ChainMode:       "auto",
		Seed:            20260417,
		ScriptsDir:      "../../data/scripts",
		PvP:             true,
		PlayerNames:     [2]string{"Tobias", "Anna"},
	})
	if err != nil {
		t.Fatalf("new pvp session: %v", err)
	}
	defer sess.Close()

	sess.PumpToNextStop()

	// Verify PvP invariants
	if sess.NeedsBotStep() {
		t.Fatalf("NeedsBotStep must be false in PvP")
	}
	if _, err := sess.Undo(); err == nil || !strings.Contains(err.Error(), "PvP") {
		t.Fatalf("Undo must be disabled in PvP, got err=%v", err)
	}

	st0 := sess.SnapshotFor(0)
	st1 := sess.SnapshotFor(1)

	if st0.Mode != "pvp" || st1.Mode != "pvp" {
		t.Fatalf("expected mode=pvp, got %q / %q", st0.Mode, st1.Mode)
	}
	if st0.CanUndo || st1.CanUndo || st0.Resume != nil || st1.Resume != nil {
		t.Fatalf("CanUndo must be false and Resume nil in PvP")
	}
	if st0.MyName != "Tobias" || st0.OpponentName != "Anna" {
		t.Fatalf("unexpected P0 names: %q vs %q", st0.MyName, st0.OpponentName)
	}
	if st1.MyName != "Anna" || st1.OpponentName != "Tobias" {
		t.Fatalf("unexpected P1 names: %q vs %q", st1.MyName, st1.OpponentName)
	}

	// Turn 1 belongs to Player 0:
	// - P0 sees TurnPlayer=0, active Prompt with Player=0, WaitingForOpponent=false
	// - P1 sees TurnPlayer=1, Prompt=nil, WaitingForOpponent=true
	if st0.TurnPlayer != 0 || st0.Prompt == nil || st0.Prompt.Player != 0 || st0.WaitingForOpponent {
		t.Fatalf("bad P0 turn 1 view: tp=%d prompt=%+v wait=%v", st0.TurnPlayer, st0.Prompt, st0.WaitingForOpponent)
	}
	if st1.TurnPlayer != 1 || st1.Prompt != nil || !st1.WaitingForOpponent {
		t.Fatalf("ZERO-LEAK VIOLATION: P1 must not see P0's prompt! tp=%d prompt=%+v wait=%v", st1.TurnPlayer, st1.Prompt, st1.WaitingForOpponent)
	}

	// Verify strict hidden-info masking for BOTH perspectives
	assertHiddenInfoMasked := func(label string, st duel.BoardState) {
		t.Helper()
		if len(st.Players[0].Hand) == 0 {
			t.Fatalf("%s: expected non-empty own hand", label)
		}
		for i, c := range st.Players[0].Hand {
			if c.Hidden || c.Code == 0 || c.Controller != 0 {
				t.Fatalf("%s: own hand[%d] should be visible & controller 0: %+v", label, i, c)
			}
		}
		if len(st.Players[0].Deck) == 0 {
			t.Fatalf("%s: own Deck should be populated", label)
		}
		if len(st.Players[0].Extra) == 0 {
			t.Fatalf("%s: own Extra Deck should be populated", label)
		}
		for i, c := range st.Players[1].Hand {
			if !c.Hidden || c.Code != 0 || c.NameDE != "" || c.NameEN != "" || c.Controller != 1 {
				t.Fatalf("%s: ZERO-LEAK VIOLATION on opp hand[%d]: %+v", label, i, c)
			}
		}
		if len(st.Players[1].Deck) != 0 {
			t.Fatalf("%s: ZERO-LEAK VIOLATION: opp Deck leaked (%d cards)", label, len(st.Players[1].Deck))
		}
		if len(st.Players[1].Extra) != 0 {
			t.Fatalf("%s: ZERO-LEAK VIOLATION: opp face-down Extra Deck leaked (%d cards)", label, len(st.Players[1].Extra))
		}
	}
	assertHiddenInfoMasked("Turn1-P0", st0)
	assertHiddenInfoMasked("Turn1-P1", st1)

	// Player 1 trying to act on Player 0's prompt MUST fail!
	if _, err := sess.SubmitPlayerAction(1, duel.ActionRequest{Cmd: "to_ep"}); err == nil {
		t.Fatalf("expected error when Player 1 acts during Player 0's prompt")
	}

	// Player 0 Normal Summons Alexandrite Dragon and Sets Book of Moon face-down
	if sIdx, ok := findSummonIndex(st0.Prompt, alexandriteDragon); ok {
		st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Cmd: "summon", Index: sIdx})
		if err != nil {
			t.Fatalf("P0 summon: %v", err)
		}
		if st0.Prompt != nil && st0.Prompt.Kind == "place" {
			st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Places: [][3]uint8{{0, uint8(ocgcore.LocationMZone), 2}}})
			if err != nil {
				t.Fatalf("P0 place: %v", err)
			}
		}
	}
	if setIdx, ok := findSSetIndex(st0.Prompt, bookOfMoon); ok {
		st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Cmd: "sset", Index: setIdx})
		if err != nil {
			t.Fatalf("P0 sset Book of Moon: %v", err)
		}
		if st0.Prompt != nil && st0.Prompt.Kind == "place" {
			st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Places: [][3]uint8{{0, uint8(ocgcore.LocationSZone), 2}}})
			if err != nil {
				t.Fatalf("P0 place S/T: %v", err)
			}
		}
	}

	// Verify face-down S/T is visible to P0 and strictly masked for P1!
	st0 = sess.SnapshotFor(0)
	st1 = sess.SnapshotFor(1)
	foundOwnSet, foundOppSet := false, false
	for _, sc := range st0.Players[0].SZone {
		if sc != nil {
			foundOwnSet = true
			if sc.Hidden || sc.Code != bookOfMoon || sc.Controller != 0 {
				t.Fatalf("P0 should see own set Book of Moon unmasked: %+v", sc)
			}
		}
	}
	for _, sc := range st1.Players[1].SZone {
		if sc != nil {
			foundOppSet = true
			if !sc.Hidden || sc.Code != 0 || sc.Controller != 1 {
				t.Fatalf("ZERO-LEAK VIOLATION: P1 saw P0's face-down S/T: %+v", sc)
			}
		}
	}
	if !foundOwnSet || !foundOppSet {
		t.Fatalf("expected set S/T on board (own=%v opp=%v)", foundOwnSet, foundOppSet)
	}

	// Player 0 ends Turn 1 -> Turn 2 begins for Player 1!
	st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Cmd: "to_ep"})
	if err != nil {
		t.Fatalf("P0 to_ep: %v", err)
	}
	for guard := 0; st0.Prompt != nil && st0.Prompt.Kind == "chain" && guard < 5; guard++ {
		st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Cancel: true})
		if err != nil {
			t.Fatalf("P0 cancel ep chain: %v", err)
		}
	}

	st0 = sess.SnapshotFor(0)
	st1 = sess.SnapshotFor(1)
	if st1.Turn != 2 || st1.TurnPlayer != 0 || st1.Prompt == nil || st1.Prompt.Player != 0 || st1.WaitingForOpponent {
		t.Fatalf("bad P1 turn 2 view: turn=%d tp=%d p1Prompt=%+v p0Prompt=%+v wait=%v",
			st1.Turn, st1.TurnPlayer, st1.Prompt, st0.Prompt, st1.WaitingForOpponent)
	}
	if st0.TurnPlayer != 1 || st0.Prompt != nil || !st0.WaitingForOpponent {
		t.Fatalf("ZERO-LEAK VIOLATION: P0 must not see P1's prompt! tp=%d prompt=%+v wait=%v", st0.TurnPlayer, st0.Prompt, st0.WaitingForOpponent)
	}
	assertHiddenInfoMasked("Turn2-P0", st0)
	assertHiddenInfoMasked("Turn2-P1", st1)

	// Verify Player 1's PromptCard controllers are remapped to 0 (self)!
	for _, s := range st1.Prompt.Summons {
		if s.Controller != 0 {
			t.Fatalf("P1 summon PromptCard controller must be 0, got %d", s.Controller)
		}
	}

	// Player 1 summons Celtic Guardian — test PlaceMask & viewer-relative Places flipping!
	p1SummonIdx, ok := findSummonIndex(st1.Prompt, celticGuardian)
	if !ok {
		t.Fatalf("expected P1 Celtic Guardian summonable, got %+v", st1.Prompt)
	}
	st1, err = sess.SubmitPlayerAction(1, duel.ActionRequest{Cmd: "summon", Index: p1SummonIdx})
	if err != nil {
		t.Fatalf("P1 summon: %v", err)
	}
	if st1.Prompt != nil && st1.Prompt.Kind == "place" {
		// Low 16 bits (0..4) MUST be open (0) for Player 1's own MZone!
		if (st1.Prompt.PlaceMask & (1 << 2)) != 0 {
			t.Fatalf("expected P1 MZone 2 bit to be open (0) in PlaceMask=0x%08x", st1.Prompt.PlaceMask)
		}
		// Frontend sends viewer-relative player=0 for own zone; SubmitPlayerAction(1) flips to 1 for ocgcore!
		st1, err = sess.SubmitPlayerAction(1, duel.ActionRequest{Places: [][3]uint8{{0, uint8(ocgcore.LocationMZone), 2}}})
		if err != nil {
			t.Fatalf("P1 place monster (flipped controller): %v", err)
		}
	}
	// Verify Celtic Guardian is in P1's Players[0].MZone[2] AND P0's Players[1].MZone[2]!
	st0 = sess.SnapshotFor(0)
	st1 = sess.SnapshotFor(1)
	if st1.Players[0].MZone[2] == nil || st1.Players[0].MZone[2].Code != celticGuardian || st1.Players[0].MZone[2].Controller != 0 {
		t.Fatalf("P1 MZone[2] mismatch: %+v", st1.Players[0].MZone[2])
	}
	if st0.Players[1].MZone[2] == nil || st0.Players[1].MZone[2].Code != celticGuardian || st0.Players[1].MZone[2].Controller != 1 {
		t.Fatalf("P0 opp MZone[2] mismatch: %+v", st0.Players[1].MZone[2])
	}

	// Player 0 may have received a chain prompt for Book of Moon on P1's summon!
	if st0.Prompt != nil && st0.Prompt.Kind == "chain" {
		if st1.Prompt != nil || !st1.WaitingForOpponent {
			t.Fatalf("P1 must wait while P0 responds to chain!")
		}
		// Pass chain so P1 gets idle back
		_, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Cancel: true})
		if err != nil {
			t.Fatalf("P0 cancel chain: %v", err)
		}
		st1 = sess.SnapshotFor(1)
	}

	// Player 1 activates MST targeting P0's face-down Book of Moon -> verify Chain perspective!
	if mstIdx, ok := findActivateIndex(st1.Prompt, mst); ok {
		st1, err = sess.SubmitPlayerAction(1, duel.ActionRequest{Cmd: "activate", Index: mstIdx})
		if err != nil {
			t.Fatalf("P1 activate MST: %v", err)
		}
		// If place prompt for S/T
		if st1.Prompt != nil && st1.Prompt.Kind == "place" {
			st1, err = sess.SubmitPlayerAction(1, duel.ActionRequest{Places: [][3]uint8{{0, uint8(ocgcore.LocationSZone), 2}}})
			if err != nil {
				t.Fatalf("P1 place MST: %v", err)
			}
		}
		// Target P0's set Book of Moon (should be masked as Code==0 in P1's target prompt!)
		if st1.Prompt != nil && st1.Prompt.Kind == "card" {
			if len(st1.Prompt.Cards) == 0 {
				t.Fatalf("expected MST target cards")
			}
			for _, tc := range st1.Prompt.Cards {
				if tc.Controller == 1 && tc.Code != 0 {
					t.Fatalf("ZERO-LEAK VIOLATION: P1 target prompt leaked P0's face-down S/T code %d", tc.Code)
				}
			}
			_, err = sess.SubmitPlayerAction(1, duel.ActionRequest{Indices: []uint32{0}})
			if err != nil {
				t.Fatalf("P1 pick MST target: %v", err)
			}
		}
		// Now P0 gets chain prompt (Book of Moon) with Chain[0].Controller == 1 (Anna's MST!)
		st0 = sess.SnapshotFor(0)
		st1 = sess.SnapshotFor(1)
		if len(st0.Chain) != 1 || st0.Chain[0].Controller != 1 || st0.Chain[0].Code != mst {
			t.Fatalf("expected P0 to see Chain[0] controlled by 1 (MST), got %+v", st0.Chain)
		}
		if len(st1.Chain) != 1 || st1.Chain[0].Controller != 0 || st1.Chain[0].Code != mst {
			t.Fatalf("expected P1 to see Chain[0] controlled by 0 (MST), got %+v", st1.Chain)
		}
		if st0.Prompt != nil && st0.Prompt.Kind == "chain" {
			_, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Cancel: true})
			if err != nil {
				t.Fatalf("P0 cancel chain to MST: %v", err)
			}
		}
	}

	// Advance to Battle Phase as P1 (or P0 on Turn 3) and attack to verify battle + LP sync
	st1 = sess.SnapshotFor(1)
	if st1.Prompt != nil && st1.Prompt.Kind == "idle" {
		_, err = sess.SubmitPlayerAction(1, duel.ActionRequest{Cmd: "to_ep"})
		if err != nil {
			t.Fatalf("P1 to_ep: %v", err)
		}
	}
	// Turn 3: P0 attacks P1's Celtic Guardian (1400) with Alexandrite Dragon (2000) -> 600 damage to P1!
	st0 = sess.SnapshotFor(0)
	if st0.Turn != 3 || st0.Prompt == nil || st0.Prompt.Kind != "idle" {
		t.Fatalf("expected Turn 3 P0 idle, got turn=%d prompt=%+v", st0.Turn, st0.Prompt)
	}
	st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Cmd: "to_bp"})
	if err != nil {
		t.Fatalf("P0 to_bp: %v", err)
	}
	st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Cmd: "attack", Index: 0})
	if err != nil {
		t.Fatalf("P0 attack: %v", err)
	}
	if st0.Prompt != nil && st0.Prompt.Kind == "card" {
		st0, err = sess.SubmitPlayerAction(0, duel.ActionRequest{Indices: []uint32{0}})
		if err != nil {
			t.Fatalf("P0 select attack target: %v", err)
		}
	}
	// Pass any Battle Step / Damage Step chain windows (e.g. Book of Moon in hand)
	for guard := 0; guard < 10; guard++ {
		if p, ok := sess.ActivePromptPlayer(); ok {
			snap := sess.SnapshotFor(p)
			if snap.Prompt != nil && snap.Prompt.Kind == "chain" {
				_, err = sess.SubmitPlayerAction(p, duel.ActionRequest{Cancel: true})
				if err != nil {
					t.Fatalf("cancel battle chain P%d: %v", p, err)
				}
				continue
			}
		}
		break
	}
	st0 = sess.SnapshotFor(0)
	st1 = sess.SnapshotFor(1)
	if st0.Players[1].LP != 7400 || st1.Players[0].LP != 7400 {
		t.Fatalf("expected P1 LP=7400 after 2000 vs 1400 battle, got P0.opp=%d P1.self=%d",
			st0.Players[1].LP, st1.Players[0].LP)
	}

	// Verify SurrenderPlayer(1): P0 sees Winner=0 ("Anna hat aufgegeben — Du gewinnst!"),
	// P1 sees Winner=1 ("Du hast aufgegeben.")!
	sess.SurrenderPlayer(1)
	st0 = sess.SnapshotFor(0)
	st1 = sess.SnapshotFor(1)
	if st0.Winner == nil || *st0.Winner != 0 {
		t.Fatalf("expected P0 Winner=0 after P1 surrenders, got %v", st0.Winner)
	}
	if st1.Winner == nil || *st1.Winner != 1 {
		t.Fatalf("expected P1 Winner=1 after P1 surrenders, got %v", st1.Winner)
	}
	if !strings.Contains(st0.WinReasonDE, "Anna") || !strings.Contains(st0.WinReasonDE, "Du gewinnst") {
		t.Fatalf("unexpected P0 win reason DE: %q", st0.WinReasonDE)
	}
	if !strings.Contains(st1.WinReasonDE, "aufgegeben") {
		t.Fatalf("unexpected P1 win reason DE: %q", st1.WinReasonDE)
	}
}
