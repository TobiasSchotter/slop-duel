package duel_test

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"testing"

	"github.com/TobiasSchotter/slop-duel/internal/ai"
	"github.com/TobiasSchotter/slop-duel/internal/catalog"
	"github.com/TobiasSchotter/slop-duel/internal/decks"
	"github.com/TobiasSchotter/slop-duel/internal/duel"
	"github.com/TobiasSchotter/slop-duel/internal/ocgcore"
)

// ---------------- Strict Binary Parser Auditor ----------------

type strictReader struct {
	b         []byte
	off       int
	truncated bool
	truncAt   string
}

func newStrictReader(b []byte) *strictReader { return &strictReader{b: b} }
func (r *strictReader) left() int            { return len(r.b) - r.off }

func (r *strictReader) need(n int, field string) bool {
	if r.off+n > len(r.b) {
		if !r.truncated {
			r.truncated = true
			r.truncAt = fmt.Sprintf("%s (need %d at off %d, len %d)", field, n, r.off, len(r.b))
		}
		return false
	}
	return true
}

func (r *strictReader) u8(field string) uint8 {
	if !r.need(1, field) {
		return 0
	}
	v := r.b[r.off]
	r.off++
	return v
}

func (r *strictReader) u16(field string) uint16 {
	if !r.need(2, field) {
		return 0
	}
	v := binary.LittleEndian.Uint16(r.b[r.off : r.off+2])
	r.off += 2
	return v
}

func (r *strictReader) u32(field string) uint32 {
	if !r.need(4, field) {
		return 0
	}
	v := binary.LittleEndian.Uint32(r.b[r.off : r.off+4])
	r.off += 4
	return v
}

func (r *strictReader) u64(field string) uint64 {
	if !r.need(8, field) {
		return 0
	}
	v := binary.LittleEndian.Uint64(r.b[r.off : r.off+8])
	r.off += 8
	return v
}

func (r *strictReader) locInfo(field string) {
	r.u8(field + ".con")
	r.u8(field + ".loc")
	r.u32(field + ".seq")
	r.u32(field + ".pos")
}

type binaryAuditResult struct {
	msgType   uint8
	kind      string
	totalLen  int
	consumed  int
	trailing  int
	truncated bool
	truncAt   string
}

// auditPromptBinary mirrors internal/duel/parser.go ParsePrompt byte-for-byte
// to detect BOTH truncated reads and unread trailing bytes.
func auditPromptBinary(p *duel.Prompt) binaryAuditResult {
	r := newStrictReader(p.Raw.Body)
	res := binaryAuditResult{
		msgType:  p.Raw.Type,
		kind:     p.Kind,
		totalLen: len(p.Raw.Body),
	}

	switch p.Raw.Type {
	case ocgcore.MsgSelectIdleCmd:
		r.u8("player")
		readList4 := func(name string) {
			cnt := r.u32(name + ".cnt")
			for i := uint32(0); i < cnt && !r.truncated; i++ {
				r.u32(name + ".code")
				r.u8(name + ".con")
				r.u8(name + ".loc")
				r.u32(name + ".seq")
			}
		}
		readList4("summons")
		readList4("spsummons")
		repoCnt := r.u32("repos.cnt")
		for i := uint32(0); i < repoCnt && !r.truncated; i++ {
			r.u32("repos.code")
			r.u8("repos.con")
			r.u8("repos.loc")
			r.u8("repos.seq")
		}
		readList4("msets")
		readList4("ssets")
		actCnt := r.u32("acts.cnt")
		for i := uint32(0); i < actCnt && !r.truncated; i++ {
			r.u32("acts.code")
			r.u8("acts.con")
			r.u8("acts.loc")
			r.u32("acts.seq")
			r.u64("acts.desc")
			r.u8("acts.mode")
		}
		r.u8("canToBP")
		r.u8("canToEP")
		if r.left() > 0 {
			r.u8("canShuffle")
		}

	case ocgcore.MsgSelectBattleCmd:
		r.u8("player")
		actCnt := r.u32("acts.cnt")
		for i := uint32(0); i < actCnt && !r.truncated; i++ {
			r.u32("acts.code")
			r.u8("acts.con")
			r.u8("acts.loc")
			r.u32("acts.seq")
			r.u64("acts.desc")
			r.u8("acts.mode")
		}
		atkCnt := r.u32("atks.cnt")
		for i := uint32(0); i < atkCnt && !r.truncated; i++ {
			r.u32("atks.code")
			r.u8("atks.con")
			r.u8("atks.loc")
			r.u8("atks.seq")
			r.u8("atks.direct")
		}
		r.u8("canToM2")
		r.u8("canToEP")

	case ocgcore.MsgSelectChain:
		r.u8("player")
		r.u8("speCount")
		r.u8("forced")
		r.u32("hint0")
		r.u32("hint1")
		cnt := r.u32("cnt")
		for i := uint32(0); i < cnt && !r.truncated; i++ {
			r.u32("code")
			r.locInfo("loc")
			r.u64("desc")
			r.u8("flag")
		}

	case ocgcore.MsgSelectCard:
		r.u8("player")
		r.u8("cancelable")
		r.u32("min")
		r.u32("max")
		cnt := r.u32("cnt")
		for i := uint32(0); i < cnt && !r.truncated; i++ {
			r.u32("code")
			r.locInfo("loc")
		}

	case ocgcore.MsgSelectTribute:
		r.u8("player")
		r.u8("cancelable")
		r.u32("min")
		r.u32("max")
		cnt := r.u32("cnt")
		for i := uint32(0); i < cnt && !r.truncated; i++ {
			r.u32("code")
			r.u8("con")
			r.u8("loc")
			r.u32("seq")
			r.u8("rel")
		}

	case ocgcore.MsgSelectUnselectCard:
		r.u8("player")
		r.u8("finishable")
		r.u8("cancelable")
		r.u32("min")
		r.u32("max")
		selCnt := r.u32("selCnt")
		for i := uint32(0); i < selCnt && !r.truncated; i++ {
			r.u32("code")
			r.locInfo("loc")
		}
		unselCnt := r.u32("unselCnt")
		for i := uint32(0); i < unselCnt && !r.truncated; i++ {
			r.u32("code")
			r.locInfo("loc")
		}

	case ocgcore.MsgSelectPosition:
		r.u8("player")
		r.u32("code")
		r.u8("pos")

	case ocgcore.MsgSelectPlace, ocgcore.MsgSelectDisfield:
		r.u8("player")
		r.u8("cnt")
		r.u32("flag")

	case ocgcore.MsgSelectEffectYN:
		r.u8("player")
		r.u32("code")
		r.locInfo("loc")
		r.u64("desc")

	case ocgcore.MsgSelectYesNo:
		r.u8("player")
		r.u64("desc")

	case ocgcore.MsgSelectOption:
		r.u8("player")
		cnt := r.u8("cnt")
		for i := uint8(0); i < cnt && !r.truncated; i++ {
			r.u64("opt")
		}

	case ocgcore.MsgSelectSum:
		r.u8("player")
		r.u8("mode")
		r.u32("acc")
		r.u32("min")
		r.u32("max")
		mustCnt := r.u32("mustCnt")
		for i := uint32(0); i < mustCnt && !r.truncated; i++ {
			r.u32("code")
			r.locInfo("loc")
			r.u32("param")
		}
		selCnt := r.u32("selCnt")
		for i := uint32(0); i < selCnt && !r.truncated; i++ {
			r.u32("code")
			r.locInfo("loc")
			r.u32("param")
		}

	case ocgcore.MsgSortCard, ocgcore.MsgSortChain:
		r.u8("player")
		cnt := r.u32("cnt")
		for i := uint32(0); i < cnt && !r.truncated; i++ {
			r.u32("code")
			r.u8("con")
			r.u32("loc")
			r.u32("seq")
		}

	case ocgcore.MsgSelectCounter:
		r.u8("player")
		r.u16("ctype")
		r.u16("ccount")
		cnt := r.u32("cnt")
		for i := uint32(0); i < cnt && !r.truncated; i++ {
			r.u32("code")
			r.u8("con")
			r.u8("loc")
			r.u8("seq")
			r.u16("has")
		}

	case ocgcore.MsgAnnounceAttrib:
		r.u8("player")
		r.u8("cnt")
		r.u32("avail")

	case ocgcore.MsgAnnounceRace:
		r.u8("player")
		r.u8("cnt")
		r.u64("avail")

	case ocgcore.MsgAnnounceCard:
		r.u8("player")
		if r.left() > 0 {
			cnt := r.u8("opCnt")
			for i := uint8(0); i < cnt && !r.truncated; i++ {
				r.u64("opcode")
			}
		}

	case ocgcore.MsgRockPaperScissors:
		r.u8("player")

	case ocgcore.MsgAnnounceNumber:
		r.u8("player")
		cnt := r.u8("cnt")
		for i := uint8(0); i < cnt && !r.truncated; i++ {
			r.u64("num")
		}
	}

	res.consumed = r.off
	res.trailing = r.left()
	res.truncated = r.truncated
	res.truncAt = r.truncAt
	return res
}

// ---------------- Diagnostic Report Accumulator ----------------

type parserIssueKey struct {
	msgType   uint8
	kind      string
	truncated bool
	trailing  int
}

type parserIssueSample struct {
	matchup  string
	seed     uint64
	step     int
	res      binaryAuditResult
	rawHex   string
	cardHint string
}

type retryRecord struct {
	matchup     string
	seed        uint64
	step        int
	turn        int
	phase       string
	source      string // "bot" or "human"
	promptType  uint8
	promptKind  string
	player      uint8
	promptInfo  string
	respHex     string
	consecutive int
}

type unresolvedStringKey struct {
	kind     string
	cardCode uint32
	desc     uint64
}

type unresolvedStringSample struct {
	matchup  string
	seed     uint64
	cardName string
	shown    string
	count    int
}

type botSanityIssue struct {
	category string // "suicide_atk", "suicide_def", "friendly_fire", "loop"
	matchup  string
	seed     uint64
	step     int
	turn     int
	phase    string
	detail   string
}

type stallRecord struct {
	matchup   string
	seed      uint64
	step      int
	turn      int
	phase     string
	reason    string
	lastMsg   string
	replayMsg string
}

type auditReport struct {
	promptCounts     map[string]int
	promptSubCounts  map[string]int
	parserIssues     map[parserIssueKey]*parserIssueSample
	parserIssueCount map[parserIssueKey]int
	retries          []retryRecord
	unresolved       map[unresolvedStringKey]*unresolvedStringSample
	botIssues        []botSanityIssue
	stalls           []stallRecord
	humanCmdCounts   map[string]int
	undoChecks       int
	undoFailures     []string
	restoreChecks    int
	restoreFailures  []string
	duelsRun         int
	duelsFinished    int
	totalSteps       int
}

func newAuditReport() *auditReport {
	return &auditReport{
		promptCounts:     make(map[string]int),
		promptSubCounts:  make(map[string]int),
		parserIssues:     make(map[parserIssueKey]*parserIssueSample),
		parserIssueCount: make(map[parserIssueKey]int),
		unresolved:       make(map[unresolvedStringKey]*unresolvedStringSample),
		humanCmdCounts:   make(map[string]int),
	}
}

func promptSubKey(p *duel.Prompt) string {
	switch p.Raw.Type {
	case ocgcore.MsgSelectPlace:
		return "place:place"
	case ocgcore.MsgSelectDisfield:
		return "place:disfield"
	case ocgcore.MsgSortCard:
		return "sort:card"
	case ocgcore.MsgSortChain:
		return "sort:chain"
	case ocgcore.MsgAnnounceAttrib:
		return "announce:attrib"
	case ocgcore.MsgAnnounceRace:
		return "announce:race"
	case ocgcore.MsgAnnounceCard:
		return "announce:card"
	case ocgcore.MsgAnnounceNumber:
		return "announce:number"
	default:
		return p.Kind
	}
}

func hexPreview(b []byte, maxBytes int) string {
	if len(b) <= maxBytes {
		return hex.EncodeToString(b)
	}
	return hex.EncodeToString(b[:maxBytes]) + fmt.Sprintf("...(%dB)", len(b))
}

func summarizePrompt(p *duel.Prompt) string {
	if p == nil {
		return "<nil>"
	}
	switch p.Kind {
	case "idle":
		return fmt.Sprintf("summons=%d sp=%d repos=%d msets=%d ssets=%d acts=%d toBP=%v toEP=%v",
			len(p.Summons), len(p.SpSummons), len(p.Repos), len(p.MSets), len(p.SSets), len(p.Activates), p.CanToBP, p.CanToEP)
	case "battle":
		return fmt.Sprintf("acts=%d atks=%d toM2=%v toEP=%v", len(p.Activates), len(p.Attacks), p.CanToM2, p.CanToEP)
	case "chain":
		var names []string
		for _, a := range p.Activates {
			names = append(names, fmt.Sprintf("%s(%d,desc=%d)", a.NameEN, a.Code, a.Desc))
		}
		return fmt.Sprintf("forced=%v spe=%d acts=[%s]", p.Forced, p.SpeCount, strings.Join(names, ", "))
	case "card", "tribute":
		var cs []string
		for i, c := range p.Cards {
			if i >= 6 {
				cs = append(cs, fmt.Sprintf("+%d more", len(p.Cards)-i))
				break
			}
			cs = append(cs, fmt.Sprintf("%d:%s(c%d,l%d,s%d,tv%d)", c.Index, c.NameEN, c.Controller, c.Location, c.Sequence, c.TributeVal))
		}
		return fmt.Sprintf("cancel=%v min=%d max=%d cards=[%s]", p.Cancelable, p.Min, p.Max, strings.Join(cs, ", "))
	case "unselect":
		sel, unsel := 0, 0
		for _, c := range p.Cards {
			if c.Selected {
				unsel++
			} else {
				sel++
			}
		}
		return fmt.Sprintf("finish=%v cancel=%v min=%d max=%d sel=%d unsel=%d", p.Finishable, p.Cancelable, p.Min, p.Max, sel, unsel)
	case "sum":
		var cs []string
		for _, c := range p.Cards {
			cs = append(cs, fmt.Sprintf("%d:%s(must=%v,p=0x%x)", c.Index, c.NameEN, c.MustSelect, c.SumParam))
		}
		return fmt.Sprintf("exact=%v target=%d min=%d max=%d cards=[%s]", p.SumExact, p.TargetSum, p.Min, p.Max, strings.Join(cs, ", "))
	case "place":
		return fmt.Sprintf("type=%d count=%d mask=0x%08x", p.Type, p.PlaceCount, p.PlaceMask)
	case "position":
		return fmt.Sprintf("code=%d posMask=0x%x", p.CardCode, p.Positions)
	case "option":
		return fmt.Sprintf("code=%d opts=%d", p.CardCode, len(p.Options))
	case "sort":
		return fmt.Sprintf("type=%d cards=%d", p.Type, len(p.Cards))
	case "counter":
		return fmt.Sprintf("ctype=%d count=%d cards=%d", p.CounterType, p.CounterCount, len(p.Cards))
	case "announce":
		return fmt.Sprintf("type=%d min=%d bit=0x%x nums=%v", p.Type, p.Min, p.AnnounceBit, p.Numbers)
	default:
		return fmt.Sprintf("code=%d cancel=%v", p.CardCode, p.Cancelable)
	}
}

func (rep *auditReport) inspectPrompt(cat *catalog.Catalog, matchup string, seed uint64, step int, p *duel.Prompt) {
	if p == nil {
		return
	}
	rep.promptCounts[p.Kind]++
	rep.promptSubCounts[promptSubKey(p)]++

	// 1. Binary parser trailing-bytes / truncation check
	ba := auditPromptBinary(p)
	if ba.truncated || ba.trailing != 0 {
		k := parserIssueKey{msgType: ba.msgType, kind: ba.kind, truncated: ba.truncated, trailing: ba.trailing}
		rep.parserIssueCount[k]++
		if _, exists := rep.parserIssues[k]; !exists {
			rep.parserIssues[k] = &parserIssueSample{
				matchup:  matchup,
				seed:     seed,
				step:     step,
				res:      ba,
				rawHex:   hexPreview(p.Raw.Body, 48),
				cardHint: summarizePrompt(p),
			}
		}
	}

	// 3. Unresolved effect string check
	recordUnresolved := func(kind string, cardCode uint32, desc uint64, shown string) {
		k := unresolvedStringKey{kind: kind, cardCode: cardCode, desc: desc}
		if s, ok := rep.unresolved[k]; ok {
			s.count++
			return
		}
		name := fmt.Sprintf("#%d", cardCode)
		if m, ok := cat.Get(cardCode); ok {
			name = m.NameEN
		}
		rep.unresolved[k] = &unresolvedStringSample{
			matchup:  matchup,
			seed:     seed,
			cardName: name,
			shown:    shown,
			count:    1,
		}
	}

	switch p.Raw.Type {
	case ocgcore.MsgSelectOption:
		for _, opt := range p.Options {
			if opt.Code != 0 {
				resolved := cat.ResolveEffectString(opt.Code)
				if resolved == "" || opt.TextEN == "" || strings.HasPrefix(opt.TextEN, "Option ") {
					cid := uint32(opt.Code >> 20)
					if cid == 0 {
						cid = p.CardCode
					}
					recordUnresolved("option", cid, opt.Code, opt.TextEN)
				}
			}
		}
	case ocgcore.MsgSelectEffectYN:
		r := ocgcore.NewReader(p.Raw.Body)
		_ = r.U8()
		code := r.U32()
		_ = r.LocInfo()
		desc := r.U64()
		if desc != 0 && p.EffectText == "" {
			recordUnresolved("effectyn", code, desc, "")
		}
	case ocgcore.MsgSelectYesNo:
		r := ocgcore.NewReader(p.Raw.Body)
		_ = r.U8()
		desc := r.U64()
		if desc != 0 && p.EffectText == "" {
			recordUnresolved("yesno", uint32(desc>>20), desc, "")
		}
	case ocgcore.MsgSelectChain:
		for _, a := range p.Activates {
			if a.Desc != 0 && a.EffectText == "" {
				recordUnresolved("chain", a.Code, a.Desc, "")
			}
		}
	case ocgcore.MsgSelectIdleCmd, ocgcore.MsgSelectBattleCmd:
		for _, a := range p.Activates {
			if a.Desc != 0 && a.EffectText == "" {
				recordUnresolved(p.Kind+"_act", a.Code, a.Desc, "")
			}
		}
	}
}

// ---------------- Spy Bot Wrapper ----------------

type pendingAttack struct {
	active      bool
	player      uint8
	attacker    string
	attackerATK int32
	directAtk   bool
}

type spyBot struct {
	inner   *ai.Bot
	cat     *catalog.Catalog
	rep     *auditReport
	matchup string
	seed    uint64

	step             int
	lastSource       string
	lastPrompt       *duel.Prompt
	lastState        *duel.BoardState
	lastResp         []byte
	lastHumanReqDesc string
	consecRetries    int
	pendingAtk       pendingAttack
	seenPrompt       map[uintptr]bool
}

func newSpyBot(cat *catalog.Catalog, diff string, seed uint64, rep *auditReport, matchup string) *spyBot {
	return &spyBot{
		inner:      ai.New(cat, diff, seed),
		cat:        cat,
		rep:        rep,
		matchup:    matchup,
		seed:       seed,
		seenPrompt: make(map[uintptr]bool),
	}
}

func (s *spyBot) SetDifficulty(diff string) { s.inner.SetDifficulty(diff) }

func (s *spyBot) Reset(seed uint64) {
	s.consecRetries = 0
	s.inner.Reset(seed)
}

func (s *spyBot) ClearRetry() {
	s.consecRetries = 0
	s.inner.ClearRetry()
}

func (s *spyBot) NotifyRetry() {
	s.consecRetries++
	s.inner.NotifyRetry()
	turn, phase := 0, ""
	if s.lastState != nil {
		turn = s.lastState.Turn
		phase = s.lastState.PhaseName
	}
	var pType uint8
	var pKind string
	var pPlayer uint8
	pInfo := "<none>"
	if s.lastPrompt != nil {
		pType = s.lastPrompt.Type
		pKind = s.lastPrompt.Kind
		pPlayer = s.lastPrompt.Player
		pInfo = summarizePrompt(s.lastPrompt)
	}
	respHex := hex.EncodeToString(s.lastResp)
	if s.lastSource == "human" && s.lastHumanReqDesc != "" {
		respHex = s.lastHumanReqDesc
	}
	s.rep.retries = append(s.rep.retries, retryRecord{
		matchup:     s.matchup,
		seed:        s.seed,
		step:        s.step,
		turn:        turn,
		phase:       phase,
		source:      s.lastSource,
		promptType:  pType,
		promptKind:  pKind,
		player:      pPlayer,
		promptInfo:  pInfo,
		respHex:     respHex,
		consecutive: s.consecRetries,
	})
}

func (s *spyBot) RecordHumanAction(p *duel.Prompt, st *duel.BoardState, req duel.ActionRequest) {
	s.lastSource = "human"
	s.lastPrompt = p
	s.lastState = st
	s.lastResp = nil
	s.lastHumanReqDesc = fmt.Sprintf("%+v", req)
	s.consecRetries = 0
}

func (s *spyBot) Decide(p *duel.Prompt, state *duel.BoardState) ([]byte, string, string) {
	s.rep.inspectPrompt(s.cat, s.matchup, s.seed, s.step, p)

	resp, noteDE, noteEN := s.inner.Decide(p, state)
	s.lastSource = "bot"
	s.lastPrompt = p
	s.lastState = state
	s.lastResp = append([]byte(nil), resp...)

	// 6. Bot AI Sanity checks
	s.auditBotDecision(p, state, resp)
	return resp, noteDE, noteEN
}

func (s *spyBot) auditBotDecision(p *duel.Prompt, state *duel.BoardState, resp []byte) {
	if state == nil || p == nil {
		return
	}
	// Reset pending attack if we left BP or got a non-card prompt
	if state.PhaseName != "BP" || (p.Kind != "battle" && p.Kind != "card") {
		s.pendingAtk.active = false
	}

	switch p.Kind {
	case "battle":
		if len(resp) >= 4 {
			val := binary.LittleEndian.Uint32(resp[:4])
			cmd := val & 0xffff
			idx := val >> 16
			if cmd == 1 && int(idx) < len(p.Attacks) {
				atkCard := p.Attacks[idx]
				atkVal := int32(0)
				if m, ok := s.cat.Get(atkCard.Code); ok {
					atkVal = m.ATK
				}
				if int(atkCard.Controller) < 2 && int(atkCard.Sequence) < len(state.Players[atkCard.Controller].MZone) {
					if mz := state.Players[atkCard.Controller].MZone[atkCard.Sequence]; mz != nil {
						atkVal = mz.Attack
					}
				}
				s.pendingAtk = pendingAttack{
					active:      true,
					player:      p.Player,
					attacker:    atkCard.NameEN,
					attackerATK: atkVal,
					directAtk:   atkCard.DirectAtk,
				}
				// Check single-monster auto-attack case (ocgcore won't send MsgSelectCard when opp has 1 monster)
				if !atkCard.DirectAtk {
					opp := state.Players[1-p.Player]
					var oppMonsters []*duel.CardView
					for _, m := range opp.MZone {
						if m != nil {
							oppMonsters = append(oppMonsters, m)
						}
					}
					if len(oppMonsters) == 1 && (p.CanToM2 || p.CanToEP) {
						target := oppMonsters[0]
						if (target.Position & ocgcore.PosFaceUp) != 0 {
							if (target.Position&ocgcore.PosAttack) != 0 && target.Attack > atkVal {
								s.rep.botIssues = append(s.rep.botIssues, botSanityIssue{
									category: "suicide_atk",
									matchup:  s.matchup,
									seed:     s.seed,
									step:     s.step,
									turn:     state.Turn,
									phase:    state.PhaseName,
									detail:   fmt.Sprintf("P%d attacked single opp %s (%d ATK) with weaker %s (%d ATK)", p.Player, target.NameEN, target.Attack, atkCard.NameEN, atkVal),
								})
							} else if (target.Position&ocgcore.PosDefense) != 0 && target.Defense > atkVal {
								s.rep.botIssues = append(s.rep.botIssues, botSanityIssue{
									category: "suicide_def",
									matchup:  s.matchup,
									seed:     s.seed,
									step:     s.step,
									turn:     state.Turn,
									phase:    state.PhaseName,
									detail:   fmt.Sprintf("P%d attacked single opp %s (%d face-up DEF) with weaker %s (%d ATK)", p.Player, target.NameEN, target.Defense, atkCard.NameEN, atkVal),
								})
							}
						}
					}
				}
			}
		}

	case "card":
		if len(resp) < 8 || binary.LittleEndian.Uint32(resp[:4]) != 0 {
			return
		}
		cnt := int(binary.LittleEndian.Uint32(resp[4:8]))
		if len(resp) < 8+cnt*4 {
			return
		}
		chosenIndices := make([]uint32, cnt)
		for i := 0; i < cnt; i++ {
			chosenIndices[i] = binary.LittleEndian.Uint32(resp[8+i*4 : 12+i*4])
		}

		// Check BP attack target selection suicide (skip when only 1 legal target exists, e.g. forced attack by Sangenpai Transcendent Dragion)
		if s.pendingAtk.active && s.pendingAtk.player == p.Player && state.PhaseName == "BP" &&
			len(p.Cards) > 1 && p.Cards[0].Controller != p.Player && p.Cards[0].Location == ocgcore.LocationMZone && len(chosenIndices) == 1 {
			idx := chosenIndices[0]
			if int(idx) < len(p.Cards) {
				tc := p.Cards[idx]
				if int(tc.Sequence) < len(state.Players[tc.Controller].MZone) {
					if target := state.Players[tc.Controller].MZone[tc.Sequence]; target != nil && (target.Position&ocgcore.PosFaceUp) != 0 {
						if (target.Position&ocgcore.PosAttack) != 0 && target.Attack > s.pendingAtk.attackerATK {
							s.rep.botIssues = append(s.rep.botIssues, botSanityIssue{
								category: "suicide_atk",
								matchup:  s.matchup,
								seed:     s.seed,
								step:     s.step,
								turn:     state.Turn,
								phase:    state.PhaseName,
								detail:   fmt.Sprintf("P%d targeted %s (%d ATK) with weaker %s (%d ATK)", p.Player, target.NameEN, target.Attack, s.pendingAtk.attacker, s.pendingAtk.attackerATK),
							})
						} else if (target.Position&ocgcore.PosDefense) != 0 && target.Defense > s.pendingAtk.attackerATK {
							s.rep.botIssues = append(s.rep.botIssues, botSanityIssue{
								category: "suicide_def",
								matchup:  s.matchup,
								seed:     s.seed,
								step:     s.step,
								turn:     state.Turn,
								phase:    state.PhaseName,
								detail:   fmt.Sprintf("P%d targeted %s (%d face-up DEF) with weaker %s (%d ATK)", p.Player, target.NameEN, target.Defense, s.pendingAtk.attacker, s.pendingAtk.attackerATK),
							})
						}
					}
				}
			}
			s.pendingAtk.active = false
			return
		}

		// Check friendly-fire: targeting own on-field card when opponent on-field targets exist
		oppOnField := 0
		ownOnField := 0
		for _, c := range p.Cards {
			if c.Location == ocgcore.LocationMZone || c.Location == ocgcore.LocationSZone {
				if c.Controller != p.Player {
					oppOnField++
				} else {
					ownOnField++
				}
			}
		}
		if oppOnField >= int(p.Min) && ownOnField > 0 && p.Min > 0 {
			for _, idx := range chosenIndices {
				if int(idx) < len(p.Cards) {
					c := p.Cards[idx]
					if c.Controller == p.Player && (c.Location == ocgcore.LocationMZone || c.Location == ocgcore.LocationSZone) {
						chainCtx := ""
						if len(state.Chain) > 0 {
							chainCtx = state.Chain[len(state.Chain)-1].NameEN
						}
						s.rep.botIssues = append(s.rep.botIssues, botSanityIssue{
							category: "friendly_fire",
							matchup:  s.matchup,
							seed:     s.seed,
							step:     s.step,
							turn:     state.Turn,
							phase:    state.PhaseName,
							detail:   fmt.Sprintf("P%d picked own on-field %s (loc=%d) while %d opp on-field targets available (min=%d, chain=%q)", p.Player, c.NameEN, c.Location, oppOnField, p.Min, chainCtx),
						})
					}
				}
			}
		}
	}
}

// ---------------- Stall Replay Debugger ----------------

// diagnoseStall replays the exact Resume.Steps directly on raw ocgcore.Duel to expose
// what raw message(s) caused Session to stall with Prompt==nil && Winner==nil.
func diagnoseStall(cat *catalog.Catalog, cfg duel.Config, steps []duel.ResumeStep) string {
	flags := ocgcore.DuelModeMR5
	if cfg.Format == "classic" {
		flags = ocgcore.DuelModeMR1
	}
	seed := cfg.Seed
	d, err := ocgcore.NewDuel(cat, ocgcore.DuelConfig{
		Seed:       [4]uint64{seed, seed ^ 0xbf58476d1ce4e5b9, seed ^ 0x94d049bb133111eb, seed ^ 0x123456789abcdef0},
		Flags:      flags,
		StartingLP: 8000,
		StartDraw:  5,
		DrawPerTrn: 1,
		ScriptsDir: cfg.ScriptsDir,
	})
	if err != nil {
		return fmt.Sprintf("diag init err: %v", err)
	}
	defer d.Destroy()

	rng := rand.New(rand.NewSource(int64(seed)))
	p0Main := append([]uint32(nil), cfg.PlayerDeckMain...)
	p1Main := append([]uint32(nil), cfg.BotDeckMain...)
	rng.Shuffle(len(p0Main), func(i, j int) { p0Main[i], p0Main[j] = p0Main[j], p0Main[i] })
	rng.Shuffle(len(p1Main), func(i, j int) { p1Main[i], p1Main[j] = p1Main[j], p1Main[i] })

	for i, code := range p0Main {
		d.AddCard(0, code, ocgcore.LocationDeck, uint32(i), ocgcore.PosFaceDownDefense)
	}
	for i, code := range cfg.PlayerDeckExtra {
		d.AddCard(0, code, ocgcore.LocationExtra, uint32(i), ocgcore.PosFaceDownDefense)
	}
	for i, code := range p1Main {
		d.AddCard(1, code, ocgcore.LocationDeck, uint32(i), ocgcore.PosFaceDownDefense)
	}
	for i, code := range cfg.BotDeckExtra {
		d.AddCard(1, code, ocgcore.LocationExtra, uint32(i), ocgcore.PosFaceDownDefense)
	}
	d.Start()

	status, msgs := d.ProcessUntilWait()
	for i, st := range steps {
		if status == ocgcore.StatusEnd {
			return fmt.Sprintf("ended early at replay step %d/%d", i, len(steps))
		}
		d.SetResponse(st.Resp)
		status, msgs = d.ProcessUntilWait()
	}

	var types []string
	var unhandled []string
	for _, m := range msgs {
		types = append(types, fmt.Sprintf("%d(%dB)", m.Type, len(m.Body)))
		if m.Type == ocgcore.MsgRetry {
			unhandled = append(unhandled, "MSG_RETRY")
		} else if duel.ParsePrompt(cat, m) == nil && ((m.Type >= 10 && m.Type <= 29) || (m.Type >= 140 && m.Type <= 159)) {
			unhandled = append(unhandled, fmt.Sprintf("UNHANDLED_PROMPT_MSG_%d(body=%s)", m.Type, hexPreview(m.Body, 24)))
		}
	}
	if len(types) > 12 {
		types = append([]string{"..."}, types[len(types)-12:]...)
	}
	return fmt.Sprintf("status=%d msgs=[%s] unhandled=[%s] ocgLogs=%d", status, strings.Join(types, ","), strings.Join(unhandled, ","), len(d.Logs))
}

// ---------------- Human Action Simulator ----------------

type humanDriver struct {
	cat            *catalog.Catalog
	rep            *auditReport
	idleStep       int
	chainActivates int
	lastTurn       int
	seenCmds       map[string]int
}

func newHumanDriver(cat *catalog.Catalog, rep *auditReport) *humanDriver {
	return &humanDriver{cat: cat, rep: rep, seenCmds: make(map[string]int)}
}

func (h *humanDriver) buildAction(p *duel.Prompt, st *duel.BoardState, retryCount int) (duel.ActionRequest, string) {
	if st != nil && st.Turn != h.lastTurn {
		h.lastTurn = st.Turn
		h.idleStep = 0
		h.chainActivates = 0
	}

	switch p.Kind {
	case "idle":
		if retryCount > 0 || h.idleStep >= 10 {
			if p.CanToBP && st != nil && hasAttackPosMonster(st.Players[0].MZone) {
				return duel.ActionRequest{Cmd: "to_bp"}, "idle:to_bp"
			}
			if p.CanToEP {
				return duel.ActionRequest{Cmd: "to_ep"}, "idle:to_ep"
			}
			return duel.ActionRequest{Cmd: "to_bp"}, "idle:to_bp"
		}
		h.idleStep++
		// Rotate through diverse commands to exercise every frontend ActionRequest path!
		if len(p.SpSummons) > 0 && h.idleStep <= 4 {
			return duel.ActionRequest{Cmd: "spsummon", Index: int32(p.SpSummons[0].Index)}, "idle:spsummon"
		}
		if len(p.Activates) > 0 && h.idleStep <= 6 {
			return duel.ActionRequest{Cmd: "activate", Index: int32(p.Activates[0].Index)}, "idle:activate"
		}
		if len(p.Summons) > 0 {
			return duel.ActionRequest{Cmd: "summon", Index: int32(p.Summons[0].Index)}, "idle:summon"
		}
		if len(p.Repos) > 0 && h.seenCmds["idle:reposition"] < 3 {
			return duel.ActionRequest{Cmd: "reposition", Index: int32(p.Repos[0].Index)}, "idle:reposition"
		}
		if len(p.MSets) > 0 && h.seenCmds["idle:mset"] < 3 {
			return duel.ActionRequest{Cmd: "mset", Index: int32(p.MSets[0].Index)}, "idle:mset"
		}
		if len(p.SSets) > 0 && h.idleStep <= 8 {
			return duel.ActionRequest{Cmd: "sset", Index: int32(p.SSets[0].Index)}, "idle:sset"
		}
		if p.CanToBP && st != nil && hasAttackPosMonster(st.Players[0].MZone) {
			return duel.ActionRequest{Cmd: "to_bp"}, "idle:to_bp"
		}
		if p.CanToEP {
			return duel.ActionRequest{Cmd: "to_ep"}, "idle:to_ep"
		}
		return duel.ActionRequest{Cmd: "to_bp"}, "idle:to_bp"

	case "battle":
		if retryCount > 0 {
			if p.CanToM2 {
				return duel.ActionRequest{Cmd: "to_m2"}, "battle:to_m2"
			}
			return duel.ActionRequest{Cmd: "to_ep"}, "battle:to_ep"
		}
		if len(p.Attacks) > 0 {
			return duel.ActionRequest{Cmd: "attack", Index: int32(p.Attacks[0].Index)}, "battle:attack"
		}
		if len(p.Activates) > 0 && h.chainActivates < 2 {
			h.chainActivates++
			return duel.ActionRequest{Cmd: "activate", Index: int32(p.Activates[0].Index)}, "battle:activate"
		}
		if p.CanToM2 {
			return duel.ActionRequest{Cmd: "to_m2"}, "battle:to_m2"
		}
		return duel.ActionRequest{Cmd: "to_ep"}, "battle:to_ep"

	case "chain":
		if p.Forced {
			return duel.ActionRequest{Index: int32(p.Activates[0].Index)}, "chain:forced"
		}
		if retryCount == 0 && len(p.Activates) > 0 && h.chainActivates < 2 {
			h.chainActivates++
			return duel.ActionRequest{Index: int32(p.Activates[0].Index)}, "chain:activate"
		}
		return duel.ActionRequest{Cancel: true}, "chain:pass"

	case "card":
		need := int(p.Min)
		if need <= 0 {
			need = 1
		}
		if need > len(p.Cards) {
			need = len(p.Cards)
		}
		idxs := make([]uint32, 0, need)
		for i := 0; i < need; i++ {
			idxs = append(idxs, p.Cards[i].Index)
		}
		return duel.ActionRequest{Indices: idxs}, "card"

	case "tribute":
		var idxs []uint32
		var total uint32
		for _, c := range p.Cards {
			idxs = append(idxs, c.Index)
			tv := uint32(c.TributeVal)
			if tv == 0 {
				tv = 1
			}
			total += tv
			if total >= p.Min {
				break
			}
			if p.Max > 0 && uint32(len(idxs)) >= p.Max {
				break
			}
		}
		return duel.ActionRequest{Indices: idxs}, "tribute"

	case "unselect":
		if p.Finishable && retryCount == 0 {
			return duel.ActionRequest{Finish: true}, "unselect:finish"
		}
		for _, c := range p.Cards {
			if !c.Selected {
				return duel.ActionRequest{Index: int32(c.Index)}, "unselect:pick"
			}
		}
		return duel.ActionRequest{Cancel: true}, "unselect:cancel"

	case "position":
		for _, pos := range []uint8{
			uint8(ocgcore.PosFaceUpAttack),
			uint8(ocgcore.PosFaceUpDefense),
			uint8(ocgcore.PosFaceDownDefense),
			uint8(ocgcore.PosFaceDownAttack),
		} {
			if p.Positions&pos != 0 {
				return duel.ActionRequest{Position: uint32(pos)}, "position"
			}
		}
		return duel.ActionRequest{Position: ocgcore.PosFaceUpAttack}, "position"

	case "place":
		cnt := int(p.PlaceCount)
		if cnt <= 0 {
			cnt = 1
		}
		var picks [][3]uint8
		tryBit := func(bit uint32, player, loc, seq uint8) {
			if len(picks) >= cnt {
				return
			}
			if (p.PlaceMask & (1 << bit)) == 0 {
				picks = append(picks, [3]uint8{player, loc, seq})
			}
		}
		for _, seq := range []uint8{2, 1, 3, 0, 4, 5, 6} {
			tryBit(uint32(seq), p.Player, uint8(ocgcore.LocationMZone), seq)
		}
		for _, seq := range []uint8{2, 1, 3, 0, 4, 6, 7} {
			tryBit(8+uint32(seq), p.Player, uint8(ocgcore.LocationSZone), seq)
		}
		opp := 1 - p.Player
		for _, seq := range []uint8{2, 1, 3, 0, 4, 5, 6} {
			tryBit(16+uint32(seq), opp, uint8(ocgcore.LocationMZone), seq)
		}
		for _, seq := range []uint8{2, 1, 3, 0, 4} {
			tryBit(24+uint32(seq), opp, uint8(ocgcore.LocationSZone), seq)
		}
		return duel.ActionRequest{Places: picks}, "place"

	case "yesno":
		return duel.ActionRequest{Yes: retryCount == 0}, "yesno"

	case "effectyn":
		return duel.ActionRequest{Yes: retryCount == 0}, "effectyn"

	case "option":
		return duel.ActionRequest{Index: 0}, "option"

	case "sum":
		return duel.ActionRequest{Indices: solveSumIndices(p)}, "sum"

	case "sort":
		return duel.ActionRequest{Cancel: true}, "sort"

	case "counter":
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
		return duel.ActionRequest{Counters: counts}, "counter"

	case "announce":
		switch p.Type {
		case ocgcore.MsgAnnounceAttrib:
			var chosen uint64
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
			return duel.ActionRequest{Announce: chosen}, "announce:attrib"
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
			return duel.ActionRequest{Announce: chosen}, "announce:race"
		case ocgcore.MsgAnnounceNumber:
			return duel.ActionRequest{Index: 0}, "announce:number"
		default:
			return duel.ActionRequest{Announce: 89631139}, "announce:card"
		}
	default:
		return duel.ActionRequest{Index: 0}, p.Kind
	}
}

func hasAttackPosMonster(mz []*duel.CardView) bool {
	for _, m := range mz {
		if m != nil && (m.Position&ocgcore.PosAttack) != 0 {
			return true
		}
	}
	return false
}

func solveSumIndices(p *duel.Prompt) []uint32 {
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
		return nil
	}
	target := int(p.TargetSum)
	minC := int(p.Min)
	maxC := int(p.Max)
	if maxC == 0 || maxC > len(selectable) {
		maxC = len(selectable)
	}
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
		var dfs func(pos int, picked []uint32, cur int) bool
		dfs = func(pos int, picked []uint32, cur int) bool {
			if len(picked) >= minC && len(picked) <= maxC {
				for _, ms := range mustSums {
					if cur+ms == target {
						result = append([]uint32(nil), picked...)
						return true
					}
				}
			}
			if pos >= len(selectable) || len(picked) >= maxC || cur > target {
				return false
			}
			param := selectable[pos].SumParam
			o1 := int(param & 0xffff)
			o2 := int(param >> 16)
			if o1 > 0 && dfs(pos+1, append(picked, selectable[pos].Index), cur+o1) {
				return true
			}
			if o2 > 0 && o2 != o1 && dfs(pos+1, append(picked, selectable[pos].Index), cur+o2) {
				return true
			}
			return dfs(pos+1, picked, cur)
		}
		if dfs(0, nil, 0) {
			return result
		}
	}
	var chosen []uint32
	sum := mustSums[0]
	for _, c := range selectable {
		chosen = append(chosen, c.Index)
		o1 := int(c.SumParam & 0xffff)
		o2 := int(c.SumParam >> 16)
		if o2 > o1 {
			sum += o2
		} else {
			sum += o1
		}
		if sum >= target {
			break
		}
	}
	return chosen
}

// ---------------- BoardState Parity Checker ----------------

func compareBoardState(label string, got, want duel.BoardState) string {
	var diffs []string
	if got.Turn != want.Turn {
		diffs = append(diffs, fmt.Sprintf("Turn %d!=%d", got.Turn, want.Turn))
	}
	if got.TurnPlayer != want.TurnPlayer {
		diffs = append(diffs, fmt.Sprintf("TurnPlayer %d!=%d", got.TurnPlayer, want.TurnPlayer))
	}
	if got.Phase != want.Phase || got.PhaseName != want.PhaseName {
		diffs = append(diffs, fmt.Sprintf("Phase %d(%s)!=%d(%s)", got.Phase, got.PhaseName, want.Phase, want.PhaseName))
	}
	for p := 0; p < 2; p++ {
		gp, wp := got.Players[p], want.Players[p]
		if gp.LP != wp.LP {
			diffs = append(diffs, fmt.Sprintf("P%d.LP %d!=%d", p, gp.LP, wp.LP))
		}
		if gp.DeckCount != wp.DeckCount {
			diffs = append(diffs, fmt.Sprintf("P%d.DeckCount %d!=%d", p, gp.DeckCount, wp.DeckCount))
		}
		if gp.ExtraCount != wp.ExtraCount {
			diffs = append(diffs, fmt.Sprintf("P%d.ExtraCount %d!=%d", p, gp.ExtraCount, wp.ExtraCount))
		}
		if !equalCardSlices(gp.Hand, wp.Hand) {
			diffs = append(diffs, fmt.Sprintf("P%d.Hand len %d!=%d", p, len(gp.Hand), len(wp.Hand)))
		}
		if !equalZoneSlices(gp.MZone, wp.MZone) {
			diffs = append(diffs, fmt.Sprintf("P%d.MZone mismatch", p))
		}
		if !equalZoneSlices(gp.SZone, wp.SZone) {
			diffs = append(diffs, fmt.Sprintf("P%d.SZone mismatch", p))
		}
		if !equalCardSlices(gp.Grave, wp.Grave) {
			diffs = append(diffs, fmt.Sprintf("P%d.Grave len %d!=%d", p, len(gp.Grave), len(wp.Grave)))
		}
		if !equalCardSlices(gp.Banished, wp.Banished) {
			diffs = append(diffs, fmt.Sprintf("P%d.Banished len %d!=%d", p, len(gp.Banished), len(wp.Banished)))
		}
	}
	if (got.Prompt == nil) != (want.Prompt == nil) {
		diffs = append(diffs, fmt.Sprintf("Prompt nil mismatch: got=%v want=%v", got.Prompt != nil, want.Prompt != nil))
	} else if got.Prompt != nil && want.Prompt != nil {
		if got.Prompt.Type != want.Prompt.Type || got.Prompt.Kind != want.Prompt.Kind || got.Prompt.Player != want.Prompt.Player {
			diffs = append(diffs, fmt.Sprintf("Prompt header (%d,%s,P%d)!=(%d,%s,P%d)",
				got.Prompt.Type, got.Prompt.Kind, got.Prompt.Player,
				want.Prompt.Type, want.Prompt.Kind, want.Prompt.Player))
		}
		if !bytes.Equal(got.Prompt.Raw.Body, want.Prompt.Raw.Body) {
			diffs = append(diffs, fmt.Sprintf("Prompt.Raw.Body diff (got %dB want %dB)", len(got.Prompt.Raw.Body), len(want.Prompt.Raw.Body)))
		}
	}
	if len(diffs) == 0 {
		return ""
	}
	return fmt.Sprintf("%s: %s", label, strings.Join(diffs, "; "))
}

func equalCardSlices(a, b []duel.CardView) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Code != b[i].Code || a[i].Position != b[i].Position || a[i].Attack != b[i].Attack || a[i].Defense != b[i].Defense {
			return false
		}
	}
	return true
}

func equalZoneSlices(a, b []*duel.CardView) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if (a[i] == nil) != (b[i] == nil) {
			return false
		}
		if a[i] != nil {
			if a[i].Code != b[i].Code || a[i].Position != b[i].Position || a[i].Attack != b[i].Attack || a[i].Defense != b[i].Defense {
				return false
			}
		}
	}
	return true
}

// ---------------- Main Stress Audit Suite ----------------

func TestStressAudit(t *testing.T) {
	cat, err := catalog.Open("../../data/cards_i18n.db", t.TempDir())
	if err != nil {
		t.Fatalf("open catalog: %v", err)
	}
	defer cat.Close()

	allDecks := decks.CuratedDecks()
	byID := make(map[string]decks.Deck, len(allDecks))
	for _, d := range allDecks {
		byID[d.ID] = d
	}
	t.Logf("Loaded %d curated decks from decks.CuratedDecks()", len(allDecks))
	if len(allDecks) < 20 {
		t.Errorf("expected at least 20 curated decks, got %d", len(allDecks))
	}

	rep := newAuditReport()

	// -------- Part 1: Full Bot-vs-Bot Stress Matrix across ALL 20 Curated Decks (34 duels) --------
	t.Run("AllCuratedDecksBotVsBot", func(t *testing.T) {
		type matchSpec struct {
			d0     string
			d1     string
			diff   string
			format string
			seed   uint64
		}

		var matches []matchSpec
		diffs := []string{"beginner", "normal", "advanced", "pro"}

		// 1a. Ring covering EVERY single one of the 20 curated decks as both P0 and P1!
		for i := 0; i < len(allDecks); i++ {
			d0 := allDecks[i]
			d1 := allDecks[(i+1)%len(allDecks)]
			matches = append(matches, matchSpec{
				d0:     d0.ID,
				d1:     d1.ID,
				diff:   diffs[i%len(diffs)],
				format: "mr5",
				seed:   uint64(100001 + i*7919),
			})
		}

		// 1b. 14 high-interaction meta, iconic, & classic-format matchups with varied seeds
		extraPairs := []matchSpec{
			{"meta-toon-ycs2026", "meta-blue-eyes-2026", "pro", "mr5", 424242 + 3*997},
			{"meta-branded-dracotail", "meta-maliss-ignister", "advanced", "mr5", 424242 + 4*997},
			{"meta-ryzeal-fiendsmith", "meta-swordsoul", "pro", "mr5", 424242 + 5*997},
			{"meta-sky-striker", "meta-labrynth", "pro", "mr5", 777001},
			{"meta-angelechy-2026", "meta-tenpai", "pro", "mr5", 777002},
			{"meta-toon-ycs2026", "meta-branded-dracotail", "advanced", "mr5", 777003},
			{"meta-maliss-ignister", "meta-ryzeal-fiendsmith", "pro", "mr5", 777004},
			{"meta-blue-eyes-2026", "meta-tenpai", "pro", "mr5", 777005},
			{"iconic-cyber-dragon", "iconic-hero", "advanced", "mr5", 777006},
			{"iconic-dark-magician", "iconic-blue-eyes", "normal", "classic", 777007},
			{"starter-classic", "iconic-red-eyes", "normal", "classic", 777008},
			{"meta-elfnote-ars-magna", "meta-labrynth", "advanced", "mr5", 777009},
			{"starter-synchro", "meta-swordsoul", "pro", "mr5", 777010},
			{"starter-xyz", "meta-ryzeal-fiendsmith", "pro", "mr5", 777011},
		}
		matches = append(matches, extraPairs...)

		for _, ms := range matches {
			d0 := byID[ms.d0]
			d1 := byID[ms.d1]
			label := fmt.Sprintf("%s vs %s [%s/%s]", ms.d0, ms.d1, ms.diff, ms.format)
			runBotDuel(t, cat, rep, label, d0, d1, ms.diff, ms.format, ms.seed, 320)
		}
	})

	// -------- Part 2: Human SubmitHumanAction + Undo + Restore Parity --------
	t.Run("HumanActionsUndoAndRestore", func(t *testing.T) {
		humanPairs := []struct {
			d0        string
			d1        string
			chainMode string
			seed      uint64
		}{
			{"starter-classic", "starter-synchro", "on", 550001},
			{"starter-xyz", "starter-link", "auto", 550002},
			{"iconic-blue-eyes", "iconic-dark-magician", "on", 550003},
			{"iconic-cyber-dragon", "iconic-hero", "auto", 550004},
			{"meta-toon-ycs2026", "meta-blue-eyes-2026", "on", 550005},
			{"meta-branded-dracotail", "meta-maliss-ignister", "on", 550006},
			{"meta-ryzeal-fiendsmith", "meta-swordsoul", "auto", 550007},
			{"meta-sky-striker", "meta-labrynth", "on", 550008},
			{"meta-angelechy-2026", "meta-tenpai", "off", 550009},
			{"meta-elfnote-ars-magna", "iconic-red-eyes", "on", 550010},
		}
		for _, hp := range humanPairs {
			d0 := byID[hp.d0]
			d1 := byID[hp.d1]
			label := fmt.Sprintf("HUMAN:%s vs %s [chain=%s]", hp.d0, hp.d1, hp.chainMode)
			runHumanParityDuel(t, cat, rep, label, d0, d1, hp.chainMode, hp.seed)
		}
	})

	// -------- Part 3: Targeted Rare Prompt Coverage (Tribute, Sum, Sort, Counter, Announce, Pendulum, Ritual) --------
	t.Run("RarePromptCoverage", func(t *testing.T) {
		makeDeck := func(cards []uint32) decks.Deck {
			main := make([]uint32, 0, 40)
			for len(main) < 40 {
				main = append(main, cards...)
			}
			return decks.Deck{ID: "synthetic", Main: main[:40]}
		}

		// Ritual (Sum at-least) + Tribute summon
		ritualDeck := makeDeck([]uint32{
			55761792, // Black Luster Ritual
			5405694,  // Black Luster Soldier
			70781052, // Summoned Skull (Level 6 Tribute)
			43096270, // Alexandrite Dragon (Level 4)
			43096270,
		})
		// Announce (Attrib, Race, Card, Number) + Sort (Card Advance) + Counter (Spell Power Grasp + Royal Magical Library + Breaker)
		rareDeck := makeDeck([]uint32{
			10352095, // Scroll of Bewitchment (MsgAnnounceAttrib)
			74701381, // DNA Surgery (MsgAnnounceRace)
			43711255, // Prohibition (MsgAnnounceCard)
			58577036, // Reasoning (MsgAnnounceNumber)
			52112003, // Card Advance (MsgSortCard)
			75014062, // Spell Power Grasp (Counters)
			70791313, // Royal Magical Library (MsgSelectCounter / Spell Counter)
			71413901, // Breaker the Magical Warrior
			39910367, // Magical Citadel of Endymion
			94415058, // Stargazer Magician (Pendulum)
			20409757, // Timegazer Magician (Pendulum)
		})
		vanillaDeck := makeDeck([]uint32{43096270, 91152256})

		runBotDuel(t, cat, rep, "RARE:ritual-tribute vs vanilla", ritualDeck, vanillaDeck, "pro", "mr5", 990001, 140)
		runBotDuel(t, cat, rep, "RARE:announce-sort-counter vs vanilla", rareDeck, vanillaDeck, "pro", "mr5", 990002, 160)
		runHumanParityDuel(t, cat, rep, "HUMAN-RARE:announce-sort-counter vs vanilla", rareDeck, vanillaDeck, "on", 990003)
		runHumanParityDuel(t, cat, rep, "HUMAN-RARE:ritual-tribute vs vanilla", ritualDeck, vanillaDeck, "on", 990004)
	})

	// -------- Print Consolidated Diagnostic Report & Assert --------
	printReportAndAssert(t, rep)
}

func runBotDuel(t *testing.T, cat *catalog.Catalog, rep *auditReport, label string, d0, d1 decks.Deck, diff, format string, seed uint64, maxSteps int) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("PANIC in %s (seed=%d): %v", label, seed, r)
		}
	}()

	spy := newSpyBot(cat, diff, seed, rep, label)
	cfg := duel.Config{
		PlayerDeckMain:  d0.Main,
		PlayerDeckExtra: d0.Extra,
		BotDeckMain:     d1.Main,
		BotDeckExtra:    d1.Extra,
		Format:          format,
		Difficulty:      diff,
		Speed:           "fast",
		Seed:            seed,
		ScriptsDir:      "../../data/scripts",
		BotControlsBoth: true,
	}
	sess, err := duel.NewSession(cat, spy, cfg)
	if err != nil {
		t.Errorf("%s: NewSession err: %v", label, err)
		return
	}
	defer sess.Close()

	rep.duelsRun++
	st := sess.PumpToNextStop()
	steps := 0
	var lastRawBody []byte
	var lastPromptType uint8
	samePromptStreak := 0

	for st.Winner == nil && steps < maxSteps {
		if !sess.NeedsBotStep() {
			// CRITICAL STALL!
			var resumeSteps []duel.ResumeStep
			if st.Resume != nil {
				resumeSteps = st.Resume.Steps
			}
			diag := diagnoseStall(cat, cfg, resumeSteps)
			lastLog := ""
			if len(st.RecentLogs) > 0 {
				lastLog = st.RecentLogs[len(st.RecentLogs)-1].TextEN
			}
			rep.stalls = append(rep.stalls, stallRecord{
				matchup:   label,
				seed:      seed,
				step:      steps,
				turn:      st.Turn,
				phase:     st.PhaseName,
				reason:    "Prompt==nil && Winner==nil (NeedsBotStep=false)",
				lastMsg:   lastLog,
				replayMsg: diag,
			})
			break
		}

		if st.Prompt != nil {
			if st.Prompt.Type == lastPromptType && bytes.Equal(st.Prompt.Raw.Body, lastRawBody) {
				samePromptStreak++
				if samePromptStreak == 5 {
					rep.botIssues = append(rep.botIssues, botSanityIssue{
						category: "loop",
						matchup:  label,
						seed:     seed,
						step:     steps,
						turn:     st.Turn,
						phase:    st.PhaseName,
						detail:   fmt.Sprintf("Identical prompt repeated 5x: kind=%s type=%d (%s)", st.Prompt.Kind, st.Prompt.Type, summarizePrompt(st.Prompt)),
					})
					break
				}
			} else {
				samePromptStreak = 0
				lastPromptType = st.Prompt.Type
				lastRawBody = append([]byte(nil), st.Prompt.Raw.Body...)
			}
		}

		spy.step = steps
		var acted bool
		st, acted = sess.StepBot()
		if !acted {
			break
		}
		steps++
	}

	rep.totalSteps += steps
	if st.Winner != nil {
		rep.duelsFinished++
	}
}

func runHumanParityDuel(t *testing.T, cat *catalog.Catalog, rep *auditReport, label string, d0, d1 decks.Deck, chainMode string, seed uint64) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("PANIC in %s (seed=%d): %v", label, seed, r)
		}
	}()

	spy := newSpyBot(cat, "advanced", seed, rep, label)
	cfg := duel.Config{
		PlayerDeckMain:  d0.Main,
		PlayerDeckExtra: d0.Extra,
		BotDeckMain:     d1.Main,
		BotDeckExtra:    d1.Extra,
		Format:          "mr5",
		Difficulty:      "advanced",
		Speed:           "fast",
		ChainMode:       chainMode,
		Seed:            seed,
		ScriptsDir:      "../../data/scripts",
	}
	sess, err := duel.NewSession(cat, spy, cfg)
	if err != nil {
		t.Errorf("%s: NewSession err: %v", label, err)
		return
	}
	defer sess.Close()

	drv := newHumanDriver(cat, rep)
	st := sess.PumpToNextStop()
	undoDone := 0
	restoreDone := 0
	consecHumanRetry := 0

	var lastCheckpointBefore *duel.BoardState
	actionsSinceCheckpoint := 0

	for step := 0; step < 120 && st.Winner == nil; step++ {
		spy.step = step
		if st.Prompt == nil {
			var resumeSteps []duel.ResumeStep
			if st.Resume != nil {
				resumeSteps = st.Resume.Steps
			}
			rep.stalls = append(rep.stalls, stallRecord{
				matchup:   label,
				seed:      seed,
				step:      step,
				turn:      st.Turn,
				phase:     st.PhaseName,
				reason:    "Human duel Prompt==nil && Winner==nil",
				replayMsg: diagnoseStall(cat, cfg, resumeSteps),
			})
			break
		}

		if sess.NeedsBotStep() {
			st, _ = sess.StepBot()
			continue
		}

		// Human (Player 0) prompt
		rep.inspectPrompt(cat, label, seed, step, st.Prompt)

		// Mid-duel Restore parity check (2x per duel at different moments)
		if st.Resume != nil && len(st.Resume.Steps) > 0 && restoreDone < 2 && (step == 6 || step == 24) {
			restoreDone++
			rep.restoreChecks++
			bot2 := ai.New(cat, st.Resume.Difficulty, st.Resume.Seed)
			cfg2 := cfg
			cfg2.Seed = st.Resume.Seed
			cfg2.ChainMode = st.Resume.ChainMode
			sess2, err := duel.NewSession(cat, bot2, cfg2)
			if err != nil {
				rep.restoreFailures = append(rep.restoreFailures, fmt.Sprintf("%s step %d: NewSession err %v", label, step, err))
			} else {
				restored := sess2.Restore(st.Resume.Steps, st.Resume.Checkpoints)
				if diff := compareBoardState(fmt.Sprintf("RESTORE %s step=%d seed=%d", label, step, seed), restored, st); diff != "" {
					rep.restoreFailures = append(rep.restoreFailures, diff)
				}
				sess2.Close()
			}
		}

		// Mid-duel Undo parity check after taking >=1 action from a top-level checkpoint
		if lastCheckpointBefore != nil && actionsSinceCheckpoint >= 1 && st.CanUndo && undoDone < 2 {
			undoDone++
			rep.undoChecks++
			undone, err := sess.Undo()
			if err != nil {
				rep.undoFailures = append(rep.undoFailures, fmt.Sprintf("UNDO %s step=%d seed=%d: err=%v", label, step, seed, err))
			} else {
				if diff := compareBoardState(fmt.Sprintf("UNDO %s step=%d seed=%d", label, step, seed), undone, *lastCheckpointBefore); diff != "" {
					rep.undoFailures = append(rep.undoFailures, diff)
				}
				st = undone
				// Also verify Restore right after Undo!
				if st.Resume != nil {
					rep.restoreChecks++
					bot3 := ai.New(cat, st.Resume.Difficulty, st.Resume.Seed)
					sess3, err := duel.NewSession(cat, bot3, cfg)
					if err == nil {
						r3 := sess3.Restore(st.Resume.Steps, st.Resume.Checkpoints)
						if diff := compareBoardState(fmt.Sprintf("RESTORE-AFTER-UNDO %s step=%d seed=%d", label, step, seed), r3, st); diff != "" {
							rep.restoreFailures = append(rep.restoreFailures, diff)
						}
						sess3.Close()
					}
				}
			}
			lastCheckpointBefore = nil
			actionsSinceCheckpoint = 0
			continue
		}

		// Save snapshot before top-level checkpoint prompt (idle/battle/chain)
		if (st.Prompt.Kind == "idle" || st.Prompt.Kind == "battle" || st.Prompt.Kind == "chain") && undoDone < 2 {
			cp := st
			lastCheckpointBefore = &cp
			actionsSinceCheckpoint = 0
		}

		req, cmdTag := drv.buildAction(st.Prompt, &st, consecHumanRetry)
		drv.seenCmds[cmdTag]++
		rep.humanCmdCounts[cmdTag]++

		prevRetries := len(rep.retries)
		spy.RecordHumanAction(st.Prompt, &st, req)
		nextSt, err := sess.SubmitHumanAction(req)
		if err != nil {
			t.Errorf("%s step=%d: SubmitHumanAction(%s) err: %v", label, step, cmdTag, err)
			break
		}
		if len(rep.retries) > prevRetries {
			consecHumanRetry++
			if consecHumanRetry >= 4 {
				break
			}
		} else {
			consecHumanRetry = 0
		}
		if lastCheckpointBefore != nil {
			actionsSinceCheckpoint++
		}
		st = nextSt
	}
}

func printReportAndAssert(t *testing.T, rep *auditReport) {
	t.Helper()

	t.Logf("======================================================================")
	t.Logf("SLOP-DUEL STRESS AUDIT SUMMARY")
	t.Logf("  Bot-vs-Bot duels run: %d (finished with winner: %d, total steps: %d)", rep.duelsRun, rep.duelsFinished, rep.totalSteps)
	t.Logf("  Human Undo checks: %d (failures: %d) | Restore checks: %d (failures: %d)",
		rep.undoChecks, len(rep.undoFailures), rep.restoreChecks, len(rep.restoreFailures))

	// 4. Prompt kind histogram
	t.Logf("--- PROMPT KIND HISTOGRAM ---")
	expectedKinds := []string{"idle", "battle", "chain", "card", "tribute", "unselect", "position", "place", "yesno", "effectyn", "option", "sum", "sort", "counter", "announce"}
	var kindParts []string
	var missingKinds []string
	for _, k := range expectedKinds {
		c := rep.promptCounts[k]
		kindParts = append(kindParts, fmt.Sprintf("%s=%d", k, c))
		if c == 0 {
			missingKinds = append(missingKinds, k)
		}
	}
	t.Logf("  Kinds: %s", strings.Join(kindParts, ", "))
	var subKeys []string
	for k := range rep.promptSubCounts {
		subKeys = append(subKeys, k)
	}
	sort.Strings(subKeys)
	var subParts []string
	for _, k := range subKeys {
		subParts = append(subParts, fmt.Sprintf("%s=%d", k, rep.promptSubCounts[k]))
	}
	t.Logf("  Subtypes: %s", strings.Join(subParts, ", "))
	if len(missingKinds) > 0 {
		t.Logf("  [INFO] Prompt kinds with 0 hits: %v", missingKinds)
	}

	// Human commands exercised
	var hKeys []string
	for k := range rep.humanCmdCounts {
		hKeys = append(hKeys, k)
	}
	sort.Strings(hKeys)
	var hParts []string
	for _, k := range hKeys {
		hParts = append(hParts, fmt.Sprintf("%s=%d", k, rep.humanCmdCounts[k]))
	}
	t.Logf("  Human ActionRequests: %s", strings.Join(hParts, ", "))

	// 1. Binary Parser Issues
	if len(rep.parserIssues) > 0 {
		t.Logf("--- [BUG #1] BINARY PARSER TRAILING/TRUNCATED BYTES (%d unique patterns) ---", len(rep.parserIssues))
		for k, sample := range rep.parserIssues {
			cnt := rep.parserIssueCount[k]
			t.Errorf("PARSER mismatch x%d: msgType=%d kind=%s totalLen=%d consumed=%d trailing=%d truncated=%v truncAt=%q | sample=%s seed=%d step=%d raw=%s info=%s",
				cnt, k.msgType, k.kind, sample.res.totalLen, sample.res.consumed, sample.res.trailing,
				sample.res.truncated, sample.res.truncAt, sample.matchup, sample.seed, sample.step, sample.rawHex, sample.cardHint)
		}
	} else {
		t.Logf("--- [OK] BINARY PARSER: 0 trailing bytes, 0 truncated reads ---")
	}

	// 2. MSG_RETRY occurrences
	if len(rep.retries) > 0 {
		t.Logf("--- [BUG #2] MSG_RETRY OCCURRENCES (%d total) ---", len(rep.retries))
		byKind := make(map[string]int)
		for _, r := range rep.retries {
			byKind[fmt.Sprintf("%s:%s(type=%d)", r.source, r.promptKind, r.promptType)]++
		}
		t.Logf("  Breakdown: %v", byKind)
		limit := len(rep.retries)
		if limit > 25 {
			limit = 25
		}
		for i := 0; i < limit; i++ {
			r := rep.retries[i]
			t.Errorf("MSG_RETRY #%d: %s seed=%d step=%d T%d %s src=%s P%d kind=%s(type=%d) consec=%d resp=%s | %s",
				i+1, r.matchup, r.seed, r.step, r.turn, r.phase, r.source, r.player, r.promptKind, r.promptType, r.consecutive, r.respHex, r.promptInfo)
		}
		if len(rep.retries) > limit {
			t.Errorf("... and %d more MSG_RETRY events omitted", len(rep.retries)-limit)
		}
	} else {
		t.Logf("--- [OK] MSG_RETRY: 0 occurrences ---")
	}

	// 3. Unresolved effect strings
	if len(rep.unresolved) > 0 {
		t.Logf("--- [BUG #3] UNRESOLVED EFFECT STRINGS (%d unique) ---", len(rep.unresolved))
		var keys []unresolvedStringKey
		for k := range rep.unresolved {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			return rep.unresolved[keys[i]].count > rep.unresolved[keys[j]].count
		})
		limit := len(keys)
		if limit > 30 {
			limit = 30
		}
		for i := 0; i < limit; i++ {
			k := keys[i]
			s := rep.unresolved[k]
			// Single-effect cards in EDOPro's own cards.cdb intentionally leave str1 empty on idle/chain/battle triggers;
			// only fail the test if option/effectyn/yesno prompts fall back to empty / "Option N".
			if k.kind == "option" || k.kind == "effectyn" || k.kind == "yesno" {
				t.Errorf("UNRESOLVED STRING x%d: kind=%s card=%s(%d) desc=%d (cardID=%d idx=%d) shown=%q | %s seed=%d",
					s.count, k.kind, s.cardName, k.cardCode, k.desc, uint32(k.desc>>20), k.desc&0xfffff, s.shown, s.matchup, s.seed)
			} else {
				t.Logf("  [info] empty CDB str x%d: kind=%s card=%s(%d) idx=%d", s.count, k.kind, s.cardName, k.cardCode, k.desc&0xfffff)
			}
		}
		if len(keys) > limit {
			t.Errorf("... and %d more unresolved strings omitted", len(keys)-limit)
		}
	} else {
		t.Logf("--- [OK] EFFECT STRINGS: 0 unresolved ---")
	}

	// 4. Stalls
	if len(rep.stalls) > 0 {
		t.Logf("--- [BUG #4] DUEL STALLS (%d total) ---", len(rep.stalls))
		for i, s := range rep.stalls {
			t.Errorf("STALL #%d: %s seed=%d step=%d T%d %s reason=%q lastLog=%q | replay: %s",
				i+1, s.matchup, s.seed, s.step, s.turn, s.phase, s.reason, s.lastMsg, s.replayMsg)
		}
	} else {
		t.Logf("--- [OK] STALLS: 0 ---")
	}

	// 5. Undo & Restore Parity
	for _, f := range rep.undoFailures {
		t.Errorf("UNDO PARITY FAILURE: %s", f)
	}
	for _, f := range rep.restoreFailures {
		t.Errorf("RESTORE PARITY FAILURE: %s", f)
	}

	// 6. Bot AI Sanity
	if len(rep.botIssues) > 0 {
		t.Logf("--- [BUG #6] BOT AI SANITY ISSUES (%d total) ---", len(rep.botIssues))
		limit := len(rep.botIssues)
		if limit > 25 {
			limit = 25
		}
		for i := 0; i < limit; i++ {
			bi := rep.botIssues[i]
			// Suicide attacks and loops are hard failures; benign position/buff targets on own monsters are logged
			if bi.category == "friendly_fire" {
				t.Logf("  [info] BOT target own monster: %s seed=%d step=%d T%d %s | %s",
					bi.matchup, bi.seed, bi.step, bi.turn, bi.phase, bi.detail)
			} else {
				t.Errorf("BOT SANITY [%s]: %s seed=%d step=%d T%d %s | %s",
					bi.category, bi.matchup, bi.seed, bi.step, bi.turn, bi.phase, bi.detail)
			}
		}
		if len(rep.botIssues) > limit {
			t.Errorf("... and %d more bot sanity issues omitted", len(rep.botIssues)-limit)
		}
	} else {
		t.Logf("--- [OK] BOT AI SANITY: 0 issues ---")
	}
	t.Logf("======================================================================")
}
