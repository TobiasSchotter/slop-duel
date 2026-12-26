package ocgcore

/*
#cgo CFLAGS: -I${SRCDIR}/../../third_party/ocgcore
#cgo LDFLAGS: ${SRCDIR}/../../build/ocgcore/libocgcore.a -lstdc++ -lm
#include <stdlib.h>
#include <stdint.h>
#include "ocgapi.h"

extern void goOCGCardReader(void* payload, uint32_t code, OCG_CardData* data);
extern void goOCGCardReaderDone(void* payload, OCG_CardData* data);
extern int goOCGScriptReader(void* payload, OCG_Duel duel, char* name);
extern void goOCGLogHandler(void* payload, char* msg, int logType);

static int c_script_reader(void* payload, OCG_Duel duel, const char* name) {
	return goOCGScriptReader(payload, duel, (char*)name);
}

static void c_log_handler(void* payload, const char* msg, int logType) {
	goOCGLogHandler(payload, (char*)msg, logType);
}

static int bridge_create_duel(
	OCG_Duel* out,
	uint64_t s0, uint64_t s1, uint64_t s2, uint64_t s3,
	uint64_t flags,
	uint32_t lp0, uint32_t draw0, uint32_t perTurn0,
	uint32_t lp1, uint32_t draw1, uint32_t perTurn1,
	uintptr_t handle
) {
	OCG_DuelOptions opts;
	opts.seed[0] = s0;
	opts.seed[1] = s1;
	opts.seed[2] = s2;
	opts.seed[3] = s3;
	opts.flags = flags;
	opts.team1.startingLP = lp0;
	opts.team1.startingDrawCount = draw0;
	opts.team1.drawCountPerTurn = perTurn0;
	opts.team2.startingLP = lp1;
	opts.team2.startingDrawCount = draw1;
	opts.team2.drawCountPerTurn = perTurn1;
	opts.cardReader = goOCGCardReader;
	opts.payload1 = (void*)handle;
	opts.scriptReader = c_script_reader;
	opts.payload2 = (void*)handle;
	opts.logHandler = c_log_handler;
	opts.payload3 = (void*)handle;
	opts.cardReaderDone = goOCGCardReaderDone;
	opts.payload4 = (void*)handle;
	opts.enableUnsafeLibraries = 0;
	return OCG_CreateDuel(out, &opts);
}

static uint16_t* alloc_setcodes(int count) {
	return (uint16_t*)calloc((size_t)(count + 1), sizeof(uint16_t));
}

static void set_setcode_at(uint16_t* ptr, int idx, uint16_t val) {
	ptr[idx] = val;
}

static void free_setcodes(uint16_t* ptr) {
	if (ptr != NULL) free(ptr);
}
*/
import "C"

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/TobiasSchotter/slop-duel/internal/catalog"
)

var (
	nextHandleID uint64
	duelRegistry sync.Map // map[uintptr]*Duel
)

// DuelConfig configures a new ocgcore duel instance.
type DuelConfig struct {
	Seed       [4]uint64
	Flags      uint64
	StartingLP uint32
	StartDraw  uint32
	DrawPerTrn uint32
	ScriptsDir string
}

// Duel wraps a live native C++ OCG_Duel handle.
type Duel struct {
	mu         sync.Mutex
	handleID   uintptr
	ptr        C.OCG_Duel
	cat        *catalog.Catalog
	scriptsDir string
	closed     bool
	Logs       []string
}

func Version() (int, int) {
	var maj, min C.int
	C.OCG_GetVersion(&maj, &min)
	return int(maj), int(min)
}

func NewDuel(cat *catalog.Catalog, cfg DuelConfig) (*Duel, error) {
	if cfg.StartingLP == 0 {
		cfg.StartingLP = 8000
	}
	if cfg.StartDraw == 0 {
		cfg.StartDraw = 5
	}
	if cfg.DrawPerTrn == 0 {
		cfg.DrawPerTrn = 1
	}
	if cfg.Flags == 0 {
		cfg.Flags = DuelModeMR5
	}
	if cfg.Seed == ([4]uint64{}) {
		cfg.Seed = [4]uint64{0x9e3779b97f4a7c15, 0xbf58476d1ce4e5b9, 0x94d049bb133111eb, 0x123456789abcdef0}
	}

	hid := uintptr(atomic.AddUint64(&nextHandleID, 1))
	d := &Duel{
		handleID:   hid,
		cat:        cat,
		scriptsDir: cfg.ScriptsDir,
	}
	duelRegistry.Store(hid, d)

	var ptr C.OCG_Duel
	status := int(C.bridge_create_duel(
		&ptr,
		C.uint64_t(cfg.Seed[0]), C.uint64_t(cfg.Seed[1]), C.uint64_t(cfg.Seed[2]), C.uint64_t(cfg.Seed[3]),
		C.uint64_t(cfg.Flags),
		C.uint32_t(cfg.StartingLP), C.uint32_t(cfg.StartDraw), C.uint32_t(cfg.DrawPerTrn),
		C.uint32_t(cfg.StartingLP), C.uint32_t(cfg.StartDraw), C.uint32_t(cfg.DrawPerTrn),
		C.uintptr_t(hid),
	))
	if status != 0 {
		duelRegistry.Delete(hid)
		return nil, fmt.Errorf("OCG_CreateDuel failed with status %d", status)
	}
	d.ptr = ptr

	// Preload core Project Ignis Lua utility scripts required by all card scripts
	for _, coreScript := range []string{"constant.lua", "utility.lua"} {
		if err := d.LoadScriptFile(coreScript); err != nil {
			d.Destroy()
			return nil, fmt.Errorf("preload %s: %w", coreScript, err)
		}
	}

	return d, nil
}

func (d *Duel) Destroy() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return
	}
	d.closed = true
	if d.ptr != nil {
		C.OCG_DestroyDuel(d.ptr)
		d.ptr = nil
	}
	duelRegistry.Delete(d.handleID)
}

func (d *Duel) findScriptPath(name string) (string, bool) {
	clean := filepath.Base(name)
	candidates := []string{
		filepath.Join(d.scriptsDir, name),
		filepath.Join(d.scriptsDir, clean),
		filepath.Join(d.scriptsDir, "official", clean),
		filepath.Join(d.scriptsDir, "pre-release", clean),
		filepath.Join(d.scriptsDir, "unofficial", clean),
		filepath.Join(d.scriptsDir, "pre-errata", clean),
		filepath.Join(d.scriptsDir, "goat", clean),
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, true
		}
	}
	return "", false
}

func (d *Duel) LoadScriptFile(name string) error {
	p, ok := d.findScriptPath(name)
	if !ok {
		return fmt.Errorf("script not found: %s", name)
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	var cBuf *C.char
	if len(raw) > 0 {
		cBuf = (*C.char)(unsafe.Pointer(&raw[0]))
	}
	okInt := C.OCG_LoadScript(d.ptr, cBuf, C.uint32_t(len(raw)), cName)
	if okInt == 0 {
		return fmt.Errorf("OCG_LoadScript failed for %s", name)
	}
	return nil
}

// AddCard places a card into a player's deck/extra deck before Start().
func (d *Duel) AddCard(team uint8, code uint32, loc uint32, seq uint32, pos uint32) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return
	}
	info := C.OCG_NewCardInfo{
		team:    C.uint8_t(team),
		duelist: C.uint8_t(0),
		code:    C.uint32_t(code),
		con:     C.uint8_t(team),
		loc:     C.uint32_t(loc),
		seq:     C.uint32_t(seq),
		pos:     C.uint32_t(pos),
	}
	C.OCG_DuelNewCard(d.ptr, &info)
}

func (d *Duel) Start() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return
	}
	C.OCG_StartDuel(d.ptr)
}

// Process advances the duel engine until it ends, awaits input, or yields.
func (d *Duel) Process() (status int, rawMessages []byte) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return StatusEnd, nil
	}
	status = int(C.OCG_DuelProcess(d.ptr))
	var length C.uint32_t
	bufPtr := C.OCG_DuelGetMessage(d.ptr, &length)
	if length > 0 && bufPtr != nil {
		rawMessages = C.GoBytes(bufPtr, C.int(length))
	}
	return status, rawMessages
}

// ProcessUntilWait advances the duel engine while StatusContinue, returning all messages until Awaiting or End.
func (d *Duel) ProcessUntilWait() (int, []RawMessage) {
	var all []RawMessage
	for i := 0; i < 500; i++ {
		st, raw := d.Process()
		if len(raw) > 0 {
			all = append(all, SplitMessages(raw)...)
		}
		if st != StatusContinue {
			return st, all
		}
	}
	return StatusAwaiting, all
}

func (d *Duel) SetResponse(resp []byte) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return
	}
	var ptr unsafe.Pointer
	if len(resp) > 0 {
		ptr = unsafe.Pointer(&resp[0])
	}
	C.OCG_DuelSetResponse(d.ptr, ptr, C.uint32_t(len(resp)))
}

func (d *Duel) QueryCount(team uint8, loc uint32) uint32 {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return 0
	}
	return uint32(C.OCG_DuelQueryCount(d.ptr, C.uint8_t(team), C.uint32_t(loc)))
}

func (d *Duel) QueryLocationRaw(team uint8, loc uint32, flags uint32) []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil
	}
	q := C.OCG_QueryInfo{
		flags: C.uint32_t(flags),
		con:   C.uint8_t(team),
		loc:   C.uint32_t(loc),
	}
	var length C.uint32_t
	bufPtr := C.OCG_DuelQueryLocation(d.ptr, &length, &q)
	if length == 0 || bufPtr == nil {
		return nil
	}
	return C.GoBytes(bufPtr, C.int(length))
}

//export goOCGCardReader
func goOCGCardReader(payload unsafe.Pointer, code C.uint32_t, data *C.OCG_CardData) {
	v, ok := duelRegistry.Load(uintptr(payload))
	if !ok {
		return
	}
	d := v.(*Duel)
	meta, found := d.cat.Get(uint32(code))
	if !found {
		data.code = 0
		return
	}
	data.code = C.uint32_t(meta.ID)
	data.alias = C.uint32_t(meta.Alias)
	data._type = C.uint32_t(meta.Type)
	data.level = C.uint32_t(meta.Level)
	data.attribute = C.uint32_t(meta.Attribute)
	data.race = C.uint64_t(meta.Race)
	data.attack = C.int32_t(meta.ATK)
	data.defense = C.int32_t(meta.DEF)
	data.lscale = C.uint32_t(meta.LScale)
	data.rscale = C.uint32_t(meta.RScale)
	data.link_marker = C.uint32_t(meta.LinkMarker)

	if len(meta.Setcodes) > 0 {
		ptr := C.alloc_setcodes(C.int(len(meta.Setcodes)))
		for i, sc := range meta.Setcodes {
			C.set_setcode_at(ptr, C.int(i), C.uint16_t(sc))
		}
		data.setcodes = ptr
	} else {
		data.setcodes = nil
	}
}

//export goOCGCardReaderDone
func goOCGCardReaderDone(payload unsafe.Pointer, data *C.OCG_CardData) {
	if data != nil && data.setcodes != nil {
		C.free_setcodes(data.setcodes)
		data.setcodes = nil
	}
}

//export goOCGScriptReader
func goOCGScriptReader(payload unsafe.Pointer, duel C.OCG_Duel, name *C.char) C.int {
	v, ok := duelRegistry.Load(uintptr(payload))
	if !ok {
		return 0
	}
	d := v.(*Duel)
	scriptName := C.GoString(name)
	p, found := d.findScriptPath(scriptName)
	if !found {
		return 0
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return 0
	}
	var cBuf *C.char
	if len(raw) > 0 {
		cBuf = (*C.char)(unsafe.Pointer(&raw[0]))
	}
	return C.OCG_LoadScript(duel, cBuf, C.uint32_t(len(raw)), name)
}

//export goOCGLogHandler
func goOCGLogHandler(payload unsafe.Pointer, msg *C.char, logType C.int) {
	text := C.GoString(msg)
	if v, ok := duelRegistry.Load(uintptr(payload)); ok {
		d := v.(*Duel)
		if len(d.Logs) < 200 {
			d.Logs = append(d.Logs, text)
		}
	}
	if int(logType) == 0 {
		log.Printf("[ocgcore ERROR] %s", text)
	}
}
