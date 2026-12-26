package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorilla/websocket"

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

	mgr := pvp.NewManager(cat, store, "../../data/scripts", passcode)
	t.Cleanup(func() { mgr.Close() })

	webDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(webDir, "index.html"), []byte("<!doctype html><html><body>slop-duel</body></html>"), 0644)

	srv := &Server{
		cat:        cat,
		decks:      store,
		coach:      coach.NewFromEnv(cat),
		pvp:        mgr,
		passcode:   passcode,
		webDir:     webDir,
		scriptsDir: "../../data/scripts",
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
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
