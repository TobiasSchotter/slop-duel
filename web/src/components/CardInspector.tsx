import React, { useEffect, useMemo, useRef, useState } from 'react';
import { BookOpen, Loader2, Sparkles } from 'lucide-react';
import { askCardTLDR, fetchCard } from '../api';
import { t } from '../i18n';
import { GlossaryTerm, parseCardBullets, TextSegment, tokenizePSCT } from '../psct';
import { getCardRarity, isFoilEnabled } from '../rarity';
import { attrLabel, cardArtUrl, CardMeta, cardTypeLabel, CardView, isExtraDeckCard, Lang, TYPE } from '../types';

interface Props {
  cardId: number | null;
  liveCard?: CardView | null;
  lang: Lang;
  beginnerHelp: boolean;
  compact?: boolean;
  scrollRef?: React.RefObject<HTMLDivElement>;
  onOpenRules?: () => void;
}

export const CardInspector: React.FC<Props> = ({
  cardId,
  liveCard,
  lang,
  beginnerHelp,
  compact = false,
  scrollRef,
  onOpenRules,
}) => {
  const [meta, setMeta] = useState<CardMeta | null>(null);
  const [activeTerm, setActiveTerm] = useState<GlossaryTerm | null>(null);
  const [zoomOpen, setZoomOpen] = useState(false);
  const [textMode, setTextMode] = useState<'short' | 'full'>(() => {
    try {
      return localStorage.getItem('slop_duel_card_text_mode') === 'full' ? 'full' : 'short';
    } catch {
      return 'short';
    }
  });
  const [aiTldr, setAiTldr] = useState<string>('');
  const [aiLoading, setAiLoading] = useState(false);
  const [foilOn, setFoilOn] = useState(() => isFoilEnabled());
  const imgWrapRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    const sync = () => setFoilOn(isFoilEnabled());
    window.addEventListener('slop-duel-foil-change', sync);
    return () => window.removeEventListener('slop-duel-foil-change', sync);
  }, []);

  const switchMode = (m: 'short' | 'full') => {
    setTextMode(m);
    try {
      localStorage.setItem('slop_duel_card_text_mode', m);
    } catch {
      // ignore storage errors
    }
  };

  useEffect(() => {
    let alive = true;
    setActiveTerm(null);
    setZoomOpen(false);
    setAiTldr('');
    setAiLoading(false);
    if (scrollRef?.current) {
      scrollRef.current.scrollTop = 0;
    }
    if (!cardId) {
      setMeta(null);
      return;
    }
    fetchCard(cardId).then((c) => {
      if (alive) setMeta(c);
    });
    return () => {
      alive = false;
    };
  }, [cardId, scrollRef]);

  useEffect(() => {
    if (!zoomOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.stopPropagation();
        setZoomOpen(false);
      }
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, [zoomOpen]);

  const loadAiTldr = async () => {
    if (!meta || aiLoading) return;
    setAiLoading(true);
    try {
      const txt = await askCardTLDR(meta.id, lang);
      setAiTldr(txt);
    } catch {
      setAiTldr(lang === 'de' ? 'KI-Kurzfassung gerade nicht verfügbar.' : 'AI TL;DR unavailable.');
    } finally {
      setAiLoading(false);
    }
  };

  const desc = useMemo(() => {
    if (!meta) return '';
    return lang === 'de' ? meta.desc_de || meta.desc_en : meta.desc_en || meta.desc_de;
  }, [meta, lang]);

  const isPendulum = meta ? (meta.type & TYPE.PENDULUM) !== 0 : false;
  const isNormalLore = meta ? (meta.type & TYPE.NORMAL) !== 0 && !isPendulum : false;
  const isExtra = meta ? isExtraDeckCard(meta.type) : false;

  const segments = useMemo<TextSegment[]>(() => {
    if (!desc) return [];
    return beginnerHelp ? tokenizePSCT(desc, lang) : [{ text: desc }];
  }, [desc, beginnerHelp, lang]);

  const bullets = useMemo(() => {
    if (!desc || isNormalLore) return [];
    return parseCardBullets(desc, isExtra).map((b) => ({
      ...b,
      conditionSegments: b.condition
        ? beginnerHelp
          ? tokenizePSCT(b.condition, lang)
          : [{ text: b.condition }]
        : null,
      bodySegments: beginnerHelp ? tokenizePSCT(b.body, lang) : [{ text: b.body }],
    }));
  }, [desc, isNormalLore, isExtra, beginnerHelp, lang]);

  if (!cardId || !meta) {
    return (
      <div className="flex flex-col items-center justify-center h-full text-center p-4 text-slate-400 text-sm gap-3">
        <div className="w-12 h-12 rounded-xl bg-panel border border-borderline flex items-center justify-center text-gold/80">
          <Sparkles className="w-6 h-6" />
        </div>
        <p>{t('tapCardHint', lang)}</p>
        {onOpenRules && (
          <button
            onClick={onOpenRules}
            className="mt-1 inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-panel hover:bg-slate-800 border border-borderline text-xs text-slate-200 transition"
          >
            <BookOpen className="w-3.5 h-3.5 text-gold" />
            {t('navRules', lang)}
          </button>
        )}
      </div>
    );
  }

  const name = lang === 'de' ? meta.name_de || meta.name_en : meta.name_en || meta.name_de;
  const subName = lang === 'de' && meta.name_en && meta.name_en !== meta.name_de ? meta.name_en : '';
  const isMonster = (meta.type & TYPE.MONSTER) !== 0;
  const isLink = (meta.type & TYPE.LINK) !== 0;
  const isXyz = (meta.type & TYPE.XYZ) !== 0;

  const atk = liveCard && liveCard.code === meta.id && liveCard.attack !== undefined ? liveCard.attack : meta.atk;
  const def = liveCard && liveCard.code === meta.id && liveCard.defense !== undefined ? liveCard.defense : meta.def;
  const rarity = getCardRarity(meta.id, meta.type);

  const renderSegments = (segs: TextSegment[]) =>
    segs.map((seg, i) =>
      seg.term ? (
        <button
          key={i}
          type="button"
          onMouseEnter={() => setActiveTerm(seg.term!)}
          onClick={() => setActiveTerm(activeTerm?.key === seg.term!.key ? null : seg.term!)}
          className="inline px-0.5 rounded bg-cyan-950/80 hover:bg-cyan-900/90 text-cyan-300 border-b border-dashed border-cyan-400 font-medium transition cursor-help text-left"
          title={lang === 'de' ? seg.term.titleDE : seg.term.titleEN}
        >
          {seg.text}
        </button>
      ) : (
        <React.Fragment key={i}>{seg.text}</React.Fragment>
      ),
    );

  return (
    <div
      ref={scrollRef}
      className={`flex flex-col h-full overflow-y-auto ${compact ? 'p-2.5 gap-2 text-xs' : 'p-3 gap-3 text-sm'}`}
    >
      {liveCard?.disabled && (
        <div className="rounded-xl bg-rose-950/80 border border-rose-500/80 px-2.5 py-1.5 text-xs text-rose-100 space-y-0.5 shadow">
          <div className="font-black text-rose-300 flex items-center gap-1.5">
            <span>🚫</span>
            <span>{lang === 'de' ? 'Effekte annulliert!' : 'Effects Negated!'}</span>
          </div>
          {!compact && (
            <p className="text-[11px] text-rose-200/90 leading-snug">
              {lang === 'de'
                ? 'Die Effekte dieser Karte sind aktuell deaktiviert. Wenn du sie auf dem Feld aktivierst, löst sie ohne Wirkung auf (Kosten werden trotzdem gezahlt).'
                : 'This card’s effects are currently negated. Activating its on-field effect will resolve without effect (costs are still paid).'}
            </p>
          )}
        </div>
      )}
      {/* Compact side-by-side card preview (small cached art = instant paint; full scan in zoom lightbox!) */}
      <div className={`flex items-start ${compact ? 'gap-2.5' : 'gap-3'}`}>
        <button
          type="button"
          onClick={() => !compact && setZoomOpen(true)}
          className={`group relative shrink-0 rounded-lg overflow-hidden border border-borderline shadow-lg bg-slate-900 transition ${
            compact ? 'w-14' : 'w-28 sm:w-32 hover:border-gold'
          }`}
          title={lang === 'de' ? 'Klicken zum Vergrößern (3D-Holo-Ansicht)' : 'Click to zoom (3D Holo view)'}
        >
          <img
            src={cardArtUrl(meta.id, 'small')}
            alt={name}
            className="w-full aspect-[59/86] object-cover block"
            loading="lazy"
            decoding="async"
          />
          {foilOn && <span className={`foil-overlay ${rarity.foilClass}`} />}
          {!compact && (
            <span className="opacity-0 group-hover:opacity-100 absolute bottom-1 right-1 px-1.5 py-0.5 rounded bg-obsidian/85 text-[9px] text-gold font-bold transition z-10">
              Zoom
            </span>
          )}
        </button>

        <div className="min-w-0 flex-1 space-y-1">
          <div className={`font-bold text-gold leading-tight break-words ${compact ? 'text-sm' : 'text-base'}`}>{name}</div>
          {!compact && subName && <div className="text-[11px] text-slate-400 truncate">{subName}</div>}
          <div className="flex flex-wrap items-center gap-1">
            <span className="inline-block text-[11px] px-2 py-0.5 rounded bg-slate-800/90 border border-borderline text-cyanfx">
              {cardTypeLabel(meta.type, lang)}
            </span>
            {foilOn && (
              <span
                className={`inline-block text-[10px] px-1.5 py-0.5 rounded border font-bold ${rarity.badgeClass}`}
                title={rarity.label}
              >
                {rarity.shortLabel}
              </span>
            )}
          </div>
          {isMonster && (
            <div className="flex flex-wrap gap-1.5 text-xs pt-1">
              {meta.attribute > 0 && (
                <span className="px-1.5 py-0.5 rounded bg-slate-800 text-slate-200 font-medium">
                  {attrLabel(meta.attribute, lang)}
                </span>
              )}
              {isLink ? (
                <span className="px-1.5 py-0.5 rounded bg-blue-950/90 text-blue-300 border border-blue-700/50 font-semibold">
                  LINK-{meta.level}
                </span>
              ) : isXyz ? (
                <span className="px-1.5 py-0.5 rounded bg-slate-900 text-amber-300 border border-amber-600/40 font-semibold">
                  {lang === 'de' ? 'Rang' : 'Rank'} {meta.level}
                </span>
              ) : (
                <span className="px-1.5 py-0.5 rounded bg-amber-950/60 text-amber-300 border border-amber-700/40 font-semibold">
                  ★ {meta.level}
                </span>
              )}
              {isPendulum && (
                <span className="px-1.5 py-0.5 rounded bg-emerald-950/70 text-emerald-300 border border-emerald-700/40 font-semibold">
                  {lang === 'de' ? 'Pendel' : 'Pendulum'} {meta.lscale}/{meta.rscale}
                </span>
              )}
            </div>
          )}
          {isMonster && (
            <div className="flex gap-3 text-xs font-mono pt-1">
              <span className="text-rose-300 font-bold">
                ATK {atk < 0 ? '?' : atk}
                {liveCard && liveCard.base_attack !== undefined && liveCard.attack !== liveCard.base_attack && (
                  <span className="text-[10px] text-slate-400 ml-1">({liveCard.base_attack})</span>
                )}
              </span>
              {!isLink && (
                <span className="text-sky-300 font-bold">DEF {def < 0 ? '?' : def}</span>
              )}
            </div>
          )}
          {meta.archetype && (
            <div className="text-[11px] text-slate-400">
              {lang === 'de' ? 'Thema' : 'Archetype'}: <span className="text-slate-200">{meta.archetype}</span>
            </div>
          )}
          {liveCard?.overlays && liveCard.overlays.length > 0 && (
            <div className="text-[11px] text-amber-300">
              {lang === 'de' ? 'Xyz-Material' : 'Xyz Material'}: {liveCard.overlays.length}
            </div>
          )}
        </div>
      </div>

      {/* Text Mode Switcher: Kurz (Stichpunkte) | Original + 1-Click KI-TL;DR (hidden in compact hover preview) */}
      {!compact && (
      <div className="flex items-center justify-between gap-1.5">
        <div className="inline-flex rounded-lg bg-obsidian border border-borderline p-0.5 text-[11px] font-bold">
          <button
            type="button"
            onClick={() => switchMode('short')}
            className={`px-2 py-0.5 rounded-md transition ${
              textMode === 'short' ? 'bg-cyan-500/25 text-cyan-200' : 'text-slate-400 hover:text-white'
            }`}
          >
            {lang === 'de' ? 'Kurz (Punkte)' : 'Bullets'}
          </button>
          <button
            type="button"
            onClick={() => switchMode('full')}
            className={`px-2 py-0.5 rounded-md transition ${
              textMode === 'full' ? 'bg-gold/20 text-gold' : 'text-slate-400 hover:text-white'
            }`}
          >
            {lang === 'de' ? 'Originaltext' : 'Full Text'}
          </button>
        </div>
        <button
          type="button"
          disabled={aiLoading}
          onClick={loadAiTldr}
          className="inline-flex items-center gap-1 px-2 py-1 rounded-lg bg-cyan-950/60 hover:bg-cyan-900/70 border border-cyan-500/40 text-[10px] font-bold text-cyan-200 transition disabled:opacity-50"
          title={lang === 'de' ? 'Karte per KI in 2-3 ganz einfachen Sätzen zusammenfassen' : 'AI 2-3 bullet plain summary'}
        >
          {aiLoading ? <Loader2 className="w-3 h-3 animate-spin" /> : <Sparkles className="w-3 h-3 text-gold" />}
          {lang === 'de' ? 'KI-Kurz' : 'AI TL;DR'}
        </button>
      </div>
      )}

      {/* Optional On-Demand AI TL;DR Box */}
      {aiTldr && (
        <div className="rounded-xl bg-amber-950/40 border border-gold/50 p-2.5 text-xs text-amber-50 space-y-1">
          <div className="flex items-center justify-between text-[10px] font-bold text-gold">
            <span className="flex items-center gap-1">
              <Sparkles className="w-3 h-3" /> {lang === 'de' ? 'KI-Zusammenfassung' : 'AI Summary'}
            </span>
            <button type="button" onClick={() => setAiTldr('')} className="text-slate-400 hover:text-white">
              ✕
            </button>
          </div>
          <div className="whitespace-pre-wrap leading-relaxed">
            {aiTldr.split(/(\*\*[^*]+\*\*)/g).map((seg, i) =>
              seg.startsWith('**') && seg.endsWith('**') ? (
                <strong key={i} className="text-gold">{seg.slice(2, -2)}</strong>
              ) : (
                <React.Fragment key={i}>{seg}</React.Fragment>
              ),
            )}
          </div>
        </div>
      )}

      {/* Effect Text: Structured Bullet Points OR Full Verbatim Official Text */}
      {textMode === 'short' && bullets.length > 0 ? (
        <div
          className={`rounded-xl bg-abyss/90 border border-borderline leading-snug ${
            compact ? 'p-1.5 space-y-1.5 text-[11px]' : 'p-2.5 space-y-2 text-[12px]'
          }`}
        >
          {bullets.map((b, idx) => (
            <div
              key={idx}
              className={`rounded-lg border ${compact ? 'p-1.5' : 'p-2'} ${
                b.tag === 'material'
                  ? 'bg-purple-950/35 border-purple-500/40'
                  : b.tag === 'pendulum'
                    ? 'bg-emerald-950/35 border-emerald-500/40'
                    : b.tag === 'quick'
                      ? 'bg-cyan-950/35 border-cyan-500/40'
                      : b.tag === 'limit'
                        ? 'bg-slate-900/70 border-slate-700/60 text-slate-400 text-[11px]'
                        : 'bg-obsidian/70 border-borderline/70'
              }`}
            >
              <div className="flex items-start gap-1.5">
                <span
                  className={`shrink-0 px-1.5 py-0.2 rounded text-[9px] font-black uppercase mt-0.5 ${
                    b.tag === 'material'
                      ? 'bg-purple-500/25 text-purple-200'
                      : b.tag === 'pendulum'
                        ? 'bg-emerald-500/25 text-emerald-200'
                        : b.tag === 'quick'
                          ? 'bg-cyan-500/25 text-cyan-200'
                          : b.tag === 'limit'
                            ? 'bg-slate-800 text-slate-400'
                            : b.tag === 'trigger'
                              ? 'bg-amber-500/20 text-gold'
                              : 'bg-emerald-500/20 text-emerald-300'
                  }`}
                >
                  {lang === 'de' ? b.labelDE : b.labelEN}
                </span>
                <div className="min-w-0 flex-1 space-y-0.5">
                  {b.conditionSegments && (
                    <div className="text-[11px] text-slate-400">
                      {renderSegments(b.conditionSegments)}
                    </div>
                  )}
                  <div className={b.tag === 'limit' ? 'text-slate-400' : 'text-slate-100'}>
                    {b.conditionSegments ? '→ ' : ''}
                    {renderSegments(b.bodySegments)}
                  </div>
                </div>
              </div>
            </div>
          ))}
        </div>
      ) : (
        <div
          className={`rounded-xl bg-abyss/90 border border-borderline p-3 leading-relaxed text-[13px] whitespace-pre-wrap ${
            isNormalLore ? 'italic text-amber-100/85' : 'text-slate-200'
          }`}
        >
          {renderSegments(segments)}
        </div>
      )}

      {/* Active PSCT Tooltip Box */}
      {beginnerHelp && activeTerm && (
        <div className="rounded-xl bg-cyan-950/60 border border-cyan-500/50 p-3 text-xs space-y-1 shadow-lg">
          <div className="flex items-center justify-between gap-2">
            <span className="font-bold text-cyan-300">
              {lang === 'de' ? activeTerm.titleDE : activeTerm.titleEN}
            </span>
            <button
              type="button"
              onClick={() => setActiveTerm(null)}
              className="text-slate-400 hover:text-white text-xs"
            >
              ✕
            </button>
          </div>
          <p className="text-slate-200 leading-relaxed">
            {lang === 'de' ? activeTerm.bodyDE : activeTerm.bodyEN}
          </p>
        </div>
      )}

      {beginnerHelp && desc.includes(';') && (
        <div className="rounded-lg bg-amber-950/30 border border-amber-600/30 px-2.5 py-2 text-[11px] text-amber-200/90">
          {lang === 'de'
            ? 'Tipp (PSCT): Alles VOR dem Semikolon „;“ passiert sofort bei Aktivierung (Kosten & Zielwahl). Alles DANACH passiert erst beim Auflösen der Kette!'
            : 'PSCT Tip: Everything BEFORE the semicolon ";" happens at activation (costs & targets). Everything AFTER happens when the Chain resolves!'}
        </div>
      )}

      {/* Full-size interactive 3D Holo Zoom Lightbox */}
      {zoomOpen && (
        <div
          className="fixed inset-0 z-50 bg-black/82 backdrop-blur-sm flex flex-col items-center justify-center p-4 gap-3"
          onClick={() => setZoomOpen(false)}
        >
          <div
            ref={imgWrapRef}
            onClick={(e) => e.stopPropagation()}
            onMouseMove={(e) => {
              const el = imgWrapRef.current;
              if (!el) return;
              const r = el.getBoundingClientRect();
              const x = (e.clientX - r.left) / r.width;
              const y = (e.clientY - r.top) / r.height;
              const rx = (0.5 - y) * 18;
              const ry = (x - 0.5) * 18;
              el.style.transition = 'transform 0.05s linear';
              el.style.transform = `perspective(900px) rotateX(${rx}deg) rotateY(${ry}deg)`;
              el.style.setProperty('--mx', `${x * 100}%`);
              el.style.setProperty('--my', `${y * 100}%`);
            }}
            onMouseLeave={() => {
              const el = imgWrapRef.current;
              if (!el) return;
              el.style.transition = 'transform 0.35s ease-out';
              el.style.transform = 'perspective(900px) rotateX(0deg) rotateY(0deg)';
              el.style.setProperty('--mx', '50%');
              el.style.setProperty('--my', '50%');
            }}
            style={{
              transform: 'perspective(900px) rotateX(0deg) rotateY(0deg)',
              transition: 'transform 0.35s ease-out',
              ['--mx' as string]: '50%',
              ['--my' as string]: '50%',
            }}
            className="relative rounded-2xl overflow-hidden border-2 border-gold/70 shadow-[0_25px_70px_rgba(0,0,0,0.8)]"
          >
            <img
              src={cardArtUrl(meta.id, 'full')}
              alt={name}
              className="max-h-[82vh] max-w-[88vw] block select-none"
            />
            {foilOn && (
              <>
                <span className={`foil-overlay ${rarity.foilClass}`} />
                <span className="foil-overlay foil-zoom-glare" />
              </>
            )}
          </div>
          {foilOn && (
            <span className={`px-3 py-1 rounded-full border text-xs font-bold ${rarity.badgeClass}`}>
              {rarity.shortLabel} — {rarity.label}
            </span>
          )}
        </div>
      )}
    </div>
  );
};
