package duel

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"sync"

	"github.com/TobiasSchotter/slop-duel/internal/catalog"
	"github.com/TobiasSchotter/slop-duel/internal/ocgcore"
)

// BotDecider is implemented by internal/ai.Bot to avoid import cycles.
type BotDecider interface {
	Decide(p *Prompt, state *BoardState) (resp []byte, noteDE string, noteEN string)
	SetDifficulty(diff string)
	NotifyRetry()
	ClearRetry()
	Reset(seed uint64)
}

// Config configures a duel session.
type Config struct {
	PlayerDeckMain  []uint32
	PlayerDeckExtra []uint32
	BotDeckMain     []uint32
	BotDeckExtra    []uint32
	Format          string    // "mr5" or "classic"
	Difficulty      string    // "beginner", "normal", "advanced", "pro"
	Speed           string    // "slow", "normal", "fast"
	ChainMode       string    // "auto", "on", "off"
	Seed            uint64
	ScriptsDir      string
	BotControlsBoth bool      // used in automated bot-vs-bot tests
	PvP             bool      // true for 2-human PvP (disables bot, undo, resume; enables per-seat masking)
	PlayerNames     [2]string // optional display names for PvP logs and BoardState
}

// ActionRequest is the friendly JSON payload sent by the frontend when answering a Prompt.
type ActionRequest struct {
	Cancel     bool       `json:"cancel,omitempty"`
	Finish     bool       `json:"finish,omitempty"`
	Cmd        string     `json:"cmd,omitempty"`        // idle: summon|spsummon|reposition|mset|sset|activate|to_bp|to_ep; battle: activate|attack|to_m2|to_ep
	Index      int32      `json:"index,omitempty"`      // card/option/chain index
	Indices    []uint32   `json:"indices,omitempty"`    // card/tribute/sum multi-select
	Yes        bool       `json:"yes,omitempty"`        // yesno / effectyn
	Position   uint32     `json:"position,omitempty"`   // position bit
	Places     [][3]uint8 `json:"places,omitempty"`     // [player, loc, seq]
	Order      []uint8    `json:"order,omitempty"`      // sort order
	Counters   []uint16   `json:"counters,omitempty"`   // counter removal counts
	Announce   uint64     `json:"announce,omitempty"`   // attrib/race bitmask or card code
}

type recordedStep struct {
	player uint8
	resp   []byte
}

type actKey struct {
	player uint8
	code   uint32
}

// Session wraps a single live ocgcore duel between Human (Player 0) and Bot (Player 1).
type Session struct {
	mu  sync.Mutex
	cat *catalog.Catalog
	cfg Config
	bot BotDecider

	duel          *ocgcore.Duel
	lp            [2]int
	turn          int
	turnPlayer    uint8
	phase         uint16
	chain         []ChainLinkView
	prompt        *Prompt
	winner        *int
	winKind       string // "ocg", "surrender", "timeout", "end"
	winReasonCode uint8
	winReasonDE   string
	winReasonEN   string
	logs          []LogEntry
	nextLogID     int

	// Persistent per-duel / per-turn activation counters (immune to 80-entry log truncation)
	duelActs       map[actKey]int
	turnActs       map[actKey]int
	actOrder       []actKey
	lastSelectHint [2]uint64
	playerHints    [2][]PlayerHintView

	speed      string
	paused     bool
	chainModes [2]string
	botNoteDE  string
	botNoteEN  string
	lastEvent  *LogEntry

	// Replay history for deterministic Practice Undo
	history []recordedStep
	// Checkpoints of history lengths right before each human action
	humanCheckpoints []int
}

func NewSession(cat *catalog.Catalog, bot BotDecider, cfg Config) (*Session, error) {
	if cfg.Format == "" {
		cfg.Format = "mr5"
	}
	if cfg.Difficulty == "" {
		cfg.Difficulty = "normal"
	}
	if cfg.Speed == "" {
		cfg.Speed = "normal"
	}
	if cfg.ChainMode == "" {
		cfg.ChainMode = "auto"
	}
	if cfg.Seed == 0 {
		cfg.Seed = 0x5109d0e11337cafe
	}
	if cfg.PvP {
		bot = nil
		cfg.BotControlsBoth = false
	}
	s := &Session{
		cat:        cat,
		cfg:        cfg,
		bot:        bot,
		speed:      cfg.Speed,
		chainModes: [2]string{cfg.ChainMode, cfg.ChainMode},
	}
	if err := s.initDuel(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Session) initDuel() error {
	if s.duel != nil {
		s.duel.Destroy()
		s.duel = nil
	}
	flags := ocgcore.DuelModeMR5
	if s.cfg.Format == "classic" {
		flags = ocgcore.DuelModeMR1
	}
	scriptsDir := s.cfg.ScriptsDir
	if scriptsDir == "" {
		scriptsDir = "data/scripts"
	}
	seed := s.cfg.Seed
	d, err := ocgcore.NewDuel(s.cat, ocgcore.DuelConfig{
		Seed:       [4]uint64{seed, seed ^ 0xbf58476d1ce4e5b9, seed ^ 0x94d049bb133111eb, seed ^ 0x123456789abcdef0},
		Flags:      flags,
		StartingLP: 8000,
		StartDraw:  5,
		DrawPerTrn: 1,
		ScriptsDir: scriptsDir,
	})
	if err != nil {
		return err
	}
	// ocgcore's Startup processor draws from the back of each deck without shuffling;
	// deterministically Fisher-Yates shuffle both main decks using s.cfg.Seed so
	// hands are genuinely randomized while Practice Undo replays remain 100% deterministic.
	rng := rand.New(rand.NewSource(int64(seed)))
	p0Main := append([]uint32(nil), s.cfg.PlayerDeckMain...)
	p1Main := append([]uint32(nil), s.cfg.BotDeckMain...)
	rng.Shuffle(len(p0Main), func(i, j int) { p0Main[i], p0Main[j] = p0Main[j], p0Main[i] })
	rng.Shuffle(len(p1Main), func(i, j int) { p1Main[i], p1Main[j] = p1Main[j], p1Main[i] })

	for _, code := range p0Main {
		d.AddCard(0, code, ocgcore.LocationDeck, 0, ocgcore.PosFaceDownDefense)
	}
	for _, code := range s.cfg.PlayerDeckExtra {
		d.AddCard(0, code, ocgcore.LocationExtra, 0, ocgcore.PosFaceDownDefense)
	}
	for _, code := range p1Main {
		d.AddCard(1, code, ocgcore.LocationDeck, 0, ocgcore.PosFaceDownDefense)
	}
	for _, code := range s.cfg.BotDeckExtra {
		d.AddCard(1, code, ocgcore.LocationExtra, 0, ocgcore.PosFaceDownDefense)
	}
	d.Start()

	s.duel = d
	s.lp = [2]int{8000, 8000}
	s.turn = 0
	s.turnPlayer = 0
	s.phase = ocgcore.PhaseDraw
	s.chain = nil
	s.prompt = nil
	s.winner = nil
	s.winKind = ""
	s.winReasonCode = 0
	s.winReasonDE = ""
	s.winReasonEN = ""
	s.logs = nil
	s.nextLogID = 1
	s.duelActs = make(map[actKey]int)
	s.turnActs = make(map[actKey]int)
	s.actOrder = nil
	s.lastSelectHint = [2]uint64{}
	s.playerHints = [2][]PlayerHintView{}
	s.botNoteDE = ""
	s.botNoteEN = ""
	s.lastEvent = nil
	return nil
}

func (s *Session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.duel != nil {
		s.duel.Destroy()
		s.duel = nil
	}
}

func (s *Session) chainModeFor(player uint8) string {
	if player < 2 && s.chainModes[player] != "" {
		return s.chainModes[player]
	}
	return "auto"
}

func (s *Session) UpdateSettings(speed, difficulty, chainMode *string, paused *bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if speed != nil {
		switch *speed {
		case "slow", "normal", "fast":
			s.speed = *speed
		}
	}
	if difficulty != nil {
		s.cfg.Difficulty = *difficulty
		if s.bot != nil {
			s.bot.SetDifficulty(*difficulty)
		}
	}
	if chainMode != nil {
		switch *chainMode {
		case "auto", "on", "off":
			s.chainModes[0] = *chainMode
		}
	}
	if paused != nil {
		s.paused = *paused
	}
}

// UpdatePlayerChainMode sets the Chain Mode ("auto", "on", "off") for a specific player (0 or 1).
func (s *Session) UpdatePlayerChainMode(player uint8, mode string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if player >= 2 {
		return
	}
	switch mode {
	case "auto", "on", "off":
		s.chainModes[player] = mode
	}
}

func (s *Session) Speed() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.speed
}

func (s *Session) Paused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paused
}

func (s *Session) TurnNumber() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.turn
}

func (s *Session) TurnPlayer() uint8 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.turnPlayer
}

func (s *Session) ActivePromptPlayer() (uint8, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.winner != nil || s.prompt == nil {
		return 0, false
	}
	return s.prompt.Player, true
}

func (s *Session) Winner() *int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.winner == nil {
		return nil
	}
	w := *s.winner
	return &w
}

func (s *Session) Surrender() BoardState {
	return s.SurrenderPlayer(0)
}

// SurrenderPlayer ends the duel with the specified player (0 or 1) conceding.
func (s *Session) SurrenderPlayer(player uint8) BoardState {
	s.mu.Lock()
	defer s.mu.Unlock()
	player &= 1
	if s.winner == nil {
		w := int(1 - player)
		s.winner = &w
		s.winKind = "surrender"
		s.prompt = nil
		if s.cfg.PvP {
			pDE, pEN := s.playerLabel(player)
			s.addPlayerLog(player, "win", 0,
				fmt.Sprintf("%s hat aufgegeben.", pDE),
				fmt.Sprintf("%s surrendered.", pEN))
		} else {
			s.winReasonDE = "Du hast aufgegeben."
			s.winReasonEN = "You surrendered."
			s.addPlayerLog(player, "win", 0, s.winReasonDE, s.winReasonEN)
		}
	}
	return s.snapshotForLocked(player)
}

// TimeoutPlayer ends the duel because the specified player (0 or 1) ran out of turn time.
func (s *Session) TimeoutPlayer(player uint8) {
	s.mu.Lock()
	defer s.mu.Unlock()
	player &= 1
	if s.winner != nil {
		return
	}
	w := int(1 - player)
	s.winner = &w
	s.winKind = "timeout"
	s.prompt = nil
	pDE, pEN := s.playerLabel(player)
	s.addPlayerLog(player, "win", 0,
		fmt.Sprintf("Zeit abgelaufen für %s!", pDE),
		fmt.Sprintf("Time expired for %s!", pEN))
}

// PumpToNextStop advances ocgcore until a prompt is ready or the duel ends.
// If the prompt belongs to Human (0) and chain_mode == "off" on an optional chain, it auto-declines.
// Does NOT execute a Bot turn step — call StepBot() for paced bot actions.
func (s *Session) PumpToNextStop() BoardState {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pumpLocked()
	return s.snapshotLocked()
}

func (s *Session) pumpLocked() bool {
	return s.pumpInternalLocked(true)
}

func (s *Session) pumpReplayLocked() bool {
	return s.pumpInternalLocked(false)
}

// wantsSelfChain lists the rare cards that specifically benefit from chaining onto YOUR OWN Chain Link 1
// (e.g. Lady Labrynth chaining to your own Normal Trap, Dracotail Gulamel chaining to your own Dracotail,
// Forbidden Droplet sending your own Spell as free cost). Everything else (Imperm, Ghost Ogre, Ash,
// Böse Box, Book of Moon, Dominus Impulse, etc.) is auto-passed on own CL1 in Chain: AUTO!
func wantsSelfChain(code uint32) bool {
	switch code {
	case 81497285, // Lady Labrynth of the Silver Castle
		79755671, // Dracotail Gulamel
		24299458: // Forbidden Droplet
		return true
	}
	return false
}

// wantsOwnBattleOrEndWindow lists combo Quick-Plays/Quick Effects that genuinely need own-turn
// Battle Start / Battle End / End Phase timing windows (Tenpai, Sky Striker Raye, Mask Change, Branded in Red).
func wantsOwnBattleOrEndWindow(code uint32) bool {
	switch code {
	case 39931513, // Tenpai Dragon Paidra
		91810826, // Tenpai Dragon Chundra
		65326118, // Tenpai Dragon Fadra
		66730191, // Sangen Kaimen
		82570174, // Sangenpai Bident Dragion
		18969888, // Sangenpai Transcendent Dragion
		26077387, // Sky Striker Ace - Raye
		21143940, // Mask Change
		82738008: // Branded in Red
		return true
	}
	return false
}

// isSelfBoardWipe returns true for cards that wipe/clear your own monsters where dodging with
// Perfekte Toon-Welt (7293697) makes genuine tactical sense even on your own activation.
func isSelfBoardWipe(code uint32) bool {
	switch code {
	case 53129443, // Dark Hole
		53582587, // Torrential Tribute
		73580471, // Black Rose Dragon
		46772449, // Evilswarm Exciton Knight
		90448279, // Divine Arsenal AA-ZEUS - Sky Thunder
		15693423, // Evenly Matched
		38411870, // Needle Ceiling
		99330325, // Interrupted Kaiju Slumber
		57774843: // Judgment Dragon
		return true
	}
	return false
}

// shouldAutoPassEffectYN suppresses repetitive optional continuous MSG_SELECT_EFFECTYN popups
// like Perfekte Toon-Welt (7293697) triggering on every single one of your own harmless activations
// when Chain Mode is "auto" or "off" (never auto-passes in Chain: "on"!).
func (s *Session) shouldAutoPassEffectYN(p *Prompt) bool {
	if s.cfg.BotControlsBoth || p.Kind != "effectyn" || p.Player >= 2 {
		return false
	}
	if !s.cfg.PvP && p.Player != 0 {
		return false
	}
	cm := s.chainModeFor(p.Player)
	if cm == "on" {
		return false
	}
	if p.CardCode == 7293697 && (cm == "auto" || cm == "off") {
		var resolvingLink *ChainLinkView
		for i := range s.chain {
			if s.chain[i].Resolving {
				resolvingLink = &s.chain[i]
				break
			}
		}
		if resolvingLink == nil && len(s.chain) > 0 {
			resolvingLink = &s.chain[len(s.chain)-1]
		}
		if resolvingLink != nil && resolvingLink.Controller == p.Player {
			return !isSelfBoardWipe(resolvingLink.Code)
		}
	}
	return false
}

// shouldAutoPassChain implements crisp, Master-Duel-like Chain: AUTO filtering:
// - Never nags to self-chain onto your own cards (except true self-chainers like Lady Labrynth / Gulamel / Droplet)
// - Never spams 5x passive popups during your own turn/Battle Phase (since you already have IdleCmd/BattleCmd priority!)
// - Always prompts on EVERY response to an opponent activation, EVERY trigger (SpeCount > 0), and Opponent Standby Handtraps!
func (s *Session) shouldAutoPassChain(p *Prompt) bool {
	if s.cfg.BotControlsBoth || p.Player >= 2 || p.Kind != "chain" || p.Forced {
		return false
	}
	if !s.cfg.PvP && p.Player != 0 {
		return false
	}
	cm := s.chainModeFor(p.Player)
	if cm == "off" {
		return true
	}
	if cm != "auto" {
		return false
	}

	// 1. Own card is currently top of Chain: auto-pass unless a true self-chain combo card is activatable.
	if len(s.chain) > 0 && s.chain[len(s.chain)-1].Controller == p.Player {
		for _, act := range p.Activates {
			if wantsSelfChain(act.Code) {
				return false
			}
		}
		return true
	}

	// 2. Own turn, empty chain, passive (non-trigger) window:
	//    You already have full IdleCmd / BattleCmd control on your own turn — auto-pass passive phase/step
	//    checks unless a dedicated Battle/End-Phase combo card (Tenpai, Raye, Mask Change, Branded in Red) is ready!
	if len(s.chain) == 0 && p.SpeCount == 0 && s.turnPlayer == p.Player {
		inBattleOrEnd := s.phase == ocgcore.PhaseBattleStart ||
			s.phase == ocgcore.PhaseBattleStep ||
			s.phase == ocgcore.PhaseBattle ||
			s.phase == ocgcore.PhaseEnd
		if inBattleOrEnd {
			for _, act := range p.Activates {
				if wantsOwnBattleOrEndWindow(act.Code) {
					return false
				}
			}
		}
		return true
	}

	// 3. Opponent's turn, empty chain, passive window:
	//    Skip passive Draw Phase checks (unless SpeCount > 0), but ALLOW Handtraps (Maxx "C",
	//    Artifact Lancea, Dimension Shifter, Mulcharmy Fuwalos) during Opponent's Standby Phase!
	if len(s.chain) == 0 && p.SpeCount == 0 && s.turnPlayer != p.Player {
		if s.phase == ocgcore.PhaseDraw {
			return true
		}
		if s.phase == ocgcore.PhaseStandby {
			for _, act := range p.Activates {
				if act.Location == ocgcore.LocationHand {
					return false
				}
			}
			return true
		}
	}
	return false
}

// pumpInternalLocked advances ocgcore until a prompt is ready, the duel ends, or MSG_RETRY occurs.
// Returns retried=true if ocgcore rejected the previous response with MSG_RETRY (leaving the
// previous processor unit active so caller can restore the previous prompt cleanly without softlocking!).
func (s *Session) pumpInternalLocked(autoPass bool) bool {
	if s.duel == nil || s.winner != nil {
		return false
	}
	for guard := 0; guard < 120; guard++ {
		if s.prompt != nil || s.winner != nil {
			return false
		}
		status, msgs := s.duel.ProcessUntilWait()

		var gotPrompt *Prompt
		gotRetry := false
		for _, m := range msgs {
			if m.Type == ocgcore.MsgRetry {
				gotRetry = true
				continue
			}
			if p := ParsePrompt(s.cat, m); p != nil {
				gotPrompt = p
				continue
			}
			s.consumeEventLocked(m)
		}

		if status == ocgcore.StatusEnd {
			if s.winner == nil {
				w := 2
				s.winner = &w
				s.winKind = "end"
				s.winReasonDE = "Duell beendet."
				s.winReasonEN = "Duel ended."
			}
			s.prompt = nil
			return false
		}

		// CRITICAL: When ocgcore rejects a response, it emits ONLY MSG_RETRY and keeps the same
		// processor unit waiting without re-emitting MSG_SELECT_*. Return immediately so caller
		// restores prevPrompt instead of looping 120x and softlocking!
		if gotRetry && gotPrompt == nil {
			return true
		}

		if gotPrompt != nil {
			if gotPrompt.Player < 2 && s.lastSelectHint[gotPrompt.Player] != 0 {
				ApplySelectHint(s.cat, gotPrompt, s.lastSelectHint[gotPrompt.Player])
				s.lastSelectHint[gotPrompt.Player] = 0
			}
			if autoPass {
				// NEVER surface an empty MSG_SELECT_CHAIN (ocgcore emits cnt=0 for PvP bluff timing windows)
				if gotPrompt.Kind == "chain" && len(gotPrompt.Activates) == 0 {
					resp := ocgcore.RespInt32(-1)
					s.history = append(s.history, recordedStep{player: gotPrompt.Player, resp: resp})
					s.duel.SetResponse(resp)
					continue
				}
				if s.shouldAutoPassChain(gotPrompt) {
					resp := ocgcore.RespInt32(-1)
					s.history = append(s.history, recordedStep{player: gotPrompt.Player, resp: resp})
					s.duel.SetResponse(resp)
					continue
				}
				if s.shouldAutoPassEffectYN(gotPrompt) {
					resp := ocgcore.RespInt32(0)
					s.history = append(s.history, recordedStep{player: gotPrompt.Player, resp: resp})
					s.duel.SetResponse(resp)
					continue
				}
			}
			s.prompt = gotPrompt
			return false
		}
	}
	return false
}

// NeedsBotStep returns true when the engine is waiting for the Bot to answer a prompt.
func (s *Session) NeedsBotStep() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg.PvP || s.bot == nil || s.winner != nil || s.prompt == nil {
		return false
	}
	return s.prompt.Player == 1 || s.cfg.BotControlsBoth
}

// StepBot executes exactly ONE Bot decision and advances to the next stop.
func (s *Session) StepBot() (BoardState, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.winner != nil || s.prompt == nil || s.bot == nil {
		return s.snapshotLocked(), false
	}
	if s.prompt.Player != 1 && !s.cfg.BotControlsBoth {
		return s.snapshotLocked(), false
	}

	snap := s.snapshotLocked()
	resp, noteDE, noteEN := s.bot.Decide(s.prompt, &snap)
	if noteDE != "" {
		s.botNoteDE = noteDE
		s.botNoteEN = noteEN
	}

	prevPrompt := s.prompt
	prevHistLen := len(s.history)
	player := s.prompt.Player
	s.history = append(s.history, recordedStep{player: player, resp: append([]byte(nil), resp...)})
	s.prompt = nil
	s.duel.SetResponse(resp)
	retried := s.pumpLocked()
	if retried {
		// Restore prompt & drop rejected step so bot retries cleanly on next step without softlocking!
		s.bot.NotifyRetry()
		s.prompt = prevPrompt
		s.history = s.history[:prevHistLen]
		return s.snapshotLocked(), true
	}
	s.bot.ClearRetry()

	return s.snapshotLocked(), true
}

// SubmitHumanAction encodes and applies Player 0's response to the active prompt.
func (s *Session) SubmitHumanAction(req ActionRequest) (BoardState, error) {
	return s.SubmitPlayerAction(0, req)
}

// SubmitPlayerAction encodes and applies the specified player's (0 or 1) response to the active prompt.
// For player 1, viewer-relative Places controllers are flipped back to ocgcore coordinates before encoding.
func (s *Session) SubmitPlayerAction(player uint8, req ActionRequest) (BoardState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if player >= 2 {
		return s.snapshotForLocked(0), fmt.Errorf("invalid player %d", player)
	}
	if s.winner != nil {
		return s.snapshotForLocked(player), fmt.Errorf("duel already ended")
	}
	if s.prompt == nil {
		return s.snapshotForLocked(player), fmt.Errorf("no active prompt")
	}
	if s.prompt.Player != player {
		if s.cfg.PvP {
			return s.snapshotForLocked(player), fmt.Errorf("currently waiting for opponent")
		}
		return s.snapshotForLocked(player), fmt.Errorf("currently waiting for bot")
	}

	// Player 1's SnapshotFor(1) puts Player 1 at the bottom (controller 0 in UI);
	// flip place controllers back to ocgcore's raw player IDs before encoding.
	if player == 1 && len(req.Places) > 0 {
		flipped := make([][3]uint8, len(req.Places))
		for i, pl := range req.Places {
			flipped[i] = [3]uint8{pl[0] ^ 1, pl[1], pl[2]}
		}
		req.Places = flipped
	}

	resp, err := encodeHumanAction(s.prompt, req)
	if err != nil {
		return s.snapshotForLocked(player), err
	}

	prevPrompt := s.prompt
	prevHistLen := len(s.history)
	prevCpLen := len(s.humanCheckpoints)

	if !s.cfg.PvP {
		// Only checkpoint top-level player decisions ("idle", "battle", or starting a new chain).
		// Never checkpoint passing a chain (req.Cancel) or responding mid-chain (len(s.chain) > 0),
		// otherwise Undo after an opponent Counter Trap (e.g. Solemn Judgment) would rewind to
		// AFTER the opponent already paid LP cost instead of before the player's actual move!
		switch s.prompt.Kind {
		case "idle", "battle":
			s.humanCheckpoints = append(s.humanCheckpoints, len(s.history))
		case "chain":
			if !req.Cancel && len(s.chain) == 0 {
				s.humanCheckpoints = append(s.humanCheckpoints, len(s.history))
			}
		}
	}
	s.history = append(s.history, recordedStep{player: player, resp: append([]byte(nil), resp...)})

	s.botNoteDE = ""
	s.botNoteEN = ""
	s.prompt = nil
	s.duel.SetResponse(resp)
	retried := s.pumpLocked()
	if retried {
		// ocgcore rejected the response with MSG_RETRY: restore prompt & roll back history!
		s.prompt = prevPrompt
		s.history = s.history[:prevHistLen]
		s.humanCheckpoints = s.humanCheckpoints[:prevCpLen]
		return s.snapshotForLocked(player), fmt.Errorf("ungültige Auswahl (bitte erneut wählen)")
	}
	return s.snapshotForLocked(player), nil
}

// Undo deterministically replays the duel from the initial seed up to before the last human action!
func (s *Session) Undo() (BoardState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cfg.PvP {
		return s.snapshotForLocked(0), fmt.Errorf("Rückgängig ist im PvP deaktiviert")
	}
	if s.winner != nil {
		return s.snapshotLocked(), fmt.Errorf("duel already ended")
	}

	if len(s.humanCheckpoints) == 0 {
		return s.snapshotLocked(), fmt.Errorf("nothing to undo")
	}

	targetLen := s.humanCheckpoints[len(s.humanCheckpoints)-1]
	s.humanCheckpoints = s.humanCheckpoints[:len(s.humanCheckpoints)-1]
	replaySteps := append([]recordedStep(nil), s.history[:targetLen]...)
	s.history = replaySteps

	if err := s.initDuel(); err != nil {
		return s.snapshotLocked(), err
	}
	if s.bot != nil {
		s.bot.Reset(s.cfg.Seed ^ uint64(targetLen)*0x9e3779b97f4a7c15)
	}
	s.pumpReplayLocked()

	for _, step := range replaySteps {
		if s.winner != nil || s.prompt == nil {
			break
		}
		s.prompt = nil
		s.duel.SetResponse(step.resp)
		s.pumpReplayLocked()
	}

	s.addLog("info", 0, "Zug rückgängig gemacht (Übungs-Undo).", "Undid last move (Practice Undo).")
	return s.snapshotLocked(), nil
}

// Restore replays a saved deterministic history (from browser localStorage) to seamlessly
// resume an active duel after a browser reload or server restart!
func (s *Session) Restore(steps []ResumeStep, checkpoints []int) BoardState {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.history = make([]recordedStep, 0, len(steps))
	s.humanCheckpoints = append([]int(nil), checkpoints...)
	s.pumpReplayLocked()

	for _, step := range steps {
		if s.winner != nil || s.prompt == nil {
			break
		}
		resp := append([]byte(nil), step.Resp...)
		s.history = append(s.history, recordedStep{player: step.Player, resp: resp})
		s.prompt = nil
		s.duel.SetResponse(resp)
		s.pumpReplayLocked()
	}
	// Never leave a restored duel stranded on a hidden empty MSG_SELECT_CHAIN timing window.
	if s.winner == nil && s.prompt != nil && s.prompt.Kind == "chain" && len(s.prompt.Activates) == 0 {
		resp := ocgcore.RespInt32(-1)
		s.history = append(s.history, recordedStep{player: s.prompt.Player, resp: resp})
		s.prompt = nil
		s.duel.SetResponse(resp)
		s.pumpLocked()
	}

	return s.snapshotLocked()
}

func (s *Session) Snapshot() BoardState {
	return s.SnapshotFor(0)
}

// SnapshotFor returns a zero-leak, perspective-remapped BoardState for viewer (0 or 1).
// The viewer is always Players[0] (bottom) and the opponent is Players[1] (top).
func (s *Session) SnapshotFor(viewer uint8) BoardState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotForLocked(viewer & 1)
}

func encodeHumanAction(p *Prompt, req ActionRequest) ([]byte, error) {
	switch p.Kind {
	case "idle":
		switch req.Cmd {
		case "summon":
			return ocgcore.RespIdleCmd(0, uint32(req.Index)), nil
		case "spsummon":
			return ocgcore.RespIdleCmd(1, uint32(req.Index)), nil
		case "reposition":
			return ocgcore.RespIdleCmd(2, uint32(req.Index)), nil
		case "mset":
			return ocgcore.RespIdleCmd(3, uint32(req.Index)), nil
		case "sset":
			return ocgcore.RespIdleCmd(4, uint32(req.Index)), nil
		case "activate":
			return ocgcore.RespIdleCmd(5, uint32(req.Index)), nil
		case "to_bp":
			return ocgcore.RespIdleCmd(6, 0), nil
		case "to_ep":
			return ocgcore.RespIdleCmd(7, 0), nil
		default:
			return nil, fmt.Errorf("unknown idle cmd %q", req.Cmd)
		}
	case "battle":
		switch req.Cmd {
		case "activate":
			return ocgcore.RespBattleCmd(0, uint32(req.Index)), nil
		case "attack":
			return ocgcore.RespBattleCmd(1, uint32(req.Index)), nil
		case "to_m2":
			return ocgcore.RespBattleCmd(2, 0), nil
		case "to_ep":
			return ocgcore.RespBattleCmd(3, 0), nil
		default:
			return nil, fmt.Errorf("unknown battle cmd %q", req.Cmd)
		}
	case "chain":
		if req.Cancel {
			if p.Forced {
				return nil, fmt.Errorf("pflichteffekt kann nicht abgebrochen werden")
			}
			return ocgcore.RespInt32(-1), nil
		}
		return ocgcore.RespInt32(req.Index), nil
	case "card", "tribute", "sum":
		if req.Cancel && p.Cancelable {
			return ocgcore.RespInt32(-1), nil
		}
		return ocgcore.RespSelectCards(req.Indices), nil
	case "unselect":
		if req.Cancel || req.Finish {
			return ocgcore.RespSelectUnselectCard(-1), nil
		}
		return ocgcore.RespSelectUnselectCard(req.Index), nil
	case "position":
		return ocgcore.RespInt32(int32(req.Position)), nil
	case "place":
		return ocgcore.RespPlace(req.Places), nil
	case "yesno", "effectyn":
		if req.Yes {
			return ocgcore.RespInt32(1), nil
		}
		return ocgcore.RespInt32(0), nil
	case "option":
		return ocgcore.RespInt32(req.Index), nil
	case "sort":
		if len(req.Order) == 0 || req.Cancel {
			return ocgcore.RespSortDefault(), nil
		}
		return ocgcore.RespSortOrder(req.Order), nil
	case "counter":
		return ocgcore.RespCounters(req.Counters), nil
	case "rps":
		v := req.Index
		if v < 1 || v > 3 {
			v = 1
		}
		return ocgcore.RespInt32(v), nil
	case "announce":
		if p.Type == ocgcore.MsgAnnounceRace {
			return ocgcore.RespUint64(req.Announce), nil
		}
		if p.Type == ocgcore.MsgAnnounceNumber {
			return ocgcore.RespInt32(req.Index), nil
		}
		return ocgcore.RespInt32(int32(req.Announce)), nil
	default:
		return ocgcore.RespInt32(req.Index), nil
	}
}

func (s *Session) playerDisplayName(p uint8) string {
	p &= 1
	if s.cfg.PvP {
		if name := strings.TrimSpace(s.cfg.PlayerNames[p]); name != "" {
			return name
		}
		if p == 0 {
			return "Spieler 1"
		}
		return "Spieler 2"
	}
	if p == 0 {
		return "Du"
	}
	return "Bot"
}

func (s *Session) playerLabel(p uint8) (de, en string) {
	p &= 1
	if s.cfg.PvP {
		if name := strings.TrimSpace(s.cfg.PlayerNames[p]); name != "" {
			return name, name
		}
		if p == 0 {
			return "Spieler 1", "Player 1"
		}
		return "Spieler 2", "Player 2"
	}
	if p == 0 {
		return "Du", "You"
	}
	return "Bot", "Bot"
}

func (s *Session) addLog(kind string, cardCode uint32, textDE, textEN string) {
	s.appendLogLocked(nil, kind, cardCode, textDE, textEN)
}

func (s *Session) addPlayerLog(player uint8, kind string, cardCode uint32, textDE, textEN string) {
	p := player & 1
	s.appendLogLocked(&p, kind, cardCode, textDE, textEN)
}

func (s *Session) appendLogLocked(player *uint8, kind string, cardCode uint32, textDE, textEN string) {
	entry := LogEntry{
		ID:       s.nextLogID,
		Turn:     s.turn,
		Phase:    PhaseName(s.phase),
		Kind:     kind,
		CardCode: cardCode,
		Player:   player,
		TextDE:   textDE,
		TextEN:   textEN,
	}
	s.logs = append(s.logs, entry)
	if kind == "summon" || kind == "chain" || kind == "attack" || kind == "move" {
		cp := entry
		if entry.Player != nil {
			pv := *entry.Player
			cp.Player = &pv
		}
		s.lastEvent = &cp
	}
	s.nextLogID++
	if len(s.logs) > 80 {
		s.logs = s.logs[len(s.logs)-80:]
	}
}

func (s *Session) lookupBoardMonster(con uint8, seq uint32) (code uint32, nameDE, nameEN string, atk int32) {
	if s.duel == nil {
		return 0, "Monster", "Monster", 0
	}
	mz := ocgcore.ParseLocationQuery(s.duel.QueryLocationRaw(con, ocgcore.LocationMZone, ocgcore.QueryCode|ocgcore.QueryAttack|ocgcore.QueryPosition))
	if int(seq) < len(mz) && mz[seq] != nil {
		c := mz[seq]
		// Never leak a face-down defender's identity in attack logs (crucial in PvP for both seats!).
		if (c.Position & ocgcore.PosFaceDown) != 0 {
			return 0, "Verdecktes Monster", "Face-down Monster", 0
		}
		de, en := cardNames(s.cat, c.Code)
		return c.Code, de, en, c.Attack
	}
	return 0, "Monster", "Monster", 0
}

func (s *Session) consumeEventLocked(m ocgcore.RawMessage) {
	r := ocgcore.NewReader(m.Body)
	switch m.Type {
	case ocgcore.MsgHint:
		htype := r.U8()
		pl := r.U8()
		desc := r.U64()
		if htype == ocgcore.HintSelectMsg && pl < 2 {
			s.lastSelectHint[pl] = desc
		} else if htype == ocgcore.HintCard && desc > 0 {
			code := uint32(desc)
			nameDE, nameEN := cardNames(s.cat, code)
			s.addLog("info", code,
				fmt.Sprintf("Effekt angewendet: %s", nameDE),
				fmt.Sprintf("Effect applied: %s", nameEN))
		}

	case ocgcore.MsgPlayerHint:
		pl := r.U8() & 1
		htype := r.U8()
		desc := r.U64()
		switch htype {
		case ocgcore.PhintDescAdd:
			cardID := uint32(desc >> 20)
			if cardID == 0 && desc >= 16 && (desc>>20) == 0 {
				// Legacy 32-bit stringid fallback only when not a system string
				if s.cat.ResolveEffectString(desc) == "" {
					cardID = uint32(desc >> 4)
				}
			}
			txt := s.cat.ResolveEffectString(desc)
			if txt == "" && cardID > 0 {
				nameDE, _ := cardNames(s.cat, cardID)
				txt = nameDE
			}
			if txt != "" {
				dup := false
				for _, existing := range s.playerHints[pl] {
					if existing.Desc == desc {
						dup = true
						break
					}
				}
				if !dup {
					s.playerHints[pl] = append(s.playerHints[pl], PlayerHintView{
						Desc: desc,
						Code: cardID,
						Text: txt,
					})
				}
				pDE, pEN := s.playerLabel(pl)
				s.addPlayerLog(pl, "info", cardID,
					fmt.Sprintf("Aktiver Effekt (%s): %s", pDE, txt),
					fmt.Sprintf("Active effect (%s): %s", pEN, txt))
			}
		case ocgcore.PhintDescRemove:
			cur := s.playerHints[pl]
			for i, h := range cur {
				if h.Desc == desc {
					s.playerHints[pl] = append(cur[:i], cur[i+1:]...)
					break
				}
			}
		}

	case ocgcore.MsgNewTurn:
		s.turnPlayer = r.U8() & 1
		s.turn++
		s.turnActs = make(map[actKey]int)
		pDE, pEN := s.playerLabel(s.turnPlayer)
		s.addPlayerLog(s.turnPlayer, "turn", 0,
			fmt.Sprintf("Zug %d beginnt (%s)", s.turn, pDE),
			fmt.Sprintf("Turn %d begins (%s)", s.turn, pEN))

	case ocgcore.MsgNewPhase:
		s.phase = r.U16()
		pn := PhaseName(s.phase)
		phaseDE := map[string]string{
			"DP": "Draw Phase", "SP": "Standby Phase", "MP1": "Main Phase 1",
			"BP": "Battle Phase", "MP2": "Main Phase 2", "EP": "End Phase",
		}[pn]
		if phaseDE == "" {
			phaseDE = pn
		}
		s.addLog("phase", 0, phaseDE, phaseDE)

	case ocgcore.MsgDraw:
		pl := r.U8()
		cnt := r.U32()
		pDE, pEN := s.playerLabel(pl)
		if cnt == 1 {
			s.addPlayerLog(pl, "move", 0,
				fmt.Sprintf("%s zieht 1 Karte.", pDE),
				fmt.Sprintf("%s draws 1 card.", pEN))
		} else {
			s.addPlayerLog(pl, "move", 0,
				fmt.Sprintf("%s zieht %d Karten.", pDE, cnt),
				fmt.Sprintf("%s draws %d cards.", pEN, cnt))
		}

	case ocgcore.MsgSummoning:
		code := r.U32()
		loc := r.LocInfo()
		de, en := cardNames(s.cat, code)
		pDE, pEN := s.playerLabel(loc.Controller)
		s.addPlayerLog(loc.Controller, "summon", code,
			fmt.Sprintf("%s beschwört %s (Normalbeschwörung).", pDE, de),
			fmt.Sprintf("%s Normal Summons %s.", pEN, en))

	case ocgcore.MsgSpSummoning:
		code := r.U32()
		loc := r.LocInfo()
		de, en := cardNames(s.cat, code)
		pDE, pEN := s.playerLabel(loc.Controller)
		s.addPlayerLog(loc.Controller, "summon", code,
			fmt.Sprintf("%s beschwört %s (Spezialbeschwörung)!", pDE, de),
			fmt.Sprintf("%s Special Summons %s!", pEN, en))

	case ocgcore.MsgFlipSummoning:
		code := r.U32()
		loc := r.LocInfo()
		de, en := cardNames(s.cat, code)
		pDE, pEN := s.playerLabel(loc.Controller)
		s.addPlayerLog(loc.Controller, "summon", code,
			fmt.Sprintf("%s flippbeschwört %s.", pDE, de),
			fmt.Sprintf("%s Flip Summons %s.", pEN, en))

	case ocgcore.MsgSet:
		_ = r.U32()
		loc := r.LocInfo()
		pDE, pEN := s.playerLabel(loc.Controller)
		s.addPlayerLog(loc.Controller, "move", 0,
			fmt.Sprintf("%s setzt eine Karte verdeckt.", pDE),
			fmt.Sprintf("%s Sets a card face-down.", pEN))

	case ocgcore.MsgChaining:
		code := r.U32()
		_ = r.LocInfo()
		tcon := r.U8()
		tloc := uint32(r.U8())
		tseq := r.U32()
		desc := r.U64()
		clNo := int(r.U32())
		de, en := cardNames(s.cat, code)
		eff := s.cat.ResolveEffectString(desc)
		s.chain = append(s.chain, ChainLinkView{
			LinkNo:     clNo,
			Code:       code,
			NameDE:     de,
			NameEN:     en,
			Controller: tcon,
			Location:   tloc,
			Sequence:   tseq,
			EffectText: eff,
		})
		if code != 0 && tcon < 2 {
			ak := actKey{player: tcon, code: code}
			if s.duelActs[ak] == 0 {
				s.actOrder = append(s.actOrder, ak)
			}
			s.duelActs[ak]++
			s.turnActs[ak]++
		}
		pDE, pEN := s.playerLabel(tcon)
		s.addPlayerLog(tcon, "chain", code,
			fmt.Sprintf("Kettenglied %d: %s aktiviert %s.", clNo, pDE, de),
			fmt.Sprintf("Chain Link %d: %s activates %s.", clNo, pEN, en))

	case ocgcore.MsgChainSolving:
		idx := int(r.U8())
		for i := range s.chain {
			s.chain[i].Resolving = (s.chain[i].LinkNo == idx)
		}

	case ocgcore.MsgChainNegated, ocgcore.MsgChainDisabled:
		idx := int(r.U8())
		for i := range s.chain {
			if s.chain[i].LinkNo == idx {
				s.chain[i].Negated = true
				s.addPlayerLog(s.chain[i].Controller, "negate", s.chain[i].Code,
					fmt.Sprintf("Effekt annulliert! Kettenglied %d (%s) wurde negiert.", idx, s.chain[i].NameDE),
					fmt.Sprintf("Effect negated! Chain Link %d (%s) was negated.", idx, s.chain[i].NameEN))
			}
		}

	case ocgcore.MsgChainEnd:
		s.chain = nil

	case ocgcore.MsgAttack:
		atkLoc := r.LocInfo()
		defLoc := r.LocInfo()
		pDE, pEN := s.playerLabel(atkLoc.Controller)
		aCode, aDE, aEN, aATK := s.lookupBoardMonster(atkLoc.Controller, atkLoc.Sequence)
		if defLoc.Location == 0 {
			s.addPlayerLog(atkLoc.Controller, "attack", aCode,
				fmt.Sprintf("%s greift mit %s (%d ATK) direkt an!", pDE, aDE, aATK),
				fmt.Sprintf("%s attacks directly with %s (%d ATK)!", pEN, aEN, aATK))
		} else {
			_, dDE, dEN, dATK := s.lookupBoardMonster(defLoc.Controller, defLoc.Sequence)
			s.addPlayerLog(atkLoc.Controller, "attack", aCode,
				fmt.Sprintf("%s greift mit %s (%d ATK) %s (%d ATK) an!", pDE, aDE, aATK, dDE, dATK),
				fmt.Sprintf("%s attacks %s (%d ATK) with %s (%d ATK)!", pEN, dEN, dATK, aEN, aATK))
		}

	case ocgcore.MsgDamage:
		pl := r.U8()
		amt := int(r.U32())
		if pl < 2 {
			s.lp[pl] -= amt
			if s.lp[pl] < 0 {
				s.lp[pl] = 0
			}
			pDE, pEN := s.playerLabel(pl)
			s.addPlayerLog(pl, "damage", 0,
				fmt.Sprintf("%s erhält %d Schaden (LP: %d).", pDE, amt, s.lp[pl]),
				fmt.Sprintf("%s takes %d damage (LP: %d).", pEN, amt, s.lp[pl]))
		}

	case ocgcore.MsgRecover:
		pl := r.U8()
		amt := int(r.U32())
		if pl < 2 {
			s.lp[pl] += amt
			pDE, pEN := s.playerLabel(pl)
			s.addPlayerLog(pl, "damage", 0,
				fmt.Sprintf("%s erhält +%d LP (LP: %d).", pDE, amt, s.lp[pl]),
				fmt.Sprintf("%s gains +%d LP (LP: %d).", pEN, amt, s.lp[pl]))
		}

	case ocgcore.MsgPayLPCost:
		pl := r.U8()
		amt := int(r.U32())
		if pl < 2 {
			s.lp[pl] -= amt
			if s.lp[pl] < 0 {
				s.lp[pl] = 0
			}
			pDE, pEN := s.playerLabel(pl)
			s.addPlayerLog(pl, "damage", 0,
				fmt.Sprintf("%s zahlt %d LP Kosten (LP: %d).", pDE, amt, s.lp[pl]),
				fmt.Sprintf("%s pays %d LP cost (LP: %d).", pEN, amt, s.lp[pl]))
		}

	case ocgcore.MsgLPUpdate:
		pl := r.U8()
		val := int(r.U32())
		if pl < 2 {
			s.lp[pl] = val
		}

	case ocgcore.MsgTossCoin:
		pl := r.U8()
		cnt := r.U8()
		resDE, resEN := "", ""
		for i := uint8(0); i < cnt; i++ {
			v := r.U8()
			if i > 0 {
				resDE += ", "
				resEN += ", "
			}
			if v == 1 {
				resDE += "Kopf"
				resEN += "Heads"
			} else {
				resDE += "Zahl"
				resEN += "Tails"
			}
		}
		pDE, pEN := s.playerLabel(pl)
		s.addPlayerLog(pl, "info", 0,
			fmt.Sprintf("Münzwurf (%s): %s", pDE, resDE),
			fmt.Sprintf("Coin toss (%s): %s", pEN, resEN))

	case ocgcore.MsgTossDice:
		pl := r.U8()
		cnt := r.U8()
		res := ""
		for i := uint8(0); i < cnt; i++ {
			if i > 0 {
				res += ", "
			}
			res += fmt.Sprintf("%d", r.U8())
		}
		pDE, pEN := s.playerLabel(pl)
		s.addPlayerLog(pl, "info", 0,
			fmt.Sprintf("Würfelwurf (%s): %s", pDE, res),
			fmt.Sprintf("Dice roll (%s): %s", pEN, res))

	case ocgcore.MsgWin:
		w := int(r.U8())
		reason := r.U8()
		s.winner = &w
		s.winKind = "ocg"
		s.winReasonCode = reason
		if s.cfg.PvP {
			de, en := s.formatNeutralWinLog(w, reason)
			s.winReasonDE, s.winReasonEN = de, en
			s.addLog("win", 0, de, en)
		} else {
			s.winReasonDE, s.winReasonEN = winReasonText(w, reason)
			s.addLog("win", 0, s.winReasonDE, s.winReasonEN)
		}
	}
}

func winReasonSuffix(reason uint8) (de, en string) {
	switch reason {
	case 0x01:
		return " (Lebenspunkte auf 0)!", " (LP reduced to 0)!"
	case 0x02:
		return " (Deckout — keine Karten mehr zum Ziehen)!", " (Deckout — no cards left to draw)!"
	case 0x10:
		return " durch Exodia, die Verbotene!", " by Exodia the Forbidden One!"
	default:
		return " das Duell!", " the duel!"
	}
}

func winReasonText(winner int, reason uint8) (string, string) {
	if winner == 2 {
		return "Unentschieden!", "Draw!"
	}
	whoDE, whoEN := "Du gewinnst", "You win"
	if winner == 1 {
		whoDE, whoEN = "Der Bot gewinnt", "Bot wins"
	}
	sufDE, sufEN := winReasonSuffix(reason)
	return whoDE + sufDE, whoEN + sufEN
}

func (s *Session) formatNeutralWinLog(winner int, reason uint8) (string, string) {
	if winner == 2 {
		return "Unentschieden!", "Draw!"
	}
	pDE, pEN := s.playerLabel(uint8(winner))
	sufDE, sufEN := winReasonSuffix(reason)
	return pDE + " gewinnt" + sufDE, pEN + " wins" + sufEN
}

func (s *Session) formatWinReasonFor(viewer uint8) (string, string) {
	if s.winner == nil {
		return "", ""
	}
	w := *s.winner
	if w == 2 {
		if s.winKind == "end" {
			return "Duell beendet.", "Duel ended."
		}
		return "Unentschieden!", "Draw!"
	}
	if !s.cfg.PvP {
		if s.winReasonDE != "" || s.winReasonEN != "" {
			return s.winReasonDE, s.winReasonEN
		}
		return winReasonText(w, s.winReasonCode)
	}
	oppName := s.playerDisplayName(1 - viewer)
	viewerWon := w == int(viewer)
	switch s.winKind {
	case "surrender":
		if viewerWon {
			return fmt.Sprintf("%s hat aufgegeben — Du gewinnst!", oppName),
				fmt.Sprintf("%s surrendered — You win!", oppName)
		}
		return "Du hast aufgegeben.", "You surrendered."
	case "timeout":
		if viewerWon {
			return fmt.Sprintf("Zeit abgelaufen (%s) — Du gewinnst!", oppName),
				fmt.Sprintf("Time expired (%s) — You win!", oppName)
		}
		return fmt.Sprintf("Deine Zeit ist abgelaufen — %s gewinnt!", oppName),
			fmt.Sprintf("Your time expired — %s wins!", oppName)
	default:
		whoDE, whoEN := "Du gewinnst", "You win"
		if !viewerWon {
			whoDE = oppName + " gewinnt"
			whoEN = oppName + " wins"
		}
		sufDE, sufEN := winReasonSuffix(s.winReasonCode)
		return whoDE + sufDE, whoEN + sufEN
	}
}

func remapPromptCards(cards []PromptCard, viewer uint8) []PromptCard {
	if len(cards) == 0 {
		return nil
	}
	out := make([]PromptCard, len(cards))
	copy(out, cards)
	if viewer != 0 {
		for i := range out {
			out[i].Controller ^= viewer
		}
	}
	return out
}

func clonePromptForViewer(p *Prompt, viewer uint8) *Prompt {
	if p == nil {
		return nil
	}
	cp := *p
	cp.Player = p.Player ^ viewer
	cp.Summons = remapPromptCards(p.Summons, viewer)
	cp.SpSummons = remapPromptCards(p.SpSummons, viewer)
	cp.Repos = remapPromptCards(p.Repos, viewer)
	cp.MSets = remapPromptCards(p.MSets, viewer)
	cp.SSets = remapPromptCards(p.SSets, viewer)
	cp.Activates = remapPromptCards(p.Activates, viewer)
	cp.Attacks = remapPromptCards(p.Attacks, viewer)
	cp.Cards = remapPromptCards(p.Cards, viewer)
	if len(p.Options) > 0 {
		cp.Options = append([]PromptOption(nil), p.Options...)
	}
	if len(p.AnnounceOpcodes) > 0 {
		cp.AnnounceOpcodes = append([]uint64(nil), p.AnnounceOpcodes...)
	}
	if len(p.AnnounceOpHex) > 0 {
		cp.AnnounceOpHex = append([]string(nil), p.AnnounceOpHex...)
	}
	if len(p.Numbers) > 0 {
		cp.Numbers = append([]uint64(nil), p.Numbers...)
	}
	// Note: ocgcore's MSG_SELECT_PLACE / MSG_SELECT_DISFIELD bitmask (PlaceMask) is ALREADY
	// viewer-relative (bits 0..15 = p.Player's own zones, bits 16..31 = opponent's zones),
	// so PlaceMask stays intact while SubmitPlayerAction flips req.Places[i][0] ^= 1 for player 1.
	return &cp
}

func cloneLogEntryForViewer(e LogEntry, viewer uint8) LogEntry {
	if e.Player != nil {
		p := (*e.Player) ^ viewer
		e.Player = &p
	}
	return e
}

func (s *Session) snapshotLocked() BoardState {
	return s.snapshotForLocked(0)
}

func (s *Session) snapshotForLocked(viewer uint8) BoardState {
	viewer &= 1

	chainCopy := make([]ChainLinkView, len(s.chain))
	for i, cl := range s.chain {
		cl.Controller ^= viewer
		chainCopy[i] = cl
	}
	logsCopy := make([]LogEntry, len(s.logs))
	for i, lg := range s.logs {
		logsCopy[i] = cloneLogEntryForViewer(lg, viewer)
	}
	var lastEventCopy *LogEntry
	if s.lastEvent != nil {
		cp := cloneLogEntryForViewer(*s.lastEvent, viewer)
		lastEventCopy = &cp
	}

	var resume *ResumeState
	if !s.cfg.PvP && s.winner == nil {
		rSteps := make([]ResumeStep, len(s.history))
		for i, h := range s.history {
			rSteps[i] = ResumeStep{Player: h.player, Resp: h.resp}
		}
		resume = &ResumeState{
			Seed:        s.cfg.Seed,
			Format:      s.cfg.Format,
			Difficulty:  s.cfg.Difficulty,
			Speed:       s.speed,
			ChainMode:   s.chainModeFor(0),
			Steps:       rSteps,
			Checkpoints: append([]int(nil), s.humanCheckpoints...),
		}
	}

	actStats := make([]ActivationStat, 0, len(s.actOrder))
	for _, ak := range s.actOrder {
		actStats = append(actStats, ActivationStat{
			Player:    ak.player ^ viewer,
			Code:      ak.code,
			DuelCount: s.duelActs[ak],
			TurnCount: s.turnActs[ak],
		})
	}

	var winnerCopy *int
	if s.winner != nil {
		w := *s.winner
		if w < 2 {
			w ^= int(viewer)
		}
		winnerCopy = &w
	}
	winDE, winEN := s.formatWinReasonFor(viewer)

	var promptView *Prompt
	waitingForOpp := false
	if s.prompt != nil {
		if s.prompt.Player == viewer {
			promptView = clonePromptForViewer(s.prompt, viewer)
		} else if !s.cfg.PvP && viewer == 0 {
			// Preserve exact Bot-mode behavior where Player 0 sees the bot's prompt header/progress.
			promptView = clonePromptForViewer(s.prompt, 0)
		} else {
			// PvP zero-leak: NEVER expose opponent's private prompt!
			waitingForOpp = (s.winner == nil)
		}
	}

	mode := "bot"
	var myName, oppName string
	if s.cfg.PvP {
		mode = "pvp"
		myName = s.playerDisplayName(viewer)
		oppName = s.playerDisplayName(1 - viewer)
	}

	bs := BoardState{
		Turn:               s.turn,
		TurnPlayer:         s.turnPlayer ^ viewer,
		Phase:              s.phase,
		PhaseName:          PhaseName(s.phase),
		Chain:              chainCopy,
		Prompt:             promptView,
		WaitingForOpponent: waitingForOpp,
		Winner:             winnerCopy,
		WinReasonDE:        winDE,
		WinReasonEN:        winEN,
		CanUndo:            !s.cfg.PvP && s.winner == nil && len(s.humanCheckpoints) > 0,
		Difficulty:         s.cfg.Difficulty,
		Speed:              s.speed,
		Paused:             s.paused,
		ChainMode:          s.chainModeFor(viewer),
		Format:             s.cfg.Format,
		Mode:               mode,
		MyName:             myName,
		OpponentName:       oppName,
		BotNoteDE:          s.botNoteDE,
		BotNoteEN:          s.botNoteEN,
		LastEvent:          lastEventCopy,
		RecentLogs:         logsCopy,
		ActivationStats:    actStats,
		Resume:             resume,
	}

	if s.duel == nil {
		return bs
	}

	// slot 0 = viewer (bottom), slot 1 = opponent (top)
	for slot := uint8(0); slot < 2; slot++ {
		rawP := slot ^ viewer
		isOpp := slot == 1

		pb := PlayerBoard{
			LP:          s.lp[rawP],
			DeckCount:   int(s.duel.QueryCount(rawP, ocgcore.LocationDeck)),
			ExtraCount:  int(s.duel.QueryCount(rawP, ocgcore.LocationExtra)),
			Hand:        []CardView{},
			MZone:       make([]*CardView, 7),
			SZone:       make([]*CardView, 6),
			Grave:       []CardView{},
			Banished:    []CardView{},
			Extra:       []CardView{},
			ActiveHints: append([]PlayerHintView(nil), s.playerHints[rawP]...),
		}

		// Hand (mask opponent's non-public hand cards)
		handRaw := ocgcore.ParseLocationQuery(s.duel.QueryLocationRaw(rawP, ocgcore.LocationHand, ocgcore.QueryBoardFlags))
		for i, c := range handRaw {
			if c == nil {
				continue
			}
			hide := isOpp && !c.IsPublic
			pb.Hand = append(pb.Hand, s.toCardView(c, slot, ocgcore.LocationHand, uint32(i), hide))
		}

		// Monster Zones (0..4 main, 5..6 EMZ) — respect EFFECT_PUBLIC (e.g. Mind Scan!)
		mzRaw := ocgcore.ParseLocationQuery(s.duel.QueryLocationRaw(rawP, ocgcore.LocationMZone, ocgcore.QueryBoardFlags))
		for i, c := range mzRaw {
			if i >= 7 || c == nil {
				continue
			}
			hide := isOpp && (c.Position&ocgcore.PosFaceDown != 0) && !c.IsPublic
			cv := s.toCardView(c, slot, ocgcore.LocationMZone, uint32(i), hide)
			pb.MZone[i] = &cv
		}

		// Spell/Trap Zones (0..4 S/T, 5 Field) — respect EFFECT_PUBLIC (e.g. Mind Scan!)
		szRaw := ocgcore.ParseLocationQuery(s.duel.QueryLocationRaw(rawP, ocgcore.LocationSZone, ocgcore.QueryBoardFlags))
		for i, c := range szRaw {
			if i >= 6 || c == nil {
				continue
			}
			hide := isOpp && (c.Position&ocgcore.PosFaceDown != 0) && !c.IsPublic
			cv := s.toCardView(c, slot, ocgcore.LocationSZone, uint32(i), hide)
			pb.SZone[i] = &cv
		}

		// Graveyard (always public)
		gyRaw := ocgcore.ParseLocationQuery(s.duel.QueryLocationRaw(rawP, ocgcore.LocationGrave, ocgcore.QueryBoardFlags))
		for i, c := range gyRaw {
			if c == nil {
				continue
			}
			pb.Grave = append(pb.Grave, s.toCardView(c, slot, ocgcore.LocationGrave, uint32(i), false))
		}

		// Banished (mask opponent face-down banished)
		rmRaw := ocgcore.ParseLocationQuery(s.duel.QueryLocationRaw(rawP, ocgcore.LocationRemoved, ocgcore.QueryBoardFlags))
		for i, c := range rmRaw {
			if c == nil {
				continue
			}
			hide := isOpp && (c.Position&ocgcore.PosFaceDown != 0)
			pb.Banished = append(pb.Banished, s.toCardView(c, slot, ocgcore.LocationRemoved, uint32(i), hide))
		}

		// Extra Deck (full view for viewer; only face-up Pendulums for opponent)
		exRaw := ocgcore.ParseLocationQuery(s.duel.QueryLocationRaw(rawP, ocgcore.LocationExtra, ocgcore.QueryBoardFlags))
		for i, c := range exRaw {
			if c == nil {
				continue
			}
			if isOpp && (c.Position&ocgcore.PosFaceUp == 0) {
				continue
			}
			pb.Extra = append(pb.Extra, s.toCardView(c, slot, ocgcore.LocationExtra, uint32(i), false))
		}

		// Remaining Main Deck contents for viewer ONLY (sorted by card ID so draw order is NEVER leaked).
		if !isOpp {
			deckRaw := ocgcore.ParseLocationQuery(s.duel.QueryLocationRaw(rawP, ocgcore.LocationDeck, ocgcore.QueryCode))
			deckIDs := make([]uint32, 0, len(deckRaw))
			for _, c := range deckRaw {
				if c != nil && c.Code != 0 {
					deckIDs = append(deckIDs, c.Code)
				}
			}
			slices.Sort(deckIDs)
			pb.Deck = deckIDs
		}

		bs.Players[slot] = pb
	}

	return bs
}

func (s *Session) toCardView(c *ocgcore.QueriedCard, con uint8, loc uint32, seq uint32, hide bool) CardView {
	if hide {
		return CardView{
			Code:       0,
			Position:   c.Position,
			Sequence:   seq,
			Location:   loc,
			Controller: con,
			Hidden:     true,
		}
	}
	de, en := cardNames(s.cat, c.Code)
	disabled := (loc == ocgcore.LocationMZone || loc == ocgcore.LocationSZone) &&
		(c.Position&ocgcore.PosFaceUp != 0) &&
		(c.Status&(ocgcore.CardStatusDisabled|ocgcore.CardStatusForbidden) != 0)
	return CardView{
		Code:        c.Code,
		NameDE:      de,
		NameEN:      en,
		Position:    c.Position,
		Type:        c.Type,
		Level:       c.Level,
		Rank:        c.Rank,
		Attribute:   c.Attribute,
		Attack:      c.Attack,
		Defense:     c.Defense,
		BaseAttack:  c.BaseAttack,
		BaseDefense: c.BaseDefense,
		Overlays:    c.Overlays,
		Counters:    c.Counters,
		LScale:      c.LScale,
		RScale:      c.RScale,
		Link:        c.Link,
		LinkMarker:  c.LinkMarker,
		Sequence:    seq,
		Location:    loc,
		Controller:  con,
		Disabled:    disabled,
	}
}
