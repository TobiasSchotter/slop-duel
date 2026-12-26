import { DeckStat, MatchRecord, UserStats } from './types';

export const GUEST_HISTORY_STORAGE_KEY = 'ygo_duel_guest_history_v1';
const MAX_GUEST_MATCHES = 100;

function roundPct(wins: number, total: number): number {
  if (total <= 0) return 0;
  return Math.round((wins / total) * 1000) / 10;
}

function isValidMatchRecord(item: unknown): item is MatchRecord {
  if (!item || typeof item !== 'object') return false;
  const m = item as Record<string, unknown>;
  return (
    typeof m.id === 'number' &&
    (m.mode === 'bot' || m.mode === 'pvp') &&
    (m.result === 'win' || m.result === 'loss' || m.result === 'draw') &&
    typeof m.played_at === 'number'
  );
}

export function loadGuestHistory(): MatchRecord[] {
  try {
    const raw = localStorage.getItem(GUEST_HISTORY_STORAGE_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    return parsed.filter(isValidMatchRecord).slice(0, MAX_GUEST_MATCHES);
  } catch {
    return [];
  }
}

export function appendGuestMatch(
  m: Omit<MatchRecord, 'id' | 'played_at'>,
): MatchRecord[] {
  const existing = loadGuestHistory();
  const maxId = existing.reduce((acc, item) => (item.id > acc ? item.id : acc), 0);
  const nowMs = Date.now();
  const record: MatchRecord = {
    ...m,
    id: Math.max(nowMs, maxId + 1),
    played_at: Math.floor(nowMs / 1000),
  };
  const next = [record, ...existing].slice(0, MAX_GUEST_MATCHES);
  try {
    localStorage.setItem(GUEST_HISTORY_STORAGE_KEY, JSON.stringify(next));
  } catch {
    // Ignore storage quota or private-mode errors
  }
  return next;
}

export function computeGuestStats(history: MatchRecord[]): UserStats {
  const total_games = history.length;
  let wins = 0;
  let losses = 0;
  let draws = 0;
  let pvp_games = 0;
  let pvp_wins = 0;
  let bot_games = 0;
  let bot_wins = 0;

  const deckMap = new Map<
    string,
    {
      deck_id: string;
      deck_name: string;
      games: number;
      wins: number;
      losses: number;
      draws: number;
    }
  >();

  // Sort newest-first to calculate streaks reliably regardless of input order
  const sortedNewest = [...history].sort(
    (a, b) => b.played_at - a.played_at || b.id - a.id,
  );

  for (const m of sortedNewest) {
    if (m.result === 'win') wins += 1;
    else if (m.result === 'loss') losses += 1;
    else draws += 1;

    if (m.mode === 'pvp') {
      pvp_games += 1;
      if (m.result === 'win') pvp_wins += 1;
    } else {
      bot_games += 1;
      if (m.result === 'win') bot_wins += 1;
    }

    const deckKey = (m.my_deck_id || m.my_deck_name || 'unknown').trim();
    const deckName = (m.my_deck_name || m.my_deck_id || 'Deck').trim();
    let entry = deckMap.get(deckKey);
    if (!entry) {
      entry = {
        deck_id: m.my_deck_id || deckKey,
        deck_name: deckName,
        games: 0,
        wins: 0,
        losses: 0,
        draws: 0,
      };
      deckMap.set(deckKey, entry);
    }
    entry.games += 1;
    if (m.result === 'win') entry.wins += 1;
    else if (m.result === 'loss') entry.losses += 1;
    else entry.draws += 1;
  }

  // Current win streak from most recent match backwards
  let current_streak = 0;
  for (const m of sortedNewest) {
    if (m.result === 'win') {
      current_streak += 1;
    } else {
      break;
    }
  }

  // Best win streak scanning chronologically (oldest -> newest)
  let best_streak = 0;
  let running = 0;
  for (let i = sortedNewest.length - 1; i >= 0; i -= 1) {
    if (sortedNewest[i].result === 'win') {
      running += 1;
      if (running > best_streak) best_streak = running;
    } else {
      running = 0;
    }
  }

  const decks: DeckStat[] = Array.from(deckMap.values())
    .map((d) => ({
      ...d,
      winrate: roundPct(d.wins, d.games),
    }))
    .sort((a, b) => b.games - a.games || b.wins - a.wins || b.winrate - a.winrate);

  return {
    total_games,
    wins,
    losses,
    draws,
    winrate: roundPct(wins, total_games),
    pvp_games,
    pvp_wins,
    bot_games,
    bot_wins,
    current_streak,
    best_streak,
    elo: 1000,
    decks,
  };
}

export function clearGuestHistory(): void {
  try {
    localStorage.removeItem(GUEST_HISTORY_STORAGE_KEY);
  } catch {
    // Ignore storage errors
  }
}
