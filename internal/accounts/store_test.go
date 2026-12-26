package accounts

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "users.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	// Faster bcrypt in unit tests while still exercising real bcrypt hashing/verify
	st.bcryptCost = 4
	t.Cleanup(func() { st.Close() })
	return st
}

func TestRegisterLoginAndSessions(t *testing.T) {
	st := openTestStore(t)

	// Validation checks
	if _, err := st.RegisterLocal("ab", "Short", "secret123"); err != ErrInvalidUsername {
		t.Fatalf("expected ErrInvalidUsername for short name, got %v", err)
	}
	if _, err := st.RegisterLocal("bad name!", "Bad", "secret123"); err != ErrInvalidUsername {
		t.Fatalf("expected ErrInvalidUsername for spaces/bang, got %v", err)
	}
	if _, err := st.RegisterLocal("yugi_moto", "Yugi", "12345"); err != ErrInvalidPassword {
		t.Fatalf("expected ErrInvalidPassword, got %v", err)
	}

	// Register valid user
	u, err := st.RegisterLocal("Yugi_Moto", "Yugi Muto", "millennium99")
	if err != nil {
		t.Fatalf("RegisterLocal: %v", err)
	}
	if u.ID <= 0 || u.Username != "Yugi_Moto" || u.DisplayName != "Yugi Muto" || u.Elo != 1000 || u.HasGoogle {
		t.Fatalf("unexpected user: %+v", u)
	}

	// Duplicate username (case-insensitive)
	if _, err := st.RegisterLocal("yugi_moto", "Clone", "millennium99"); err != ErrUsernameTaken {
		t.Fatalf("expected ErrUsernameTaken, got %v", err)
	}

	// Login case-insensitive
	logged, err := st.LoginLocal("yugi_moto", "millennium99")
	if err != nil || logged.ID != u.ID {
		t.Fatalf("LoginLocal failed: u=%+v err=%v", logged, err)
	}

	// Wrong password & unknown user
	if _, err := st.LoginLocal("yugi_moto", "wrongpass"); err != ErrInvalidCredentials {
		t.Fatalf("expected ErrInvalidCredentials for bad password, got %v", err)
	}
	if _, err := st.LoginLocal("kaiba", "millennium99"); err != ErrInvalidCredentials {
		t.Fatalf("expected ErrInvalidCredentials for unknown user, got %v", err)
	}

	// Sessions
	tok, err := st.CreateSession(u.ID, time.Hour)
	if err != nil || len(tok) != 64 {
		t.Fatalf("CreateSession: tok=%q err=%v", tok, err)
	}
	resolved, err := st.GetUserBySession(tok)
	if err != nil || resolved.ID != u.ID {
		t.Fatalf("GetUserBySession: u=%+v err=%v", resolved, err)
	}
	if err := st.DeleteSession(tok); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if _, err := st.GetUserBySession(tok); err != ErrSessionNotFound {
		t.Fatalf("expected ErrSessionNotFound after logout, got %v", err)
	}

	// Expired session rejected
	expTok, err := st.CreateSession(u.ID, time.Hour)
	if err != nil {
		t.Fatalf("CreateSession exp: %v", err)
	}
	_, _ = st.db.Exec(`UPDATE sessions SET expires_at = ? WHERE token_hash = ?`, time.Now().Unix()-10, sha256Hex(expTok))
	if _, err := st.GetUserBySession(expTok); err != ErrSessionNotFound {
		t.Fatalf("expected ErrSessionNotFound for expired token, got %v", err)
	}
}

func TestGoogleUpsertAndEmailLink(t *testing.T) {
	st := openTestStore(t)

	if st.HasUserByGoogleOrEmail("sub-1", "seto@kaibacorp.com") {
		t.Fatalf("expected HasUserByGoogleOrEmail=false initially")
	}

	// First login creates account using sanitized name (never raw email prefix)
	g1, err := st.UpsertGoogleUser("sub-1", "private.mail@kaibacorp.com", "Seto Kaiba", "https://img/kaiba1.png")
	if err != nil {
		t.Fatalf("UpsertGoogleUser create: %v", err)
	}
	if !g1.HasGoogle || g1.Email != "private.mail@kaibacorp.com" || g1.Username != "seto_kaiba" || g1.AvatarURL != "https://img/kaiba1.png" {
		t.Fatalf("unexpected google user: %+v", g1)
	}
	if !st.HasUserByGoogleOrEmail("sub-1", "") || !st.HasUserByGoogleOrEmail("", "PRIVATE.MAIL@KAIBACORP.COM") {
		t.Fatalf("expected HasUserByGoogleOrEmail=true by sub and email")
	}

	// Re-login updates avatar and keeps same ID
	g1Again, err := st.UpsertGoogleUser("sub-1", "private.mail@kaibacorp.com", "Seto Kaiba", "https://img/kaiba2.png")
	if err != nil || g1Again.ID != g1.ID || g1Again.AvatarURL != "https://img/kaiba2.png" {
		t.Fatalf("UpsertGoogleUser relogin: %+v err=%v", g1Again, err)
	}

	// Username collision handled cleanly ("seto_kaiba" already taken -> "seto_kaiba2")
	g2, err := st.UpsertGoogleUser("sub-2", "other@example.com", "Seto Kaiba", "")
	if err != nil {
		t.Fatalf("UpsertGoogleUser collision: %v", err)
	}
	if g2.ID == g1.ID || g2.Username != "seto_kaiba2" {
		t.Fatalf("expected unique username seto_kaiba2, got %+v", g2)
	}

	// Missing/non-ASCII name falls back to random "duelist_xxxx" instead of exposing email prefix
	g3, err := st.UpsertGoogleUser("sub-3", "secretprefix@example.com", "", "")
	if err != nil {
		t.Fatalf("UpsertGoogleUser fallback: %v", err)
	}
	if !strings.HasPrefix(g3.Username, "duelist_") || strings.Contains(g3.Username, "secret") {
		t.Fatalf("expected privacy fallback duelist_xxxx, got %+v", g3)
	}

	// Fallback link by email onto an existing user without google_sub
	local, err := st.RegisterLocal("joey", "Joey Wheeler", "brooklyn123")
	if err != nil {
		t.Fatalf("RegisterLocal joey: %v", err)
	}
	_, _ = st.db.Exec(`UPDATE users SET email = ? WHERE id = ?`, "joey@duel.test", local.ID)
	linked, err := st.UpsertGoogleUser("sub-joey", "JOEY@duel.test", "Joey W", "https://img/joey.png")
	if err != nil || linked.ID != local.ID || !linked.HasGoogle || linked.AvatarURL != "https://img/joey.png" {
		t.Fatalf("expected google link to existing user %d, got %+v err=%v", local.ID, linked, err)
	}
}

func TestStatsStreaksEloLeaderboardAndFavorites(t *testing.T) {
	st := openTestStore(t)

	u1, _ := st.RegisterLocal("alpha", "Alpha", "pass123")
	u2, _ := st.RegisterLocal("beta", "Beta", "pass123")
	_, _ = st.RegisterLocal("idle_user", "Idle", "pass123") // 0 matches -> excluded from leaderboard

	// Elo calculation: equal players (1000 vs 1000) -> +12 / -12
	dw, dl, err := st.ApplyPvPElo(u1.ID, u2.ID, false)
	if err != nil || dw != 12 || dl != -12 {
		t.Fatalf("expected +12/-12 for equal Elo, got %d/%d err=%v", dw, dl, err)
	}
	u1Fresh, _ := st.GetUserByID(u1.ID)
	u2Fresh, _ := st.GetUserByID(u2.ID)
	if u1Fresh.Elo != 1012 || u2Fresh.Elo != 988 {
		t.Fatalf("unexpected updated Elo: u1=%d u2=%d", u1Fresh.Elo, u2Fresh.Elo)
	}

	// Elo floor at 100
	_, _ = st.db.Exec(`UPDATE users SET elo = 105 WHERE id = ?`, u2.ID)
	_, dlFloor, err := st.ApplyPvPElo(u1.ID, u2.ID, false)
	if err != nil {
		t.Fatalf("ApplyPvPElo floor: %v", err)
	}
	u2Floor, _ := st.GetUserByID(u2.ID)
	if u2Floor.Elo < 100 || dlFloor < -5 {
		t.Fatalf("expected Elo floored at 100, got elo=%d delta=%d", u2Floor.Elo, dlFloor)
	}
	// Restore clean Elo for leaderboard check
	_, _ = st.db.Exec(`UPDATE users SET elo = 1024 WHERE id = ?`, u1.ID)
	_, _ = st.db.Exec(`UPDATE users SET elo = 976 WHERE id = ?`, u2.ID)

	// Record match sequence for u1: W, W, W, L, W (best_streak=3, current_streak=1)
	baseT := time.Now().Unix() - 100
	matches := []MatchRecord{
		{UserID: u1.ID, Mode: "bot", MatchFormat: "bo1", OpponentName: "KI-Bot", MyDeckID: "deck-a", MyDeckName: "Blue-Eyes", Result: "win", Turns: 5, MyLP: 8000, OppLP: 0, PlayedAt: baseT + 1},
		{UserID: u1.ID, Mode: "bot", MatchFormat: "bo1", OpponentName: "KI-Bot", MyDeckID: "deck-a", MyDeckName: "Blue-Eyes", Result: "win", Turns: 6, MyLP: 6000, OppLP: 0, PlayedAt: baseT + 2},
		{UserID: u1.ID, Mode: "pvp", MatchFormat: "bo3", SeriesScore: "2-1", OpponentName: "Beta", OpponentUserID: u2.ID, MyDeckID: "deck-a", MyDeckName: "Blue-Eyes", Result: "win", Turns: 8, MyLP: 4200, OppLP: 0, EloDelta: 12, PlayedAt: baseT + 3},
		{UserID: u1.ID, Mode: "pvp", MatchFormat: "bo1", OpponentName: "Beta", OpponentUserID: u2.ID, MyDeckID: "deck-b", MyDeckName: "Dark Magician", Result: "loss", Turns: 4, MyLP: 0, OppLP: 7000, EloDelta: -12, PlayedAt: baseT + 4},
		{UserID: u1.ID, Mode: "bot", MatchFormat: "bo1", OpponentName: "KI-Bot", MyDeckID: "deck-b", MyDeckName: "Dark Magician", Result: "win", Turns: 7, MyLP: 5500, OppLP: 0, PlayedAt: baseT + 5},
	}
	for _, m := range matches {
		if _, err := st.RecordMatch(m); err != nil {
			t.Fatalf("RecordMatch: %v", err)
		}
	}
	// Record 1 loss for u2
	_, _ = st.RecordMatch(MatchRecord{
		UserID: u2.ID, Mode: "pvp", MatchFormat: "bo3", SeriesScore: "1-2",
		OpponentName: "Alpha", OpponentUserID: u1.ID,
		MyDeckID: "deck-c", MyDeckName: "Tenpai", Result: "loss", Turns: 8, PlayedAt: baseT + 3,
	})

	// Check History order (newest first)
	hist, err := st.GetHistory(u1.ID, 10)
	if err != nil || len(hist) != 5 {
		t.Fatalf("GetHistory: len=%d err=%v", len(hist), err)
	}
	if hist[0].PlayedAt != baseT+5 || hist[4].PlayedAt != baseT+1 {
		t.Fatalf("expected newest first order, got first=%d last=%d", hist[0].PlayedAt, hist[4].PlayedAt)
	}

	// Check UserStats
	stats, err := st.GetUserStats(u1.ID)
	if err != nil {
		t.Fatalf("GetUserStats: %v", err)
	}
	if stats.TotalGames != 5 || stats.Wins != 4 || stats.Losses != 1 || stats.Draws != 0 || stats.Winrate != 80 {
		t.Fatalf("unexpected totals: %+v", stats)
	}
	if stats.PvPGames != 2 || stats.PvPWins != 1 || stats.BotGames != 3 || stats.BotWins != 3 {
		t.Fatalf("unexpected mode split: %+v", stats)
	}
	if stats.BestStreak != 3 || stats.CurrentStreak != 1 || stats.Elo != 1024 {
		t.Fatalf("unexpected streaks/elo: %+v", stats)
	}
	if len(stats.Decks) != 2 || stats.Decks[0].DeckID != "deck-a" || stats.Decks[0].Games != 3 || stats.Decks[0].Winrate != 100 {
		t.Fatalf("unexpected deck stats: %+v", stats.Decks)
	}

	// Check Leaderboard
	lb, err := st.GetLeaderboard(10)
	if err != nil {
		t.Fatalf("GetLeaderboard: %v", err)
	}
	if len(lb.Players) != 2 {
		t.Fatalf("expected 2 players (excluding idle_user), got %d: %+v", len(lb.Players), lb.Players)
	}
	if lb.Players[0].Rank != 1 || lb.Players[0].Username != "alpha" || lb.Players[0].PvPWins != 1 || lb.Players[0].PvPLosses != 1 {
		t.Fatalf("unexpected rank 1: %+v", lb.Players[0])
	}
	if lb.Players[1].Rank != 2 || lb.Players[1].Username != "beta" {
		t.Fatalf("unexpected rank 2: %+v", lb.Players[1])
	}
	if len(lb.TopDecks) != 3 || lb.TopDecks[0].DeckID != "deck-a" || lb.TopDecks[0].Winrate != 100 {
		t.Fatalf("unexpected top_decks: %+v", lb.TopDecks)
	}

	// Check Favorites
	favs, err := st.GetFavorites(u1.ID)
	if err != nil || len(favs) != 0 {
		t.Fatalf("expected empty favorites initially, got %+v err=%v", favs, err)
	}
	if err := st.SetFavorites(u1.ID, []string{"deck-a", "deck-b", "deck-a", "  "}); err != nil {
		t.Fatalf("SetFavorites: %v", err)
	}
	favs, err = st.GetFavorites(u1.ID)
	if err != nil || len(favs) != 2 || favs[0] != "deck-a" || favs[1] != "deck-b" {
		t.Fatalf("unexpected saved favorites: %+v err=%v", favs, err)
	}
}

func TestDeleteUserAndSessionCacheEviction(t *testing.T) {
	st := openTestStore(t)

	u1, err := st.RegisterLocal("gdpr_user", "GDPR User", "secret123")
	if err != nil {
		t.Fatalf("RegisterLocal u1: %v", err)
	}
	u2, err := st.RegisterLocal("opponent_user", "Opponent", "secret123")
	if err != nil {
		t.Fatalf("RegisterLocal u2: %v", err)
	}

	tok1, err := st.CreateSession(u1.ID, time.Hour)
	if err != nil {
		t.Fatalf("CreateSession u1: %v", err)
	}
	tok2, err := st.CreateSession(u2.ID, time.Hour)
	if err != nil {
		t.Fatalf("CreateSession u2: %v", err)
	}

	// Populate in-memory session cache for both users
	got1, err := st.GetUserBySession(tok1)
	if err != nil || got1.Elo != 1000 {
		t.Fatalf("GetUserBySession u1: u=%+v err=%v", got1, err)
	}
	got2, err := st.GetUserBySession(tok2)
	if err != nil || got2.Elo != 1000 {
		t.Fatalf("GetUserBySession u2: u=%+v err=%v", got2, err)
	}
	// Verify cache entry exists
	st.sessMu.RLock()
	_, cached := st.sessCache[sha256Hex(tok1)]
	st.sessMu.RUnlock()
	if !cached {
		t.Fatalf("expected session to be cached in memory")
	}

	// ApplyPvPElo must evict cached sessions so fresh Elo is visible immediately
	if _, _, err := st.ApplyPvPElo(u1.ID, u2.ID, false); err != nil {
		t.Fatalf("ApplyPvPElo: %v", err)
	}
	got1AfterElo, err := st.GetUserBySession(tok1)
	if err != nil || got1AfterElo.Elo != 1012 {
		t.Fatalf("expected updated Elo 1012 after cache eviction, got %+v err=%v", got1AfterElo, err)
	}
	got2AfterElo, err := st.GetUserBySession(tok2)
	if err != nil || got2AfterElo.Elo != 988 {
		t.Fatalf("expected updated Elo 988 after cache eviction, got %+v err=%v", got2AfterElo, err)
	}

	// Seed matches & favorites for u1, plus an opponent match referencing u1
	_, _ = st.RecordMatch(MatchRecord{
		UserID: u1.ID, Mode: "pvp", OpponentName: "Opponent", OpponentUserID: u2.ID,
		MyDeckID: "deck-a", MyDeckName: "Blue-Eyes", Result: "win", Turns: 5,
	})
	_, _ = st.RecordMatch(MatchRecord{
		UserID: u2.ID, Mode: "pvp", OpponentName: "GDPR User", OpponentUserID: u1.ID,
		MyDeckID: "deck-b", MyDeckName: "Dark Magician", Result: "loss", Turns: 5,
	})
	if err := st.SetFavorites(u1.ID, []string{"deck-a"}); err != nil {
		t.Fatalf("SetFavorites: %v", err)
	}

	// DeleteUser must cascade sessions, matches, user_prefs AND evict session cache immediately
	if err := st.DeleteUser(u1.ID); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	if _, err := st.GetUserBySession(tok1); err != ErrSessionNotFound {
		t.Fatalf("expected ErrSessionNotFound after DeleteUser (cache must be evicted), got %v", err)
	}
	if _, err := st.GetUserByID(u1.ID); err != ErrUserNotFound {
		t.Fatalf("expected ErrUserNotFound after DeleteUser, got %v", err)
	}
	if hist, err := st.GetHistory(u1.ID, 10); err != nil || len(hist) != 0 {
		t.Fatalf("expected 0 cascaded matches for deleted user, got %d err=%v", len(hist), err)
	}
	if favs, err := st.GetFavorites(u1.ID); err != nil || len(favs) != 0 {
		t.Fatalf("expected 0 cascaded favorites for deleted user, got %+v err=%v", favs, err)
	}
	// Deleting non-existent user returns ErrUserNotFound
	if err := st.DeleteUser(u1.ID); err != ErrUserNotFound {
		t.Fatalf("expected ErrUserNotFound on second DeleteUser, got %v", err)
	}
	// u2's session and match remain intact (with opponent_user_id cleared)
	if u2Check, err := st.GetUserBySession(tok2); err != nil || u2Check.ID != u2.ID {
		t.Fatalf("expected u2 session to remain valid, got %+v err=%v", u2Check, err)
	}
	u2Hist, err := st.GetHistory(u2.ID, 10)
	if err != nil || len(u2Hist) != 1 || u2Hist[0].OpponentUserID != 0 {
		t.Fatalf("expected u2 match preserved with cleared opponent_user_id, got %+v err=%v", u2Hist, err)
	}
}
