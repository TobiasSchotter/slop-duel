import React, { useEffect, useState } from 'react';
import { Check, Eye, RotateCcw, Shield, Sparkles, Swords, X } from 'lucide-react';
import { fetchCard } from '../api';
import { t } from '../i18n';
import { parseCardBullets } from '../psct';
import { BoardState, cardArtUrl, CardMeta, isExtraDeckCard, Lang, LOC, POS, Prompt } from '../types';

export interface HumanActionPayload {
  cancel?: boolean;
  finish?: boolean;
  cmd?: string;
  index?: number;
  indices?: number[];
  yes?: boolean;
  position?: number;
  places?: [number, number, number][];
  order?: number[];
  counters?: number[];
  announce?: number;
}

interface Props {
  prompt: Prompt;
  state: BoardState;
  lang: Lang;
  onInspect: (code: number) => void;
  onSubmit: (action: HumanActionPayload) => void;
  onUndo: () => void;
}

export function isFieldTargetPrompt(prompt: Prompt | undefined): boolean {
  if (!prompt || prompt.player !== 0) return false;
  if (prompt.kind !== 'card' && prompt.kind !== 'tribute') return false;
  const cards = prompt.cards || [];
  if (cards.length === 0) return false;
  return cards.every((c) => c.location === LOC.MZONE || c.location === LOC.SZONE);
}

function zoneTag(loc: number, seq: number, lang: Lang): string {
  if (loc === LOC.MZONE) return seq >= 5 ? `EMZ ${seq === 5 ? 'L' : 'R'}` : `MZ ${seq + 1}`;
  if (loc === LOC.SZONE) return seq === 5 ? 'Feldzauber' : `S/T ${seq + 1}`;
  if (loc === LOC.HAND) return 'Hand';
  if (loc === LOC.GRAVE) return lang === 'de' ? 'Friedhof' : 'GY';
  if (loc === LOC.REMOVED) return lang === 'de' ? 'Verbannt' : 'Banished';
  if (loc === LOC.EXTRA) return 'Extra Deck';
  if (loc === LOC.DECK) return 'Deck';
  return '';
}

export const PromptModal: React.FC<Props> = ({ prompt, state, lang, onInspect, onSubmit, onUndo }) => {
  const [selected, setSelected] = useState<number[]>([]);
  const [selectedPlaces, setSelectedPlaces] = useState<[number, number, number][]>([]);
  const [counterDraft, setCounterDraft] = useState<number[]>([]);
  const [peeking, setPeeking] = useState(false);
  const [cardMetas, setCardMetas] = useState<Record<number, CardMeta>>({});

  useEffect(() => {
    setSelected([]);
    setSelectedPlaces([]);
    setPeeking(false);
    if (prompt.kind === 'counter' && prompt.cards) {
      setCounterDraft(prompt.cards.map(() => 0));
    }
  }, [prompt]);

  // Keyboard shortcuts for fast, intuitive popup decisions (disabled while typing in inputs!)
  useEffect(() => {
    if (
      prompt.kind === 'idle' ||
      prompt.kind === 'battle' ||
      prompt.player !== 0 ||
      isFieldTargetPrompt(prompt) ||
      (prompt.kind === 'chain' && (!prompt.activates || prompt.activates.length === 0))
    ) {
      return;
    }

    const onKey = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement | null)?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
      if (e.metaKey || e.ctrlKey || e.altKey) return;

      const k = e.key.toLowerCase();

      // Peek board toggle: V
      if (k === 'v') {
        e.preventDefault();
        setPeeking((p) => !p);
        return;
      }

      // Cancel / Decline / Pass: Escape or N
      if (k === 'escape' || k === 'n') {
        e.preventDefault();
        if (prompt.kind === 'yesno' || prompt.kind === 'effectyn') {
          onSubmit({ yes: false });
        } else if (prompt.cancelable) {
          onSubmit({ cancel: true });
        } else if (prompt.finishable && prompt.kind === 'unselect') {
          onSubmit({ finish: true });
        } else if (state.can_undo) {
          onUndo();
        }
        return;
      }

      // Confirm / Accept: Enter or Y or J (Ja!)
      if (k === 'enter' || k === 'y' || k === 'j') {
        e.preventDefault();
        if (prompt.kind === 'yesno' || prompt.kind === 'effectyn') {
          onSubmit({ yes: true });
        } else if (prompt.kind === 'chain' && prompt.activates && prompt.activates.length === 1) {
          onSubmit({ index: prompt.activates[0].index });
        } else if (prompt.kind === 'option' && prompt.options && prompt.options.length === 1) {
          onSubmit({ index: prompt.options[0].index });
        } else if (
          (prompt.kind === 'card' || prompt.kind === 'tribute' || prompt.kind === 'sum') &&
          selected.length >= (prompt.min || 1)
        ) {
          onSubmit({ indices: selected });
        } else if (prompt.kind === 'unselect' && prompt.finishable) {
          onSubmit({ finish: true });
        } else if (prompt.kind === 'sort') {
          onSubmit({ cancel: true });
        } else if (prompt.kind === 'position' && prompt.positions) {
          if (prompt.positions & POS.FACEUP_ATTACK) onSubmit({ position: POS.FACEUP_ATTACK });
          else if (prompt.positions & POS.FACEUP_DEFENSE) onSubmit({ position: POS.FACEUP_DEFENSE });
          else if (prompt.positions & POS.FACEDOWN_DEFENSE) onSubmit({ position: POS.FACEDOWN_DEFENSE });
        }
        return;
      }

      // Number keys 1..9 pick options / chain cards / positions directly!
      if (k >= '1' && k <= '9') {
        const idx = Number(k) - 1;
        if (prompt.kind === 'chain' && prompt.activates && prompt.activates[idx]) {
          e.preventDefault();
          onSubmit({ index: prompt.activates[idx].index });
        } else if (prompt.kind === 'option' && prompt.options && prompt.options[idx]) {
          e.preventDefault();
          onSubmit({ index: prompt.options[idx].index });
        } else if (prompt.kind === 'position' && prompt.positions) {
          const avail = [POS.FACEUP_ATTACK, POS.FACEUP_DEFENSE, POS.FACEDOWN_DEFENSE].filter(
            (bit) => (prompt.positions! & bit) !== 0,
          );
          if (avail[idx] !== undefined) {
            e.preventDefault();
            onSubmit({ position: avail[idx] });
          }
        } else if (prompt.kind === 'announce' && prompt.numbers && prompt.numbers[idx] !== undefined) {
          e.preventDefault();
          onSubmit({ index: idx });
        }
      }
    };

    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [prompt, selected, state.can_undo, onSubmit, onUndo]);

  // Fetch full DE/EN descriptions for the triggering chain card, last event card & activatable prompt cards
  useEffect(() => {
    const ids = new Set<number>();
    if (prompt.card_code) ids.add(prompt.card_code);
    if (state.last_event?.card_code) ids.add(state.last_event.card_code);
    (prompt.activates || []).forEach((c) => c.code && ids.add(c.code));
    (state.chain || []).forEach((cl) => cl.code && ids.add(cl.code));
    const logs = state.recent_logs || [];
    for (let i = logs.length - 1; i >= Math.max(0, logs.length - 3); i--) {
      if (logs[i].card_code) ids.add(logs[i].card_code!);
    }
    ids.forEach((id) => {
      if (!cardMetas[id]) {
        fetchCard(id).then((m) => {
          if (m) setCardMetas((prev) => ({ ...prev, [id]: m }));
        });
      }
    });
  }, [prompt, state.chain, state.last_event, state.recent_logs]);

  // idle, battle, pure on-field targeting, and empty chain windows are never shown as modal popups!
  if (
    prompt.kind === 'idle' ||
    prompt.kind === 'battle' ||
    prompt.player !== 0 ||
    isFieldTargetPrompt(prompt) ||
    (prompt.kind === 'chain' && (!prompt.activates || prompt.activates.length === 0))
  ) {
    return null;
  }

  const title = lang === 'de' ? prompt.title_de : prompt.title_en;
  const topChain = state.chain && state.chain.length > 0 ? state.chain[state.chain.length - 1] : null;
  const logs = state.recent_logs || [];
  const lastEvent = state.last_event || (logs.length > 0 ? logs[logs.length - 1] : null);

  const getDesc = (code: number) => {
    const m = cardMetas[code];
    if (!m) return '';
    return lang === 'de' ? m.desc_de || m.desc_en : m.desc_en || m.desc_de;
  };

  const toggleIndex = (idx: number) => {
    const max = prompt.max || 1;
    if (selected.includes(idx)) {
      setSelected(selected.filter((x) => x !== idx));
    } else if (selected.length < max) {
      setSelected([...selected, idx]);
    } else if (max === 1) {
      setSelected([idx]);
    }
  };

  // Compute current level sum for MSG_SELECT_SUM
  const sumSelectable = (prompt.cards || []).filter((c) => !c.must_select);
  const sumMust = (prompt.cards || []).filter((c) => c.must_select);
  const currentSum =
    sumMust.reduce((acc, c) => acc + ((c.sum_param || 0) & 0xffff), 0) +
    selected.reduce((acc, idx) => {
      const found = sumSelectable.find((c) => c.index === idx);
      return acc + (((found?.sum_param || 0) & 0xffff));
    }, 0);

  // Floating "Return to Prompt" pill when peeking at the board
  if (peeking) {
    return (
      <div className="absolute bottom-4 left-1/2 -translate-x-1/2 z-40">
        <button
          onClick={() => setPeeking(false)}
          className="px-4 py-2 rounded-full bg-amber-500 hover:bg-amber-400 text-obsidian font-extrabold text-xs shadow-goldglow flex items-center gap-1.5"
        >
          <Sparkles className="w-4 h-4" />
          {lang === 'de' ? `Zurück zur Auswahl: ${title}` : `Back to prompt: ${title}`}
        </button>
      </div>
    );
  }

  return (
    <div className="absolute inset-0 z-40 bg-obsidian/55 flex items-center justify-center p-2.5 sm:p-4">
      <div className="w-full max-w-xl max-h-[92%] flex flex-col rounded-2xl bg-panel border border-cyan-500/60 shadow-2xl overflow-hidden">
        {/* Header */}
        <div className="px-4 py-3 bg-abyss border-b border-borderline flex items-center justify-between gap-2">
          <div className="flex items-center gap-2 min-w-0">
            <Sparkles className="w-4 h-4 text-gold shrink-0" />
            <div className="min-w-0">
              <h3 className="font-bold text-sm sm:text-base text-white leading-snug line-clamp-2">{title}</h3>
              {prompt.effect_text && (
                <p className="text-xs text-cyan-300 mt-0.5">{prompt.effect_text}</p>
              )}
            </div>
          </div>
          <div className="flex items-center gap-1.5 shrink-0">
            <button
              onClick={() => setPeeking(true)}
              className="px-2.5 py-1 rounded-lg bg-slate-800 hover:bg-slate-700 border border-borderline text-xs text-cyanfx flex items-center gap-1"
              title={lang === 'de' ? 'Spielfeld kurz ansehen' : 'Peek at board'}
            >
              <Eye className="w-3.5 h-3.5" />
              <span className="hidden sm:inline">{lang === 'de' ? 'Feld ansehen' : 'Peek Board'}</span>
            </button>
            {prompt.cancelable ? (
              <button
                onClick={() => onSubmit({ cancel: true })}
                className="px-2.5 py-1 rounded-lg bg-slate-800 hover:bg-slate-700 text-xs text-slate-300 flex items-center gap-1"
              >
                <X className="w-3.5 h-3.5" /> {t('cancel', lang)}
              </button>
            ) : state.can_undo ? (
              <button
                onClick={onUndo}
                className="px-2.5 py-1 rounded-lg bg-amber-950/80 hover:bg-amber-900 border border-gold/60 text-xs text-gold font-semibold flex items-center gap-1"
                title={
                  lang === 'de'
                    ? 'Aktion komplett abbrechen und zum Zustand vor dem Klick zurückkehren'
                    : 'Cancel this action and rewind to right before you clicked it'
                }
              >
                <RotateCcw className="w-3.5 h-3.5" />
                {lang === 'de' ? 'Abbrechen (Undo)' : 'Cancel (Undo)'}
              </button>
            ) : null}
          </div>
        </div>

        {/* Body */}
        <div className="p-4 overflow-y-auto space-y-3.5">
          {/* Context Banner: show WHAT just happened / WHAT card you are chaining to! */}
          {(prompt.kind === 'chain' || prompt.kind === 'yesno' || prompt.kind === 'effectyn') &&
            (topChain || lastEvent) && (
              <div className="rounded-xl bg-rose-950/45 border border-rose-500/40 p-3 space-y-1.5">
                <div className="text-[11px] font-bold uppercase tracking-wider text-rose-300">
                  {topChain
                    ? lang === 'de'
                      ? `Aktuelle Kette (CL${topChain.link_no}) — Du kannst jetzt reagieren:`
                      : `Active Chain (CL${topChain.link_no}) — You can respond now:`
                    : lang === 'de'
                      ? 'Aktuelle Situation (Reaktionsfenster):'
                      : 'Current Event (Response Window):'}
                </div>
                {topChain ? (
                  <div
                    onClick={() => onInspect(topChain.code)}
                    className="flex items-start gap-2.5 cursor-pointer"
                  >
                    <img
                      src={cardArtUrl(topChain.code, 'small')}
                      alt=""
                      className="w-11 h-16 rounded object-cover border border-rose-400/50 shrink-0"
                    />
                    <div className="min-w-0 flex-1">
                      <div className="font-bold text-xs sm:text-sm text-white">
                        {topChain.controller === 1 ? 'Bot' : lang === 'de' ? 'Du' : 'You'}:{' '}
                        <span className="text-gold">
                          {lang === 'de' ? topChain.name_de : topChain.name_en}
                        </span>
                      </div>
                      {getDesc(topChain.code) && (
                        <p className="text-[11px] text-slate-300 leading-relaxed mt-0.5 line-clamp-3">
                          {getDesc(topChain.code)}
                        </p>
                      )}
                    </div>
                  </div>
                ) : lastEvent ? (
                  <div
                    onClick={() => lastEvent.card_code && onInspect(lastEvent.card_code)}
                    className={`flex items-start gap-2.5 ${lastEvent.card_code ? 'cursor-pointer' : ''}`}
                  >
                    {lastEvent.card_code ? (
                      <img
                        src={cardArtUrl(lastEvent.card_code, 'small')}
                        alt=""
                        className="w-11 h-16 rounded object-cover border border-rose-400/50 shrink-0"
                      />
                    ) : null}
                    <div className="min-w-0 flex-1 space-y-0.5">
                      <div className="text-xs sm:text-sm text-white font-bold">
                        {lang === 'de' ? lastEvent.text_de : lastEvent.text_en}
                      </div>
                      {lastEvent.card_code && getDesc(lastEvent.card_code) && (
                        <p className="text-[11px] text-slate-300 leading-relaxed line-clamp-3">
                          {getDesc(lastEvent.card_code)}
                        </p>
                      )}
                    </div>
                  </div>
                ) : null}
              </div>
            )}

          {/* YES / NO or EFFECT YN */}
          {(prompt.kind === 'yesno' || prompt.kind === 'effectyn') && (() => {
            const rawDesc = prompt.card_code ? getDesc(prompt.card_code) : '';
            const cardMeta = prompt.card_code ? cardMetas[prompt.card_code] : undefined;
            const bullets = rawDesc ? parseCardBullets(rawDesc, cardMeta ? isExtraDeckCard(cardMeta.type) : false) : [];
            return (
              <div className="space-y-3">
                {prompt.kind === 'effectyn' && (
                  <p className="text-xs text-cyan-200/90 leading-snug">
                    {lang === 'de'
                      ? 'Ein optionaler Effekt deiner Karte kann jetzt ausgelöst werden (z. B. als Reaktion/Schutz). Wähle „Ja, aktivieren“ oder „Nein, überspringen“:'
                      : 'An optional effect of your card can trigger right now. Choose Yes to activate it, or No to skip:'}
                  </p>
                )}
                {prompt.card_code ? (
                  <div className="flex items-start gap-3 p-2.5 rounded-xl bg-abyss border border-borderline">
                    <img
                      src={cardArtUrl(prompt.card_code, 'small')}
                      alt=""
                      onClick={() => onInspect(prompt.card_code!)}
                      className="w-16 rounded-lg border border-gold/60 cursor-pointer shrink-0"
                    />
                    <div className="min-w-0 flex-1 space-y-1.5 text-xs text-slate-200 leading-snug">
                      {prompt.effect_text && (
                        <div className="px-2 py-1 rounded bg-cyan-950/60 border border-cyan-500/40 text-cyan-200 font-semibold">
                          {prompt.effect_text}
                        </div>
                      )}
                      {bullets.length > 0 ? (
                        <div className="space-y-1">
                          {bullets.map((b, i) => (
                            <div key={i} className="text-[11px] leading-snug">
                              <span className="inline-block mr-1.5 px-1 rounded bg-slate-800 text-gold text-[9px] font-bold uppercase">
                                {lang === 'de' ? b.labelDE : b.labelEN}
                              </span>
                              {b.condition && <span className="text-slate-400">{b.condition} → </span>}
                              <span className="text-slate-200">{b.body}</span>
                            </div>
                          ))}
                        </div>
                      ) : (
                        <div>{rawDesc || prompt.effect_text}</div>
                      )}
                    </div>
                  </div>
                ) : null}
                <div className="flex flex-wrap gap-2.5 justify-end">
                  <button
                    onClick={() => onSubmit({ yes: false })}
                    className="px-4 py-2 rounded-xl bg-slate-800 hover:bg-slate-700 border border-borderline text-slate-200 font-semibold text-xs sm:text-sm"
                  >
                    {t('no', lang)} <kbd className="ml-1 px-1 rounded bg-obsidian/70 text-[10px] text-slate-400">N/Esc</kbd>
                  </button>
                  <button
                    onClick={() => onSubmit({ yes: true })}
                    className="px-5 py-2 rounded-xl bg-amber-500 hover:bg-amber-400 text-obsidian font-extrabold text-xs sm:text-sm flex items-center gap-1.5"
                  >
                    <Check className="w-4 h-4" /> {t('yes', lang)}{' '}
                    <kbd className="ml-1 px-1 rounded bg-obsidian/20 text-[10px]">Enter</kbd>
                  </button>
                </div>
              </div>
            );
          })()}

          {/* CHAIN */}
          {prompt.kind === 'chain' && (
            <div className="space-y-2.5">
              <p className="text-xs text-slate-300">
                {lang === 'de'
                  ? 'Möchtest du eine deiner Karten jetzt aktivieren, um darauf zu reagieren? (Anklicken aktiviert die Karte sofort — oder klicke „Nicht reagieren“):'
                  : 'Would you like to activate one of your cards in response? (Click a card to activate it now, or click Pass):'}
              </p>
              <div className="space-y-2">
                {(prompt.activates || []).map((c) => {
                  const fullDesc = getDesc(c.code);
                  return (
                    <button
                      key={c.index}
                      onMouseEnter={() => onInspect(c.code)}
                      onClick={() => onSubmit({ index: c.index })}
                      className="w-full flex items-start gap-3 p-2.5 rounded-xl bg-abyss hover:bg-cyan-950/60 border border-cyan-500/50 text-left transition"
                    >
                      <img
                        src={cardArtUrl(c.code, 'small')}
                        alt=""
                        className="w-12 h-16 rounded object-cover shrink-0 border border-gold/40"
                      />
                      <div className="min-w-0 flex-1 space-y-0.5">
                        <div className="flex items-center justify-between gap-2">
                          <span className="font-bold text-sm text-gold truncate">
                            <kbd className="mr-1.5 px-1.5 py-0.2 rounded bg-obsidian border border-borderline text-[10px] text-cyanfx font-mono">
                              {c.index + 1}
                            </kbd>
                            {lang === 'de' ? c.name_de : c.name_en}
                          </span>
                          <span className="px-2 py-0.5 rounded bg-emerald-500/20 text-emerald-300 text-[10px] font-bold shrink-0">
                            {lang === 'de' ? 'Aktivieren' : 'Activate'}
                          </span>
                        </div>
                        {c.effect_text && (
                          <div className="text-[11px] text-cyan-300 font-medium">{c.effect_text}</div>
                        )}
                        {fullDesc && (
                          <p className="text-[11px] text-slate-300 leading-relaxed line-clamp-3">
                            {fullDesc}
                          </p>
                        )}
                      </div>
                    </button>
                  );
                })}
              </div>
              {!prompt.forced && (
                <button
                  onClick={() => onSubmit({ cancel: true })}
                  className="w-full py-2.5 rounded-xl bg-slate-800 hover:bg-slate-700 border border-borderline text-xs font-bold text-slate-200"
                >
                  {lang === 'de' ? 'Nicht reagieren (Passen)' : 'Do not respond (Pass)'}{' '}
                  <kbd className="ml-1.5 px-1.5 py-0.2 rounded bg-obsidian text-[10px] text-slate-400 font-mono">
                    Esc / N
                  </kbd>
                </button>
              )}
            </div>
          )}

          {/* POSITION */}
          {prompt.kind === 'position' && (
            <div className="flex flex-wrap items-center justify-center gap-4 py-2">
              {((prompt.positions || 0) & POS.FACEUP_ATTACK) !== 0 && (
                <button
                  onClick={() => onSubmit({ position: POS.FACEUP_ATTACK })}
                  className="flex flex-col items-center gap-2 p-3 rounded-xl bg-abyss hover:bg-rose-950/50 border border-rose-500/50 transition"
                >
                  <img src={cardArtUrl(prompt.card_code || 0, 'small')} alt="" className="w-20 rounded shadow" />
                  <span className="text-xs font-bold text-rose-300 flex items-center gap-1">
                    <Swords className="w-3.5 h-3.5" /> {lang === 'de' ? 'Angriff (ATK)' : 'Attack (ATK)'}
                  </span>
                </button>
              )}
              {((prompt.positions || 0) & POS.FACEUP_DEFENSE) !== 0 && (
                <button
                  onClick={() => onSubmit({ position: POS.FACEUP_DEFENSE })}
                  className="flex flex-col items-center gap-2 p-3 rounded-xl bg-abyss hover:bg-sky-950/50 border border-sky-500/50 transition"
                >
                  <img
                    src={cardArtUrl(prompt.card_code || 0, 'small')}
                    alt=""
                    className="w-20 rounded shadow rotate-90 my-3"
                  />
                  <span className="text-xs font-bold text-sky-300 flex items-center gap-1">
                    <Shield className="w-3.5 h-3.5" /> {lang === 'de' ? 'Offene DEF' : 'Face-up DEF'}
                  </span>
                </button>
              )}
              {((prompt.positions || 0) & POS.FACEDOWN_DEFENSE) !== 0 && (
                <button
                  onClick={() => onSubmit({ position: POS.FACEDOWN_DEFENSE })}
                  className="flex flex-col items-center gap-2 p-3 rounded-xl bg-abyss hover:bg-slate-800 border border-slate-500 transition"
                >
                  <div className="w-20 h-28 rounded bg-gradient-to-br from-amber-900 to-slate-900 border-2 border-amber-700/70 rotate-90 my-3 flex items-center justify-center text-xs text-amber-300 font-bold">
                    SET
                  </div>
                  <span className="text-xs font-bold text-slate-300">
                    {lang === 'de' ? 'Verdeckte DEF' : 'Face-down DEF'}
                  </span>
                </button>
              )}
            </div>
          )}

          {/* CARD / TRIBUTE / SUM SELECTION */}
          {(prompt.kind === 'card' || prompt.kind === 'tribute' || prompt.kind === 'sum') && (() => {
            const allCards = prompt.cards || [];
            const oppCards = allCards.filter((c) => c.controller === 1);
            const ownCards = allCards.filter((c) => c.controller === 0);

            const renderGroup = (list: typeof allCards, heading: string, isOpp: boolean) =>
              list.length > 0 ? (
                <div className="space-y-1.5">
                  <div
                    className={`text-[11px] font-bold uppercase tracking-wider px-2 py-1 rounded-lg border ${
                      isOpp
                        ? 'bg-rose-950/60 border-rose-500/40 text-rose-300'
                        : 'bg-cyan-950/50 border-cyan-500/40 text-cyan-300'
                    }`}
                  >
                    {heading}
                  </div>
                  <div className="grid grid-cols-3 sm:grid-cols-5 gap-2">
                    {list.map((c, idx) => {
                      const isSel = c.must_select || selected.includes(c.index);
                      return (
                        <button
                          key={`${c.index}-${idx}`}
                          disabled={c.must_select}
                          onMouseEnter={() => c.code && onInspect(c.code)}
                          onClick={() => !c.must_select && toggleIndex(c.index)}
                          className={`relative rounded-xl p-1.5 border text-left transition ${
                            isSel
                              ? 'bg-emerald-950/60 border-emerald-400 shadow-glow'
                              : isOpp
                                ? 'bg-rose-950/25 border-rose-700/60 hover:border-rose-400'
                                : 'bg-abyss border-borderline hover:border-cyanfx'
                          }`}
                        >
                          <div className="aspect-[59/86] rounded overflow-hidden bg-slate-900 mb-1">
                            {c.code ? (
                              <img src={cardArtUrl(c.code, 'small')} alt="" className="w-full h-full object-cover" />
                            ) : (
                              <div className="w-full h-full bg-amber-950/60 flex items-center justify-center text-[10px] text-amber-300 font-bold">
                                SET
                              </div>
                            )}
                          </div>
                          <div className="text-[10px] font-semibold text-white truncate">
                            {lang === 'de' ? c.name_de : c.name_en}
                          </div>
                          <div className={`text-[9px] font-bold ${isOpp ? 'text-rose-300' : 'text-cyan-300'}`}>
                            {zoneTag(c.location, c.sequence, lang)}
                            {c.must_select ? ' • Pflicht' : ''}
                          </div>
                        </button>
                      );
                    })}
                  </div>
                </div>
              ) : null;

            return (
              <div className="space-y-3">
                <div className="flex items-center justify-between text-xs text-slate-300">
                  <span>
                    {lang === 'de' ? 'Ausgewählt' : 'Selected'}: <strong className="text-gold">{selected.length}</strong> /{' '}
                    {prompt.min === prompt.max ? prompt.min : `${prompt.min}–${prompt.max}`}
                  </span>
                  {prompt.kind === 'sum' && (
                    <span>
                      {lang === 'de' ? 'Stufen-Summe' : 'Level Sum'}:{' '}
                      <strong className="text-cyanfx">
                        {currentSum} / {prompt.target_sum}
                      </strong>
                    </span>
                  )}
                </div>
                {renderGroup(
                  oppCards,
                  lang === 'de' ? 'Gegnerische Karten (Bot)' : "Opponent's Cards (Bot)",
                  true,
                )}
                {renderGroup(
                  ownCards,
                  lang === 'de' ? 'Deine eigenen Karten' : 'Your Own Cards',
                  false,
                )}
                <div className="flex justify-end gap-2 pt-1">
                  <button
                    disabled={selected.length < (prompt.min || 1)}
                    onClick={() => onSubmit({ indices: selected })}
                    className="px-5 py-2 rounded-xl bg-amber-500 disabled:opacity-40 hover:bg-amber-400 text-obsidian font-extrabold text-sm"
                  >
                    {t('confirm', lang)}
                  </button>
                </div>
              </div>
            );
          })()}

          {/* UNSELECT CARD (Link / Fusion material step-by-step) */}
          {prompt.kind === 'unselect' && (
            <div className="space-y-3">
              <div className="grid grid-cols-3 sm:grid-cols-5 gap-2">
                {(prompt.cards || []).map((c) => (
                  <button
                    key={c.index}
                    onMouseEnter={() => c.code && onInspect(c.code)}
                    onClick={() => onSubmit({ index: c.index })}
                    className={`rounded-xl p-1.5 border text-left transition ${
                      c.selected
                        ? 'bg-emerald-950/60 border-emerald-400'
                        : 'bg-abyss border-borderline hover:border-cyanfx'
                    }`}
                  >
                    <img src={cardArtUrl(c.code, 'small')} alt="" className="w-full aspect-[59/86] object-cover rounded mb-1" />
                    <div className="text-[10px] font-semibold text-white truncate">
                      {lang === 'de' ? c.name_de : c.name_en}
                    </div>
                    {c.selected && <div className="text-[9px] text-emerald-300 font-bold">✓ Gewählt</div>}
                  </button>
                ))}
              </div>
              {prompt.finishable && (
                <button
                  onClick={() => onSubmit({ finish: true })}
                  className="w-full py-2.5 rounded-xl bg-amber-500 hover:bg-amber-400 text-obsidian font-extrabold text-sm"
                >
                  {lang === 'de' ? 'Auswahl abschließen' : 'Finish Selection'}
                </button>
              )}
            </div>
          )}

          {/* PLACE (Zone Picker) */}
          {prompt.kind === 'place' && (
            <div className="space-y-3">
              <p className="text-xs text-slate-300">
                {lang === 'de'
                  ? `Wähle ${prompt.place_count || 1} leuchtende Spielfeldzone(n):`
                  : `Select ${prompt.place_count || 1} glowing board zone(s):`}
              </p>
              <div className="space-y-2 max-w-md mx-auto">
                {/* EMZ */}
                <div className="grid grid-cols-5 gap-2">
                  <div />
                  {[5, -1, 6].map((seq, i) =>
                    seq === -1 ? (
                      <div key={i} />
                    ) : (
                      <ZonePickBtn
                        key={seq}
                        label={`EMZ ${seq === 5 ? 'L' : 'R'}`}
                        open={((prompt.place_mask || 0) & (1 << seq)) === 0}
                        picked={selectedPlaces.some((p) => p[0] === 0 && p[1] === LOC.MZONE && p[2] === seq)}
                        onPick={() => {
                          const next: [number, number, number][] = [...selectedPlaces, [0, LOC.MZONE, seq]];
                          if (next.length >= (prompt.place_count || 1)) onSubmit({ places: next });
                          else setSelectedPlaces(next);
                        }}
                      />
                    ),
                  )}
                  <div />
                </div>
                {/* Player MZone */}
                <div className="grid grid-cols-5 gap-2">
                  {[0, 1, 2, 3, 4].map((seq) => (
                    <ZonePickBtn
                      key={`m-${seq}`}
                      label={`MZ ${seq + 1}`}
                      open={((prompt.place_mask || 0) & (1 << seq)) === 0}
                      picked={selectedPlaces.some((p) => p[0] === 0 && p[1] === LOC.MZONE && p[2] === seq)}
                      onPick={() => {
                        const next: [number, number, number][] = [...selectedPlaces, [0, LOC.MZONE, seq]];
                        if (next.length >= (prompt.place_count || 1)) onSubmit({ places: next });
                        else setSelectedPlaces(next);
                      }}
                    />
                  ))}
                </div>
                {/* Player SZone */}
                <div className="grid grid-cols-5 gap-2">
                  {[0, 1, 2, 3, 4].map((seq) => (
                    <ZonePickBtn
                      key={`s-${seq}`}
                      label={`S/T ${seq + 1}`}
                      open={((prompt.place_mask || 0) & (1 << (8 + seq))) === 0}
                      picked={selectedPlaces.some((p) => p[0] === 0 && p[1] === LOC.SZONE && p[2] === seq)}
                      onPick={() => {
                        const next: [number, number, number][] = [...selectedPlaces, [0, LOC.SZONE, seq]];
                        if (next.length >= (prompt.place_count || 1)) onSubmit({ places: next });
                        else setSelectedPlaces(next);
                      }}
                    />
                  ))}
                </div>
              </div>
            </div>
          )}

          {/* OPTION */}
          {prompt.kind === 'option' && (
            <div className="space-y-2.5">
              {prompt.card_code ? (
                <div className="flex items-center gap-2.5 px-2.5 py-2 rounded-xl bg-abyss/80 border border-borderline">
                  <img
                    src={cardArtUrl(prompt.card_code, 'small')}
                    alt=""
                    onClick={() => onInspect(prompt.card_code!)}
                    className="w-10 h-14 rounded object-cover border border-gold/50 cursor-pointer shrink-0"
                  />
                  <div className="text-xs text-slate-300 leading-snug">
                    {lang === 'de'
                      ? 'Wähle, welchen Effekt dieser Karte du jetzt ausführen möchtest (Taste 1–9 oder anklicken):'
                      : 'Choose which effect of this card to apply (press 1–9 or click):'}
                  </div>
                </div>
              ) : null}
              <div className="space-y-2">
                {(prompt.options || []).map((opt) => (
                  <button
                    key={opt.index}
                    onClick={() => onSubmit({ index: opt.index })}
                    className="w-full text-left px-4 py-3 rounded-xl bg-abyss hover:bg-cyan-950/50 border border-borderline hover:border-cyanfx text-sm text-slate-100 transition flex items-center gap-2.5"
                  >
                    <kbd className="px-1.5 py-0.5 rounded bg-obsidian border border-borderline text-[10px] text-cyanfx font-mono shrink-0">
                      {opt.index + 1}
                    </kbd>
                    <span className="leading-snug">{lang === 'de' ? opt.text_de : opt.text_en}</span>
                  </button>
                ))}
              </div>
            </div>
          )}

          {/* SORT */}
          {prompt.kind === 'sort' && (
            <div className="space-y-3">
              <div className="flex flex-wrap gap-2">
                {(prompt.cards || []).map((c, idx) => (
                  <div key={idx} className="w-20 text-center">
                    <img src={cardArtUrl(c.code, 'small')} alt="" className="w-full rounded border border-borderline" />
                    <div className="text-[10px] truncate mt-1">{lang === 'de' ? c.name_de : c.name_en}</div>
                  </div>
                ))}
              </div>
              <button
                onClick={() => onSubmit({ cancel: true })}
                className="px-4 py-2 rounded-xl bg-amber-500 text-obsidian font-bold text-sm"
              >
                {lang === 'de' ? 'Standardreihenfolge bestätigen' : 'Confirm Default Order'}
              </button>
            </div>
          )}

          {/* COUNTER */}
          {prompt.kind === 'counter' && (
            <div className="space-y-3">
              {(prompt.cards || []).map((c, i) => (
                <div key={i} className="flex items-center justify-between p-2 rounded-xl bg-abyss border border-borderline">
                  <span className="text-xs font-bold">{lang === 'de' ? c.name_de : c.name_en} ({c.counters})</span>
                  <input
                    type="number"
                    min={0}
                    max={c.counters || 0}
                    value={counterDraft[i] || 0}
                    onChange={(e) => {
                      const next = [...counterDraft];
                      next[i] = Number(e.target.value);
                      setCounterDraft(next);
                    }}
                    className="w-16 px-2 py-1 rounded bg-obsidian border border-borderline text-xs"
                  />
                </div>
              ))}
              <button
                onClick={() => onSubmit({ counters: counterDraft })}
                className="px-4 py-2 rounded-xl bg-amber-500 text-obsidian font-bold text-sm"
              >
                {t('confirm', lang)}
              </button>
            </div>
          )}

          {/* ANNOUNCE */}
          {prompt.kind === 'announce' && (
            <div className="flex flex-wrap gap-2">
              {prompt.numbers && prompt.numbers.length > 0 ? (
                prompt.numbers.map((n, idx) => (
                  <button
                    key={idx}
                    onClick={() => onSubmit({ index: idx })}
                    className="px-4 py-2 rounded-xl bg-abyss hover:bg-cyan-950/60 border border-cyan-500/40 font-bold text-sm"
                  >
                    {n}
                  </button>
                ))
              ) : (
                [1, 2, 4, 8, 16, 32].map((bit) => {
                  const labels: Record<number, string> = {
                    1: 'ERDE', 2: 'WASSER', 4: 'FEUER', 8: 'WIND', 16: 'LICHT', 32: 'FINSTERNIS',
                  };
                  if (((prompt.announce_bit || 0) & bit) === 0) return null;
                  return (
                    <button
                      key={bit}
                      onClick={() => onSubmit({ announce: bit })}
                      className="px-4 py-2 rounded-xl bg-abyss hover:bg-cyan-950/60 border border-cyan-500/40 font-bold text-xs"
                    >
                      {labels[bit]}
                    </button>
                  );
                })
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  );
};

const ZonePickBtn: React.FC<{ label: string; open: boolean; picked: boolean; onPick: () => void }> = ({
  label,
  open,
  picked,
  onPick,
}) => (
  <button
    disabled={!open || picked}
    onClick={onPick}
    className={`h-14 rounded-xl border text-[11px] font-bold transition ${
      picked
        ? 'bg-emerald-600/40 border-emerald-400 text-emerald-200'
        : open
          ? 'bg-cyan-500/20 border-cyanfx text-cyan-200 playable-glow hover:bg-cyan-500/35'
          : 'bg-slate-900/50 border-slate-800 text-slate-600 cursor-not-allowed'
    }`}
  >
    {label}
  </button>
);
