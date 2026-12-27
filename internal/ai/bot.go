package ai

import (
	"fmt"
	"math/rand"
	"sort"

	"github.com/TobiasSchotter/slop-duel/internal/catalog"
	"github.com/TobiasSchotter/slop-duel/internal/duel"
	"github.com/TobiasSchotter/slop-duel/internal/ocgcore"
)

// Difficulty controls how aggressively and accurately the Bot evaluates plays.
type Difficulty string

const (
	DiffBeginner Difficulty = "beginner"
	DiffNormal   Difficulty = "normal"
	DiffAdvanced Difficulty = "advanced"
	DiffPro      Difficulty = "pro"
)

// Bot makes tactical decisions for player 1 (or any player in bot-vs-bot tests).
type Bot struct {
	cat             *catalog.Catalog
	diff            Difficulty
	rng             *rand.Rand
	turnActions     int
	lastTurn        int
	chainActivates  int
	retries         int
	lastAttackerATK int32
}

func New(cat *catalog.Catalog, diff string, seed uint64) *Bot {
	d := Difficulty(diff)
	switch d {
	case DiffBeginner, DiffNormal, DiffAdvanced, DiffPro:
	default:
		d = DiffNormal
	}
	return &Bot{
		cat:  cat,
		diff: d,
		rng:  rand.New(rand.NewSource(int64(seed ^ 0x517cc1b727220a95))),
	}
}

func (b *Bot) SetDifficulty(diff string) {
	switch Difficulty(diff) {
	case DiffBeginner, DiffNormal, DiffAdvanced, DiffPro:
		b.diff = Difficulty(diff)
	}
}

func (b *Bot) NotifyRetry() {
	b.retries++
}

func (b *Bot) ClearRetry() {
	b.retries = 0
}

// Reset restores the bot's per-duel RNG and counters cleanly after Practice Undo.
func (b *Bot) Reset(seed uint64) {
	b.rng = rand.New(rand.NewSource(int64(seed ^ 0x517cc1b727220a95)))
	b.turnActions = 0
	b.lastTurn = 0
	b.chainActivates = 0
	b.retries = 0
	b.lastAttackerATK = 0
}

// Decide computes a guaranteed-valid ocgcore binary response plus a bilingual explanation.
func (b *Bot) Decide(p *duel.Prompt, state *duel.BoardState) (resp []byte, noteDE string, noteEN string) {
	if state != nil && state.Turn != b.lastTurn {
		b.lastTurn = state.Turn
		b.turnActions = 0
		b.chainActivates = 0
	}

	switch p.Kind {
	case "idle":
		return b.decideIdle(p, state)
	case "battle":
		return b.decideBattle(p, state)
	case "chain":
		return b.decideChain(p, state)
	case "card":
		return b.decideSelectCard(p, state)
	case "tribute":
		return b.decideTribute(p)
	case "unselect":
		return b.decideUnselect(p)
	case "position":
		return b.decidePosition(p, state)
	case "place":
		return b.decidePlace(p)
	case "effectyn", "yesno":
		return b.decideYesNo(p)
	case "option":
		return ocgcore.RespInt32(0), "Der Bot wählt eine Effekt-Option.", "Bot chooses an effect option."
	case "sum":
		return b.decideSum(p)
	case "sort":
		return ocgcore.RespSortDefault(), "Der Bot behält die Standardreihenfolge bei.", "Bot keeps the default order."
	case "counter":
		return b.decideCounter(p)
	case "rps":
		return ocgcore.RespInt32(int32(1 + b.rng.Intn(3))), "Der Bot wählt Schere, Stein oder Papier.", "Bot chooses Rock, Paper, or Scissors."
	case "announce":
		return b.decideAnnounce(p, state)
	default:
		return ocgcore.RespInt32(0), "Der Bot führt eine Aktion aus.", "Bot performs an action."
	}
}

func (b *Bot) cardATK(code uint32) int32 {
	if m, ok := b.cat.Get(code); ok {
		return m.ATK
	}
	return 0
}

func (b *Bot) cardDEF(code uint32) int32 {
	if m, ok := b.cat.Get(code); ok {
		return m.DEF
	}
	return 0
}

func (b *Bot) cardType(code uint32) uint32 {
	if m, ok := b.cat.Get(code); ok {
		return m.Type
	}
	return 0
}

func (b *Bot) strongestEnemyMonster(state *duel.BoardState, me uint8) (maxATK int32, hasMonster bool, lowestOppVal int32) {
	if state == nil {
		return 0, false, 0
	}
	opp := state.Players[1-me]
	lowestOppVal = 999999
	for _, m := range opp.MZone {
		if m == nil {
			continue
		}
		hasMonster = true
		val := m.Attack
		if m.Position&ocgcore.PosDefense != 0 {
			if m.Position&ocgcore.PosFaceDown != 0 {
				val = 1200 // heuristic estimate for face-down defense
			} else {
				val = m.Defense
			}
		}
		if m.Position&ocgcore.PosFaceUpAttack != 0 && m.Attack > maxATK {
			maxATK = m.Attack
		}
		if val < lowestOppVal {
			lowestOppVal = val
		}
	}
	if !hasMonster {
		lowestOppVal = 0
	}
	return maxATK, hasMonster, lowestOppVal
}

func (b *Bot) myMonsters(state *duel.BoardState, me uint8) (count int, maxATK int32, atkMonsters []*duel.CardView) {
	if state == nil {
		return 0, 0, nil
	}
	for _, m := range state.Players[me].MZone {
		if m == nil {
			continue
		}
		count++
		if m.Position&ocgcore.PosAttack != 0 {
			atkMonsters = append(atkMonsters, m)
			if m.Attack > maxATK {
				maxATK = m.Attack
			}
		}
	}
	return count, maxATK, atkMonsters
}

func (b *Bot) decideIdle(p *duel.Prompt, state *duel.BoardState) ([]byte, string, string) {
	// Guard against infinite loops in complex combo decks
	actionCap := 12
	switch b.diff {
	case DiffBeginner:
		actionCap = 3
	case DiffNormal:
		actionCap = 6
	case DiffAdvanced:
		actionCap = 10
	case DiffPro:
		actionCap = 16
	}

	// If engine retried or action cap hit, advance phase cleanly
	if b.retries > 0 || b.turnActions >= actionCap {
		return b.endMainPhase(p, state)
	}

	inMP2 := state != nil && state.Phase == ocgcore.PhaseMain2
	enemyMaxATK, enemyHasMonster, enemyLowest := b.strongestEnemyMonster(state, p.Player)

	// 1. Extra Deck / Special Summons (prioritize high ATK / Link / Synchro / Xyz / Fusion)
	if len(p.SpSummons) > 0 && !(b.diff == DiffBeginner && b.rng.Intn(100) < 45) {
		best := b.pickHighestATK(p.SpSummons)
		// Avoid endlessly cycling Extra Deck monsters in MP2 unless stronger
		if !inMP2 || b.cardATK(best.Code) > 2000 {
			b.turnActions++
			return ocgcore.RespIdleCmd(1, best.Index),
				fmt.Sprintf("Der Bot beschwört %s als Spezialbeschwörung.", best.NameDE),
				fmt.Sprintf("Bot Special Summons %s.", best.NameEN)
		}
	}

	// 2. Activate impactful Spells / Monster Ignition Effects
	if len(p.Activates) > 0 && !inMP2 {
		skipChance := 0
		if b.diff == DiffBeginner {
			skipChance = 40
		} else if b.diff == DiffNormal {
			skipChance = 15
		}
		if b.rng.Intn(100) >= skipChance {
			pick := b.pickBestActivate(p.Activates)
			b.turnActions++
			return ocgcore.RespIdleCmd(5, pick.Index),
				fmt.Sprintf("Der Bot aktiviert %s.", pick.NameDE),
				fmt.Sprintf("Bot activates %s.", pick.NameEN)
		}
	}

	// 3. Normal Summon strongest monster (in MP1)
	if len(p.Summons) > 0 && !inMP2 {
		best := b.pickHighestATK(p.Summons)
		if b.diff == DiffBeginner && len(p.Summons) > 1 && b.rng.Intn(100) < 35 {
			best = p.Summons[b.rng.Intn(len(p.Summons))]
		}
		atk := b.cardATK(best.Code)
		def := b.cardDEF(best.Code)
		// On Advanced/Pro, if our monster is weak and cannot beat opponent's board, consider Setting instead
		if (b.diff == DiffAdvanced || b.diff == DiffPro) && enemyHasMonster && atk < enemyMaxATK && def > atk && len(p.MSets) > 0 {
			bestDef := b.pickHighestDEF(p.MSets)
			b.turnActions++
			return ocgcore.RespIdleCmd(3, bestDef.Index),
				"Der Bot setzt ein Monster verdeckt in die Verteidigungsposition.",
				"Bot Sets a monster in face-down Defense Position."
		}
		b.turnActions++
		return ocgcore.RespIdleCmd(0, best.Index),
			fmt.Sprintf("Der Bot beschwört %s als Normalbeschwörung.", best.NameDE),
			fmt.Sprintf("Bot Normal Summons %s.", best.NameEN)
	}

	// 4. Set a defensive monster if we didn't summon
	if len(p.MSets) > 0 && !inMP2 {
		bestDef := b.pickHighestDEF(p.MSets)
		b.turnActions++
		return ocgcore.RespIdleCmd(3, bestDef.Index),
			"Der Bot setzt ein Monster verdeckt in Verteidigungsposition.",
			"Bot Sets a monster in face-down Defense Position."
	}

	// 5. Reposition: switch strong DEF monsters to ATK before BP, or weak ATK to DEF in MP2
	if len(p.Repos) > 0 && b.diff != DiffBeginner {
		for _, pc := range p.Repos {
			atk := b.cardATK(pc.Code)
			def := b.cardDEF(pc.Code)
			if !inMP2 && p.CanToBP && atk >= 1400 && atk >= enemyLowest && atk >= def {
				b.turnActions++
				return ocgcore.RespIdleCmd(2, pc.Index),
					fmt.Sprintf("Der Bot wechselt die Kampfposition von %s.", pc.NameDE),
					fmt.Sprintf("Bot changes %s's battle position.", pc.NameEN)
			}
		}
	}

	// 6. Set Traps / Quick-Play Spells (up to 2 per turn on Normal, 3 on Advanced/Pro)
	if len(p.SSets) > 0 {
		setLimit := 1
		if b.diff == DiffNormal {
			setLimit = 2
		} else if b.diff == DiffAdvanced || b.diff == DiffPro {
			setLimit = 3
		}
		// Count already occupied S/T zones
		occupied := 0
		if state != nil {
			for i := 0; i < 5 && i < len(state.Players[p.Player].SZone); i++ {
				if state.Players[p.Player].SZone[i] != nil {
					occupied++
				}
			}
		}
		if occupied < setLimit {
			// Prefer Traps and Quick-Play spells for setting
			pick := p.SSets[0]
			for _, sc := range p.SSets {
				t := b.cardType(sc.Code)
				if t&ocgcore.TypeTrap != 0 || t&ocgcore.TypeQuickPlay != 0 {
					pick = sc
					break
				}
			}
			b.turnActions++
			return ocgcore.RespIdleCmd(4, pick.Index),
				"Der Bot setzt eine Zauber- oder Fallenkarte verdeckt.",
				"Bot Sets a Spell/Trap card face-down."
		}
	}

	return b.endMainPhase(p, state)
}

func (b *Bot) endMainPhase(p *duel.Prompt, state *duel.BoardState) ([]byte, string, string) {
	if p.CanToBP {
		_, myMaxATK, myAtks := b.myMonsters(state, p.Player)
		_, enemyHasMonster, enemyLowest := b.strongestEnemyMonster(state, p.Player)
		// Enter BP only if we have an attacker that can attack directly or actually beat/tie an enemy monster
		if len(myAtks) > 0 && (!enemyHasMonster || myMaxATK >= enemyLowest) {
			return ocgcore.RespIdleCmd(6, 0),
				"Der Bot wechselt in die Battle Phase.",
				"Bot enters the Battle Phase."
		}
	}
	if p.CanToEP {
		return ocgcore.RespIdleCmd(7, 0),
			"Der Bot beendet seinen Spielzug.",
			"Bot ends its turn."
	}
	return ocgcore.RespIdleCmd(6, 0),
		"Der Bot wechselt die Phase.",
		"Bot advances the phase."
}

func (b *Bot) decideBattle(p *duel.Prompt, state *duel.BoardState) ([]byte, string, string) {
	if b.retries > 0 {
		if p.CanToM2 {
			return ocgcore.RespBattleCmd(2, 0), "Der Bot wechselt in Main Phase 2.", "Bot enters Main Phase 2."
		}
		if p.CanToEP {
			return ocgcore.RespBattleCmd(3, 0), "Der Bot beendet die Battle Phase.", "Bot ends the Battle Phase."
		}
		if len(p.Attacks) > 0 {
			return ocgcore.RespBattleCmd(1, p.Attacks[0].Index), "Der Bot muss angreifen.", "Bot must attack."
		}
		if len(p.Activates) > 0 {
			return ocgcore.RespBattleCmd(0, p.Activates[0].Index), "", ""
		}
		return ocgcore.RespBattleCmd(3, 0), "Der Bot beendet die Battle Phase.", "Bot ends the Battle Phase."
	}

	_, enemyHasMonster, enemyLowest := b.strongestEnemyMonster(state, p.Player)

	if len(p.Attacks) > 0 {
		// Sort attackers by live ATK (ascending for direct attacks to play around Gorz/traps on Pro, descending to clear monsters)
		type scored struct {
			pc  duel.PromptCard
			atk int32
		}
		var list []scored
		for _, a := range p.Attacks {
			atk := b.liveATK(state, a.Controller, a.Sequence, a.Code)
			list = append(list, scored{pc: a, atk: atk})
		}
		sort.Slice(list, func(i, j int) bool {
			if !enemyHasMonster && (b.diff == DiffAdvanced || b.diff == DiffPro) {
				return list[i].atk < list[j].atk // lowest first on direct attack
			}
			return list[i].atk > list[j].atk
		})

		for _, cand := range list {
			if cand.pc.DirectAtk || !enemyHasMonster {
				if cand.atk > 0 {
					b.lastAttackerATK = cand.atk
					return ocgcore.RespBattleCmd(1, cand.pc.Index),
						fmt.Sprintf("Der Bot greift mit %s direkt an!", cand.pc.NameDE),
						fmt.Sprintf("Bot attacks directly with %s!", cand.pc.NameEN)
				}
			} else if cand.atk > enemyLowest || (cand.atk == enemyLowest && cand.atk > 0 && b.diff != DiffBeginner) {
				// Never suicide a weaker monster into a stronger one (even on Beginner!)
				b.lastAttackerATK = cand.atk
				return ocgcore.RespBattleCmd(1, cand.pc.Index),
					fmt.Sprintf("Der Bot greift mit %s an!", cand.pc.NameDE),
					fmt.Sprintf("Bot attacks with %s!", cand.pc.NameEN)
			}
		}
	}

	if len(p.Activates) > 0 && b.diff != DiffBeginner && b.chainActivates < 2 {
		b.chainActivates++
		pick := p.Activates[0]
		return ocgcore.RespBattleCmd(0, pick.Index),
			fmt.Sprintf("Der Bot aktiviert %s in der Battle Phase.", pick.NameDE),
			fmt.Sprintf("Bot activates %s in the Battle Phase.", pick.NameEN)
	}

	if p.CanToM2 {
		return ocgcore.RespBattleCmd(2, 0),
			"Der Bot wechselt in Main Phase 2.",
			"Bot enters Main Phase 2."
	}
	if p.CanToEP {
		return ocgcore.RespBattleCmd(3, 0),
			"Der Bot beendet seinen Spielzug.",
			"Bot ends its turn."
	}
	// Mandatory attack (e.g. Sangenpai Transcendent Dragion disables both CanToM2 and CanToEP!)
	if len(p.Attacks) > 0 {
		pick := p.Attacks[0]
		bestATK := b.liveATK(state, pick.Controller, pick.Sequence, pick.Code)
		for _, a := range p.Attacks[1:] {
			if atk := b.liveATK(state, a.Controller, a.Sequence, a.Code); atk > bestATK {
				bestATK = atk
				pick = a
			}
		}
		b.lastAttackerATK = bestATK
		return ocgcore.RespBattleCmd(1, pick.Index),
			fmt.Sprintf("Der Bot muss mit %s angreifen.", pick.NameDE),
			fmt.Sprintf("Bot must attack with %s.", pick.NameEN)
	}
	if len(p.Activates) > 0 {
		return ocgcore.RespBattleCmd(0, p.Activates[0].Index), "", ""
	}
	return ocgcore.RespBattleCmd(3, 0),
		"Der Bot beendet seinen Spielzug.",
		"Bot ends its turn."
}

func (b *Bot) decideChain(p *duel.Prompt, state *duel.BoardState) ([]byte, string, string) {
	if len(p.Activates) == 0 {
		return ocgcore.RespInt32(-1), "", ""
	}
	if p.Forced {
		pick := p.Activates[0]
		return ocgcore.RespInt32(int32(pick.Index)),
			fmt.Sprintf("Der Bot aktiviert den Pflichteffekt von %s.", pick.NameDE),
			fmt.Sprintf("Bot activates mandatory effect of %s.", pick.NameEN)
	}

	// Prevent chain spam / self-negation loops
	if b.retries > 0 || b.chainActivates >= 4 {
		return ocgcore.RespInt32(-1), "", ""
	}

	// Beginner rarely chains traps/handtraps; Normal sometimes; Advanced/Pro proactively
	chance := 50
	switch b.diff {
	case DiffBeginner:
		chance = 25
	case DiffNormal:
		chance = 60
	case DiffAdvanced:
		chance = 85
	case DiffPro:
		chance = 95
	}

	// Don't chain to our own effect on Advanced/Pro unless chain is empty
	if state != nil && len(state.Chain) > 0 && (b.diff == DiffAdvanced || b.diff == DiffPro) {
		top := state.Chain[len(state.Chain)-1]
		if top.Controller == p.Player {
			return ocgcore.RespInt32(-1), "", ""
		}
	}

	if b.rng.Intn(100) < chance {
		pick := p.Activates[0]
		b.chainActivates++
		return ocgcore.RespInt32(int32(pick.Index)),
			fmt.Sprintf("Der Bot kettet %s an!", pick.NameDE),
			fmt.Sprintf("Bot chains %s!", pick.NameEN)
	}
	return ocgcore.RespInt32(-1), "", ""
}

func (b *Bot) decideSelectCard(p *duel.Prompt, state *duel.BoardState) ([]byte, string, string) {
	if len(p.Cards) == 0 {
		return ocgcore.RespInt32(-1), "", ""
	}
	need := int(p.Min)
	if need <= 0 {
		need = 1
	}
	if need > len(p.Cards) {
		need = len(p.Cards)
	}

	// Score cards: during Battle Phase attack-target selection, pick the strongest enemy monster
	// that our attacker can ACTUALLY beat (<= lastAttackerATK) instead of suiciding into a bigger boss!
	inBattleTarget := state != nil && state.PhaseName == "BP" && need == 1 && b.lastAttackerATK > 0 &&
		len(p.Cards) > 0 && p.Cards[0].Controller != p.Player && p.Cards[0].Location == ocgcore.LocationMZone

	type cand struct {
		idx   uint32
		score int32
	}
	cands := make([]cand, 0, len(p.Cards))
	for _, c := range p.Cards {
		if inBattleTarget {
			defVal := b.liveATK(state, c.Controller, c.Sequence, c.Code)
			isDefPos := false
			if state != nil && int(c.Sequence) < len(state.Players[c.Controller].MZone) {
				if m := state.Players[c.Controller].MZone[c.Sequence]; m != nil {
					if m.Position&ocgcore.PosDefense != 0 {
						isDefPos = true
						if m.Position&ocgcore.PosFaceDown != 0 {
							defVal = 1200
						} else {
							defVal = m.Defense
						}
					}
				}
			}
			var s int32
			if b.lastAttackerATK > defVal {
				// Beatable! Prefer destroying higher-stat monsters (and ATK monsters for LP damage)
				s = 20000 + defVal
				if !isDefPos {
					s += 2000
				}
			} else if b.lastAttackerATK == defVal && !isDefPos {
				s = 5000 + defVal
			} else {
				// Unbeatable — strongly avoid, pick smallest possible damage if forced
				s = -defVal
			}
			cands = append(cands, cand{idx: c.Index, score: s})
			continue
		}

		s := b.cardATK(c.Code)
		if c.Controller != p.Player {
			// Favor targeting opponent's strongest on-field threats!
			s += 10000
			if c.Location == ocgcore.LocationMZone {
				s += b.liveATK(state, c.Controller, c.Sequence, c.Code)
			}
		} else {
			// If picking our own cards on field (e.g. Link/Xyz material or cost), prefer weaker unless searching Deck/GY
			if c.Location == ocgcore.LocationDeck || c.Location == ocgcore.LocationGrave || c.Location == ocgcore.LocationExtra {
				s += 2000
			} else {
				s = 5000 - s
			}
		}
		cands = append(cands, cand{idx: c.Index, score: s})
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].score > cands[j].score })

	chosen := make([]uint32, 0, need)
	for i := 0; i < need; i++ {
		chosen = append(chosen, cands[i].idx)
	}
	return ocgcore.RespSelectCards(chosen),
		"Der Bot wählt Karten für seinen Effekt.",
		"Bot selects card(s) for its effect."
}

func (b *Bot) decideTribute(p *duel.Prompt) ([]byte, string, string) {
	if len(p.Cards) == 0 {
		return ocgcore.RespInt32(-1), "", ""
	}
	// Prefer tributing lowest-ATK monsters first until TributeVal sum >= Min
	sorted := make([]duel.PromptCard, len(p.Cards))
	copy(sorted, p.Cards)
	sort.Slice(sorted, func(i, j int) bool {
		return b.cardATK(sorted[i].Code) < b.cardATK(sorted[j].Code)
	})
	var chosen []uint32
	var total uint32
	for _, c := range sorted {
		chosen = append(chosen, c.Index)
		tv := uint32(c.TributeVal)
		if tv == 0 {
			tv = 1
		}
		total += tv
		if total >= p.Min {
			break
		}
		if p.Max > 0 && uint32(len(chosen)) >= p.Max {
			break
		}
	}
	return ocgcore.RespSelectCards(chosen),
		"Der Bot bietet Tributmonster an.",
		"Bot selects Tribute(s)."
}

func (b *Bot) decideUnselect(p *duel.Prompt) ([]byte, string, string) {
	if p.Finishable && b.retries == 0 {
		return ocgcore.RespSelectUnselectCard(-1),
			"Der Bot bestätigt die Auswahl.",
			"Bot confirms selection."
	}
	for _, c := range p.Cards {
		if !c.Selected {
			return ocgcore.RespSelectUnselectCard(int32(c.Index)),
				fmt.Sprintf("Der Bot wählt %s.", c.NameDE),
				fmt.Sprintf("Bot selects %s.", c.NameEN)
		}
	}
	return ocgcore.RespSelectUnselectCard(-1), "", ""
}

func (b *Bot) decidePosition(p *duel.Prompt, state *duel.BoardState) ([]byte, string, string) {
	atk := b.cardATK(p.CardCode)
	def := b.cardDEF(p.CardCode)
	enemyMaxATK, enemyHasMonster, _ := b.strongestEnemyMonster(state, p.Player)

	preferDef := def > atk && (atk < 1500 || (enemyHasMonster && atk < enemyMaxATK))
	if preferDef {
		if p.Positions&uint8(ocgcore.PosFaceUpDefense) != 0 {
			return ocgcore.RespInt32(int32(ocgcore.PosFaceUpDefense)),
				"Der Bot wählt offene Verteidigungsposition.",
				"Bot chooses face-up Defense Position."
		}
		if p.Positions&uint8(ocgcore.PosFaceDownDefense) != 0 {
			return ocgcore.RespInt32(int32(ocgcore.PosFaceDownDefense)),
				"Der Bot wählt verdeckte Verteidigungsposition.",
				"Bot chooses face-down Defense Position."
		}
	}
	for _, pos := range []uint8{
		uint8(ocgcore.PosFaceUpAttack),
		uint8(ocgcore.PosFaceUpDefense),
		uint8(ocgcore.PosFaceDownDefense),
		uint8(ocgcore.PosFaceDownAttack),
	} {
		if p.Positions&pos != 0 {
			return ocgcore.RespInt32(int32(pos)),
				"Der Bot wählt die Kampfposition.",
				"Bot chooses battle position."
		}
	}
	return ocgcore.RespInt32(int32(ocgcore.PosFaceUpAttack)), "", ""
}

func (b *Bot) decidePlace(p *duel.Prompt) ([]byte, string, string) {
	count := int(p.PlaceCount)
	if count <= 0 {
		count = 1
	}
	var picks [][3]uint8
	// Decode ocgcore disabled-zone bitmask (0 bit = open & valid!)
	// Bits 0..6: self MZone 0..6; 8..12: self SZone 0..4; 14..15: self PZone (SZone 6..7)
	// Bits 16..22: opp MZone 0..6; 24..28: opp SZone 0..4
	tryBit := func(bit uint32, player uint8, loc uint8, seq uint8) {
		if len(picks) >= count {
			return
		}
		if (p.PlaceMask & (1 << bit)) == 0 {
			picks = append(picks, [3]uint8{player, loc, seq})
		}
	}
	// Prefer center Monster/Spell zones first (2, 1, 3, 0, 4, then EMZ 5, 6)
	for _, seq := range []uint8{2, 1, 3, 0, 4, 5, 6} {
		tryBit(uint32(seq), p.Player, uint8(ocgcore.LocationMZone), seq)
	}
	for _, seq := range []uint8{2, 1, 3, 0, 4, 5, 6, 7} {
		tryBit(8+uint32(seq), p.Player, uint8(ocgcore.LocationSZone), seq)
	}
	opp := 1 - p.Player
	for _, seq := range []uint8{2, 1, 3, 0, 4, 5, 6} {
		tryBit(16+uint32(seq), opp, uint8(ocgcore.LocationMZone), seq)
	}
	for _, seq := range []uint8{2, 1, 3, 0, 4, 5, 6, 7} {
		tryBit(24+uint32(seq), opp, uint8(ocgcore.LocationSZone), seq)
	}
	return ocgcore.RespPlace(picks),
		"Der Bot wählt eine Spielfeldzone.",
		"Bot chooses a board zone."
}

func (b *Bot) decideYesNo(p *duel.Prompt) ([]byte, string, string) {
	if b.retries > 0 {
		return ocgcore.RespInt32(0), "", ""
	}
	if b.diff == DiffBeginner && b.rng.Intn(100) < 30 {
		return ocgcore.RespInt32(0), "Der Bot verzichtet auf den Effekt.", "Bot declines the effect."
	}
	return ocgcore.RespInt32(1), "Der Bot aktiviert den optionalen Effekt.", "Bot activates the optional effect."
}

// decideSum solves exact or at-least Level/Value sum prompts (Synchro, Ritual, etc.).
func (b *Bot) decideSum(p *duel.Prompt) ([]byte, string, string) {
	var mustParams []uint32
	var selectable []duel.PromptCard
	for _, c := range p.Cards {
		if c.MustSelect {
			mustParams = append(mustParams, c.SumParam)
		} else {
			selectable = append(selectable, c)
		}
	}

	if len(selectable) == 0 {
		return ocgcore.RespSelectCards(nil), "", ""
	}

	target := int(p.TargetSum)
	minC := int(p.Min)
	maxC := int(p.Max)
	if maxC == 0 || maxC > len(selectable) {
		maxC = len(selectable)
	}

	// Compute all possible sums contributed by mustParams
	mustSums := []int{0}
	for _, mp := range mustParams {
		o1 := int(mp & 0xffff)
		o2 := int(mp >> 16)
		var next []int
		for _, s := range mustSums {
			next = append(next, s+o1)
			if o2 > 0 && o2 != o1 {
				next = append(next, s+o2)
			}
		}
		mustSums = next
	}

	if p.SumExact {
		var result []uint32
		var dfs func(pos int, picked []uint32, curSum int) bool
		dfs = func(pos int, picked []uint32, curSum int) bool {
			if len(picked) >= minC && len(picked) <= maxC {
				for _, ms := range mustSums {
					if curSum+ms == target {
						result = append([]uint32(nil), picked...)
						return true
					}
				}
			}
			if pos >= len(selectable) || len(picked) >= maxC || curSum > target {
				return false
			}
			param := selectable[pos].SumParam
			o1 := int(param & 0xffff)
			o2 := int(param >> 16)
			if o1 > 0 && dfs(pos+1, append(picked, selectable[pos].Index), curSum+o1) {
				return true
			}
			if o2 > 0 && o2 != o1 && dfs(pos+1, append(picked, selectable[pos].Index), curSum+o2) {
				return true
			}
			return dfs(pos+1, picked, curSum)
		}
		if dfs(0, nil, 0) {
			return ocgcore.RespSelectCards(result),
				"Der Bot wählt Material für die Beschwörung.",
				"Bot selects summoning material."
		}
	} else {
		// At-least mode (Ritual / SelectWithSumGreater):
		// Mirror ocgcore playerop.cpp:844-869 exact check: sum_max >= target AND sum_max - min_removable < target!
		checkGreater := func(picked []duel.PromptCard) bool {
			if len(picked) < minC {
				return false
			}
			mx := 0
			mn := int(1 << 30)
			for _, mp := range mustParams {
				o1 := int(mp & 0xffff)
				o2 := int(mp >> 16)
				if o2 > o1 {
					mx += o2
				} else {
					mx += o1
				}
			}
			for _, c := range picked {
				o1 := int(c.SumParam & 0xffff)
				o2 := int(c.SumParam >> 16)
				hi, lo := o1, o1
				if o2 > 0 {
					if o2 > hi {
						hi = o2
					}
					if o2 < lo {
						lo = o2
					}
				}
				mx += hi
				if lo < mn {
					mn = lo
				}
			}
			if mx < target {
				return false
			}
			if len(picked) > minC && mn < int(1<<30) && mx-mn >= target {
				return false
			}
			return true
		}

		// Search smallest valid subset (up to 16 cards)
		var result []uint32
		var dfs func(pos int, cur []duel.PromptCard) bool
		dfs = func(pos int, cur []duel.PromptCard) bool {
			if len(cur) > 0 && checkGreater(cur) {
				result = make([]uint32, len(cur))
				for i, c := range cur {
					result[i] = c.Index
				}
				return true
			}
			if pos >= len(selectable) || len(cur) >= 8 {
				return false
			}
			if dfs(pos+1, append(cur, selectable[pos])) {
				return true
			}
			return dfs(pos+1, cur)
		}
		if dfs(0, nil) {
			return ocgcore.RespSelectCards(result),
				"Der Bot wählt Ritual-Tributmaterial.",
				"Bot selects Ritual Tribute material."
		}
		// Fallback: greedy then prune redundant smallest card
		var chosen []duel.PromptCard
		for _, c := range selectable {
			chosen = append(chosen, c)
			if checkGreater(chosen) {
				ids := make([]uint32, len(chosen))
				for i, x := range chosen {
					ids[i] = x.Index
				}
				return ocgcore.RespSelectCards(ids),
					"Der Bot wählt Ritual-Tributmaterial.",
					"Bot selects Ritual Tribute material."
			}
		}
	}

	// Fallback
	return ocgcore.RespSelectCards([]uint32{selectable[0].Index}), "", ""
}

func (b *Bot) decideCounter(p *duel.Prompt) ([]byte, string, string) {
	rem := p.CounterCount
	counts := make([]uint16, len(p.Cards))
	for i, c := range p.Cards {
		if rem == 0 {
			break
		}
		take := c.Counters
		if take > rem {
			take = rem
		}
		counts[i] = take
		rem -= take
	}
	return ocgcore.RespCounters(counts),
		"Der Bot entfernt Zählmarken.",
		"Bot removes counters."
}

func (b *Bot) decideAnnounce(p *duel.Prompt, state *duel.BoardState) ([]byte, string, string) {
	switch p.Type {
	case ocgcore.MsgAnnounceAttrib:
		var chosen uint32
		need := p.Min
		if need == 0 {
			need = 1
		}
		for bit := uint(0); bit < 32 && need > 0; bit++ {
			if p.AnnounceBit&(1<<bit) != 0 {
				chosen |= 1 << bit
				need--
			}
		}
		return ocgcore.RespInt32(int32(chosen)), "Der Bot sagt eine Eigenschaft an.", "Bot declares an Attribute."
	case ocgcore.MsgAnnounceRace:
		var chosen uint64
		need := p.Min
		if need == 0 {
			need = 1
		}
		for bit := uint(0); bit < 64 && need > 0; bit++ {
			if p.AnnounceBit&(1<<bit) != 0 {
				chosen |= 1 << bit
				need--
			}
		}
		return ocgcore.RespUint64(chosen), "Der Bot sagt einen Monster-Typ an.", "Bot declares a Monster Type."
	case ocgcore.MsgAnnounceNumber:
		return ocgcore.RespInt32(0), "Der Bot wählt eine Zahl.", "Bot chooses a number."
	case ocgcore.MsgAnnounceCard:
		// Evaluate ocgcore's RPN filter (Mind Scan, Crossout Designator, Prohibition, Black Goat Laughs)
		var preferred []uint32
		if state != nil {
			opp := 1 - p.Player
			for _, m := range state.Players[opp].MZone {
				if m != nil && m.Code != 0 {
					preferred = append(preferred, m.Code)
				}
			}
			for _, st := range state.Players[opp].SZone {
				if st != nil && st.Code != 0 {
					preferred = append(preferred, st.Code)
				}
			}
			for _, g := range state.Players[opp].Grave {
				if g.Code != 0 {
					preferred = append(preferred, g.Code)
				}
			}
			for _, h := range state.Players[p.Player].Hand {
				if h.Code != 0 {
					preferred = append(preferred, h.Code)
				}
			}
		}
		if b.cat != nil {
			if cands := b.cat.FindDeclarableCards("", p.AnnounceOpcodes, preferred, 1); len(cands) > 0 {
				return ocgcore.RespInt32(int32(cands[0].ID)),
					fmt.Sprintf("Der Bot sagt „%s“ an.", cands[0].NameDE),
					fmt.Sprintf("Bot declares \"%s\".", cands[0].NameEN)
			}
		}
		return ocgcore.RespInt32(14558127), "Der Bot nennt eine Karte.", "Bot declares a card."
	default:
		return ocgcore.RespInt32(0), "", ""
	}
}

func (b *Bot) pickHighestATK(list []duel.PromptCard) duel.PromptCard {
	best := list[0]
	bestATK := b.cardATK(best.Code)
	for _, c := range list[1:] {
		if atk := b.cardATK(c.Code); atk > bestATK {
			best = c
			bestATK = atk
		}
	}
	return best
}

func (b *Bot) pickHighestDEF(list []duel.PromptCard) duel.PromptCard {
	best := list[0]
	bestDEF := b.cardDEF(best.Code)
	for _, c := range list[1:] {
		if def := b.cardDEF(c.Code); def > bestDEF {
			best = c
			bestDEF = def
		}
	}
	return best
}

func (b *Bot) pickBestActivate(list []duel.PromptCard) duel.PromptCard {
	// Prefer Field Spells and Normal Spells first (search/draw), then monster effects
	for _, c := range list {
		if b.cardType(c.Code)&ocgcore.TypeField != 0 {
			return c
		}
	}
	for _, c := range list {
		if b.cardType(c.Code)&ocgcore.TypeSpell != 0 {
			return c
		}
	}
	return list[0]
}

func (b *Bot) liveATK(state *duel.BoardState, controller uint8, seq uint32, fallbackCode uint32) int32 {
	if state != nil && int(controller) < 2 && int(seq) < len(state.Players[controller].MZone) {
		if m := state.Players[controller].MZone[seq]; m != nil {
			return m.Attack
		}
	}
	return b.cardATK(fallbackCode)
}
