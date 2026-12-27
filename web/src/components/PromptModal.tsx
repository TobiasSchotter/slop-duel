import React, { useEffect, useMemo, useState } from 'react';
import { ArrowLeft, ArrowRight, Check, Eye, Minus, Plus, RotateCcw, Search, Shield, Sparkles, Swords, X } from 'lucide-react';
import { fetchCard, searchDeclarableCards } from '../api';
import { t } from '../i18n';
import { parseCardBullets } from '../psct';
import { BoardState, cardArtUrl, CardMeta, isExtraDeckCard, Lang, LOC, POS, Prompt, PromptCard } from '../types';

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
  shortcutsDisabled?: boolean;
  inspectorOpen?: boolean;
  rightDrawerOpen?: boolean;
  onInspect: (code: number) => void;
  onHoverEnd?: () => void;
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
  if (loc === LOC.SZONE) return seq === 5 ? (lang === 'de' ? 'Feldzauber' : 'Field') : `S/T ${seq + 1}`;
  if (loc === LOC.HAND) return 'Hand';
  if (loc === LOC.GRAVE) return lang === 'de' ? 'Friedhof' : 'GY';
  if (loc === LOC.REMOVED) return lang === 'de' ? 'Verbannt' : 'Banished';
  if (loc === LOC.EXTRA) return 'Extra Deck';
  if (loc === LOC.DECK) return 'Deck';
  if (loc === LOC.OVERLAY) return lang === 'de' ? 'Xyz-Material' : 'Xyz Material';
  return '';
}

const ATTRIBUTES: { bit: number; de: string; en: string }[] = [
  { bit: 0x01, de: 'ERDE', en: 'EARTH' },
  { bit: 0x02, de: 'WASSER', en: 'WATER' },
  { bit: 0x04, de: 'FEUER', en: 'FIRE' },
  { bit: 0x08, de: 'WIND', en: 'WIND' },
  { bit: 0x10, de: 'LICHT', en: 'LIGHT' },
  { bit: 0x20, de: 'FINSTERNIS', en: 'DARK' },
  { bit: 0x40, de: 'GÖTTLICH', en: 'DIVINE' },
];

const RACES: { bit: number; de: string; en: string }[] = [
  { bit: 0x1, de: 'Krieger', en: 'Warrior' },
  { bit: 0x2, de: 'Hexer', en: 'Spellcaster' },
  { bit: 0x4, de: 'Fee', en: 'Fairy' },
  { bit: 0x8, de: 'Unterweltler', en: 'Fiend' },
  { bit: 0x10, de: 'Zombie', en: 'Zombie' },
  { bit: 0x20, de: 'Maschine', en: 'Machine' },
  { bit: 0x40, de: 'Aqua', en: 'Aqua' },
  { bit: 0x80, de: 'Pyro', en: 'Pyro' },
  { bit: 0x100, de: 'Fels', en: 'Rock' },
  { bit: 0x200, de: 'Geflügeltes Ungeheuer', en: 'Winged Beast' },
  { bit: 0x400, de: 'Pflanze', en: 'Plant' },
  { bit: 0x800, de: 'Insekt', en: 'Insect' },
  { bit: 0x1000, de: 'Donner', en: 'Thunder' },
  { bit: 0x2000, de: 'Drache', en: 'Dragon' },
  { bit: 0x4000, de: 'Ungeheuer', en: 'Beast' },
  { bit: 0x8000, de: 'Ungeheuer-Krieger', en: 'Beast-Warrior' },
  { bit: 0x10000, de: 'Dinosaurier', en: 'Dinosaur' },
  { bit: 0x20000, de: 'Fisch', en: 'Fish' },
  { bit: 0x40000, de: 'Seeschlange', en: 'Sea Serpent' },
  { bit: 0x80000, de: 'Reptil', en: 'Reptile' },
  { bit: 0x100000, de: 'Psi', en: 'Psychic' },
  { bit: 0x200000, de: 'Göttliches Ungeheuer', en: 'Divine-Beast' },
  { bit: 0x400000, de: 'Schöpfergott', en: 'Creator God' },
  { bit: 0x800000, de: 'Wyrm', en: 'Wyrm' },
  { bit: 0x1000000, de: 'Cyberse', en: 'Cyberse' },
  { bit: 0x2000000, de: 'Illusion', en: 'Illusion' },
];

/** Mirrors ocgcore's exact select_sum_check (both exact and at-least/Ritual no-over-tribute rule). */
function isValidSumSelection(
  mustCards: PromptCard[],
  pickedCards: PromptCard[],
  target: number,
  exact: boolean,
  minCount: number,
  maxCount: number,
): boolean {
  if (pickedCards.length < minCount) return false;
  if (exact && maxCount > 0 && pickedCards.length > maxCount) return false;
  const all = [...mustCards, ...pickedCards];
  if (exact) {
    let sums = new Set<number>([0]);
    for (const c of all) {
      const p = c.sum_param || 0;
      const o1 = p & 0xffff;
      const o2 = p >>> 16;
      const next = new Set<number>();
      for (const s of sums) {
        if (o1 > 0 && s + o1 <= target) next.add(s + o1);
        if (o2 > 0 && o2 !== o1 && s + o2 <= target) next.add(s + o2);
      }
      sums = next;
    }
    return sums.has(target);
  }
  // At-least mode (Ritual): sum_max >= target AND removing any optional card drops below target
  let mx = 0;
  let mn = Infinity;
  for (const c of mustCards) {
    const p = c.sum_param || 0;
    mx += Math.max(p & 0xffff, p >>> 16);
  }
  for (const c of pickedCards) {
    const p = c.sum_param || 0;
    const o1 = p & 0xffff;
    const o2 = p >>> 16;
    const hi = o2 > 0 ? Math.max(o1, o2) : o1;
    const lo = o2 > 0 ? Math.min(o1, o2) : o1;
    mx += hi;
    if (lo < mn) mn = lo;
  }
  if (mx < target) return false;
  if (pickedCards.length > minCount && Number.isFinite(mn) && mx - mn >= target) return false;
  return true;
}

export const PromptModal: React.FC<Props> = ({
  prompt,
  state,
  lang,
  shortcutsDisabled = false,
  inspectorOpen = false,
  rightDrawerOpen = false,
  onInspect,
  onHoverEnd,
  onSubmit,
  onUndo,
}) => {
  const [selected, setSelected] = useState<number[]>([]);
  const [selectedPlaces, setSelectedPlaces] = useState<[number, number, number][]>([]);
  const [counterDraft, setCounterDraft] = useState<number[]>([]);
  const [sortOrder, setSortOrder] = useState<number[]>([]);
  const [announceMask, setAnnounceMask] = useState<number>(0);
  const [cardQuery, setCardQuery] = useState('');
  const [declarableCards, setDeclarableCards] = useState<CardMeta[]>([]);
  const [declarableLoading, setDeclarableLoading] = useState(false);
  const [peeking, setPeeking] = useState(false);
  const [cardMetas, setCardMetas] = useState<Record<number, CardMeta>>({});

  useEffect(() => {
    setSelected([]);
    setSelectedPlaces([]);
    setAnnounceMask(0);
    setCardQuery('');
    setDeclarableCards([]);
    setPeeking(false);
    if (prompt.kind === 'counter' && prompt.cards) {
      setCounterDraft(prompt.cards.map(() => 0));
    }
    if (prompt.kind === 'sort' && prompt.cards) {
      setSortOrder(prompt.cards.map((_, i) => i));
    }
  }, [prompt]);

  // Live declarable-card search for MSG_ANNOUNCE_CARD (type === 142)
  useEffect(() => {
    if (prompt.kind !== 'announce' || prompt.type !== 142) return;
    let alive = true;
    setDeclarableLoading(true);
    const preferred: number[] = [];
    const opp = state.players[1];
    opp.mzone.forEach((m) => m && m.code && preferred.push(m.code));
    opp.szone.forEach((s) => s && s.code && preferred.push(s.code));
    opp.grave.forEach((g) => g.code && preferred.push(g.code));
    state.players[0].hand.forEach((h) => h.code && preferred.push(h.code));

    const timer = setTimeout(() => {
      searchDeclarableCards(cardQuery, prompt.announce_opcodes || [], preferred, 24)
        .then((list) => {
          if (alive) setDeclarableCards(list);
        })
        .finally(() => {
          if (alive) setDeclarableLoading(false);
        });
    }, cardQuery ? 140 : 0);

    return () => {
      alive = false;
      clearTimeout(timer);
    };
  }, [prompt, cardQuery, state.players]);

  const minRequired = prompt.min ?? 1;
  const sumSelectable = useMemo(() => (prompt.cards || []).filter((c) => !c.must_select), [prompt.cards]);
  const sumMust = useMemo(() => (prompt.cards || []).filter((c) => c.must_select), [prompt.cards]);

  const pickedCards = useMemo(() => {
    const byIdx = new Map<number, PromptCard>();
    sumSelectable.forEach((c) => byIdx.set(c.index, c));
    return selected.map((idx) => byIdx.get(idx)).filter((c): c is PromptCard => Boolean(c));
  }, [sumSelectable, selected]);

  const tributeTotal = useMemo(() => {
    if (prompt.kind !== 'tribute') return selected.length;
    return pickedCards.reduce((acc, c) => acc + (c.tribute_val || 1), 0);
  }, [prompt.kind, pickedCards, selected.length]);

  const currentSum = useMemo(() => {
    const mustVal = sumMust.reduce((acc, c) => acc + ((c.sum_param || 0) & 0xffff), 0);
    const pickVal = pickedCards.reduce((acc, c) => acc + ((c.sum_param || 0) & 0xffff), 0);
    return mustVal + pickVal;
  }, [sumMust, pickedCards]);

  const canConfirmCardSelect = useMemo(() => {
    if (prompt.kind === 'sum') {
      return isValidSumSelection(
        sumMust,
        pickedCards,
        prompt.target_sum || 0,
        Boolean(prompt.sum_exact),
        minRequired,
        prompt.max ?? 0,
      );
    }
    if (prompt.kind === 'tribute') {
      return tributeTotal >= minRequired;
    }
    return selected.length >= minRequired;
  }, [prompt.kind, prompt.target_sum, prompt.sum_exact, prompt.max, sumMust, pickedCards, minRequired, tributeTotal, selected.length]);

  const counterSum = counterDraft.reduce((a, b) => a + (Number.isFinite(b) ? b : 0), 0);
  const canConfirmCounter =
    prompt.kind === 'counter' &&
    counterSum === (prompt.counter_count || 0) &&
    (prompt.cards || []).every((c, i) => (counterDraft[i] || 0) >= 0 && (counterDraft[i] || 0) <= (c.counters || 0));

  // Ordered list of all open zones in visual left-to-right order for 1–9 keyboard shortcuts on 'place' prompts
  const openPlaceSlots = useMemo(() => {
    if (prompt.kind !== 'place') return [] as [number, number, number][];
    const mask = prompt.place_mask || 0;
    const isOpen = (bit: number) => ((mask >>> bit) & 1) === 0;
    const slots: [number, number, number][] = [];
    for (const seq of [4, 3, 2, 1, 0]) {
      if (isOpen(24 + seq)) slots.push([1, LOC.SZONE, seq]);
    }
    if (isOpen(29)) slots.push([1, LOC.SZONE, 5]);
    for (const seq of [4, 3, 2, 1, 0]) {
      if (isOpen(16 + seq)) slots.push([1, LOC.MZONE, seq]);
    }
    if (isOpen(5)) slots.push([0, LOC.MZONE, 5]);
    else if (isOpen(22)) slots.push([1, LOC.MZONE, 6]);
    if (isOpen(6)) slots.push([0, LOC.MZONE, 6]);
    else if (isOpen(21)) slots.push([1, LOC.MZONE, 5]);
    for (const seq of [0, 1, 2, 3, 4]) {
      if (isOpen(seq)) slots.push([0, LOC.MZONE, seq]);
    }
    if (isOpen(13)) slots.push([0, LOC.SZONE, 5]);
    for (const seq of [0, 1, 2, 3, 4]) {
      if (isOpen(8 + seq)) slots.push([0, LOC.SZONE, seq]);
    }
    return slots;
  }, [prompt]);

  const placeKeyMap = useMemo(() => {
    const map = new Map<string, number>();
    openPlaceSlots.forEach(([p, loc, seq], i) => {
      if (i < 9) map.set(`${p}:${loc}:${seq}`, i + 1);
    });
    return map;
  }, [openPlaceSlots]);

  // Keyboard shortcuts (disabled while typing, peeking, or behind drawer/victory!)
  useEffect(() => {
    if (
      shortcutsDisabled ||
      prompt.kind === 'idle' ||
      prompt.kind === 'battle' ||
      prompt.player !== 0 ||
      isFieldTargetPrompt(prompt) ||
      (prompt.kind === 'chain' && (!prompt.activates || prompt.activates.length === 0))
    ) {
      return;
    }

    const onKey = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      const tag = target?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
      if (e.metaKey || e.ctrlKey || e.altKey) return;

      const k = e.key.toLowerCase();

      // While peeking at board, ONLY V / Esc return to modal!
      if (peeking) {
        if (k === 'v' || k === 'escape') {
          e.preventDefault();
          setPeeking(false);
        }
        return;
      }

      if (k === 'v') {
        e.preventDefault();
        setPeeking(true);
        return;
      }

      // Cancel / Decline / Pass: Escape or N (NEVER confirms unselect finish!)
      if (k === 'escape' || k === 'n') {
        e.preventDefault();
        if (prompt.kind === 'yesno' || prompt.kind === 'effectyn') {
          onSubmit({ yes: false });
        } else if (prompt.cancelable) {
          onSubmit({ cancel: true });
        } else if (state.can_undo) {
          onUndo();
        }
        return;
      }

      // Confirm / Accept: Enter (if no competing button has focus) or Y / J
      if ((k === 'enter' && tag !== 'BUTTON') || k === 'y' || k === 'j') {
        if (prompt.kind === 'yesno' || prompt.kind === 'effectyn') {
          e.preventDefault();
          onSubmit({ yes: true });
        } else if (prompt.kind === 'chain' && prompt.activates && prompt.activates.length === 1) {
          e.preventDefault();
          onSubmit({ index: prompt.activates[0].index });
        } else if (prompt.kind === 'option' && prompt.options && prompt.options.length === 1) {
          e.preventDefault();
          onSubmit({ index: prompt.options[0].index });
        } else if (
          (prompt.kind === 'card' || prompt.kind === 'tribute' || prompt.kind === 'sum') &&
          canConfirmCardSelect
        ) {
          e.preventDefault();
          onSubmit({ indices: selected });
        } else if (prompt.kind === 'unselect' && prompt.finishable) {
          e.preventDefault();
          onSubmit({ finish: true });
        } else if (prompt.kind === 'sort') {
          e.preventDefault();
          onSubmit({ order: sortOrder });
        } else if (prompt.kind === 'counter' && canConfirmCounter) {
          e.preventDefault();
          onSubmit({ counters: counterDraft });
        } else if (prompt.kind === 'position' && prompt.positions) {
          e.preventDefault();
          if (prompt.positions & POS.FACEUP_ATTACK) onSubmit({ position: POS.FACEUP_ATTACK });
          else if (prompt.positions & POS.FACEUP_DEFENSE) onSubmit({ position: POS.FACEUP_DEFENSE });
          else if (prompt.positions & POS.FACEDOWN_DEFENSE) onSubmit({ position: POS.FACEDOWN_DEFENSE });
        } else if (prompt.kind === 'place' && (prompt.place_count || 1) === 1 && openPlaceSlots.length > 0) {
          e.preventDefault();
          // Prefer center zone (seq === 2) if open, otherwise first open zone
          const center = openPlaceSlots.find(([, , seq]) => seq === 2) || openPlaceSlots[0];
          onSubmit({ places: [center] });
        }
        return;
      }

      // Number keys 1..9 pick zones, cards, options, chain links, positions, or RPS directly!
      if (k >= '1' && k <= '9') {
        const idx = Number(k) - 1;
        if (prompt.kind === 'place' && openPlaceSlots[idx]) {
          e.preventDefault();
          const [p, loc, seq] = openPlaceSlots[idx];
          const exists = selectedPlaces.some((x) => x[0] === p && x[1] === loc && x[2] === seq);
          if (exists) {
            setSelectedPlaces(selectedPlaces.filter((x) => !(x[0] === p && x[1] === loc && x[2] === seq)));
          } else {
            const next: [number, number, number][] = [...selectedPlaces, [p, loc, seq]];
            if (next.length >= (prompt.place_count || 1)) onSubmit({ places: next });
            else setSelectedPlaces(next);
          }
        } else if (
          (prompt.kind === 'card' || prompt.kind === 'tribute' || prompt.kind === 'sum') &&
          sumSelectable[idx]
        ) {
          e.preventDefault();
          const cIdx = sumSelectable[idx].index;
          const max = prompt.kind === 'sum' && !prompt.sum_exact ? sumSelectable.length : prompt.max ?? 1;
          if (selected.includes(cIdx)) {
            setSelected(selected.filter((x) => x !== cIdx));
          } else if (selected.length < max) {
            setSelected([...selected, cIdx]);
          } else if (max === 1) {
            setSelected([cIdx]);
          }
        } else if (prompt.kind === 'unselect' && prompt.cards && prompt.cards[idx]) {
          e.preventDefault();
          onSubmit({ index: prompt.cards[idx].index });
        } else if (prompt.kind === 'chain' && prompt.activates && prompt.activates[idx]) {
          e.preventDefault();
          onSubmit({ index: prompt.activates[idx].index });
        } else if (prompt.kind === 'option' && prompt.options && prompt.options[idx]) {
          e.preventDefault();
          onSubmit({ index: prompt.options[idx].index });
        } else if (prompt.kind === 'rps' && idx < 3) {
          e.preventDefault();
          onSubmit({ index: idx + 1 });
        } else if (prompt.kind === 'position' && prompt.positions) {
          const avail = [POS.FACEUP_ATTACK, POS.FACEUP_DEFENSE, POS.FACEDOWN_DEFENSE].filter(
            (bit) => (prompt.positions! & bit) !== 0,
          );
          if (avail[idx] !== undefined) {
            e.preventDefault();
            onSubmit({ position: avail[idx] });
          }
        } else if (prompt.kind === 'announce' && prompt.type === 143 && prompt.numbers && prompt.numbers[idx] !== undefined) {
          e.preventDefault();
          onSubmit({ index: idx });
        }
      }
    };

    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [
    shortcutsDisabled,
    peeking,
    prompt,
    selected,
    selectedPlaces,
    openPlaceSlots,
    sumSelectable,
    sortOrder,
    counterDraft,
    canConfirmCardSelect,
    canConfirmCounter,
    state.can_undo,
    onSubmit,
    onUndo,
  ]);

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
  const oppLabel =
    state.mode === 'pvp'
      ? state.opponent_name || (lang === 'de' ? 'Gegner' : 'Opponent')
      : 'Bot';
  const topChain = state.chain && state.chain.length > 0 ? state.chain[state.chain.length - 1] : null;
  const logs = state.recent_logs || [];
  const lastEvent = state.last_event || (logs.length > 0 ? logs[logs.length - 1] : null);

  const getDesc = (code: number) => {
    const m = cardMetas[code];
    if (!m) return '';
    return lang === 'de' ? m.desc_de || m.desc_en : m.desc_en || m.desc_de;
  };

  const toggleIndex = (idx: number) => {
    // CRITICAL: For Ritual/at-least sum prompts (!sum_exact), ocgcore clamps max=min (often 1),
    // even though you can pick 2+ monsters to reach target_sum!
    const max =
      prompt.kind === 'sum' && !prompt.sum_exact
        ? sumSelectable.length
        : prompt.max ?? 1;

    if (selected.includes(idx)) {
      setSelected(selected.filter((x) => x !== idx));
    } else if (selected.length < max) {
      setSelected([...selected, idx]);
    } else if (max === 1) {
      setSelected([idx]);
    }
  };

  const togglePlace = (p: number, loc: number, seq: number) => {
    const exists = selectedPlaces.some((x) => x[0] === p && x[1] === loc && x[2] === seq);
    if (exists) {
      setSelectedPlaces(selectedPlaces.filter((x) => !(x[0] === p && x[1] === loc && x[2] === seq)));
      return;
    }
    const next: [number, number, number][] = [...selectedPlaces, [p, loc, seq]];
    if (next.length >= (prompt.place_count || 1)) {
      onSubmit({ places: next });
    } else {
      setSelectedPlaces(next);
    }
  };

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

  const isYesNoKind = prompt.kind === 'yesno' || prompt.kind === 'effectyn';
  // For reaction / compact prompts, keep the backdrop click-through (pointer-events-none) so the player
  // can freely hover ANY card on the battlefield around the prompt to inspect it in the Left Card Details HUD!
  const allowBoardHoverAround =
    prompt.kind === 'chain' ||
    prompt.kind === 'effectyn' ||
    prompt.kind === 'yesno' ||
    prompt.kind === 'option' ||
    prompt.kind === 'position' ||
    prompt.kind === 'rps';

  const padLeft = inspectorOpen ? 'lg:pl-[332px] xl:pl-[368px]' : '';
  const padRight = rightDrawerOpen ? 'lg:pr-[372px] xl:pr-[412px]' : '';

  return (
    <div
      className={`absolute inset-0 z-30 flex items-center justify-center p-2.5 sm:p-4 transition-[padding] duration-150 ${padLeft} ${padRight} ${
        allowBoardHoverAround ? 'pointer-events-none' : 'bg-obsidian/45'
      }`}
    >
      <div
        className={`pointer-events-auto w-full ${
          allowBoardHoverAround ? 'max-w-lg' : 'max-w-xl'
        } max-h-[86%] flex flex-col rounded-2xl bg-panel/96 backdrop-blur-md border border-cyan-500/65 shadow-[0_18px_60px_rgba(0,0,0,0.75)] overflow-hidden`}
      >
        {/* Header */}
        <div className="px-4 py-3 bg-abyss border-b border-borderline flex items-center justify-between gap-2">
          <div className="flex items-center gap-2 min-w-0">
            <Sparkles className="w-4 h-4 text-gold shrink-0" />
            <div className="min-w-0">
              <h3 className="font-bold text-sm sm:text-base text-white leading-snug line-clamp-2">{title}</h3>
              {prompt.effect_text && !isYesNoKind && (
                <p className="text-xs text-cyan-300 mt-0.5">{prompt.effect_text}</p>
              )}
            </div>
          </div>
          <div className="flex items-center gap-1.5 shrink-0">
            <button
              onClick={() => setPeeking(true)}
              className="px-2.5 py-1 rounded-lg bg-slate-800 hover:bg-slate-700 border border-borderline text-xs text-cyanfx flex items-center gap-1"
              title={lang === 'de' ? 'Spielfeld kurz ansehen (V)' : 'Peek at board (V)'}
            >
              <Eye className="w-3.5 h-3.5" />
              <span className="hidden sm:inline">{lang === 'de' ? 'Feld ansehen' : 'Peek Board'}</span>
            </button>
            {!isYesNoKind && prompt.cancelable ? (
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
          {/* Context Banner for Chain / YesNo / EffectYN */}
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
                    onMouseEnter={() => onInspect(topChain.code)}
                    onMouseLeave={() => onHoverEnd?.()}
                    onClick={() => onInspect(topChain.code)}
                    className="flex items-start gap-2.5 cursor-pointer rounded-lg p-1 -m-1 hover:bg-white/5 transition"
                  >
                    <img
                      src={cardArtUrl(topChain.code, 'small')}
                      alt=""
                      className="w-11 h-16 rounded object-cover border border-rose-400/50 shrink-0"
                    />
                    <div className="min-w-0 flex-1">
                      <div className="font-bold text-xs sm:text-sm text-white">
                        {topChain.controller === 1 ? oppLabel : lang === 'de' ? 'Du' : 'You'}:{' '}
                        <span className="text-gold">{lang === 'de' ? topChain.name_de : topChain.name_en}</span>
                      </div>
                      {topChain.effect_text && (
                        <div className="text-[11px] text-cyan-300 font-medium">{topChain.effect_text}</div>
                      )}
                      {getDesc(topChain.code) && (
                        <p className="text-[11px] text-slate-300 leading-relaxed mt-0.5 line-clamp-3">
                          {getDesc(topChain.code)}
                        </p>
                      )}
                    </div>
                  </div>
                ) : lastEvent ? (
                  <div
                    onMouseEnter={() => lastEvent.card_code && onInspect(lastEvent.card_code)}
                    onMouseLeave={() => onHoverEnd?.()}
                    onClick={() => lastEvent.card_code && onInspect(lastEvent.card_code)}
                    className={`flex items-start gap-2.5 ${lastEvent.card_code ? 'cursor-pointer rounded-lg p-1 -m-1 hover:bg-white/5 transition' : ''}`}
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
            const yesLabel = prompt.kind === 'yesno' ? (lang === 'de' ? 'Ja' : 'Yes') : t('yes', lang);
            const noLabel = prompt.kind === 'yesno' ? (lang === 'de' ? 'Nein' : 'No') : t('no', lang);
            return (
              <div className="space-y-3">
                {prompt.kind === 'effectyn' && (
                  <p className="text-xs text-cyan-200/90 leading-snug">
                    {lang === 'de'
                      ? 'Ein optionaler Effekt deiner Karte kann jetzt ausgelöst werden. Wähle „Ja, aktivieren“ oder „Nein, überspringen“:'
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
                ) : prompt.effect_text ? (
                  <div className="px-3 py-2.5 rounded-xl bg-cyan-950/50 border border-cyan-500/40 text-sm text-cyan-100 font-semibold">
                    {prompt.effect_text}
                  </div>
                ) : null}
                <div className="flex flex-wrap gap-2.5 justify-end">
                  <button
                    onClick={() => onSubmit({ yes: false })}
                    className="px-4 py-2 rounded-xl bg-slate-800 hover:bg-slate-700 border border-borderline text-slate-200 font-semibold text-xs sm:text-sm"
                  >
                    {noLabel} <kbd className="ml-1 px-1 rounded bg-obsidian/70 text-[10px] text-slate-400">N/Esc</kbd>
                  </button>
                  <button
                    onClick={() => onSubmit({ yes: true })}
                    className="px-5 py-2 rounded-xl bg-amber-500 hover:bg-amber-400 text-obsidian font-extrabold text-xs sm:text-sm flex items-center gap-1.5"
                  >
                    <Check className="w-4 h-4" /> {yesLabel}{' '}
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
                      onMouseLeave={() => onHoverEnd?.()}
                      onClick={() => onSubmit({ index: c.index })}
                      className="w-full flex items-start gap-3 p-2.5 rounded-xl bg-abyss hover:bg-cyan-950/60 border border-cyan-500/50 text-left transition"
                    >
                      <img
                        src={cardArtUrl(c.code, 'small')}
                        alt=""
                        loading="lazy"
                        decoding="async"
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
                          <div className="flex items-center gap-1.5 shrink-0">
                            <span className="px-1.5 py-0.5 rounded bg-slate-800 text-cyan-300 text-[10px] font-semibold">
                              {zoneTag(c.location, c.sequence, lang)}
                            </span>
                            <span className="px-2 py-0.5 rounded bg-emerald-500/20 text-emerald-300 text-[10px] font-bold">
                              {lang === 'de' ? 'Aktivieren' : 'Activate'}
                            </span>
                          </div>
                        </div>
                        {c.effect_text && (
                          <div className="text-[11px] text-cyan-300 font-medium">{c.effect_text}</div>
                        )}
                        {fullDesc && (
                          <p className="text-[11px] text-slate-300 leading-relaxed line-clamp-3">{fullDesc}</p>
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
                      const o1 = (c.sum_param || 0) & 0xffff;
                      const o2 = (c.sum_param || 0) >>> 16;
                      const keyPos = !c.must_select ? sumSelectable.findIndex((x) => x.index === c.index) : -1;
                      return (
                        <button
                          key={`${c.must_select ? 'm' : 's'}-${c.index}-${idx}`}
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
                          <div className="aspect-[59/86] rounded overflow-hidden bg-slate-900 mb-1 relative">
                            {keyPos >= 0 && keyPos < 9 && (
                              <kbd className="absolute top-1 left-1 z-10 px-1 rounded bg-obsidian/90 border border-cyan-400/60 text-[9px] font-mono font-bold text-gold">
                                {keyPos + 1}
                              </kbd>
                            )}
                            {c.code ? (
                              <img
                                src={cardArtUrl(c.code, 'small')}
                                alt=""
                                loading="lazy"
                                decoding="async"
                                className="w-full h-full object-cover"
                              />
                            ) : (
                              <div className="w-full h-full bg-amber-950/60 flex items-center justify-center text-[10px] text-amber-300 font-bold">
                                SET
                              </div>
                            )}
                            {prompt.kind === 'sum' && o1 > 0 && (
                              <span className="absolute bottom-1 right-1 px-1 py-0.2 rounded bg-obsidian/90 border border-gold/70 text-[9px] font-mono font-bold text-gold">
                                ★{o2 > 0 && o2 !== o1 ? `${o1}/${o2}` : o1}
                              </span>
                            )}
                            {prompt.kind === 'tribute' && (c.tribute_val || 1) > 1 && (
                              <span className="absolute bottom-1 right-1 px-1 py-0.2 rounded bg-amber-500 text-obsidian text-[9px] font-black">
                                ×{c.tribute_val}
                              </span>
                            )}
                          </div>
                          <div className="text-[10px] font-semibold text-white truncate">
                            {lang === 'de' ? c.name_de : c.name_en}
                          </div>
                          <div className={`text-[9px] font-bold ${isOpp ? 'text-rose-300' : 'text-cyan-300'}`}>
                            {zoneTag(c.location, c.sequence, lang)}
                            {c.must_select ? (lang === 'de' ? ' • Pflicht' : ' • Required') : ''}
                          </div>
                        </button>
                      );
                    })}
                  </div>
                </div>
              ) : null;

            const dispMax = prompt.kind === 'sum' && !prompt.sum_exact ? sumSelectable.length : prompt.max ?? 1;

            return (
              <div className="space-y-3">
                <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-slate-300">
                  <span>
                    {lang === 'de' ? 'Ausgewählt' : 'Selected'}:{' '}
                    <strong className="text-gold">
                      {prompt.kind === 'tribute' ? tributeTotal : selected.length}
                    </strong>{' '}
                    / {minRequired === dispMax ? minRequired : `${minRequired}–${dispMax}`}
                  </span>
                  {prompt.kind === 'sum' && (
                    <span>
                      {lang === 'de' ? 'Stufen-Summe' : 'Level Sum'}:{' '}
                      <strong className={canConfirmCardSelect ? 'text-emerald-300' : 'text-cyanfx'}>
                        {currentSum} {prompt.sum_exact ? '=' : '≥'} {prompt.target_sum}
                      </strong>
                    </span>
                  )}
                </div>
                {renderGroup(
                  oppCards,
                  lang === 'de' ? `Gegnerische Karten (${oppLabel})` : `Opponent's Cards (${oppLabel})`,
                  true,
                )}
                {renderGroup(ownCards, lang === 'de' ? 'Deine eigenen Karten' : 'Your Own Cards', false)}
                <div className="flex justify-end gap-2 pt-1">
                  <button
                    disabled={!canConfirmCardSelect}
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
          {prompt.kind === 'unselect' && (() => {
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
                    {list.map((c) => (
                      <button
                        key={c.index}
                        onMouseEnter={() => c.code && onInspect(c.code)}
                        onClick={() => onSubmit({ index: c.index })}
                        className={`rounded-xl p-1.5 border text-left transition ${
                          c.selected
                            ? 'bg-emerald-950/60 border-emerald-400'
                            : isOpp
                              ? 'bg-rose-950/25 border-rose-700/60 hover:border-rose-400'
                              : 'bg-abyss border-borderline hover:border-cyanfx'
                        }`}
                      >
                        <div className="aspect-[59/86] rounded overflow-hidden bg-slate-900 mb-1">
                          {c.code ? (
                            <img
                              src={cardArtUrl(c.code, 'small')}
                              alt=""
                              loading="lazy"
                              decoding="async"
                              className="w-full h-full object-cover"
                            />
                          ) : (
                            <div className="w-full h-full bg-amber-950/60 flex items-center justify-center text-[10px] text-amber-300 font-bold">
                              SET
                            </div>
                          )}
                        </div>
                        <div className="text-[10px] font-semibold text-white truncate">
                          {lang === 'de' ? c.name_de : c.name_en}
                        </div>
                        <div className="text-[9px] text-slate-400">{zoneTag(c.location, c.sequence, lang)}</div>
                        {c.selected && (
                          <div className="text-[9px] text-emerald-300 font-bold">
                            {lang === 'de' ? '✓ Gewählt (Abwählen)' : '✓ Selected (Unselect)'}
                          </div>
                        )}
                      </button>
                    ))}
                  </div>
                </div>
              ) : null;

            return (
              <div className="space-y-3">
                {renderGroup(
                  oppCards,
                  lang === 'de' ? `Gegnerische Karten (${oppLabel})` : `Opponent's Cards (${oppLabel})`,
                  true,
                )}
                {renderGroup(ownCards, lang === 'de' ? 'Deine eigenen Karten' : 'Your Own Cards', false)}
                {prompt.finishable && (
                  <button
                    onClick={() => onSubmit({ finish: true })}
                    className="w-full py-2.5 rounded-xl bg-amber-500 hover:bg-amber-400 text-obsidian font-extrabold text-sm"
                  >
                    {lang === 'de' ? 'Auswahl abschließen' : 'Finish Selection'}{' '}
                    <kbd className="ml-1 px-1 rounded bg-obsidian/20 text-[10px]">Enter</kbd>
                  </button>
                )}
              </div>
            );
          })()}

          {/* PLACE (Full 32-bit Zone Picker: Own & Opponent MZ, EMZ, S/T, Field, Pendulum!) */}
          {prompt.kind === 'place' && (() => {
            const mask = prompt.place_mask || 0;
            const isOpen = (bit: number) => ((mask >>> bit) & 1) === 0;
            const isPicked = (p: number, loc: number, seq: number) =>
              selectedPlaces.some((x) => x[0] === p && x[1] === loc && x[2] === seq);

            const hasOppST = [0, 1, 2, 3, 4].some((s) => isOpen(24 + s)) || isOpen(29);
            const hasOppMZ = [0, 1, 2, 3, 4].some((s) => isOpen(16 + s));
            const hasEMZ = isOpen(5) || isOpen(6) || isOpen(21) || isOpen(22);
            const hasOwnField = isOpen(13);
            const hasOwnMZ = [0, 1, 2, 3, 4].some((s) => isOpen(s));
            const hasOwnST = [0, 1, 2, 3, 4].some((s) => isOpen(8 + s)) || isOpen(14) || isOpen(15);

            return (
              <div className="space-y-3">
                <p className="text-xs text-slate-300">
                  {lang === 'de'
                    ? `Wähle ${prompt.place_count || 1} leuchtende Spielfeldzone(n) (Ausgewählt: ${selectedPlaces.length}/${prompt.place_count || 1}) — Tasten 1–${Math.min(9, openPlaceSlots.length)} oder Enter:`
                    : `Select ${prompt.place_count || 1} glowing board zone(s) (Selected: ${selectedPlaces.length}/${prompt.place_count || 1}) — Keys 1–${Math.min(9, openPlaceSlots.length)} or Enter:`}
                </p>
                <div className="space-y-2 max-w-md mx-auto">
                  {hasOppST && (
                    <div className="space-y-1">
                      <div className="text-[10px] font-bold uppercase text-rose-300">
                        {lang === 'de' ? `${oppLabel} Zauber/Fallen` : `${oppLabel} S/T`}
                      </div>
                      <div className="grid grid-cols-5 gap-2">
                        {[4, 3, 2, 1, 0].map((seq) => (
                          <ZonePickBtn
                            key={`os-${seq}`}
                            label={`${oppLabel} S/T ${seq + 1}`}
                            hotkey={placeKeyMap.get(`1:${LOC.SZONE}:${seq}`)}
                            open={isOpen(24 + seq)}
                            picked={isPicked(1, LOC.SZONE, seq)}
                            onPick={() => togglePlace(1, LOC.SZONE, seq)}
                          />
                        ))}
                      </div>
                      {isOpen(29) && (
                        <ZonePickBtn
                          label={lang === 'de' ? `${oppLabel} Feldzauber` : `${oppLabel} Field`}
                          hotkey={placeKeyMap.get(`1:${LOC.SZONE}:5`)}
                          open={true}
                          picked={isPicked(1, LOC.SZONE, 5)}
                          onPick={() => togglePlace(1, LOC.SZONE, 5)}
                        />
                      )}
                    </div>
                  )}
                  {hasOppMZ && (
                    <div className="space-y-1">
                      <div className="text-[10px] font-bold uppercase text-rose-300">
                        {lang === 'de' ? `${oppLabel} Monsterzonen` : `${oppLabel} Monster Zones`}
                      </div>
                      <div className="grid grid-cols-5 gap-2">
                        {[4, 3, 2, 1, 0].map((seq) => (
                          <ZonePickBtn
                            key={`om-${seq}`}
                            label={`${oppLabel} MZ ${seq + 1}`}
                            hotkey={placeKeyMap.get(`1:${LOC.MZONE}:${seq}`)}
                            open={isOpen(16 + seq)}
                            picked={isPicked(1, LOC.MZONE, seq)}
                            onPick={() => togglePlace(1, LOC.MZONE, seq)}
                          />
                        ))}
                      </div>
                    </div>
                  )}
                  {hasEMZ && (
                    <div className="grid grid-cols-5 gap-2">
                      <div />
                      <ZonePickBtn
                        label="EMZ L"
                        hotkey={placeKeyMap.get(isOpen(5) ? `0:${LOC.MZONE}:5` : `1:${LOC.MZONE}:6`)}
                        open={isOpen(5) || isOpen(22)}
                        picked={isPicked(isOpen(5) ? 0 : 1, LOC.MZONE, isOpen(5) ? 5 : 6)}
                        onPick={() => togglePlace(isOpen(5) ? 0 : 1, LOC.MZONE, isOpen(5) ? 5 : 6)}
                      />
                      <div />
                      <ZonePickBtn
                        label="EMZ R"
                        hotkey={placeKeyMap.get(isOpen(6) ? `0:${LOC.MZONE}:6` : `1:${LOC.MZONE}:5`)}
                        open={isOpen(6) || isOpen(21)}
                        picked={isPicked(isOpen(6) ? 0 : 1, LOC.MZONE, isOpen(6) ? 6 : 5)}
                        onPick={() => togglePlace(isOpen(6) ? 0 : 1, LOC.MZONE, isOpen(6) ? 6 : 5)}
                      />
                      <div />
                    </div>
                  )}
                  {(hasOwnMZ || !hasOppMZ) && (
                    <div className="grid grid-cols-5 gap-2">
                      {[0, 1, 2, 3, 4].map((seq) => (
                        <ZonePickBtn
                          key={`m-${seq}`}
                          label={`MZ ${seq + 1}`}
                          hotkey={placeKeyMap.get(`0:${LOC.MZONE}:${seq}`)}
                          open={isOpen(seq)}
                          picked={isPicked(0, LOC.MZONE, seq)}
                          onPick={() => togglePlace(0, LOC.MZONE, seq)}
                        />
                      ))}
                    </div>
                  )}
                  {(hasOwnST || hasOwnField) && (
                    <div className="space-y-1.5">
                      {hasOwnField && (
                        <ZonePickBtn
                          label={lang === 'de' ? 'Feldzauberzone' : 'Field Spell Zone'}
                          hotkey={placeKeyMap.get(`0:${LOC.SZONE}:5`)}
                          open={true}
                          picked={isPicked(0, LOC.SZONE, 5)}
                          onPick={() => togglePlace(0, LOC.SZONE, 5)}
                        />
                      )}
                      {hasOwnST && (
                        <div className="grid grid-cols-5 gap-2">
                          {[0, 1, 2, 3, 4].map((seq) => (
                            <ZonePickBtn
                              key={`s-${seq}`}
                              label={`S/T ${seq + 1}`}
                              hotkey={placeKeyMap.get(`0:${LOC.SZONE}:${seq}`)}
                              open={isOpen(8 + seq)}
                              picked={isPicked(0, LOC.SZONE, seq)}
                              onPick={() => togglePlace(0, LOC.SZONE, seq)}
                            />
                          ))}
                        </div>
                      )}
                    </div>
                  )}
                </div>
              </div>
            );
          })()}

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

          {/* SORT (Interactive Chain / Deck-Top Reorder!) */}
          {prompt.kind === 'sort' && (() => {
            const cards = prompt.cards || [];
            const isChainSort = prompt.type === 21;
            const move = (pos: number, delta: number) => {
              const targetPos = pos + delta;
              if (targetPos < 0 || targetPos >= sortOrder.length) return;
              const next = [...sortOrder];
              [next[pos], next[targetPos]] = [next[targetPos], next[pos]];
              setSortOrder(next);
            };
            return (
              <div className="space-y-3">
                <p className="text-xs text-slate-300">
                  {isChainSort
                    ? lang === 'de'
                      ? 'Ordne die Kettenglieder mit ◀ ▶ (CL1 löst zuletzt auf, höheres CL zuerst):'
                      : 'Order the Chain Links using ◀ ▶ (CL1 resolves last, higher CL resolves first):'
                    : lang === 'de'
                      ? 'Ordne die Karten mit ◀ ▶ (Nr. 1 kommt ganz nach oben):'
                      : 'Order the cards using ◀ ▶ (#1 goes on top):'}
                </p>
                <div className="flex flex-wrap gap-2.5 justify-center">
                  {sortOrder.map((cardIdx, pos) => {
                    const c = cards[cardIdx];
                    if (!c) return null;
                    return (
                      <div
                        key={cardIdx}
                        className="w-24 rounded-xl bg-abyss border border-borderline p-1.5 flex flex-col items-center gap-1"
                      >
                        <span className="px-1.5 py-0.2 rounded bg-cyan-500/20 text-cyan-200 text-[10px] font-black">
                          {isChainSort ? `CL${pos + 1}` : `#${pos + 1}`}
                        </span>
                        <img
                          src={cardArtUrl(c.code, 'small')}
                          alt=""
                          loading="lazy"
                          decoding="async"
                          onClick={() => c.code && onInspect(c.code)}
                          className="w-full aspect-[59/86] object-cover rounded cursor-pointer"
                        />
                        <div className="text-[10px] truncate w-full text-center text-slate-200">
                          {lang === 'de' ? c.name_de : c.name_en}
                        </div>
                        <div className="flex gap-1 w-full">
                          <button
                            disabled={pos === 0}
                            onClick={() => move(pos, -1)}
                            className="flex-1 py-1 rounded bg-slate-800 hover:bg-slate-700 disabled:opacity-30 flex justify-center"
                          >
                            <ArrowLeft className="w-3 h-3" />
                          </button>
                          <button
                            disabled={pos === sortOrder.length - 1}
                            onClick={() => move(pos, 1)}
                            className="flex-1 py-1 rounded bg-slate-800 hover:bg-slate-700 disabled:opacity-30 flex justify-center"
                          >
                            <ArrowRight className="w-3 h-3" />
                          </button>
                        </div>
                      </div>
                    );
                  })}
                </div>
                <div className="flex justify-end gap-2">
                  <button
                    onClick={() => onSubmit({ order: sortOrder })}
                    className="px-5 py-2 rounded-xl bg-amber-500 hover:bg-amber-400 text-obsidian font-extrabold text-sm"
                  >
                    {lang === 'de' ? 'Reihenfolge bestätigen' : 'Confirm Order'}
                  </button>
                </div>
              </div>
            );
          })()}

          {/* COUNTER (Steppers + Exact Sum Validation!) */}
          {prompt.kind === 'counter' && (
            <div className="space-y-3">
              <div className="flex items-center justify-between text-xs text-slate-300">
                <span>{prompt.counter_name || (lang === 'de' ? 'Zählmarken' : 'Counters')}</span>
                <span>
                  {lang === 'de' ? 'Ausgewählt' : 'Selected'}:{' '}
                  <strong className={canConfirmCounter ? 'text-emerald-300' : 'text-gold'}>
                    {counterSum} / {prompt.counter_count || 0}
                  </strong>
                </span>
              </div>
              {(prompt.cards || []).map((c, i) => {
                const cur = counterDraft[i] || 0;
                const maxC = c.counters || 0;
                return (
                  <div key={i} className="flex items-center justify-between gap-2 p-2 rounded-xl bg-abyss border border-borderline">
                    <div className="flex items-center gap-2 min-w-0">
                      {c.code ? (
                        <img src={cardArtUrl(c.code, 'small')} alt="" className="w-8 h-11 rounded object-cover shrink-0" />
                      ) : null}
                      <div className="min-w-0">
                        <div className="text-xs font-bold text-white truncate">
                          {lang === 'de' ? c.name_de : c.name_en}
                        </div>
                        <div className="text-[10px] text-slate-400">
                          {zoneTag(c.location, c.sequence, lang)} • Max: {maxC}
                        </div>
                      </div>
                    </div>
                    <div className="flex items-center gap-1.5 shrink-0">
                      <button
                        disabled={cur <= 0}
                        onClick={() => {
                          const next = [...counterDraft];
                          next[i] = Math.max(0, cur - 1);
                          setCounterDraft(next);
                        }}
                        className="p-1.5 rounded-lg bg-slate-800 hover:bg-slate-700 disabled:opacity-35"
                      >
                        <Minus className="w-3.5 h-3.5" />
                      </button>
                      <span className="w-7 text-center font-mono font-bold text-sm text-gold">{cur}</span>
                      <button
                        disabled={cur >= maxC || counterSum >= (prompt.counter_count || 0)}
                        onClick={() => {
                          const next = [...counterDraft];
                          next[i] = Math.min(maxC, cur + 1);
                          setCounterDraft(next);
                        }}
                        className="p-1.5 rounded-lg bg-slate-800 hover:bg-slate-700 disabled:opacity-35"
                      >
                        <Plus className="w-3.5 h-3.5" />
                      </button>
                    </div>
                  </div>
                );
              })}
              <div className="flex justify-end">
                <button
                  disabled={!canConfirmCounter}
                  onClick={() => onSubmit({ counters: counterDraft })}
                  className="px-5 py-2 rounded-xl bg-amber-500 disabled:opacity-40 hover:bg-amber-400 text-obsidian font-extrabold text-sm"
                >
                  {t('confirm', lang)}
                </button>
              </div>
            </div>
          )}

          {/* ROCK PAPER SCISSORS (type === 132) */}
          {prompt.kind === 'rps' && (
            <div className="grid grid-cols-3 gap-3 py-2">
              {[
                { id: 1, icon: '✂️', de: 'Schere', en: 'Scissors' },
                { id: 2, icon: '🪨', de: 'Stein', en: 'Rock' },
                { id: 3, icon: '📄', de: 'Papier', en: 'Paper' },
              ].map((item) => (
                <button
                  key={item.id}
                  onClick={() => onSubmit({ index: item.id })}
                  className="py-4 px-3 rounded-xl bg-abyss hover:bg-cyan-950/60 border border-cyan-500/40 flex flex-col items-center gap-1.5 font-bold text-sm transition"
                >
                  <span className="text-2xl">{item.icon}</span>
                  <span>{lang === 'de' ? item.de : item.en}</span>
                </button>
              ))}
            </div>
          )}

          {/* ANNOUNCE (140=Race, 141=Attrib incl. DIVINE + Multi-Select, 142=Declarable Card Search, 143=Number) */}
          {prompt.kind === 'announce' && (() => {
            // 143: Number
            if (prompt.type === 143 && prompt.numbers && prompt.numbers.length > 0) {
              return (
                <div className="flex flex-wrap gap-2">
                  {prompt.numbers.map((n, idx) => (
                    <button
                      key={idx}
                      onClick={() => onSubmit({ index: idx })}
                      className="px-4 py-2 rounded-xl bg-abyss hover:bg-cyan-950/60 border border-cyan-500/40 font-bold text-sm"
                    >
                      {n}
                    </button>
                  ))}
                </div>
              );
            }

            // 142: Card Name (Mind Scan, Crossout Designator, Prohibition, Black Goat Laughs!)
            if (prompt.type === 142) {
              return (
                <div className="space-y-3">
                  <div className="relative">
                    <Search className="w-4 h-4 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2" />
                    <input
                      type="text"
                      autoFocus={typeof window !== 'undefined' && window.matchMedia('(pointer: fine)').matches}
                      value={cardQuery}
                      onChange={(e) => setCardQuery(e.target.value)}
                      placeholder={
                        lang === 'de'
                          ? 'Gültigen Kartennamen suchen (z. B. Aschenblüte, Dunkler Magier)...'
                          : 'Search legal card name (e.g. Ash Blossom, Dark Magician)...'
                      }
                      className="w-full pl-9 pr-3 py-2 rounded-xl bg-abyss border border-cyan-500/50 text-sm text-white placeholder:text-slate-500 focus:outline-none focus:border-gold"
                    />
                  </div>
                  <div className="grid grid-cols-3 sm:grid-cols-4 gap-2 max-h-64 overflow-y-auto pr-1">
                    {declarableCards.map((c) => (
                      <button
                        key={c.id}
                        onMouseEnter={() => onInspect(c.id)}
                        onClick={() => onSubmit({ announce: c.id })}
                        className="rounded-xl p-1.5 bg-abyss hover:bg-cyan-950/60 border border-borderline hover:border-gold text-left transition"
                      >
                        <img
                          src={cardArtUrl(c.id, 'small')}
                          alt=""
                          loading="lazy"
                          decoding="async"
                          className="w-full aspect-[59/86] object-cover rounded mb-1"
                        />
                        <div className="text-[10px] font-semibold text-white line-clamp-2 leading-tight">
                          {lang === 'de' ? c.name_de || c.name_en : c.name_en || c.name_de}
                        </div>
                      </button>
                    ))}
                    {!declarableLoading && declarableCards.length === 0 && (
                      <div className="col-span-full text-center text-xs text-slate-400 py-6">
                        {lang === 'de' ? 'Keine gültige Karte gefunden.' : 'No legal matching card found.'}
                      </div>
                    )}
                  </div>
                </div>
              );
            }

            // 141: Attribute (incl. DIVINE=64) or 140: Monster Race (all 26 types), with multi-pick when min > 1!
            const items = prompt.type === 140 ? RACES : ATTRIBUTES;
            const avail = prompt.announce_bit || 0;
            const need = prompt.min ?? 1;
            const countBits = (n: number) => {
              let c = 0;
              let x = n >>> 0;
              while (x) {
                c += x & 1;
                x >>>= 1;
              }
              return c;
            };
            const pickedCount = countBits(announceMask);

            return (
              <div className="space-y-3">
                {need > 1 && (
                  <div className="text-xs text-slate-300">
                    {lang === 'de' ? `Wähle genau ${need}:` : `Select exactly ${need}:`}{' '}
                    <strong className="text-gold">{pickedCount}/{need}</strong>
                  </div>
                )}
                <div className="flex flex-wrap gap-2">
                  {items.map((item) => {
                    if ((avail & item.bit) === 0) return null;
                    const isSel = (announceMask & item.bit) !== 0;
                    return (
                      <button
                        key={item.bit}
                        onClick={() => {
                          if (need <= 1) {
                            onSubmit({ announce: item.bit });
                          } else if (isSel) {
                            setAnnounceMask(announceMask & ~item.bit);
                          } else if (pickedCount < need) {
                            setAnnounceMask(announceMask | item.bit);
                          }
                        }}
                        className={`px-3.5 py-2 rounded-xl border font-bold text-xs transition ${
                          isSel
                            ? 'bg-emerald-950/70 border-emerald-400 text-emerald-200'
                            : 'bg-abyss hover:bg-cyan-950/60 border-cyan-500/40 text-slate-100'
                        }`}
                      >
                        {lang === 'de' ? item.de : item.en}
                      </button>
                    );
                  })}
                </div>
                {need > 1 && (
                  <div className="flex justify-end">
                    <button
                      disabled={pickedCount !== need}
                      onClick={() => onSubmit({ announce: announceMask })}
                      className="px-5 py-2 rounded-xl bg-amber-500 disabled:opacity-40 hover:bg-amber-400 text-obsidian font-extrabold text-sm"
                    >
                      {t('confirm', lang)}
                    </button>
                  </div>
                )}
              </div>
            );
          })()}
        </div>
      </div>
    </div>
  );
};

const ZonePickBtn: React.FC<{
  label: string;
  hotkey?: number;
  open: boolean;
  picked: boolean;
  onPick: () => void;
}> = ({ label, hotkey, open, picked, onPick }) => (
  <button
    disabled={!open && !picked}
    onClick={onPick}
    className={`relative h-12 px-2 w-full rounded-xl border text-[11px] font-bold transition flex items-center justify-center gap-1 ${
      picked
        ? 'bg-emerald-600/40 border-emerald-400 text-emerald-200 hover:bg-emerald-600/55'
        : open
          ? 'bg-cyan-500/20 border-cyanfx text-cyan-200 playable-glow hover:bg-cyan-500/35'
          : 'bg-slate-900/50 border-slate-800 text-slate-600 cursor-not-allowed'
    }`}
  >
    {open && hotkey !== undefined && (
      <kbd className="absolute top-1 left-1 px-1 rounded bg-obsidian/85 border border-cyan-400/50 text-[9px] font-mono text-gold leading-tight">
        {hotkey}
      </kbd>
    )}
    <span>
      {picked ? '✓ ' : ''}
      {label}
    </span>
  </button>
);
