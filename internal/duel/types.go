package duel

import "github.com/TobiasSchotter/slop-duel/internal/ocgcore"

// CardView is the frontend-ready state of a single card on the duel board.
type CardView struct {
	Code        uint32   `json:"code"` // 0 when hidden opponent card
	NameDE      string   `json:"name_de,omitempty"`
	NameEN      string   `json:"name_en,omitempty"`
	Position    uint32   `json:"position"`
	Type        uint32   `json:"type,omitempty"`
	Level       uint32   `json:"level,omitempty"`
	Rank        uint32   `json:"rank,omitempty"`
	Attribute   uint32   `json:"attribute,omitempty"`
	Attack      int32    `json:"attack,omitempty"`
	Defense     int32    `json:"defense,omitempty"`
	BaseAttack  int32    `json:"base_attack,omitempty"`
	BaseDefense int32    `json:"base_defense,omitempty"`
	Overlays    []uint32 `json:"overlays,omitempty"`
	Counters    uint32   `json:"counters,omitempty"`
	LScale      uint32   `json:"lscale,omitempty"`
	RScale      uint32   `json:"rscale,omitempty"`
	Link        uint32   `json:"link,omitempty"`
	LinkMarker  uint32   `json:"link_marker,omitempty"`
	Sequence    uint32   `json:"sequence"`
	Location    uint32   `json:"location"`
	Controller  uint8    `json:"controller"`
	Hidden      bool     `json:"hidden,omitempty"`
	Disabled    bool     `json:"disabled,omitempty"`
}

// PlayerHintView represents an active lingering player-level effect from ocgcore MSG_PLAYER_HINT
// (e.g., extra Normal Summon from Funny Dark Rabbit, Attribute/Summon locks from Dominus traps, etc.).
type PlayerHintView struct {
	Desc uint64 `json:"desc"`
	Code uint32 `json:"code,omitempty"`
	Text string `json:"text"`
}

// PlayerBoard holds every zone for one player (0 = Human, 1 = Bot).
type PlayerBoard struct {
	LP          int              `json:"lp"`
	DeckCount   int              `json:"deck_count"`
	ExtraCount  int              `json:"extra_count"`
	Hand        []CardView       `json:"hand"`
	MZone       []*CardView      `json:"mzone"` // 7 slots: 0..4 Main Monster Zones, 5..6 Extra Monster Zones
	SZone       []*CardView      `json:"szone"` // 6 slots: 0..4 Spell/Trap Zones (0 & 4 also Pendulum in MR5), 5 Field Spell
	Grave       []CardView       `json:"grave"`
	Banished    []CardView       `json:"banished"`
	Extra       []CardView       `json:"extra"`                  // Populated for Player 0 (own Extra Deck) + face-up Pendulums
	Deck        []uint32         `json:"deck,omitempty"`         // Sorted multiset of remaining Main Deck card IDs (Player 0 only; never exposes draw order)
	ActiveHints []PlayerHintView `json:"active_hints,omitempty"` // Active lingering player effects (MSG_PLAYER_HINT)
}

// ChainLinkView represents one active link on the visual Chain Stack.
type ChainLinkView struct {
	LinkNo     int    `json:"link_no"`
	Code       uint32 `json:"code"`
	NameDE     string `json:"name_de"`
	NameEN     string `json:"name_en"`
	Controller uint8  `json:"controller"`
	Location   uint32 `json:"location"`
	Sequence   uint32 `json:"sequence"`
	EffectText string `json:"effect_text,omitempty"`
	Resolving  bool   `json:"resolving,omitempty"`
	Negated    bool   `json:"negated,omitempty"`
}

// LogEntry is a bilingual plain-language event for the Duel Log.
type LogEntry struct {
	ID       int    `json:"id"`
	Turn     int    `json:"turn"`
	Phase    string `json:"phase"`
	Kind     string `json:"kind"` // "turn", "phase", "summon", "chain", "attack", "damage", "move", "info", "win", "bot_note"
	CardCode uint32 `json:"card_code,omitempty"`
	Player   *uint8 `json:"player,omitempty"` // nil for neutral; 0=self, 1=opponent (remapped in SnapshotFor)
	TextDE   string `json:"text_de"`
	TextEN   string `json:"text_en"`
}

// ResumeStep stores a single deterministic ocgcore response for seamless reload/reconnect recovery.
type ResumeStep struct {
	Player uint8  `json:"p"`
	Resp   []byte `json:"r"`
}

// ResumeState holds the tiny deterministic replay log needed to restore an active duel
// across browser reloads and Docker server restarts!
type ResumeState struct {
	Seed        uint64       `json:"seed,string"`
	Format      string       `json:"format"`
	Difficulty  string       `json:"difficulty"`
	Speed       string       `json:"speed"`
	ChainMode   string       `json:"chain_mode"`
	Steps       []ResumeStep `json:"steps"`
	Checkpoints []int        `json:"checkpoints"`
}

// ActivationStat tracks how many times a card was activated by a player (immune to the 80-entry log buffer).
type ActivationStat struct {
	Player    uint8  `json:"player"`
	Code      uint32 `json:"code"`
	DuelCount int    `json:"duel_count"`
	TurnCount int    `json:"turn_count"`
}

// BoardState is the full synchronized state pushed to the UI over WebSocket.
type BoardState struct {
	Turn               int              `json:"turn"`
	TurnPlayer         uint8            `json:"turn_player"`
	Phase              uint16           `json:"phase"`
	PhaseName          string           `json:"phase_name"`
	Players            [2]PlayerBoard   `json:"players"`
	Chain              []ChainLinkView  `json:"chain"`
	Prompt             *Prompt          `json:"prompt,omitempty"`
	WaitingForOpponent bool             `json:"waiting_for_opponent,omitempty"`
	Winner             *int             `json:"winner,omitempty"` // nil while playing, 0=self, 1=opponent/bot, 2=draw
	WinReasonDE        string           `json:"win_reason_de,omitempty"`
	WinReasonEN        string           `json:"win_reason_en,omitempty"`
	CanUndo            bool             `json:"can_undo"`
	Difficulty         string           `json:"difficulty"`
	Speed              string           `json:"speed"`
	Paused             bool             `json:"paused"`
	ChainMode          string           `json:"chain_mode"` // "auto", "on", "off"
	Format             string           `json:"format"`     // "mr5", "classic"
	Mode               string           `json:"mode,omitempty"` // "bot" or "pvp"
	MyName             string           `json:"my_name,omitempty"`
	OpponentName       string           `json:"opponent_name,omitempty"`
	OpponentConnected  *bool            `json:"opponent_connected,omitempty"`
	TurnTimerSec       int              `json:"turn_timer_sec,omitempty"`
	TurnRemainingSec   int              `json:"turn_remaining_sec,omitempty"`
	BotNoteDE          string           `json:"bot_note_de,omitempty"`
	BotNoteEN          string           `json:"bot_note_en,omitempty"`
	LastEvent          *LogEntry        `json:"last_event,omitempty"`
	RecentLogs         []LogEntry       `json:"recent_logs"`
	ActivationStats    []ActivationStat `json:"activation_stats,omitempty"`
	Resume             *ResumeState     `json:"resume,omitempty"`
}

// ---------------- Interactive Prompts ----------------

type PromptCard struct {
	Index      uint32 `json:"index"`
	Code       uint32 `json:"code"`
	NameDE     string `json:"name_de"`
	NameEN     string `json:"name_en"`
	Controller uint8  `json:"controller"`
	Location   uint32 `json:"location"`
	Sequence   uint32 `json:"sequence"`
	Position   uint32 `json:"position,omitempty"`
	Desc       uint64 `json:"desc,omitempty"`
	EffectText string `json:"effect_text,omitempty"`
	DirectAtk  bool   `json:"direct_atk,omitempty"`
	TributeVal uint8  `json:"tribute_val,omitempty"`
	SumParam   uint32 `json:"sum_param,omitempty"`
	Counters   uint16 `json:"counters,omitempty"`
	MustSelect bool   `json:"must_select,omitempty"`
	Selected   bool   `json:"selected,omitempty"`
}

type Prompt struct {
	Type         uint8              `json:"type"` // ocgcore.MsgSelect*
	Kind         string             `json:"kind"` // "idle", "battle", "chain", "card", "tribute", "unselect", "position", "place", "yesno", "effectyn", "option", "sum", "sort", "counter", "announce"
	Player       uint8              `json:"player"`
	TitleDE      string             `json:"title_de"`
	TitleEN      string             `json:"title_en"`
	Cancelable   bool               `json:"cancelable"`
	Finishable   bool               `json:"finishable,omitempty"`
	Forced       bool               `json:"forced,omitempty"`
	SpeCount     uint8              `json:"spe_count,omitempty"`
	Min          uint32             `json:"min,omitempty"`
	Max          uint32             `json:"max,omitempty"`
	TargetSum    uint32             `json:"target_sum,omitempty"`
	SumExact     bool               `json:"sum_exact,omitempty"`
	CardCode     uint32             `json:"card_code,omitempty"`
	EffectText   string             `json:"effect_text,omitempty"`
	Positions    uint8              `json:"positions,omitempty"`
	PlaceCount      uint8              `json:"place_count,omitempty"`
	PlaceMask       uint32             `json:"place_mask,omitempty"` // ocgcore disabled bitmask (0 bit = valid open zone)
	CounterType     uint16             `json:"counter_type,omitempty"`
	CounterName     string             `json:"counter_name,omitempty"`
	CounterCount    uint16             `json:"counter_count,omitempty"`
	CanToBP         bool               `json:"can_to_bp,omitempty"`
	CanToM2         bool               `json:"can_to_m2,omitempty"`
	CanToEP         bool               `json:"can_to_ep,omitempty"`
	CanShuffle      bool               `json:"can_shuffle,omitempty"`
	Summons         []PromptCard       `json:"summons,omitempty"`
	SpSummons       []PromptCard       `json:"spsummons,omitempty"`
	Repos           []PromptCard       `json:"repos,omitempty"`
	MSets           []PromptCard       `json:"msets,omitempty"`
	SSets           []PromptCard       `json:"ssets,omitempty"`
	Activates       []PromptCard       `json:"activates,omitempty"`
	Attacks         []PromptCard       `json:"attacks,omitempty"`
	Cards           []PromptCard       `json:"cards,omitempty"`
	Options         []PromptOption     `json:"options,omitempty"`
	AnnounceBit     uint64             `json:"announce_bit,omitempty"`
	AnnounceOpcodes []uint64           `json:"-"` // Raw 64-bit RPN opcodes for Go evaluation
	AnnounceOpHex   []string           `json:"announce_opcodes,omitempty"` // Lossless hex strings for JS/API
	Numbers         []uint64           `json:"numbers,omitempty"`
	Raw             ocgcore.RawMessage `json:"-"`
}

type PromptOption struct {
	Index  uint32 `json:"index"`
	Code   uint64 `json:"code"`
	TextDE string `json:"text_de"`
	TextEN string `json:"text_en"`
}
