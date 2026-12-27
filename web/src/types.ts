export type Lang = 'de' | 'en';

export interface CardMeta {
  id: number;
  alias: number;
  type: number;
  atk: number;
  def: number;
  level: number;
  race: number;
  attribute: number;
  lscale: number;
  rscale: number;
  link_marker: number;
  name_de: string;
  desc_de: string;
  name_en: string;
  desc_en: string;
  archetype: string;
  frame_type: string;
  has_de: boolean;
}

export interface Deck {
  id: string;
  name_de: string;
  name_en: string;
  category: 'starter' | 'iconic' | 'meta' | 'custom';
  difficulty: string;
  desc_de: string;
  desc_en: string;
  cover_card_id: number;
  main: number[];
  extra: number[];
  side: number[];
  is_custom: boolean;
}

export interface CardView {
  code: number;
  name_de?: string;
  name_en?: string;
  position: number;
  type?: number;
  level?: number;
  rank?: number;
  attribute?: number;
  attack?: number;
  defense?: number;
  base_attack?: number;
  base_defense?: number;
  overlays?: number[];
  counters?: number;
  lscale?: number;
  rscale?: number;
  link?: number;
  link_marker?: number;
  sequence: number;
  location: number;
  controller: number;
  hidden?: boolean;
  disabled?: boolean;
}

export interface PlayerHintView {
  desc: number;
  code?: number;
  text: string;
}

export interface PlayerBoard {
  lp: number;
  deck_count: number;
  extra_count: number;
  hand: CardView[];
  mzone: (CardView | null)[];
  szone: (CardView | null)[];
  grave: CardView[];
  banished: CardView[];
  extra: CardView[];
  deck?: number[];
  active_hints?: PlayerHintView[];
}

export interface ChainLinkView {
  link_no: number;
  code: number;
  name_de: string;
  name_en: string;
  controller: number;
  location: number;
  sequence: number;
  effect_text?: string;
  resolving?: boolean;
  negated?: boolean;
}

export interface LogEntry {
  id: number;
  turn: number;
  phase: string;
  kind: string;
  card_code?: number;
  text_de: string;
  text_en: string;
}

export interface PromptCard {
  index: number;
  code: number;
  name_de: string;
  name_en: string;
  controller: number;
  location: number;
  sequence: number;
  position?: number;
  desc?: number;
  effect_text?: string;
  direct_atk?: boolean;
  tribute_val?: number;
  sum_param?: number;
  counters?: number;
  must_select?: boolean;
  selected?: boolean;
}

export interface PromptOption {
  index: number;
  code: number;
  text_de: string;
  text_en: string;
}

export interface Prompt {
  type: number;
  kind:
    | 'idle'
    | 'battle'
    | 'chain'
    | 'card'
    | 'tribute'
    | 'unselect'
    | 'position'
    | 'place'
    | 'yesno'
    | 'effectyn'
    | 'option'
    | 'sum'
    | 'sort'
    | 'counter'
    | 'rps'
    | 'announce';
  player: number;
  title_de: string;
  title_en: string;
  cancelable: boolean;
  finishable?: boolean;
  forced?: boolean;
  min?: number;
  max?: number;
  target_sum?: number;
  sum_exact?: boolean;
  card_code?: number;
  effect_text?: string;
  positions?: number;
  place_count?: number;
  place_mask?: number;
  counter_type?: number;
  counter_name?: string;
  counter_count?: number;
  can_to_bp?: boolean;
  can_to_m2?: boolean;
  can_to_ep?: boolean;
  can_shuffle?: boolean;
  summons?: PromptCard[];
  spsummons?: PromptCard[];
  repos?: PromptCard[];
  msets?: PromptCard[];
  ssets?: PromptCard[];
  activates?: PromptCard[];
  attacks?: PromptCard[];
  cards?: PromptCard[];
  options?: PromptOption[];
  announce_bit?: number;
  announce_opcodes?: string[];
  numbers?: number[];
}

export interface ResumeState {
  seed: string;
  format: string;
  difficulty: string;
  speed: string;
  chain_mode: string;
  steps: { p: number; r: string }[];
  checkpoints: number[];
}

export interface BoardState {
  turn: number;
  turn_player: number;
  phase: number;
  phase_name: string;
  players: [PlayerBoard, PlayerBoard];
  chain?: ChainLinkView[];
  prompt?: Prompt;
  waiting_for_opponent?: boolean;
  winner?: number | null;
  win_reason_de?: string;
  win_reason_en?: string;
  can_undo: boolean;
  difficulty: string;
  speed: string;
  paused: boolean;
  chain_mode: string;
  format: string;
  mode?: 'bot' | 'pvp';
  my_name?: string;
  opponent_name?: string;
  opponent_connected?: boolean;
  turn_timer_sec?: number;
  turn_remaining_sec?: number;
  bot_note_de?: string;
  bot_note_en?: string;
  last_event?: LogEntry;
  recent_logs?: LogEntry[];
  resume?: ResumeState;
}

export interface PvPSeatView {
  seat: number;
  occupied: boolean;
  name?: string;
  deck_id?: string;
  deck_selected: boolean;
  ready: boolean;
  connected: boolean;
  rematch_want: boolean;
}

export interface PvPRoomView {
  code: string;
  invite_token?: string;
  status: 'waiting' | 'playing' | 'between_games' | 'finished';
  format: 'mr5' | 'classic' | string;
  match_format: 'bo1' | 'bo3';
  series_wins: [number, number]; // viewer-relative: [myWins, oppWins]
  game_number: number;
  series_winner?: number | null; // viewer-relative: 0 = me, 1 = opp
  turn_timer_sec: number;
  allow_coach: boolean;
  my_seat: number;
  match_count: number;
  created_at: number;
  seats: [PvPSeatView, PvPSeatView];
}

export interface PvPTimerTick {
  my_remaining_sec: number;
  opponent_remaining_sec: number;
  turn_timer_sec: number;
  active_player: number;
}

export interface AuthUser {
  id: number;
  username: string;
  display_name: string;
  email?: string;
  avatar_url?: string;
  has_google: boolean;
  elo: number;
  created_at: number;
}

export interface AuthMeResponse {
  user: AuthUser | null;
  google_enabled: boolean;
  passcode_required: boolean;
}

export interface MatchRecord {
  id: number;
  mode: 'bot' | 'pvp';
  match_format: 'bo1' | 'bo3';
  series_score?: string;
  opponent_name: string;
  my_deck_id: string;
  my_deck_name: string;
  opp_deck_id?: string;
  opp_deck_name?: string;
  difficulty?: string;
  result: 'win' | 'loss' | 'draw';
  turns: number;
  my_lp: number;
  opp_lp: number;
  win_reason_de: string;
  win_reason_en: string;
  elo_delta?: number;
  played_at: number;
}

export interface DeckStat {
  deck_id: string;
  deck_name: string;
  games: number;
  wins: number;
  losses: number;
  draws: number;
  winrate: number;
}

export interface UserStats {
  total_games: number;
  wins: number;
  losses: number;
  draws: number;
  winrate: number;
  pvp_games: number;
  pvp_wins: number;
  bot_games: number;
  bot_wins: number;
  current_streak: number;
  best_streak: number;
  elo: number;
  decks: DeckStat[];
}

export interface LeaderboardEntry {
  rank: number;
  user_id: number;
  username: string;
  display_name: string;
  avatar_url?: string;
  elo: number;
  pvp_wins: number;
  pvp_losses: number;
  total_wins: number;
  total_games: number;
  winrate: number;
}

export interface LeaderboardResponse {
  players: LeaderboardEntry[];
  top_decks: DeckStat[];
}

// Engine constants matching internal/ocgcore/constants.go
export const LOC = {
  DECK: 0x01,
  HAND: 0x02,
  MZONE: 0x04,
  SZONE: 0x08,
  GRAVE: 0x10,
  REMOVED: 0x20,
  EXTRA: 0x40,
  OVERLAY: 0x80,
} as const;

export const POS = {
  FACEUP_ATTACK: 0x1,
  FACEDOWN_ATTACK: 0x2,
  FACEUP_DEFENSE: 0x4,
  FACEDOWN_DEFENSE: 0x8,
  FACEUP: 0x5,
  FACEDOWN: 0xa,
  ATTACK: 0x3,
  DEFENSE: 0xc,
} as const;

export const TYPE = {
  MONSTER: 0x1,
  SPELL: 0x2,
  TRAP: 0x4,
  NORMAL: 0x10,
  EFFECT: 0x20,
  FUSION: 0x40,
  RITUAL: 0x80,
  TUNER: 0x1000,
  SYNCHRO: 0x2000,
  QUICKPLAY: 0x10000,
  CONTINUOUS: 0x20000,
  EQUIP: 0x40000,
  FIELD: 0x80000,
  COUNTER: 0x100000,
  FLIP: 0x200000,
  TOON: 0x400000,
  XYZ: 0x800000,
  PENDULUM: 0x1000000,
  LINK: 0x4000000,
} as const;

export function isExtraDeckCard(type: number): boolean {
  return (type & (TYPE.FUSION | TYPE.SYNCHRO | TYPE.XYZ | TYPE.LINK)) !== 0;
}

export function cardArtUrl(id: number, size: 'small' | 'full' | 'cropped' = 'small'): string {
  return `/api/cards/${id}/art?size=${size}`;
}

export function attrLabel(attr: number, lang: Lang): string {
  const de: Record<number, string> = {
    1: 'ERDE',
    2: 'WASSER',
    4: 'FEUER',
    8: 'WIND',
    16: 'LICHT',
    32: 'FINSTERNIS',
    64: 'GÖTTLICH',
  };
  const en: Record<number, string> = {
    1: 'EARTH',
    2: 'WATER',
    4: 'FIRE',
    8: 'WIND',
    16: 'LIGHT',
    32: 'DARK',
    64: 'DIVINE',
  };
  return (lang === 'de' ? de[attr] : en[attr]) || '';
}

export function cardTypeLabel(type: number, lang: Lang): string {
  const tags: string[] = [];
  if (type & TYPE.MONSTER) {
    if (type & TYPE.FUSION) tags.push('Fusion');
    if (type & TYPE.SYNCHRO) tags.push('Synchro');
    if (type & TYPE.XYZ) tags.push('Xyz');
    if (type & TYPE.LINK) tags.push('Link');
    if (type & TYPE.RITUAL) tags.push('Ritual');
    if (type & TYPE.PENDULUM) tags.push(lang === 'de' ? 'Pendel' : 'Pendulum');
    if (type & TYPE.TUNER) tags.push(lang === 'de' ? 'Empfänger' : 'Tuner');
    if (type & TYPE.TOON) tags.push('Toon');
    if (type & TYPE.FLIP) tags.push('Flipp');
    if (type & TYPE.NORMAL) tags.push('Normal');
    else if (type & TYPE.EFFECT) tags.push(lang === 'de' ? 'Effekt' : 'Effect');
    tags.push('Monster');
  } else if (type & TYPE.SPELL) {
    if (type & TYPE.QUICKPLAY) tags.push(lang === 'de' ? 'Schnellzauber' : 'Quick-Play Spell');
    else if (type & TYPE.CONTINUOUS) tags.push(lang === 'de' ? 'Permanenter Zauber' : 'Continuous Spell');
    else if (type & TYPE.FIELD) tags.push(lang === 'de' ? 'Spielfeldzauber' : 'Field Spell');
    else if (type & TYPE.EQUIP) tags.push(lang === 'de' ? 'Ausrüstungszauber' : 'Equip Spell');
    else if (type & TYPE.RITUAL) tags.push(lang === 'de' ? 'Ritualzauber' : 'Ritual Spell');
    else tags.push(lang === 'de' ? 'Normaler Zauber' : 'Normal Spell');
  } else if (type & TYPE.TRAP) {
    if (type & TYPE.COUNTER) tags.push(lang === 'de' ? 'Konterfalle' : 'Counter Trap');
    else if (type & TYPE.CONTINUOUS) tags.push(lang === 'de' ? 'Permanente Falle' : 'Continuous Trap');
    else tags.push(lang === 'de' ? 'Normale Falle' : 'Normal Trap');
  }
  return tags.join(' / ');
}
