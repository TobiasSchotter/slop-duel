import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  AlertCircle,
  Bot,
  Cloud,
  Flame,
  History,
  Layers,
  Loader2,
  LogIn,
  RefreshCw,
  Swords,
  Trash2,
  Trophy,
  User,
} from 'lucide-react';
import { fetchLeaderboard, fetchMyStats } from '../api';
import { computeGuestStats } from '../guestHistory';
import {
  AuthUser,
  cardArtUrl,
  Deck,
  DeckStat,
  Lang,
  LeaderboardEntry,
  LeaderboardResponse,
  MatchRecord,
  UserStats,
} from '../types';

interface Props {
  lang: Lang;
  user: AuthUser | null;
  decks: Deck[];
  guestHistory: MatchRecord[];
  onOpenAuth: () => void;
  onClearGuestHistory: () => void;
}

type SubTab = 'history' | 'decks' | 'leaderboard';
type ModeFilter = 'all' | 'pvp' | 'bot';

function getInitials(name?: string, username?: string): string {
  const src = (name || username || '?').trim();
  const parts = src.split(/\s+/).filter(Boolean);
  if (parts.length >= 2) {
    return (parts[0][0] + parts[1][0]).toUpperCase();
  }
  return src.slice(0, 2).toUpperCase();
}

/** Normalizes winrate to a 0..100 percentage regardless of whether backend sends 0..1 or 0..100. */
function normalizeWinrate(raw: number, wins: number, games: number): number {
  if (games <= 0) return 0;
  if (typeof raw === 'number' && Number.isFinite(raw)) {
    const expectedPct = (wins / games) * 100;
    if (raw > 0 && raw <= 1 && Math.abs(raw * 100 - expectedPct) < Math.abs(raw - expectedPct)) {
      return Math.round(raw * 1000) / 10;
    }
    return Math.max(0, Math.min(100, Math.round(raw * 10) / 10));
  }
  return Math.round((wins / games) * 1000) / 10;
}

function formatTimestamp(ts: number, lang: Lang): string {
  if (!ts) return '';
  const ms = ts < 1e12 ? ts * 1000 : ts;
  const diffSec = Math.floor((Date.now() - ms) / 1000);
  const isDE = lang === 'de';

  if (diffSec < 45) return isDE ? 'gerade eben' : 'just now';
  if (diffSec < 3600) {
    const mins = Math.max(1, Math.floor(diffSec / 60));
    return isDE ? `vor ${mins} Min.` : `${mins}m ago`;
  }
  if (diffSec < 86400) {
    const hrs = Math.floor(diffSec / 3600);
    return isDE ? `vor ${hrs} Std.` : `${hrs}h ago`;
  }
  if (diffSec < 7 * 86400) {
    const days = Math.floor(diffSec / 86400);
    return isDE ? `vor ${days} ${days === 1 ? 'Tag' : 'Tagen'}` : `${days}d ago`;
  }

  try {
    return new Intl.DateTimeFormat(isDE ? 'de-DE' : 'en-US', {
      day: '2-digit',
      month: '2-digit',
      year: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
    }).format(new Date(ms));
  } catch {
    return new Date(ms).toLocaleDateString();
  }
}

function formatDifficulty(diff: string | undefined, lang: Lang): string {
  if (!diff) return '';
  const d = diff.toLowerCase();
  if (lang === 'de') {
    if (d === 'beginner' || d === 'easy') return 'Anfänger';
    if (d === 'normal') return 'Normal';
    if (d === 'advanced' || d === 'hard') return 'Fortgeschritten';
    if (d === 'pro') return 'Pro';
  } else {
    if (d === 'beginner' || d === 'easy') return 'Beginner';
    if (d === 'normal') return 'Normal';
    if (d === 'advanced' || d === 'hard') return 'Advanced';
    if (d === 'pro') return 'Pro';
  }
  return diff;
}

const WinrateBar: React.FC<{ pct: number; games: number }> = ({ pct, games }) => {
  const clamped = Math.max(0, Math.min(100, pct));
  return (
    <div className="h-2 w-full rounded-full bg-slate-800/90 overflow-hidden border border-borderline/60">
      {games > 0 ? (
        <div className="flex h-full w-full">
          <div
            className="h-full bg-gradient-to-r from-emerald-500 to-emerald-400 transition-all duration-300"
            style={{ width: `${clamped}%` }}
          />
          <div
            className="h-full bg-rose-500/75 transition-all duration-300"
            style={{ width: `${Math.max(0, 100 - clamped)}%` }}
          />
        </div>
      ) : (
        <div className="h-full w-0" />
      )}
    </div>
  );
};

export const StatsView: React.FC<Props> = ({
  lang,
  user,
  decks,
  guestHistory,
  onOpenAuth,
  onClearGuestHistory,
}) => {
  const isDE = lang === 'de';
  const [subTab, setSubTab] = useState<SubTab>('history');
  const [modeFilter, setModeFilter] = useState<ModeFilter>('all');

  const [cloudStats, setCloudStats] = useState<UserStats | null>(null);
  const [cloudHistory, setCloudHistory] = useState<MatchRecord[]>([]);
  const [loadingStats, setLoadingStats] = useState(false);
  const [statsError, setStatsError] = useState('');

  const [leaderboard, setLeaderboard] = useState<LeaderboardResponse | null>(null);
  const [loadingLb, setLoadingLb] = useState(false);
  const [lbError, setLbError] = useState('');

  const [confirmClear, setConfirmClear] = useState(false);
  const [brokenAvatars, setBrokenAvatars] = useState<Record<string, boolean>>({});

  const deckById = useMemo(() => {
    const map = new Map<string, Deck>();
    for (const d of decks) {
      map.set(d.id, d);
    }
    return map;
  }, [decks]);

  const loadCloudStats = useCallback(async () => {
    if (!user) {
      setCloudStats(null);
      setCloudHistory([]);
      setStatsError('');
      return;
    }
    setLoadingStats(true);
    setStatsError('');
    try {
      const res = await fetchMyStats();
      setCloudStats(res.stats);
      setCloudHistory(Array.isArray(res.history) ? res.history : []);
    } catch (err) {
      const msg = err instanceof Error ? err.message : '';
      setStatsError(
        msg ||
          (isDE
            ? 'Statistiken konnten nicht geladen werden.'
            : 'Failed to load statistics.'),
      );
    } finally {
      setLoadingStats(false);
    }
  }, [user, isDE]);

  const loadLeaderboard = useCallback(async () => {
    setLoadingLb(true);
    setLbError('');
    try {
      const res = await fetchLeaderboard();
      setLeaderboard({
        players: Array.isArray(res.players) ? res.players : [],
        top_decks: Array.isArray(res.top_decks) ? res.top_decks : [],
      });
    } catch (err) {
      const msg = err instanceof Error ? err.message : '';
      setLbError(
        msg ||
          (isDE
            ? 'Bestenliste konnte nicht geladen werden.'
            : 'Failed to load leaderboard.'),
      );
    } finally {
      setLoadingLb(false);
    }
  }, [isDE]);

  useEffect(() => {
    loadCloudStats();
  }, [loadCloudStats]);

  useEffect(() => {
    loadLeaderboard();
  }, [loadLeaderboard]);

  const guestStats = useMemo(() => computeGuestStats(guestHistory), [guestHistory]);

  const activeStats: UserStats = user && cloudStats ? cloudStats : guestStats;
  const activeHistory: MatchRecord[] = user ? cloudHistory : guestHistory;

  const totalWinrate = normalizeWinrate(
    activeStats.winrate,
    activeStats.wins,
    activeStats.total_games,
  );
  const pvpLosses = Math.max(0, activeStats.pvp_games - activeStats.pvp_wins);
  const pvpWinrate = normalizeWinrate(
    activeStats.pvp_games > 0 ? (activeStats.pvp_wins / activeStats.pvp_games) * 100 : 0,
    activeStats.pvp_wins,
    activeStats.pvp_games,
  );
  const botLosses = Math.max(0, activeStats.bot_games - activeStats.bot_wins);
  const botWinrate = normalizeWinrate(
    activeStats.bot_games > 0 ? (activeStats.bot_wins / activeStats.bot_games) * 100 : 0,
    activeStats.bot_wins,
    activeStats.bot_games,
  );

  const filteredHistory = useMemo(() => {
    if (modeFilter === 'all') return activeHistory;
    return activeHistory.filter((m) => m.mode === modeFilter);
  }, [activeHistory, modeFilter]);

  const pvpCount = useMemo(
    () => activeHistory.filter((m) => m.mode === 'pvp').length,
    [activeHistory],
  );
  const botCount = useMemo(
    () => activeHistory.filter((m) => m.mode === 'bot').length,
    [activeHistory],
  );

  const handleRefreshAll = () => {
    if (user) loadCloudStats();
    loadLeaderboard();
  };

  const resolveDeckName = (deckId: string, fallbackName: string): string => {
    const found = deckById.get(deckId);
    if (found) return isDE ? found.name_de : found.name_en;
    return fallbackName || deckId || 'Deck';
  };

  const renderDeckArt = (deckId: string, sizeClass = 'w-11 h-11') => {
    const deck = deckById.get(deckId);
    if (deck && deck.cover_card_id > 0) {
      return (
        <img
          src={cardArtUrl(deck.cover_card_id, 'cropped')}
          alt={isDE ? deck.name_de : deck.name_en}
          loading="lazy"
          className={`${sizeClass} rounded-lg object-cover border border-borderline shrink-0 bg-abyss`}
        />
      );
    }
    return (
      <div
        className={`${sizeClass} rounded-lg bg-abyss border border-borderline flex items-center justify-center text-slate-500 shrink-0`}
      >
        <Layers className="w-5 h-5" />
      </div>
    );
  };

  const renderRankBadge = (rank: number) => {
    if (rank === 1) return <span className="text-lg leading-none" aria-label="#1">🥇</span>;
    if (rank === 2) return <span className="text-lg leading-none" aria-label="#2">🥈</span>;
    if (rank === 3) return <span className="text-lg leading-none" aria-label="#3">🥉</span>;
    return (
      <span className="inline-flex items-center justify-center w-6 h-6 rounded-md bg-slate-800/80 text-xs font-bold text-slate-300">
        #{rank}
      </span>
    );
  };

  const renderDeckStatCard = (d: DeckStat, keyPrefix: string) => {
    const pct = normalizeWinrate(d.winrate, d.wins, d.games);
    const label = resolveDeckName(d.deck_id, d.deck_name);
    return (
      <div
        key={`${keyPrefix}-${d.deck_id}-${d.deck_name}`}
        className="rounded-xl bg-abyss/80 border border-borderline/90 hover:border-cyanfx/40 p-3.5 transition flex items-center gap-3.5"
      >
        {renderDeckArt(d.deck_id, 'w-12 h-12 sm:w-14 sm:h-14')}
        <div className="min-w-0 flex-1 space-y-1.5">
          <div className="flex items-start justify-between gap-2">
            <div className="font-bold text-sm text-white line-clamp-2 leading-snug" title={label}>
              {label}
            </div>
            <span
              className={`text-sm font-extrabold shrink-0 ${
                pct >= 55 ? 'text-emerald-400' : pct >= 45 ? 'text-gold' : 'text-rose-400'
              }`}
            >
              {pct.toFixed(1)}%
            </span>
          </div>
          <WinrateBar pct={pct} games={d.games} />
          <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-slate-400">
            <div className="flex items-center gap-2">
              <span className="text-emerald-400 font-semibold">
                {d.wins} {isDE ? 'S' : 'W'}
              </span>
              <span>·</span>
              <span className="text-rose-400 font-semibold">
                {d.losses} {isDE ? 'N' : 'L'}
              </span>
              {d.draws > 0 && (
                <>
                  <span>·</span>
                  <span className="text-slate-300 font-semibold">
                    {d.draws} {isDE ? 'R' : 'D'}
                  </span>
                </>
              )}
            </div>
            <span className="text-slate-400">
              {d.games} {d.games === 1 ? (isDE ? 'Duell' : 'Duel') : isDE ? 'Duelle' : 'Duels'}
            </span>
          </div>
        </div>
      </div>
    );
  };

  return (
    <div className="w-full max-w-5xl mx-auto px-3 sm:px-5 py-4 sm:py-6 space-y-5 safe-bottom">
      {/* 1. Account / Guest Status Banner */}
      {user ? (
        <div className="rounded-2xl bg-gradient-to-r from-panel via-abyss to-panel border border-gold/35 p-4 sm:p-5 flex flex-col sm:flex-row sm:items-center justify-between gap-4 shadow-lg">
          <div className="flex items-center gap-3.5 min-w-0">
            {user.avatar_url && !brokenAvatars[`me-${user.id}`] ? (
              <img
                src={user.avatar_url}
                alt={user.display_name || user.username}
                referrerPolicy="no-referrer"
                onError={() =>
                  setBrokenAvatars((prev) => ({ ...prev, [`me-${user.id}`]: true }))
                }
                className="w-12 h-12 sm:w-14 sm:h-14 rounded-full object-cover border-2 border-gold/60 shadow-goldglow shrink-0"
              />
            ) : (
              <div className="w-12 h-12 sm:w-14 sm:h-14 rounded-full bg-gold/15 border-2 border-gold/60 flex items-center justify-center text-base sm:text-lg font-extrabold text-gold shrink-0">
                {getInitials(user.display_name, user.username)}
              </div>
            )}

            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <h2 className="text-base sm:text-lg font-extrabold text-white truncate">
                  {user.display_name || user.username}
                </h2>
                <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-emerald-500/15 border border-emerald-500/35 text-emerald-300 text-[11px] font-semibold">
                  <Cloud className="w-3 h-3" />
                  <span>{isDE ? 'Synchronisiert' : 'Synced'}</span>
                </span>
              </div>
              <div className="flex flex-wrap items-center gap-2.5 mt-1 text-xs text-slate-400">
                <span>@{user.username}</span>
                <span>·</span>
                <span className="inline-flex items-center gap-1 text-gold font-bold">
                  <Trophy className="w-3.5 h-3.5" />
                  <span>Elo {activeStats.elo ?? user.elo}</span>
                </span>
              </div>
            </div>
          </div>

          <div className="flex items-center gap-2 self-end sm:self-center shrink-0">
            <button
              type="button"
              onClick={handleRefreshAll}
              disabled={loadingStats || loadingLb}
              className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-abyss hover:bg-slate-800 border border-borderline text-xs font-semibold text-slate-200 transition disabled:opacity-60"
            >
              <RefreshCw
                className={`w-3.5 h-3.5 ${loadingStats || loadingLb ? 'animate-spin' : ''}`}
              />
              <span>{isDE ? 'Aktualisieren' : 'Refresh'}</span>
            </button>
            <button
              type="button"
              onClick={onOpenAuth}
              className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-panel hover:bg-slate-800 border border-gold/40 text-xs font-semibold text-gold transition"
            >
              <User className="w-3.5 h-3.5" />
              <span>{isDE ? 'Konto' : 'Account'}</span>
            </button>
          </div>
        </div>
      ) : (
        <div className="rounded-2xl bg-gradient-to-r from-panel via-abyss to-slate-950 border border-cyanfx/35 p-4 sm:p-5 flex flex-col md:flex-row md:items-center justify-between gap-4 shadow-lg">
          <div className="flex items-start gap-3">
            <div className="w-10 h-10 rounded-xl bg-cyanfx/15 border border-cyanfx/35 flex items-center justify-center text-cyanfx shrink-0 mt-0.5">
              <User className="w-5 h-5" />
            </div>
            <div className="space-y-1">
              <div className="text-sm font-bold text-white">
                {isDE ? 'Gast-Modus (Lokale Historie)' : 'Guest Mode (Local History)'}
              </div>
              <p className="text-xs text-slate-300 leading-relaxed max-w-2xl">
                {isDE
                  ? 'Du spielst im Gast-Modus — deine Historie wird lokal in diesem Browser gespeichert. Optional anmelden für Cloud-Sync & Bestenliste!'
                  : "You're playing in Guest Mode — your history is saved locally in this browser. Sign in optionally for Cloud Sync & Leaderboard!"}
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2 shrink-0 self-start md:self-center">
            <button
              type="button"
              onClick={onOpenAuth}
              className="inline-flex items-center gap-2 px-4 py-2.5 rounded-xl bg-gradient-to-r from-amber-500 to-gold hover:brightness-110 active:scale-[0.99] text-obsidian font-extrabold text-xs sm:text-sm shadow-goldglow transition"
            >
              <LogIn className="w-4 h-4" />
              <span>{isDE ? 'Anmelden / Konto' : 'Sign In / Account'}</span>
            </button>

            {guestHistory.length > 0 &&
              (confirmClear ? (
                <div className="inline-flex items-center gap-1.5 rounded-xl bg-rose-950/70 border border-rose-500/45 px-2.5 py-1.5">
                  <span className="text-[11px] text-rose-200 font-semibold">
                    {isDE ? 'Wirklich löschen?' : 'Clear all?'}
                  </span>
                  <button
                    type="button"
                    onClick={() => {
                      onClearGuestHistory();
                      setConfirmClear(false);
                    }}
                    className="px-2 py-0.5 rounded-lg bg-rose-600 hover:bg-rose-500 text-white text-[11px] font-bold transition"
                  >
                    {isDE ? 'Ja' : 'Yes'}
                  </button>
                  <button
                    type="button"
                    onClick={() => setConfirmClear(false)}
                    className="px-2 py-0.5 rounded-lg bg-slate-800 hover:bg-slate-700 text-slate-200 text-[11px] font-semibold transition"
                  >
                    {isDE ? 'Nein' : 'No'}
                  </button>
                </div>
              ) : (
                <button
                  type="button"
                  onClick={() => setConfirmClear(true)}
                  className="inline-flex items-center gap-1.5 px-3 py-2.5 rounded-xl bg-abyss hover:bg-rose-950/50 border border-borderline hover:border-rose-500/40 text-slate-400 hover:text-rose-300 text-xs font-semibold transition"
                  title={isDE ? 'Lokale Gast-Historie löschen' : 'Clear local guest history'}
                >
                  <Trash2 className="w-3.5 h-3.5" />
                  <span className="hidden sm:inline">{isDE ? 'Leeren' : 'Clear'}</span>
                </button>
              ))}
          </div>
        </div>
      )}

      {/* Optional cloud error banner */}
      {statsError && (
        <div className="rounded-xl bg-rose-950/50 border border-rose-500/40 px-4 py-3 text-xs text-rose-200 flex items-center gap-2">
          <AlertCircle className="w-4 h-4 text-rose-400 shrink-0" />
          <span>{statsError}</span>
        </div>
      )}

      {/* 2. 4 KPI Summary Cards (2x2 on mobile, 4-col on desktop) */}
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
        {/* KPI 1: Overall Record */}
        <div className="rounded-2xl bg-panel/90 border border-borderline p-3.5 sm:p-4 flex flex-col justify-between gap-2.5">
          <div className="flex items-center justify-between text-xs font-semibold text-slate-400">
            <span>{isDE ? 'Gesamt-Bilanz' : 'Overall Record'}</span>
            <Swords className="w-4 h-4 text-cyanfx" />
          </div>
          <div>
            <div className="flex items-baseline justify-between gap-1">
              <div className="text-xl sm:text-2xl font-extrabold text-white tracking-tight">
                <span className="text-emerald-400">{activeStats.wins}</span>
                <span className="text-slate-500 mx-1">–</span>
                <span className="text-rose-400">{activeStats.losses}</span>
                {activeStats.draws > 0 && (
                  <span className="text-xs font-semibold text-slate-400 ml-1.5">
                    ({activeStats.draws} {isDE ? 'R' : 'D'})
                  </span>
                )}
              </div>
              <span className="text-xs font-bold text-slate-200">
                {activeStats.total_games > 0 ? `${totalWinrate.toFixed(0)}%` : '—'}
              </span>
            </div>
            <div className="mt-2">
              <WinrateBar pct={totalWinrate} games={activeStats.total_games} />
            </div>
          </div>
        </div>

        {/* KPI 2: PvP & Elo */}
        <div className="rounded-2xl bg-panel/90 border border-borderline p-3.5 sm:p-4 flex flex-col justify-between gap-2.5">
          <div className="flex items-center justify-between text-xs font-semibold text-slate-400">
            <span>{isDE ? 'PvP & Elo' : 'PvP & Elo'}</span>
            <Trophy className="w-4 h-4 text-gold" />
          </div>
          <div>
            <div className="text-xl sm:text-2xl font-extrabold text-gold tracking-tight">
              {user ? activeStats.elo : '1000'}
              <span className="text-[11px] font-semibold text-slate-400 ml-1.5">
                {user ? 'Elo' : isDE ? '(Gast)' : '(Guest)'}
              </span>
            </div>
            <div className="mt-1.5 text-xs text-slate-300 flex items-center justify-between">
              <span>
                PvP:{' '}
                <strong className="text-emerald-400">{activeStats.pvp_wins}</strong>
                <span className="text-slate-500">–</span>
                <strong className="text-rose-400">{pvpLosses}</strong>
              </span>
              <span className="text-slate-400">
                {activeStats.pvp_games > 0 ? `${pvpWinrate.toFixed(0)}%` : '—'}
              </span>
            </div>
          </div>
        </div>

        {/* KPI 3: Bot Record */}
        <div className="rounded-2xl bg-panel/90 border border-borderline p-3.5 sm:p-4 flex flex-col justify-between gap-2.5">
          <div className="flex items-center justify-between text-xs font-semibold text-slate-400">
            <span>{isDE ? 'Bot-Bilanz' : 'Bot Record'}</span>
            <Bot className="w-4 h-4 text-indigo-400" />
          </div>
          <div>
            <div className="text-xl sm:text-2xl font-extrabold text-white tracking-tight">
              <span className="text-emerald-400">{activeStats.bot_wins}</span>
              <span className="text-slate-500 mx-1">–</span>
              <span className="text-rose-400">{botLosses}</span>
            </div>
            <div className="mt-1.5 text-xs text-slate-400 flex items-center justify-between">
              <span>
                {activeStats.bot_games}{' '}
                {activeStats.bot_games === 1
                  ? isDE
                    ? 'Solo-Spiel'
                    : 'Solo Game'
                  : isDE
                    ? 'Solo-Spiele'
                    : 'Solo Games'}
              </span>
              <span className="text-slate-300 font-semibold">
                {activeStats.bot_games > 0 ? `${botWinrate.toFixed(0)}%` : '—'}
              </span>
            </div>
          </div>
        </div>

        {/* KPI 4: Win Streak */}
        <div className="rounded-2xl bg-panel/90 border border-borderline p-3.5 sm:p-4 flex flex-col justify-between gap-2.5">
          <div className="flex items-center justify-between text-xs font-semibold text-slate-400">
            <span>{isDE ? 'Siegesserie' : 'Win Streak'}</span>
            <Flame className="w-4 h-4 text-amber-400" />
          </div>
          <div>
            <div className="text-xl sm:text-2xl font-extrabold text-white tracking-tight flex items-center gap-1.5">
              <span>{activeStats.current_streak}</span>
              {activeStats.current_streak >= 2 && (
                <span className="text-base" aria-hidden="true">
                  🔥
                </span>
              )}
              <span className="text-xs font-medium text-slate-400">
                {isDE ? 'aktuell' : 'current'}
              </span>
            </div>
            <div className="mt-1.5 text-xs text-slate-400 flex items-center justify-between">
              <span>{isDE ? 'Rekord' : 'Best'}</span>
              <span className="text-gold font-bold">
                {activeStats.best_streak} 🔥
              </span>
            </div>
          </div>
        </div>
      </div>

      {/* 3. Sub-Tabs Bar */}
      <div className="grid grid-cols-3 gap-1.5 p-1.5 rounded-2xl bg-abyss border border-borderline">
        <button
          type="button"
          onClick={() => setSubTab('history')}
          className={`flex items-center justify-center gap-1.5 py-2.5 px-2 rounded-xl text-xs sm:text-sm font-bold transition ${
            subTab === 'history'
              ? 'bg-panel text-gold border border-gold/45 shadow'
              : 'text-slate-400 hover:text-slate-200'
          }`}
        >
          <span aria-hidden="true">📜</span>
          <span className="truncate">{isDE ? 'Spiel-Historie' : 'Match History'}</span>
        </button>

        <button
          type="button"
          onClick={() => setSubTab('decks')}
          className={`flex items-center justify-center gap-1.5 py-2.5 px-2 rounded-xl text-xs sm:text-sm font-bold transition ${
            subTab === 'decks'
              ? 'bg-panel text-gold border border-gold/45 shadow'
              : 'text-slate-400 hover:text-slate-200'
          }`}
        >
          <span aria-hidden="true">🃏</span>
          <span className="truncate">{isDE ? 'Deck-Statistiken' : 'Deck Stats'}</span>
        </button>

        <button
          type="button"
          onClick={() => setSubTab('leaderboard')}
          className={`flex items-center justify-center gap-1.5 py-2.5 px-2 rounded-xl text-xs sm:text-sm font-bold transition ${
            subTab === 'leaderboard'
              ? 'bg-panel text-gold border border-gold/45 shadow'
              : 'text-slate-400 hover:text-slate-200'
          }`}
        >
          <span aria-hidden="true">🏆</span>
          <span className="truncate">{isDE ? 'Bestenliste' : 'Leaderboard'}</span>
        </button>
      </div>

      {/* Sub-Tab Content */}
      {subTab === 'history' && (
        <div className="rounded-2xl bg-panel/80 border border-borderline p-4 sm:p-5 space-y-4">
          {/* Filter Pills */}
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-1.5">
              {(
                [
                  { id: 'all', label: isDE ? 'Alle' : 'All', count: activeHistory.length },
                  { id: 'pvp', label: 'PvP', count: pvpCount },
                  { id: 'bot', label: 'Bot', count: botCount },
                ] as const
              ).map((pill) => (
                <button
                  key={pill.id}
                  type="button"
                  onClick={() => setModeFilter(pill.id)}
                  className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-full text-xs font-bold border transition ${
                    modeFilter === pill.id
                      ? 'bg-cyanfx/20 border-cyanfx/60 text-cyan-200'
                      : 'bg-abyss border-borderline text-slate-400 hover:text-slate-200'
                  }`}
                >
                  <span>{pill.label}</span>
                  <span className="px-1.5 py-0.2 rounded-full bg-slate-900/80 text-[10px] text-slate-300">
                    {pill.count}
                  </span>
                </button>
              ))}
            </div>

            {loadingStats && (
              <span className="inline-flex items-center gap-1.5 text-xs text-slate-400">
                <Loader2 className="w-3.5 h-3.5 animate-spin" />
                <span>{isDE ? 'Lade…' : 'Loading…'}</span>
              </span>
            )}
          </div>

          {/* Match List */}
          {filteredHistory.length === 0 ? (
            <div className="py-10 text-center space-y-2">
              <History className="w-8 h-8 text-slate-600 mx-auto" />
              <div className="text-sm font-semibold text-slate-300">
                {isDE ? 'Noch keine Duelle aufgezeichnet' : 'No matches recorded yet'}
              </div>
              <p className="text-xs text-slate-500 max-w-sm mx-auto">
                {isDE
                  ? 'Starte ein Duell gegen den Bot oder einen Freund im PvP — jedes beendete Match erscheint automatisch hier.'
                  : 'Play a match against the Bot or a friend in PvP — every finished duel will show up here automatically.'}
              </p>
            </div>
          ) : (
            <div className="space-y-2.5">
              {filteredHistory.map((m) => {
                const isWin = m.result === 'win';
                const isLoss = m.result === 'loss';
                const resultBadgeClass = isWin
                  ? 'bg-emerald-500/20 border-emerald-500/45 text-emerald-300'
                  : isLoss
                    ? 'bg-rose-500/20 border-rose-500/45 text-rose-300'
                    : 'bg-slate-600/25 border-slate-500/45 text-slate-300';
                const resultText = isWin
                  ? isDE
                    ? 'SIEG'
                    : 'WIN'
                  : isLoss
                    ? isDE
                      ? 'NIEDERLAGE'
                      : 'LOSS'
                    : isDE
                      ? 'REMIS'
                      : 'DRAW';

                const myDeckLabel = resolveDeckName(m.my_deck_id, m.my_deck_name);
                const oppDeckLabel = m.opp_deck_id
                  ? resolveDeckName(m.opp_deck_id, m.opp_deck_name || '')
                  : m.opp_deck_name || '';
                const reason = isDE
                  ? m.win_reason_de || m.win_reason_en
                  : m.win_reason_en || m.win_reason_de;
                const eloDelta = typeof m.elo_delta === 'number' ? m.elo_delta : 0;

                return (
                  <div
                    key={`${m.id}-${m.played_at}`}
                    className={`rounded-xl bg-abyss/85 border p-3 sm:p-3.5 transition ${
                      isWin
                        ? 'border-emerald-500/25 hover:border-emerald-500/45'
                        : isLoss
                          ? 'border-rose-500/25 hover:border-rose-500/45'
                          : 'border-borderline hover:border-slate-500/50'
                    }`}
                  >
                    <div className="flex items-start gap-3">
                      {renderDeckArt(m.my_deck_id, 'w-11 h-11 sm:w-12 sm:h-12')}

                      <div className="min-w-0 flex-1 space-y-1.5">
                        {/* Top badges row */}
                        <div className="flex flex-wrap items-center justify-between gap-1.5">
                          <div className="flex flex-wrap items-center gap-1.5">
                            <span
                              className={`px-2 py-0.5 rounded-md border text-[10px] font-extrabold tracking-wider ${resultBadgeClass}`}
                            >
                              {resultText}
                            </span>

                            {m.match_format === 'bo3' && (
                              <span className="px-2 py-0.5 rounded-md bg-gold/15 border border-gold/40 text-gold text-[10px] font-bold">
                                Bo3{m.series_score ? ` (${m.series_score})` : ''}
                              </span>
                            )}

                            <span
                              className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-[10px] font-bold border ${
                                m.mode === 'pvp'
                                  ? 'bg-cyanfx/15 border-cyanfx/40 text-cyan-200'
                                  : 'bg-indigo-500/15 border-indigo-400/35 text-indigo-200'
                              }`}
                            >
                              {m.mode === 'pvp' ? (
                                <Swords className="w-3 h-3" />
                              ) : (
                                <Bot className="w-3 h-3" />
                              )}
                              <span>
                                {m.mode === 'pvp'
                                  ? 'PvP'
                                  : `Bot${m.difficulty ? ` · ${formatDifficulty(m.difficulty, lang)}` : ''}`}
                              </span>
                            </span>

                            {eloDelta !== 0 && (
                              <span
                                className={`px-1.5 py-0.5 rounded-md text-[10px] font-extrabold ${
                                  eloDelta > 0
                                    ? 'bg-emerald-500/15 text-emerald-300'
                                    : 'bg-rose-500/15 text-rose-300'
                                }`}
                              >
                                {eloDelta > 0 ? `+${eloDelta}` : eloDelta} Elo
                              </span>
                            )}
                          </div>

                          <span className="text-[11px] text-slate-500 shrink-0">
                            {formatTimestamp(m.played_at, lang)}
                          </span>
                        </div>

                        {/* Deck vs Opponent */}
                        <div className="text-xs sm:text-sm text-white font-semibold leading-snug">
                          <span className="text-gold">{myDeckLabel}</span>
                          <span className="text-slate-500 mx-1.5 font-normal">vs</span>
                          <span className="text-slate-100">
                            {m.opponent_name || (m.mode === 'bot' ? 'Bot' : isDE ? 'Gegner' : 'Opponent')}
                          </span>
                          {oppDeckLabel && oppDeckLabel !== m.opponent_name && (
                            <span className="text-slate-400 font-normal"> ({oppDeckLabel})</span>
                          )}
                        </div>

                        {/* Meta row: Turns, Final LP, Reason */}
                        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-slate-400">
                          <span>
                            {m.turns}{' '}
                            {m.turns === 1 ? (isDE ? 'Zug' : 'Turn') : isDE ? 'Züge' : 'Turns'}
                          </span>
                          <span>·</span>
                          <span>
                            LP:{' '}
                            <strong className="text-slate-200">{m.my_lp}</strong>
                            <span className="text-slate-500"> : </span>
                            <strong className="text-slate-300">{m.opp_lp}</strong>
                          </span>
                          {reason && (
                            <>
                              <span className="hidden sm:inline">·</span>
                              <span className="text-slate-400 truncate max-w-full sm:max-w-xs">
                                {reason}
                              </span>
                            </>
                          )}
                        </div>
                      </div>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      )}

      {subTab === 'decks' && (
        <div className="rounded-2xl bg-panel/80 border border-borderline p-4 sm:p-5 space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h3 className="text-sm sm:text-base font-bold text-white">
                {isDE ? 'Deine Deck-Winrates' : 'Your Deck Winrates'}
              </h3>
              <p className="text-xs text-slate-400">
                {isDE
                  ? 'Vergleiche deine persönliche Leistung pro Deck — perfekt für Favoriten oder die nächste echte Deck-Wahl.'
                  : 'Compare your personal winrate per deck — ideal for finding your strongest archetype.'}
              </p>
            </div>
            <span className="text-xs text-slate-400 font-semibold">
              {activeStats.decks.length} {isDE ? 'Decks gespielt' : 'decks played'}
            </span>
          </div>

          {activeStats.decks.length === 0 ? (
            <div className="py-10 text-center space-y-2">
              <Layers className="w-8 h-8 text-slate-600 mx-auto" />
              <div className="text-sm font-semibold text-slate-300">
                {isDE ? 'Noch keine Deck-Daten vorhanden' : 'No deck statistics yet'}
              </div>
              <p className="text-xs text-slate-500 max-w-sm mx-auto">
                {isDE
                  ? 'Sobald du deine ersten Duelle spielst, siehst du hier für jedes Deck deine genaue Siegquote.'
                  : 'Once you complete your first duels, your per-deck winrates will appear here.'}
              </p>
            </div>
          ) : (
            <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
              {activeStats.decks.map((d) => renderDeckStatCard(d, 'my-deck'))}
            </div>
          )}
        </div>
      )}

      {subTab === 'leaderboard' && (
        <div className="space-y-5">
          {/* Top Duelists */}
          <div className="rounded-2xl bg-panel/80 border border-borderline p-4 sm:p-5 space-y-4">
            <div className="flex items-center justify-between gap-2">
              <div>
                <h3 className="text-sm sm:text-base font-bold text-white flex items-center gap-2">
                  <Trophy className="w-4 h-4 text-gold" />
                  <span>{isDE ? 'Top Duellanten' : 'Top Duelists'}</span>
                </h3>
                <p className="text-xs text-slate-400">
                  {isDE
                    ? 'Sortiert nach PvP-Elo aller registrierten Konten.'
                    : 'Ranked by PvP Elo across registered accounts.'}
                </p>
              </div>
              <button
                type="button"
                onClick={loadLeaderboard}
                disabled={loadingLb}
                className="p-2 rounded-xl bg-abyss hover:bg-slate-800 border border-borderline text-slate-300 transition disabled:opacity-60"
                aria-label={isDE ? 'Bestenliste aktualisieren' : 'Refresh leaderboard'}
              >
                <RefreshCw className={`w-4 h-4 ${loadingLb ? 'animate-spin' : ''}`} />
              </button>
            </div>

            {lbError && (
              <div className="rounded-xl bg-rose-950/50 border border-rose-500/40 px-3.5 py-2.5 text-xs text-rose-200 flex items-center gap-2">
                <AlertCircle className="w-4 h-4 text-rose-400 shrink-0" />
                <span>{lbError}</span>
              </div>
            )}

            {loadingLb && !leaderboard ? (
              <div className="py-10 flex items-center justify-center gap-2 text-xs text-slate-400">
                <Loader2 className="w-4 h-4 animate-spin text-gold" />
                <span>{isDE ? 'Lade Bestenliste…' : 'Loading leaderboard…'}</span>
              </div>
            ) : !leaderboard || leaderboard.players.length === 0 ? (
              <div className="py-8 text-center space-y-2">
                <Trophy className="w-8 h-8 text-slate-600 mx-auto" />
                <div className="text-sm font-semibold text-slate-300">
                  {isDE ? 'Noch keine Ranglisten-Spieler' : 'No ranked players yet'}
                </div>
                <p className="text-xs text-slate-500 max-w-sm mx-auto">
                  {isDE
                    ? 'Melde dich an und spiele PvP-Duelle, um in der Bestenliste aufzusteigen!'
                    : 'Sign in and play PvP duels to climb the leaderboard!'}
                </p>
              </div>
            ) : (
              <div className="space-y-2">
                {/* Desktop Column Header */}
                <div className="hidden sm:grid sm:grid-cols-[3rem_1fr_5.5rem_6.5rem_6.5rem] items-center gap-3 px-3.5 py-1.5 text-[11px] font-semibold uppercase tracking-wider text-slate-500">
                  <span>{isDE ? 'Rang' : 'Rank'}</span>
                  <span>{isDE ? 'Duellant' : 'Duelist'}</span>
                  <span className="text-right">Elo</span>
                  <span className="text-right">{isDE ? 'PvP S/N' : 'PvP W/L'}</span>
                  <span className="text-right">{isDE ? 'Winrate' : 'Winrate'}</span>
                </div>

                {leaderboard.players.map((p: LeaderboardEntry) => {
                  const isMe = Boolean(user && p.user_id === user.id);
                  const pct = normalizeWinrate(p.winrate, p.total_wins, p.total_games);
                  const avatarKey = `lb-${p.user_id}`;

                  return (
                    <div
                      key={p.user_id}
                      className={`rounded-xl border px-3.5 py-3 transition ${
                        isMe
                          ? 'bg-gold/10 border-gold/55 shadow-goldglow'
                          : 'bg-abyss/80 border-borderline/80 hover:border-slate-600'
                      }`}
                    >
                      <div className="flex sm:grid sm:grid-cols-[3rem_1fr_5.5rem_6.5rem_6.5rem] items-center gap-3">
                        {/* Rank */}
                        <div className="w-8 sm:w-auto flex items-center justify-center sm:justify-start shrink-0">
                          {renderRankBadge(p.rank)}
                        </div>

                        {/* Avatar & Name */}
                        <div className="flex items-center gap-2.5 min-w-0 flex-1">
                          {p.avatar_url && !brokenAvatars[avatarKey] ? (
                            <img
                              src={p.avatar_url}
                              alt={p.display_name || p.username}
                              referrerPolicy="no-referrer"
                              onError={() =>
                                setBrokenAvatars((prev) => ({ ...prev, [avatarKey]: true }))
                              }
                              className="w-9 h-9 rounded-full object-cover border border-borderline shrink-0"
                            />
                          ) : (
                            <div
                              className={`w-9 h-9 rounded-full flex items-center justify-center text-xs font-extrabold shrink-0 border ${
                                isMe
                                  ? 'bg-gold/20 border-gold/60 text-gold'
                                  : 'bg-slate-800 border-borderline text-slate-200'
                              }`}
                            >
                              {getInitials(p.display_name, p.username)}
                            </div>
                          )}

                          <div className="min-w-0">
                            <div className="flex items-center gap-1.5">
                              <span className="text-sm font-bold text-white truncate">
                                {p.display_name || p.username}
                              </span>
                              {isMe && (
                                <span className="px-1.5 py-0.5 rounded bg-gold/20 border border-gold/45 text-[10px] font-extrabold text-gold shrink-0">
                                  {isDE ? 'DU' : 'YOU'}
                                </span>
                              )}
                            </div>
                            <div className="text-[11px] text-slate-400 truncate">
                              @{p.username}
                            </div>
                          </div>
                        </div>

                        {/* Desktop Stats */}
                        <div className="hidden sm:block text-right font-extrabold text-sm text-gold">
                          {p.elo}
                        </div>
                        <div className="hidden sm:block text-right text-xs font-semibold">
                          <span className="text-emerald-400">{p.pvp_wins}</span>
                          <span className="text-slate-500"> – </span>
                          <span className="text-rose-400">{p.pvp_losses}</span>
                        </div>
                        <div className="hidden sm:block text-right text-xs">
                          <div className="font-bold text-slate-100">
                            {p.total_games > 0 ? `${pct.toFixed(1)}%` : '—'}
                          </div>
                          <div className="text-[10px] text-slate-500">
                            {p.total_games} {isDE ? 'Sp.' : 'G'}
                          </div>
                        </div>

                        {/* Mobile Right Elo Pill */}
                        <div className="sm:hidden text-right shrink-0">
                          <div className="text-sm font-extrabold text-gold">{p.elo}</div>
                          <div className="text-[10px] text-slate-400">Elo</div>
                        </div>
                      </div>

                      {/* Mobile Secondary Stats Row */}
                      <div className="sm:hidden mt-2 pt-2 border-t border-borderline/60 flex items-center justify-between text-[11px] text-slate-400">
                        <span>
                          PvP:{' '}
                          <strong className="text-emerald-400">{p.pvp_wins}</strong>
                          <span className="text-slate-500">–</span>
                          <strong className="text-rose-400">{p.pvp_losses}</strong>
                        </span>
                        <span>
                          {isDE ? 'Gesamt' : 'Total'}:{' '}
                          <strong className="text-slate-200">
                            {p.total_games > 0 ? `${pct.toFixed(1)}%` : '—'}
                          </strong>{' '}
                          ({p.total_games})
                        </span>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>

          {/* Community Top Decks */}
          <div className="rounded-2xl bg-panel/80 border border-borderline p-4 sm:p-5 space-y-4">
            <div>
              <h3 className="text-sm sm:text-base font-bold text-white flex items-center gap-2">
                <Layers className="w-4 h-4 text-cyanfx" />
                <span>
                  {isDE ? 'Stärkste Decks (Community)' : 'Strongest Decks (Community)'}
                </span>
              </h3>
              <p className="text-xs text-slate-400">
                {isDE
                  ? 'Die erfolgreichsten Decks über alle aufgezeichneten Community-Duelle.'
                  : 'Top-performing decks across all recorded community duels.'}
              </p>
            </div>

            {!leaderboard || leaderboard.top_decks.length === 0 ? (
              <div className="py-6 text-center text-xs text-slate-500">
                {isDE
                  ? 'Noch nicht genügend Community-Duelle für Deck-Rankings.'
                  : 'Not enough community duels yet for deck rankings.'}
              </div>
            ) : (
              <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                {leaderboard.top_decks.map((d) => renderDeckStatCard(d, 'top-deck'))}
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
};
