package pvp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TobiasSchotter/slop-duel/internal/catalog"
	"github.com/TobiasSchotter/slop-duel/internal/decks"
	"github.com/TobiasSchotter/slop-duel/internal/duel"
)

var (
	ErrRoomNotFound  = errors.New("Raum nicht gefunden")
	ErrRoomFull      = errors.New("Raum ist bereits voll")
	ErrInvalidInvite = errors.New("Ungültiger Einladungslink")
	ErrInvalidSeat   = errors.New("Ungültiges Sitz-Token")
	ErrInvalidDeck   = errors.New("Ungültiges Deck gewählt")
)

const (
	// Unambiguous uppercase alphabet (excludes I, O, 0, 1).
	codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	// Guest cookie lifetime (6 hours).
	GuestCookieTTL = 6 * time.Hour
	// Default idle room timeout before auto-reap.
	defaultIdleTimeout = 30 * time.Minute
)

// Seat represents one player slot (0 = host, 1 = guest) in a PvP room.
type Seat struct {
	Index       int
	UserID      int64
	Token       string
	Name        string
	DeckID      string
	Ready       bool
	Connected   bool
	RematchWant bool
	sendFn      func(any) error
	connID      uint64
}

// MatchSeatResult holds one seat's final snapshot for match history and Elo recording.
type MatchSeatResult struct {
	SeatIndex   int
	UserID      int64
	Name        string
	DeckID      string
	DeckName    string
	LP          int
	WinReasonDE string
	WinReasonEN string
}

// MatchCompleteEvent is emitted once when a PvP Bo1 or Bo3 match/series finishes.
type MatchCompleteEvent struct {
	RoomCode    string
	MatchFormat string // "bo1" | "bo3"
	SeriesWins  [2]int // indexed by seat 0, 1
	WinnerSeat  int    // 0, 1, or 2 (draw)
	Turns       int
	Seats       [2]MatchSeatResult
}

// Room holds the full state of one 1v1 PvP lobby and live duel.
type Room struct {
	mu             sync.Mutex
	mgr            *Manager
	Code           string
	InviteToken    string
	Status         string // "waiting", "playing", "between_games", "finished"
	Format         string // "mr5" or "classic"
	MatchFormat    string // "bo1" or "bo3"
	SeriesWins     [2]int // indexed by seat 0, 1
	GameNumber     int    // starts at 1
	SeriesWinner   *int   // seat index 0 or 1, nil while ongoing
	LastGameWinner *int   // seat index 0, 1, or 2 (draw)
	SeriesRecorded bool
	TurnTimerSec   int // 0 = unlimited, >0 = seconds per turn
	AllowCoach     bool
	CreatedAt      time.Time
	LastActivity   time.Time
	Seats          [2]*Seat

	sess          *duel.Session
	firstSeat     int    // which seat (0 or 1) maps to ocgcore Player 0 in the active duel
	turnRemaining [2]int // remaining turn seconds indexed by ocgcore player (0, 1)
	lastTimerTurn int
	timerCancel   chan struct{}
	nextConnID    uint64
	matchCount    int
}

// SeatView is the JSON representation of a seat sent to clients.
type SeatView struct {
	Seat         int    `json:"seat"`
	Occupied     bool   `json:"occupied"`
	Name         string `json:"name,omitempty"`
	DeckID       string `json:"deck_id,omitempty"` // hidden for opponent while Status == "waiting"
	DeckSelected bool   `json:"deck_selected"`
	Ready        bool   `json:"ready"`
	Connected    bool   `json:"connected"`
	RematchWant  bool   `json:"rematch_want"`
}

// RoomView is the JSON representation of a PvP room tailored to a viewer seat (-1 if unseated).
type RoomView struct {
	Code         string      `json:"code"`
	InviteToken  string      `json:"invite_token,omitempty"`
	Status       string      `json:"status"`       // "waiting", "playing", "between_games", "finished"
	Format       string      `json:"format"`       // "mr5", "classic"
	MatchFormat  string      `json:"match_format"` // "bo1", "bo3"
	SeriesWins   [2]int      `json:"series_wins"`  // viewer-relative: [myWins, oppWins]
	GameNumber   int         `json:"game_number"`
	SeriesWinner *int        `json:"series_winner"` // viewer-relative: 0 = me, 1 = opp, nil = ongoing
	TurnTimerSec int         `json:"turn_timer_sec"`
	AllowCoach   bool        `json:"allow_coach"`
	MySeat       int         `json:"my_seat"` // 0, 1, or -1 if unseated
	Seats        [2]SeatView `json:"seats"`
	MatchCount   int         `json:"match_count"`
	CreatedAt    int64       `json:"created_at"`
}

// CreateRoomRequest configures a newly created PvP room.
type CreateRoomRequest struct {
	Name         string `json:"name"`
	DeckID       string `json:"deck_id"`
	Format       string `json:"format"`
	MatchFormat  string `json:"match_format,omitempty"`
	TurnTimerSec int    `json:"turn_timer_sec"`
	AllowCoach   bool   `json:"allow_coach"`
	UserID       int64  `json:"-"`
}

// CreateRoomResponse is returned by POST /api/pvp/rooms.
type CreateRoomResponse struct {
	Room        RoomView `json:"room"`
	Seat        int      `json:"seat"`
	SeatToken   string   `json:"seat_token"`
	InviteToken string   `json:"invite_token"`
	InviteURL   string   `json:"invite_url"`
}

// JoinRoomRequest is sent to POST /api/pvp/rooms/{code}/join.
type JoinRoomRequest struct {
	InviteToken string `json:"invite_token"`
	Name        string `json:"name"`
	DeckID      string `json:"deck_id"`
	SeatToken   string `json:"seat_token,omitempty"`
	UserID      int64  `json:"-"`
}

// JoinRoomResponse is returned by POST /api/pvp/rooms/{code}/join.
type JoinRoomResponse struct {
	Room      RoomView `json:"room"`
	Seat      int      `json:"seat"`
	SeatToken string   `json:"seat_token"`
}

// ClientMessage is a WebSocket message sent from a PvP client to the server.
type ClientMessage struct {
	Type         string              `json:"type"` // set_deck, set_name, set_ready, set_settings, action, settings, surrender, rematch
	DeckID       string              `json:"deck_id,omitempty"`
	Name         string              `json:"name,omitempty"`
	Ready        bool                `json:"ready,omitempty"`
	Want         *bool               `json:"want,omitempty"`
	Format       string              `json:"format,omitempty"`
	MatchFormat  string              `json:"match_format,omitempty"`
	TurnTimerSec *int                `json:"turn_timer_sec,omitempty"`
	AllowCoach   *bool               `json:"allow_coach,omitempty"`
	ChainMode    string              `json:"chain_mode,omitempty"`
	Action       *duel.ActionRequest `json:"action,omitempty"`
}

type outboundMsg struct {
	sendFn  func(any) error
	payload any
}

// Manager coordinates all live PvP rooms, invites, guest tokens, and duel sessions.
type Manager struct {
	mu              sync.RWMutex
	cat             *catalog.Catalog
	decks           *decks.Store
	scriptsDir      string
	secret          []byte
	rooms           map[string]*Room
	idleTimeout     time.Duration
	stopCh          chan struct{}
	stopOnce        sync.Once
	OnMatchComplete func(ev MatchCompleteEvent)
}

// NewManager creates a PvP room manager and starts the idle-room reaper.
func NewManager(cat *catalog.Catalog, deckStore *decks.Store, scriptsDir, passcode string) *Manager {
	var secret []byte
	if passcode != "" {
		sum := sha256.Sum256([]byte("slop-duel-pvp-secret-v1:" + passcode))
		secret = sum[:]
	} else {
		secret = make([]byte, 32)
		_, _ = rand.Read(secret)
	}
	m := &Manager{
		cat:         cat,
		decks:       deckStore,
		scriptsDir:  scriptsDir,
		secret:      secret,
		rooms:       make(map[string]*Room),
		idleTimeout: defaultIdleTimeout,
		stopCh:      make(chan struct{}),
	}
	go m.reapLoop()
	return m
}

// Close stops the reaper goroutine and tears down all active rooms and duel sessions.
func (m *Manager) Close() {
	m.stopOnce.Do(func() {
		close(m.stopCh)
	})
	m.mu.Lock()
	rooms := make([]*Room, 0, len(m.rooms))
	for _, r := range m.rooms {
		rooms = append(rooms, r)
	}
	m.rooms = make(map[string]*Room)
	m.mu.Unlock()

	for _, r := range rooms {
		r.mu.Lock()
		r.stopTimerLocked()
		if r.sess != nil {
			r.sess.Close()
			r.sess = nil
		}
		r.mu.Unlock()
	}
}

func (m *Manager) reapLoop() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-m.stopCh:
			return
		case <-ticker.C:
			m.ReapIdle()
		}
	}
}

// ReapIdle removes rooms that have been idle longer than idleTimeout.
func (m *Manager) ReapIdle() int {
	now := time.Now()
	m.mu.Lock()
	var expired []*Room
	for code, r := range m.rooms {
		r.mu.Lock()
		idle := now.Sub(r.LastActivity) > m.idleTimeout
		r.mu.Unlock()
		if idle {
			expired = append(expired, r)
			delete(m.rooms, code)
		}
	}
	m.mu.Unlock()

	for _, r := range expired {
		r.mu.Lock()
		r.stopTimerLocked()
		if r.sess != nil {
			r.sess.Close()
			r.sess = nil
		}
		r.mu.Unlock()
	}
	return len(expired)
}

func normalizeCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func normalizeFormat(f string) string {
	switch strings.ToLower(strings.TrimSpace(f)) {
	case "classic", "beginner":
		return "classic"
	default:
		return "mr5"
	}
}

func normalizeMatchFormat(mf string) string {
	switch strings.ToLower(strings.TrimSpace(mf)) {
	case "bo3":
		return "bo3"
	default:
		return "bo1"
	}
}

func sanitizeName(name, fallback string) string {
	s := strings.TrimSpace(name)
	if s == "" {
		return fallback
	}
	runes := []rune(s)
	if len(runes) > 24 {
		runes = runes[:24]
	}
	return string(runes)
}

func randomTokenHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func randomRoomCode() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	out := make([]byte, 6)
	for i := range b {
		out[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}
	return string(out)
}

func randomUint64() uint64 {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return binary.LittleEndian.Uint64(b[:])
}

func randomBit() int {
	var b [1]byte
	_, _ = rand.Read(b[:])
	return int(b[0] & 1)
}

// InviteToken returns the deterministic HMAC-SHA256 invite token for a room code.
func (m *Manager) InviteToken(code string) string {
	norm := normalizeCode(code)
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte("invite:" + norm))
	return hex.EncodeToString(mac.Sum(nil)[:16])
}

// ValidateInvite checks that room code exists and token matches its HMAC invite token.
func (m *Manager) ValidateInvite(code, token string) bool {
	norm := normalizeCode(code)
	if norm == "" || token == "" {
		return false
	}
	m.mu.RLock()
	_, exists := m.rooms[norm]
	m.mu.RUnlock()
	if !exists {
		return false
	}
	expected := m.InviteToken(norm)
	return hmac.Equal([]byte(token), []byte(expected))
}

// MakeGuestCookie creates a signed, room-scoped guest cookie value valid for ttl.
func (m *Manager) MakeGuestCookie(code string, ttl time.Duration) string {
	norm := normalizeCode(code)
	exp := time.Now().Add(ttl).Unix()
	payload := fmt.Sprintf("%s:%d", norm, exp)
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte("guest:" + payload))
	sig := hex.EncodeToString(mac.Sum(nil)[:16])
	return payload + ":" + sig
}

// ValidateGuestCookie verifies a guest cookie's signature, expiry, and that the room still exists.
func (m *Manager) ValidateGuestCookie(val string) (string, bool) {
	parts := strings.Split(val, ":")
	if len(parts) != 3 {
		return "", false
	}
	code, expStr, sig := normalizeCode(parts[0]), parts[1], parts[2]
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return "", false
	}
	payload := code + ":" + expStr
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte("guest:" + payload))
	expected := hex.EncodeToString(mac.Sum(nil)[:16])
	if !hmac.Equal([]byte(sig), []byte(expected)) {
		return "", false
	}
	m.mu.RLock()
	_, exists := m.rooms[code]
	m.mu.RUnlock()
	if !exists {
		return "", false
	}
	return code, true
}

// RoomAllowsCoach reports whether the given room exists and permits AI Coach usage.
func (m *Manager) RoomAllowsCoach(code string) bool {
	r := m.getRoom(code)
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.AllowCoach
}

// ValidateSeatToken checks whether seatToken belongs to seat 0 or 1 of room code.
func (m *Manager) ValidateSeatToken(code, seatToken string) (int, bool) {
	if seatToken == "" {
		return -1, false
	}
	r := m.getRoom(code)
	if r == nil {
		return -1, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, seat := range r.Seats {
		if seat != nil && hmac.Equal([]byte(seat.Token), []byte(seatToken)) {
			return i, true
		}
	}
	return -1, false
}

func (m *Manager) getRoom(code string) *Room {
	norm := normalizeCode(code)
	m.mu.RLock()
	r := m.rooms[norm]
	m.mu.RUnlock()
	return r
}

func (m *Manager) validateDeckID(id string) (decks.Deck, bool) {
	if id == "" || m.decks == nil {
		return decks.Deck{}, false
	}
	return m.decks.Get(id)
}

// CreateRoom creates a new PvP room and seats the host at Seat 0.
func (m *Manager) CreateRoom(req CreateRoomRequest) (*CreateRoomResponse, error) {
	deckID := strings.TrimSpace(req.DeckID)
	if deckID != "" {
		if _, ok := m.validateDeckID(deckID); !ok {
			return nil, ErrInvalidDeck
		}
	}
	timerSec := req.TurnTimerSec
	if timerSec < 0 {
		timerSec = 0
	}
	now := time.Now()
	hostSeat := &Seat{
		Index:  0,
		UserID: req.UserID,
		Token:  randomTokenHex(16),
		Name:   sanitizeName(req.Name, "Spieler 1"),
		DeckID: deckID,
	}

	m.mu.Lock()
	var code string
	for tries := 0; tries < 32; tries++ {
		c := randomRoomCode()
		if _, exists := m.rooms[c]; !exists {
			code = c
			break
		}
	}
	if code == "" {
		m.mu.Unlock()
		return nil, errors.New("could not allocate room code")
	}
	inv := m.InviteToken(code)
	r := &Room{
		mgr:          m,
		Code:         code,
		InviteToken:  inv,
		Status:       "waiting",
		Format:       normalizeFormat(req.Format),
		MatchFormat:  normalizeMatchFormat(req.MatchFormat),
		GameNumber:   1,
		TurnTimerSec: timerSec,
		AllowCoach:   req.AllowCoach,
		CreatedAt:    now,
		LastActivity: now,
	}
	r.Seats[0] = hostSeat
	m.rooms[code] = r
	m.mu.Unlock()

	r.mu.Lock()
	view := r.buildViewLocked(0)
	r.mu.Unlock()

	return &CreateRoomResponse{
		Room:        view,
		Seat:        0,
		SeatToken:   hostSeat.Token,
		InviteToken: inv,
		InviteURL:   fmt.Sprintf("/?room=%s&invite=%s", code, inv),
	}, nil
}

// JoinRoom joins an existing room as Seat 1 (or re-validates an existing seat_token).
// When requireInvite is true, inviteToken must match the room's HMAC invite token.
func (m *Manager) JoinRoom(code string, req JoinRoomRequest, requireInvite bool) (*JoinRoomResponse, error) {
	norm := normalizeCode(code)
	r := m.getRoom(norm)
	if r == nil {
		return nil, ErrRoomNotFound
	}
	if requireInvite {
		expected := m.InviteToken(norm)
		if req.InviteToken == "" || !hmac.Equal([]byte(req.InviteToken), []byte(expected)) {
			return nil, ErrInvalidInvite
		}
	}

	deckID := strings.TrimSpace(req.DeckID)
	if deckID != "" {
		if _, ok := m.validateDeckID(deckID); !ok {
			return nil, ErrInvalidDeck
		}
	}

	r.mu.Lock()
	r.LastActivity = time.Now()

	// Allow idempotent rejoin if caller already holds a valid seat token for this room.
	if req.SeatToken != "" {
		for idx, s := range r.Seats {
			if s != nil && hmac.Equal([]byte(s.Token), []byte(req.SeatToken)) {
				if req.UserID > 0 && s.UserID == 0 {
					s.UserID = req.UserID
				}
				view := r.buildViewLocked(idx)
				r.mu.Unlock()
				return &JoinRoomResponse{
					Room:      view,
					Seat:      idx,
					SeatToken: s.Token,
				}, nil
			}
		}
	}

	if r.Seats[1] != nil {
		r.mu.Unlock()
		return nil, ErrRoomFull
	}

	guestSeat := &Seat{
		Index:  1,
		UserID: req.UserID,
		Token:  randomTokenHex(16),
		Name:   sanitizeName(req.Name, "Gast"),
		DeckID: deckID,
	}
	r.Seats[1] = guestSeat
	viewForGuest := r.buildViewLocked(1)
	msgs := r.collectRoomBroadcastLocked()
	r.mu.Unlock()

	flushOutbound(msgs)

	return &JoinRoomResponse{
		Room:      viewForGuest,
		Seat:      1,
		SeatToken: guestSeat.Token,
	}, nil
}

// GetRoomView returns the lobby/room state from viewerSeat's perspective (-1 if unseated).
func (m *Manager) GetRoomView(code string, viewerSeat int) (*RoomView, error) {
	r := m.getRoom(code)
	if r == nil {
		return nil, ErrRoomNotFound
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	v := r.buildViewLocked(viewerSeat)
	return &v, nil
}

// Attach connects a WebSocket writer to the seat matching seatToken and pushes initial room/duel state.
func (m *Manager) Attach(code, seatToken string, sendFn func(any) error) (int, uint64, error) {
	r := m.getRoom(code)
	if r == nil {
		return -1, 0, ErrRoomNotFound
	}

	r.mu.Lock()
	seatIdx := -1
	for i, s := range r.Seats {
		if s != nil && hmac.Equal([]byte(s.Token), []byte(seatToken)) {
			seatIdx = i
			break
		}
	}
	if seatIdx < 0 {
		r.mu.Unlock()
		return -1, 0, ErrInvalidSeat
	}

	r.nextConnID++
	connID := r.nextConnID
	seat := r.Seats[seatIdx]
	seat.Connected = true
	seat.sendFn = sendFn
	seat.connID = connID
	r.LastActivity = time.Now()

	msgs := r.collectRoomBroadcastLocked()
	if r.sess != nil {
		msgs = append(msgs, r.collectStateBroadcastLocked()...)
	}
	r.mu.Unlock()

	flushOutbound(msgs)
	return seatIdx, connID, nil
}

// Detach marks the seat disconnected if connID still owns the seat, and notifies the opponent.
func (m *Manager) Detach(code string, seatIdx int, connID uint64) {
	r := m.getRoom(code)
	if r == nil || seatIdx < 0 || seatIdx > 1 {
		return
	}

	r.mu.Lock()
	seat := r.Seats[seatIdx]
	if seat == nil || seat.connID != connID {
		r.mu.Unlock()
		return
	}
	seat.Connected = false
	seat.sendFn = nil
	r.LastActivity = time.Now()

	msgs := r.collectRoomBroadcastLocked()
	if r.sess != nil {
		msgs = append(msgs, r.collectStateBroadcastLocked()...)
	}
	r.mu.Unlock()

	flushOutbound(msgs)
}

// HandleMessage processes a single PvP WebSocket message from seatIdx.
func (m *Manager) HandleMessage(code string, seatIdx int, msg ClientMessage) error {
	r := m.getRoom(code)
	if r == nil {
		return ErrRoomNotFound
	}
	if seatIdx < 0 || seatIdx > 1 {
		return ErrInvalidSeat
	}

	r.mu.Lock()
	seat := r.Seats[seatIdx]
	if seat == nil {
		r.mu.Unlock()
		return ErrInvalidSeat
	}
	r.LastActivity = time.Now()

	var msgs []outboundMsg
	var completeEv *MatchCompleteEvent
	var err error

	switch msg.Type {
	case "set_deck":
		if r.Status == "playing" {
			err = errors.New("Deck kann während eines laufenden Duells nicht gewechselt werden")
			break
		}
		deckID := strings.TrimSpace(msg.DeckID)
		if _, ok := m.validateDeckID(deckID); !ok {
			err = ErrInvalidDeck
			break
		}
		seat.DeckID = deckID
		if r.Status == "waiting" {
			seat.Ready = false
		} else if r.Status == "between_games" {
			seat.RematchWant = false
		}
		msgs = r.collectRoomBroadcastLocked()

	case "set_name":
		fallback := "Spieler 1"
		if seatIdx == 1 {
			fallback = "Gast"
		}
		seat.Name = sanitizeName(msg.Name, fallback)
		msgs = r.collectRoomBroadcastLocked()

	case "set_settings":
		if seatIdx != 0 {
			err = errors.New("Nur der Host kann Raum-Einstellungen ändern")
			break
		}
		if r.Status != "waiting" {
			err = errors.New("Einstellungen können nur in der Lobby geändert werden")
			break
		}
		if msg.Format != "" {
			r.Format = normalizeFormat(msg.Format)
		}
		if msg.MatchFormat != "" {
			r.MatchFormat = normalizeMatchFormat(msg.MatchFormat)
		}
		if msg.TurnTimerSec != nil {
			t := *msg.TurnTimerSec
			if t < 0 {
				t = 0
			}
			r.TurnTimerSec = t
		}
		if msg.AllowCoach != nil {
			r.AllowCoach = *msg.AllowCoach
		}
		for _, s := range r.Seats {
			if s != nil {
				s.Ready = false
			}
		}
		msgs = r.collectRoomBroadcastLocked()

	case "set_ready":
		if r.Status != "waiting" {
			err = errors.New("Raum befindet sich nicht in der Lobby")
			break
		}
		if msg.Ready {
			if _, ok := m.validateDeckID(seat.DeckID); !ok {
				err = errors.New("Bitte zuerst ein gültiges Deck wählen")
				break
			}
		}
		seat.Ready = msg.Ready

		if r.Seats[0] != nil && r.Seats[1] != nil && r.Seats[0].Ready && r.Seats[1].Ready {
			r.firstSeat = randomBit()
			r.SeriesWins = [2]int{0, 0}
			r.GameNumber = 1
			r.SeriesWinner = nil
			r.LastGameWinner = nil
			r.SeriesRecorded = false
			if startErr := m.startDuelLocked(r); startErr != nil {
				seat.Ready = false
				err = startErr
				break
			}
			if r.sess != nil && r.sess.Winner() != nil {
				completeEv = m.finishGameLocked(r)
			}
			msgs = append(r.collectRoomBroadcastLocked(), r.collectStateBroadcastLocked()...)
		} else {
			msgs = r.collectRoomBroadcastLocked()
		}

	case "action":
		if r.Status != "playing" || r.sess == nil {
			err = errors.New("Kein aktives Duell")
			break
		}
		if msg.Action == nil {
			err = errors.New("Fehlende Aktion")
			break
		}
		player := r.seatToPlayer(seatIdx)
		if _, actErr := r.sess.SubmitPlayerAction(player, *msg.Action); actErr != nil {
			err = actErr
			break
		}
		r.syncTimerTurnLocked()
		if r.sess.Winner() != nil {
			completeEv = m.finishGameLocked(r)
			msgs = append(r.collectRoomBroadcastLocked(), r.collectStateBroadcastLocked()...)
		} else {
			msgs = r.collectStateBroadcastLocked()
		}

	case "settings":
		if r.sess == nil {
			break
		}
		if msg.ChainMode != "" {
			player := r.seatToPlayer(seatIdx)
			r.sess.UpdatePlayerChainMode(player, msg.ChainMode)
			if seat.sendFn != nil {
				msgs = append(msgs, outboundMsg{
					sendFn:  seat.sendFn,
					payload: map[string]any{"type": "state", "state": r.buildStateLocked(seatIdx)},
				})
			}
		}

	case "surrender":
		if r.Status != "playing" || r.sess == nil {
			err = errors.New("Kein aktives Duell")
			break
		}
		player := r.seatToPlayer(seatIdx)
		r.sess.SurrenderPlayer(player)
		completeEv = m.finishGameLocked(r)
		msgs = append(r.collectRoomBroadcastLocked(), r.collectStateBroadcastLocked()...)

	case "rematch":
		if r.Status != "finished" && r.Status != "between_games" {
			err = errors.New("Rematch erst nach Duell-Ende möglich")
			break
		}
		if msg.Want != nil {
			seat.RematchWant = *msg.Want
		} else {
			seat.RematchWant = !seat.RematchWant
		}
		if r.Seats[0] != nil && r.Seats[1] != nil && r.Seats[0].RematchWant && r.Seats[1].RematchWant {
			if r.Status == "between_games" {
				r.GameNumber++
				// Official TCG rule: loser of the previous game goes first!
				if r.LastGameWinner != nil && (*r.LastGameWinner == 0 || *r.LastGameWinner == 1) {
					r.firstSeat = 1 - *r.LastGameWinner
				} else {
					r.firstSeat = 1 - r.firstSeat
				}
			} else {
				// Fresh series after "finished"
				r.SeriesWins = [2]int{0, 0}
				r.GameNumber = 1
				r.SeriesWinner = nil
				r.LastGameWinner = nil
				r.SeriesRecorded = false
				r.firstSeat = 1 - r.firstSeat // swap who goes first!
			}
			r.Seats[0].RematchWant = false
			r.Seats[1].RematchWant = false
			if startErr := m.startDuelLocked(r); startErr != nil {
				err = startErr
				break
			}
			if r.sess != nil && r.sess.Winner() != nil {
				completeEv = m.finishGameLocked(r)
			}
			msgs = append(r.collectRoomBroadcastLocked(), r.collectStateBroadcastLocked()...)
		} else {
			msgs = r.collectRoomBroadcastLocked()
		}

	default:
		err = fmt.Errorf("unbekannter Nachrichtentyp: %q", msg.Type)
	}

	r.mu.Unlock()

	if err != nil {
		return err
	}
	flushOutbound(msgs)
	m.emitMatchComplete(completeEv)
	return nil
}

func (m *Manager) emitMatchComplete(ev *MatchCompleteEvent) {
	if ev != nil && m.OnMatchComplete != nil {
		m.OnMatchComplete(*ev)
	}
}

func (m *Manager) deckDisplayName(id string) string {
	if d, ok := m.validateDeckID(id); ok {
		if d.NameDE != "" {
			return d.NameDE
		}
		if d.NameEN != "" {
			return d.NameEN
		}
	}
	return id
}

func (m *Manager) finishGameLocked(r *Room) *MatchCompleteEvent {
	r.stopTimerLocked()
	if r.sess == nil {
		return nil
	}
	wPtr := r.sess.Winner()
	if wPtr == nil {
		return nil
	}
	winnerPlayer := *wPtr
	winnerSeat := 2 // draw
	if winnerPlayer == 0 || winnerPlayer == 1 {
		winnerSeat = r.playerToSeat(winnerPlayer)
		r.SeriesWins[winnerSeat]++
	}
	lgw := winnerSeat
	r.LastGameWinner = &lgw
	if r.Seats[0] != nil {
		r.Seats[0].RematchWant = false
	}
	if r.Seats[1] != nil {
		r.Seats[1].RematchWant = false
	}

	targetWins := 1
	if r.MatchFormat == "bo3" {
		targetWins = 2
	}

	if winnerSeat < 2 && r.SeriesWins[winnerSeat] >= targetWins {
		sw := winnerSeat
		r.SeriesWinner = &sw
		r.Status = "finished"
		if !r.SeriesRecorded {
			r.SeriesRecorded = true
			ev := m.buildMatchCompleteLocked(r, winnerSeat)
			return &ev
		}
		return nil
	}

	// Bo3 still ongoing, or draw -> allow side-decking / next game
	r.Status = "between_games"
	return nil
}

func (m *Manager) buildMatchCompleteLocked(r *Room, winnerSeat int) MatchCompleteEvent {
	ev := MatchCompleteEvent{
		RoomCode:    r.Code,
		MatchFormat: r.MatchFormat,
		SeriesWins:  r.SeriesWins,
		WinnerSeat:  winnerSeat,
	}
	if r.sess != nil {
		ev.Turns = r.sess.TurnNumber()
	}
	for i := 0; i < 2; i++ {
		if r.Seats[i] == nil {
			continue
		}
		res := MatchSeatResult{
			SeatIndex: i,
			UserID:    r.Seats[i].UserID,
			Name:      r.Seats[i].Name,
			DeckID:    r.Seats[i].DeckID,
			DeckName:  m.deckDisplayName(r.Seats[i].DeckID),
		}
		if r.sess != nil {
			st := r.sess.SnapshotFor(r.seatToPlayer(i))
			res.LP = st.Players[0].LP
			res.WinReasonDE = st.WinReasonDE
			res.WinReasonEN = st.WinReasonEN
		}
		ev.Seats[i] = res
	}
	return ev
}

func (m *Manager) startDuelLocked(r *Room) error {
	if r.Seats[0] == nil || r.Seats[1] == nil {
		return errors.New("Es werden 2 Spieler benötigt")
	}
	seatP0 := r.Seats[r.firstSeat]
	seatP1 := r.Seats[1-r.firstSeat]
	d0, ok0 := m.validateDeckID(seatP0.DeckID)
	d1, ok1 := m.validateDeckID(seatP1.DeckID)
	if !ok0 || !ok1 {
		return ErrInvalidDeck
	}

	r.stopTimerLocked()
	if r.sess != nil {
		r.sess.Close()
		r.sess = nil
	}

	seed := randomUint64()
	if seed == 0 {
		seed = uint64(time.Now().UnixNano())
	}

	sess, err := duel.NewSession(m.cat, nil, duel.Config{
		PlayerDeckMain:  d0.Main,
		PlayerDeckExtra: d0.Extra,
		BotDeckMain:     d1.Main,
		BotDeckExtra:    d1.Extra,
		Format:          r.Format,
		ChainMode:       "auto",
		Seed:            seed,
		ScriptsDir:      m.scriptsDir,
		PvP:             true,
		PlayerNames:     [2]string{seatP0.Name, seatP1.Name},
	})
	if err != nil {
		return fmt.Errorf("PvP-Duell konnte nicht gestartet werden: %w", err)
	}

	sess.PumpToNextStop()
	r.sess = sess
	r.Status = "playing"
	r.matchCount++
	r.Seats[0].Ready = false
	r.Seats[1].Ready = false
	r.Seats[0].RematchWant = false
	r.Seats[1].RematchWant = false
	r.lastTimerTurn = sess.TurnNumber()
	if r.lastTimerTurn < 1 {
		r.lastTimerTurn = 1
	}
	r.turnRemaining = [2]int{r.TurnTimerSec, r.TurnTimerSec}

	if r.sess.Winner() == nil && r.TurnTimerSec > 0 {
		r.startTimerLocked()
	}
	return nil
}

func (r *Room) seatToPlayer(seatIdx int) uint8 {
	return uint8((seatIdx & 1) ^ (r.firstSeat & 1))
}

func (r *Room) playerToSeat(player int) int {
	return (player & 1) ^ (r.firstSeat & 1)
}

func (r *Room) syncTimerTurnLocked() {
	if r.TurnTimerSec <= 0 || r.sess == nil {
		return
	}
	curTurn := r.sess.TurnNumber()
	if curTurn > r.lastTimerTurn {
		r.lastTimerTurn = curTurn
		tp := r.sess.TurnPlayer() & 1
		r.turnRemaining[tp] = r.TurnTimerSec
		opp := 1 - tp
		r.turnRemaining[opp] += 30
		if r.turnRemaining[opp] > r.TurnTimerSec {
			r.turnRemaining[opp] = r.TurnTimerSec
		}
	}
}

func (r *Room) stopTimerLocked() {
	if r.timerCancel != nil {
		close(r.timerCancel)
		r.timerCancel = nil
	}
}

func (r *Room) startTimerLocked() {
	r.stopTimerLocked()
	cancel := make(chan struct{})
	r.timerCancel = cancel
	go r.runTimer(cancel)
}

func (r *Room) runTimer(cancel chan struct{}) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-cancel:
			return
		case <-ticker.C:
			var msgs []outboundMsg
			var completeEv *MatchCompleteEvent
			done := false

			r.mu.Lock()
			if r.timerCancel != cancel || r.Status != "playing" || r.sess == nil || r.sess.Winner() != nil {
				done = true
				r.mu.Unlock()
				return
			}
			r.syncTimerTurnLocked()
			activePlayer, ok := r.sess.ActivePromptPlayer()
			if ok && activePlayer < 2 {
				r.turnRemaining[activePlayer]--
				rem := r.turnRemaining[activePlayer]
				if rem <= 0 {
					r.turnRemaining[activePlayer] = 0
					r.sess.TimeoutPlayer(activePlayer)
					r.timerCancel = nil
					if r.mgr != nil {
						completeEv = r.mgr.finishGameLocked(r)
					} else {
						r.Status = "finished"
					}
					msgs = append(r.collectRoomBroadcastLocked(), r.collectStateBroadcastLocked()...)
					done = true
				} else if rem <= 15 || rem%5 == 0 {
					for seatIdx, seat := range r.Seats {
						if seat == nil || seat.sendFn == nil {
							continue
						}
						myP := r.seatToPlayer(seatIdx)
						oppP := 1 - myP
						activeRel := uint8(1)
						if activePlayer == myP {
							activeRel = 0
						}
						msgs = append(msgs, outboundMsg{
							sendFn: seat.sendFn,
							payload: map[string]any{
								"type":                   "timer",
								"my_remaining_sec":       r.turnRemaining[myP],
								"opponent_remaining_sec": r.turnRemaining[oppP],
								"turn_timer_sec":         r.TurnTimerSec,
								"active_player":          activeRel,
							},
						})
					}
				}
			}
			r.mu.Unlock()

			flushOutbound(msgs)
			if r.mgr != nil {
				r.mgr.emitMatchComplete(completeEv)
			}
			if done {
				return
			}
		}
	}
}

func (r *Room) buildViewLocked(viewerSeat int) RoomView {
	seriesWins := r.SeriesWins
	var seriesWinner *int
	if viewerSeat == 1 {
		seriesWins = [2]int{r.SeriesWins[1], r.SeriesWins[0]}
		if r.SeriesWinner != nil {
			w := *r.SeriesWinner
			if w < 2 {
				w = 1 - w
			}
			seriesWinner = &w
		}
	} else if r.SeriesWinner != nil {
		w := *r.SeriesWinner
		seriesWinner = &w
	}

	v := RoomView{
		Code:         r.Code,
		Status:       r.Status,
		Format:       r.Format,
		MatchFormat:  r.MatchFormat,
		SeriesWins:   seriesWins,
		GameNumber:   r.GameNumber,
		SeriesWinner: seriesWinner,
		TurnTimerSec: r.TurnTimerSec,
		AllowCoach:   r.AllowCoach,
		MySeat:       viewerSeat,
		MatchCount:   r.matchCount,
		CreatedAt:    r.CreatedAt.Unix(),
	}
	if viewerSeat == 0 {
		v.InviteToken = r.InviteToken
	}
	for i := 0; i < 2; i++ {
		sv := SeatView{Seat: i}
		if s := r.Seats[i]; s != nil {
			sv.Occupied = true
			sv.Name = s.Name
			sv.DeckSelected = s.DeckID != ""
			// Zero-leak lobby: hide opponent's DeckID until duel starts!
			if i == viewerSeat || r.Status != "waiting" {
				sv.DeckID = s.DeckID
			}
			sv.Ready = s.Ready
			sv.Connected = s.Connected
			sv.RematchWant = s.RematchWant
		}
		v.Seats[i] = sv
	}
	return v
}

func (r *Room) buildStateLocked(seatIdx int) duel.BoardState {
	p := r.seatToPlayer(seatIdx)
	st := r.sess.SnapshotFor(p)
	oppSeat := r.Seats[1-seatIdx]
	oppConn := oppSeat != nil && oppSeat.Connected
	st.OpponentConnected = &oppConn
	st.TurnTimerSec = r.TurnTimerSec
	if r.TurnTimerSec > 0 {
		st.TurnRemainingSec = r.turnRemaining[p]
	}
	return st
}

func (r *Room) collectRoomBroadcastLocked() []outboundMsg {
	var out []outboundMsg
	for i, seat := range r.Seats {
		if seat == nil || seat.sendFn == nil {
			continue
		}
		view := r.buildViewLocked(i)
		out = append(out, outboundMsg{
			sendFn:  seat.sendFn,
			payload: map[string]any{"type": "room", "room": view},
		})
	}
	return out
}

func (r *Room) collectStateBroadcastLocked() []outboundMsg {
	if r.sess == nil {
		return nil
	}
	var out []outboundMsg
	for i, seat := range r.Seats {
		if seat == nil || seat.sendFn == nil {
			continue
		}
		st := r.buildStateLocked(i)
		out = append(out, outboundMsg{
			sendFn:  seat.sendFn,
			payload: map[string]any{"type": "state", "state": st},
		})
	}
	return out
}

func flushOutbound(msgs []outboundMsg) {
	for _, m := range msgs {
		if m.sendFn != nil {
			_ = m.sendFn(m.payload)
		}
	}
}
