import {
  AuthMeResponse,
  AuthUser,
  BoardState,
  CardMeta,
  Deck,
  Lang,
  LeaderboardResponse,
  MatchRecord,
  PvPRoomView,
  UserStats,
} from './types';

const cardCache = new Map<number, CardMeta>();
let archPromise: Promise<string[]> | null = null;

async function extractApiError(res: Response): Promise<string> {
  const raw = await res.text().catch(() => '');
  if (raw) {
    try {
      const parsed = JSON.parse(raw);
      if (parsed && typeof parsed.error === 'string' && parsed.error.trim()) {
        return parsed.error.trim();
      }
    } catch {
      return raw.trim();
    }
  }
  return `HTTP ${res.status}`;
}

export async function fetchHealth(): Promise<{ ok: boolean; cards: number; coach_enabled: boolean }> {
  const res = await fetch('/api/health');
  return res.json();
}

export async function fetchDecks(): Promise<Deck[]> {
  const res = await fetch('/api/decks');
  const data = await res.json();
  return data.decks || [];
}

export async function saveDeck(deck: Partial<Deck>): Promise<Deck> {
  const res = await fetch('/api/decks', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(deck),
  });
  if (!res.ok) throw new Error(await extractApiError(res));
  return res.json();
}

export async function deleteDeck(id: string): Promise<void> {
  const res = await fetch(`/api/decks/${encodeURIComponent(id)}`, { method: 'DELETE' });
  if (!res.ok) throw new Error(await extractApiError(res));
}

export async function importYDK(name: string, ydk: string): Promise<Deck> {
  const res = await fetch('/api/decks/import-ydk', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name, ydk }),
  });
  if (!res.ok) throw new Error(await extractApiError(res));
  return res.json();
}

export async function searchCards(
  params: {
    q?: string;
    category?: string;
    subtype?: string;
    archetype?: string;
    attribute?: string;
    level?: string;
    min_atk?: string;
    limit?: number;
    offset?: number;
  },
  signal?: AbortSignal,
): Promise<{ total: number; cards: CardMeta[] }> {
  const qs = new URLSearchParams();
  Object.entries(params).forEach(([k, v]) => {
    if (v !== undefined && v !== '' && v !== 0) qs.set(k, String(v));
  });
  const res = await fetch(`/api/cards/search?${qs.toString()}`, { signal });
  if (!res.ok) throw new Error(await extractApiError(res));
  const data: { total: number; cards: CardMeta[] } = await res.json();
  for (const c of data.cards || []) {
    cardCache.set(c.id, c);
  }
  return data;
}

export async function searchDeclarableCards(
  q: string,
  opcodes: string[] = [],
  preferred: number[] = [],
  limit = 24,
): Promise<CardMeta[]> {
  const res = await fetch('/api/cards/declarable', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ q, opcodes, preferred, limit }),
  });
  if (!res.ok) return [];
  const data = await res.json();
  const cards: CardMeta[] = data.cards || [];
  for (const c of cards) {
    cardCache.set(c.id, c);
  }
  return cards;
}

export async function fetchCard(id: number): Promise<CardMeta | null> {
  if (!id) return null;
  if (cardCache.has(id)) return cardCache.get(id)!;
  const res = await fetch(`/api/cards/${id}`);
  if (!res.ok) return null;
  const card: CardMeta = await res.json();
  cardCache.set(id, card);
  return card;
}

export async function fetchCardsBatch(ids: number[]): Promise<Record<number, CardMeta>> {
  const missing = Array.from(new Set(ids.filter((id) => id > 0 && !cardCache.has(id))));
  if (missing.length > 0) {
    const res = await fetch('/api/cards/batch', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ids: missing }),
    });
    if (res.ok) {
      const data = await res.json();
      const map: Record<string, CardMeta> = data.cards || {};
      for (const [k, v] of Object.entries(map)) {
        cardCache.set(Number(k), v);
      }
    }
  }
  const out: Record<number, CardMeta> = {};
  for (const id of ids) {
    const c = cardCache.get(id);
    if (c) out[id] = c;
  }
  return out;
}

export async function fetchArchetypes(): Promise<string[]> {
  if (!archPromise) {
    archPromise = fetch('/api/archetypes')
      .then((res) => {
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        return res.json();
      })
      .then((data) => (Array.isArray(data.archetypes) ? data.archetypes : []))
      .catch((err) => {
        archPromise = null;
        throw err;
      });
  }
  return archPromise;
}

export async function askCoach(lang: Lang, state: BoardState, question = ''): Promise<{ enabled: boolean; advice: string }> {
  const res = await fetch('/api/coach/explain', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ lang, state, question }),
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `HTTP ${res.status}`);
  }
  return data;
}

const tldrCache = new Map<string, string>();

export async function askCardTLDR(cardId: number, lang: Lang): Promise<string> {
  const key = `${cardId}:${lang}`;
  if (tldrCache.has(key)) return tldrCache.get(key)!;
  const res = await fetch('/api/coach/card-tldr', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ card_id: cardId, lang }),
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `HTTP ${res.status}`);
  }
  const advice = (data.advice || '').trim();
  if (advice) tldrCache.set(key, advice);
  return advice;
}

// ---------------- PvP Room REST API ----------------

export async function createPvPRoom(req: {
  name: string;
  deck_id: string;
  format: 'mr5' | 'classic';
  match_format?: 'bo1' | 'bo3';
  turn_timer_sec: number;
  allow_coach: boolean;
}): Promise<{
  room: PvPRoomView;
  seat: number;
  seat_token: string;
  invite_token: string;
  invite_url: string;
}> {
  const res = await fetch('/api/pvp/rooms', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(req),
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
  return data;
}

export async function joinPvPRoom(
  code: string,
  req: {
    invite_token?: string;
    name: string;
    deck_id: string;
    seat_token?: string;
  },
): Promise<{
  room: PvPRoomView;
  seat: number;
  seat_token: string;
}> {
  const res = await fetch(`/api/pvp/rooms/${encodeURIComponent(code)}/join`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(req),
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
  return data;
}

// ---------------- Optional Accounts, Google OAuth & Stats API ----------------

export async function fetchAuthMe(): Promise<AuthMeResponse> {
  const res = await fetch('/api/auth/me');
  if (!res.ok) return { user: null, google_enabled: false, passcode_required: false };
  return res.json();
}

export async function registerLocalAccount(req: {
  username: string;
  display_name?: string;
  password: string;
}): Promise<{ user: AuthUser }> {
  const res = await fetch('/api/auth/register', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(req),
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
  return data;
}

export async function loginLocalAccount(req: {
  username: string;
  password: string;
}): Promise<{ user: AuthUser }> {
  const res = await fetch('/api/auth/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(req),
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
  return data;
}

export async function logoutAccount(): Promise<void> {
  await fetch('/api/auth/logout', { method: 'POST' });
}

export async function deleteMyAccount(): Promise<void> {
  const res = await fetch('/api/auth/me', { method: 'DELETE' });
  if (!res.ok) throw new Error(await extractApiError(res));
}

export async function fetchMyStats(): Promise<{
  stats: UserStats;
  history: MatchRecord[];
  favorites: string[];
}> {
  const res = await fetch('/api/stats/me');
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
  return data;
}

export async function saveCloudFavorites(favorites: string[]): Promise<void> {
  await fetch('/api/stats/favorites', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ favorites }),
  });
}

export async function fetchLeaderboard(): Promise<LeaderboardResponse> {
  const res = await fetch('/api/stats/leaderboard');
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
  return data;
}
