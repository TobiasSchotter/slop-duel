package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/TobiasSchotter/slop-duel/internal/accounts"
	"github.com/TobiasSchotter/slop-duel/internal/ai"
	"github.com/TobiasSchotter/slop-duel/internal/catalog"
	"github.com/TobiasSchotter/slop-duel/internal/coach"
	"github.com/TobiasSchotter/slop-duel/internal/decks"
	"github.com/TobiasSchotter/slop-duel/internal/duel"
	"github.com/TobiasSchotter/slop-duel/internal/pvp"
)

type Server struct {
	cat                 *catalog.Catalog
	decks               *decks.Store
	accounts            *accounts.Store
	coach               *coach.Coach
	pvp                 *pvp.Manager
	passcode            string
	webDir              string
	scriptsDir          string
	googleClientID      string
	googleClientSecret  string
	googleAllowedEmails map[string]struct{}
	publicBaseURL       string
	googleAuthURL       string
	googleTokenURL      string
	googleUserinfoURL   string
	oauthHTTPClient     *http.Client
	loginLimiter        *ipRateLimiter
	unlockLimiter       *ipRateLimiter
	registerLimiter     *ipRateLimiter
	coachLimiter        *ipRateLimiter
	upgrader            websocket.Upgrader
}

func main() {
	port := envOr("PORT", "8002")
	dbPath := envOr("CARDS_DB_PATH", "data/cards_i18n.db")
	artDir := envOr("ART_CACHE_DIR", "data/art")
	userDB := envOr("USER_DB_PATH", "data/user_decks.db")
	usersDB := envOr("USERS_DB_PATH", "data/users.db")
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

	acctStore, err := accounts.Open(usersDB)
	if err != nil {
		log.Fatalf("accounts store open failed: %v", err)
	}
	defer acctStore.Close()

	pvpMgr := pvp.NewManager(cat, deckStore, scriptsDir, passcode)
	defer pvpMgr.Close()

	srv := &Server{
		cat:                 cat,
		decks:               deckStore,
		accounts:            acctStore,
		coach:               coach.NewFromEnv(cat),
		pvp:                 pvpMgr,
		passcode:            passcode,
		webDir:              webDir,
		scriptsDir:          scriptsDir,
		googleClientID:      strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID")),
		googleClientSecret:  strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_SECRET")),
		googleAllowedEmails: parseAllowedEmails(os.Getenv("GOOGLE_ALLOWED_EMAILS")),
		publicBaseURL:       strings.TrimSpace(os.Getenv("PUBLIC_BASE_URL")),
		loginLimiter:        newIPRateLimiter(10, 5*time.Minute),
		unlockLimiter:       newIPRateLimiter(10, 5*time.Minute),
		registerLimiter:     newIPRateLimiter(10, 10*time.Minute),
		coachLimiter:        newIPRateLimiter(20, 10*time.Minute),
	}
	srv.upgrader = websocket.Upgrader{
		CheckOrigin: srv.checkWSOrigin,
	}
	pvpMgr.OnMatchComplete = srv.recordPvPMatchComplete

	prewarmCtx, prewarmCancel := context.WithCancel(context.Background())
	defer prewarmCancel()
	go func() {
		var allIDs []uint32
		var coverIDs []uint32
		seenAll := make(map[uint32]struct{}, 512)
		seenCover := make(map[uint32]struct{}, 32)
		for _, d := range decks.CuratedDecks() {
			if d.CoverCardID != 0 {
				if _, ok := seenCover[d.CoverCardID]; !ok {
					seenCover[d.CoverCardID] = struct{}{}
					coverIDs = append(coverIDs, d.CoverCardID)
				}
				if _, ok := seenAll[d.CoverCardID]; !ok {
					seenAll[d.CoverCardID] = struct{}{}
					allIDs = append(allIDs, d.CoverCardID)
				}
			}
			for _, list := range [][]uint32{d.Main, d.Extra, d.Side} {
				for _, id := range list {
					if id == 0 {
						continue
					}
					if _, ok := seenAll[id]; !ok {
						seenAll[id] = struct{}{}
						allIDs = append(allIDs, id)
					}
				}
			}
		}
		cat.PrewarmArtVariant(prewarmCtx, "cropped", coverIDs)
		cat.PrewarmArt(prewarmCtx, allIDs)
	}()

	addr := "0.0.0.0:" + port
	if envOr("BIND_HOST", "") != "" {
		addr = os.Getenv("BIND_HOST") + ":" + port
	}
	log.Printf("slop-duel listening on http://%s (passcode=%v, coach=%v, google_oauth=%v)",
		addr, passcode != "", srv.coach.Enabled(), srv.googleEnabled())
	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           srv.routes(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	if err := httpSrv.ListenAndServe(); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func (srv *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", srv.handleHealth)
	mux.HandleFunc("GET /unlock", srv.handleUnlockPage)
	mux.HandleFunc("POST /unlock", srv.handleUnlockPost)

	// Read-only catalog & deck endpoints (main auth OR room-scoped PvP guest cookie)
	mux.HandleFunc("GET /api/cards/search", srv.authOrGuest(srv.handleCardSearch))
	mux.HandleFunc("POST /api/cards/batch", srv.authOrGuest(srv.handleCardBatch))
	mux.HandleFunc("POST /api/cards/declarable", srv.authOrGuest(srv.handleCardDeclarable))
	mux.HandleFunc("GET /api/cards/{id}", srv.authOrGuest(srv.handleCardGet))
	mux.HandleFunc("GET /api/cards/{id}/art", srv.authOrGuest(srv.handleCardArt))
	mux.HandleFunc("GET /api/archetypes", srv.authOrGuest(srv.handleArchetypes))
	mux.HandleFunc("GET /api/decks", srv.authOrGuest(srv.handleDeckList))
	mux.HandleFunc("GET /api/decks/{id}/ydk", srv.authOrGuest(srv.handleDeckExportYDK))

	// Deck mutations & solo Bot duel (strictly main auth only — blocked for guests!)
	mux.HandleFunc("POST /api/decks", srv.auth(srv.handleDeckSave))
	mux.HandleFunc("DELETE /api/decks/{id}", srv.auth(srv.handleDeckDelete))
	mux.HandleFunc("POST /api/decks/import-ydk", srv.auth(srv.handleDeckImportYDK))
	mux.HandleFunc("GET /api/duel/ws", srv.auth(srv.handleDuelWS))

	// AI Coach (main auth OR PvP guest in a room with allow_coach=true)
	mux.HandleFunc("POST /api/coach/explain", srv.authCoach(srv.handleCoachExplain))
	mux.HandleFunc("POST /api/coach/card-tldr", srv.authCoach(srv.handleCoachCardTLDR))

	// Optional User Accounts & Google OAuth 2.0
	mux.HandleFunc("GET /api/auth/me", srv.authOrGuest(srv.handleAuthMe))
	mux.HandleFunc("DELETE /api/auth/me", srv.handleAuthDeleteMe)
	mux.HandleFunc("POST /api/auth/register", srv.handleAuthRegister)
	mux.HandleFunc("POST /api/auth/login", srv.handleAuthLogin)
	mux.HandleFunc("POST /api/auth/logout", srv.handleAuthLogout)
	mux.HandleFunc("GET /api/auth/google/start", srv.handleGoogleStart)
	mux.HandleFunc("GET /api/auth/google/callback", srv.handleGoogleCallback)

	// Match History, User Stats, Favorites & Leaderboard
	mux.HandleFunc("GET /api/stats/me", srv.handleStatsMe)
	mux.HandleFunc("PUT /api/stats/favorites", srv.handleStatsFavoritesPut)
	mux.HandleFunc("GET /api/stats/leaderboard", srv.authOrGuest(srv.handleStatsLeaderboard))

	// PvP Multiplayer routes
	mux.HandleFunc("POST /api/pvp/rooms", srv.auth(srv.handlePvPCreateRoom))
	mux.HandleFunc("GET /api/pvp/rooms/{code}", srv.handlePvPGetRoom)
	mux.HandleFunc("POST /api/pvp/rooms/{code}/join", srv.handlePvPJoinRoom)
	mux.HandleFunc("GET /api/pvp/ws", srv.handlePvPWS)

	// Static SPA frontend (accepts main auth, valid guest cookie, or valid ?room=CODE&invite=TOKEN)
	mux.HandleFunc("/", srv.authStatic(srv.handleStatic))

	return withSecurityHeaders(mux)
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
	if s.hasPasscodeCookie(r) {
		return true
	}
	if s.currentUser(r) != nil {
		return true
	}
	return false
}

func (s *Server) guestRoomCode(r *http.Request) (string, bool) {
	if s.pvp == nil {
		return "", false
	}
	c, err := r.Cookie("slop_duel_guest")
	if err != nil || c.Value == "" {
		return "", false
	}
	return s.pvp.ValidateGuestCookie(c.Value)
}

func (s *Server) checkWSOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	if pub := strings.TrimSpace(s.publicBaseURL); pub != "" {
		if pu, err := url.Parse(pub); err == nil && pu.Host != "" && strings.EqualFold(u.Host, pu.Host) {
			return true
		}
	}
	host := strings.ToLower(u.Hostname())
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func (s *Server) setGuestCookie(w http.ResponseWriter, r *http.Request, roomCode string) {
	if s.pvp == nil || s.passcode == "" {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "slop_duel_guest",
		Value:    s.pvp.MakeGuestCookie(roomCode, pvp.GuestCookieTTL),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.isSecureRequest(r),
		MaxAge:   int(pvp.GuestCookieTTL.Seconds()),
	})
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

func (s *Server) authOrGuest(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.isAuthed(r) {
			next(w, r)
			return
		}
		if _, ok := s.guestRoomCode(r); ok {
			next(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		http.Redirect(w, r, "/unlock", http.StatusSeeOther)
	}
}

func (s *Server) authCoach(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.isAuthed(r) {
			next(w, r)
			return
		}
		if code, ok := s.guestRoomCode(r); ok {
			if s.pvp != nil && s.pvp.RoomAllowsCoach(code) {
				next(w, r)
				return
			}
			http.Error(w, "coach disabled in this PvP room", http.StatusForbidden)
			return
		}
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}
}

func isPublicPWAAsset(path string) bool {
	switch path {
	case "/manifest.json", "/sw.js", "/icon.svg", "/icon-192.png", "/icon-512.png", "/icon-maskable-512.png", "/apple-touch-icon.png":
		return true
	}
	return false
}

func (s *Server) authStatic(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if isPublicPWAAsset(r.URL.Path) {
			next(w, r)
			return
		}
		if s.isAuthed(r) {
			next(w, r)
			return
		}
		// Allow invited PvP guests visiting /?room=CODE&invite=TOKEN by issuing a 6h room-scoped cookie.
		q := r.URL.Query()
		if code, invite := q.Get("room"), q.Get("invite"); code != "" && invite != "" && s.pvp != nil && s.pvp.ValidateInvite(code, invite) {
			s.setGuestCookie(w, r, code)
			next(w, r)
			return
		}
		if _, ok := s.guestRoomCode(r); ok {
			next(w, r)
			return
		}
		http.Redirect(w, r, "/unlock", http.StatusSeeOther)
	}
}

func (s *Server) handleUnlockPage(w http.ResponseWriter, r *http.Request) {
	s.renderUnlockHTML(w, r)
}

func (s *Server) handleUnlockPost(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !s.unlockLimiter.Allow(ip) {
		http.Error(w, "Zu viele Versuche. Bitte warte 5 Minuten.", http.StatusTooManyRequests)
		return
	}
	_ = r.ParseForm()
	if hmac.Equal([]byte(r.FormValue("passcode")), []byte(s.passcode)) {
		s.unlockLimiter.Reset(ip)
		http.SetCookie(w, &http.Cookie{
			Name:     "slop_duel_auth",
			Value:    s.cookieToken(),
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   s.isSecureRequest(r),
			MaxAge:   86400 * 30,
		})
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.unlockLimiter.RecordFailure(ip)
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
	w.Header().Set("Cache-Control", "private, max-age=86400")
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
	path, err := s.cat.EnsureArt(r.Context(), uint32(id), variant)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=604800")
	http.ServeFile(w, r, path)
}

func (s *Server) handleArchetypes(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, max-age=86400")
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
	if !s.coachLimiter.Take(clientIP(r)) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Zu viele Coach-Anfragen. Bitte warte kurz."})
		return
	}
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
	if !s.coachLimiter.Take(clientIP(r)) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Zu viele Coach-Anfragen. Bitte warte kurz."})
		return
	}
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
	user := s.currentUser(r)

	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	var recordMu sync.Mutex
	var curPDeck, curBDeck decks.Deck
	var matchRecorded bool

	recordBotMatchOnce := func(st duel.BoardState) {
		if st.Winner == nil || user == nil || s.accounts == nil {
			return
		}
		recordMu.Lock()
		if matchRecorded {
			recordMu.Unlock()
			return
		}
		matchRecorded = true
		pDeck := curPDeck
		bDeck := curBDeck
		recordMu.Unlock()

		res := "draw"
		switch *st.Winner {
		case 0:
			res = "win"
		case 1:
			res = "loss"
		}
		pName := pDeck.NameDE
		if pName == "" {
			pName = pDeck.NameEN
		}
		if pName == "" {
			pName = pDeck.ID
		}
		bName := bDeck.NameDE
		if bName == "" {
			bName = bDeck.NameEN
		}
		if bName == "" {
			bName = bDeck.ID
		}
		_, _ = s.accounts.RecordMatch(accounts.MatchRecord{
			UserID:       user.ID,
			Mode:         "bot",
			MatchFormat:  "bo1",
			OpponentName: "KI-Bot",
			MyDeckID:     pDeck.ID,
			MyDeckName:   pName,
			OppDeckID:    bDeck.ID,
			OppDeckName:  bName,
			Difficulty:   st.Difficulty,
			Result:       res,
			Turns:        st.Turn,
			MyLP:         st.Players[0].LP,
			OppLP:        st.Players[1].LP,
			WinReasonDE:  st.WinReasonDE,
			WinReasonEN:  st.WinReasonEN,
			PlayedAt:     time.Now().Unix(),
		})
	}

	var writeMu sync.Mutex
	sendJSON := func(v any) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return conn.WriteJSON(v)
	}
	sendState := func(st duel.BoardState) {
		if st.Winner != nil {
			recordBotMatchOnce(st)
		}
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
	var botWG sync.WaitGroup

	stopBotLoop := func() {
		if botCancel != nil {
			close(botCancel)
			botCancel = nil
		}
		botWG.Wait()
	}

	startBotLoop := func(current *duel.Session) {
		stopBotLoop()
		ch := make(chan struct{})
		botCancel = ch
		botWG.Add(1)
		go func() {
			defer botWG.Done()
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
				select {
				case <-ch:
					return
				default:
				}
				st, acted := current.StepBot()
				if !acted {
					return
				}
				select {
				case <-ch:
					return
				default:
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
			recordMu.Lock()
			curPDeck = pDeck
			curBDeck = bDeck
			matchRecorded = false
			recordMu.Unlock()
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
			recordMu.Lock()
			curPDeck = pDeck
			curBDeck = bDeck
			matchRecorded = false
			recordMu.Unlock()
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

// ---------------- PvP Multiplayer REST + WebSocket Handlers ----------------

func (s *Server) recordPvPMatchComplete(ev pvp.MatchCompleteEvent) {
	if s.accounts == nil {
		return
	}
	var eloDeltas [2]int
	u0, u1 := ev.Seats[0].UserID, ev.Seats[1].UserID
	if u0 > 0 && u1 > 0 && u0 != u1 {
		switch ev.WinnerSeat {
		case 0:
			dw, dl, err := s.accounts.ApplyPvPElo(u0, u1, false)
			if err == nil {
				eloDeltas[0], eloDeltas[1] = dw, dl
			}
		case 1:
			dw, dl, err := s.accounts.ApplyPvPElo(u1, u0, false)
			if err == nil {
				eloDeltas[1], eloDeltas[0] = dw, dl
			}
		default:
			d0, d1, err := s.accounts.ApplyPvPElo(u0, u1, true)
			if err == nil {
				eloDeltas[0], eloDeltas[1] = d0, d1
			}
		}
	}

	now := time.Now().Unix()
	for i := 0; i < 2; i++ {
		me := ev.Seats[i]
		opp := ev.Seats[1-i]
		if me.UserID <= 0 {
			continue
		}
		res := "draw"
		if ev.WinnerSeat == i {
			res = "win"
		} else if ev.WinnerSeat == 1-i {
			res = "loss"
		}
		seriesScore := ""
		if ev.MatchFormat == "bo3" {
			seriesScore = fmt.Sprintf("%d-%d", ev.SeriesWins[i], ev.SeriesWins[1-i])
		}
		_, err := s.accounts.RecordMatch(accounts.MatchRecord{
			UserID:         me.UserID,
			Mode:           "pvp",
			MatchFormat:    ev.MatchFormat,
			SeriesScore:    seriesScore,
			OpponentName:   opp.Name,
			OpponentUserID: opp.UserID,
			MyDeckID:       me.DeckID,
			MyDeckName:     me.DeckName,
			OppDeckID:      opp.DeckID,
			OppDeckName:    opp.DeckName,
			Result:         res,
			Turns:          ev.Turns,
			MyLP:           me.LP,
			OppLP:          opp.LP,
			WinReasonDE:    me.WinReasonDE,
			WinReasonEN:    me.WinReasonEN,
			EloDelta:       eloDeltas[i],
			PlayedAt:       now,
		})
		if err != nil {
			log.Printf("pvp record match failed for user %d: %v", me.UserID, err)
		}
	}
}

func (s *Server) handlePvPCreateRoom(w http.ResponseWriter, r *http.Request) {
	var req pvp.CreateRoomRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if user := s.currentUser(r); user != nil {
		req.UserID = user.ID
		if strings.TrimSpace(req.Name) == "" {
			req.Name = user.DisplayName
		}
	}
	resp, err := s.pvp.CreateRoom(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handlePvPGetRoom(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	invite := r.URL.Query().Get("invite")
	if invite == "" {
		invite = r.Header.Get("X-Invite-Token")
	}
	seatToken := r.URL.Query().Get("seat_token")
	if seatToken == "" {
		seatToken = r.Header.Get("X-Seat-Token")
	}

	authed := s.isAuthed(r)
	viewerSeat := -1
	if seatToken != "" {
		if idx, ok := s.pvp.ValidateSeatToken(code, seatToken); ok {
			viewerSeat = idx
			authed = true
		}
	}
	if !authed && invite != "" && s.pvp.ValidateInvite(code, invite) {
		authed = true
		s.setGuestCookie(w, r, code)
	}
	if !authed {
		if gc, ok := s.guestRoomCode(r); ok && strings.EqualFold(gc, code) {
			authed = true
		}
	}
	if !authed {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	view, err := s.pvp.GetRoomView(code, viewerSeat)
	if err != nil {
		if errors.Is(err, pvp.ErrRoomNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"room": view})
}

func (s *Server) handlePvPJoinRoom(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	var req pvp.JoinRoomRequest
	if r.Body != nil {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil && err.Error() != "EOF" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	}
	if req.InviteToken == "" {
		req.InviteToken = r.URL.Query().Get("invite")
	}
	if req.InviteToken == "" {
		req.InviteToken = r.Header.Get("X-Invite-Token")
	}
	if req.SeatToken == "" {
		req.SeatToken = r.URL.Query().Get("seat_token")
	}
	if req.SeatToken == "" {
		req.SeatToken = r.Header.Get("X-Seat-Token")
	}

	requireInvite := true
	if s.isAuthed(r) {
		requireInvite = false
	} else if gc, ok := s.guestRoomCode(r); ok && strings.EqualFold(gc, code) {
		requireInvite = false
	} else if req.SeatToken != "" {
		if _, ok := s.pvp.ValidateSeatToken(code, req.SeatToken); ok {
			requireInvite = false
		}
	}

	if user := s.currentUser(r); user != nil {
		req.UserID = user.ID
		if strings.TrimSpace(req.Name) == "" {
			req.Name = user.DisplayName
		}
	}

	resp, err := s.pvp.JoinRoom(code, req, requireInvite)
	if err != nil {
		switch {
		case errors.Is(err, pvp.ErrRoomNotFound):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		case errors.Is(err, pvp.ErrInvalidInvite):
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		case errors.Is(err, pvp.ErrRoomFull):
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		default:
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		return
	}

	if !s.isAuthed(r) {
		s.setGuestCookie(w, r, code)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handlePvPWS(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("room")
	seatToken := r.URL.Query().Get("seat_token")
	if _, ok := s.pvp.ValidateSeatToken(code, seatToken); !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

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
	sendErr := func(msg string) {
		_ = sendJSON(map[string]any{"type": "error", "error": msg})
	}

	// WebSocket Ping/Pong keepalive every 25s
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

	seatIdx, connID, err := s.pvp.Attach(code, seatToken, sendJSON)
	if err != nil {
		sendErr(err.Error())
		return
	}
	defer s.pvp.Detach(code, seatIdx, connID)

	for {
		var msg pvp.ClientMessage
		if err := conn.ReadJSON(&msg); err != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		if err := s.pvp.HandleMessage(code, seatIdx, msg); err != nil {
			sendErr(err.Error())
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
		switch {
		case strings.HasPrefix(clean, "/assets/"):
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		case clean == "/index.html" || clean == "/sw.js":
			w.Header().Set("Cache-Control", "no-cache")
		}
		http.ServeFile(w, r, target)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, filepath.Join(s.webDir, "index.html"))
}
