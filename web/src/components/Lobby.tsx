import React, { useMemo, useState } from 'react';
import { Bot, Gauge, ShieldCheck, Sparkles, Swords } from 'lucide-react';
import { t } from '../i18n';
import { cardArtUrl, Deck, Lang } from '../types';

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
}

const CAT_ORDER: Deck['category'][] = ['starter', 'iconic', 'meta', 'custom'];

export const Lobby: React.FC<Props> = ({
  decks,
  lang,
  beginnerHelp,
  onToggleBeginnerHelp,
  onStart,
  totalCards,
}) => {
  const [playerDeckId, setPlayerDeckId] = useState(decks[0]?.id || 'starter-classic');
  const [botDeckId, setBotDeckId] = useState('iconic-blue-eyes');
  const [difficulty, setDifficulty] = useState<DuelLaunchConfig['difficulty']>('normal');
  const [format, setFormat] = useState<DuelLaunchConfig['format']>('mr5');
  const [speed, setSpeed] = useState<DuelLaunchConfig['speed']>('slow');
  const [pickFor, setPickFor] = useState<'player' | 'bot'>('player');
  const [catFilter, setCatFilter] = useState<'all' | Deck['category']>('all');

  const pDeck = decks.find((d) => d.id === playerDeckId) || decks[0];
  const bDeck = decks.find((d) => d.id === botDeckId) || decks[1] || decks[0];

  const grouped = useMemo(() => {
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

  return (
    <div className="max-w-7xl mx-auto p-4 sm:p-6 space-y-6 pb-12">
      {/* Hero Banner */}
      <div className="rounded-2xl bg-gradient-to-br from-panel via-abyss to-slate-950 border border-borderline p-5 sm:p-6 flex flex-col lg:flex-row lg:items-center justify-between gap-5 shadow-xl">
        <div className="space-y-1.5">
          <div className="inline-flex items-center gap-2 text-xs font-semibold px-2.5 py-1 rounded-full bg-gold/15 text-gold border border-gold/30">
            <Sparkles className="w-3.5 h-3.5" />
            {totalCards.toLocaleString()} {lang === 'de' ? 'Karten • Native ocgcore v11 Engine' : 'Cards • Native ocgcore v11 Engine'}
          </div>
          <h1 className="text-2xl sm:text-3xl font-extrabold text-white tracking-tight">
            {t('lobbyTitle', lang)}
          </h1>
          <p className="text-sm text-slate-400 max-w-2xl">{t('lobbySub', lang)}</p>
        </div>

        {/* Selected Matchup Summary + Launch Button */}
        <div className="flex flex-col sm:flex-row items-stretch sm:items-center gap-3 shrink-0">
          {pDeck && bDeck && (
            <div className="flex items-center gap-3 px-3.5 py-2.5 rounded-xl bg-obsidian/80 border border-borderline">
              <div className="flex items-center gap-2">
                <img
                  src={cardArtUrl(pDeck.cover_card_id || pDeck.main[0], 'small')}
                  className="w-9 h-12 rounded object-cover border border-cyan-500/60"
                  alt=""
                />
                <div className="text-xs max-w-[120px]">
                  <div className="text-cyanfx font-semibold">{t('yourDeck', lang)}</div>
                  <div className="text-white font-bold truncate">{lang === 'de' ? pDeck.name_de : pDeck.name_en}</div>
                </div>
              </div>
              <span className="text-gold font-black text-xs px-1">VS</span>
              <div className="flex items-center gap-2">
                <img
                  src={cardArtUrl(bDeck.cover_card_id || bDeck.main[0], 'small')}
                  className="w-9 h-12 rounded object-cover border border-rose-500/60"
                  alt=""
                />
                <div className="text-xs max-w-[120px]">
                  <div className="text-rose-400 font-semibold">{t('botDeck', lang)}</div>
                  <div className="text-white font-bold truncate">{lang === 'de' ? bDeck.name_de : bDeck.name_en}</div>
                </div>
              </div>
            </div>
          )}

          <button
            onClick={() =>
              onStart({
                playerDeckId: pDeck?.id || 'starter-classic',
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
                className={`px-2.5 py-1.5 rounded-lg text-xs font-semibold text-left transition border ${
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

      {/* Deck Picker Controls */}
      <div className="flex flex-wrap items-center justify-between gap-3">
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

        <div className="flex flex-wrap gap-1.5">
          {(['all', 'starter', 'iconic', 'meta', 'custom'] as const).map((cat) => (
            <button
              key={cat}
              onClick={() => setCatFilter(cat)}
              className={`px-3 py-1 rounded-lg text-xs font-semibold border transition ${
                catFilter === cat
                  ? 'bg-gold/20 border-gold text-gold'
                  : 'bg-panel border-borderline text-slate-400 hover:text-slate-200'
              }`}
            >
              {cat === 'all' ? (lang === 'de' ? 'Alle Decks' : 'All Decks') : catLabel(cat)}
            </button>
          ))}
        </div>
      </div>

      {/* Deck Grid */}
      <div className="space-y-6">
        {grouped.map((g) => (
          <div key={g.cat} className="space-y-2.5">
            <h3 className="text-sm font-bold text-slate-300 uppercase tracking-wider">{catLabel(g.cat)}</h3>
            <div className="grid sm:grid-cols-2 lg:grid-cols-4 gap-3">
              {g.items.map((d) => {
                const isPlayer = d.id === playerDeckId;
                const isBot = d.id === botDeckId;
                const active = pickFor === 'player' ? isPlayer : isBot;
                return (
                  <button
                    key={d.id}
                    onClick={() => (pickFor === 'player' ? setPlayerDeckId(d.id) : setBotDeckId(d.id))}
                    className={`text-left rounded-xl p-3 border transition flex gap-3 items-start ${
                      active
                        ? pickFor === 'player'
                          ? 'bg-cyan-950/40 border-cyanfx shadow-glow'
                          : 'bg-rose-950/40 border-rose-400'
                        : 'bg-panel/80 border-borderline hover:border-slate-500'
                    }`}
                  >
                    <img
                      src={cardArtUrl(d.cover_card_id || d.main[0], 'small')}
                      alt=""
                      loading="lazy"
                      className="w-14 h-20 rounded-lg object-cover border border-borderline shrink-0 bg-slate-900"
                    />
                    <div className="min-w-0 flex-1 space-y-1">
                      <div className="font-bold text-sm text-white leading-snug line-clamp-1">
                        {lang === 'de' ? d.name_de : d.name_en}
                      </div>
                      <p className="text-[11px] text-slate-400 line-clamp-2 leading-relaxed">
                        {lang === 'de' ? d.desc_de : d.desc_en}
                      </p>
                      <div className="flex flex-wrap gap-1 pt-0.5 text-[10px] font-semibold">
                        <span className="px-1.5 py-0.5 rounded bg-abyss text-slate-300">
                          {d.main.length} Main / {d.extra.length} Extra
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
                    </div>
                  </button>
                );
              })}
            </div>
          </div>
        ))}
      </div>
    </div>
  );
};
