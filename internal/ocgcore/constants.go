package ocgcore

// Official constants from third_party/ocgcore/ocgapi_constants.h (v11.0).

const (
	LocationDeck    uint32 = 0x01
	LocationHand    uint32 = 0x02
	LocationMZone   uint32 = 0x04
	LocationSZone   uint32 = 0x08
	LocationGrave   uint32 = 0x10
	LocationRemoved uint32 = 0x20
	LocationExtra   uint32 = 0x40
	LocationOverlay uint32 = 0x80
	LocationOnField uint32 = LocationMZone | LocationSZone
)

const (
	PosFaceUpAttack    uint32 = 0x1
	PosFaceDownAttack  uint32 = 0x2
	PosFaceUpDefense   uint32 = 0x4
	PosFaceDownDefense uint32 = 0x8
	PosFaceUp          uint32 = PosFaceUpAttack | PosFaceUpDefense
	PosFaceDown        uint32 = PosFaceDownAttack | PosFaceDownDefense
	PosAttack          uint32 = PosFaceUpAttack | PosFaceDownAttack
	PosDefense         uint32 = PosFaceUpDefense | PosFaceDownDefense
)

const (
	TypeMonster    uint32 = 0x1
	TypeSpell      uint32 = 0x2
	TypeTrap       uint32 = 0x4
	TypeNormal     uint32 = 0x10
	TypeEffect     uint32 = 0x20
	TypeFusion     uint32 = 0x40
	TypeRitual     uint32 = 0x80
	TypeTuner      uint32 = 0x1000
	TypeSynchro    uint32 = 0x2000
	TypeToken      uint32 = 0x4000
	TypeQuickPlay  uint32 = 0x10000
	TypeContinuous uint32 = 0x20000
	TypeEquip      uint32 = 0x40000
	TypeField      uint32 = 0x80000
	TypeCounter    uint32 = 0x100000
	TypeFlip       uint32 = 0x200000
	TypeToon       uint32 = 0x400000
	TypeXyz        uint32 = 0x800000
	TypePendulum   uint32 = 0x1000000
	TypeSpSummon   uint32 = 0x2000000
	TypeLink       uint32 = 0x4000000
)

const (
	PhaseDraw        uint16 = 0x01
	PhaseStandby     uint16 = 0x02
	PhaseMain1       uint16 = 0x04
	PhaseBattleStart uint16 = 0x08
	PhaseBattleStep  uint16 = 0x10
	PhaseDamage      uint16 = 0x20
	PhaseDamageCal   uint16 = 0x40
	PhaseBattle      uint16 = 0x80
	PhaseMain2       uint16 = 0x100
	PhaseEnd         uint16 = 0x200
)

const (
	DuelPZone                     uint64 = 0x800
	DuelEMZone                    uint64 = 0x2000
	DuelFSXMMZone                 uint64 = 0x4000
	DuelTrapMonstersNotUseZone    uint64 = 0x8000
	DuelTriggerOnlyInLocation     uint64 = 0x20000
	Duel1stTurnDraw               uint64 = 0x200
	Duel1FaceUpField              uint64 = 0x400
	DuelOCGObsoleteIgnition       uint64 = 0x1000
	DuelSpSummonOnceOldNegate     uint64 = 0x40000
	DuelReturnToDeckTriggers      uint64 = 0x10000
	DuelCannotSummonOathOld       uint64 = 0x80000

	DuelModeMR5 uint64 = DuelPZone | DuelEMZone | DuelFSXMMZone | DuelTrapMonstersNotUseZone | DuelTriggerOnlyInLocation
	DuelModeMR1 uint64 = DuelOCGObsoleteIgnition | Duel1stTurnDraw | Duel1FaceUpField | DuelSpSummonOnceOldNegate | DuelReturnToDeckTriggers | DuelCannotSummonOathOld
)

const (
	QueryCode        uint32 = 0x1
	QueryPosition    uint32 = 0x2
	QueryAlias       uint32 = 0x4
	QueryType        uint32 = 0x8
	QueryLevel       uint32 = 0x10
	QueryRank        uint32 = 0x20
	QueryAttribute   uint32 = 0x40
	QueryRace        uint32 = 0x80
	QueryAttack      uint32 = 0x100
	QueryDefense     uint32 = 0x200
	QueryBaseAttack  uint32 = 0x400
	QueryBaseDefense uint32 = 0x800
	QueryReason      uint32 = 0x1000
	QueryOverlayCard uint32 = 0x10000
	QueryCounters    uint32 = 0x20000
	QueryOwner       uint32 = 0x40000
	QueryStatus      uint32 = 0x80000
	QueryIsPublic    uint32 = 0x100000
	QueryLScale      uint32 = 0x200000
	QueryRScale      uint32 = 0x400000
	QueryLink        uint32 = 0x800000
	QueryEnd         uint32 = 0x80000000

	QueryBoardFlags uint32 = QueryCode | QueryPosition | QueryType | QueryLevel | QueryRank |
		QueryAttribute | QueryAttack | QueryDefense | QueryBaseAttack | QueryBaseDefense |
		QueryOverlayCard | QueryCounters | QueryStatus | QueryIsPublic | QueryLScale | QueryRScale | QueryLink

	// Card status bits from third_party/ocgcore/ocgapi_constants.h
	CardStatusDisabled  uint32 = 0x1
	CardStatusForbidden uint32 = 0x4000000
)

const (
	MsgRetry              uint8 = 1
	MsgHint               uint8 = 2
	MsgWaiting            uint8 = 3
	MsgStart              uint8 = 4
	MsgWin                uint8 = 5
	MsgUpdateData         uint8 = 6
	MsgUpdateCard         uint8 = 7
	MsgSelectBattleCmd    uint8 = 10
	MsgSelectIdleCmd      uint8 = 11
	MsgSelectEffectYN     uint8 = 12
	MsgSelectYesNo        uint8 = 13
	MsgSelectOption       uint8 = 14
	MsgSelectCard         uint8 = 15
	MsgSelectChain        uint8 = 16
	MsgSelectPlace        uint8 = 18
	MsgSelectPosition     uint8 = 19
	MsgSelectTribute      uint8 = 20
	MsgSortChain          uint8 = 21
	MsgSelectCounter      uint8 = 22
	MsgSelectSum          uint8 = 23
	MsgSelectDisfield     uint8 = 24
	MsgSortCard           uint8 = 25
	MsgSelectUnselectCard uint8 = 26
	MsgConfirmDeckTop     uint8 = 30
	MsgConfirmCards       uint8 = 31
	MsgShuffleDeck        uint8 = 32
	MsgShuffleHand        uint8 = 33
	MsgNewTurn            uint8 = 40
	MsgNewPhase           uint8 = 41
	MsgMove               uint8 = 50
	MsgPosChange          uint8 = 53
	MsgSet                uint8 = 54
	MsgSwap               uint8 = 55
	MsgSummoning          uint8 = 60
	MsgSummoned           uint8 = 61
	MsgSpSummoning        uint8 = 62
	MsgSpSummoned         uint8 = 63
	MsgFlipSummoning      uint8 = 64
	MsgFlipSummoned       uint8 = 65
	MsgChaining           uint8 = 70
	MsgChained            uint8 = 71
	MsgChainSolving       uint8 = 72
	MsgChainSolved        uint8 = 73
	MsgChainEnd           uint8 = 74
	MsgChainNegated       uint8 = 75
	MsgChainDisabled      uint8 = 76
	MsgBecomeTarget       uint8 = 83
	MsgDraw               uint8 = 90
	MsgDamage             uint8 = 91
	MsgRecover            uint8 = 92
	MsgEquip              uint8 = 93
	MsgLPUpdate           uint8 = 94
	MsgPayLPCost          uint8 = 100
	MsgAddCounter         uint8 = 101
	MsgRemoveCounter      uint8 = 102
	MsgAttack             uint8 = 110
	MsgBattle             uint8 = 111
	MsgAttackDisabled     uint8 = 112
	MsgDamageStepStart    uint8 = 113
	MsgDamageStepEnd      uint8 = 114
	MsgTossCoin           uint8 = 130
	MsgTossDice           uint8 = 131
	MsgRockPaperScissors  uint8 = 132
	MsgHandRes            uint8 = 133
	MsgAnnounceRace       uint8 = 140
	MsgAnnounceAttrib     uint8 = 141
	MsgAnnounceCard       uint8 = 142
	MsgAnnounceNumber     uint8 = 143
	MsgPlayerHint         uint8 = 165
)

const (
	HintSelectMsg uint8 = 3
	HintCard      uint8 = 10

	PhintDescAdd    uint8 = 6
	PhintDescRemove uint8 = 7
)

// Opcodes for MSG_ANNOUNCE_CARD RPN filter (from third_party/ocgcore/ocgapi_constants.h)
const (
	OpcodeAdd          uint64 = 0x4000000000000000
	OpcodeSub          uint64 = 0x4000000100000000
	OpcodeMul          uint64 = 0x4000000200000000
	OpcodeDiv          uint64 = 0x4000000300000000
	OpcodeAnd          uint64 = 0x4000000400000000
	OpcodeOr           uint64 = 0x4000000500000000
	OpcodeNeg          uint64 = 0x4000000600000000
	OpcodeNot          uint64 = 0x4000000700000000
	OpcodeBand         uint64 = 0x4000000800000000
	OpcodeBor          uint64 = 0x4000000900000000
	OpcodeBnot         uint64 = 0x4000001000000000
	OpcodeBxor         uint64 = 0x4000001100000000
	OpcodeLshift       uint64 = 0x4000001200000000
	OpcodeRshift       uint64 = 0x4000001300000000
	OpcodeAllowAliases uint64 = 0x4000001400000000
	OpcodeAllowTokens  uint64 = 0x4000001500000000
	OpcodeIsCode       uint64 = 0x4000010000000000
	OpcodeIsSetcard    uint64 = 0x4000010100000000
	OpcodeIsType       uint64 = 0x4000010200000000
	OpcodeIsRace       uint64 = 0x4000010300000000
	OpcodeIsAttribute  uint64 = 0x4000010400000000
	OpcodeGetCode      uint64 = 0x4000010500000000
	OpcodeGetSetcard   uint64 = 0x4000010600000000
	OpcodeGetType      uint64 = 0x4000010700000000
	OpcodeGetRace      uint64 = 0x4000010800000000
	OpcodeGetAttribute uint64 = 0x4000010900000000
)

const (
	StatusEnd      = 0
	StatusAwaiting = 1
	StatusContinue = 2
)
