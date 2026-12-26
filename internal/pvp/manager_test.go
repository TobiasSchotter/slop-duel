package pvp

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TobiasSchotter/slop-duel/internal/catalog"
	"github.com/TobiasSchotter/slop-duel/internal/decks"
	"github.com/TobiasSchotter/slop-duel/internal/duel"
)

type fakeClient struct {
	mu       sync.Mutex
	messages []map[string]any
}

func (fc *fakeClient) send(v any) error {
	// Round-trip through JSON to mirror real WebSocket serialization!
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	fc.mu.Lock()
	fc.messages = append(fc.messages, m)
	fc.mu.Unlock()
	return nil
}

func (fc *fakeClient) lastOfType(typ string) (map[string]any, bool) {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	for i := len(fc.messages) - 1; i >= 0; i-- {
		if fc.messages[i]["type"] == typ {
			return fc.messages[i], true
		}
	}
	return nil, false
}

func (fc *fakeClient) countOfType(typ string) int {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	n := 0
	for _, m := range fc.messages {
		if m["type"] == typ {
			n++
		}
	}
	return n
}

func decodeState(t *testing.T, msg map[string]any) duel.BoardState {
	t.Helper()
	b, err := json.Marshal(msg["state"])
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	var st duel.BoardState
	if err := json.Unmarshal(b, &st); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	return st
}

func decodeRoom(t *testing.T, msg map[string]any) RoomView {
	t.Helper()
	b, err := json.Marshal(msg["room"])
	if err != nil {
		t.Fatalf("marshal room: %v", err)
	}
	var rv RoomView
	if err := json.Unmarshal(b, &rv); err != nil {
		t.Fatalf("unmarshal room: %v", err)
	}
	return rv
}

func setupTestManager(t *testing.T, passcode string) *Manager {
	t.Helper()
	cat, err := catalog.Open("../../data/cards_i18n.db", t.TempDir())
	if err != nil {
		t.Fatalf("open catalog: %v", err)
	}
	t.Cleanup(func() { cat.Close() })

	store, err := decks.OpenStore(filepath.Join(t.TempDir(), "user.db"))
	if err != nil {
		t.Fatalf("open deck store: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	mgr := NewManager(cat, store, "../../data/scripts", passcode)
	t.Cleanup(func() { mgr.Close() })
	return mgr
}

func TestPvPRoomFullLifecycle(t *testing.T) {
	mgr := setupTestManager(t, "test-secret-passcode")

	// 1. Host creates room
	created, err := mgr.CreateRoom(CreateRoomRequest{
		Name:         "Tobias",
		DeckID:       "starter-classic",
		Format:       "mr5",
		TurnTimerSec: 180,
		AllowCoach:   false,
	})
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	code := created.Room.Code
	if len(code) != 6 {
		t.Fatalf("expected 6-char room code, got %q", code)
	}
	for _, ch := range code {
		if !strings.ContainsRune(codeAlphabet, ch) {
			t.Fatalf("room code %q contains disallowed char %q", code, ch)
		}
	}
	if created.Seat != 0 || created.SeatToken == "" || created.InviteToken == "" {
		t.Fatalf("incomplete CreateRoomResponse: %+v", created)
	}

	// 2. Invite token & guest cookie validation
	if !mgr.ValidateInvite(code, created.InviteToken) {
		t.Fatalf("ValidateInvite failed for valid token")
	}
	if mgr.ValidateInvite(code, "wrong-token") {
		t.Fatalf("ValidateInvite accepted invalid token")
	}
	if mgr.ValidateInvite("ZZZZZZ", created.InviteToken) {
		t.Fatalf("ValidateInvite accepted nonexistent room")
	}
	guestCookie := mgr.MakeGuestCookie(code, GuestCookieTTL)
	if gc, ok := mgr.ValidateGuestCookie(guestCookie); !ok || gc != code {
		t.Fatalf("ValidateGuestCookie failed: gc=%q ok=%v", gc, ok)
	}
	if _, ok := mgr.ValidateGuestCookie(guestCookie + "tamper"); ok {
		t.Fatalf("ValidateGuestCookie accepted tampered cookie")
	}
	if mgr.RoomAllowsCoach(code) {
		t.Fatalf("expected RoomAllowsCoach=false")
	}

	// 3. Unseated room view MUST hide Host's DeckID while waiting!
	unseatedView, err := mgr.GetRoomView(code, -1)
	if err != nil {
		t.Fatalf("GetRoomView: %v", err)
	}
	if unseatedView.Seats[0].DeckID != "" || !unseatedView.Seats[0].DeckSelected {
		t.Fatalf("ZERO-LEAK VIOLATION: unseated view leaked host deck %q (selected=%v)",
			unseatedView.Seats[0].DeckID, unseatedView.Seats[0].DeckSelected)
	}

	// 4. Guest join fails with bad invite when requireInvite=true
	if _, err := mgr.JoinRoom(code, JoinRoomRequest{InviteToken: "nope", Name: "Anna"}, true); err != ErrInvalidInvite {
		t.Fatalf("expected ErrInvalidInvite, got %v", err)
	}

	// 5. Guest joins with valid invite token
	joined, err := mgr.JoinRoom(code, JoinRoomRequest{
		InviteToken: created.InviteToken,
		Name:        "Anna",
		DeckID:      "starter-synchro",
	}, true)
	if err != nil {
		t.Fatalf("JoinRoom: %v", err)
	}
	if joined.Seat != 1 || joined.SeatToken == "" {
		t.Fatalf("bad JoinRoomResponse: %+v", joined)
	}
	// Guest view sees own deck ("starter-synchro"), NOT host's deck!
	if joined.Room.Seats[1].DeckID != "starter-synchro" || joined.Room.Seats[0].DeckID != "" {
		t.Fatalf("lobby deck hiding broken for guest: seat0=%+v seat1=%+v", joined.Room.Seats[0], joined.Room.Seats[1])
	}

	// Third player trying to join must get ErrRoomFull!
	if _, err := mgr.JoinRoom(code, JoinRoomRequest{InviteToken: created.InviteToken, Name: "Third"}, true); err != ErrRoomFull {
		t.Fatalf("expected ErrRoomFull, got %v", err)
	}

	// 6. Attach both seats over WS
	c0 := &fakeClient{}
	c1 := &fakeClient{}
	seat0, conn0, err := mgr.Attach(code, created.SeatToken, c0.send)
	if err != nil || seat0 != 0 {
		t.Fatalf("Attach seat 0: seat=%d err=%v", seat0, err)
	}
	seat1, conn1, err := mgr.Attach(code, joined.SeatToken, c1.send)
	if err != nil || seat1 != 1 {
		t.Fatalf("Attach seat 1: seat=%d err=%v", seat1, err)
	}

	// 7. Both players click Ready -> Duel starts automatically!
	if err := mgr.HandleMessage(code, 0, ClientMessage{Type: "set_ready", Ready: true}); err != nil {
		t.Fatalf("seat 0 ready: %v", err)
	}
	if err := mgr.HandleMessage(code, 1, ClientMessage{Type: "set_ready", Ready: true}); err != nil {
		t.Fatalf("seat 1 ready: %v", err)
	}

	rm0, ok := c0.lastOfType("room")
	if !ok {
		t.Fatalf("seat 0 did not receive room update")
	}
	rv0 := decodeRoom(t, rm0)
	if rv0.Status != "playing" || rv0.MatchCount != 1 {
		t.Fatalf("expected status=playing match=1, got %+v", rv0)
	}

	sm0, ok0 := c0.lastOfType("state")
	sm1, ok1 := c1.lastOfType("state")
	if !ok0 || !ok1 {
		t.Fatalf("both seats must receive initial state broadcast")
	}
	st0 := decodeState(t, sm0)
	st1 := decodeState(t, sm1)
	if st0.Mode != "pvp" || st1.Mode != "pvp" {
		t.Fatalf("expected pvp mode states")
	}
	if st0.OpponentConnected == nil || !*st0.OpponentConnected {
		t.Fatalf("expected OpponentConnected=true for seat 0")
	}

	// Exactly ONE seat has the Turn 1 prompt, the other is WaitingForOpponent!
	var activeSeat, waitingSeat int
	if st0.Prompt != nil && st1.Prompt == nil && st1.WaitingForOpponent {
		activeSeat, waitingSeat = 0, 1
	} else if st1.Prompt != nil && st0.Prompt == nil && st0.WaitingForOpponent {
		activeSeat, waitingSeat = 1, 0
	} else {
		t.Fatalf("expected exactly one seat active on turn 1: st0.Prompt=%v st1.Prompt=%v", st0.Prompt != nil, st1.Prompt != nil)
	}
	firstActiveSeat := activeSeat

	// 8. Active seat ends Turn 1 -> Turn 2 passes to the other seat!
	if err := mgr.HandleMessage(code, activeSeat, ClientMessage{
		Type:   "action",
		Action: &duel.ActionRequest{Cmd: "to_ep"},
	}); err != nil {
		t.Fatalf("active seat to_ep: %v", err)
	}

	clients := [2]*fakeClient{c0, c1}
	nextActiveMsg, _ := clients[waitingSeat].lastOfType("state")
	nextActiveState := decodeState(t, nextActiveMsg)
	if nextActiveState.Turn != 2 || nextActiveState.Prompt == nil || nextActiveState.Prompt.Kind != "idle" {
		t.Fatalf("expected Turn 2 idle prompt for seat %d, got turn=%d prompt=%+v",
			waitingSeat, nextActiveState.Turn, nextActiveState.Prompt)
	}

	// 9. Test Disconnect & Reconnect (page refresh mid-duel!)
	mgr.Detach(code, waitingSeat, map[int]uint64{0: conn0, 1: conn1}[waitingSeat])
	otherAfterDC, _ := clients[activeSeat].lastOfType("state")
	otherStateDC := decodeState(t, otherAfterDC)
	if otherStateDC.OpponentConnected == nil || *otherStateDC.OpponentConnected {
		t.Fatalf("expected OpponentConnected=false after opponent disconnects")
	}

	// Reconnect waitingSeat with a brand new client writer -> immediately receives live duel state!
	reconnClient := &fakeClient{}
	seatToken := created.SeatToken
	if waitingSeat == 1 {
		seatToken = joined.SeatToken
	}
	reSeat, _, err := mgr.Attach(code, seatToken, reconnClient.send)
	if err != nil || reSeat != waitingSeat {
		t.Fatalf("reconnect Attach failed: seat=%d err=%v", reSeat, err)
	}
	clients[waitingSeat] = reconnClient
	reStateMsg, ok := reconnClient.lastOfType("state")
	if !ok {
		t.Fatalf("reconnected seat did not receive immediate live state")
	}
	reState := decodeState(t, reStateMsg)
	if reState.Turn != 2 || reState.Prompt == nil || reState.Prompt.Kind != "idle" {
		t.Fatalf("reconnected state lost Turn 2 prompt: turn=%d prompt=%+v", reState.Turn, reState.Prompt)
	}

	// 10. Test per-seat chain_mode settings
	if err := mgr.HandleMessage(code, waitingSeat, ClientMessage{Type: "settings", ChainMode: "on"}); err != nil {
		t.Fatalf("settings chain_mode: %v", err)
	}
	cmMsg, _ := clients[waitingSeat].lastOfType("state")
	if decodeState(t, cmMsg).ChainMode != "on" {
		t.Fatalf("expected updated chain_mode=on")
	}

	// 11. Test Surrender
	if err := mgr.HandleMessage(code, waitingSeat, ClientMessage{Type: "surrender"}); err != nil {
		t.Fatalf("surrender: %v", err)
	}
	winMsg, _ := clients[activeSeat].lastOfType("state")
	loseMsg, _ := clients[waitingSeat].lastOfType("state")
	winSt := decodeState(t, winMsg)
	loseSt := decodeState(t, loseMsg)
	if winSt.Winner == nil || *winSt.Winner != 0 {
		t.Fatalf("expected winner=0 for surviving seat, got %v", winSt.Winner)
	}
	if loseSt.Winner == nil || *loseSt.Winner != 1 {
		t.Fatalf("expected winner=1 for surrendered seat, got %v", loseSt.Winner)
	}
	finRoomMsg, _ := clients[0].lastOfType("room")
	if decodeRoom(t, finRoomMsg).Status != "finished" {
		t.Fatalf("expected room status=finished after surrender")
	}

	// 12. Test Rematch (swaps who goes first!)
	if err := mgr.HandleMessage(code, 0, ClientMessage{Type: "rematch"}); err != nil {
		t.Fatalf("seat 0 rematch: %v", err)
	}
	if err := mgr.HandleMessage(code, 1, ClientMessage{Type: "rematch"}); err != nil {
		t.Fatalf("seat 1 rematch: %v", err)
	}
	rmAfter, _ := clients[0].lastOfType("room")
	rvAfter := decodeRoom(t, rmAfter)
	if rvAfter.Status != "playing" || rvAfter.MatchCount != 2 {
		t.Fatalf("expected status=playing match=2 after rematch, got %+v", rvAfter)
	}
	rematchSt0 := decodeState(t, func() map[string]any { m, _ := clients[0].lastOfType("state"); return m }())
	rematchSt1 := decodeState(t, func() map[string]any { m, _ := clients[1].lastOfType("state"); return m }())
	var secondActiveSeat int
	if rematchSt0.Prompt != nil {
		secondActiveSeat = 0
	} else if rematchSt1.Prompt != nil {
		secondActiveSeat = 1
	} else {
		t.Fatalf("expected an active seat after rematch")
	}
	if secondActiveSeat == firstActiveSeat {
		t.Fatalf("expected rematch to swap who goes first! match1=%d match2=%d", firstActiveSeat, secondActiveSeat)
	}
}

func TestPvPTurnTimerTimeout(t *testing.T) {
	mgr := setupTestManager(t, "")
	created, err := mgr.CreateRoom(CreateRoomRequest{
		Name:         "Host",
		DeckID:       "starter-classic",
		Format:       "mr5",
		TurnTimerSec: 2, // 2-second turn timer for fast test!
	})
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	code := created.Room.Code
	joined, err := mgr.JoinRoom(code, JoinRoomRequest{Name: "Guest", DeckID: "starter-classic"}, false)
	if err != nil {
		t.Fatalf("JoinRoom: %v", err)
	}
	c0, c1 := &fakeClient{}, &fakeClient{}
	_, _, _ = mgr.Attach(code, created.SeatToken, c0.send)
	_, _, _ = mgr.Attach(code, joined.SeatToken, c1.send)
	_ = mgr.HandleMessage(code, 0, ClientMessage{Type: "set_ready", Ready: true})
	_ = mgr.HandleMessage(code, 1, ClientMessage{Type: "set_ready", Ready: true})

	// Wait up to 4 seconds for the 2s turn timer to expire and finish the match!
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if rm, ok := c0.lastOfType("room"); ok && decodeRoom(t, rm).Status == "finished" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	rm, ok := c0.lastOfType("room")
	if !ok || decodeRoom(t, rm).Status != "finished" {
		t.Fatalf("expected room to finish on turn timer expiry")
	}
	if c0.countOfType("timer") == 0 {
		t.Fatalf("expected at least 1 timer tick broadcast before expiry")
	}
	st0 := decodeState(t, func() map[string]any { m, _ := c0.lastOfType("state"); return m }())
	st1 := decodeState(t, func() map[string]any { m, _ := c1.lastOfType("state"); return m }())
	if st0.Winner == nil || st1.Winner == nil || (*st0.Winner+*st1.Winner) != 1 {
		t.Fatalf("expected exactly one winner on timeout, got %v / %v", st0.Winner, st1.Winner)
	}
}

func TestPvPBestOf3Series(t *testing.T) {
	mgr := setupTestManager(t, "")

	var completeMu sync.Mutex
	var completed []MatchCompleteEvent
	mgr.OnMatchComplete = func(ev MatchCompleteEvent) {
		completeMu.Lock()
		completed = append(completed, ev)
		completeMu.Unlock()
	}

	created, err := mgr.CreateRoom(CreateRoomRequest{
		Name:        "HostBo3",
		DeckID:      "starter-classic",
		Format:      "mr5",
		MatchFormat: "bo1", // start as bo1, then toggle to bo3 via set_settings
		UserID:      101,
	})
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	code := created.Room.Code
	if created.Room.MatchFormat != "bo1" || created.Room.GameNumber != 1 {
		t.Fatalf("unexpected initial room view: %+v", created.Room)
	}

	joined, err := mgr.JoinRoom(code, JoinRoomRequest{
		Name:   "GuestBo3",
		DeckID: "starter-synchro",
		UserID: 202,
	}, false)
	if err != nil {
		t.Fatalf("JoinRoom: %v", err)
	}

	c0, c1 := &fakeClient{}, &fakeClient{}
	_, _, _ = mgr.Attach(code, created.SeatToken, c0.send)
	_, _, _ = mgr.Attach(code, joined.SeatToken, c1.send)

	// Switch to Bo3 in lobby via set_settings
	if err := mgr.HandleMessage(code, 0, ClientMessage{Type: "set_settings", MatchFormat: "bo3"}); err != nil {
		t.Fatalf("set_settings bo3: %v", err)
	}

	// Both ready -> Game 1 starts
	if err := mgr.HandleMessage(code, 0, ClientMessage{Type: "set_ready", Ready: true}); err != nil {
		t.Fatalf("ready 0: %v", err)
	}
	if err := mgr.HandleMessage(code, 1, ClientMessage{Type: "set_ready", Ready: true}); err != nil {
		t.Fatalf("ready 1: %v", err)
	}

	wantTrue := true

	// --- Game 1: Seat 1 surrenders -> Seat 0 leads 1-0, status = between_games ---
	if err := mgr.HandleMessage(code, 1, ClientMessage{Type: "surrender"}); err != nil {
		t.Fatalf("game 1 surrender: %v", err)
	}
	rv0 := decodeRoom(t, func() map[string]any { m, _ := c0.lastOfType("room"); return m }())
	rv1 := decodeRoom(t, func() map[string]any { m, _ := c1.lastOfType("room"); return m }())
	if rv0.Status != "between_games" || rv0.MatchFormat != "bo3" || rv0.GameNumber != 1 {
		t.Fatalf("after G1 expected between_games bo3 G1, got %+v", rv0)
	}
	if rv0.SeriesWins != [2]int{1, 0} || rv1.SeriesWins != [2]int{0, 1} {
		t.Fatalf("viewer-relative series_wins wrong after G1: seat0=%v seat1=%v", rv0.SeriesWins, rv1.SeriesWins)
	}
	if rv0.SeriesWinner != nil || rv1.SeriesWinner != nil {
		t.Fatalf("series_winner must be nil after G1")
	}
	completeMu.Lock()
	if len(completed) != 0 {
		t.Fatalf("OnMatchComplete fired prematurely after G1")
	}
	completeMu.Unlock()

	// Side-deck / deck swap allowed between games!
	if err := mgr.HandleMessage(code, 1, ClientMessage{Type: "set_deck", DeckID: "starter-xyz"}); err != nil {
		t.Fatalf("set_deck between games should succeed: %v", err)
	}

	// Both ready for Game 2 -> Loser of Game 1 (Seat 1) MUST go first!
	if err := mgr.HandleMessage(code, 0, ClientMessage{Type: "rematch", Want: &wantTrue}); err != nil {
		t.Fatalf("G2 rematch 0: %v", err)
	}
	if err := mgr.HandleMessage(code, 1, ClientMessage{Type: "rematch", Want: &wantTrue}); err != nil {
		t.Fatalf("G2 rematch 1: %v", err)
	}
	rv0 = decodeRoom(t, func() map[string]any { m, _ := c0.lastOfType("room"); return m }())
	if rv0.Status != "playing" || rv0.GameNumber != 2 {
		t.Fatalf("expected playing G2, got %+v", rv0)
	}
	st0G2 := decodeState(t, func() map[string]any { m, _ := c0.lastOfType("state"); return m }())
	st1G2 := decodeState(t, func() map[string]any { m, _ := c1.lastOfType("state"); return m }())
	if st1G2.Prompt == nil || st0G2.Prompt != nil {
		t.Fatalf("official TCG rule violated: Game 1 loser (Seat 1) must go first in Game 2! st0.Prompt=%v st1.Prompt=%v", st0G2.Prompt != nil, st1G2.Prompt != nil)
	}

	// --- Game 2: Seat 0 surrenders -> tied 1-1, status = between_games ---
	if err := mgr.HandleMessage(code, 0, ClientMessage{Type: "surrender"}); err != nil {
		t.Fatalf("game 2 surrender: %v", err)
	}
	rv0 = decodeRoom(t, func() map[string]any { m, _ := c0.lastOfType("room"); return m }())
	rv1 = decodeRoom(t, func() map[string]any { m, _ := c1.lastOfType("room"); return m }())
	if rv0.Status != "between_games" || rv0.SeriesWins != [2]int{1, 1} || rv1.SeriesWins != [2]int{1, 1} {
		t.Fatalf("after G2 expected between_games 1-1, got rv0=%+v rv1=%+v", rv0, rv1)
	}
	completeMu.Lock()
	if len(completed) != 0 {
		t.Fatalf("OnMatchComplete fired prematurely after G2")
	}
	completeMu.Unlock()

	// Both ready for Game 3 -> Loser of Game 2 (Seat 0) MUST go first!
	_ = mgr.HandleMessage(code, 0, ClientMessage{Type: "rematch", Want: &wantTrue})
	_ = mgr.HandleMessage(code, 1, ClientMessage{Type: "rematch", Want: &wantTrue})
	rv0 = decodeRoom(t, func() map[string]any { m, _ := c0.lastOfType("room"); return m }())
	if rv0.Status != "playing" || rv0.GameNumber != 3 {
		t.Fatalf("expected playing G3, got %+v", rv0)
	}
	st0G3 := decodeState(t, func() map[string]any { m, _ := c0.lastOfType("state"); return m }())
	st1G3 := decodeState(t, func() map[string]any { m, _ := c1.lastOfType("state"); return m }())
	if st0G3.Prompt == nil || st1G3.Prompt != nil {
		t.Fatalf("official TCG rule violated: Game 2 loser (Seat 0) must go first in Game 3!")
	}

	// --- Game 3: Seat 1 surrenders -> Seat 0 wins 2-1, status = finished, OnMatchComplete fires ONCE! ---
	if err := mgr.HandleMessage(code, 1, ClientMessage{Type: "surrender"}); err != nil {
		t.Fatalf("game 3 surrender: %v", err)
	}
	rv0 = decodeRoom(t, func() map[string]any { m, _ := c0.lastOfType("room"); return m }())
	rv1 = decodeRoom(t, func() map[string]any { m, _ := c1.lastOfType("room"); return m }())
	if rv0.Status != "finished" || rv0.SeriesWins != [2]int{2, 1} || rv1.SeriesWins != [2]int{1, 2} {
		t.Fatalf("after G3 expected finished 2-1/1-2, got rv0=%+v rv1=%+v", rv0, rv1)
	}
	if rv0.SeriesWinner == nil || *rv0.SeriesWinner != 0 || rv1.SeriesWinner == nil || *rv1.SeriesWinner != 1 {
		t.Fatalf("viewer-relative series_winner wrong: seat0=%v seat1=%v", rv0.SeriesWinner, rv1.SeriesWinner)
	}

	completeMu.Lock()
	if len(completed) != 1 {
		t.Fatalf("expected OnMatchComplete to fire exactly ONCE, got %d", len(completed))
	}
	ev := completed[0]
	completeMu.Unlock()

	if ev.MatchFormat != "bo3" || ev.SeriesWins != [2]int{2, 1} || ev.WinnerSeat != 0 {
		t.Fatalf("unexpected MatchCompleteEvent: %+v", ev)
	}
	if ev.Seats[0].UserID != 101 || ev.Seats[1].UserID != 202 || ev.Seats[1].DeckID != "starter-xyz" {
		t.Fatalf("unexpected MatchCompleteEvent seats: %+v", ev.Seats)
	}

	// Rematch after finished starts a brand new series (GameNumber=1, SeriesWins=0-0)
	_ = mgr.HandleMessage(code, 0, ClientMessage{Type: "rematch", Want: &wantTrue})
	_ = mgr.HandleMessage(code, 1, ClientMessage{Type: "rematch", Want: &wantTrue})
	rvNew := decodeRoom(t, func() map[string]any { m, _ := c0.lastOfType("room"); return m }())
	if rvNew.Status != "playing" || rvNew.GameNumber != 1 || rvNew.SeriesWins != [2]int{0, 0} || rvNew.SeriesWinner != nil {
		t.Fatalf("expected fresh series after finished rematch, got %+v", rvNew)
	}
}
