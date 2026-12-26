package duel

import (
	"fmt"

	"github.com/TobiasSchotter/slop-duel/internal/catalog"
	"github.com/TobiasSchotter/slop-duel/internal/ocgcore"
)

func PhaseName(p uint16) string {
	switch p {
	case ocgcore.PhaseDraw:
		return "DP"
	case ocgcore.PhaseStandby:
		return "SP"
	case ocgcore.PhaseMain1:
		return "MP1"
	case ocgcore.PhaseBattleStart, ocgcore.PhaseBattleStep, ocgcore.PhaseDamage, ocgcore.PhaseDamageCal, ocgcore.PhaseBattle:
		return "BP"
	case ocgcore.PhaseMain2:
		return "MP2"
	case ocgcore.PhaseEnd:
		return "EP"
	default:
		return "MP1"
	}
}

func cardNames(cat *catalog.Catalog, code uint32) (de, en string) {
	if code == 0 {
		return "Verdeckte Karte", "Face-down Card"
	}
	if m, ok := cat.Get(code); ok {
		de = m.NameDE
		en = m.NameEN
		if de == "" {
			de = en
		}
		return de, en
	}
	s := fmt.Sprintf("Karte #%d", code)
	return s, fmt.Sprintf("Card #%d", code)
}

func ParsePrompt(cat *catalog.Catalog, m ocgcore.RawMessage) *Prompt {
	r := ocgcore.NewReader(m.Body)
	mkCard := func(idx uint32, code uint32, con uint8, loc uint32, seq uint32, pos uint32, desc uint64) PromptCard {
		de, en := cardNames(cat, code)
		return PromptCard{
			Index:      idx,
			Code:       code,
			NameDE:     de,
			NameEN:     en,
			Controller: con,
			Location:   loc,
			Sequence:   seq,
			Position:   pos,
			Desc:       desc,
			EffectText: cat.ResolveEffectString(desc),
		}
	}

	switch m.Type {
	case ocgcore.MsgSelectIdleCmd:
		p := &Prompt{
			Type:    m.Type,
			Kind:    "idle",
			Player:  r.U8(),
			TitleDE: "Main Phase — Wähle eine Aktion",
			TitleEN: "Main Phase — Choose an action",
			Raw:     m,
		}
		readList4 := func() []PromptCard {
			cnt := r.U32()
			out := make([]PromptCard, 0, cnt)
			for i := uint32(0); i < cnt; i++ {
				code := r.U32()
				con := r.U8()
				loc := uint32(r.U8())
				seq := r.U32()
				out = append(out, mkCard(i, code, con, loc, seq, 0, 0))
			}
			return out
		}
		p.Summons = readList4()
		p.SpSummons = readList4()
		// Repos uses uint8 sequence!
		repoCnt := r.U32()
		for i := uint32(0); i < repoCnt; i++ {
			code := r.U32()
			con := r.U8()
			loc := uint32(r.U8())
			seq := uint32(r.U8())
			p.Repos = append(p.Repos, mkCard(i, code, con, loc, seq, 0, 0))
		}
		p.MSets = readList4()
		p.SSets = readList4()
		actCnt := r.U32()
		for i := uint32(0); i < actCnt; i++ {
			code := r.U32()
			con := r.U8()
			loc := uint32(r.U8())
			seq := r.U32()
			desc := r.U64()
			_ = r.U8() // client mode
			p.Activates = append(p.Activates, mkCard(i, code, con, loc, seq, 0, desc))
		}
		p.CanToBP = r.U8() != 0
		p.CanToEP = r.U8() != 0
		if r.Left() > 0 {
			p.CanShuffle = r.U8() != 0
		}
		return p

	case ocgcore.MsgSelectBattleCmd:
		p := &Prompt{
			Type:    m.Type,
			Kind:    "battle",
			Player:  r.U8(),
			TitleDE: "Battle Phase — Angriff oder Effekt wählen",
			TitleEN: "Battle Phase — Choose attack or effect",
			Raw:     m,
		}
		actCnt := r.U32()
		for i := uint32(0); i < actCnt; i++ {
			code := r.U32()
			con := r.U8()
			loc := uint32(r.U8())
			seq := r.U32()
			desc := r.U64()
			_ = r.U8()
			p.Activates = append(p.Activates, mkCard(i, code, con, loc, seq, 0, desc))
		}
		atkCnt := r.U32()
		for i := uint32(0); i < atkCnt; i++ {
			code := r.U32()
			con := r.U8()
			loc := uint32(r.U8())
			seq := uint32(r.U8())
			direct := r.U8() != 0
			pc := mkCard(i, code, con, loc, seq, 0, 0)
			pc.DirectAtk = direct
			p.Attacks = append(p.Attacks, pc)
		}
		p.CanToM2 = r.U8() != 0
		p.CanToEP = r.U8() != 0
		return p

	case ocgcore.MsgSelectChain:
		p := &Prompt{
			Type:    m.Type,
			Kind:    "chain",
			Player:  r.U8(),
			TitleDE: "Reagieren? (Kette aktivieren)",
			TitleEN: "Respond? (Activate Chain)",
			Raw:     m,
		}
		p.SpeCount = r.U8()
		p.Forced = r.U8() != 0
		p.Cancelable = !p.Forced
		_ = r.U32() // hint0
		_ = r.U32() // hint1
		cnt := r.U32()
		for i := uint32(0); i < cnt; i++ {
			code := r.U32()
			loc := r.LocInfo()
			desc := r.U64()
			_ = r.U8()
			p.Activates = append(p.Activates, mkCard(i, code, loc.Controller, loc.Location, loc.Sequence, loc.Position, desc))
		}
		return p

	case ocgcore.MsgSelectCard:
		p := &Prompt{
			Type:       m.Type,
			Kind:       "card",
			Player:     r.U8(),
			Cancelable: r.U8() != 0,
			Min:        r.U32(),
			Max:        r.U32(),
			Raw:        m,
		}
		p.TitleDE = fmt.Sprintf("Wähle %d–%d Karte(n)", p.Min, p.Max)
		p.TitleEN = fmt.Sprintf("Select %d–%d card(s)", p.Min, p.Max)
		if p.Min == p.Max {
			p.TitleDE = fmt.Sprintf("Wähle %d Karte(n)", p.Min)
			p.TitleEN = fmt.Sprintf("Select %d card(s)", p.Min)
		}
		cnt := r.U32()
		for i := uint32(0); i < cnt; i++ {
			code := r.U32()
			loc := r.LocInfo()
			// Never leak face-down opponent card identity during targeting prompts
			if loc.Controller != p.Player && (loc.Position&ocgcore.PosFaceDown) != 0 {
				code = 0
			}
			p.Cards = append(p.Cards, mkCard(i, code, loc.Controller, loc.Location, loc.Sequence, loc.Position, 0))
		}
		return p

	case ocgcore.MsgSelectTribute:
		p := &Prompt{
			Type:       m.Type,
			Kind:       "tribute",
			Player:     r.U8(),
			Cancelable: r.U8() != 0,
			Min:        r.U32(),
			Max:        r.U32(),
			Raw:        m,
		}
		p.TitleDE = fmt.Sprintf("Wähle Tributmonster (%d–%d)", p.Min, p.Max)
		p.TitleEN = fmt.Sprintf("Select Tribute(s) (%d–%d)", p.Min, p.Max)
		cnt := r.U32()
		for i := uint32(0); i < cnt; i++ {
			code := r.U32()
			con := r.U8()
			loc := uint32(r.U8())
			seq := r.U32()
			rel := r.U8()
			pc := mkCard(i, code, con, loc, seq, 0, 0)
			pc.TributeVal = rel
			p.Cards = append(p.Cards, pc)
		}
		return p

	case ocgcore.MsgSelectUnselectCard:
		p := &Prompt{
			Type:       m.Type,
			Kind:       "unselect",
			Player:     r.U8(),
			Finishable: r.U8() != 0,
			Cancelable: r.U8() != 0,
			Min:        r.U32(),
			Max:        r.U32(),
			TitleDE:    "Wähle Material / Karten (oder Fertig)",
			TitleEN:    "Select material / cards (or Finish)",
			Raw:        m,
		}
		selCnt := r.U32()
		for i := uint32(0); i < selCnt; i++ {
			code := r.U32()
			loc := r.LocInfo()
			if loc.Controller != p.Player && (loc.Position&ocgcore.PosFaceDown) != 0 {
				code = 0
			}
			p.Cards = append(p.Cards, mkCard(i, code, loc.Controller, loc.Location, loc.Sequence, loc.Position, 0))
		}
		unselCnt := r.U32()
		for i := uint32(0); i < unselCnt; i++ {
			code := r.U32()
			loc := r.LocInfo()
			if loc.Controller != p.Player && (loc.Position&ocgcore.PosFaceDown) != 0 {
				code = 0
			}
			pc := mkCard(selCnt+i, code, loc.Controller, loc.Location, loc.Sequence, loc.Position, 0)
			pc.Selected = true
			p.Cards = append(p.Cards, pc)
		}
		return p

	case ocgcore.MsgSelectPosition:
		pl := r.U8()
		code := r.U32()
		pos := r.U8()
		de, en := cardNames(cat, code)
		return &Prompt{
			Type:      m.Type,
			Kind:      "position",
			Player:    pl,
			CardCode:  code,
			Positions: pos,
			TitleDE:   fmt.Sprintf("Kampfposition wählen für %s", de),
			TitleEN:   fmt.Sprintf("Choose battle position for %s", en),
			Raw:       m,
		}

	case ocgcore.MsgSelectPlace, ocgcore.MsgSelectDisfield:
		pl := r.U8()
		cnt := r.U8()
		flag := r.U32()
		return &Prompt{
			Type:       m.Type,
			Kind:       "place",
			Player:     pl,
			PlaceCount: cnt,
			PlaceMask:  flag,
			TitleDE:    "Wähle eine freie Spielfeldzone",
			TitleEN:    "Choose an open board zone",
			Raw:        m,
		}

	case ocgcore.MsgSelectEffectYN:
		pl := r.U8()
		code := r.U32()
		_ = r.LocInfo()
		desc := r.U64()
		de, en := cardNames(cat, code)
		eff := cat.ResolveEffectString(desc)
		return &Prompt{
			Type:       m.Type,
			Kind:       "effectyn",
			Player:     pl,
			CardCode:   code,
			EffectText: eff,
			TitleDE:    fmt.Sprintf("Effekt von %s aktivieren?", de),
			TitleEN:    fmt.Sprintf("Activate effect of %s?", en),
			Cancelable: true,
			Raw:        m,
		}

	case ocgcore.MsgSelectYesNo:
		pl := r.U8()
		desc := r.U64()
		eff := cat.ResolveEffectString(desc)
		return &Prompt{
			Type:       m.Type,
			Kind:       "yesno",
			Player:     pl,
			EffectText: eff,
			TitleDE:    "Effekt / Aktion bestätigen?",
			TitleEN:    "Confirm effect / action?",
			Cancelable: true,
			Raw:        m,
		}

	case ocgcore.MsgSelectOption:
		pl := r.U8()
		cnt := r.U8()
		p := &Prompt{
			Type:    m.Type,
			Kind:    "option",
			Player:  pl,
			TitleDE: "Wähle eine Effekt-Option",
			TitleEN: "Choose an effect option",
			Raw:     m,
		}
		for i := uint8(0); i < cnt; i++ {
			opt := r.U64()
			if p.CardCode == 0 && (opt>>20) > 0 {
				p.CardCode = uint32(opt >> 20)
				de, en := cardNames(cat, p.CardCode)
				p.TitleDE = fmt.Sprintf("%s — Wähle eine Option", de)
				p.TitleEN = fmt.Sprintf("%s — Choose an option", en)
			}
			txt := cat.ResolveEffectString(opt)
			if txt == "" {
				txt = fmt.Sprintf("Option %d", i+1)
			}
			p.Options = append(p.Options, PromptOption{
				Index:  uint32(i),
				Code:   opt,
				TextDE: txt,
				TextEN: txt,
			})
		}
		return p

	case ocgcore.MsgSelectSum:
		pl := r.U8()
		mode := r.U8() // 0 = exact/up-to, 1 = at least
		acc := r.U32()
		minC := r.U32()
		maxC := r.U32()
		p := &Prompt{
			Type:      m.Type,
			Kind:      "sum",
			Player:    pl,
			TargetSum: acc,
			SumExact:  mode == 0,
			Min:       minC,
			Max:       maxC,
			TitleDE:   fmt.Sprintf("Wähle Karten mit Stufen-Summe %d", acc),
			TitleEN:   fmt.Sprintf("Select cards with Level sum %d", acc),
			Raw:       m,
		}
		mustCnt := r.U32()
		idx := uint32(0)
		for i := uint32(0); i < mustCnt; i++ {
			code := r.U32()
			loc := r.LocInfo()
			param := r.U32()
			pc := mkCard(idx, code, loc.Controller, loc.Location, loc.Sequence, loc.Position, 0)
			pc.SumParam = param
			pc.MustSelect = true
			p.Cards = append(p.Cards, pc)
			idx++
		}
		selCnt := r.U32()
		for i := uint32(0); i < selCnt; i++ {
			code := r.U32()
			loc := r.LocInfo()
			param := r.U32()
			pc := mkCard(idx-mustCnt, code, loc.Controller, loc.Location, loc.Sequence, loc.Position, 0)
			pc.SumParam = param
			p.Cards = append(p.Cards, pc)
			idx++
		}
		return p

	case ocgcore.MsgSortCard, ocgcore.MsgSortChain:
		pl := r.U8()
		cnt := r.U32()
		p := &Prompt{
			Type:    m.Type,
			Kind:    "sort",
			Player:  pl,
			TitleDE: "Reihenfolge festlegen",
			TitleEN: "Choose order",
			Raw:     m,
		}
		for i := uint32(0); i < cnt; i++ {
			code := r.U32()
			con := r.U8()
			loc := r.U32()
			seq := r.U32()
			p.Cards = append(p.Cards, mkCard(i, code, con, loc, seq, 0, 0))
		}
		return p

	case ocgcore.MsgSelectCounter:
		pl := r.U8()
		ctype := r.U16()
		ccount := r.U16()
		cnt := r.U32()
		cname := ""
		if cat != nil {
			cname = cat.ResolveCounterName(ctype)
		}
		p := &Prompt{
			Type:         m.Type,
			Kind:         "counter",
			Player:       pl,
			CounterType:  ctype,
			CounterName:  cname,
			CounterCount: ccount,
			TitleDE:      fmt.Sprintf("Entferne %d %s", ccount, cname),
			TitleEN:      fmt.Sprintf("Remove %d counter(s)", ccount),
			Raw:          m,
		}
		if cname == "" {
			p.TitleDE = fmt.Sprintf("Entferne %d Zählmarke(n)", ccount)
		}
		for i := uint32(0); i < cnt; i++ {
			code := r.U32()
			con := r.U8()
			loc := uint32(r.U8())
			seq := uint32(r.U8())
			has := r.U16()
			pc := mkCard(i, code, con, loc, seq, 0, 0)
			pc.Counters = has
			p.Cards = append(p.Cards, pc)
		}
		return p

	case ocgcore.MsgRockPaperScissors:
		pl := r.U8()
		return &Prompt{
			Type:    m.Type,
			Kind:    "rps",
			Player:  pl,
			TitleDE: "Schere, Stein, Papier!",
			TitleEN: "Rock, Paper, Scissors!",
			Raw:     m,
		}

	case ocgcore.MsgAnnounceAttrib:
		pl := r.U8()
		cnt := r.U8()
		avail := uint64(r.U32())
		return &Prompt{
			Type:        m.Type,
			Kind:        "announce",
			Player:      pl,
			Min:         uint32(cnt),
			Max:         uint32(cnt),
			AnnounceBit: avail,
			TitleDE:     "Eigenschaft ansagen",
			TitleEN:     "Declare Attribute",
			Raw:         m,
		}

	case ocgcore.MsgAnnounceRace:
		pl := r.U8()
		cnt := r.U8()
		avail := r.U64()
		return &Prompt{
			Type:        m.Type,
			Kind:        "announce",
			Player:      pl,
			Min:         uint32(cnt),
			Max:         uint32(cnt),
			AnnounceBit: avail,
			TitleDE:     "Typ ansagen",
			TitleEN:     "Declare Monster Type",
			Raw:         m,
		}

	case ocgcore.MsgAnnounceCard:
		pl := r.U8()
		var opcodes []uint64
		var opHex []string
		if r.Left() > 0 {
			cnt := int(r.U8())
			opcodes = make([]uint64, 0, cnt)
			opHex = make([]string, 0, cnt)
			for i := 0; i < cnt && r.Left() >= 8; i++ {
				op := r.U64()
				opcodes = append(opcodes, op)
				opHex = append(opHex, fmt.Sprintf("0x%x", op))
			}
		}
		return &Prompt{
			Type:            m.Type,
			Kind:            "announce",
			Player:          pl,
			AnnounceOpcodes: opcodes,
			AnnounceOpHex:   opHex,
			TitleDE:         "Kartenname ansagen",
			TitleEN:         "Declare a card name",
			Raw:             m,
		}

	case ocgcore.MsgAnnounceNumber:
		pl := r.U8()
		cnt := r.U8()
		p := &Prompt{
			Type:    m.Type,
			Kind:    "announce",
			Player:  pl,
			TitleDE: "Zahl wählen",
			TitleEN: "Choose a number",
			Raw:     m,
		}
		for i := uint8(0); i < cnt; i++ {
			p.Numbers = append(p.Numbers, r.U64())
		}
		return p
	}
	return nil
}

// ApplySelectHint enriches generic selection prompts using the preceding MSG_HINT (HINT_SELECTMSG).
func ApplySelectHint(cat *catalog.Catalog, p *Prompt, hintDesc uint64) {
	if cat == nil || p == nil || hintDesc == 0 {
		return
	}
	switch p.Kind {
	case "card", "tribute", "unselect", "place", "sum", "option":
		txt := cat.ResolveEffectString(hintDesc)
		if txt == "" {
			return
		}
		if p.Kind == "card" || p.Kind == "place" {
			p.TitleDE = txt
		} else if p.EffectText == "" {
			p.EffectText = txt
		}
	}
}
