package duel

import (
	"fmt"
	"math/rand"
	"slices"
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
}

// Config configures a duel session.
type Config struct {
	PlayerDeckMain  []uint32
	PlayerDeckExtra []uint32
	BotDeckMain     []uint32
	BotDeckExtra    []uint32
	Format          string // "mr5" or "classic"
	Difficulty      string // "beginner", "normal", "advanced", "pro"
	Speed           string // "slow", "normal", "fast"
	ChainMode       string // "auto", "on", "off"
	Seed            uint64
	ScriptsDir      string
	BotControlsBoth bool // used in automated bot-vs-bot tests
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

	duel        *ocgcore.Duel
	lp          [2]int
	turn        int
	turnPlayer  uint8
	phase       uint16
	chain       []ChainLinkView
	prompt      *Prompt
	winner      *int
	winReasonDE string
	winReasonEN string
	logs        []LogEntry
	nextLogID   int

	// Persistent per-duel / per-turn activation counters (immune to 80-entry log truncation)
	duelActs       map[actKey]int
	turnActs       map[actKey]int
	actOrder       []actKey
	lastSelectHint [2]uint64

	speed     string
	paused    bool
	chainMode string
	botNoteDE string
	botNoteEN string
	lastEvent *LogEntry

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
	s := &Session{
		cat:       cat,
		cfg:       cfg,
		bot:       bot,
		speed:     cfg.Speed,
		chainMode: cfg.ChainMode,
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
	s.winReasonDE = ""
	s.winReasonEN = ""
	s.logs = nil
	s.nextLogID = 1
	s.duelActs = make(map[actKey]int)
	s.turnActs = make(map[actKey]int)
	s.actOrder = nil
	s.lastSelectHint = [2]uint64{}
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
			s.chainMode = *chainMode
		}
	}
	if paused != nil {
		s.paused = *paused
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

func (s *Session) Surrender() BoardState {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := 1
	s.winner = &w
	s.winReasonDE = "Du hast aufgegeben."
	s.winReasonEN = "You surrendered."
	s.prompt = nil
	s.addLog("win", 0, s.winReasonDE, s.winReasonEN)
	return s.snapshotLocked()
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

// shouldAutoPassChain implements crisp, Master-Duel-like Chain: AUTO filtering:
// - Never nags to self-chain onto your own cards (except true self-chainers like Lady Labrynth / Gulamel / Droplet)
// - Never spams 5x passive popups during your own turn/Battle Phase (since you already have IdleCmd/BattleCmd priority!)
// - Always prompts on EVERY response to a Bot activation, EVERY trigger (SpeCount > 0), and Opponent Standby Handtraps!
func (s *Session) shouldAutoPassChain(p *Prompt) bool {
	if s.cfg.BotControlsBoth || p.Player != 0 || p.Kind != "chain" || p.Forced {
		return false
	}
	if s.chainMode == "off" {
		return true
	}
	if s.chainMode != "auto" {
		return false
	}

	// 1. Own card is currently top of Chain: auto-pass unless a true self-chain combo card is activatable.
	if len(s.chain) > 0 && s.chain[len(s.chain)-1].Controller == 0 {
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
	if len(s.chain) == 0 && p.SpeCount == 0 && s.turnPlayer == 0 {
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
	if len(s.chain) == 0 && p.SpeCount == 0 && s.turnPlayer == 1 {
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

		if gotRetry && s.bot != nil {
			s.bot.NotifyRetry()
		}

		if status == ocgcore.StatusEnd {
			if s.winner == nil {
				w := 2
				s.winner = &w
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
					s.history = append(s.history, recordedStep{player: 0, resp: resp})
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
	if s.winner != nil || s.prompt == nil {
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
		s.prompt = prevPrompt
		s.history = s.history[:prevHistLen]
		return s.snapshotLocked(), true
	}
	s.bot.ClearRetry()

	return s.snapshotLocked(), true
}

// SubmitHumanAction encodes and applies Player 0's response to the active prompt.
func (s *Session) SubmitHumanAction(req ActionRequest) (BoardState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.winner != nil {
		return s.snapshotLocked(), fmt.Errorf("duel already ended")
	}
	if s.prompt == nil {
		return s.snapshotLocked(), fmt.Errorf("no active prompt")
	}
	if s.prompt.Player != 0 {
		return s.snapshotLocked(), fmt.Errorf("currently waiting for bot")
	}

	resp, err := encodeHumanAction(s.prompt, req)
	if err != nil {
		return s.snapshotLocked(), err
	}

	prevPrompt := s.prompt
	prevHistLen := len(s.history)
	prevCpLen := len(s.humanCheckpoints)

	// Only checkpoint top-level player decisions ("idle", "battle", "chain")!
	// That way, if you accidentally activate a card and get stuck in a non-cancelable
	// sub-prompt (like "select option" or "discard cost"), Undo cleanly rewinds back
	// to right BEFORE you activated that card instead of trapping you mid-effect!
	switch s.prompt.Kind {
	case "idle", "battle", "chain":
		s.humanCheckpoints = append(s.humanCheckpoints, len(s.history))
	}
	s.history = append(s.history, recordedStep{player: 0, resp: append([]byte(nil), resp...)})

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
		return s.snapshotLocked(), fmt.Errorf("ungültige Auswahl (bitte erneut wählen)")
	}
	return s.snapshotLocked(), nil
}

// Undo deterministically replays the duel from the initial seed up to before the last human action!
func (s *Session) Undo() (BoardState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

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

	return s.snapshotLocked()
}

func (s *Session) Snapshot() BoardState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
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

func (s *Session) playerLabel(p uint8) (de, en string) {
	if p == 0 {
		return "Du", "You"
	}
	return "Bot", "Bot"
}

func (s *Session) addLog(kind string, cardCode uint32, textDE, textEN string) {
	entry := LogEntry{
		ID:       s.nextLogID,
		Turn:     s.turn,
		Phase:    PhaseName(s.phase),
		Kind:     kind,
		CardCode: cardCode,
		TextDE:   textDE,
		TextEN:   textEN,
	}
	s.logs = append(s.logs, entry)
	if kind == "summon" || kind == "chain" || kind == "attack" || kind == "move" {
		cp := entry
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
		if con == 1 && (c.Position&ocgcore.PosFaceDown != 0) {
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
		}

	case ocgcore.MsgNewTurn:
		s.turnPlayer = r.U8() & 1
		s.turn++
		s.turnActs = make(map[actKey]int)
		pDE, pEN := s.playerLabel(s.turnPlayer)
		s.addLog("turn", 0,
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
			s.addLog("move", 0,
				fmt.Sprintf("%s zieht 1 Karte.", pDE),
				fmt.Sprintf("%s draws 1 card.", pEN))
		} else {
			s.addLog("move", 0,
				fmt.Sprintf("%s zieht %d Karten.", pDE, cnt),
				fmt.Sprintf("%s draws %d cards.", pEN, cnt))
		}

	case ocgcore.MsgSummoning:
		code := r.U32()
		loc := r.LocInfo()
		de, en := cardNames(s.cat, code)
		pDE, pEN := s.playerLabel(loc.Controller)
		s.addLog("summon", code,
			fmt.Sprintf("%s beschwört %s (Normalbeschwörung).", pDE, de),
			fmt.Sprintf("%s Normal Summons %s.", pEN, en))

	case ocgcore.MsgSpSummoning:
		code := r.U32()
		loc := r.LocInfo()
		de, en := cardNames(s.cat, code)
		pDE, pEN := s.playerLabel(loc.Controller)
		s.addLog("summon", code,
			fmt.Sprintf("%s beschwört %s (Spezialbeschwörung)!", pDE, de),
			fmt.Sprintf("%s Special Summons %s!", pEN, en))

	case ocgcore.MsgFlipSummoning:
		code := r.U32()
		loc := r.LocInfo()
		de, en := cardNames(s.cat, code)
		pDE, pEN := s.playerLabel(loc.Controller)
		s.addLog("summon", code,
			fmt.Sprintf("%s flippbeschwört %s.", pDE, de),
			fmt.Sprintf("%s Flip Summons %s.", pEN, en))

	case ocgcore.MsgSet:
		_ = r.U32()
		loc := r.LocInfo()
		pDE, pEN := s.playerLabel(loc.Controller)
		s.addLog("move", 0,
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
		s.addLog("chain", code,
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
				s.addLog("chain", s.chain[i].Code,
					fmt.Sprintf("Kettenglied %d (%s) wurde annulliert!", idx, s.chain[i].NameDE),
					fmt.Sprintf("Chain Link %d (%s) was negated!", idx, s.chain[i].NameEN))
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
			s.addLog("attack", aCode,
				fmt.Sprintf("%s greift mit %s (%d ATK) direkt an!", pDE, aDE, aATK),
				fmt.Sprintf("%s attacks directly with %s (%d ATK)!", pEN, aEN, aATK))
		} else {
			_, dDE, dEN, dATK := s.lookupBoardMonster(defLoc.Controller, defLoc.Sequence)
			s.addLog("attack", aCode,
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
			s.addLog("damage", 0,
				fmt.Sprintf("%s erhält %d Schaden (LP: %d).", pDE, amt, s.lp[pl]),
				fmt.Sprintf("%s takes %d damage (LP: %d).", pEN, amt, s.lp[pl]))
		}

	case ocgcore.MsgRecover:
		pl := r.U8()
		amt := int(r.U32())
		if pl < 2 {
			s.lp[pl] += amt
			pDE, pEN := s.playerLabel(pl)
			s.addLog("damage", 0,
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
			s.addLog("damage", 0,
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
		s.addLog("info", 0,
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
		s.addLog("info", 0,
			fmt.Sprintf("Würfelwurf (%s): %s", pDE, res),
			fmt.Sprintf("Dice roll (%s): %s", pEN, res))

	case ocgcore.MsgWin:
		w := int(r.U8())
		reason := r.U8()
		s.winner = &w
		s.winReasonDE, s.winReasonEN = winReasonText(w, reason)
		s.addLog("win", 0, s.winReasonDE, s.winReasonEN)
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
	switch reason {
	case 0x01:
		return whoDE + " (Lebenspunkte auf 0)!", whoEN + " (LP reduced to 0)!"
	case 0x02:
		return whoDE + " (Deckout — keine Karten mehr zum Ziehen)!", whoEN + " (Deckout — no cards left to draw)!"
	case 0x10:
		return whoDE + " durch Exodia, die Verbotene!", whoEN + " by Exodia the Forbidden One!"
	default:
		return whoDE + " das Duell!", whoEN + " the duel!"
	}
}

func (s *Session) snapshotLocked() BoardState {
	chainCopy := make([]ChainLinkView, len(s.chain))
	copy(chainCopy, s.chain)
	logsCopy := make([]LogEntry, len(s.logs))
	copy(logsCopy, s.logs)

	var resume *ResumeState
	if s.winner == nil {
		rSteps := make([]ResumeStep, len(s.history))
		for i, h := range s.history {
			rSteps[i] = ResumeStep{Player: h.player, Resp: h.resp}
		}
		resume = &ResumeState{
			Seed:        s.cfg.Seed,
			Format:      s.cfg.Format,
			Difficulty:  s.cfg.Difficulty,
			Speed:       s.speed,
			ChainMode:   s.chainMode,
			Steps:       rSteps,
			Checkpoints: append([]int(nil), s.humanCheckpoints...),
		}
	}

	actStats := make([]ActivationStat, 0, len(s.actOrder))
	for _, ak := range s.actOrder {
		actStats = append(actStats, ActivationStat{
			Player:    ak.player,
			Code:      ak.code,
			DuelCount: s.duelActs[ak],
			TurnCount: s.turnActs[ak],
		})
	}

	bs := BoardState{
		Turn:            s.turn,
		TurnPlayer:      s.turnPlayer,
		Phase:           s.phase,
		PhaseName:       PhaseName(s.phase),
		Chain:           chainCopy,
		Prompt:          s.prompt,
		Winner:          s.winner,
		WinReasonDE:     s.winReasonDE,
		WinReasonEN:     s.winReasonEN,
		CanUndo:         len(s.humanCheckpoints) > 0,
		Difficulty:      s.cfg.Difficulty,
		Speed:           s.speed,
		Paused:          s.paused,
		ChainMode:       s.chainMode,
		Format:          s.cfg.Format,
		BotNoteDE:       s.botNoteDE,
		BotNoteEN:       s.botNoteEN,
		LastEvent:       s.lastEvent,
		RecentLogs:      logsCopy,
		ActivationStats: actStats,
		Resume:          resume,
	}

	if s.duel == nil {
		return bs
	}

	for p := uint8(0); p < 2; p++ {
		pb := PlayerBoard{
			LP:         s.lp[p],
			DeckCount:  int(s.duel.QueryCount(p, ocgcore.LocationDeck)),
			ExtraCount: int(s.duel.QueryCount(p, ocgcore.LocationExtra)),
			Hand:       []CardView{},
			MZone:      make([]*CardView, 7),
			SZone:      make([]*CardView, 6),
			Grave:      []CardView{},
			Banished:   []CardView{},
			Extra:      []CardView{},
		}

		// Hand
		handRaw := ocgcore.ParseLocationQuery(s.duel.QueryLocationRaw(p, ocgcore.LocationHand, ocgcore.QueryBoardFlags))
		for i, c := range handRaw {
			if c == nil {
				continue
			}
			hide := p == 1 && !c.IsPublic
			pb.Hand = append(pb.Hand, s.toCardView(c, p, ocgcore.LocationHand, uint32(i), hide))
		}

		// Monster Zones (0..4 main, 5..6 EMZ) — respect EFFECT_PUBLIC (e.g. Mind Scan!)
		mzRaw := ocgcore.ParseLocationQuery(s.duel.QueryLocationRaw(p, ocgcore.LocationMZone, ocgcore.QueryBoardFlags))
		for i, c := range mzRaw {
			if i >= 7 || c == nil {
				continue
			}
			hide := p == 1 && (c.Position&ocgcore.PosFaceDown != 0) && !c.IsPublic
			cv := s.toCardView(c, p, ocgcore.LocationMZone, uint32(i), hide)
			pb.MZone[i] = &cv
		}

		// Spell/Trap Zones (0..4 S/T, 5 Field) — respect EFFECT_PUBLIC (e.g. Mind Scan!)
		szRaw := ocgcore.ParseLocationQuery(s.duel.QueryLocationRaw(p, ocgcore.LocationSZone, ocgcore.QueryBoardFlags))
		for i, c := range szRaw {
			if i >= 6 || c == nil {
				continue
			}
			hide := p == 1 && (c.Position&ocgcore.PosFaceDown != 0) && !c.IsPublic
			cv := s.toCardView(c, p, ocgcore.LocationSZone, uint32(i), hide)
			pb.SZone[i] = &cv
		}

		// Graveyard (always public)
		gyRaw := ocgcore.ParseLocationQuery(s.duel.QueryLocationRaw(p, ocgcore.LocationGrave, ocgcore.QueryBoardFlags))
		for i, c := range gyRaw {
			if c == nil {
				continue
			}
			pb.Grave = append(pb.Grave, s.toCardView(c, p, ocgcore.LocationGrave, uint32(i), false))
		}

		// Banished (mask opponent face-down banished)
		rmRaw := ocgcore.ParseLocationQuery(s.duel.QueryLocationRaw(p, ocgcore.LocationRemoved, ocgcore.QueryBoardFlags))
		for i, c := range rmRaw {
			if c == nil {
				continue
			}
			hide := p == 1 && (c.Position&ocgcore.PosFaceDown != 0)
			pb.Banished = append(pb.Banished, s.toCardView(c, p, ocgcore.LocationRemoved, uint32(i), hide))
		}

		// Extra Deck (full view for Player 0; only face-up Pendulums for Player 1)
		exRaw := ocgcore.ParseLocationQuery(s.duel.QueryLocationRaw(p, ocgcore.LocationExtra, ocgcore.QueryBoardFlags))
		for i, c := range exRaw {
			if c == nil {
				continue
			}
			if p == 1 && (c.Position&ocgcore.PosFaceUp == 0) {
				continue
			}
			pb.Extra = append(pb.Extra, s.toCardView(c, p, ocgcore.LocationExtra, uint32(i), false))
		}

		// Remaining Main Deck contents for Player 0 (sorted by card ID so draw order is NEVER leaked,
		// giving the AI Coach accurate search targets for cards like Toon World / Pot of Prosperity).
		if p == 0 {
			deckRaw := ocgcore.ParseLocationQuery(s.duel.QueryLocationRaw(0, ocgcore.LocationDeck, ocgcore.QueryCode))
			deckIDs := make([]uint32, 0, len(deckRaw))
			for _, c := range deckRaw {
				if c != nil && c.Code != 0 {
					deckIDs = append(deckIDs, c.Code)
				}
			}
			slices.Sort(deckIDs)
			pb.Deck = deckIDs
		}

		bs.Players[p] = pb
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
	}
}
