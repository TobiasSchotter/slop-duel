package accounts

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidUsername    = errors.New("Benutzername muss 3-24 Zeichen lang sein (a-z, 0-9, _, ., -)")
	ErrInvalidPassword    = errors.New("Passwort muss mindestens 6 Zeichen lang sein")
	ErrPasswordTooLong    = errors.New("Passwort darf maximal 72 Zeichen lang sein")
	ErrUsernameTaken      = errors.New("Benutzername ist bereits vergeben")
	ErrInvalidCredentials = errors.New("Ungültiger Benutzername oder Passwort")
	ErrSessionNotFound    = errors.New("Sitzung nicht gefunden oder abgelaufen")
	ErrUserNotFound       = errors.New("Benutzer nicht gefunden")
)

var usernameRe = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,24}$`)

const defaultBcryptCost = 11

// Precomputed dummy bcrypt hash (cost 11) used to equalize timing when a user is not found.
var dummyBcryptHash = func() []byte {
	h, err := bcrypt.GenerateFromPassword([]byte("ygo-duel-dummy-timing-secret"), bcrypt.MinCost)
	if err != nil {
		return []byte("$2a$04$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZ01234")
	}
	return h
}()

// User represents a registered local or Google OAuth user account.
type User struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email,omitempty"`
	AvatarURL   string `json:"avatar_url,omitempty"`
	HasGoogle   bool   `json:"has_google"`
	Elo         int    `json:"elo"`
	CreatedAt   int64  `json:"created_at"`
}

// MatchRecord represents one recorded solo or PvP match for a user.
type MatchRecord struct {
	ID             int64  `json:"id"`
	UserID         int64  `json:"-"`
	Mode           string `json:"mode"`         // "bot" | "pvp"
	MatchFormat    string `json:"match_format"` // "bo1" | "bo3"
	SeriesScore    string `json:"series_score,omitempty"`
	OpponentName   string `json:"opponent_name"`
	OpponentUserID int64  `json:"-"`
	MyDeckID       string `json:"my_deck_id"`
	MyDeckName     string `json:"my_deck_name"`
	OppDeckID      string `json:"opp_deck_id,omitempty"`
	OppDeckName    string `json:"opp_deck_name,omitempty"`
	Difficulty     string `json:"difficulty,omitempty"`
	Result         string `json:"result"` // "win" | "loss" | "draw"
	Turns          int    `json:"turns"`
	MyLP           int    `json:"my_lp"`
	OppLP          int    `json:"opp_lp"`
	WinReasonDE    string `json:"win_reason_de"`
	WinReasonEN    string `json:"win_reason_en"`
	EloDelta       int    `json:"elo_delta,omitempty"`
	PlayedAt       int64  `json:"played_at"`
}

// DeckStat summarizes win/loss performance for a specific deck.
type DeckStat struct {
	DeckID   string  `json:"deck_id"`
	DeckName string  `json:"deck_name"`
	Games    int     `json:"games"`
	Wins     int     `json:"wins"`
	Losses   int     `json:"losses"`
	Draws    int     `json:"draws"`
	Winrate  float64 `json:"winrate"`
}

// UserStats summarizes a user's lifetime stats, streaks, Elo, and per-deck breakdown.
type UserStats struct {
	TotalGames    int        `json:"total_games"`
	Wins          int        `json:"wins"`
	Losses        int        `json:"losses"`
	Draws         int        `json:"draws"`
	Winrate       float64    `json:"winrate"`
	PvPGames      int        `json:"pvp_games"`
	PvPWins       int        `json:"pvp_wins"`
	BotGames      int        `json:"bot_games"`
	BotWins       int        `json:"bot_wins"`
	CurrentStreak int        `json:"current_streak"`
	BestStreak    int        `json:"best_streak"`
	Elo           int        `json:"elo"`
	Decks         []DeckStat `json:"decks"`
}

// LeaderboardEntry is a single player row on the public leaderboard.
type LeaderboardEntry struct {
	Rank        int     `json:"rank"`
	UserID      int64   `json:"user_id"`
	Username    string  `json:"username"`
	DisplayName string  `json:"display_name"`
	AvatarURL   string  `json:"avatar_url,omitempty"`
	Elo         int     `json:"elo"`
	PvPWins     int     `json:"pvp_wins"`
	PvPLosses   int     `json:"pvp_losses"`
	TotalWins   int     `json:"total_wins"`
	TotalGames  int     `json:"total_games"`
	Winrate     float64 `json:"winrate"`
}

// LeaderboardResponse is returned by GET /api/stats/leaderboard.
type LeaderboardResponse struct {
	Players  []LeaderboardEntry `json:"players"`
	TopDecks []DeckStat         `json:"top_decks"`
}

const sessionCacheTTL = 60 * time.Second

type cachedSession struct {
	user      User
	expiresAt int64
	cachedAt  time.Time
}

// Store persists user accounts, sessions, match history, and preferences in SQLite.
type Store struct {
	db         *sql.DB
	bcryptCost int

	sessMu    sync.RWMutex
	sessCache map[string]cachedSession
}

// Open opens or creates the SQLite accounts database with WAL mode and schema migrations.
func Open(dbPath string) (*Store, error) {
	if dbPath == "" {
		dbPath = "data/users.db"
	}
	if dbPath != ":memory:" && !strings.HasPrefix(dbPath, "file:") {
		if dir := filepath.Dir(dbPath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create db dir: %w", err)
			}
		}
	}

	dsn := dbPath
	if strings.Contains(dsn, "?") {
		dsn += "&_busy_timeout=5000&_foreign_keys=on"
	} else {
		dsn += "?_busy_timeout=5000&_foreign_keys=on"
	}

	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, err
	}
	// SQLite WAL works best with a modest connection pool; single writer prevents SQLITE_BUSY under races.
	db.SetMaxOpenConns(1)

	_, err = db.Exec(`
		PRAGMA journal_mode = WAL;
		PRAGMA foreign_keys = ON;

		CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT NOT NULL UNIQUE COLLATE NOCASE,
			display_name TEXT NOT NULL,
			email TEXT UNIQUE COLLATE NOCASE,
			avatar_url TEXT NOT NULL DEFAULT '',
			google_sub TEXT UNIQUE,
			password_hash TEXT NOT NULL DEFAULT '',
			elo INTEGER NOT NULL DEFAULT 1000,
			created_at INTEGER NOT NULL
		);

		CREATE TABLE IF NOT EXISTS sessions (
			token_hash TEXT PRIMARY KEY,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			expires_at INTEGER NOT NULL,
			created_at INTEGER NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id);

		CREATE TABLE IF NOT EXISTS matches (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			mode TEXT NOT NULL,
			match_format TEXT NOT NULL DEFAULT 'bo1',
			series_score TEXT NOT NULL DEFAULT '',
			opponent_name TEXT NOT NULL,
			opponent_user_id INTEGER,
			my_deck_id TEXT NOT NULL,
			my_deck_name TEXT NOT NULL,
			opp_deck_id TEXT NOT NULL DEFAULT '',
			opp_deck_name TEXT NOT NULL DEFAULT '',
			difficulty TEXT NOT NULL DEFAULT '',
			result TEXT NOT NULL,
			turns INTEGER NOT NULL DEFAULT 0,
			my_lp INTEGER NOT NULL DEFAULT 0,
			opp_lp INTEGER NOT NULL DEFAULT 0,
			win_reason_de TEXT NOT NULL DEFAULT '',
			win_reason_en TEXT NOT NULL DEFAULT '',
			elo_delta INTEGER NOT NULL DEFAULT 0,
			played_at INTEGER NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_matches_user_played ON matches(user_id, played_at DESC);

		CREATE TABLE IF NOT EXISTS user_prefs (
			user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			favorites_json TEXT NOT NULL DEFAULT '[]',
			updated_at INTEGER NOT NULL
		);
	`)
	if err != nil {
		db.Close()
		return nil, err
	}

	return &Store{
		db:         db,
		bcryptCost: defaultBcryptCost,
		sessCache:  make(map[string]cachedSession),
	}, nil
}

func (s *Store) evictSessionHash(tokenHash string) {
	s.sessMu.Lock()
	delete(s.sessCache, tokenHash)
	s.sessMu.Unlock()
}

func (s *Store) evictUserSessions(userID int64) {
	s.sessMu.Lock()
	for h, entry := range s.sessCache {
		if entry.user.ID == userID {
			delete(s.sessCache, h)
		}
	}
	s.sessMu.Unlock()
}

// Close closes the underlying SQLite connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func sanitizeDisplayName(name, fallback string) string {
	n := strings.TrimSpace(name)
	if n == "" {
		n = fallback
	}
	runes := []rune(n)
	if len(runes) > 32 {
		runes = runes[:32]
	}
	return string(runes)
}

func calcWinrate(wins, games int) float64 {
	if games <= 0 {
		return 0
	}
	return math.Round(float64(wins)*1000.0/float64(games)) / 10.0
}

func sha256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func nullStr(s string) sql.NullString {
	s = strings.TrimSpace(s)
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

func scanUser(row interface{ Scan(...any) error }) (*User, error) {
	var u User
	var email, googleSub sql.NullString
	err := row.Scan(
		&u.ID, &u.Username, &u.DisplayName, &email, &u.AvatarURL, &googleSub, &u.Elo, &u.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	if email.Valid {
		u.Email = email.String
	}
	u.HasGoogle = googleSub.Valid && googleSub.String != ""
	return &u, nil
}

// GetUserByID fetches a user by primary key.
func (s *Store) GetUserByID(id int64) (*User, error) {
	row := s.db.QueryRow(`
		SELECT id, username, display_name, email, avatar_url, google_sub, elo, created_at
		FROM users WHERE id = ?
	`, id)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	return u, err
}

// RegisterLocal creates a new local username/password account.
func (s *Store) RegisterLocal(username, displayName, password string) (*User, error) {
	username = strings.TrimSpace(username)
	if !usernameRe.MatchString(username) {
		return nil, ErrInvalidUsername
	}
	if len(password) < 6 {
		return nil, ErrInvalidPassword
	}
	if len(password) > 72 {
		return nil, ErrPasswordTooLong
	}

	disp := sanitizeDisplayName(displayName, username)
	cost := s.bcryptCost
	if cost < bcrypt.MinCost {
		cost = defaultBcryptCost
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return nil, err
	}

	now := time.Now().Unix()
	res, err := s.db.Exec(`
		INSERT INTO users (username, display_name, email, avatar_url, google_sub, password_hash, elo, created_at)
		VALUES (?, ?, NULL, '', NULL, ?, 1000, ?)
	`, username, disp, string(hash), now)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, ErrUsernameTaken
		}
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &User{
		ID:          id,
		Username:    username,
		DisplayName: disp,
		HasGoogle:   false,
		Elo:         1000,
		CreatedAt:   now,
	}, nil
}

// LoginLocal verifies a local account by username or email using constant-time bcrypt comparison.
func (s *Store) LoginLocal(username, password string) (*User, error) {
	ident := strings.TrimSpace(username)
	if ident == "" || password == "" {
		_ = bcrypt.CompareHashAndPassword(dummyBcryptHash, []byte(password))
		return nil, ErrInvalidCredentials
	}

	var u User
	var email, googleSub sql.NullString
	var pwHash string
	err := s.db.QueryRow(`
		SELECT id, username, display_name, email, avatar_url, google_sub, password_hash, elo, created_at
		FROM users
		WHERE username = ? OR email = ?
		LIMIT 1
	`, ident, ident).Scan(
		&u.ID, &u.Username, &u.DisplayName, &email, &u.AvatarURL, &googleSub, &pwHash, &u.Elo, &u.CreatedAt,
	)
	if err != nil || pwHash == "" {
		_ = bcrypt.CompareHashAndPassword(dummyBcryptHash, []byte(password))
		return nil, ErrInvalidCredentials
	}
	if err := bcrypt.CompareHashAndPassword([]byte(pwHash), []byte(password)); err != nil {
		return nil, ErrInvalidCredentials
	}
	if email.Valid {
		u.Email = email.String
	}
	u.HasGoogle = googleSub.Valid && googleSub.String != ""
	return &u, nil
}

// HasUserByGoogleOrEmail reports whether a user already exists with the given Google sub or email.
func (s *Store) HasUserByGoogleOrEmail(sub, email string) bool {
	sub = strings.TrimSpace(sub)
	email = strings.TrimSpace(email)
	var id int64
	if sub != "" {
		if err := s.db.QueryRow(`SELECT id FROM users WHERE google_sub = ? LIMIT 1`, sub).Scan(&id); err == nil {
			return true
		}
	}
	if email != "" {
		if err := s.db.QueryRow(`SELECT id FROM users WHERE email = ? LIMIT 1`, email).Scan(&id); err == nil {
			return true
		}
	}
	return false
}

func sanitizeBaseUsername(name string) string {
	var b strings.Builder
	prevSep := true
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevSep = false
		} else if (r == ' ' || r == '_' || r == '.' || r == '-') && !prevSep {
			b.WriteByte('_')
			prevSep = true
		}
	}
	out := strings.Trim(b.String(), "_.-")
	if len(out) > 18 {
		out = strings.TrimRight(out[:18], "_.-")
	}
	if len(out) >= 3 && usernameRe.MatchString(out) {
		return out
	}
	var rb [2]byte
	_, _ = rand.Read(rb[:])
	return "duelist_" + hex.EncodeToString(rb[:])
}

// UpsertGoogleUser looks up by google_sub, falls back to linking by email, or creates a new user.
func (s *Store) UpsertGoogleUser(sub, email, name, avatarURL string) (*User, error) {
	sub = strings.TrimSpace(sub)
	email = strings.TrimSpace(email)
	name = strings.TrimSpace(name)
	avatarURL = strings.TrimSpace(avatarURL)
	if sub == "" {
		return nil, errors.New("missing google sub")
	}

	// 1. Existing user by google_sub
	var existingID int64
	var curDisp, curAvatar string
	var curEmail sql.NullString
	err := s.db.QueryRow(`
		SELECT id, display_name, email, avatar_url FROM users WHERE google_sub = ? LIMIT 1
	`, sub).Scan(&existingID, &curDisp, &curEmail, &curAvatar)
	if err == nil {
		newAvatar := curAvatar
		if avatarURL != "" {
			newAvatar = avatarURL
		}
		newDisp := curDisp
		if newDisp == "" && name != "" {
			newDisp = sanitizeDisplayName(name, "Duelist")
		}
		if email != "" && (!curEmail.Valid || !strings.EqualFold(curEmail.String, email)) {
			// Best-effort email sync; ignore unique conflict if another row holds it.
			_, _ = s.db.Exec(`UPDATE users SET email = ? WHERE id = ?`, nullStr(email), existingID)
		}
		_, _ = s.db.Exec(`UPDATE users SET display_name = ?, avatar_url = ? WHERE id = ?`, newDisp, newAvatar, existingID)
		s.evictUserSessions(existingID)
		return s.GetUserByID(existingID)
	}

	// 2. Fallback link by email
	if email != "" {
		err = s.db.QueryRow(`
			SELECT id, display_name, avatar_url FROM users WHERE email = ? LIMIT 1
		`, email).Scan(&existingID, &curDisp, &curAvatar)
		if err == nil {
			newAvatar := curAvatar
			if avatarURL != "" {
				newAvatar = avatarURL
			}
			newDisp := curDisp
			if newDisp == "" && name != "" {
				newDisp = sanitizeDisplayName(name, "Duelist")
			}
			if _, err := s.db.Exec(`
				UPDATE users SET google_sub = ?, display_name = ?, avatar_url = ? WHERE id = ?
			`, sub, newDisp, newAvatar, existingID); err != nil {
				return nil, err
			}
			s.evictUserSessions(existingID)
			return s.GetUserByID(existingID)
		}
	}

	// 3. Create new user with a unique privacy-preserving username (never expose raw email prefix)
	base := sanitizeBaseUsername(name)
	disp := sanitizeDisplayName(name, base)
	now := time.Now().Unix()

	for attempt := 0; attempt < 32; attempt++ {
		candidate := base
		if attempt > 0 && attempt < 16 {
			candidate = fmt.Sprintf("%s%d", base, attempt+1)
		} else if attempt >= 16 {
			var rb [3]byte
			_, _ = rand.Read(rb[:])
			candidate = fmt.Sprintf("%s_%s", base[:min(len(base), 16)], hex.EncodeToString(rb[:]))
		}
		if len(candidate) > 24 {
			candidate = candidate[:24]
		}

		res, err := s.db.Exec(`
			INSERT INTO users (username, display_name, email, avatar_url, google_sub, password_hash, elo, created_at)
			VALUES (?, ?, ?, ?, ?, '', 1000, ?)
		`, candidate, disp, nullStr(email), avatarURL, sub, now)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "users.username") {
				continue
			}
			return nil, err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, err
		}
		return s.GetUserByID(id)
	}
	return nil, errors.New("could not allocate unique username")
}

// CreateSession generates a 32-byte random session token and stores its SHA-256 hash.
func (s *Store) CreateSession(userID int64, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = 30 * 24 * time.Hour
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	rawToken := hex.EncodeToString(raw)
	tokenHash := sha256Hex(rawToken)
	now := time.Now().Unix()
	exp := time.Now().Add(ttl).Unix()

	// Clean up expired sessions opportunistically
	_, _ = s.db.Exec(`DELETE FROM sessions WHERE expires_at <= ?`, now)

	_, err := s.db.Exec(`
		INSERT INTO sessions (token_hash, user_id, expires_at, created_at)
		VALUES (?, ?, ?, ?)
	`, tokenHash, userID, exp, now)
	if err != nil {
		return "", err
	}
	return rawToken, nil
}

// GetUserBySession resolves an active session token to its User (cached in-memory for 60s).
func (s *Store) GetUserBySession(rawToken string) (*User, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return nil, ErrSessionNotFound
	}
	tokenHash := sha256Hex(rawToken)
	nowTime := time.Now()
	now := nowTime.Unix()

	s.sessMu.RLock()
	if entry, ok := s.sessCache[tokenHash]; ok {
		if nowTime.Sub(entry.cachedAt) < sessionCacheTTL && entry.expiresAt > now {
			u := entry.user
			s.sessMu.RUnlock()
			return &u, nil
		}
	}
	s.sessMu.RUnlock()

	var u User
	var email, googleSub sql.NullString
	var expiresAt int64
	err := s.db.QueryRow(`
		SELECT u.id, u.username, u.display_name, u.email, u.avatar_url, u.google_sub, u.elo, u.created_at, s.expires_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ?
		LIMIT 1
	`, tokenHash, now).Scan(
		&u.ID, &u.Username, &u.DisplayName, &email, &u.AvatarURL, &googleSub, &u.Elo, &u.CreatedAt, &expiresAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		s.evictSessionHash(tokenHash)
		return nil, ErrSessionNotFound
	}
	if err != nil {
		return nil, err
	}
	if email.Valid {
		u.Email = email.String
	}
	u.HasGoogle = googleSub.Valid && googleSub.String != ""

	s.sessMu.Lock()
	if len(s.sessCache) > 2048 {
		for h, entry := range s.sessCache {
			if nowTime.Sub(entry.cachedAt) >= sessionCacheTTL || entry.expiresAt <= now {
				delete(s.sessCache, h)
			}
		}
	}
	s.sessCache[tokenHash] = cachedSession{
		user:      u,
		expiresAt: expiresAt,
		cachedAt:  nowTime,
	}
	s.sessMu.Unlock()

	return &u, nil
}

// DeleteSession revokes a session token and evicts it from the in-memory session cache.
func (s *Store) DeleteSession(rawToken string) error {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return nil
	}
	tokenHash := sha256Hex(rawToken)
	_, err := s.db.Exec(`DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	s.evictSessionHash(tokenHash)
	return err
}

// DeleteUser permanently deletes a user account and cascades sessions, matches, and preferences (GDPR Art. 17).
func (s *Store) DeleteUser(userID int64) error {
	if userID <= 0 {
		return ErrUserNotFound
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if _, err = tx.Exec(`UPDATE matches SET opponent_user_id = NULL WHERE opponent_user_id = ?`, userID); err != nil {
		return err
	}
	var res sql.Result
	res, err = tx.Exec(`DELETE FROM users WHERE id = ?`, userID)
	if err != nil {
		return err
	}
	if n, rerr := res.RowsAffected(); rerr == nil && n == 0 {
		_ = tx.Rollback()
		return ErrUserNotFound
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.evictUserSessions(userID)
	return nil
}

// RecordMatch persists a completed Bot or PvP match record for a user.
func (s *Store) RecordMatch(m MatchRecord) (int64, error) {
	if m.UserID <= 0 {
		return 0, errors.New("user_id required")
	}
	if m.MatchFormat == "" {
		m.MatchFormat = "bo1"
	}
	if m.PlayedAt <= 0 {
		m.PlayedAt = time.Now().Unix()
	}
	var oppID sql.NullInt64
	if m.OpponentUserID > 0 {
		oppID = sql.NullInt64{Int64: m.OpponentUserID, Valid: true}
	}
	res, err := s.db.Exec(`
		INSERT INTO matches (
			user_id, mode, match_format, series_score, opponent_name, opponent_user_id,
			my_deck_id, my_deck_name, opp_deck_id, opp_deck_name, difficulty,
			result, turns, my_lp, opp_lp, win_reason_de, win_reason_en, elo_delta, played_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		m.UserID, m.Mode, m.MatchFormat, m.SeriesScore, m.OpponentName, oppID,
		m.MyDeckID, m.MyDeckName, m.OppDeckID, m.OppDeckName, m.Difficulty,
		m.Result, m.Turns, m.MyLP, m.OppLP, m.WinReasonDE, m.WinReasonEN, m.EloDelta, m.PlayedAt,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ApplyPvPElo updates Elo ratings for two logged-in PvP players (K=24, floor=100).
func (s *Store) ApplyPvPElo(winnerUserID, loserUserID int64, isDraw bool) (deltaWinner, deltaLoser int, err error) {
	if winnerUserID <= 0 || loserUserID <= 0 || winnerUserID == loserUserID {
		return 0, 0, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	var eloW, eloL int
	if err = tx.QueryRow(`SELECT elo FROM users WHERE id = ?`, winnerUserID).Scan(&eloW); err != nil {
		return 0, 0, err
	}
	if err = tx.QueryRow(`SELECT elo FROM users WHERE id = ?`, loserUserID).Scan(&eloL); err != nil {
		return 0, 0, err
	}

	const kFactor = 24.0
	expectedW := 1.0 / (1.0 + math.Pow(10.0, float64(eloL-eloW)/400.0))
	expectedL := 1.0 - expectedW

	scoreW, scoreL := 1.0, 0.0
	if isDraw {
		scoreW, scoreL = 0.5, 0.5
	}

	rawDeltaW := int(math.Round(kFactor * (scoreW - expectedW)))
	rawDeltaL := int(math.Round(kFactor * (scoreL - expectedL)))

	newW := eloW + rawDeltaW
	if newW < 100 {
		newW = 100
	}
	newL := eloL + rawDeltaL
	if newL < 100 {
		newL = 100
	}

	deltaWinner = newW - eloW
	deltaLoser = newL - eloL

	if _, err = tx.Exec(`UPDATE users SET elo = ? WHERE id = ?`, newW, winnerUserID); err != nil {
		return 0, 0, err
	}
	if _, err = tx.Exec(`UPDATE users SET elo = ? WHERE id = ?`, newL, loserUserID); err != nil {
		return 0, 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, 0, err
	}
	s.evictUserSessions(winnerUserID)
	s.evictUserSessions(loserUserID)
	return deltaWinner, deltaLoser, nil
}

// GetHistory returns a user's recent match records, newest first.
func (s *Store) GetHistory(userID int64, limit int) ([]MatchRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	rows, err := s.db.Query(`
		SELECT id, user_id, mode, match_format, series_score, opponent_name, opponent_user_id,
		       my_deck_id, my_deck_name, opp_deck_id, opp_deck_name, difficulty,
		       result, turns, my_lp, opp_lp, win_reason_de, win_reason_en, elo_delta, played_at
		FROM matches
		WHERE user_id = ?
		ORDER BY played_at DESC, id DESC
		LIMIT ?
	`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]MatchRecord, 0)
	for rows.Next() {
		var m MatchRecord
		var oppID sql.NullInt64
		if err := rows.Scan(
			&m.ID, &m.UserID, &m.Mode, &m.MatchFormat, &m.SeriesScore, &m.OpponentName, &oppID,
			&m.MyDeckID, &m.MyDeckName, &m.OppDeckID, &m.OppDeckName, &m.Difficulty,
			&m.Result, &m.Turns, &m.MyLP, &m.OppLP, &m.WinReasonDE, &m.WinReasonEN, &m.EloDelta, &m.PlayedAt,
		); err != nil {
			return nil, err
		}
		if oppID.Valid {
			m.OpponentUserID = oppID.Int64
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetUserStats computes aggregated stats, win streaks, Elo, and per-deck statistics for a user.
func (s *Store) GetUserStats(userID int64) (UserStats, error) {
	stats := UserStats{
		Decks: []DeckStat{},
	}
	if err := s.db.QueryRow(`SELECT elo FROM users WHERE id = ?`, userID).Scan(&stats.Elo); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return stats, ErrUserNotFound
		}
		return stats, err
	}

	rows, err := s.db.Query(`
		SELECT mode, my_deck_id, my_deck_name, result
		FROM matches
		WHERE user_id = ?
		ORDER BY played_at ASC, id ASC
	`, userID)
	if err != nil {
		return stats, err
	}
	defer rows.Close()

	deckMap := make(map[string]*DeckStat)
	streak := 0
	for rows.Next() {
		var mode, deckID, deckName, result string
		if err := rows.Scan(&mode, &deckID, &deckName, &result); err != nil {
			return stats, err
		}
		stats.TotalGames++
		if mode == "pvp" {
			stats.PvPGames++
		} else {
			stats.BotGames++
		}

		ds, ok := deckMap[deckID]
		if !ok {
			ds = &DeckStat{DeckID: deckID, DeckName: deckName}
			deckMap[deckID] = ds
		} else if deckName != "" {
			ds.DeckName = deckName
		}
		ds.Games++

		switch result {
		case "win":
			stats.Wins++
			if mode == "pvp" {
				stats.PvPWins++
			} else {
				stats.BotWins++
			}
			ds.Wins++
			streak++
			if streak > stats.BestStreak {
				stats.BestStreak = streak
			}
		case "loss":
			stats.Losses++
			ds.Losses++
			streak = 0
		default:
			stats.Draws++
			ds.Draws++
			streak = 0
		}
	}
	if err := rows.Err(); err != nil {
		return stats, err
	}

	stats.CurrentStreak = streak
	stats.Winrate = calcWinrate(stats.Wins, stats.TotalGames)

	decksOut := make([]DeckStat, 0, len(deckMap))
	for _, ds := range deckMap {
		ds.Winrate = calcWinrate(ds.Wins, ds.Games)
		decksOut = append(decksOut, *ds)
	}
	sort.Slice(decksOut, func(i, j int) bool {
		if decksOut[i].Games != decksOut[j].Games {
			return decksOut[i].Games > decksOut[j].Games
		}
		if decksOut[i].Wins != decksOut[j].Wins {
			return decksOut[i].Wins > decksOut[j].Wins
		}
		return decksOut[i].DeckName < decksOut[j].DeckName
	})
	stats.Decks = decksOut
	return stats, nil
}

// GetLeaderboard returns top players (with >= 1 recorded match) and top performing decks.
func (s *Store) GetLeaderboard(limit int) (LeaderboardResponse, error) {
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	resp := LeaderboardResponse{
		Players:  []LeaderboardEntry{},
		TopDecks: []DeckStat{},
	}

	rows, err := s.db.Query(`
		SELECT
			u.id,
			u.username,
			u.display_name,
			u.avatar_url,
			u.elo,
			SUM(CASE WHEN m.mode = 'pvp' AND m.result = 'win' THEN 1 ELSE 0 END) AS pvp_wins,
			SUM(CASE WHEN m.mode = 'pvp' AND m.result = 'loss' THEN 1 ELSE 0 END) AS pvp_losses,
			SUM(CASE WHEN m.result = 'win' THEN 1 ELSE 0 END) AS total_wins,
			COUNT(m.id) AS total_games
		FROM users u
		JOIN matches m ON m.user_id = u.id
		GROUP BY u.id
		HAVING COUNT(m.id) >= 1
		ORDER BY u.elo DESC, pvp_wins DESC, total_wins DESC, u.id ASC
		LIMIT ?
	`, limit)
	if err != nil {
		return resp, err
	}
	defer rows.Close()

	rank := 1
	for rows.Next() {
		var e LeaderboardEntry
		if err := rows.Scan(
			&e.UserID, &e.Username, &e.DisplayName, &e.AvatarURL, &e.Elo,
			&e.PvPWins, &e.PvPLosses, &e.TotalWins, &e.TotalGames,
		); err != nil {
			return resp, err
		}
		e.Rank = rank
		e.Winrate = calcWinrate(e.TotalWins, e.TotalGames)
		resp.Players = append(resp.Players, e)
		rank++
	}
	if err := rows.Err(); err != nil {
		return resp, err
	}

	dRows, err := s.db.Query(`
		SELECT
			my_deck_id,
			MAX(my_deck_name) AS deck_name,
			COUNT(*) AS games,
			SUM(CASE WHEN result = 'win' THEN 1 ELSE 0 END) AS wins,
			SUM(CASE WHEN result = 'loss' THEN 1 ELSE 0 END) AS losses,
			SUM(CASE WHEN result = 'draw' THEN 1 ELSE 0 END) AS draws
		FROM matches
		WHERE my_deck_id != ''
		GROUP BY my_deck_id
		HAVING COUNT(*) >= 1
	`)
	if err != nil {
		return resp, err
	}
	defer dRows.Close()

	topDecks := make([]DeckStat, 0)
	for dRows.Next() {
		var ds DeckStat
		if err := dRows.Scan(&ds.DeckID, &ds.DeckName, &ds.Games, &ds.Wins, &ds.Losses, &ds.Draws); err != nil {
			return resp, err
		}
		ds.Winrate = calcWinrate(ds.Wins, ds.Games)
		topDecks = append(topDecks, ds)
	}
	if err := dRows.Err(); err != nil {
		return resp, err
	}

	sort.Slice(topDecks, func(i, j int) bool {
		if topDecks[i].Winrate != topDecks[j].Winrate {
			return topDecks[i].Winrate > topDecks[j].Winrate
		}
		if topDecks[i].Games != topDecks[j].Games {
			return topDecks[i].Games > topDecks[j].Games
		}
		if topDecks[i].Wins != topDecks[j].Wins {
			return topDecks[i].Wins > topDecks[j].Wins
		}
		return topDecks[i].DeckName < topDecks[j].DeckName
	})
	if len(topDecks) > limit {
		topDecks = topDecks[:limit]
	}
	resp.TopDecks = topDecks
	return resp, nil
}

// GetFavorites returns the user's saved favorite deck IDs.
func (s *Store) GetFavorites(userID int64) ([]string, error) {
	var raw string
	err := s.db.QueryRow(`SELECT favorites_json FROM user_prefs WHERE user_id = ?`, userID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var favs []string
	if err := json.Unmarshal([]byte(raw), &favs); err != nil || favs == nil {
		return []string{}, nil
	}
	return favs, nil
}

// SetFavorites replaces the user's saved favorite deck IDs.
func (s *Store) SetFavorites(userID int64, favs []string) error {
	clean := make([]string, 0, len(favs))
	seen := make(map[string]struct{}, len(favs))
	for _, id := range favs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		clean = append(clean, id)
		if len(clean) >= 100 {
			break
		}
	}
	b, err := json.Marshal(clean)
	if err != nil {
		return err
	}
	now := time.Now().Unix()
	_, err = s.db.Exec(`
		INSERT INTO user_prefs (user_id, favorites_json, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET
			favorites_json = excluded.favorites_json,
			updated_at = excluded.updated_at
	`, userID, string(b), now)
	return err
}
