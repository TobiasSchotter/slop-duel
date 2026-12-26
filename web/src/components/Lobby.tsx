import React, { useEffect, useMemo, useState } from 'react';
import { Bot, Eye, Gauge, ShieldCheck, Sparkles, Star, Swords, Users, X } from 'lucide-react';
import { fetchCardsBatch } from '../api';
import { t } from '../i18n';
import { getCardRarity, isFoilEnabled } from '../rarity';
import { cardArtUrl, CardMeta, Deck, Lang, PvPRoomView, TYPE } from '../types';
import { CardInspector } from './CardInspector';
import { PvPRoomPanel } from './PvPRoomPanel';

export interface DuelLaunchConfig {
  playerDeckId: string;
  botDeckId: string;
  difficulty: 'beginner' | 'normal' | 'advanced' | 'pro';
  format: 'mr5' | 'classic';
  speed: 'slow' | 'normal' | 'fast';
}

interface Props {
  decks: Deck[];
  lang: Lang;
  beginnerHelp: boolean;
  onToggleBeginnerHelp: (v: boolean) => void;
  onStart: (cfg: DuelLaunchConfig) => void;
  totalCards: number;
  pvpModeInitial?: boolean;
  pvpRoom: PvPRoomView | null;
  pvpInviteUrl: string;
  pvpInitialCode?: string;
  pvpInitialInvite?: string;
  pvpBusy?: boolean;
  pvpError?: string;
  onPvPCreateRoom: (opts: {
    name: string;
    deckId: string;
    format: 'mr5' | 'classic';
    matchFormat: 'bo1' | 'bo3';
    turnTimerSec: number;
    allowCoach: boolean;
  }) => void;
  onPvPJoinRoom: (opts: { code: string; inviteToken: string; name: string; deckId: string }) => void;
  onPvPLeaveRoom: () => void;
  onPvPToggleReady: (ready: boolean) => void;
  onPvPSetDeck: (deckId: string) => void;
  onPvPSetName: (name: string) => void;
  onPvPSetSettings: (patch: {
    format?: 'mr5' | 'classic';
    match_format?: 'bo1' | 'bo3';
    turn_timer_sec?: number;
    allow_coach?: boolean;
  }) => void;
  cloudFavorites?: string[] | null;
  onFavoritesChange?: (favs: string[]) => void;
}

const CAT_ORDER: Deck['category'][] = ['starter', 'iconic', 'meta', 'custom'];
const FAV_STORAGE_KEY = 'slop_duel_fav_decks_v1';

function loadFavDecks(): string[] {
  try {
    const raw = localStorage.getItem(FAV_STORAGE_KEY);
    if (!raw) return ['meta-toon-ycs2026'];
    const arr = JSON.parse(raw);
    return Array.isArray(arr) ? arr.filter((x) => typeof x === 'string') : [];
  } catch {
    return ['meta-toon-ycs2026'];
  }
}

export const Lobby: React.FC<Props> = ({
  decks,
  lang,
  beginnerHelp,
  onToggleBeginnerHelp,
  onStart,
  totalCards,
  pvpModeInitial = false,
  pvpRoom,
  pvpInviteUrl,
  pvpInitialCode = '',
  pvpInitialInvite = '',
  pvpBusy = false,
  pvpError = '',
  onPvPCreateRoom,
  onPvPJoinRoom,
  onPvPLeaveRoom,
  onPvPToggleReady,
  onPvPSetDeck,
  onPvPSetName,
  onPvPSetSettings,
  cloudFavorites = null,
  onFavoritesChange,
}) => {
  const [lobbyMode, setLobbyMode] = useState<'bot' | 'pvp'>(
    pvpModeInitial || Boolean(pvpRoom) ? 'pvp' : 'bot',
  );
  const [playerDeckId, setPlayerDeckId] = useState('meta-toon-ycs2026');
  const [botDeckId, setBotDeckId] = useState('iconic-blue-eyes');
  const [difficulty, setDifficulty] = useState<DuelLaunchConfig['difficulty']>('normal');
  const [format, setFormat] = useState<DuelLaunchConfig['format']>('mr5');
  const [speed, setSpeed] = useState<DuelLaunchConfig['speed']>('slow');
  const [pickFor, setPickFor] = useState<'player' | 'bot'>('player');
  const [catFilter, setCatFilter] = useState<'all' | 'favorites' | Deck['category']>('all');
  const [favIds, setFavIds] = useState<string[]>(() => loadFavDecks());
  const [previewDeck, setPreviewDeck] = useState<Deck | null>(null);
  const foilOn = isFoilEnabled();

  useEffect(() => {
    if (cloudFavorites !== null) {
      setFavIds(cloudFavorites);
    }
  }, [cloudFavorites]);

  useEffect(() => {
    if (pvpRoom || pvpInitialCode) {
      setLobbyMode('pvp');
      setPickFor('player');
    }
  }, [pvpRoom, pvpInitialCode]);

  const handleSelectDeck = (id: string) => {
    if (lobbyMode === 'pvp' || pickFor === 'player') {
      setPlayerDeckId(id);
      if (lobbyMode === 'pvp' && pvpRoom) {
        onPvPSetDeck(id);
      }
    } else {
      setBotDeckId(id);
    }
  };

  const toggleFav = (id: string) => {
    setFavIds((prev) => {
      const next = prev.includes(id) ? prev.filter((x) => x !== id) : [id, ...prev];
      try {
        localStorage.setItem(FAV_STORAGE_KEY, JSON.stringify(next));
      } catch {
        // ignore quota errors
      }
      onFavoritesChange?.(next);
      return next;
    });
  };

  const pDeck = decks.find((d) => d.id === playerDeckId) || decks[0];
  const bDeck = decks.find((d) => d.id === botDeckId) || decks[1] || decks[0];

  const favDecks = useMemo(() => {
    const map = new Map(decks.map((d) => [d.id, d]));
    return favIds.map((id) => map.get(id)).filter((d): d is Deck => Boolean(d));
  }, [decks, favIds]);

  const grouped = useMemo(() => {
    if (catFilter === 'favorites') return [];
    return CAT_ORDER.map((cat) => ({
      cat,
      items: decks.filter((d) => d.category === cat),
    })).filter((g) => g.items.length > 0 && (catFilter === 'all' || catFilter === g.cat));
  }, [decks, catFilter]);

  const catLabel = (cat: Deck['category']) => {
    if (cat === 'starter') return t('catStarter', lang);
    if (cat === 'iconic') return t('catIconic', lang);
    if (cat === 'meta') return t('catMeta', lang);
    return t('catCustom', lang);
  };

  const renderDeckCard = (d: Deck) => {
    const isPlayer = d.id === playerDeckId;
    const isBot = lobbyMode === 'bot' && d.id === botDeckId;
    const isFav = favIds.includes(d.id);
    const active = lobbyMode === 'pvp' || pickFor === 'player' ? isPlayer : isBot;
    const coverId = d.cover_card_id || d.main[0];
    const rarity = getCardRarity(coverId);

    return (
      <div
        key={d.id}
        onClick={() => handleSelectDeck(d.id)}
        role="button"
        tabIndex={0}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            handleSelectDeck(d.id);
          }
        }}
        className={`group relative cursor-pointer text-left rounded-xl p-3 border transition flex gap-3 items-start ${
          active
            ? lobbyMode === 'pvp' || pickFor === 'player'
              ? 'bg-cyan-950/40 border-cyanfx shadow-glow'
              : 'bg-rose-950/40 border-rose-400'
            : 'bg-panel/80 border-borderline hover:border-slate-500'
        }`}
      >
        {/* Iconic Boss Monster Cropped Art Thumbnail */}
        <div className="relative w-16 h-16 rounded-xl overflow-hidden border border-gold/40 shrink-0 bg-slate-900 shadow-md">
          <img
            src={cardArtUrl(coverId, 'cropped')}
            onError={(e) => {
              const img = e.currentTarget;
              if (!img.dataset.fb) {
                img.dataset.fb = '1';
                img.src = cardArtUrl(coverId, 'small');
              }
            }}
            alt=""
            loading="lazy"
            decoding="async"
            className="w-full h-full object-cover group-hover:scale-105 transition-transform duration-300"
          />
          {foilOn && <span className={`foil-overlay foil-mini ${rarity.foilClass}`} />}
        </div>

        <div className="min-w-0 flex-1 space-y-1">
          <div className="flex items-start justify-between gap-1">
            <div
              className="font-bold text-sm text-white leading-snug line-clamp-2"
              title={lang === 'de' ? d.name_de : d.name_en}
            >
              {lang === 'de' ? d.name_de : d.name_en}
            </div>
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                toggleFav(d.id);
              }}
              className={`p-1 -mt-0.5 -mr-1 rounded-lg transition shrink-0 ${
                isFav
                  ? 'text-gold hover:text-amber-300'
                  : 'text-slate-600 hover:text-gold'
              }`}
              title={
                isFav
                  ? lang === 'de' ? 'Aus Favoriten entfernen' : 'Remove from favorites'
                  : lang === 'de' ? 'Als Favorit merken' : 'Add to favorites'
              }
            >
              <Star className={`w-4 h-4 ${isFav ? 'fill-gold' : ''}`} />
            </button>
          </div>
          <p className="text-[11px] text-slate-400 line-clamp-2 leading-relaxed">
            {lang === 'de' ? d.desc_de : d.desc_en}
          </p>
          <div className="flex flex-wrap items-center justify-between gap-1 pt-0.5 text-[10px] font-semibold">
            <div className="flex flex-wrap gap-1">
              <span className="px-1.5 py-0.5 rounded bg-abyss text-slate-300">
                {d.main.length} / {d.extra.length}
              </span>
              {isPlayer && (
                <span className="px-1.5 py-0.5 rounded bg-cyan-500/25 text-cyan-200">
                  {lang === 'de' ? 'Du' : 'You'}
                </span>
              )}
              {isBot && (
                <span className="px-1.5 py-0.5 rounded bg-rose-500/25 text-rose-200">Bot</span>
              )}
            </div>
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                setPreviewDeck(d);
              }}
              className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-slate-800/90 hover:bg-cyan-950 border border-borderline hover:border-cyanfx text-cyan-200 transition"
              title={lang === 'de' ? 'Alle Karten dieses Decks vorab ansehen' : 'Preview all cards in this deck'}
            >
              <Eye className="w-3 h-3" />
              {lang === 'de' ? 'Karten' : 'Cards'}
            </button>
          </div>
        </div>
      </div>
    );
  };

  return (
    <div className="max-w-7xl mx-auto p-4 sm:p-6 space-y-6 pb-12">
      {/* Mode Switcher: Solo vs Bot | PvP vs Friends */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex rounded-xl bg-panel border border-borderline p-1 shadow">
          <button
            type="button"
            onClick={() => setLobbyMode('bot')}
            className={`inline-flex items-center gap-2 px-4 py-2 rounded-lg text-xs sm:text-sm font-extrabold transition ${
              lobbyMode === 'bot'
                ? 'bg-amber-500 text-obsidian shadow'
                : 'text-slate-400 hover:text-white'
            }`}
          >
            <Bot className="w-4 h-4" />
            {lang === 'de' ? 'Gegen Bot (Solo)' : 'Vs. Bot (Solo)'}
          </button>
          <button
            type="button"
            onClick={() => {
              setLobbyMode('pvp');
              setPickFor('player');
            }}
            className={`inline-flex items-center gap-2 px-4 py-2 rounded-lg text-xs sm:text-sm font-extrabold transition ${
              lobbyMode === 'pvp'
                ? 'bg-cyan-500 text-obsidian shadow'
                : 'text-slate-400 hover:text-white'
            }`}
          >
            <Users className="w-4 h-4" />
            {lang === 'de' ? 'Gegen Freunde (PvP)' : 'Vs. Friends (PvP)'}
            {pvpRoom && (
              <span className="w-2 h-2 rounded-full bg-emerald-300 animate-pulse" />
            )}
          </button>
        </div>
        <div className="inline-flex items-center gap-2 text-xs font-semibold px-2.5 py-1 rounded-full bg-gold/15 text-gold border border-gold/30">
          <Sparkles className="w-3.5 h-3.5" />
          {totalCards.toLocaleString()} {lang === 'de' ? 'Karten • ocgcore v11' : 'Cards • ocgcore v11'}
        </div>
      </div>

      {lobbyMode === 'pvp' ? (
        <PvPRoomPanel
          lang={lang}
          decks={decks}
          selectedDeckId={playerDeckId}
          room={pvpRoom}
          inviteUrl={pvpInviteUrl}
          initialJoinCode={pvpInitialCode}
          initialInviteToken={pvpInitialInvite}
          busy={pvpBusy}
          error={pvpError}
          onCreateRoom={onPvPCreateRoom}
          onJoinRoom={onPvPJoinRoom}
          onLeaveRoom={onPvPLeaveRoom}
          onToggleReady={onPvPToggleReady}
          onUpdateName={onPvPSetName}
          onUpdateSettings={onPvPSetSettings}
        />
      ) : (
      <>
      {/* Hero Banner */}
      <div className="rounded-2xl bg-gradient-to-br from-panel via-abyss to-slate-950 border border-borderline p-5 sm:p-6 flex flex-col lg:flex-row lg:items-center justify-between gap-5 shadow-xl">
        <div className="space-y-1.5">
          <h1 className="text-2xl sm:text-3xl font-extrabold text-white tracking-tight">
            {t('lobbyTitle', lang)}
          </h1>
          <p className="text-sm text-slate-400 max-w-2xl">{t('lobbySub', lang)}</p>
        </div>

        {/* Selected Matchup Summary + Launch Button */}
        <div className="flex flex-col sm:flex-row items-stretch sm:items-center gap-3 shrink-0 min-w-0">
          {pDeck && bDeck && (
            <div className="flex items-center gap-2.5 sm:gap-3 px-3 sm:px-3.5 py-2.5 rounded-xl bg-obsidian/80 border border-borderline min-w-0">
              <button
                type="button"
                onClick={() => setPreviewDeck(pDeck)}
                className="flex items-center gap-2 hover:opacity-90 text-left min-w-0 flex-1"
                title={lang === 'de' ? pDeck.name_de : pDeck.name_en}
              >
                <div className="relative w-11 h-11 rounded-lg overflow-hidden border border-cyan-500/70 shrink-0 bg-slate-900">
                  <img
                    src={cardArtUrl(pDeck.cover_card_id || pDeck.main[0], 'cropped')}
                    className="w-full h-full object-cover"
                    alt=""
                  />
                  {foilOn && (
                    <span className={`foil-overlay foil-mini ${getCardRarity(pDeck.cover_card_id || pDeck.main[0]).foilClass}`} />
                  )}
                </div>
                <div className="text-xs min-w-0 flex-1 sm:max-w-[195px] xl:max-w-[240px]">
                  <div className="text-cyanfx font-semibold flex items-center gap-1">
                    {t('yourDeck', lang)} <Eye className="w-3 h-3 opacity-70 shrink-0" />
                  </div>
                  <div
                    className="text-white font-bold line-clamp-2 leading-tight"
                    title={lang === 'de' ? pDeck.name_de : pDeck.name_en}
                  >
                    {lang === 'de' ? pDeck.name_de : pDeck.name_en}
                  </div>
                </div>
              </button>
              <span className="text-gold font-black text-xs px-1 shrink-0">VS</span>
              <button
                type="button"
                onClick={() => setPreviewDeck(bDeck)}
                className="flex items-center gap-2 hover:opacity-90 text-left min-w-0 flex-1"
                title={lang === 'de' ? bDeck.name_de : bDeck.name_en}
              >
                <div className="relative w-11 h-11 rounded-lg overflow-hidden border border-rose-500/70 shrink-0 bg-slate-900">
                  <img
                    src={cardArtUrl(bDeck.cover_card_id || bDeck.main[0], 'cropped')}
                    className="w-full h-full object-cover"
                    alt=""
                  />
                  {foilOn && (
                    <span className={`foil-overlay foil-mini ${getCardRarity(bDeck.cover_card_id || bDeck.main[0]).foilClass}`} />
                  )}
                </div>
                <div className="text-xs min-w-0 flex-1 sm:max-w-[195px] xl:max-w-[240px]">
                  <div className="text-rose-400 font-semibold flex items-center gap-1">
                    {t('botDeck', lang)} <Eye className="w-3 h-3 opacity-70 shrink-0" />
                  </div>
                  <div
                    className="text-white font-bold line-clamp-2 leading-tight"
                    title={lang === 'de' ? bDeck.name_de : bDeck.name_en}
                  >
                    {lang === 'de' ? bDeck.name_de : bDeck.name_en}
                  </div>
                </div>
              </button>
            </div>
          )}

          <button
            onClick={() =>
              onStart({
                playerDeckId: pDeck?.id || 'meta-toon-ycs2026',
                botDeckId: bDeck?.id || 'iconic-blue-eyes',
                difficulty,
                format,
                speed,
              })
            }
            className="inline-flex items-center justify-center gap-2 px-6 py-3.5 rounded-xl bg-gradient-to-r from-amber-500 to-amber-600 hover:from-amber-400 hover:to-amber-500 text-obsidian font-extrabold text-base shadow-goldglow transition active:scale-[0.98]"
          >
            <Swords className="w-5 h-5" />
            {t('startDuel', lang)}
          </button>
        </div>
      </div>

      {/* Match Settings Strip */}
      <div className="grid sm:grid-cols-2 lg:grid-cols-4 gap-3">
        <div className="rounded-xl bg-panel border border-borderline p-3.5 space-y-2">
          <div className="flex items-center gap-1.5 text-xs font-semibold text-slate-300">
            <Bot className="w-4 h-4 text-rose-400" />
            {t('difficulty', lang)}
          </div>
          <div className="grid grid-cols-2 gap-1.5">
            {([
              ['beginner', t('diffBeginner', lang)],
              ['normal', t('diffNormal', lang)],
              ['advanced', t('diffAdvanced', lang)],
              ['pro', t('diffPro', lang)],
            ] as const).map(([val, label]) => (
              <button
                key={val}
                onClick={() => setDifficulty(val)}
                className={`px-2 py-1.5 rounded-lg text-xs font-semibold transition border ${
                  difficulty === val
                    ? 'bg-rose-500/20 border-rose-400 text-rose-200'
                    : 'bg-abyss border-borderline text-slate-400 hover:text-slate-200'
                }`}
              >
                {label}
              </button>
            ))}
          </div>
        </div>

        <div className="rounded-xl bg-panel border border-borderline p-3.5 space-y-2">
          <div className="flex items-center gap-1.5 text-xs font-semibold text-slate-300">
            <Gauge className="w-4 h-4 text-cyanfx" />
            {t('speed', lang)}
          </div>
          <div className="flex flex-col gap-1.5">
            {([
              ['slow', t('speedSlow', lang)],
              ['normal', t('speedNormal', lang)],
              ['fast', t('speedFast', lang)],
            ] as const).map(([val, label]) => (
              <button
                key={val}
                onClick={() => setSpeed(val)}
                className={`px-2.5 py-1 rounded-lg text-xs font-semibold text-left transition border ${
                  speed === val
                    ? 'bg-cyan-500/20 border-cyanfx text-cyan-200'
                    : 'bg-abyss border-borderline text-slate-400 hover:text-slate-200'
                }`}
              >
                {label}
              </button>
            ))}
          </div>
        </div>

        <div className="rounded-xl bg-panel border border-borderline p-3.5 space-y-2">
          <div className="flex items-center gap-1.5 text-xs font-semibold text-slate-300">
            <ShieldCheck className="w-4 h-4 text-gold" />
            {t('format', lang)}
          </div>
          <div className="flex flex-col gap-1.5">
            {([
              ['mr5', t('formatMR5', lang)],
              ['classic', t('formatClassic', lang)],
            ] as const).map(([val, label]) => (
              <button
                key={val}
                onClick={() => setFormat(val)}
                className={`px-2.5 py-1 rounded-lg text-xs font-semibold text-left transition border ${
                  format === val
                    ? 'bg-amber-500/20 border-gold text-amber-200'
                    : 'bg-abyss border-borderline text-slate-400 hover:text-slate-200'
                }`}
              >
                {label}
              </button>
            ))}
          </div>
        </div>

        <div className="rounded-xl bg-panel border border-borderline p-3.5 flex flex-col justify-between gap-2">
          <div className="flex items-center gap-1.5 text-xs font-semibold text-slate-300">
            <Sparkles className="w-4 h-4 text-emerald-400" />
            {lang === 'de' ? 'Lern-Assistent' : 'Learning Assistant'}
          </div>
          <label className="flex items-start gap-2.5 cursor-pointer text-xs text-slate-300">
            <input
              type="checkbox"
              checked={beginnerHelp}
              onChange={(e) => onToggleBeginnerHelp(e.target.checked)}
              className="mt-0.5 accent-cyan-400 w-4 h-4"
            />
            <span>{t('beginnerHelp', lang)}</span>
          </label>
          <p className="text-[11px] text-slate-500">
            {lang === 'de'
              ? 'Übungs-Undo & Pause/Einzelschritt sind im Duell jederzeit verfügbar.'
              : 'Practice Undo & Pause/Step controls are always available in-duel.'}
          </p>
        </div>
      </div>
      </>
      )}

      {/* Deck Picker Controls */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        {lobbyMode === 'bot' ? (
          <div className="inline-flex rounded-xl bg-panel border border-borderline p-1">
            <button
              onClick={() => setPickFor('player')}
              className={`px-3.5 py-1.5 rounded-lg text-xs font-bold transition ${
                pickFor === 'player' ? 'bg-cyan-500/25 text-cyan-200' : 'text-slate-400 hover:text-white'
              }`}
            >
              1. {t('yourDeck', lang)}
            </button>
            <button
              onClick={() => setPickFor('bot')}
              className={`px-3.5 py-1.5 rounded-lg text-xs font-bold transition ${
                pickFor === 'bot' ? 'bg-rose-500/25 text-rose-200' : 'text-slate-400 hover:text-white'
              }`}
            >
              2. {t('botDeck', lang)}
            </button>
          </div>
        ) : (
          <div className="text-xs font-bold text-cyan-200 bg-cyan-950/50 border border-cyan-500/40 px-3 py-1.5 rounded-xl">
            {lang === 'de'
              ? 'Wähle dein PvP-Deck (Klick übernimmt es sofort):'
              : 'Pick your PvP deck (click applies immediately):'}
          </div>
        )}

        <div className="flex flex-wrap gap-1.5">
          {(['all', 'favorites', 'starter', 'iconic', 'meta', 'custom'] as const).map((cat) => (
            <button
              key={cat}
              onClick={() => setCatFilter(cat)}
              className={`px-3 py-1 rounded-lg text-xs font-semibold border transition inline-flex items-center gap-1 ${
                catFilter === cat
                  ? 'bg-gold/20 border-gold text-gold'
                  : 'bg-panel border-borderline text-slate-400 hover:text-slate-200'
              }`}
            >
              {cat === 'favorites' && <Star className="w-3 h-3 fill-gold text-gold" />}
              {cat === 'all'
                ? lang === 'de' ? 'Alle Decks' : 'All Decks'
                : cat === 'favorites'
                  ? `${lang === 'de' ? 'Favoriten' : 'Favorites'} (${favDecks.length})`
                  : catLabel(cat)}
            </button>
          ))}
        </div>
      </div>

      {/* Pinned Favorites Section (shown at top when viewing All or Favorites) */}
      {(catFilter === 'all' || catFilter === 'favorites') && favDecks.length > 0 && (
        <div className="space-y-2.5">
          <h3 className="text-sm font-bold text-gold uppercase tracking-wider flex items-center gap-1.5">
            <Star className="w-4 h-4 fill-gold" />
            {lang === 'de' ? 'Deine Favoriten' : 'Your Favorites'}
          </h3>
          <div className="grid sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-3">
            {favDecks.map((d) => renderDeckCard(d))}
          </div>
        </div>
      )}

      {catFilter === 'favorites' && favDecks.length === 0 && (
        <div className="rounded-xl bg-panel/60 border border-borderline p-8 text-center text-sm text-slate-400">
          {lang === 'de'
            ? 'Noch keine Favoriten gesetzt — klicke auf den ★ Stern bei deinen 1–2 Lieblingsdecks!'
            : 'No favorites yet — click the ★ star on your favorite decks!'}
        </div>
      )}

      {/* Deck Grid */}
      <div className="space-y-6">
        {grouped.map((g) => (
          <div key={g.cat} className="space-y-2.5">
            <h3 className="text-sm font-bold text-slate-300 uppercase tracking-wider">{catLabel(g.cat)}</h3>
            <div className="grid sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-3">
              {g.items.map((d) => renderDeckCard(d))}
            </div>
          </div>
        ))}
      </div>

      {/* Subtle Open-Source & Fan-Project Footer */}
      <footer className="pt-6 mt-4 border-t border-borderline/60 flex flex-col sm:flex-row sm:items-center justify-between gap-2 text-[11px] text-slate-500">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
          <a
            href="https://github.com/TobiasSchotter/slop-duel"
            target="_blank"
            rel="noopener noreferrer"
            className="text-slate-400 hover:text-gold transition underline-offset-2 hover:underline"
          >
            GitHub (AGPL-3.0)
          </a>
          <span aria-hidden="true">•</span>
          <a
            href="https://ygoprodeck.com/api-guide/"
            target="_blank"
            rel="noopener noreferrer"
            className="text-slate-400 hover:text-cyanfx transition underline-offset-2 hover:underline"
          >
            {lang === 'de' ? 'Kartendaten: YGOPRODeck API' : 'Card data: YGOPRODeck API'}
          </a>
        </div>
        <p className="text-slate-500 leading-snug">
          {lang === 'de'
            ? 'Inoffizielles, nicht-kommerzielles Fan-Projekt — nicht verbunden mit Konami, Shueisha oder TV Tokyo.'
            : 'Unofficial, non-commercial fan project — not affiliated with Konami, Shueisha, or TV Tokyo.'}
        </p>
      </footer>

      {/* Full Deck Preview Modal */}
      {previewDeck && (
        <DeckPreviewModal
          deck={previewDeck}
          lang={lang}
          beginnerHelp={beginnerHelp}
          isPvP={lobbyMode === 'pvp'}
          isFav={favIds.includes(previewDeck.id)}
          isPlayer={previewDeck.id === playerDeckId}
          isBot={previewDeck.id === botDeckId}
          foilOn={foilOn}
          onToggleFav={() => toggleFav(previewDeck.id)}
          onPickPlayer={() => handleSelectDeck(previewDeck.id)}
          onPickBot={() => setBotDeckId(previewDeck.id)}
          onClose={() => setPreviewDeck(null)}
        />
      )}
    </div>
  );
};

interface PreviewProps {
  deck: Deck;
  lang: Lang;
  beginnerHelp: boolean;
  isPvP: boolean;
  isFav: boolean;
  isPlayer: boolean;
  isBot: boolean;
  foilOn: boolean;
  onToggleFav: () => void;
  onPickPlayer: () => void;
  onPickBot: () => void;
  onClose: () => void;
}

const DeckPreviewModal: React.FC<PreviewProps> = ({
  deck,
  lang,
  beginnerHelp,
  isPvP,
  isFav,
  isPlayer,
  isBot,
  foilOn,
  onToggleFav,
  onPickPlayer,
  onPickBot,
  onClose,
}) => {
  const [metas, setMetas] = useState<Record<number, CardMeta>>({});
  const [inspectId, setInspectId] = useState<number>(deck.cover_card_id || deck.main[0] || 0);

  useEffect(() => {
    const allIds = [...deck.main, ...deck.extra, ...(deck.side || [])];
    fetchCardsBatch(allIds).then(setMetas).catch(() => {});
  }, [deck]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const groupCounts = (ids: number[]) => {
    const order: number[] = [];
    const counts = new Map<number, number>();
    for (const id of ids) {
      if (!counts.has(id)) order.push(id);
      counts.set(id, (counts.get(id) || 0) + 1);
    }
    return order.map((id) => ({ id, count: counts.get(id) || 1 }));
  };

  const mainGrouped = useMemo(() => groupCounts(deck.main), [deck.main]);
  const extraGrouped = useMemo(() => groupCounts(deck.extra), [deck.extra]);
  const sideGrouped = useMemo(() => groupCounts(deck.side || []), [deck.side]);

  const mainBreakdown = useMemo(() => {
    let monsters = 0;
    let spells = 0;
    let traps = 0;
    for (const id of deck.main) {
      const m = metas[id];
      if (!m) continue;
      if (m.type & TYPE.MONSTER) monsters++;
      else if (m.type & TYPE.SPELL) spells++;
      else if (m.type & TYPE.TRAP) traps++;
    }
    return { monsters, spells, traps };
  }, [deck.main, metas]);

  const renderSection = (title: string, items: { id: number; count: number }[], total: number, badgeCls: string) => {
    if (items.length === 0) return null;
    return (
      <div className="space-y-2">
        <div className="flex items-center gap-2">
          <h4 className="text-xs font-extrabold uppercase tracking-wider text-slate-200">{title}</h4>
          <span className={`px-2 py-0.5 rounded-full text-[10px] font-bold ${badgeCls}`}>{total}</span>
        </div>
        <div className="grid grid-cols-4 sm:grid-cols-6 md:grid-cols-7 xl:grid-cols-8 gap-2">
          {items.map(({ id, count }) => {
            const m = metas[id];
            const r = getCardRarity(id, m?.type || 0);
            const isSel = inspectId === id;
            const name = m ? (lang === 'de' ? m.name_de || m.name_en : m.name_en || m.name_de) : `#${id}`;
            return (
              <button
                key={id}
                type="button"
                onMouseEnter={() => setInspectId(id)}
                onClick={() => setInspectId(id)}
                className={`group relative rounded-lg overflow-hidden border text-left transition bg-slate-900 ${
                  isSel ? 'border-gold ring-2 ring-gold/60 scale-[1.03] z-10' : 'border-borderline hover:border-cyanfx'
                }`}
                title={name}
              >
                <div className="relative aspect-[59/86]">
                  <img
                    src={cardArtUrl(id, 'small')}
                    alt={name}
                    loading="lazy"
                    decoding="async"
                    className="w-full h-full object-cover"
                  />
                  {foilOn && <span className={`foil-overlay foil-mini ${r.foilClass}`} />}
                  <span className="absolute top-1 right-1 px-1.5 py-0.2 rounded bg-obsidian/90 border border-gold/70 text-[10px] font-black text-gold">
                    ×{count}
                  </span>
                </div>
                <div className="px-1 py-0.5 text-[9px] font-semibold text-slate-200 truncate bg-abyss/95">
                  {name}
                </div>
              </button>
            );
          })}
        </div>
      </div>
    );
  };

  const coverId = deck.cover_card_id || deck.main[0];

  return (
    <div
      className="fixed inset-0 z-50 bg-black/80 backdrop-blur-sm flex items-center justify-center p-2 sm:p-5"
      onClick={onClose}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="w-full max-w-7xl h-[90vh] rounded-2xl bg-obsidian border border-cyan-500/50 shadow-2xl flex flex-col overflow-hidden"
      >
        {/* Top Deck Preview Header */}
        <div className="px-4 py-3 bg-abyss border-b border-borderline flex flex-wrap items-center justify-between gap-3 shrink-0">
          <div className="flex items-center gap-3 min-w-0">
            <div className="relative w-12 h-12 rounded-xl overflow-hidden border border-gold/60 shrink-0">
              <img src={cardArtUrl(coverId, 'cropped')} alt="" className="w-full h-full object-cover" />
              {foilOn && <span className={`foil-overlay foil-mini ${getCardRarity(coverId).foilClass}`} />}
            </div>
            <div className="min-w-0 flex-1">
              <div className="flex items-start gap-2">
                <h3
                  className="font-extrabold text-base sm:text-lg text-white leading-tight line-clamp-2"
                  title={lang === 'de' ? deck.name_de : deck.name_en}
                >
                  {lang === 'de' ? deck.name_de : deck.name_en}
                </h3>
                <button
                  type="button"
                  onClick={onToggleFav}
                  className={`p-1 rounded-lg border transition shrink-0 ${
                    isFav
                      ? 'bg-gold/15 border-gold text-gold'
                      : 'bg-panel border-borderline text-slate-400 hover:text-gold'
                  }`}
                >
                  <Star className={`w-4 h-4 ${isFav ? 'fill-gold' : ''}`} />
                </button>
              </div>
              <p className="text-xs text-slate-400 line-clamp-2 leading-snug mt-0.5">
                {lang === 'de' ? deck.desc_de : deck.desc_en}
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <div className="hidden md:flex items-center gap-1.5 text-[11px] font-semibold mr-2">
              <span className="px-2 py-0.5 rounded bg-amber-950/60 border border-amber-600/40 text-amber-200">
                {mainBreakdown.monsters} {lang === 'de' ? 'Monster' : 'Monsters'}
              </span>
              <span className="px-2 py-0.5 rounded bg-emerald-950/60 border border-emerald-600/40 text-emerald-200">
                {mainBreakdown.spells} {lang === 'de' ? 'Zauber' : 'Spells'}
              </span>
              <span className="px-2 py-0.5 rounded bg-fuchsia-950/60 border border-fuchsia-600/40 text-fuchsia-200">
                {mainBreakdown.traps} {lang === 'de' ? 'Fallen' : 'Traps'}
              </span>
            </div>

            <button
              type="button"
              onClick={onPickPlayer}
              className={`px-3 py-1.5 rounded-lg text-xs font-bold border transition ${
                isPlayer
                  ? 'bg-cyan-500/30 border-cyanfx text-cyan-100'
                  : 'bg-panel hover:bg-cyan-950/50 border-borderline text-slate-200'
              }`}
            >
              {isPlayer
                ? lang === 'de' ? '✓ Dein Deck' : '✓ Your Deck'
                : lang === 'de' ? 'Als mein Deck wählen' : 'Use as My Deck'}
            </button>
            {!isPvP && (
              <button
                type="button"
                onClick={onPickBot}
                className={`px-3 py-1.5 rounded-lg text-xs font-bold border transition ${
                  isBot
                    ? 'bg-rose-500/30 border-rose-400 text-rose-100'
                    : 'bg-panel hover:bg-rose-950/50 border-borderline text-slate-200'
                }`}
              >
                {isBot
                  ? lang === 'de' ? '✓ Bot-Deck' : '✓ Bot Deck'
                  : lang === 'de' ? 'Als Bot-Deck wählen' : 'Use as Bot Deck'}
              </button>
            )}
            <button
              type="button"
              onClick={onClose}
              aria-label={lang === 'de' ? 'Schließen' : 'Close'}
              className="p-1.5 rounded-lg bg-panel hover:bg-slate-800 border border-borderline text-slate-300"
            >
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>

        {/* 2-Column Body: Scrollable Card Grid + Live CardInspector */}
        <div className="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-12 overflow-hidden">
          <div className="lg:col-span-8 overflow-y-auto p-4 space-y-5">
            {renderSection(
              'Main Deck',
              mainGrouped,
              deck.main.length,
              'bg-cyan-500/20 text-cyan-200 border border-cyan-500/40',
            )}
            {renderSection(
              'Extra Deck',
              extraGrouped,
              deck.extra.length,
              'bg-purple-500/20 text-purple-200 border border-purple-500/40',
            )}
            {renderSection(
              'Side Deck',
              sideGrouped,
              (deck.side || []).length,
              'bg-slate-700/60 text-slate-200 border border-slate-600',
            )}
          </div>

          <aside className="hidden lg:flex lg:col-span-4 flex-col bg-panel/70 border-l border-borderline overflow-hidden min-h-0">
            <div className="px-3 py-2 border-b border-borderline text-xs font-bold text-slate-400 uppercase tracking-wider shrink-0">
              {t('cardInspector', lang)}
            </div>
            <div className="flex-1 min-h-0 overflow-hidden">
              <CardInspector cardId={inspectId} lang={lang} beginnerHelp={beginnerHelp} />
            </div>
          </aside>
        </div>
      </div>
    </div>
  );
};
