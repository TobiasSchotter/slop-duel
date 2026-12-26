package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/TobiasSchotter/slop-duel/internal/accounts"
	"github.com/TobiasSchotter/slop-duel/internal/catalog"
	"github.com/TobiasSchotter/slop-duel/internal/coach"
	"github.com/TobiasSchotter/slop-duel/internal/decks"
	"github.com/TobiasSchotter/slop-duel/internal/pvp"
)

func setupTestServer(t *testing.T, passcode string) (*Server, *httptest.Server) {
	t.Helper()
	cat, err := catalog.Open("../../data/cards_i18n.db", t.TempDir())
	if err != nil {
		t.Fatalf("open catalog: %v", err)
	}
	t.Cleanup(func() { cat.Close() })

	store, err := decks.OpenStore(filepath.Join(t.TempDir(), "user.db"))
	if err != nil {
		t.Fatalf("open deck store: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	acctStore, err := accounts.Open(filepath.Join(t.TempDir(), "users.db"))
	if err != nil {
		t.Fatalf("open accounts store: %v", err)
	}
	t.Cleanup(func() { acctStore.Close() })

	mgr := pvp.NewManager(cat, store, "../../data/scripts", passcode)
	t.Cleanup(func() { mgr.Close() })

	webDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(webDir, "index.html"), []byte("<!doctype html><html><body>slop-duel</body></html>"), 0644)

	srv := &Server{
		cat:             cat,
		decks:           store,
		accounts:        acctStore,
		coach:           coach.NewFromEnv(cat),
		pvp:             mgr,
		passcode:        passcode,
		webDir:          webDir,
		scriptsDir:      "../../data/scripts",
		loginLimiter:    newIPRateLimiter(10, 5*time.Minute),
		unlockLimiter:   newIPRateLimiter(10, 5*time.Minute),
		registerLimiter: newIPRateLimiter(10, 10*time.Minute),
		coachLimiter:    newIPRateLimiter(20, 10*time.Minute),
	}
	srv.upgrader = websocket.Upgrader{
		CheckOrigin: srv.checkWSOrigin,
	}
	mgr.OnMatchComplete = srv.recordPvPMatchComplete
	ts := httptest.NewServer(srv.routes())
	t.Cleanup(ts.Close)
	return srv, ts
}

func TestPvPGuestSecurityAndEndpoints(t *testing.T) {
	srv, ts := setupTestServer(t, "ultra-secret-pass")

	ownerCookie := &http.Cookie{Name: "slop_duel_auth", Value: srv.cookieToken()}

	// 1. Unauthenticated caller cannot create room or list decks
	req, _ := http.NewRequest("POST", ts.URL+"/api/pvp/rooms", strings.NewReader(`{"name":"Anon"}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("unauth create: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauth POST /api/pvp/rooms, got %d", resp.StatusCode)
	}

	// 2. Owner creates room with allow_coach=false
	body := `{"name":"Tobias","deck_id":"starter-classic","format":"mr5","turn_timer_sec":180,"allow_coach":false}`
	req, _ = http.NewRequest("POST", ts.URL+"/api/pvp/rooms", strings.NewReader(body))
	req.AddCookie(ownerCookie)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("owner create: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for owner create, got %d", resp.StatusCode)
	}
	var created pvp.CreateRoomResponse
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode created: %v", err)
	}

	// 3. Guest opens /?room=CODE&invite=TOKEN -> receives slop_duel_guest cookie (no redirect to /unlock!)
	noRedirectClient := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp2, err := noRedirectClient.Get(ts.URL + created.InviteURL)
	if err != nil {
		t.Fatalf("guest invite GET: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for valid invite URL, got %d", resp2.StatusCode)
	}
	var guestCookie *http.Cookie
	for _, c := range resp2.Cookies() {
		if c.Name == "slop_duel_guest" {
			guestCookie = c
		}
	}
	if guestCookie == nil {
		t.Fatalf("expected slop_duel_guest cookie on valid invite URL")
	}

	// 4. Guest CAN read /api/decks, /api/cards/search, /api/pvp/rooms/{code}
	req, _ = http.NewRequest("GET", ts.URL+"/api/decks", nil)
	req.AddCookie(guestCookie)
	resp3, err := http.DefaultClient.Do(req)
	if err != nil || resp3.StatusCode != http.StatusOK {
		t.Fatalf("guest GET /api/decks failed: status=%d err=%v", resp3.StatusCode, err)
	}
	resp3.Body.Close()

	// 5. Guest is BLOCKED from POST /api/decks, DELETE /api/decks/{id}, POST /api/pvp/rooms, and POST /api/coach/explain (since allow_coach=false)!
	blockedCases := []struct {
		method string
		path   string
		body   string
		want   int
	}{
		{"POST", "/api/decks", `{"name_de":"Hack","main":[43096270]}`, http.StatusUnauthorized},
		{"DELETE", "/api/decks/starter-classic", ``, http.StatusUnauthorized},
		{"POST", "/api/pvp/rooms", `{"name":"Hack"}`, http.StatusUnauthorized},
		{"POST", "/api/coach/explain", `{}`, http.StatusForbidden},
	}
	for _, tc := range blockedCases {
		req, _ := http.NewRequest(tc.method, ts.URL+tc.path, bytes.NewBufferString(tc.body))
		req.AddCookie(guestCookie)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", tc.method, tc.path, err)
		}
		r.Body.Close()
		if r.StatusCode != tc.want {
			t.Fatalf("SECURITY VIOLATION: guest %s %s got %d, want %d", tc.method, tc.path, r.StatusCode, tc.want)
		}
	}

	// 6. Guest joins room via POST /api/pvp/rooms/{code}/join using invite token (even without cookie!)
	joinPayload := `{"invite_token":"` + created.InviteToken + `","name":"Anna","deck_id":"starter-synchro"}`
	req, _ = http.NewRequest("POST", ts.URL+"/api/pvp/rooms/"+created.Room.Code+"/join", strings.NewReader(joinPayload))
	respJoin, err := http.DefaultClient.Do(req)
	if err != nil || respJoin.StatusCode != http.StatusOK {
		t.Fatalf("guest join failed: status=%d err=%v", respJoin.StatusCode, err)
	}
	var joined pvp.JoinRoomResponse
	_ = json.NewDecoder(respJoin.Body).Decode(&joined)
	respJoin.Body.Close()

	// 7. Connect Guest over /api/pvp/ws using seat_token (no passcode needed!)
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/pvp/ws?room=" + created.Room.Code + "&seat_token=" + joined.SeatToken
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("guest WS dial failed: %v", err)
	}
	defer conn.Close()

	var msg map[string]any
	if err := conn.ReadJSON(&msg); err != nil {
		t.Fatalf("read initial WS msg: %v", err)
	}
	if msg["type"] != "room" {
		t.Fatalf("expected initial WS type=room, got %+v", msg)
	}
}

func findCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, c := range cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestAccountsStatsAndMatchRecordingHTTP(t *testing.T) {
	srv, ts := setupTestServer(t, "secret-gate")
	ownerCookie := &http.Cookie{Name: "slop_duel_auth", Value: srv.cookieToken()}

	// 1. Unauthenticated register must be blocked (anti-spam gate)
	resp, err := http.Post(ts.URL+"/api/auth/register", "application/json", strings.NewReader(`{"username":"spammer","password":"password123"}`))
	if err != nil {
		t.Fatalf("unauth register: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for unauth register, got %d", resp.StatusCode)
	}

	// 2. Register with passcode cookie succeeds & sets ygo_session
	req, _ := http.NewRequest("POST", ts.URL+"/api/auth/register", strings.NewReader(`{"username":"yugi","display_name":"Yugi Muto","password":"password123"}`))
	req.AddCookie(ownerCookie)
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("register with passcode failed: status=%d err=%v", resp.StatusCode, err)
	}
	sessionCookie := findCookie(resp.Cookies(), sessionCookieName)
	resp.Body.Close()
	if sessionCookie == nil || sessionCookie.Value == "" {
		t.Fatalf("expected ygo_session cookie after register")
	}

	// 3. Seamless Auth Upgrade: ygo_session ALONE grants access without slop_duel_auth!
	req, _ = http.NewRequest("GET", ts.URL+"/api/auth/me", nil)
	req.AddCookie(sessionCookie)
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/auth/me with session failed: status=%d err=%v", resp.StatusCode, err)
	}
	var me struct {
		User             *accounts.User `json:"user"`
		GoogleEnabled    bool           `json:"google_enabled"`
		PasscodeRequired bool           `json:"passcode_required"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&me)
	resp.Body.Close()
	if me.User == nil || me.User.Username != "yugi" || me.GoogleEnabled || !me.PasscodeRequired {
		t.Fatalf("unexpected /api/auth/me response: %+v", me)
	}

	// 4. Unauthenticated /api/stats/me returns 401; authenticated returns 200
	resp, _ = http.Get(ts.URL + "/api/stats/me")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauth /api/stats/me, got %d", resp.StatusCode)
	}

	// Save favorites via PUT /api/stats/favorites
	req, _ = http.NewRequest("PUT", ts.URL+"/api/stats/favorites", strings.NewReader(`{"favorites":["starter-classic","starter-synchro"]}`))
	req.AddCookie(sessionCookie)
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /api/stats/favorites failed: status=%d err=%v", resp.StatusCode, err)
	}
	resp.Body.Close()

	// 5. Play a Solo Bot WS duel & surrender -> automatically recorded in history & stats!
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/duel/ws"
	hdr := http.Header{}
	hdr.Add("Cookie", sessionCookie.String())
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, hdr)
	if err != nil {
		t.Fatalf("solo duel WS dial: %v", err)
	}
	_ = conn.WriteJSON(map[string]any{
		"type":           "start",
		"player_deck_id": "starter-classic",
		"bot_deck_id":    "starter-synchro",
		"format":         "mr5",
		"difficulty":     "normal",
	})
	var startMsg map[string]any
	if err := conn.ReadJSON(&startMsg); err != nil {
		t.Fatalf("read start state: %v", err)
	}
	_ = conn.WriteJSON(map[string]any{"type": "surrender"})
	// Read until winner != nil state arrives
	for i := 0; i < 5; i++ {
		var m map[string]any
		if err := conn.ReadJSON(&m); err != nil {
			break
		}
		if st, ok := m["state"].(map[string]any); ok && st["winner"] != nil {
			break
		}
	}
	conn.Close()

	// Verify /api/stats/me now has 1 recorded bot loss + saved favorites!
	req, _ = http.NewRequest("GET", ts.URL+"/api/stats/me", nil)
	req.AddCookie(sessionCookie)
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/stats/me: status=%d err=%v", resp.StatusCode, err)
	}
	var statsResp struct {
		Stats     accounts.UserStats     `json:"stats"`
		History   []accounts.MatchRecord `json:"history"`
		Favorites []string               `json:"favorites"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&statsResp)
	resp.Body.Close()
	if statsResp.Stats.TotalGames != 1 || statsResp.Stats.BotGames != 1 || statsResp.Stats.Losses != 1 {
		t.Fatalf("expected 1 recorded bot loss, got %+v", statsResp.Stats)
	}
	if len(statsResp.History) != 1 || statsResp.History[0].MyDeckID != "starter-classic" || statsResp.History[0].Result != "loss" {
		t.Fatalf("unexpected match history: %+v", statsResp.History)
	}
	if len(statsResp.Favorites) != 2 || statsResp.Favorites[0] != "starter-classic" {
		t.Fatalf("unexpected favorites: %+v", statsResp.Favorites)
	}

	// Verify /api/stats/leaderboard returns the player & deck
	req, _ = http.NewRequest("GET", ts.URL+"/api/stats/leaderboard", nil)
	req.AddCookie(sessionCookie)
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/stats/leaderboard: status=%d err=%v", resp.StatusCode, err)
	}
	var lb accounts.LeaderboardResponse
	_ = json.NewDecoder(resp.Body).Decode(&lb)
	resp.Body.Close()
	if len(lb.Players) != 1 || lb.Players[0].Username != "yugi" || len(lb.TopDecks) != 1 {
		t.Fatalf("unexpected leaderboard: %+v", lb)
	}

	// 6. Logout invalidates session, and direct login works without passcode cookie!
	req, _ = http.NewRequest("POST", ts.URL+"/api/auth/logout", nil)
	req.AddCookie(sessionCookie)
	resp, _ = http.DefaultClient.Do(req)
	resp.Body.Close()

	req, _ = http.NewRequest("GET", ts.URL+"/api/stats/me", nil)
	req.AddCookie(sessionCookie)
	resp, _ = http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", resp.StatusCode)
	}

	// Login directly without passcode cookie
	resp, err = http.Post(ts.URL+"/api/auth/login", "application/json", strings.NewReader(`{"username":"yugi","password":"password123"}`))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("direct login failed: status=%d err=%v", resp.StatusCode, err)
	}
	if findCookie(resp.Cookies(), sessionCookieName) == nil {
		t.Fatalf("expected session cookie on direct login")
	}
	resp.Body.Close()

	// 7. Rate limiter blocks after 10 failed login attempts from same IP
	for i := 0; i < 10; i++ {
		req, _ := http.NewRequest("POST", ts.URL+"/api/auth/login", strings.NewReader(`{"username":"yugi","password":"wrong"}`))
		req.Header.Set("X-Forwarded-For", "203.0.113.42")
		r, _ := http.DefaultClient.Do(req)
		r.Body.Close()
		if r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, r.StatusCode)
		}
	}
	req, _ = http.NewRequest("POST", ts.URL+"/api/auth/login", strings.NewReader(`{"username":"yugi","password":"password123"}`))
	req.Header.Set("X-Forwarded-For", "203.0.113.42")
	rLimited, _ := http.DefaultClient.Do(req)
	rLimited.Body.Close()
	if rLimited.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after 10 failed logins, got %d", rLimited.StatusCode)
	}
}

func TestGoogleOAuthMockFlow(t *testing.T) {
	// Mock Google OAuth token + userinfo endpoints
	currentEmail := "stranger@example.com"
	currentSub := "google-sub-stranger"
	currentName := "Stranger"

	mockGoogle := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_ = r.ParseForm()
			if r.FormValue("code") != "valid-auth-code" {
				http.Error(w, "bad code", http.StatusBadRequest)
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"access_token": "mock-access-token"})
		case "/userinfo":
			if r.Header.Get("Authorization") != "Bearer mock-access-token" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"sub":     currentSub,
				"email":   currentEmail,
				"name":    currentName,
				"picture": "https://example.com/avatar.png",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockGoogle.Close()

	srv, ts := setupTestServer(t, "passcode-required")
	srv.googleClientID = "test-client-id"
	srv.googleClientSecret = "test-client-secret"
	srv.googleTokenURL = mockGoogle.URL + "/token"
	srv.googleUserinfoURL = mockGoogle.URL + "/userinfo"
	srv.googleAllowedEmails = parseAllowedEmails("vip@example.com")

	noRedirect := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	// Verify /unlock renders Google button when Google OAuth is enabled
	unlockResp, err := http.Get(ts.URL + "/unlock")
	if err != nil {
		t.Fatalf("GET /unlock: %v", err)
	}
	var unlockBuf bytes.Buffer
	_, _ = unlockBuf.ReadFrom(unlockResp.Body)
	unlockResp.Body.Close()
	if !strings.Contains(unlockBuf.String(), "/api/auth/google/start") {
		t.Fatalf("expected /unlock HTML to include Google sign-in button")
	}

	startOAuth := func() (string, *http.Cookie) {
		resp, err := noRedirect.Get(ts.URL + "/api/auth/google/start")
		if err != nil {
			t.Fatalf("google start: %v", err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusFound {
			t.Fatalf("expected 302 from google start, got %d", resp.StatusCode)
		}
		loc, _ := url.Parse(resp.Header.Get("Location"))
		state := loc.Query().Get("state")
		stateCookie := findCookie(resp.Cookies(), oauthStateCookieName)
		if state == "" || stateCookie == nil || stateCookie.Value != state {
			t.Fatalf("missing or mismatched oauth state cookie")
		}
		return state, stateCookie
	}

	// 1. Denied gate: stranger without passcode/guest/allowlist -> /unlock?err=google_denied
	state, stateCookie := startOAuth()
	req, _ := http.NewRequest("GET", ts.URL+"/api/auth/google/callback?code=valid-auth-code&state="+state, nil)
	req.AddCookie(stateCookie)
	cbResp, err := noRedirect.Do(req)
	if err != nil {
		t.Fatalf("callback denied: %v", err)
	}
	cbResp.Body.Close()
	if cbResp.Header.Get("Location") != "/unlock?err=google_denied" {
		t.Fatalf("expected redirect to /unlock?err=google_denied, got %q", cbResp.Header.Get("Location"))
	}
	if findCookie(cbResp.Cookies(), sessionCookieName) != nil {
		t.Fatalf("denied google login must not set session cookie")
	}

	// 2. CSRF state mismatch -> /unlock?err=google_failed
	_, stateCookie2 := startOAuth()
	req, _ = http.NewRequest("GET", ts.URL+"/api/auth/google/callback?code=valid-auth-code&state=wrong-state", nil)
	req.AddCookie(stateCookie2)
	cbBad, _ := noRedirect.Do(req)
	cbBad.Body.Close()
	if cbBad.Header.Get("Location") != "/unlock?err=google_failed" {
		t.Fatalf("expected /unlock?err=google_failed on state mismatch, got %q", cbBad.Header.Get("Location"))
	}

	// 3. Allowed via GOOGLE_ALLOWED_EMAILS -> creates user, sets ygo_session, redirects to /
	currentEmail = "VIP@example.com"
	currentSub = "google-sub-vip"
	currentName = "VIP Duelist"
	state3, stateCookie3 := startOAuth()
	req, _ = http.NewRequest("GET", ts.URL+"/api/auth/google/callback?code=valid-auth-code&state="+state3, nil)
	req.AddCookie(stateCookie3)
	cbOK, err := noRedirect.Do(req)
	if err != nil {
		t.Fatalf("callback allowed: %v", err)
	}
	cbOK.Body.Close()
	if cbOK.StatusCode != http.StatusSeeOther || cbOK.Header.Get("Location") != "/" {
		t.Fatalf("expected 303 to /, got %d %q", cbOK.StatusCode, cbOK.Header.Get("Location"))
	}
	sessCookie := findCookie(cbOK.Cookies(), sessionCookieName)
	if sessCookie == nil || sessCookie.Value == "" {
		t.Fatalf("expected ygo_session cookie after google login")
	}

	// Verify /api/auth/me returns Google user
	req, _ = http.NewRequest("GET", ts.URL+"/api/auth/me", nil)
	req.AddCookie(sessCookie)
	meResp, _ := http.DefaultClient.Do(req)
	var me struct {
		User          *accounts.User `json:"user"`
		GoogleEnabled bool           `json:"google_enabled"`
	}
	_ = json.NewDecoder(meResp.Body).Decode(&me)
	meResp.Body.Close()
	if me.User == nil || !me.User.HasGoogle || me.User.Email != "VIP@example.com" || !me.GoogleEnabled {
		t.Fatalf("unexpected /api/auth/me for google user: %+v", me)
	}

	// 4. Existing user can re-login even after allowlist is cleared
	srv.googleAllowedEmails = nil
	state4, stateCookie4 := startOAuth()
	req, _ = http.NewRequest("GET", ts.URL+"/api/auth/google/callback?code=valid-auth-code&state="+state4, nil)
	req.AddCookie(stateCookie4)
	cbExisting, _ := noRedirect.Do(req)
	cbExisting.Body.Close()
	if cbExisting.Header.Get("Location") != "/" || findCookie(cbExisting.Cookies(), sessionCookieName) == nil {
		t.Fatalf("expected existing Google user to re-login without allowlist, got loc=%q", cbExisting.Header.Get("Location"))
	}
}

func TestDeleteAuthMeEndpoint(t *testing.T) {
	srv, ts := setupTestServer(t, "secret-gate")
	ownerCookie := &http.Cookie{Name: "slop_duel_auth", Value: srv.cookieToken()}

	// 1. Unauthenticated DELETE /api/auth/me -> 401
	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/auth/me", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("unauth delete: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauth DELETE /api/auth/me, got %d", resp.StatusCode)
	}

	// 2. Register user and save favorites
	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/auth/register", strings.NewReader(`{"username":"deleteme","display_name":"Delete Me","password":"password123"}`))
	req.AddCookie(ownerCookie)
	regResp, err := http.DefaultClient.Do(req)
	if err != nil || regResp.StatusCode != http.StatusOK {
		t.Fatalf("register: status=%d err=%v", regResp.StatusCode, err)
	}
	sessCookie := findCookie(regResp.Cookies(), sessionCookieName)
	regResp.Body.Close()
	if sessCookie == nil {
		t.Fatalf("missing session cookie")
	}

	// 3. DELETE /api/auth/me -> 200, clears cookie, deletes user & sessions
	req, _ = http.NewRequest(http.MethodDelete, ts.URL+"/api/auth/me", nil)
	req.AddCookie(sessCookie)
	delResp, err := http.DefaultClient.Do(req)
	if err != nil || delResp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /api/auth/me: status=%d err=%v", delResp.StatusCode, err)
	}
	cleared := findCookie(delResp.Cookies(), sessionCookieName)
	delResp.Body.Close()
	if cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("expected cleared session cookie (MaxAge < 0), got %+v", cleared)
	}

	// 4. Subsequent GET /api/stats/me with old session cookie -> 401
	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/stats/me", nil)
	req.AddCookie(sessCookie)
	meResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("stats/me after delete: %v", err)
	}
	meResp.Body.Close()
	if meResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after account deletion, got %d", meResp.StatusCode)
	}

	// 5. Login with deleted account -> 401
	loginResp, err := http.Post(ts.URL+"/api/auth/login", "application/json", strings.NewReader(`{"username":"deleteme","password":"password123"}`))
	if err != nil {
		t.Fatalf("login after delete: %v", err)
	}
	loginResp.Body.Close()
	if loginResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for login of deleted user, got %d", loginResp.StatusCode)
	}
}

func TestEnsureArtValidationCachingAndSecurityHardening(t *testing.T) {
	srv, ts := setupTestServer(t, "secret-gate")
	ownerCookie := &http.Cookie{Name: "slop_duel_auth", Value: srv.cookieToken()}

	// 1. EnsureArt rejects unknown card IDs without touching remote network
	if _, err := srv.cat.EnsureArt(context.Background(), 999999999, "small"); err == nil {
		t.Fatalf("expected error for unknown card ID 999999999")
	}

	// 2. EnsureArt respects canceled context immediately
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := srv.cat.EnsureArt(canceledCtx, 89631139, "small"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from EnsureArt, got %v", err)
	}

	// 3. Cached ListArchetypes returns non-empty copy (mutation-safe)
	archs1 := srv.cat.ListArchetypes()
	if len(archs1) == 0 {
		t.Fatalf("expected preloaded archetypes")
	}
	origFirst := archs1[0]
	archs1[0] = "MUTATED"
	archs2 := srv.cat.ListArchetypes()
	if archs2[0] != origFirst {
		t.Fatalf("ListArchetypes returned aliased slice")
	}

	// 4. Cache-Control headers on /api/archetypes, /api/cards/{id}, /assets/*, /index.html
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/archetypes", nil)
	req.AddCookie(ownerCookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/archetypes: status=%d err=%v", resp.StatusCode, err)
	}
	resp.Body.Close()
	if got := resp.Header.Get("Cache-Control"); got != "private, max-age=86400" {
		t.Fatalf("expected Cache-Control private, max-age=86400 on /api/archetypes, got %q", got)
	}

	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/cards/89631139", nil)
	req.AddCookie(ownerCookie)
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/cards/89631139: status=%d err=%v", resp.StatusCode, err)
	}
	resp.Body.Close()
	if got := resp.Header.Get("Cache-Control"); got != "private, max-age=86400" {
		t.Fatalf("expected Cache-Control private, max-age=86400 on /api/cards/89631139, got %q", got)
	}

	_ = os.MkdirAll(filepath.Join(srv.webDir, "assets"), 0o755)
	_ = os.WriteFile(filepath.Join(srv.webDir, "assets", "app-abc123.js"), []byte("console.log(1);"), 0o644)
	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/assets/app-abc123.js", nil)
	req.AddCookie(ownerCookie)
	resp, _ = http.DefaultClient.Do(req)
	resp.Body.Close()
	if got := resp.Header.Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("expected immutable Cache-Control on /assets/*, got %q", got)
	}

	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/", nil)
	req.AddCookie(ownerCookie)
	resp, _ = http.DefaultClient.Do(req)
	resp.Body.Close()
	if got := resp.Header.Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("expected no-cache on /, got %q", got)
	}

	// 5. /unlock HTML removes autofocus and uses neutral simulator copy
	unlockResp, err := http.Get(ts.URL + "/unlock")
	if err != nil {
		t.Fatalf("GET /unlock: %v", err)
	}
	var unlockHTML bytes.Buffer
	_, _ = unlockHTML.ReadFrom(unlockResp.Body)
	unlockResp.Body.Close()
	if strings.Contains(unlockHTML.String(), "autofocus") {
		t.Fatalf("/unlock HTML must not include autofocus attribute")
	}
	if !strings.Contains(unlockHTML.String(), "Privater Trading-Card Simulator (YGO-DUEL)") {
		t.Fatalf("/unlock HTML missing updated neutral simulator subtitle")
	}

	// 6. WebSocket Origin check
	srv.publicBaseURL = "https://duel.slopgranate.de"
	mkReq := func(host, origin string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "http://"+host+"/api/duel/ws", nil)
		r.Host = host
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		return r
	}
	if !srv.checkWSOrigin(mkReq("duel.slopgranate.de", "")) {
		t.Fatalf("expected empty Origin to be allowed")
	}
	if !srv.checkWSOrigin(mkReq("duel.slopgranate.de", "https://duel.slopgranate.de")) {
		t.Fatalf("expected same-host Origin to be allowed")
	}
	if !srv.checkWSOrigin(mkReq("127.0.0.1:8002", "https://duel.slopgranate.de")) {
		t.Fatalf("expected PUBLIC_BASE_URL Origin to be allowed")
	}
	if !srv.checkWSOrigin(mkReq("duel.slopgranate.de", "http://localhost:5173")) {
		t.Fatalf("expected localhost dev Origin to be allowed")
	}
	if srv.checkWSOrigin(mkReq("duel.slopgranate.de", "https://evil.example")) {
		t.Fatalf("expected foreign Origin https://evil.example to be rejected")
	}

	// 7. POST /unlock rate limiting
	noRedirect := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	for i := 0; i < 10; i++ {
		r, _ := http.NewRequest(http.MethodPost, ts.URL+"/unlock", strings.NewReader("passcode=wrong"))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("X-Forwarded-For", "198.51.100.77")
		res, _ := noRedirect.Do(r)
		res.Body.Close()
		if res.StatusCode != http.StatusSeeOther {
			t.Fatalf("unlock attempt %d: expected 303, got %d", i+1, res.StatusCode)
		}
	}
	r, _ := http.NewRequest(http.MethodPost, ts.URL+"/unlock", strings.NewReader("passcode=secret-gate"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("X-Forwarded-For", "198.51.100.77")
	resLimited, _ := noRedirect.Do(r)
	resLimited.Body.Close()
	if resLimited.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on /unlock after 10 failed attempts, got %d", resLimited.StatusCode)
	}

	// 8. Coach rate limiting (20 req / 10 min per IP)
	for i := 0; i < 20; i++ {
		r, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/coach/card-tldr", strings.NewReader(`{"card_id":0}`))
		r.AddCookie(ownerCookie)
		r.Header.Set("X-Forwarded-For", "198.51.100.88")
		res, _ := http.DefaultClient.Do(r)
		res.Body.Close()
		if res.StatusCode == http.StatusTooManyRequests {
			t.Fatalf("coach attempt %d unexpectedly rate limited", i+1)
		}
	}
	r, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/coach/card-tldr", strings.NewReader(`{"card_id":0}`))
	r.AddCookie(ownerCookie)
	r.Header.Set("X-Forwarded-For", "198.51.100.88")
	coachLimited, _ := http.DefaultClient.Do(r)
	coachLimited.Body.Close()
	if coachLimited.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on /api/coach/card-tldr after 20 requests, got %d", coachLimited.StatusCode)
	}
}
