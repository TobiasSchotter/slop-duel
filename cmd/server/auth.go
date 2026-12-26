package main

import (
	"crypto/hmac"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/TobiasSchotter/slop-duel/internal/accounts"
)

const (
	sessionCookieName    = "ygo_session"
	oauthStateCookieName = "ygo_oauth_state"
	sessionTTL           = 30 * 24 * time.Hour

	defaultGoogleAuthURL     = "https://accounts.google.com/o/oauth2/v2/auth"
	defaultGoogleTokenURL    = "https://oauth2.googleapis.com/token"
	defaultGoogleUserinfoURL = "https://openidconnect.googleapis.com/v1/userinfo"
)

// ipRateLimiter tracks attempts per IP over a sliding window with periodic stale-IP sweeping.
type ipRateLimiter struct {
	mu          sync.Mutex
	attempts    map[string][]time.Time
	maxAttempts int
	window      time.Duration
	lastSweep   time.Time
}

func newIPRateLimiter(maxAttempts int, window time.Duration) *ipRateLimiter {
	return &ipRateLimiter{
		attempts:    make(map[string][]time.Time),
		maxAttempts: maxAttempts,
		window:      window,
		lastSweep:   time.Now(),
	}
}

func (l *ipRateLimiter) sweepLocked(now time.Time) {
	if now.Sub(l.lastSweep) < l.window && len(l.attempts) < 1024 {
		return
	}
	cutoff := now.Add(-l.window)
	for ip, list := range l.attempts {
		kept := list[:0]
		for _, ts := range list {
			if ts.After(cutoff) {
				kept = append(kept, ts)
			}
		}
		if len(kept) == 0 {
			delete(l.attempts, ip)
		} else {
			l.attempts[ip] = kept
		}
	}
	l.lastSweep = now
}

func (l *ipRateLimiter) pruneLocked(ip string, now time.Time) []time.Time {
	cutoff := now.Add(-l.window)
	list := l.attempts[ip]
	kept := list[:0]
	for _, ts := range list {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) == 0 {
		delete(l.attempts, ip)
		return nil
	}
	l.attempts[ip] = kept
	return kept
}

func (l *ipRateLimiter) Allow(ip string) bool {
	if l == nil {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.sweepLocked(now)
	kept := l.pruneLocked(ip, now)
	return len(kept) < l.maxAttempts
}

func (l *ipRateLimiter) RecordFailure(ip string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.sweepLocked(now)
	kept := l.pruneLocked(ip, now)
	l.attempts[ip] = append(kept, now)
}

// Take atomically checks the rate limit and records an attempt if allowed.
func (l *ipRateLimiter) Take(ip string) bool {
	if l == nil {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.sweepLocked(now)
	kept := l.pruneLocked(ip, now)
	if len(kept) >= l.maxAttempts {
		return false
	}
	l.attempts[ip] = append(kept, now)
	return true
}

func (l *ipRateLimiter) Reset(ip string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, ip)
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if first, _, ok := strings.Cut(xff, ","); ok {
			if ip := strings.TrimSpace(first); ip != "" {
				return ip
			}
		} else if ip := strings.TrimSpace(xff); ip != "" {
			return ip
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

func parseAllowedEmails(raw string) map[string]struct{} {
	out := make(map[string]struct{})
	for _, part := range strings.Split(raw, ",") {
		e := strings.ToLower(strings.TrimSpace(part))
		if e != "" {
			out[e] = struct{}{}
		}
	}
	return out
}

func (s *Server) isSecureRequest(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (s *Server) baseURL(r *http.Request) string {
	if strings.TrimSpace(s.publicBaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(s.publicBaseURL), "/")
	}
	scheme := "http"
	if s.isSecureRequest(r) {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func (s *Server) googleEnabled() bool {
	return s.accounts != nil && s.googleClientID != "" && s.googleClientSecret != ""
}

func (s *Server) isGoogleEmailAllowed(email string) bool {
	e := strings.ToLower(strings.TrimSpace(email))
	if e == "" || len(s.googleAllowedEmails) == 0 {
		return false
	}
	_, ok := s.googleAllowedEmails[e]
	return ok
}

func (s *Server) googleAuthEndpoint() string {
	if s.googleAuthURL != "" {
		return s.googleAuthURL
	}
	return defaultGoogleAuthURL
}

func (s *Server) googleTokenEndpoint() string {
	if s.googleTokenURL != "" {
		return s.googleTokenURL
	}
	return defaultGoogleTokenURL
}

func (s *Server) googleUserinfoEndpoint() string {
	if s.googleUserinfoURL != "" {
		return s.googleUserinfoURL
	}
	return defaultGoogleUserinfoURL
}

func (s *Server) httpClient() *http.Client {
	if s.oauthHTTPClient != nil {
		return s.oauthHTTPClient
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, rawToken string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    rawToken,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.isSecureRequest(r),
		MaxAge:   int(sessionTTL.Seconds()),
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.isSecureRequest(r),
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}

func (s *Server) currentUser(r *http.Request) *accounts.User {
	if s.accounts == nil {
		return nil
	}
	c, err := r.Cookie(sessionCookieName)
	if err != nil || strings.TrimSpace(c.Value) == "" {
		return nil
	}
	u, err := s.accounts.GetUserBySession(c.Value)
	if err != nil {
		return nil
	}
	return u
}

func (s *Server) hasPasscodeCookie(r *http.Request) bool {
	if s.passcode == "" {
		return false
	}
	c, err := r.Cookie("slop_duel_auth")
	if err != nil {
		return false
	}
	return hmac.Equal([]byte(c.Value), []byte(s.cookieToken()))
}

func (s *Server) hasGuestCookie(r *http.Request) bool {
	_, ok := s.guestRoomCode(r)
	return ok
}

// ---------------- Auth HTTP Handlers ----------------

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"user":              s.currentUser(r),
		"google_enabled":    s.googleEnabled(),
		"passcode_required": s.passcode != "",
	})
}

func (s *Server) handleAuthRegister(w http.ResponseWriter, r *http.Request) {
	if s.accounts == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "accounts disabled"})
		return
	}
	if !s.registerLimiter.Take(clientIP(r)) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Zu viele Registrierungsversuche. Bitte warte kurz."})
		return
	}
	// Anti-spam gate: require passcode/session auth OR invited PvP guest cookie when passcode is set
	if !s.isAuthed(r) && !s.hasGuestCookie(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Registrierung nur mit Zugangscode oder PvP-Einladung möglich"})
		return
	}

	var req struct {
		Username    string `json:"username"`
		DisplayName string `json:"display_name"`
		Password    string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Ungültige Anfrage"})
		return
	}

	user, err := s.accounts.RegisterLocal(req.Username, req.DisplayName, req.Password)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, accounts.ErrUsernameTaken) {
			status = http.StatusConflict
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}

	tok, err := s.accounts.CreateSession(user.ID, sessionTTL)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Sitzung konnte nicht erstellt werden"})
		return
	}
	s.setSessionCookie(w, r, tok)
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if s.accounts == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "accounts disabled"})
		return
	}

	ip := clientIP(r)
	if !s.loginLimiter.Allow(ip) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Zu viele fehlgeschlagene Anmeldeversuche. Bitte warte 5 Minuten."})
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Ungültige Anfrage"})
		return
	}

	user, err := s.accounts.LoginLocal(req.Username, req.Password)
	if err != nil {
		s.loginLimiter.RecordFailure(ip)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": accounts.ErrInvalidCredentials.Error()})
		return
	}

	s.loginLimiter.Reset(ip)
	tok, err := s.accounts.CreateSession(user.ID, sessionTTL)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Sitzung konnte nicht erstellt werden"})
		return
	}
	s.setSessionCookie(w, r, tok)
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if s.accounts != nil {
		if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
			_ = s.accounts.DeleteSession(c.Value)
		}
	}
	s.clearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAuthDeleteMe(w http.ResponseWriter, r *http.Request) {
	if s.accounts == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "accounts disabled"})
		return
	}
	u := s.currentUser(r)
	if u == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Anmeldung erforderlich"})
		return
	}
	if err := s.accounts.DeleteUser(u.ID); err != nil {
		if errors.Is(err, accounts.ErrUserNotFound) {
			s.clearSessionCookie(w, r)
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Konto konnte nicht gelöscht werden"})
		return
	}
	s.clearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleGoogleStart(w http.ResponseWriter, r *http.Request) {
	if !s.googleEnabled() {
		http.Redirect(w, r, "/unlock?err=google_disabled", http.StatusSeeOther)
		return
	}

	// Ensure CSRF state cookie is always set on the exact same origin as PUBLIC_BASE_URL callback
	// (fixes starting Google login from localhost:8002 SSH tunnel while callback goes to duel.slopgranate.de).
	if pub := strings.TrimRight(strings.TrimSpace(s.publicBaseURL), "/"); pub != "" {
		if u, err := url.Parse(pub); err == nil && u.Host != "" && !strings.EqualFold(u.Host, r.Host) {
			http.Redirect(w, r, pub+"/api/auth/google/start", http.StatusFound)
			return
		}
	}

	rawState := make([]byte, 24)
	if _, err := rand.Read(rawState); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	state := hex.EncodeToString(rawState)

	http.SetCookie(w, &http.Cookie{
		Name:     oauthStateCookieName,
		Value:    state,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.isSecureRequest(r),
		MaxAge:   600,
	})

	redirectURI := s.baseURL(r) + "/api/auth/google/callback"
	q := url.Values{
		"client_id":     {s.googleClientID},
		"redirect_uri":  {redirectURI},
		"response_type": {"code"},
		"scope":         {"openid email profile"},
		"state":         {state},
		"prompt":        {"select_account"},
	}
	http.Redirect(w, r, s.googleAuthEndpoint()+"?"+q.Encode(), http.StatusFound)
}

func (s *Server) handleGoogleCallback(w http.ResponseWriter, r *http.Request) {
	// Always clear OAuth state cookie on callback
	http.SetCookie(w, &http.Cookie{
		Name:     oauthStateCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.isSecureRequest(r),
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})

	if !s.googleEnabled() {
		http.Redirect(w, r, "/unlock?err=google_disabled", http.StatusSeeOther)
		return
	}

	if oauthErr := r.URL.Query().Get("error"); oauthErr != "" {
		log.Printf("google oauth callback returned error=%q desc=%q", oauthErr, r.URL.Query().Get("error_description"))
		http.Redirect(w, r, "/unlock?err=google_failed", http.StatusSeeOther)
		return
	}

	stateParam := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")
	stateCookie, err := r.Cookie(oauthStateCookieName)
	if err != nil || stateParam == "" || code == "" || !hmac.Equal([]byte(stateCookie.Value), []byte(stateParam)) {
		log.Printf("google oauth state check failed: cookie_err=%v has_state=%v has_code=%v host=%s", err, stateParam != "", code != "", r.Host)
		http.Redirect(w, r, "/unlock?err=google_failed", http.StatusSeeOther)
		return
	}

	// 1. Exchange authorization code for access token
	redirectURI := s.baseURL(r) + "/api/auth/google/callback"
	form := url.Values{
		"code":          {code},
		"client_id":     {s.googleClientID},
		"client_secret": {s.googleClientSecret},
		"redirect_uri":  {redirectURI},
		"grant_type":    {"authorization_code"},
	}
	tokenReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, s.googleTokenEndpoint(), strings.NewReader(form.Encode()))
	if err != nil {
		http.Redirect(w, r, "/unlock?err=google_failed", http.StatusSeeOther)
		return
	}
	tokenReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	tokenResp, err := s.httpClient().Do(tokenReq)
	if err != nil {
		log.Printf("google oauth token exchange error: %v", err)
		http.Redirect(w, r, "/unlock?err=google_failed", http.StatusSeeOther)
		return
	}
	defer tokenResp.Body.Close()

	if tokenResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(tokenResp.Body, 512))
		log.Printf("google oauth token status=%d body=%s", tokenResp.StatusCode, string(body))
		http.Redirect(w, r, "/unlock?err=google_failed", http.StatusSeeOther)
		return
	}

	var tokenPayload struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(tokenResp.Body, 1<<16)).Decode(&tokenPayload); err != nil || tokenPayload.AccessToken == "" {
		log.Printf("google oauth token decode failed: err=%v has_access_token=%v", err, tokenPayload.AccessToken != "")
		http.Redirect(w, r, "/unlock?err=google_failed", http.StatusSeeOther)
		return
	}

	// 2. Fetch Google OpenID userinfo
	uiReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, s.googleUserinfoEndpoint(), nil)
	if err != nil {
		http.Redirect(w, r, "/unlock?err=google_failed", http.StatusSeeOther)
		return
	}
	uiReq.Header.Set("Authorization", "Bearer "+tokenPayload.AccessToken)

	uiResp, err := s.httpClient().Do(uiReq)
	if err != nil {
		log.Printf("google oauth userinfo error: %v", err)
		http.Redirect(w, r, "/unlock?err=google_failed", http.StatusSeeOther)
		return
	}
	defer uiResp.Body.Close()

	if uiResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(uiResp.Body, 256))
		log.Printf("google oauth userinfo status=%d body=%s", uiResp.StatusCode, string(body))
		http.Redirect(w, r, "/unlock?err=google_failed", http.StatusSeeOther)
		return
	}

	var info struct {
		Sub     string `json:"sub"`
		Email   string `json:"email"`
		Name    string `json:"name"`
		Picture string `json:"picture"`
	}
	if err := json.NewDecoder(io.LimitReader(uiResp.Body, 1<<16)).Decode(&info); err != nil || strings.TrimSpace(info.Sub) == "" {
		log.Printf("google oauth userinfo decode failed: err=%v has_sub=%v", err, strings.TrimSpace(info.Sub) != "")
		http.Redirect(w, r, "/unlock?err=google_failed", http.StatusSeeOther)
		return
	}

	// 3. Anti-spam gate when SITE_PASSCODE is active
	if s.passcode != "" {
		allowed := s.accounts.HasUserByGoogleOrEmail(info.Sub, info.Email) ||
			s.hasPasscodeCookie(r) ||
			s.hasGuestCookie(r) ||
			s.isGoogleEmailAllowed(info.Email)
		if !allowed {
			log.Printf("google oauth denied by allowlist gate (allowed_count=%d)", len(s.googleAllowedEmails))
			http.Redirect(w, r, "/unlock?err=google_denied", http.StatusSeeOther)
			return
		}
	}

	user, err := s.accounts.UpsertGoogleUser(info.Sub, info.Email, info.Name, info.Picture)
	if err != nil {
		log.Printf("google oauth upsert error: %v", err)
		http.Redirect(w, r, "/unlock?err=google_failed", http.StatusSeeOther)
		return
	}

	tok, err := s.accounts.CreateSession(user.ID, sessionTTL)
	if err != nil {
		log.Printf("google oauth create session error: %v", err)
		http.Redirect(w, r, "/unlock?err=google_failed", http.StatusSeeOther)
		return
	}
	s.setSessionCookie(w, r, tok)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// ---------------- Stats & Leaderboard HTTP Handlers ----------------

func (s *Server) handleStatsMe(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if u == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Anmeldung erforderlich"})
		return
	}
	stats, err := s.accounts.GetUserStats(u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	history, err := s.accounts.GetHistory(u.ID, 50)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	favorites, err := s.accounts.GetFavorites(u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"stats":     stats,
		"history":   history,
		"favorites": favorites,
	})
}

func (s *Server) handleStatsFavoritesPut(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if u == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Anmeldung erforderlich"})
		return
	}
	var req struct {
		Favorites []string `json:"favorites"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<15)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Ungültige Anfrage"})
		return
	}
	if err := s.accounts.SetFavorites(u.ID, req.Favorites); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleStatsLeaderboard(w http.ResponseWriter, r *http.Request) {
	if s.accounts == nil {
		writeJSON(w, http.StatusOK, accounts.LeaderboardResponse{
			Players:  []accounts.LeaderboardEntry{},
			TopDecks: []accounts.DeckStat{},
		})
		return
	}
	lb, err := s.accounts.GetLeaderboard(25)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, lb)
}

func (s *Server) renderUnlockHTML(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	errMsg := ""
	switch r.URL.Query().Get("err") {
	case "1":
		errMsg = `<p class="err">Falscher Zugangscode / Invalid passcode</p>`
	case "rate_limit":
		errMsg = `<p class="err">Zu viele Versuche. Bitte warte 5 Minuten.</p>`
	case "google_denied":
		errMsg = `<p class="err">Dieses Google-Konto ist noch nicht freigeschaltet. Bitte zuerst einmal mit dem Zugangscode anmelden oder über einen PvP-Einladungslink beitreten.</p>`
	case "google_failed":
		errMsg = `<p class="err">Google-Anmeldung fehlgeschlagen. Bitte erneut versuchen.</p>`
	case "google_disabled":
		errMsg = `<p class="err">Google-Anmeldung ist auf diesem Server nicht aktiviert.</p>`
	}

	googleBlock := ""
	if s.googleEnabled() {
		googleBlock = `
<div class="divider"><span>oder</span></div>
<a class="google-btn" href="/api/auth/google/start">
  <svg width="18" height="18" viewBox="0 0 24 24" aria-hidden="true"><path fill="#EA4335" d="M12 10.2v3.9h5.5c-.2 1.3-1.5 3.8-5.5 3.8-3.3 0-6-2.7-6-6s2.7-6 6-6c1.9 0 3.1.8 3.9 1.5l2.7-2.6C16.9 3.2 14.7 2.2 12 2.2 6.6 2.2 2.2 6.6 2.2 12S6.6 21.8 12 21.8c6.9 0 9.6-4.8 9.6-7.3 0-.5-.1-.9-.1-1.3H12z"/></svg>
  <span>Mit Google anmelden</span>
</a>`
	}

	accountBlock := ""
	if s.accounts != nil {
		accountBlock = `
<details class="acct">
  <summary>Mit Konto anmelden</summary>
  <form id="login-form" class="acct-form">
    <p id="login-err" class="err" style="display:none;"></p>
    <input id="login-user" name="username" type="text" placeholder="Benutzername oder E-Mail" autocomplete="username" required>
    <input id="login-pass" name="password" type="password" placeholder="Passwort" autocomplete="current-password" required>
    <button type="submit" class="btn-secondary">Anmelden</button>
  </form>
</details>
<script>
document.getElementById('login-form').addEventListener('submit', async function(e) {
  e.preventDefault();
  const errEl = document.getElementById('login-err');
  errEl.style.display = 'none';
  try {
    const res = await fetch('/api/auth/login', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({
        username: document.getElementById('login-user').value,
        password: document.getElementById('login-pass').value
      })
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      errEl.textContent = data.error || 'Anmeldung fehlgeschlagen';
      errEl.style.display = 'block';
      return;
    }
    window.location.href = '/';
  } catch (err) {
    errEl.textContent = 'Netzwerkfehler';
    errEl.style.display = 'block';
  }
});
</script>`
	}

	fmt.Fprintf(w, `<!doctype html><html lang="de"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover"><meta name="robots" content="noindex,nofollow"><meta name="theme-color" content="#080d1a"><link rel="manifest" href="/manifest.json"><link rel="icon" type="image/svg+xml" href="/icon.svg"><link rel="apple-touch-icon" href="/apple-touch-icon.png"><title>YGO-DUEL — Unlock</title>
<style>
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#0b1020;color:#e5e7eb;font-family:system-ui,sans-serif;padding:16px;box-sizing:border-box;}
.card{background:#131b31;border:1px solid #2a3759;padding:28px;border-radius:16px;width:min(380px,100%%);box-shadow:0 20px 50px rgba(0,0,0,.45);}
h1{margin:0 0 8px;font-size:22px;color:#fbbf24;}
p{margin:0 0 16px;color:#94a3b8;font-size:14px;line-height:1.45;}
p.err{color:#f87171;margin-bottom:12px;}
input{width:100%%;box-sizing:border-box;padding:12px;border-radius:10px;border:1px solid #334155;background:#0b1020;color:#fff;font-size:15px;margin-bottom:12px;}
button{width:100%%;padding:12px;border-radius:10px;border:0;background:linear-gradient(135deg,#f59e0b,#d97706);color:#0b1020;font-weight:700;font-size:15px;cursor:pointer;}
.btn-secondary{background:#1e293b;color:#f8fafc;border:1px solid #475569;}
.divider{display:flex;align-items:center;gap:10px;margin:18px 0 14px;color:#64748b;font-size:12px;text-transform:uppercase;letter-spacing:.08em;}
.divider::before,.divider::after{content:"";flex:1;height:1px;background:#263352;}
.google-btn{display:flex;align-items:center;justify-content:center;gap:10px;width:100%%;box-sizing:border-box;padding:11px 14px;border-radius:10px;background:#ffffff;color:#111827;text-decoration:none;font-weight:600;font-size:14px;border:1px solid #cbd5e1;}
.google-btn:hover{background:#f1f5f9;}
.acct{margin-top:16px;border-top:1px solid #263352;padding-top:12px;}
.acct summary{cursor:pointer;color:#94a3b8;font-size:13px;user-select:none;text-align:center;}
.acct-form{margin-top:12px;}
</style></head><body><div class="card"><h1>YGO-DUEL</h1><p>Privater Trading-Card Simulator (YGO-DUEL) — Zugangscode eingeben</p>%s<form method="POST" action="/unlock"><input name="passcode" type="password" placeholder="Passcode" required><button type="submit">Freischalten</button></form>%s%s</div></body></html>`, errMsg, googleBlock, accountBlock)
}
