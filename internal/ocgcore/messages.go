package ocgcore

import (
	"encoding/binary"
)

// LocInfo mirrors ocgcore's 10-byte serialized loc_info struct.
type LocInfo struct {
	Controller uint8  `json:"controller"`
	Location   uint32 `json:"location"`
	Sequence   uint32 `json:"sequence"`
	Position   uint32 `json:"position"`
}

// QueriedCard is the live ground-truth state of a card on the board/hand/GY/Extra.
type QueriedCard struct {
	Code        uint32   `json:"code"`
	Position    uint32   `json:"position"`
	Type        uint32   `json:"type"`
	Level       uint32   `json:"level"`
	Rank        uint32   `json:"rank"`
	Attribute   uint32   `json:"attribute"`
	Attack      int32    `json:"attack"`
	Defense     int32    `json:"defense"`
	BaseAttack  int32    `json:"base_attack"`
	BaseDefense int32    `json:"base_defense"`
	Overlays    []uint32 `json:"overlays,omitempty"`
	Counters    uint32   `json:"counters,omitempty"`
	Status      uint32   `json:"status,omitempty"`
	IsPublic    bool     `json:"is_public"`
	LScale      uint32   `json:"lscale,omitempty"`
	RScale      uint32   `json:"rscale,omitempty"`
	Link        uint32   `json:"link,omitempty"`
	LinkMarker  uint32   `json:"link_marker,omitempty"`
	Sequence    uint32   `json:"sequence"`
}

// RawMessage is a single length-delimited message emitted by OCG_DuelGetMessage.
type RawMessage struct {
	Type uint8
	Body []byte // bytes after the 1-byte msg type
}

// SplitMessages splits the length-prefixed buffer returned by OCG_DuelGetMessage.
func SplitMessages(buf []byte) []RawMessage {
	var out []RawMessage
	off := 0
	for off+4 <= len(buf) {
		size := int(binary.LittleEndian.Uint32(buf[off : off+4]))
		off += 4
		if size <= 0 || off+size > len(buf) {
			break
		}
		chunk := buf[off : off+size]
		off += size
		out = append(out, RawMessage{
			Type: chunk[0],
			Body: chunk[1:],
		})
	}
	return out
}

// ParseLocationQuery parses the TLV buffer returned by OCG_DuelQueryLocation.
// Returns a slice matching slot indices (nil entry for empty Monster/Spell-Trap zone).
func ParseLocationQuery(buf []byte) []*QueriedCard {
	if len(buf) < 4 {
		return nil
	}
	totalLen := int(binary.LittleEndian.Uint32(buf[0:4]))
	if totalLen <= 0 || 4+totalLen > len(buf) {
		totalLen = len(buf) - 4
	}
	data := buf[4 : 4+totalLen]
	off := 0
	var cards []*QueriedCard
	var seq uint32

	for off+2 <= len(data) {
		firstLen := int(binary.LittleEndian.Uint16(data[off : off+2]))
		if firstLen == 0 {
			// Empty zone slot
			off += 2
			cards = append(cards, nil)
			seq++
			continue
		}

		card := &QueriedCard{Sequence: seq}
		for off+2 <= len(data) {
			itemLen := int(binary.LittleEndian.Uint16(data[off : off+2]))
			off += 2
			if itemLen == 0 || off+itemLen > len(data) {
				break
			}
			item := data[off : off+itemLen]
			off += itemLen
			if len(item) < 4 {
				continue
			}
			flag := binary.LittleEndian.Uint32(item[0:4])
			val := item[4:]
			if flag == QueryEnd {
				break
			}
			switch flag {
			case QueryCode:
				if len(val) >= 4 {
					card.Code = binary.LittleEndian.Uint32(val)
				}
			case QueryPosition:
				if len(val) >= 4 {
					card.Position = binary.LittleEndian.Uint32(val)
				}
			case QueryType:
				if len(val) >= 4 {
					card.Type = binary.LittleEndian.Uint32(val)
				}
			case QueryLevel:
				if len(val) >= 4 {
					card.Level = binary.LittleEndian.Uint32(val)
				}
			case QueryRank:
				if len(val) >= 4 {
					card.Rank = binary.LittleEndian.Uint32(val)
				}
			case QueryAttribute:
				if len(val) >= 4 {
					card.Attribute = binary.LittleEndian.Uint32(val)
				}
			case QueryAttack:
				if len(val) >= 4 {
					card.Attack = int32(binary.LittleEndian.Uint32(val))
				}
			case QueryDefense:
				if len(val) >= 4 {
					card.Defense = int32(binary.LittleEndian.Uint32(val))
				}
			case QueryBaseAttack:
				if len(val) >= 4 {
					card.BaseAttack = int32(binary.LittleEndian.Uint32(val))
				}
			case QueryBaseDefense:
				if len(val) >= 4 {
					card.BaseDefense = int32(binary.LittleEndian.Uint32(val))
				}
			case QueryStatus:
				if len(val) >= 4 {
					card.Status = binary.LittleEndian.Uint32(val)
				}
			case QueryIsPublic:
				if len(val) >= 1 {
					card.IsPublic = val[0] != 0
				}
			case QueryLScale:
				if len(val) >= 4 {
					card.LScale = binary.LittleEndian.Uint32(val)
				}
			case QueryRScale:
				if len(val) >= 4 {
					card.RScale = binary.LittleEndian.Uint32(val)
				}
			case QueryLink:
				if len(val) >= 8 {
					card.Link = binary.LittleEndian.Uint32(val[0:4])
					card.LinkMarker = binary.LittleEndian.Uint32(val[4:8])
				}
			case QueryOverlayCard:
				if len(val) >= 4 {
					cnt := int(binary.LittleEndian.Uint32(val[0:4]))
					for i := 0; i < cnt && 4+(i+1)*4 <= len(val); i++ {
						card.Overlays = append(card.Overlays, binary.LittleEndian.Uint32(val[4+i*4:8+i*4]))
					}
				}
			case QueryCounters:
				if len(val) >= 4 {
					cnt := int(binary.LittleEndian.Uint32(val[0:4]))
					var total uint32
					for i := 0; i < cnt && 4+(i+1)*4 <= len(val); i++ {
						packed := binary.LittleEndian.Uint32(val[4+i*4 : 8+i*4])
						total += packed >> 16
					}
					card.Counters = total
				}
			}
		}
		cards = append(cards, card)
		seq++
	}
	return cards
}

// Reader is a bounds-checked little-endian binary reader for ocgcore payloads.
type Reader struct {
	b   []byte
	off int
}

func NewReader(b []byte) *Reader { return &Reader{b: b} }
func (r *Reader) Left() int      { return len(r.b) - r.off }

func (r *Reader) U8() uint8 {
	if r.off+1 > len(r.b) {
		return 0
	}
	v := r.b[r.off]
	r.off++
	return v
}

func (r *Reader) U16() uint16 {
	if r.off+2 > len(r.b) {
		return 0
	}
	v := binary.LittleEndian.Uint16(r.b[r.off : r.off+2])
	r.off += 2
	return v
}

func (r *Reader) U32() uint32 {
	if r.off+4 > len(r.b) {
		return 0
	}
	v := binary.LittleEndian.Uint32(r.b[r.off : r.off+4])
	r.off += 4
	return v
}

func (r *Reader) U64() uint64 {
	if r.off+8 > len(r.b) {
		return 0
	}
	v := binary.LittleEndian.Uint64(r.b[r.off : r.off+8])
	r.off += 8
	return v
}

func (r *Reader) LocInfo() LocInfo {
	return LocInfo{
		Controller: r.U8(),
		Location:   uint32(r.U8()),
		Sequence:   r.U32(),
		Position:   r.U32(),
	}
}

// ---------------- Response Encoders ----------------

func RespInt32(v int32) []byte {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, uint32(v))
	return b
}

// RespIdleCmd encodes a response for MSG_SELECT_IDLECMD:
// cmdType: 0=summon, 1=spsummon, 2=reposition, 3=mset, 4=sset, 5=activate, 6=toBP, 7=toEP, 8=shuffle
func RespIdleCmd(cmdType uint32, index uint32) []byte {
	return RespInt32(int32((index << 16) | (cmdType & 0xffff)))
}

// RespBattleCmd encodes a response for MSG_SELECT_BATTLECMD:
// cmdType: 0=activate, 1=attack, 2=toM2, 3=toEP
func RespBattleCmd(cmdType uint32, index uint32) []byte {
	return RespInt32(int32((index << 16) | (cmdType & 0xffff)))
}

// RespSelectCards encodes type-0 card selection: [0, count, idx0, idx1, ...]
func RespSelectCards(indices []uint32) []byte {
	b := make([]byte, 8+len(indices)*4)
	binary.LittleEndian.PutUint32(b[0:4], 0) // type 0 = uint32 index list
	binary.LittleEndian.PutUint32(b[4:8], uint32(len(indices)))
	for i, idx := range indices {
		binary.LittleEndian.PutUint32(b[8+i*4:12+i*4], idx)
	}
	return b
}

// RespSelectUnselectCard encodes a single card pick (index) or finish/cancel (-1).
func RespSelectUnselectCard(index int32) []byte {
	if index < 0 {
		return RespInt32(-1)
	}
	b := make([]byte, 8)
	binary.LittleEndian.PutUint32(b[0:4], 1)
	binary.LittleEndian.PutUint32(b[4:8], uint32(index))
	return b
}

// RespPlace encodes zone picks: repeated [player, loc, seq] triples.
func RespPlace(picks [][3]uint8) []byte {
	b := make([]byte, len(picks)*3)
	for i, p := range picks {
		b[i*3] = p[0]
		b[i*3+1] = p[1]
		b[i*3+2] = p[2]
	}
	return b
}

func RespUint64(v uint64) []byte {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint64(b, v)
	return b
}

func RespSortDefault() []byte {
	return []byte{0xff} // int8(-1)
}

func RespSortOrder(order []uint8) []byte {
	b := make([]byte, len(order))
	copy(b, order)
	return b
}

func RespCounters(counts []uint16) []byte {
	b := make([]byte, len(counts)*2)
	for i, c := range counts {
		binary.LittleEndian.PutUint16(b[i*2:i*2+2], c)
	}
	return b
}
