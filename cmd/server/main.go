package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/TobiasSchotter/slop-duel/internal/ai"
	"github.com/TobiasSchotter/slop-duel/internal/catalog"
	"github.com/TobiasSchotter/slop-duel/internal/coach"
	"github.com/TobiasSchotter/slop-duel/internal/decks"
	"github.com/TobiasSchotter/slop-duel/internal/duel"
)

type Server struct {
	cat        *catalog.Catalog
	decks      *decks.Store
	coach      *coach.Coach
	passcode   string
	webDir     string
	scriptsDir string
	upgrader   websocket.Upgrader
}

func main() {
	port := envOr("PORT", "8002")
	dbPath := envOr("CARDS_DB_PATH", "data/cards_i18n.db")
	artDir := envOr("ART_CACHE_DIR", "data/art")
	userDB := envOr("USER_DB_PATH", "data/user_decks.db")
	webDir := envOr("WEB_DIST_DIR", "web/dist")
	scriptsDir := envOr("SCRIPTS_DIR", "data/scripts")
	passcode := os.Getenv("SITE_PASSCODE")

	log.Printf("slop-duel: loading card catalog from %s ...", dbPath)
	cat, err := catalog.Open(dbPath, artDir)
	if err != nil {
		log.Fatalf("catalog open failed: %v", err)
	}
	defer cat.Close()
	log.Printf("slop-duel: loaded %d cards into memory", cat.Count())

	deckStore, err := decks.OpenStore(userDB)
	if err != nil {
		log.Fatalf("deck store open failed: %v", err)
	}
	defer deckStore.Close()

	srv := &Server{
		cat:        cat,
		decks:      deckStore,
		coach:      coach.NewFromEnv(cat),
		passcode:   passcode,
		webDir:     webDir,
		scriptsDir: scriptsDir,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", srv.handleHealth)
	mux.HandleFunc("GET /unlock", srv.handleUnlockPage)
	mux.HandleFunc("POST /unlock", srv.handleUnlockPost)

	// API routes (protected when SITE_PASSCODE is set)
	mux.HandleFunc("GET /api/cards/search", srv.auth(srv.handleCardSearch))
	mux.HandleFunc("POST /api/cards/batch", srv.auth(srv.handleCardBatch))
	mux.HandleFunc("POST /api/cards/declarable", srv.auth(srv.handleCardDeclarable))
	mux.HandleFunc("GET /api/cards/{id}", srv.auth(srv.handleCardGet))
	mux.HandleFunc("GET /api/cards/{id}/art", srv.auth(srv.handleCardArt))
	mux.HandleFunc("GET /api/archetypes", srv.auth(srv.handleArchetypes))
	mux.HandleFunc("GET /api/decks", srv.auth(srv.handleDeckList))
	mux.HandleFunc("POST /api/decks", srv.auth(srv.handleDeckSave))
	mux.HandleFunc("DELETE /api/decks/{id}", srv.auth(srv.handleDeckDelete))
	mux.HandleFunc("POST /api/decks/import-ydk", srv.auth(srv.handleDeckImportYDK))
	mux.HandleFunc("GET /api/decks/{id}/ydk", srv.auth(srv.handleDeckExportYDK))
	mux.HandleFunc("POST /api/coach/explain", srv.auth(srv.handleCoachExplain))
	mux.HandleFunc("POST /api/coach/card-tldr", srv.auth(srv.handleCoachCardTLDR))
	mux.HandleFunc("GET /api/duel/ws", srv.auth(srv.handleDuelWS))

	// Static SPA frontend
	mux.HandleFunc("/", srv.auth(srv.handleStatic))

	addr := "0.0.0.0:" + port
	if envOr("BIND_HOST", "") != "" {
		addr = os.Getenv("BIND_HOST") + ":" + port
	}
	log.Printf("slop-duel listening on http://%s (passcode=%v, coach=%v)", addr, passcode != "", srv.coach.Enabled())
	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           withSecurityHeaders(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}
	if err := httpSrv.ListenAndServe(); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

// ---------------- Optional Passcode Gate (/unlock) ----------------

func (s *Server) cookieToken() string {
	mac := hmac.New(sha256.New, []byte(s.passcode))
	mac.Write([]byte("slop-duel-unlock-v1"))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Server) isAuthed(r *http.Request) bool {
	if s.passcode == "" {
		return true
	}
	c, err := r.Cookie("slop_duel_auth")
	if err != nil {
		return false
	}
	return hmac.Equal([]byte(c.Value), []byte(s.cookieToken()))
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.isAuthed(r) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			http.Redirect(w, r, "/unlock", http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}

func (s *Server) handleUnlockPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	errMsg := ""
	if r.URL.Query().Get("err") == "1" {
		errMsg = `<p style="color:#f87171;margin-bottom:12px;">Falscher Zugangscode / Invalid passcode</p>`
	}
	fmt.Fprintf(w, `<!doctype html><html lang="de"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex,nofollow"><title>Slop-Duel — Unlock</title>
<style>body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#0b1020;color:#e5e7eb;font-family:system-ui,sans-serif;}
form{background:#131b31;border:1px solid #2a3759;padding:28px;border-radius:16px;width:min(360px,90vw);box-shadow:0 20px 50px rgba(0,0,0,.45);}
h1{margin:0 0 8px;font-size:22px;color:#fbbf24;}p{margin:0 0 16px;color:#94a3b8;font-size:14px;}
input{width:100%%;box-sizing:border-box;padding:12px;border-radius:10px;border:1px solid #334155;background:#0b1020;color:#fff;font-size:16px;margin-bottom:12px;}
button{width:100%%;padding:12px;border-radius:10px;border:0;background:linear-gradient(135deg,#f59e0b,#d97706);color:#0b1020;font-weight:700;font-size:15px;cursor:pointer;}
</style></head><body><form method="POST" action="/unlock"><h1>SLOP-DUEL</h1><p>Privater Yu-Gi-Oh! Simulator — Zugangscode eingeben</p>%s<input name="passcode" type="password" placeholder="Passcode" autofocus required><button type="submit">Freischalten</button></form></body></html>`, errMsg)
}

func (s *Server) handleUnlockPost(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	if hmac.Equal([]byte(r.FormValue("passcode")), []byte(s.passcode)) {
		http.SetCookie(w, &http.Cookie{
			Name:     "slop_duel_auth",
			Value:    s.cookieToken(),
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   86400 * 30,
		})
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/unlock?err=1", http.StatusSeeOther)
}

// ---------------- REST Handlers ----------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"cards":         s.cat.Count(),
		"coach_enabled": s.coach.Enabled(),
	})
}

func (s *Server) handleCardSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	lvl, _ := strconv.Atoi(q.Get("level"))
	minAtk, _ := strconv.Atoi(q.Get("min_atk"))
	maxAtk, _ := strconv.Atoi(q.Get("max_atk"))
	attr, _ := strconv.ParseUint(q.Get("attribute"), 10, 32)
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))

	res, err := s.cat.Search(catalog.SearchParams{
		Query:     q.Get("q"),
		Category:  q.Get("category"),
		Subtype:   q.Get("subtype"),
		Archetype: q.Get("archetype"),
		Attribute: uint32(attr),
		Level:     lvl,
		MinATK:    minAtk,
		MaxATK:    maxAtk,
		Limit:     limit,
		Offset:    offset,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleCardBatch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []uint32 `json:"ids"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cards": s.cat.GetBatch(req.IDs)})
}

func (s *Server) handleCardDeclarable(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Query     string   `json:"q"`
		Opcodes   []string `json:"opcodes"`
		Preferred []uint32 `json:"preferred"`
		Limit     int      `json:"limit"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ops := make([]uint64, 0, len(req.Opcodes))
	for _, sOp := range req.Opcodes {
		if v, err := strconv.ParseUint(sOp, 0, 64); err == nil {
			ops = append(ops, v)
		}
	}
	cards := s.cat.FindDeclarableCards(req.Query, ops, req.Preferred, req.Limit)
	writeJSON(w, http.StatusOK, map[string]any{"cards": cards})
}

func (s *Server) handleCardGet(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 32)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid card id"})
		return
	}
	c, ok := s.cat.Get(uint32(id))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "card not found"})
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleCardArt(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 32)
	if err != nil || id == 0 {
		http.NotFound(w, r)
		return
	}
	variant := r.URL.Query().Get("size")
	if variant == "" {
		variant = "small"
	}
	path, err := s.cat.EnsureArt(uint32(id), variant)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFile(w, r, path)
}

func (s *Server) handleArchetypes(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"archetypes": s.cat.ListArchetypes()})
}

func (s *Server) handleDeckList(w http.ResponseWriter, r *http.Request) {
	list, err := s.decks.ListAll()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"decks": list})
}

func (s *Server) handleDeckSave(w http.ResponseWriter, r *http.Request) {
	var d decks.Deck
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&d); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	name := strings.TrimSpace(d.NameDE)
	if name == "" {
		name = strings.TrimSpace(d.NameEN)
	}
	if name == "" {
		name = "Mein Deck"
	}
	desc := strings.TrimSpace(d.DescDE)
	if desc == "" {
		desc = strings.TrimSpace(d.DescEN)
	}
	saved, err := s.decks.SaveCustom(d.ID, name, desc, d.Main, d.Extra, d.Side)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeckDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !s.decks.DeleteCustom(id) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "deck not found or read-only"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDeckImportYDK(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
		YDK  string `json:"ydk"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	mainD, extraD, sideD := decks.ParseYDK(req.YDK)
	if len(mainD) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no valid card IDs found in .ydk"})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "Importiertes Deck"
	}
	saved, err := s.decks.SaveCustom("", name, "Aus .ydk-Datei importiertes Deck.", mainD, extraD, sideD)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeckExportYDK(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	d, ok := s.decks.Get(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.ydk"`, d.ID))
	_, _ = w.Write([]byte(decks.FormatYDK(d)))
}

func (s *Server) handleCoachExplain(w http.ResponseWriter, r *http.Request) {
	var req coach.Request
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	resp, err := s.coach.Explain(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleCoachCardTLDR(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CardID uint32 `json:"card_id"`
		Lang   string `json:"lang"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil || req.CardID == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid card_id"})
		return
	}
	resp, err := s.coach.ExplainCard(r.Context(), req.CardID, req.Lang)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// ---------------- WebSocket Duel Handler ----------------

type wsClientMsg struct {
	Type         string              `json:"type"` // start, resume, action, undo, settings, step, surrender
	PlayerDeckID string              `json:"player_deck_id,omitempty"`
	BotDeckID    string              `json:"bot_deck_id,omitempty"`
	Format       string              `json:"format,omitempty"`
	Difficulty   string              `json:"difficulty,omitempty"`
	Speed        string              `json:"speed,omitempty"`
	ChainMode    string              `json:"chain_mode,omitempty"`
	Paused       *bool               `json:"paused,omitempty"`
	Action       *duel.ActionRequest `json:"action,omitempty"`
	Resume       *duel.ResumeState   `json:"resume,omitempty"`
}

func (s *Server) handleDuelWS(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	var writeMu sync.Mutex
	sendJSON := func(v any) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return conn.WriteJSON(v)
	}
	sendState := func(st duel.BoardState) {
		_ = sendJSON(map[string]any{"type": "state", "state": st})
	}
	sendErr := func(msg string) {
		_ = sendJSON(map[string]any{"type": "error", "error": msg})
	}

	// WebSocket Ping/Pong keepalive every 25s so idle duels never time out over SSH/proxies
	_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		return nil
	})
	pingDone := make(chan struct{})
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-pingDone:
				return
			case <-ticker.C:
				writeMu.Lock()
				_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				err := conn.WriteMessage(websocket.PingMessage, nil)
				writeMu.Unlock()
				if err != nil {
					return
				}
			}
		}
	}()
	defer close(pingDone)

	var sess *duel.Session
	var botCancel chan struct{}

	stopBotLoop := func() {
		if botCancel != nil {
			close(botCancel)
			botCancel = nil
		}
	}

	startBotLoop := func(current *duel.Session) {
		stopBotLoop()
		ch := make(chan struct{})
		botCancel = ch
		go func() {
			for {
				if current == nil || !current.NeedsBotStep() {
					return
				}
				if current.Paused() {
					return
				}
				delay := 650 * time.Millisecond
				switch current.Speed() {
				case "slow":
					delay = 1400 * time.Millisecond
				case "fast":
					delay = 140 * time.Millisecond
				}
				select {
				case <-ch:
					return
				case <-time.After(delay):
				}
				st, acted := current.StepBot()
				if !acted {
					return
				}
				sendState(st)
				if st.Winner != nil {
					return
				}
			}
		}()
	}

	defer func() {
		stopBotLoop()
		if sess != nil {
			sess.Close()
		}
	}()

	for {
		var msg wsClientMsg
		if err := conn.ReadJSON(&msg); err != nil {
			return
		}

		switch msg.Type {
		case "start":
			stopBotLoop()
			if sess != nil {
				sess.Close()
				sess = nil
			}
			pDeck, ok := s.decks.Get(msg.PlayerDeckID)
			if !ok {
				pDeck = decks.CuratedDecks()[0]
			}
			bDeck, ok := s.decks.Get(msg.BotDeckID)
			if !ok {
				bDeck = decks.CuratedDecks()[1]
			}
			seed := uint64(time.Now().UnixNano()) ^ rand.Uint64()
			bot := ai.New(s.cat, msg.Difficulty, seed)
			newSess, err := duel.NewSession(s.cat, bot, duel.Config{
				PlayerDeckMain:  pDeck.Main,
				PlayerDeckExtra: pDeck.Extra,
				BotDeckMain:     bDeck.Main,
				BotDeckExtra:    bDeck.Extra,
				Format:          msg.Format,
				Difficulty:      msg.Difficulty,
				Speed:           msg.Speed,
				ChainMode:       msg.ChainMode,
				Seed:            seed,
				ScriptsDir:      s.scriptsDir,
			})
			if err != nil {
				sendErr("Duell-Start fehlgeschlagen: " + err.Error())
				continue
			}
			sess = newSess
			st := sess.PumpToNextStop()
			sendState(st)
			if sess.NeedsBotStep() {
				startBotLoop(sess)
			}

		case "resume":
			if msg.Resume == nil || msg.Resume.Seed == 0 {
				sendErr("Ungültiger Wiederherstellungs-Status")
				continue
			}
			stopBotLoop()
			if sess != nil {
				sess.Close()
				sess = nil
			}
			pDeck, ok := s.decks.Get(msg.PlayerDeckID)
			if !ok {
				pDeck = decks.CuratedDecks()[0]
			}
			bDeck, ok := s.decks.Get(msg.BotDeckID)
			if !ok {
				bDeck = decks.CuratedDecks()[1]
			}
			bot := ai.New(s.cat, msg.Resume.Difficulty, msg.Resume.Seed)
			newSess, err := duel.NewSession(s.cat, bot, duel.Config{
				PlayerDeckMain:  pDeck.Main,
				PlayerDeckExtra: pDeck.Extra,
				BotDeckMain:     bDeck.Main,
				BotDeckExtra:    bDeck.Extra,
				Format:          msg.Resume.Format,
				Difficulty:      msg.Resume.Difficulty,
				Speed:           msg.Resume.Speed,
				ChainMode:       msg.Resume.ChainMode,
				Seed:            msg.Resume.Seed,
				ScriptsDir:      s.scriptsDir,
			})
			if err != nil {
				sendErr("Duell-Wiederherstellung fehlgeschlagen: " + err.Error())
				continue
			}
			sess = newSess
			st := sess.Restore(msg.Resume.Steps, msg.Resume.Checkpoints)
			sendState(st)
			if sess.NeedsBotStep() {
				startBotLoop(sess)
			}

		case "action":
			if sess == nil || msg.Action == nil {
				continue
			}
			stopBotLoop()
			st, err := sess.SubmitHumanAction(*msg.Action)
			if err != nil {
				sendErr(err.Error())
				continue
			}
			sendState(st)
			if sess.NeedsBotStep() {
				startBotLoop(sess)
			}

		case "undo":
			if sess == nil {
				continue
			}
			stopBotLoop()
			st, err := sess.Undo()
			if err != nil {
				sendErr(err.Error())
				continue
			}
			sendState(st)
			if sess.NeedsBotStep() {
				startBotLoop(sess)
			}

		case "settings":
			if sess == nil {
				continue
			}
			var sp, df, cm *string
			if msg.Speed != "" {
				v := msg.Speed
				sp = &v
			}
			if msg.Difficulty != "" {
				v := msg.Difficulty
				df = &v
			}
			if msg.ChainMode != "" {
				v := msg.ChainMode
				cm = &v
			}
			sess.UpdateSettings(sp, df, cm, msg.Paused)
			sendState(sess.Snapshot())
			if !sess.Paused() && sess.NeedsBotStep() {
				startBotLoop(sess)
			}

		case "step":
			if sess == nil {
				continue
			}
			stopBotLoop()
			if sess.NeedsBotStep() {
				st, _ := sess.StepBot()
				sendState(st)
			}

		case "surrender":
			if sess == nil {
				continue
			}
			stopBotLoop()
			sendState(sess.Surrender())
		}
	}
}

// ---------------- Static PWA Frontend ----------------

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if _, err := os.Stat(s.webDir); err != nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("slop-duel API running. Build frontend with: cd web && npm run build\n"))
		return
	}
	clean := filepath.Clean(r.URL.Path)
	if clean == "/" {
		clean = "/index.html"
	}
	target := filepath.Join(s.webDir, clean)
	if info, err := os.Stat(target); err == nil && !info.IsDir() {
		http.ServeFile(w, r, target)
		return
	}
	http.ServeFile(w, r, filepath.Join(s.webDir, "index.html"))
}
