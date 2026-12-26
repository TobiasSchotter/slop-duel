import React, { useEffect, useState } from 'react';
import { BookOpen, Sparkles } from 'lucide-react';
import { fetchCard } from '../api';
import { t } from '../i18n';
import { GlossaryTerm, tokenizePSCT } from '../psct';
import { attrLabel, cardArtUrl, CardMeta, cardTypeLabel, CardView, Lang, TYPE } from '../types';

interface Props {
  cardId: number | null;
  liveCard?: CardView | null;
  lang: Lang;
  beginnerHelp: boolean;
  onOpenRules?: () => void;
}

function cardFrameStyle(type: number): { outer: string; header: string; badge: string } {
  if (type & TYPE.SPELL) {
    return {
      outer: 'from-teal-900 via-emerald-950 to-teal-950 border-teal-500/70',
      header: 'bg-teal-950/90 border-teal-500/40',
      badge: 'bg-teal-500/25 text-teal-200 border-teal-400/50',
    };
  }
  if (type & TYPE.TRAP) {
    return {
      outer: 'from-fuchsia-950 via-pink-950 to-purple-950 border-pink-500/70',
      header: 'bg-fuchsia-950/90 border-pink-500/40',
      badge: 'bg-pink-500/25 text-pink-200 border-pink-400/50',
    };
  }
  if (type & TYPE.LINK) {
    return {
      outer: 'from-blue-950 via-indigo-950 to-slate-950 border-blue-500/80',
      header: 'bg-blue-950/90 border-blue-400/40',
      badge: 'bg-blue-500/25 text-blue-200 border-blue-400/50',
    };
  }
  if (type & TYPE.XYZ) {
    return {
      outer: 'from-zinc-900 via-neutral-950 to-black border-amber-500/70',
      header: 'bg-black/80 border-amber-500/40',
      badge: 'bg-amber-500/20 text-amber-200 border-amber-400/50',
    };
  }
  if (type & TYPE.SYNCHRO) {
    return {
      outer: 'from-slate-200/25 via-slate-800 to-slate-900 border-slate-300/70',
      header: 'bg-slate-900/90 border-slate-300/40',
      badge: 'bg-slate-200/20 text-slate-100 border-slate-300/50',
    };
  }
  if (type & TYPE.FUSION) {
    return {
      outer: 'from-purple-900 via-violet-950 to-slate-950 border-purple-400/70',
      header: 'bg-purple-950/90 border-purple-400/40',
      badge: 'bg-purple-500/25 text-purple-200 border-purple-400/50',
    };
  }
  if (type & TYPE.RITUAL) {
    return {
      outer: 'from-sky-900 via-blue-950 to-slate-950 border-sky-400/70',
      header: 'bg-sky-950/90 border-sky-400/40',
      badge: 'bg-sky-500/25 text-sky-200 border-sky-400/50',
    };
  }
  if (type & TYPE.NORMAL) {
    return {
      outer: 'from-amber-700/70 via-yellow-950 to-amber-950 border-amber-400/70',
      header: 'bg-amber-950/90 border-amber-400/40',
      badge: 'bg-amber-500/25 text-amber-200 border-amber-400/50',
    };
  }
  // Effect Monster (classic warm orange/brown frame)
  return {
    outer: 'from-orange-900/80 via-amber-950 to-stone-950 border-orange-500/70',
    header: 'bg-stone-950/85 border-orange-500/40',
    badge: 'bg-orange-500/25 text-orange-200 border-orange-400/50',
  };
}

export const CardInspector: React.FC<Props> = ({ cardId, liveCard, lang, beginnerHelp, onOpenRules }) => {
  const [meta, setMeta] = useState<CardMeta | null>(null);
  const [activeTerm, setActiveTerm] = useState<GlossaryTerm | null>(null);
  const [zoomOpen, setZoomOpen] = useState(false);

  useEffect(() => {
    let alive = true;
    setActiveTerm(null);
    setZoomOpen(false);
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
  }, [cardId]);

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
  const desc = lang === 'de' ? meta.desc_de || meta.desc_en : meta.desc_en || meta.desc_de;
  const isMonster = (meta.type & TYPE.MONSTER) !== 0;
  const isLink = (meta.type & TYPE.LINK) !== 0;
  const isXyz = (meta.type & TYPE.XYZ) !== 0;
  const isPendulum = (meta.type & TYPE.PENDULUM) !== 0;
  const frame = cardFrameStyle(meta.type);

  const atk = liveCard && liveCard.code === meta.id && liveCard.attack !== undefined ? liveCard.attack : meta.atk;
  const def = liveCard && liveCard.code === meta.id && liveCard.defense !== undefined ? liveCard.defense : meta.def;
  const segments = beginnerHelp ? tokenizePSCT(desc, lang) : [{ text: desc }];

  return (
    <div className="flex flex-col h-full overflow-y-auto p-2.5 gap-2.5 text-sm">
      {/* Native Localized Yu-Gi-Oh! Card Frame using pure 624x624 cropped artwork (zero mixed-language frame text!) */}
      <div
        className={`rounded-xl bg-gradient-to-b ${frame.outer} border-2 p-2 shadow-xl space-y-1.5`}
      >
        {/* Localized Card Title Header */}
        <div className={`rounded-lg border px-2 py-1 flex items-center justify-between gap-1.5 ${frame.header}`}>
          <span className="font-extrabold text-[13px] text-white leading-tight break-words">
            {name}
          </span>
          {isMonster && meta.attribute > 0 && (
            <span className={`px-1.5 py-0.5 rounded border text-[9px] font-black shrink-0 ${frame.badge}`}>
              {attrLabel(meta.attribute, lang)}
            </span>
          )}
        </div>

        {/* Level / Rank / Link / Type Strip */}
        <div className="flex items-center justify-between gap-1 px-0.5 text-[10px]">
          <span className="text-slate-200 font-semibold truncate">{cardTypeLabel(meta.type, lang)}</span>
          {isMonster && (
            <span className="font-bold text-amber-300 shrink-0">
              {isLink
                ? `LINK-${meta.level}`
                : isXyz
                  ? `${lang === 'de' ? 'Rang' : 'Rank'} ${meta.level}`
                  : `★ ${meta.level}`}
            </span>
          )}
        </div>

        {/* Clean Text-Free HD Cropped Illustration (click to zoom!) */}
        <button
          type="button"
          onClick={() => setZoomOpen(true)}
          className="group relative w-full aspect-square rounded-lg overflow-hidden border border-black/60 shadow-inner bg-slate-950 block"
          title={lang === 'de' ? 'Klicken zum Vergrößern' : 'Click to zoom'}
        >
          <img
            src={cardArtUrl(meta.id, 'cropped')}
            alt={name}
            className="w-full h-full object-cover block"
            loading="lazy"
          />
          <span className="opacity-0 group-hover:opacity-100 absolute bottom-1.5 right-1.5 px-1.5 py-0.5 rounded bg-obsidian/85 text-[10px] text-gold font-bold transition">
            Zoom
          </span>
        </button>

        {/* ATK / DEF / Pendulum / Archetype Footer inside the card */}
        <div className="flex flex-wrap items-center justify-between gap-1 px-1 pt-0.5 text-[11px]">
          {isMonster ? (
            <div className="flex gap-2.5 font-mono font-black">
              <span className="text-rose-200">
                ATK {atk < 0 ? '?' : atk}
                {liveCard && liveCard.base_attack !== undefined && liveCard.attack !== liveCard.base_attack && (
                  <span className="text-[9px] text-slate-300 ml-0.5">({liveCard.base_attack})</span>
                )}
              </span>
              {!isLink && <span className="text-sky-200">DEF {def < 0 ? '?' : def}</span>}
            </div>
          ) : (
            <span className="text-[10px] text-slate-300">{meta.archetype || ''}</span>
          )}
          <div className="flex items-center gap-1.5 text-[10px]">
            {isPendulum && (
              <span className="px-1.5 py-0.2 rounded bg-emerald-950/90 text-emerald-300 border border-emerald-500/50 font-bold">
                Pendel {meta.lscale}/{meta.rscale}
              </span>
            )}
            {liveCard?.overlays && liveCard.overlays.length > 0 && (
              <span className="px-1.5 py-0.2 rounded bg-amber-500/25 text-amber-200 font-bold">
                Xyz ×{liveCard.overlays.length}
              </span>
            )}
          </div>
        </div>
      </div>

      {/* Effect Text with interactive PSCT keyword chips */}
      <div className="rounded-xl bg-abyss/95 border border-borderline p-3 leading-relaxed text-[13px] text-slate-100 whitespace-pre-wrap">
        {segments.map((seg, i) =>
          seg.term ? (
            <button
              key={i}
              type="button"
              onMouseEnter={() => setActiveTerm(seg.term!)}
              onClick={() => setActiveTerm(activeTerm?.key === seg.term!.key ? null : seg.term!)}
              className="inline px-1 mx-0.5 rounded bg-cyan-950/80 hover:bg-cyan-900/90 text-cyan-300 border-b border-dashed border-cyan-400 font-medium transition cursor-help text-left"
              title={lang === 'de' ? seg.term.titleDE : seg.term.titleEN}
            >
              {seg.text}
            </button>
          ) : (
            <React.Fragment key={i}>{seg.text}</React.Fragment>
          ),
        )}
      </div>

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

      {subName && (
        <div className="text-[10px] text-slate-500 text-center">
          EN: {subName} {meta.archetype ? `• ${meta.archetype}` : ''}
        </div>
      )}

      {/* Full-size HD artwork zoom lightbox */}
      {zoomOpen && (
        <div
          className="fixed inset-0 z-50 bg-black/80 backdrop-blur-sm flex items-center justify-center p-4"
          onClick={() => setZoomOpen(false)}
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className={`max-w-md w-full rounded-2xl bg-gradient-to-b ${frame.outer} border-2 p-4 shadow-2xl space-y-3`}
          >
            <div className="flex items-center justify-between">
              <span className="font-black text-lg text-white">{name}</span>
              <button
                onClick={() => setZoomOpen(false)}
                className="px-2 py-0.5 rounded bg-obsidian/70 text-slate-300 hover:text-white text-xs"
              >
                ✕
              </button>
            </div>
            <img
              src={cardArtUrl(meta.id, 'cropped')}
              alt={name}
              className="w-full aspect-square rounded-xl object-cover border border-black/60"
            />
            <p className="text-xs text-slate-100 bg-obsidian/80 rounded-xl p-3 leading-relaxed max-h-40 overflow-y-auto whitespace-pre-wrap">
              {desc}
            </p>
          </div>
        </div>
      )}
    </div>
  );
};
