import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Ban,
  BookOpen,
  Bot,
  Check,
  ChevronRight,
  Clock,
  Crosshair,
  Flag,
  Globe,
  Info,
  Layers,
  Loader2,
  Menu,
  Music,
  Pause,
  PinOff,
  Play,
  RotateCcw,
  ScrollText,
  Send,
  Settings,
  SkipForward,
  Sparkles,
  Swords,
  Trophy,
  Volume2,
  VolumeX,
  Wifi,
  WifiOff,
  X,
  Zap,
} from 'lucide-react';
import { askCoach } from '../api';
import { t } from '../i18n';
import { getCardRarity, isFoilEnabled, setFoilEnabled } from '../rarity';
import { duelAudio } from '../sound';
import {
  BoardState,
  cardArtUrl,
  CardView,
  Lang,
  LOC,
  POS,
  PromptCard,
  PvPRoomView,
  PvPTimerTick,
} from '../types';
import { CardInspector } from './CardInspector';
import { HumanActionPayload, isFieldTargetPrompt, PromptModal } from './PromptModal';

interface Props {
  state: BoardState;
  lang: Lang;
  beginnerHelp: boolean;
  shortcutsDisabled?: boolean;
  pvpRoom?: PvPRoomView | null;
  pvpTimer?: PvPTimerTick | null;
  onAction: (action: HumanActionPayload) => void;
  onUndo: () => void;
  onUpdateSettings: (patch: { speed?: string; paused?: boolean; chain_mode?: string }) => void;
  onStepBot: () => void;
  onSurrender: () => void;
  onRematch: () => void;
  onBackLobby: () => void;
  onOpenRules: () => void;
  onNavigateTab?: (tab: 'duel' | 'decks' | 'stats' | 'rules') => void;
  onToggleLang?: () => void;
}

interface CardActionOpt {
  label: string;
  cmd: string;
  index: number;
  accent: string;
  code?: number;
  copies?: number;
  effectText?: string;
}

export const DuelArena: React.FC<Props> = ({
  state,
  lang,
  beginnerHelp,
  shortcutsDisabled = false,
  pvpRoom = null,
  pvpTimer = null,
  onAction,
  onUndo,
  onUpdateSettings,
  onStepBot,
  onSurrender,
  onRematch,
  onBackLobby,
  onOpenRules,
  onNavigateTab,
  onToggleLang,
}) => {
  const isPvP = state.mode === 'pvp';
  const opponentLabel = isPvP
    ? state.opponent_name || (lang === 'de' ? 'Gegner' : 'Opponent')
    : 'Bot';
  const allowCoach = !isPvP || Boolean(pvpRoom?.allow_coach);
  const [inspectCard, setInspectCard] = useState<{ code: number; live?: CardView } | null>(null);
  const [inspectorHovered, setInspectorHovered] = useState(false);
  const [inspectorPinned, setInspectorPinned] = useState(false);
  const [hoverSide, setHoverSide] = useState<'left' | 'right'>('left');
  const [rightDrawerOpen, setRightDrawerOpen] = useState(false);
  const [navMenuOpen, setNavMenuOpen] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const headerBarRef = useRef<HTMLDivElement | null>(null);
  const hoverScrollRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!navMenuOpen && !settingsOpen) return;
    const onDocDown = (e: MouseEvent) => {
      if (headerBarRef.current && !headerBarRef.current.contains(e.target as Node)) {
        setNavMenuOpen(false);
        setSettingsOpen(false);
      }
    };
    document.addEventListener('mousedown', onDocDown);
    return () => {
      document.removeEventListener('mousedown', onDocDown);
    };
  }, [navMenuOpen, settingsOpen]);

  // Pass-through two-finger trackpad / mouse-wheel scrolling into the hover Card Details preview
  // so long cards can be scrolled effortlessly WITHOUT moving the mouse off the card or pinning!
  useEffect(() => {
    if (!inspectorHovered || inspectorPinned || !inspectCard) return;
    const onWheel = (e: WheelEvent) => {
      const el = hoverScrollRef.current;
      if (!el || el.scrollHeight <= el.clientHeight) return;
      if (Math.abs(e.deltaY) < Math.abs(e.deltaX)) return;
      el.scrollTop += e.deltaY;
      e.preventDefault();
    };
    window.addEventListener('wheel', onWheel, { passive: false });
    return () => window.removeEventListener('wheel', onWheel);
  }, [inspectorHovered, inspectorPinned, inspectCard]);

  const previewInspect = (
    code: number,
    live?: CardView,
    ev?: React.MouseEvent<HTMLElement>,
  ) => {
    if (!code) return;
    setInspectCard({ code, live });
    setInspectorHovered(true);
    if (ev && typeof window !== 'undefined') {
      // Automatically show hover preview on the OPPOSITE side of the card so it NEVER covers what you're hovering!
      const isOnLeftHalf = ev.clientX < window.innerWidth * 0.46;
      setHoverSide(isOnLeftHalf && !rightDrawerOpen ? 'right' : 'left');
    }
  };

  const hideHoverInspector = () => {
    setInspectorHovered(false);
  };

  const pinInspect = (code: number, live?: CardView) => {
    if (!code) return;
    setInspectCard({ code, live });
    if (typeof window !== 'undefined' && window.innerWidth < 1024) {
      setMobilePanel('inspector');
    } else {
      setInspectorPinned(true);
    }
  };

  const [actionMenu, setActionMenu] = useState<{
    title: string;
    code: number;
    disabled?: boolean;
    grid?: boolean;
    allCards?: CardView[];
    actions: CardActionOpt[];
  } | null>(null);
  const [pileModal, setPileModal] = useState<{ title: string; cards: CardView[] } | null>(null);
  const [coachHistory, setCoachHistory] = useState<
    { id: number; time: string; turn: number; q: string; a: string }[]
  >([]);
  const [coachInput, setCoachInput] = useState('');
  const [coachLoading, setCoachLoading] = useState(false);
  const [coachPendingQ, setCoachPendingQ] = useState('');
  const nextCoachIdRef = useRef(1);
  const [rightTab, setRightTab] = useState<'coach' | 'log'>(() => (allowCoach ? 'coach' : 'log'));
  const [mobilePanel, setMobilePanel] = useState<'none' | 'inspector' | 'log'>('none');

  useEffect(() => {
    if (!allowCoach && rightTab === 'coach') {
      setRightTab('log');
    }
  }, [allowCoach, rightTab]);
  const [fieldSelected, setFieldSelected] = useState<number[]>([]);
  const [sfxOn, setSfxOn] = useState(() => duelAudio.isSfxEnabled());
  const [musicOn, setMusicOn] = useState(() => duelAudio.isMusicEnabled());
  const [foilOn, setFoilOn] = useState(() => isFoilEnabled());

  // Visual FX state (floating LP deltas, attack slash, summon/effect/negate callout, board impact)
  const [lpDelta, setLpDelta] = useState<{ p0?: number; p1?: number; key: number }>({ key: 0 });
  const [fxBanner, setFxBanner] = useState<{
    key: number;
    kind: 'attack' | 'summon' | 'chain' | 'negate';
    text: string;
    cardCode?: number;
  } | null>(null);
  const [boardShake, setBoardShake] = useState(false);

  const prevLpRef = useRef<[number, number]>([state.players[0].lp, state.players[1].lp]);
  const prevLogIdRef = useRef<number>(
    state.recent_logs && state.recent_logs.length > 0
      ? state.recent_logs[state.recent_logs.length - 1].id
      : 0,
  );
  const prevWinnerRef = useRef<number | null | undefined>(state.winner);

  // React to LP changes & new duel events with crisp audio + visual FX!
  useEffect(() => {
    const [old0, old1] = prevLpRef.current;
    const cur0 = state.players[0].lp;
    const cur1 = state.players[1].lp;
    if (cur0 !== old0 || cur1 !== old1) {
      const d0 = cur0 - old0;
      const d1 = cur1 - old1;
      setLpDelta({ p0: d0 !== 0 ? d0 : undefined, p1: d1 !== 0 ? d1 : undefined, key: Date.now() });
      if (d0 < 0 || d1 < 0) {
        duelAudio.playDamage();
        setBoardShake(true);
        setTimeout(() => setBoardShake(false), 380);
      }
      prevLpRef.current = [cur0, cur1];
    }

    const logs = state.recent_logs || [];
    // After Practice Undo, ocgcore replays from log ID 1 — reset our watermark so SFX & FX banners keep firing!
    if (logs.length === 0) {
      prevLogIdRef.current = 0;
    } else if (logs[logs.length - 1].id < prevLogIdRef.current) {
      prevLogIdRef.current = logs[logs.length - 1].id;
    }
    const newLogs = logs.filter((l) => l.id > prevLogIdRef.current);
    if (newLogs.length > 0) {
      prevLogIdRef.current = newLogs[newLogs.length - 1].id;
      const negateEv = [...newLogs].reverse().find((l) => l.kind === 'negate');
      const attackEv = [...newLogs].reverse().find((l) => l.kind === 'attack');
      const summonEv = [...newLogs].reverse().find((l) => l.kind === 'summon');
      const chainEv = [...newLogs].reverse().find((l) => l.kind === 'chain');
      const drawEv = newLogs.find((l) => l.kind === 'move');

      if (negateEv) {
        duelAudio.playDamage();
        setFxBanner({
          key: negateEv.id,
          kind: 'negate',
          text: lang === 'de' ? negateEv.text_de : negateEv.text_en,
          cardCode: negateEv.card_code,
        });
      } else if (attackEv) {
        duelAudio.playAttack();
        setFxBanner({
          key: attackEv.id,
          kind: 'attack',
          text: lang === 'de' ? attackEv.text_de : attackEv.text_en,
          cardCode: attackEv.card_code,
        });
      } else if (summonEv) {
        const isSp = summonEv.text_en.includes('Special');
        duelAudio.playSummon(isSp);
        if (isSp) {
          setFxBanner({
            key: summonEv.id,
            kind: 'summon',
            text: lang === 'de' ? summonEv.text_de : summonEv.text_en,
            cardCode: summonEv.card_code,
          });
        }
      } else if (chainEv) {
        duelAudio.playChain(state.chain?.length || 1);
        setFxBanner({
          key: chainEv.id,
          kind: 'chain',
          text: lang === 'de' ? chainEv.text_de : chainEv.text_en,
          cardCode: chainEv.card_code,
        });
      } else if (drawEv) {
        duelAudio.playDraw();
      }
    }

    if (state.winner != null && prevWinnerRef.current == null) {
      duelAudio.playWin(state.winner === 0);
    }
    prevWinnerRef.current = state.winner;
  }, [state, lang]);

  // Clear transient visual FX banner after animation completes
  useEffect(() => {
    if (!fxBanner) return;
    const timer = window.setTimeout(() => setFxBanner(null), 1500);
    return () => clearTimeout(timer);
  }, [fxBanner]);

  useEffect(() => {
    if (!lpDelta.p0 && !lpDelta.p1) return;
    const timer = window.setTimeout(() => setLpDelta({ key: lpDelta.key }), 1300);
    return () => clearTimeout(timer);
  }, [lpDelta]);

  const prompt = state.prompt;
  const fieldTargetMode = isFieldTargetPrompt(prompt);

  useEffect(() => {
    setFieldSelected([]);
    setActionMenu(null);
  }, [prompt]);

  const triggerCoachRef = useRef<(q?: string) => void>(() => {});

  // Global keyboard controls for board, action menu, on-board targeting & quick shortcuts
  useEffect(() => {
    if (shortcutsDisabled) return;
    const onKey = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      const tag = target?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
      if (e.metaKey || e.ctrlKey || e.altKey) return;

      const k = e.key.toLowerCase();

      // 0. Header popovers open: Esc closes them first without leaking into prompts
      if (navMenuOpen || settingsOpen) {
        if (k === 'escape') {
          e.preventDefault();
          setNavMenuOpen(false);
          setSettingsOpen(false);
        }
        return;
      }

      // 1. Card Action Menu open (1..9 picks action, Enter picks 1st action, Esc closes)
      if (actionMenu) {
        if (k === 'escape' || k === 'n') {
          e.preventDefault();
          setActionMenu(null);
          return;
        }
        if (k === 'enter' && tag !== 'BUTTON' && actionMenu.actions[0]) {
          e.preventDefault();
          const a = actionMenu.actions[0];
          setActionMenu(null);
          onAction({ cmd: a.cmd, index: a.index });
          return;
        }
        if (k >= '1' && k <= '9') {
          const a = actionMenu.actions[Number(k) - 1];
          if (a) {
            e.preventDefault();
            setActionMenu(null);
            onAction({ cmd: a.cmd, index: a.index });
          }
        }
        return;
      }

      // 2. Pile modal open: Esc closes
      if (pileModal) {
        if (k === 'escape') {
          e.preventDefault();
          setPileModal(null);
        }
        return;
      }

      // 3. Direct on-board targeting mode: Enter confirms, Esc cancels (never silently triggers Undo!)
      if (fieldTargetMode && prompt) {
        const minReq = prompt.min ?? 1;
        const fieldTotal =
          prompt.kind === 'tribute'
            ? fieldSelected.reduce((acc, idx) => {
                const c = (prompt.cards || []).find((x) => x.index === idx);
                return acc + (c?.tribute_val || 1);
              }, 0)
            : fieldSelected.length;
        if (k === 'enter' && tag !== 'BUTTON' && fieldTotal >= minReq) {
          e.preventDefault();
          onAction({ indices: fieldSelected });
          setFieldSelected([]);
          return;
        }
        if (k === 'escape' || k === 'n') {
          e.preventDefault();
          if (prompt.cancelable) {
            onAction({ cancel: true });
            setFieldSelected([]);
          }
          return;
        }
        return;
      }

      // Skip board shortcuts while a blocking PromptModal is active (PromptModal handles its own keys)
      const modalActive =
        prompt &&
        prompt.player === 0 &&
        prompt.kind !== 'idle' &&
        prompt.kind !== 'battle' &&
        !(prompt.kind === 'chain' && (!prompt.activates || prompt.activates.length === 0));
      if (modalActive) return;

      // 4. Board & Match shortcuts
      if (k === 'b' && prompt?.player === 0 && prompt.kind === 'idle' && prompt.can_to_bp) {
        e.preventDefault();
        onAction({ cmd: 'to_bp' });
      } else if (k === 'm' && prompt?.player === 0 && prompt.kind === 'battle' && prompt.can_to_m2) {
        e.preventDefault();
        onAction({ cmd: 'to_m2' });
      } else if (
        k === 'e' &&
        prompt?.player === 0 &&
        (prompt.kind === 'idle' || prompt.kind === 'battle') &&
        prompt.can_to_ep
      ) {
        e.preventDefault();
        onAction({ cmd: 'to_ep' });
      } else if ((k === 'z' || k === 'u') && state.can_undo && !isPvP) {
        e.preventDefault();
        onUndo();
      } else if (k === ' ' && tag !== 'BUTTON' && !isPvP) {
        e.preventDefault();
        if (state.paused) {
          if (state.turn_player === 1) onStepBot();
          else onUpdateSettings({ paused: false });
        } else {
          onUpdateSettings({ paused: true });
        }
      } else if (k === 'r') {
        e.preventDefault();
        onOpenRules();
      } else if (k === 'i') {
        e.preventDefault();
        setInspectorPinned((v) => !v);
      } else if (k === 'l') {
        e.preventDefault();
        setRightTab('log');
        setRightDrawerOpen((v) => (rightTab === 'log' ? !v : true));
      } else if (k === 'c' && allowCoach) {
        e.preventDefault();
        setRightTab('coach');
        setRightDrawerOpen(true);
        if (!coachLoading) {
          triggerCoachRef.current(
            lang === 'de'
              ? 'Was ist mein bester nächster Zug? Sag mir genau, welche Karte und welchen Button ich klicken soll.'
              : 'What is my best next move? Tell me the exact card and button to click.',
          );
        }
      }
    };

    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [
    shortcutsDisabled,
    navMenuOpen,
    settingsOpen,
    actionMenu,
    pileModal,
    fieldTargetMode,
    fieldSelected,
    prompt,
    state.can_undo,
    state.paused,
    state.turn_player,
    coachLoading,
    allowCoach,
    rightTab,
    isPvP,
    lang,
    onAction,
    onUndo,
    onStepBot,
    onUpdateSettings,
    onOpenRules,
  ]);

  const targetByKey = useMemo(() => {
    const map = new Map<string, PromptCard>();
    if (!fieldTargetMode || !prompt?.cards) return map;
    for (const c of prompt.cards) {
      map.set(`${c.controller}:${c.location}:${c.sequence}`, c);
    }
    return map;
  }, [fieldTargetMode, prompt]);

  const isMyPrompt = prompt && prompt.player === 0;
  const isMyIdle = isMyPrompt && prompt.kind === 'idle';
  const isMyBattle = isMyPrompt && prompt.kind === 'battle';

  // Map every playable card location+sequence -> available actions
  const actionsByKey = useMemo(() => {
    const map = new Map<string, CardActionOpt[]>();
    if (!prompt || prompt.player !== 0) return map;

    const push = (pc: PromptCard, cmd: string, label: string, accent: string) => {
      const key = `${pc.controller}:${pc.location}:${pc.sequence}`;
      const list = map.get(key) || [];
      list.push({ cmd, index: pc.index, label, accent });
      map.set(key, list);
    };

    if (prompt.kind === 'idle') {
      (prompt.summons || []).forEach((c) => push(c, 'summon', t('summon', lang), 'bg-amber-500 text-obsidian'));
      (prompt.spsummons || []).forEach((c) =>
        push(
          c,
          'spsummon',
          c.location === LOC.SZONE
            ? lang === 'de'
              ? 'Pendelbeschwören'
              : 'Pendulum Summon'
            : t('spsummon', lang),
          'bg-cyan-400 text-obsidian',
        ),
      );
      (prompt.activates || []).forEach((c) =>
        push(
          c,
          'activate',
          c.effect_text ? `${t('activate', lang)}: ${c.effect_text}` : t('activate', lang),
          'bg-emerald-400 text-obsidian',
        ),
      );
      (prompt.msets || []).forEach((c) => push(c, 'mset', t('mset', lang), 'bg-slate-700 text-white'));
      (prompt.ssets || []).forEach((c) => push(c, 'sset', t('sset', lang), 'bg-slate-700 text-white'));
      (prompt.repos || []).forEach((c) => push(c, 'reposition', t('reposition', lang), 'bg-sky-500 text-obsidian'));
    } else if (prompt.kind === 'battle') {
      const oppHasMonsters = state.players[1].mzone.some((m) => m !== null);
      (prompt.attacks || []).forEach((c) =>
        push(
          c,
          'attack',
          c.direct_atk && !oppHasMonsters
            ? t('directAttack', lang)
            : c.direct_atk
              ? `${t('attack', lang)} / ${t('directAttack', lang)}`
              : t('attack', lang),
          'bg-rose-500 text-white',
        ),
      );
      (prompt.activates || []).forEach((c) =>
        push(
          c,
          'activate',
          c.effect_text ? `${t('activate', lang)}: ${c.effect_text}` : t('activate', lang),
          'bg-emerald-400 text-obsidian',
        ),
      );
    }
    return map;
  }, [prompt, lang, state.players]);

  // Extra deck, GY, Banished, and Deck pile actions (active in BOTH idle AND battle!)
  const extraDeckActions = useMemo(() => {
    const out: { card: PromptCard; cmd: string; label: string }[] = [];
    if (!prompt || prompt.player !== 0) return out;
    (prompt.spsummons || [])
      .filter((c) => c.location === LOC.EXTRA)
      .forEach((c) => out.push({ card: c, cmd: 'spsummon', label: t('spsummon', lang) }));
    (prompt.activates || [])
      .filter((c) => c.location === LOC.EXTRA)
      .forEach((c) => out.push({ card: c, cmd: 'activate', label: t('activate', lang) }));
    return out;
  }, [prompt, lang]);

  const gyActions = useMemo(() => {
    const out: { card: PromptCard; cmd: string; label: string }[] = [];
    if (!prompt || prompt.player !== 0) return out;
    (prompt.activates || [])
      .filter((c) => c.location === LOC.GRAVE)
      .forEach((c) => out.push({ card: c, cmd: 'activate', label: t('activate', lang) }));
    (prompt.spsummons || [])
      .filter((c) => c.location === LOC.GRAVE)
      .forEach((c) => out.push({ card: c, cmd: 'spsummon', label: t('spsummon', lang) }));
    return out;
  }, [prompt, lang]);

  const banishedActions = useMemo(() => {
    const out: { card: PromptCard; cmd: string; label: string }[] = [];
    if (!prompt || prompt.player !== 0) return out;
    (prompt.activates || [])
      .filter((c) => c.location === LOC.REMOVED)
      .forEach((c) => out.push({ card: c, cmd: 'activate', label: t('activate', lang) }));
    (prompt.spsummons || [])
      .filter((c) => c.location === LOC.REMOVED)
      .forEach((c) => out.push({ card: c, cmd: 'spsummon', label: t('spsummon', lang) }));
    return out;
  }, [prompt, lang]);

  const deckActions = useMemo(() => {
    const out: { card: PromptCard; cmd: string; label: string }[] = [];
    if (!prompt || prompt.player !== 0) return out;
    (prompt.activates || [])
      .filter((c) => c.location === LOC.DECK)
      .forEach((c) => out.push({ card: c, cmd: 'activate', label: t('activate', lang) }));
    (prompt.spsummons || [])
      .filter((c) => c.location === LOC.DECK)
      .forEach((c) => out.push({ card: c, cmd: 'spsummon', label: t('spsummon', lang) }));
    return out;
  }, [prompt, lang]);

  const openPileActions = (
    title: string,
    pileActions: { card: PromptCard; cmd: string; label: string }[],
    allCards: CardView[],
    accent: string,
  ) => {
    // Deduplicate identical card copies + cmd + effect so 3x Utopia shows cleanly as 1 card with ×3 badge!
    const grouped: CardActionOpt[] = [];
    const seen = new Map<string, CardActionOpt>();
    for (const a of pileActions) {
      const key = `${a.card.code}:${a.cmd}:${a.card.effect_text || ''}`;
      const existing = seen.get(key);
      if (existing) {
        existing.copies = (existing.copies || 1) + 1;
      } else {
        const opt: CardActionOpt = {
          cmd: a.cmd,
          index: a.card.index,
          label: `${lang === 'de' ? a.card.name_de : a.card.name_en}`,
          accent,
          code: a.card.code,
          copies: 1,
          effectText: a.card.effect_text || undefined,
        };
        seen.set(key, opt);
        grouped.push(opt);
      }
    }
    setActionMenu({
      title,
      code: pileActions[0]?.card.code || 0,
      grid: true,
      allCards,
      actions: grouped,
    });
  };
  const handleCardClick = (cv: CardView) => {
    // Prevent stray mobile virtual keyboard popups when tapping board/hand cards
    if (document.activeElement instanceof HTMLElement && document.activeElement.tagName === 'INPUT') {
      document.activeElement.blur();
    }
    if (!cv.hidden && cv.code) {
      setInspectCard({ code: cv.code, live: cv });
    }
    const key = `${cv.controller}:${cv.location}:${cv.sequence}`;

    // Direct on-board targeting mode (e.g. MST, Book of Moon, Tribute): click glowing targets right on the field!
    if (fieldTargetMode && prompt) {
      const target = targetByKey.get(key);
      if (!target) return;
      const min = prompt.min ?? 1;
      const max = prompt.max ?? 1;
      if (fieldSelected.includes(target.index)) {
        const curTotal =
          prompt.kind === 'tribute'
            ? fieldSelected.reduce((acc, idx) => {
                const c = (prompt.cards || []).find((x) => x.index === idx);
                return acc + (c?.tribute_val || 1);
              }, 0)
            : fieldSelected.length;
        if (curTotal >= min && max === 1) {
          onAction({ indices: fieldSelected });
          setFieldSelected([]);
          return;
        }
        setFieldSelected(fieldSelected.filter((x) => x !== target.index));
      } else if (fieldSelected.length < max) {
        setFieldSelected([...fieldSelected, target.index]);
      } else if (max === 1) {
        setFieldSelected([target.index]);
      }
      return;
    }

    const acts = actionsByKey.get(key);
    if (acts && acts.length > 0) {
      setActionMenu({
        title: (lang === 'de' ? cv.name_de : cv.name_en) || 'Card',
        code: cv.code,
        disabled: Boolean(cv.disabled),
        actions: acts,
      });
    } else if (!cv.hidden && cv.code) {
      pinInspect(cv.code, cv);
    }
  };

  const triggerCoach = async (customQuestion = '') => {
    const q = customQuestion.trim();
    const label =
      q || (lang === 'de' ? 'Was soll ich jetzt tun?' : 'What should I do right now?');
    setRightTab('coach');
    setRightDrawerOpen(true);
    setCoachPendingQ(label);
    setCoachLoading(true);
    const nowTime = new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
    try {
      const res = await askCoach(lang, state, q);
      const answer =
        (res.advice || '').trim() ||
        (lang === 'de'
          ? 'Der Coach konnte gerade keine Antwort generieren — bitte nochmal klicken.'
          : 'Coach returned an empty response — please click again.');
      const id = nextCoachIdRef.current++;
      setCoachHistory((prev) =>
        [{ id, time: nowTime, turn: state.turn, q: label, a: answer }, ...prev].slice(0, 15),
      );
      setCoachInput('');
    } catch (e: unknown) {
      const errTxt = e instanceof Error ? e.message : String(e);
      const id = nextCoachIdRef.current++;
      setCoachHistory((prev) => [
        {
          id,
          time: nowTime,
          turn: state.turn,
          q: label,
          a:
            lang === 'de'
              ? `KI-Coach Fehler: ${errTxt}`
              : `AI Coach error: ${errTxt}`,
        },
        ...prev,
      ]);
    } finally {
      setCoachLoading(false);
      setCoachPendingQ('');
    }
  };

  const rawP0 = state.players[0];
  const rawP1 = state.players[1];
  const p0 = {
    ...rawP0,
    hand: rawP0.hand || [],
    mzone: rawP0.mzone || [],
    szone: rawP0.szone || [],
    grave: rawP0.grave || [],
    banished: rawP0.banished || [],
    extra: rawP0.extra || [],
    active_hints: rawP0.active_hints || [],
  };
  const p1 = {
    ...rawP1,
    hand: rawP1.hand || [],
    mzone: rawP1.mzone || [],
    szone: rawP1.szone || [],
    grave: rawP1.grave || [],
    banished: rawP1.banished || [],
    extra: rawP1.extra || [],
    active_hints: rawP1.active_hints || [],
  };
  const phaseDefs: { key: string; de: string; en: string; tipDE: string; tipEN: string }[] = [
    {
      key: 'DP',
      de: 'Ziehen',
      en: 'Draw',
      tipDE: 'Draw Phase (DP): Du ziehst zu Beginn deines Zugs 1 Karte vom Deck.',
      tipEN: 'Draw Phase (DP): Draw 1 card from your Deck at the start of your turn.',
    },
    {
      key: 'SP',
      de: 'Standby',
      en: 'Standby',
      tipDE: 'Standby Phase (SP): Vorbereitungsphase — hier lösen spezielle Effekte & Wartungskosten aus.',
      tipEN: 'Standby Phase (SP): Preparation phase where standby effects and maintenance costs resolve.',
    },
    {
      key: 'MP1',
      de: 'Main 1',
      en: 'Main 1',
      tipDE: 'Main Phase 1 (MP1): Monster beschwören, Zauber/Fallen aktivieren oder verdeckt setzen.',
      tipEN: 'Main Phase 1 (MP1): Summon monsters, activate Spells, or Set Spells/Traps.',
    },
    {
      key: 'BP',
      de: 'Kampf',
      en: 'Battle',
      tipDE: 'Battle Phase (BP): Mit deinen Angriffsmonstern gegnerische Monster oder direkt die LP angreifen.',
      tipEN: 'Battle Phase (BP): Attack opponent monsters or attack directly with your Attack-Position monsters.',
    },
    {
      key: 'MP2',
      de: 'Main 2',
      en: 'Main 2',
      tipDE: 'Main Phase 2 (MP2): Nach dem Kampf weitere Monster beschwören oder Fallen für den Gegnerzug setzen.',
      tipEN: 'Main Phase 2 (MP2): Summon additional monsters or Set Traps after combat.',
    },
    {
      key: 'EP',
      de: 'Ende',
      en: 'End',
      tipDE: 'End Phase (EP): Zug beenden — Effekte „bis zum Ende dieses Spielzugs“ laufen aus.',
      tipEN: 'End Phase (EP): End your turn — "until the end of this turn" effects expire.',
    },
  ];
  const currentPhaseLabel =
    phaseDefs.find((p) => p.key === state.phase_name)?.[lang === 'de' ? 'de' : 'en'] || state.phase_name;

  const activeChainKeys = useMemo(() => {
    const s = new Set<string>();
    for (const cl of state.chain || []) {
      s.add(`${cl.controller}:${cl.location}:${cl.sequence}`);
    }
    return s;
  }, [state.chain]);

  const renderSlot = (
    cv: CardView | null,
    label: string,
    isOpp: boolean,
    isMonster = true,
  ) => {
    if (!cv) {
      return (
        <div className="h-full max-h-full aspect-[59/86] max-w-full mx-auto rounded-lg border border-borderline/65 bg-slate-900/40 shadow-inner flex items-center justify-center text-[10px] font-semibold text-slate-600 select-none">
          {label}
        </div>
      );
    }
    const key = `${cv.controller}:${cv.location}:${cv.sequence}`;
    const playable = !fieldTargetMode && (actionsByKey.get(key)?.length || 0) > 0;
    const targetCard = fieldTargetMode ? targetByKey.get(key) : undefined;
    const isTargeted = targetCard !== undefined && fieldSelected.includes(targetCard.index);
    const isChaining = activeChainKeys.has(key);
    const isDef = isMonster && (cv.position & POS.DEFENSE) !== 0;
    const isFaceDown = cv.hidden || (cv.position & POS.FACEDOWN) !== 0;
    const isDisabled = Boolean(cv.disabled && !isFaceDown);

    return (
      <button
        onMouseEnter={(e) => !cv.hidden && cv.code && previewInspect(cv.code, cv, e)}
        onMouseLeave={hideHoverInspector}
        onContextMenu={(e) => {
          if (!cv.hidden && cv.code) {
            e.preventDefault();
            pinInspect(cv.code, cv);
          }
        }}
        onClick={() => handleCardClick(cv)}
        className={`relative h-full max-h-full aspect-[59/86] max-w-full mx-auto rounded-lg transition flex items-center justify-center ${
          isTargeted
            ? 'ring-2 ring-emerald-400 shadow-[0_0_20px_rgba(52,211,153,0.9)] z-20 scale-105'
            : isChaining
              ? 'ring-2 ring-gold shadow-[0_0_24px_rgba(251,191,36,0.95)] z-20'
              : targetCard
                ? isOpp
                  ? 'ring-2 ring-rose-500 shadow-[0_0_20px_rgba(244,63,94,0.9)] z-10 animate-pulse'
                  : 'ring-2 ring-cyan-400 shadow-[0_0_18px_rgba(56,189,248,0.85)] z-10 animate-pulse'
                : isDisabled
                  ? 'ring-2 ring-rose-500/80 shadow-[0_0_14px_rgba(244,63,94,0.45)] z-10'
                  : playable && beginnerHelp
                    ? 'playable-glow z-10'
                    : fieldTargetMode
                      ? 'opacity-45'
                      : ''
        }`}
      >
        <div
          className={`w-full h-full rounded-lg overflow-hidden border transition relative ${
            isTargeted
              ? 'border-emerald-400'
              : isChaining
                ? 'border-gold'
                : targetCard
                  ? isOpp
                    ? 'border-rose-400'
                    : 'border-cyanfx'
                  : isDisabled
                    ? 'border-rose-500'
                    : playable
                      ? 'border-cyanfx'
                      : isOpp
                        ? 'border-rose-900/70'
                        : 'border-slate-600/80'
          } ${isDef ? 'rotate-90 scale-[0.72]' : ''} bg-slate-900`}
        >
          {isFaceDown ? (
            !isOpp && cv.code > 0 ? (
              <>
                <img
                  src={cardArtUrl(cv.code, 'small')}
                  alt=""
                  className="w-full h-full object-cover opacity-45 grayscale-[30%]"
                />
                <div className="absolute inset-0 bg-amber-950/35 flex items-center justify-center">
                  <span className="px-1 py-0.5 rounded bg-obsidian/90 border border-amber-500/60 text-[8px] font-black text-amber-300 tracking-wider">
                    SET
                  </span>
                </div>
              </>
            ) : (
              <div className="w-full h-full bg-gradient-to-br from-amber-950 via-stone-900 to-slate-950 flex items-center justify-center text-[9px] font-black text-amber-500/80 border border-amber-800/40">
                SET
              </div>
            )
          ) : (
            <>
              <img
                src={cardArtUrl(cv.code, 'small')}
                alt=""
                className={`w-full h-full object-cover ${isDisabled ? 'brightness-75 saturate-50' : ''}`}
              />
              {foilOn && cv.code > 0 && !isDisabled && (
                <span className={`foil-overlay foil-mini ${getCardRarity(cv.code, cv.type || 0).foilClass}`} />
              )}
              {isDisabled && (
                <div
                  className="absolute inset-0 bg-rose-950/45 flex flex-col items-center justify-center pointer-events-none"
                  title={lang === 'de' ? 'Effekte annulliert!' : 'Effects negated!'}
                >
                  <Ban className="w-6 h-6 sm:w-7 sm:h-7 text-rose-400 drop-shadow-[0_0_8px_rgba(244,63,94,0.95)] stroke-[2.5]" />
                </div>
              )}
            </>
          )}
        </div>
        {isDisabled && (
          <span
            className="absolute -top-1.5 left-1/2 -translate-x-1/2 px-1 py-0.2 rounded bg-rose-600 border border-rose-300 text-white text-[7px] sm:text-[8px] font-black tracking-wide whitespace-nowrap shadow z-20 pointer-events-none"
            title={lang === 'de' ? 'Effekte dieser Karte sind annulliert' : 'This card’s effects are negated'}
          >
            {lang === 'de' ? 'ANNULLIERT' : 'NEGATED'}
          </span>
        )}
        {isTargeted && (
          <span className="absolute -top-1.5 -right-1.5 w-5 h-5 rounded-full bg-emerald-500 text-obsidian flex items-center justify-center shadow">
            <Check className="w-3.5 h-3.5 stroke-[3]" />
          </span>
        )}
        {targetCard && !isTargeted && (
          <span
            className={`absolute -top-1.5 left-1/2 -translate-x-1/2 px-1 rounded text-[8px] font-black whitespace-nowrap shadow ${
              isOpp ? 'bg-rose-600 text-white' : 'bg-cyan-600 text-obsidian'
            }`}
          >
            {isOpp ? (lang === 'de' ? 'ZIEL' : 'TARGET') : lang === 'de' ? 'EIGEN' : 'OWN'}
          </span>
        )}
        {isMonster && !isFaceDown && (
          <div className="absolute -bottom-1 inset-x-0 flex justify-center pointer-events-none">
            <span className="px-1 rounded bg-obsidian/95 border border-borderline text-[8px] sm:text-[9px] font-mono font-bold leading-tight whitespace-nowrap shadow">
              <span className="text-rose-300">{cv.attack}</span>
              {cv.link ? (
                <span className="text-blue-300 ml-0.5">L{cv.link}</span>
              ) : (
                <span className="text-sky-300">/{cv.defense}</span>
              )}
            </span>
          </div>
        )}
        {cv.overlays && cv.overlays.length > 0 && (
          <span className="absolute -top-1 -left-1 px-1 rounded-full bg-amber-500 text-obsidian text-[8px] font-black">
            ×{cv.overlays.length}
          </span>
        )}
      </button>
    );
  };

  triggerCoachRef.current = triggerCoach;

  const fieldTargetMin = prompt?.min ?? 1;
  const fieldTargetMax = prompt?.max ?? 1;
  const fieldTargetTotal =
    prompt?.kind === 'tribute'
      ? fieldSelected.reduce((acc, idx) => {
          const c = (prompt.cards || []).find((x) => x.index === idx);
          return acc + (c?.tribute_val || 1);
        }, 0)
      : fieldSelected.length;

  const turnTimerTotal = pvpTimer?.turn_timer_sec ?? state.turn_timer_sec ?? 0;
  const activeTimerSec =
    turnTimerTotal > 0
      ? pvpTimer
        ? pvpTimer.active_player === 0
          ? pvpTimer.my_remaining_sec
          : pvpTimer.opponent_remaining_sec
        : state.turn_remaining_sec ?? turnTimerTotal
      : 0;
  const timerActiveIsMe = pvpTimer ? pvpTimer.active_player === 0 : !state.waiting_for_opponent;
  const formatClock = (sec: number) => {
    const s = Math.max(0, Math.floor(sec));
    const m = Math.floor(s / 60);
    const r = s % 60;
    return `${m}:${r < 10 ? '0' : ''}${r}`;
  };

  return (
    <div className="flex-1 min-h-0 flex flex-col overflow-hidden bg-obsidian">
      {/* Single Clean Unified 42px Duel Header (replaces stacked global nav + 17-button toolbar!) */}
      <div
        ref={headerBarRef}
        className="safe-top landscape-compact-header relative z-30 h-11 px-2.5 sm:px-4 bg-abyss/95 border-b border-borderline flex items-center justify-between gap-2 text-xs backdrop-blur"
      >
        {/* Left: Compact Navigation Menu + Turn Status Pill */}
        <div className="flex items-center gap-2 min-w-0">
          <div className="relative">
            <button
              type="button"
              onClick={() => {
                setNavMenuOpen((v) => !v);
                setSettingsOpen(false);
              }}
              className={`h-7 px-2 rounded-lg border flex items-center gap-1.5 transition ${
                navMenuOpen
                  ? 'bg-panel border-gold/60 text-gold'
                  : 'bg-panel/70 border-borderline text-slate-300 hover:text-white hover:bg-slate-800'
              }`}
              title={lang === 'de' ? 'Menü (Deck-Builder, Statistik, Regelbuch)' : 'Menu (Deck Builder, Stats, Rulebook)'}
            >
              <Menu className="w-3.5 h-3.5" />
              <img src="/icon.svg" alt="" className="w-4 h-4 shrink-0 hidden sm:block" />
            </button>

            {navMenuOpen && (
              <div className="absolute left-0 top-full mt-1.5 w-52 rounded-xl bg-panel/98 border border-borderline shadow-2xl p-1.5 z-50 backdrop-blur-md">
                <div className="px-2.5 py-1 text-[10px] font-bold uppercase tracking-wider text-slate-400">
                  YGO-DUEL
                </div>
                {onNavigateTab && (
                  <>
                    <button
                      type="button"
                      onClick={() => {
                        setNavMenuOpen(false);
                        onNavigateTab('decks');
                      }}
                      className="w-full px-2.5 py-1.5 rounded-lg text-left text-xs font-semibold text-slate-200 hover:bg-slate-800 flex items-center gap-2"
                    >
                      <Layers className="w-3.5 h-3.5 text-cyanfx" />
                      {t('navDecks', lang)}
                    </button>
                    <button
                      type="button"
                      onClick={() => {
                        setNavMenuOpen(false);
                        onNavigateTab('stats');
                      }}
                      className="w-full px-2.5 py-1.5 rounded-lg text-left text-xs font-semibold text-slate-200 hover:bg-slate-800 flex items-center gap-2"
                    >
                      <Trophy className="w-3.5 h-3.5 text-gold" />
                      {lang === 'de' ? 'Statistik' : 'Stats'}
                    </button>
                  </>
                )}
                <button
                  type="button"
                  onClick={() => {
                    setNavMenuOpen(false);
                    onOpenRules();
                  }}
                  className="w-full px-2.5 py-1.5 rounded-lg text-left text-xs font-semibold text-slate-200 hover:bg-slate-800 flex items-center gap-2"
                >
                  <BookOpen className="w-3.5 h-3.5 text-gold" />
                  {t('navRules', lang)}
                </button>
                <div className="my-1 border-t border-borderline/70" />
                <button
                  type="button"
                  onClick={() => {
                    setNavMenuOpen(false);
                    const ok =
                      state.winner != null ||
                      window.confirm(
                        lang === 'de'
                          ? 'Laufendes Duell verlassen und zur Lobby zurückkehren?'
                          : 'Leave the active duel and return to the Lobby?',
                      );
                    if (ok) onBackLobby();
                  }}
                  className="w-full px-2.5 py-1.5 rounded-lg text-left text-xs font-semibold text-rose-300 hover:bg-rose-950/60 flex items-center gap-2"
                >
                  <Flag className="w-3.5 h-3.5" />
                  {lang === 'de' ? 'Duell verlassen (Lobby)' : 'Leave Duel (Lobby)'}
                </button>
              </div>
            )}
          </div>

          <div className="inline-flex items-center rounded-lg bg-panel/80 border border-borderline/80 overflow-hidden shrink-0">
            <span className="px-2 py-1 font-bold text-gold">
              {t('turn', lang)} {state.turn}
            </span>
            <span
              className={`px-2 py-1 font-bold border-l border-borderline/70 ${
                state.turn_player === 0 ? 'bg-cyan-500/15 text-cyan-300' : 'bg-rose-500/15 text-rose-300'
              }`}
            >
              {state.turn_player === 0
                ? t('yourTurn', lang)
                : isPvP
                  ? lang === 'de'
                    ? `${opponentLabel}s Zug`
                    : `${opponentLabel}'s Turn`
                  : t('botTurn', lang)}
            </span>
          </div>

          {isPvP && (
            <span
              className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-md border text-[10px] font-bold ${
                state.opponent_connected === false
                  ? 'bg-amber-950/70 border-amber-500/60 text-amber-300'
                  : 'bg-emerald-950/50 border-emerald-500/40 text-emerald-300'
              }`}
            >
              {state.opponent_connected === false ? (
                <>
                  <WifiOff className="w-3 h-3" /> {lang === 'de' ? 'Getrennt…' : 'Offline…'}
                </>
              ) : (
                <>
                  <Wifi className="w-3 h-3" /> PvP
                </>
              )}
            </span>
          )}
          {isPvP && pvpRoom?.match_format === 'bo3' && (
            <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md border border-gold/50 bg-amber-950/60 text-gold font-mono font-black text-[10px]">
              Bo3 · {pvpRoom.series_wins?.[0] ?? 0}:{pvpRoom.series_wins?.[1] ?? 0}
            </span>
          )}
          {isPvP && turnTimerTotal > 0 && (
            <span
              className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-md border font-mono font-bold text-[11px] ${
                activeTimerSec <= 15
                  ? 'bg-rose-950 border-rose-400 text-rose-200 animate-pulse'
                  : activeTimerSec <= 30
                    ? 'bg-amber-950 border-gold text-gold'
                    : timerActiveIsMe
                      ? 'bg-cyan-950/60 border-cyan-500/50 text-cyan-200'
                      : 'bg-panel border-borderline text-slate-300'
              }`}
            >
              <Clock className="w-3 h-3" />
              {formatClock(activeTimerSec)}
            </span>
          )}
        </div>

        {/* Center: Clean Borderless Phase Progress Stepper with Instant Beginner Tooltips */}
        <div className="hidden lg:flex items-center gap-0.5 px-2 py-0.5 rounded-full bg-panel/45 border border-borderline/50">
          {phaseDefs.map((ph, idx) => (
            <React.Fragment key={ph.key}>
              {idx > 0 && <ChevronRight className="w-3 h-3 text-slate-600 shrink-0" />}
              <div className="relative group">
                <span
                  className={`inline-block px-2 py-0.5 rounded-full text-[11px] font-bold cursor-help transition ${
                    state.phase_name === ph.key
                      ? 'bg-gold text-obsidian shadow'
                      : 'text-slate-400 hover:text-slate-200'
                  }`}
                >
                  {lang === 'de' ? ph.de : ph.en}
                </span>
                <div className="pointer-events-none opacity-0 group-hover:opacity-100 transition-opacity duration-100 absolute left-1/2 -translate-x-1/2 top-full mt-2 z-50 w-56 px-2.5 py-2 rounded-xl bg-obsidian/98 border border-gold/50 text-[11px] text-slate-200 leading-snug shadow-2xl">
                  {lang === 'de' ? ph.tipDE : ph.tipEN}
                </div>
              </div>
            </React.Fragment>
          ))}
        </div>

        {/* Right: Only 5 Essential Controls (Secondary Prefs tucked neatly inside ⚙ Settings Popover!) */}
        <div className="flex items-center gap-1.5 shrink-0">
          {!isPvP && (
            <button
              type="button"
              disabled={!state.can_undo}
              onClick={onUndo}
              className="h-7 px-2 rounded-lg bg-panel/80 disabled:opacity-30 hover:bg-slate-800 border border-borderline text-slate-200 flex items-center gap-1 font-semibold transition"
              title={t('undo', lang)}
            >
              <RotateCcw className="w-3.5 h-3.5 text-cyanfx" />
              <span className="hidden sm:inline">{t('undo', lang)}</span>
            </button>
          )}

          <button
            type="button"
            onClick={() => {
              const next =
                state.chain_mode === 'auto' ? 'on' : state.chain_mode === 'on' ? 'off' : 'auto';
              onUpdateSettings({ chain_mode: next });
            }}
            className={`h-7 px-2 rounded-lg border text-[11px] font-semibold transition ${
              state.chain_mode === 'off'
                ? 'bg-slate-800 border-slate-600 text-slate-400'
                : state.chain_mode === 'on'
                  ? 'bg-amber-950/60 border-gold text-gold'
                  : 'bg-emerald-950/50 border-emerald-500/50 text-emerald-300'
            }`}
            title={
              lang === 'de'
                ? 'AUTO = nur bei echten Reaktionen fragen | ON = bei jedem Timing-Fenster fragen | OFF = nie fragen'
                : 'AUTO = only prompt on real responses | ON = ask on every timing window | OFF = auto-pass'
            }
          >
            Chain: {state.chain_mode.toUpperCase()}
          </button>

          {allowCoach && (
            <button
              type="button"
              onClick={() => {
                if (typeof window !== 'undefined' && window.innerWidth < 1024) {
                  setRightTab('coach');
                  setMobilePanel(mobilePanel === 'log' && rightTab === 'coach' ? 'none' : 'log');
                } else {
                  setRightTab('coach');
                  setRightDrawerOpen((v) => (rightTab === 'coach' ? !v : true));
                }
              }}
              className={`h-7 px-2.5 rounded-lg border flex items-center gap-1 font-semibold transition ${
                (rightDrawerOpen && rightTab === 'coach') || (mobilePanel === 'log' && rightTab === 'coach')
                  ? 'bg-cyan-500/25 border-cyanfx text-cyan-100 shadow-glow'
                  : 'bg-panel/80 border-borderline text-gold hover:bg-slate-800'
              }`}
              title={lang === 'de' ? 'KI-Coach öffnen/schließen (C)' : 'Open/close AI Coach (C)'}
            >
              {coachLoading ? (
                <Loader2 className="w-3.5 h-3.5 animate-spin text-gold" />
              ) : (
                <Sparkles className="w-3.5 h-3.5 text-gold" />
              )}
              <span>Coach</span>
            </button>
          )}

          <button
            type="button"
            onClick={() => {
              if (typeof window !== 'undefined' && window.innerWidth < 1024) {
                setRightTab('log');
                setMobilePanel(mobilePanel === 'log' && rightTab === 'log' ? 'none' : 'log');
              } else {
                setRightTab('log');
                setRightDrawerOpen((v) => (rightTab === 'log' ? !v : true));
              }
            }}
            className={`h-7 px-2 rounded-lg border flex items-center gap-1 font-semibold transition ${
              (rightDrawerOpen && rightTab === 'log') || (mobilePanel === 'log' && rightTab === 'log')
                ? 'bg-amber-500/20 border-gold text-gold'
                : 'bg-panel/80 border-borderline text-slate-300 hover:bg-slate-800'
            }`}
            title={lang === 'de' ? 'Duell-Protokoll öffnen/schließen (L)' : 'Open/close Duel Log (L)'}
          >
            <ScrollText className="w-3.5 h-3.5" />
            <span className="hidden sm:inline">Log</span>
            <span className="text-[10px] font-mono text-slate-400">{(state.recent_logs || []).length}</span>
          </button>

          {/* Settings Popover (Pause, Tempo, Foil, BGM, SFX, Details Pin, Rules, Language, Surrender) */}
          <div className="relative">
            <button
              type="button"
              onClick={() => {
                setSettingsOpen((v) => !v);
                setNavMenuOpen(false);
              }}
              className={`relative h-7 w-7 rounded-lg border flex items-center justify-center transition ${
                settingsOpen
                  ? 'bg-panel border-gold text-gold'
                  : 'bg-panel/80 border-borderline text-slate-300 hover:text-white hover:bg-slate-800'
              }`}
              title={lang === 'de' ? 'Einstellungen & Optionen' : 'Settings & Options'}
              aria-label={lang === 'de' ? 'Einstellungen & Optionen' : 'Settings & Options'}
            >
              <Settings className="w-3.5 h-3.5" />
              {state.paused && (
                <span className="absolute -top-0.5 -right-0.5 w-2 h-2 rounded-full bg-gold ring-2 ring-abyss" />
              )}
            </button>

            {settingsOpen && (
              <div className="absolute right-0 top-full mt-1.5 w-64 rounded-2xl bg-panel/98 border border-borderline shadow-2xl p-2.5 z-50 backdrop-blur-md space-y-2.5">
                {!isPvP && (
                  <div className="space-y-1.5">
                    <div className="text-[10px] font-bold uppercase tracking-wider text-slate-400 px-1">
                      {lang === 'de' ? 'Bot-Steuerung' : 'Bot Pacing'}
                    </div>
                    <div className="flex items-center gap-1.5">
                      <button
                        type="button"
                        onClick={() => onUpdateSettings({ paused: !state.paused })}
                        className={`flex-1 py-1.5 px-2 rounded-lg border text-xs font-semibold flex items-center justify-center gap-1.5 ${
                          state.paused
                            ? 'bg-amber-500/20 border-gold text-gold'
                            : 'bg-abyss border-borderline text-slate-200 hover:bg-slate-800'
                        }`}
                      >
                        {state.paused ? <Play className="w-3.5 h-3.5" /> : <Pause className="w-3.5 h-3.5" />}
                        {state.paused ? t('resume', lang) : t('pause', lang)}
                      </button>
                      {state.paused && (
                        <button
                          type="button"
                          onClick={onStepBot}
                          className="py-1.5 px-2.5 rounded-lg bg-cyan-500/20 border border-cyanfx text-cyan-200 text-xs font-semibold flex items-center gap-1"
                        >
                          <SkipForward className="w-3.5 h-3.5" /> {t('step', lang)}
                        </button>
                      )}
                    </div>
                    <div className="grid grid-cols-3 gap-1 bg-abyss p-1 rounded-lg border border-borderline/70">
                      {[
                        { val: 'slow', label: lang === 'de' ? 'Lern' : 'Slow' },
                        { val: 'normal', label: 'Normal' },
                        { val: 'fast', label: lang === 'de' ? 'Schnell' : 'Fast' },
                      ].map((sp) => (
                        <button
                          key={sp.val}
                          type="button"
                          onClick={() => onUpdateSettings({ speed: sp.val })}
                          className={`py-1 rounded-md text-[11px] font-bold transition ${
                            state.speed === sp.val
                              ? 'bg-cyan-500/25 text-cyan-200 border border-cyan-500/50'
                              : 'text-slate-400 hover:text-slate-200'
                          }`}
                        >
                          {sp.label}
                        </button>
                      ))}
                    </div>
                  </div>
                )}

                <div className="space-y-1.5">
                  <div className="text-[10px] font-bold uppercase tracking-wider text-slate-400 px-1">
                    {lang === 'de' ? 'Darstellung & Audio' : 'Visuals & Audio'}
                  </div>
                  <div className="grid grid-cols-3 gap-1.5">
                    <button
                      type="button"
                      onClick={() => {
                        const next = !foilOn;
                        setFoilOn(next);
                        setFoilEnabled(next);
                      }}
                      className={`py-1.5 rounded-lg border text-[11px] font-semibold flex items-center justify-center gap-1 ${
                        foilOn
                          ? 'bg-amber-500/20 border-gold/60 text-amber-200'
                          : 'bg-abyss border-borderline text-slate-400'
                      }`}
                    >
                      <Sparkles className="w-3 h-3" /> Foil
                    </button>
                    <button
                      type="button"
                      onClick={() => {
                        const next = !musicOn;
                        setMusicOn(next);
                        duelAudio.setMusicEnabled(next);
                      }}
                      className={`py-1.5 rounded-lg border text-[11px] font-semibold flex items-center justify-center gap-1 ${
                        musicOn
                          ? 'bg-cyan-500/20 border-cyanfx text-cyan-200'
                          : 'bg-abyss border-borderline text-slate-400'
                      }`}
                    >
                      <Music className="w-3 h-3" /> BGM
                    </button>
                    <button
                      type="button"
                      onClick={() => {
                        const next = !sfxOn;
                        setSfxOn(next);
                        duelAudio.setSfxEnabled(next);
                      }}
                      className={`py-1.5 rounded-lg border text-[11px] font-semibold flex items-center justify-center gap-1 ${
                        sfxOn
                          ? 'bg-emerald-500/15 border-emerald-500/50 text-emerald-300'
                          : 'bg-abyss border-borderline text-slate-400'
                      }`}
                    >
                      {sfxOn ? <Volume2 className="w-3 h-3" /> : <VolumeX className="w-3 h-3" />} SFX
                    </button>
                  </div>
                </div>

                <div className="space-y-1 border-t border-borderline/70 pt-2">
                  <button
                    type="button"
                    onClick={() => {
                      setSettingsOpen(false);
                      if (typeof window !== 'undefined' && window.innerWidth < 1024) {
                        setMobilePanel(mobilePanel === 'inspector' ? 'none' : 'inspector');
                      } else {
                        setInspectorPinned((v) => !v);
                      }
                    }}
                    className="w-full px-2.5 py-1.5 rounded-lg text-left text-xs font-semibold text-slate-200 hover:bg-slate-800 flex items-center justify-between"
                  >
                    <span className="flex items-center gap-2">
                      <Info className="w-3.5 h-3.5 text-cyanfx" />
                      {lang === 'de' ? 'Kartendetails anpinnen' : 'Pin Card Details'}
                    </span>
                    <kbd className="text-[10px] font-mono text-slate-400">I</kbd>
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setSettingsOpen(false);
                      onOpenRules();
                    }}
                    className="w-full px-2.5 py-1.5 rounded-lg text-left text-xs font-semibold text-slate-200 hover:bg-slate-800 flex items-center gap-2"
                  >
                    <BookOpen className="w-3.5 h-3.5 text-gold" />
                    {t('navRules', lang)}
                  </button>
                  {onToggleLang && (
                    <button
                      type="button"
                      onClick={onToggleLang}
                      className="w-full px-2.5 py-1.5 rounded-lg text-left text-xs font-semibold text-slate-200 hover:bg-slate-800 flex items-center justify-between"
                    >
                      <span className="flex items-center gap-2">
                        <Globe className="w-3.5 h-3.5 text-cyanfx" />
                        {lang === 'de' ? 'Sprache' : 'Language'}
                      </span>
                      <span className="text-[11px] font-bold">
                        <span className={lang === 'de' ? 'text-gold' : 'text-slate-500'}>DE</span>
                        <span className="text-slate-600"> / </span>
                        <span className={lang === 'en' ? 'text-gold' : 'text-slate-500'}>EN</span>
                      </span>
                    </button>
                  )}
                </div>

                <div className="border-t border-borderline/70 pt-2">
                  <button
                    type="button"
                    onClick={() => {
                      setSettingsOpen(false);
                      const ok = window.confirm(
                        lang === 'de'
                          ? 'Möchtest du dieses Duell wirklich aufgeben?'
                          : 'Are you sure you want to surrender this duel?',
                      );
                      if (ok) onSurrender();
                    }}
                    className="w-full px-2.5 py-1.5 rounded-lg text-left text-xs font-bold text-rose-300 hover:bg-rose-950/70 flex items-center gap-2"
                  >
                    <Flag className="w-3.5 h-3.5" />
                    {t('surrender', lang)}
                  </button>
                </div>
              </div>
            )}
          </div>
        </div>
      </div>

      {/* Master-Duel 3-Column Docked Desktop Layout:
          - Pinned Card Details docks cleanly on the Left (flex sibling = ZERO board overlap!)
          - Center arena reflows smoothly with container queries
          - KI-Coach / Log docks cleanly on the Right (flex sibling = ZERO board overlap!)
          - Transient Hover Preview floats compactly on the opposite side with 0ms close + trackpad scroll pass-through! */}
      <div className="flex-1 min-h-0 relative flex flex-row overflow-hidden">
        {/* Docked Left Pinned Card Details (Desktop only when explicitly pinned via Right-Click / I / Click) */}
        {inspectorPinned && (
          <aside className="hidden lg:flex shrink-0 w-[290px] xl:w-[320px] border-r border-borderline bg-panel flex-col overflow-hidden z-20">
            <div className="px-3 py-2 border-b border-borderline bg-abyss/90 flex items-center justify-between gap-2 shrink-0">
              <span className="text-[11px] font-extrabold text-gold uppercase tracking-wider flex items-center gap-1.5">
                <Info className="w-3.5 h-3.5" />
                {t('cardInspector', lang)}
              </span>
              <div className="flex items-center gap-1">
                <button
                  type="button"
                  onClick={() => setInspectorPinned(false)}
                  className="px-2 py-0.5 rounded-md border bg-gold/20 border-gold text-gold text-[10px] font-bold flex items-center gap-1"
                  title={lang === 'de' ? 'Pin lösen (I)' : 'Unpin (I)'}
                >
                  <PinOff className="w-3 h-3" />
                  {lang === 'de' ? 'Angepinnt' : 'Pinned'}
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setInspectorPinned(false);
                    setInspectorHovered(false);
                  }}
                  aria-label={lang === 'de' ? 'Schließen' : 'Close'}
                  className="p-1 rounded-md text-slate-400 hover:text-white hover:bg-slate-800"
                >
                  <X className="w-3.5 h-3.5" />
                </button>
              </div>
            </div>
            <div className="flex-1 min-h-0 overflow-hidden">
              <CardInspector
                cardId={inspectCard?.code || null}
                liveCard={inspectCard?.live}
                lang={lang}
                beginnerHelp={beginnerHelp}
                onOpenRules={onOpenRules}
              />
            </div>
          </aside>
        )}

        {/* Main Center Duel Field (reflows cleanly when docked panels open!) */}
        <main
          className={`arena-shell flex-1 min-w-0 min-h-0 duel-mat flex flex-col justify-between px-2 sm:px-3 py-1 sm:py-1.5 overflow-hidden relative gap-1 ${
            boardShake ? 'anim-impact' : ''
          }`}
        >
          {/* Visual Kinetic Attack Slash & Event Callout Overlay (never blocks clicks!) */}
          {fxBanner && (
            <div className="pointer-events-none absolute inset-0 z-30 overflow-hidden">
              {fxBanner.kind === 'attack' && (
                <div
                  key={`slash-${fxBanner.key}`}
                  className="anim-slash absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[125%] h-3 bg-gradient-to-r from-transparent via-amber-400 to-rose-500 blur-[1px] shadow-[0_0_28px_rgba(244,63,94,0.95)]"
                />
              )}
              <div
                key={`pop-${fxBanner.key}`}
                className={`anim-event-pop absolute top-1/2 left-1/2 flex items-center gap-2.5 px-4 py-2 rounded-2xl border-2 shadow-2xl max-w-[90%] ${
                  fxBanner.kind === 'negate'
                    ? 'bg-rose-950/95 border-rose-400 text-rose-100 shadow-[0_0_30px_rgba(244,63,94,0.85)]'
                    : fxBanner.kind === 'attack'
                      ? 'bg-rose-950/92 border-rose-400 text-rose-100'
                      : fxBanner.kind === 'summon'
                        ? 'bg-amber-950/92 border-gold text-amber-100'
                        : 'bg-cyan-950/92 border-cyanfx text-cyan-100'
                }`}
              >
                {fxBanner.cardCode ? (
                  <img
                    src={cardArtUrl(fxBanner.cardCode, 'small')}
                    alt=""
                    className="w-9 h-13 rounded object-cover border border-white/30 shrink-0"
                  />
                ) : null}
                <div className="text-xs sm:text-sm font-black tracking-tight leading-snug">
                  {fxBanner.kind === 'negate'
                    ? '🚫 '
                    : fxBanner.kind === 'attack'
                      ? '⚔️ '
                      : fxBanner.kind === 'summon'
                        ? '✨ '
                        : '⚡ '}
                  {fxBanner.text}
                </div>
              </div>
            </div>
          )}
          {/* Direct On-Board Target Selection Bar (Master Duel style!) */}
          {fieldTargetMode && prompt ? (
            <div className="shrink-0 px-3 py-1.5 rounded-xl bg-amber-950/90 border border-gold text-xs flex flex-wrap items-center justify-between gap-2 shadow-lg z-30">
              <div className="flex items-center gap-2 min-w-0">
                <Crosshair className="w-4 h-4 text-gold shrink-0" />
                <span className="font-bold text-amber-100 truncate">
                  {lang === 'de' ? prompt.title_de : prompt.title_en} —{' '}
                  <span className="text-cyanfx font-normal">
                    {lang === 'de'
                      ? 'Klicke direkt auf das leuchtende Ziel auf dem Spielfeld!'
                      : 'Click the glowing target directly on the field!'}
                  </span>
                </span>
              </div>
              <div className="flex items-center gap-1.5 shrink-0">
                <span className="font-mono text-[11px] text-gold font-bold">
                  {fieldTargetTotal}/{fieldTargetMin === fieldTargetMax ? fieldTargetMin : `${fieldTargetMin}–${fieldTargetMax}`}
                </span>
                <button
                  disabled={fieldTargetTotal < fieldTargetMin}
                  onClick={() => {
                    onAction({ indices: fieldSelected });
                    setFieldSelected([]);
                  }}
                  className="px-3 py-1 rounded-lg bg-emerald-500 disabled:opacity-40 hover:bg-emerald-400 text-obsidian font-extrabold text-xs flex items-center gap-1"
                >
                  <Check className="w-3.5 h-3.5" /> {t('confirm', lang)}
                </button>
                {prompt.cancelable ? (
                  <button
                    onClick={() => {
                      onAction({ cancel: true });
                      setFieldSelected([]);
                    }}
                    className="px-2 py-1 rounded-lg bg-slate-800 hover:bg-slate-700 text-slate-300 text-xs"
                  >
                    {t('cancel', lang)}
                  </button>
                ) : state.can_undo ? (
                  <button
                    onClick={() => {
                      setFieldSelected([]);
                      onUndo();
                    }}
                    className="px-2 py-1 rounded-lg bg-amber-900/80 hover:bg-amber-800 border border-gold/60 text-gold text-xs font-semibold flex items-center gap-1"
                  >
                    <RotateCcw className="w-3 h-3" /> {lang === 'de' ? 'Abbrechen (Undo)' : 'Cancel (Undo)'}
                  </button>
                ) : null}
              </div>
            </div>
          ) : isPvP && state.waiting_for_opponent ? (
            <div className="shrink-0 px-2.5 py-1 rounded-lg bg-cyan-950/75 border border-cyan-500/50 text-[11px] text-cyan-100 flex items-center gap-2 shadow">
              <Loader2 className="w-3.5 h-3.5 text-cyanfx animate-spin shrink-0" />
              <span className="truncate font-semibold">
                {lang === 'de'
                  ? `Warte auf Entscheidung von ${opponentLabel}…`
                  : `Waiting for ${opponentLabel}'s move…`}
              </span>
            </div>
          ) : (state.bot_note_de || state.bot_note_en) ? (
            <div className="shrink-0 px-2.5 py-1 rounded-lg bg-rose-950/70 border border-rose-500/40 text-[11px] text-rose-100 flex items-center gap-2 shadow">
              <Bot className="w-3.5 h-3.5 text-rose-400 shrink-0" />
              <span className="truncate">{lang === 'de' ? state.bot_note_de : state.bot_note_en}</span>
            </div>
          ) : null}

          {/* Opponent Hand Fan (Sleek Master-Duel Top Strip — LP lives on Left Sidecar when wide, inline when narrow!) */}
          <div className="shrink-0 w-full flex items-center justify-between gap-2 px-1">
            <div className="arena-inline-hud relative items-center gap-1.5">
              <span
                className={`px-2 py-0.5 rounded-md border font-mono font-black text-xs transition-colors ${
                  lpDelta.p1 && lpDelta.p1 < 0
                    ? 'bg-rose-600 border-rose-300 text-white'
                    : 'bg-rose-950/85 border-rose-500/55 text-rose-300'
                }`}
              >
                {isPvP ? opponentLabel.toUpperCase() : 'BOT'} {p1.lp}
              </span>
              <span className="text-[10px] text-slate-400">
                D:{p1.deck_count} E:{p1.extra_count}
              </span>
            </div>
            <div className="flex-1 flex items-center justify-center gap-1 sm:gap-1.5 h-[32px] sm:h-[38px]">
              {p1.hand.map((c, idx) => (
                <div
                  key={idx}
                  onMouseEnter={(e) => !c.hidden && c.code && previewInspect(c.code, c, e)}
                  onMouseLeave={hideHoverInspector}
                  onContextMenu={(e) => {
                    if (!c.hidden && c.code) {
                      e.preventDefault();
                      pinInspect(c.code, c);
                    }
                  }}
                  onClick={() => !c.hidden && c.code && handleCardClick(c)}
                  className={`h-[30px] sm:h-[36px] aspect-[59/86] rounded bg-gradient-to-br from-rose-950 via-stone-900 to-slate-950 border border-rose-700/70 shadow-md overflow-hidden transition-transform ${
                    !c.hidden && c.code > 0 ? 'cursor-pointer hover:scale-110 hover:border-gold' : ''
                  }`}
                >
                  {!c.hidden && c.code > 0 && (
                    <img src={cardArtUrl(c.code, 'small')} alt="" className="w-full h-full object-cover" />
                  )}
                </div>
              ))}
              {p1.hand.length === 0 && (
                <span className="text-[10px] text-slate-600 italic">
                  {lang === 'de' ? 'Gegnerhand leer' : 'Opponent hand empty'}
                </span>
              )}
            </div>
          </div>

          {/* Cohesive Centered Tabletop Cockpit: [Left LP Sidecar] — 16px — [Framed 7×5 Playmat] — 16px — [Right Phase Sidecar] */}
          <div className="flex-1 min-h-0 w-full playmat-stage flex items-center justify-center">
            <div className="h-full max-w-full flex items-center justify-center gap-3 xl:gap-4">
              {/* Desktop Left Sidecar (anchored right beside the playmat — folds gracefully if narrow!) */}
              <div className="arena-sidecar shrink-0 w-[180px] xl:w-[190px] h-full py-1 flex-col justify-between items-stretch z-10">
                {/* Top: Opponent LP Card + Health Bar + Opponent Active Lingering Effects */}
                <div className="space-y-1.5">
                  <div className="relative rounded-xl bg-abyss/90 border border-rose-500/45 px-3 py-2 shadow-lg backdrop-blur-sm">
                    <div className="flex items-center justify-between text-[10px] font-bold uppercase tracking-wider text-rose-300/85">
                      <span className="truncate">{isPvP ? opponentLabel : 'Bot'}</span>
                      <span className="font-mono text-slate-400 normal-case">H:{p1.hand.length}</span>
                    </div>
                    <div
                      className={`font-mono font-black text-xl leading-tight mt-0.5 transition-colors ${
                        lpDelta.p1 && lpDelta.p1 < 0 ? 'text-white drop-shadow-[0_0_12px_rgba(244,63,94,0.95)]' : 'text-rose-300'
                      }`}
                    >
                      {p1.lp} <span className="text-[11px] font-bold opacity-70">LP</span>
                    </div>
                    <div className="mt-1.5 h-1.5 rounded-full bg-slate-900 overflow-hidden border border-rose-950">
                      <div
                        className="h-full bg-gradient-to-r from-rose-600 to-rose-400 transition-all duration-500"
                        style={{ width: `${Math.max(0, Math.min(100, (p1.lp / 8000) * 100))}%` }}
                      />
                    </div>
                    <div className="text-[10px] text-slate-400 mt-1 flex justify-between">
                      <span>Deck {p1.deck_count}</span>
                      <span>Extra {p1.extra_count}</span>
                    </div>
                    {lpDelta.p1 !== undefined && (
                      <span
                        key={`d1-${lpDelta.key}`}
                        className={`anim-damage pointer-events-none absolute left-3 top-full mt-1 font-mono font-black text-lg drop-shadow-lg z-30 ${
                          lpDelta.p1 < 0 ? 'text-rose-400' : 'text-emerald-400'
                        }`}
                      >
                        {lpDelta.p1 > 0 ? `+${lpDelta.p1}` : lpDelta.p1} LP
                      </span>
                    )}
                  </div>
                  {p1.active_hints.length > 0 && (
                    <div className="space-y-1">
                      {p1.active_hints.slice(0, 3).map((h) => (
                        <div
                          key={h.desc}
                          onMouseEnter={(e) => h.code && previewInspect(h.code, undefined, e)}
                          onMouseLeave={hideHoverInspector}
                          onClick={() => h.code && pinInspect(h.code)}
                          className={`px-2 py-1 rounded-lg bg-rose-950/65 border border-rose-500/40 text-[10px] text-rose-200 leading-tight flex items-start gap-1.5 ${
                            h.code ? 'cursor-pointer hover:border-rose-400' : ''
                          }`}
                          title={h.text}
                        >
                          <Zap className="w-3 h-3 text-rose-400 shrink-0 mt-0.5" />
                          <span className="line-clamp-2">{h.text}</span>
                        </div>
                      ))}
                    </div>
                  )}
                </div>

                {/* Middle: Your Active Lingering Effects (e.g., Funny Dark Rabbit extra Normal Summon!) */}
                {p0.active_hints.length > 0 && (
                  <div className="space-y-1 my-auto py-1">
                    {p0.active_hints.slice(0, 3).map((h) => (
                      <div
                        key={h.desc}
                        onMouseEnter={(e) => h.code && previewInspect(h.code, undefined, e)}
                        onMouseLeave={hideHoverInspector}
                        onClick={() => h.code && pinInspect(h.code)}
                        className={`px-2.5 py-1.5 rounded-xl bg-amber-950/60 border border-gold/55 text-[10px] text-amber-100 leading-snug shadow flex items-start gap-1.5 ${
                          h.code ? 'cursor-pointer hover:border-gold' : ''
                        }`}
                        title={h.text}
                      >
                        <Zap className="w-3.5 h-3.5 text-gold shrink-0 mt-0.5" />
                        <span className="line-clamp-3">{h.text}</span>
                      </div>
                    ))}
                  </div>
                )}

                {/* Bottom: Playable Pile Quick Pills + Your LP Card + Health Bar */}
                <div className="space-y-2">
                  <div className="flex flex-col items-stretch gap-1.5">
                    {extraDeckActions.length > 0 && (
                      <button
                        onClick={() =>
                          openPileActions(t('extraDeck', lang), extraDeckActions, p0.extra, 'bg-cyan-400 text-obsidian')
                        }
                        className="px-2.5 py-1.5 rounded-lg bg-purple-500/25 border border-purple-400 text-purple-100 text-xs font-bold playable-glow flex items-center justify-center gap-1.5 shadow"
                      >
                        <Layers className="w-3.5 h-3.5" /> Extra Deck ({extraDeckActions.length})
                      </button>
                    )}
                    {gyActions.length > 0 && (
                      <button
                        onClick={() =>
                          openPileActions(t('graveyard', lang), gyActions, p0.grave, 'bg-emerald-400 text-obsidian')
                        }
                        className="px-2.5 py-1.5 rounded-lg bg-amber-500/25 border border-amber-400 text-amber-100 text-xs font-bold playable-glow shadow"
                      >
                        {t('graveyard', lang)} ({gyActions.length})
                      </button>
                    )}
                    {banishedActions.length > 0 && (
                      <button
                        onClick={() =>
                          openPileActions(t('banished', lang), banishedActions, p0.banished, 'bg-cyan-400 text-obsidian')
                        }
                        className="px-2.5 py-1.5 rounded-lg bg-cyan-500/25 border border-cyan-400 text-cyan-100 text-xs font-bold playable-glow shadow"
                      >
                        {t('banished', lang)} ({banishedActions.length})
                      </button>
                    )}
                  </div>
                  <div className="relative rounded-xl bg-abyss/90 border border-cyan-500/45 px-3 py-2 shadow-lg backdrop-blur-sm">
                    <div className="text-[10px] font-bold uppercase tracking-wider text-cyan-300/85 truncate">
                      {isPvP ? state.my_name || (lang === 'de' ? 'Du' : 'You') : lang === 'de' ? 'Deine LP' : 'Your LP'}
                    </div>
                    <div
                      className={`font-mono font-black text-xl leading-tight mt-0.5 transition-colors ${
                        lpDelta.p0 && lpDelta.p0 < 0 ? 'text-rose-400 drop-shadow-[0_0_12px_rgba(244,63,94,0.95)]' : 'text-cyan-300'
                      }`}
                    >
                      {p0.lp} <span className="text-[11px] font-bold opacity-70">LP</span>
                    </div>
                    <div className="mt-1.5 h-1.5 rounded-full bg-slate-900 overflow-hidden border border-cyan-950">
                      <div
                        className="h-full bg-gradient-to-r from-cyan-500 to-sky-300 transition-all duration-500"
                        style={{ width: `${Math.max(0, Math.min(100, (p0.lp / 8000) * 100))}%` }}
                      />
                    </div>
                    <div className="text-[10px] text-slate-400 mt-1 flex justify-between">
                      <span>Deck {p0.deck_count}</span>
                      <span>Extra {p0.extra_count}</span>
                    </div>
                    {lpDelta.p0 !== undefined && (
                      <span
                        key={`d0-${lpDelta.key}`}
                        className={`anim-damage pointer-events-none absolute left-3 -top-7 font-mono font-black text-lg drop-shadow-lg z-30 ${
                          lpDelta.p0 < 0 ? 'text-rose-400' : 'text-emerald-400'
                        }`}
                      >
                        {lpDelta.p0 > 0 ? `+${lpDelta.p0}` : lpDelta.p0} LP
                      </span>
                    )}
                  </div>
                </div>
              </div>

              {/* Tight, Tall, Framed 7×5 Master-Duel Playmat — fills 100% of stage height with exact 1.15:1 geometry! */}
              <div className="playmat-frame shrink-0 grid grid-rows-5 gap-1.5 sm:gap-2 p-2 sm:p-2.5 rounded-2xl border border-gold/25 bg-gradient-to-b from-slate-950/75 via-obsidian/65 to-slate-950/75 shadow-[0_0_50px_rgba(0,0,0,0.65)]">
            {/* Row 1: Opponent Spell/Trap + Piles */}
            <div className="grid grid-cols-7 gap-1.5 sm:gap-2 min-h-0 h-full items-center">
              <PileBox
                label="EXTRA"
                count={p1.extra_count}
                accent="border-purple-700/60 text-purple-300"
                onClick={() => setPileModal({ title: `${opponentLabel} Extra`, cards: p1.extra })}
              />
              {[4, 3, 2, 1, 0].map((seq) => (
                <div key={`p1-st-${seq}`} className="h-full min-h-0 flex items-center justify-center">
                  {renderSlot(p1.szone[seq], 'S/T', true, false)}
                </div>
              ))}
              <PileBox label="DECK" count={p1.deck_count} accent="border-slate-700 text-slate-300" />
            </div>

            {/* Row 2: Opponent Monsters + GY / Field */}
            <div className="grid grid-cols-7 gap-1.5 sm:gap-2 min-h-0 h-full items-center">
              <PileBox
                label="GY"
                count={p1.grave.length}
                accent="border-amber-700/60 text-amber-300"
                onClick={() => setPileModal({ title: `${opponentLabel} ${t('graveyard', lang)}`, cards: p1.grave })}
              />
              {[4, 3, 2, 1, 0].map((seq) => (
                <div key={`p1-mz-${seq}`} className="h-full min-h-0 flex items-center justify-center">
                  {renderSlot(p1.mzone[seq], 'MZ', true, true)}
                </div>
              ))}
              <div className="h-full min-h-0 flex items-center justify-center">
                {renderSlot(p1.szone[5], 'FIELD', true, false)}
              </div>
            </div>

            {/* Row 3: Extra Monster Zones + Center Phase/Chain Emblem */}
            <div className="grid grid-cols-7 gap-1.5 sm:gap-2 min-h-0 h-full items-center">
              <PileBox
                label="RMV"
                count={p1.banished.length}
                accent="border-cyan-800/60 text-cyan-400"
                onClick={() => setPileModal({ title: `${opponentLabel} ${t('banished', lang)}`, cards: p1.banished })}
              />
              <div />
              <div className="h-full min-h-0 flex items-center justify-center">
                {renderSlot(p0.mzone[5] || p1.mzone[6], 'EMZ L', !p0.mzone[5] && !!p1.mzone[6], true)}
              </div>
              <div className="flex flex-col items-center justify-center text-center">
                {state.chain && state.chain.length > 0 ? (
                  <div className="px-2 py-1 rounded-lg bg-cyan-500/20 border border-cyanfx text-[10px] font-black text-cyan-200 animate-pulse shadow">
                    CHAIN ×{state.chain.length}
                  </div>
                ) : (
                  <span className="px-2 py-0.5 rounded-full bg-panel/80 border border-borderline text-[10px] font-bold text-gold/80">
                    {currentPhaseLabel}
                  </span>
                )}
              </div>
              <div className="h-full min-h-0 flex items-center justify-center">
                {renderSlot(p0.mzone[6] || p1.mzone[5], 'EMZ R', !p0.mzone[6] && !!p1.mzone[5], true)}
              </div>
              <div />
              <PileBox
                label="RMV"
                count={p0.banished.length}
                glow={banishedActions.length > 0}
                accent="border-cyan-800/60 text-cyan-400"
                onClick={() => {
                  if (banishedActions.length > 0) {
                    openPileActions(t('banished', lang), banishedActions, p0.banished, 'bg-cyan-400 text-obsidian');
                  } else {
                    setPileModal({ title: t('banished', lang), cards: p0.banished });
                  }
                }}
              />
            </div>

            {/* Row 4: Player Monsters + Field / GY */}
            <div className="grid grid-cols-7 gap-1.5 sm:gap-2 min-h-0 h-full items-center">
              <div className="h-full min-h-0 flex items-center justify-center">
                {renderSlot(p0.szone[5], 'FIELD', false, false)}
              </div>
              {[0, 1, 2, 3, 4].map((seq) => (
                <div key={`p0-mz-${seq}`} className="h-full min-h-0 flex items-center justify-center">
                  {renderSlot(p0.mzone[seq], `MZ${seq + 1}`, false, true)}
                </div>
              ))}
              <PileBox
                label="GY"
                count={p0.grave.length}
                glow={gyActions.length > 0}
                accent="border-amber-600/70 text-amber-300"
                onClick={() => {
                  if (gyActions.length > 0) {
                    openPileActions(t('graveyard', lang), gyActions, p0.grave, 'bg-emerald-400 text-obsidian');
                  } else {
                    setPileModal({ title: t('graveyard', lang), cards: p0.grave });
                  }
                }}
              />
            </div>

            {/* Row 5: Player Spell/Trap + Extra / Deck */}
            <div className="grid grid-cols-7 gap-1.5 sm:gap-2 min-h-0 h-full items-center">
              <PileBox
                label="EXTRA"
                count={p0.extra_count}
                glow={extraDeckActions.length > 0}
                accent="border-purple-500/70 text-purple-300"
                onClick={() => {
                  if (extraDeckActions.length > 0) {
                    openPileActions(t('extraDeck', lang), extraDeckActions, p0.extra, 'bg-cyan-400 text-obsidian');
                  } else {
                    setPileModal({ title: t('extraDeck', lang), cards: p0.extra });
                  }
                }}
              />
              {[0, 1, 2, 3, 4].map((seq) => (
                <div key={`p0-st-${seq}`} className="h-full min-h-0 flex items-center justify-center">
                  {renderSlot(p0.szone[seq], seq === 0 || seq === 4 ? 'P/ST' : 'S/T', false, false)}
                </div>
              ))}
              <PileBox
                label="DECK"
                count={p0.deck_count}
                glow={deckActions.length > 0}
                accent="border-slate-600 text-slate-300"
                onClick={
                  deckActions.length > 0
                    ? () => openPileActions('Deck', deckActions, [], 'bg-amber-400 text-obsidian')
                    : undefined
                }
              />
            </div>
            </div>

              {/* Desktop Right Sidecar (anchored right beside the playmat — folds gracefully if narrow!) */}
              <div className="arena-sidecar shrink-0 w-[170px] xl:w-[178px] h-full py-1 flex-col justify-center items-stretch gap-2.5 z-10">
                <div className="flex flex-col items-stretch gap-2 w-full">
                  <div className="px-2.5 py-1.5 rounded-xl bg-abyss/80 border border-borderline/70 text-center">
                    <div className="text-[9px] font-bold uppercase tracking-widest text-slate-400">
                      {lang === 'de' ? 'Aktuelle Phase' : 'Current Phase'}
                    </div>
                    <div className="text-xs font-black text-gold mt-0.5">{currentPhaseLabel}</div>
                  </div>

                  {isMyIdle && prompt.can_to_bp && (
                    <button
                      onClick={() => onAction({ cmd: 'to_bp' })}
                      className="px-3.5 py-2.5 rounded-xl bg-gradient-to-r from-rose-600 to-rose-500 hover:brightness-110 text-white font-extrabold text-xs flex items-center justify-between gap-2 shadow-lg transition active:scale-95"
                      title="Shortcut: B"
                    >
                      <span className="flex items-center gap-1.5">
                        <Swords className="w-4 h-4" /> {t('toBP', lang)}
                      </span>
                      <kbd className="px-1.5 py-0.5 rounded bg-black/25 text-[10px] font-mono">B</kbd>
                    </button>
                  )}
                  {isMyBattle && prompt.can_to_m2 && (
                    <button
                      onClick={() => onAction({ cmd: 'to_m2' })}
                      className="px-3.5 py-2.5 rounded-xl bg-gradient-to-r from-cyan-600 to-sky-500 hover:brightness-110 text-white font-extrabold text-xs flex items-center justify-between gap-2 shadow-lg transition active:scale-95"
                      title="Shortcut: M"
                    >
                      <span>{t('toM2', lang)}</span>
                      <kbd className="px-1.5 py-0.5 rounded bg-black/25 text-[10px] font-mono">M</kbd>
                    </button>
                  )}
                  {(isMyIdle && prompt.can_to_ep) || (isMyBattle && prompt.can_to_ep) ? (
                    <button
                      onClick={() => onAction({ cmd: 'to_ep' })}
                      className="px-3.5 py-2.5 rounded-xl bg-gradient-to-r from-amber-500 to-yellow-500 hover:brightness-110 text-obsidian font-black text-xs flex items-center justify-between gap-2 shadow-goldglow transition active:scale-95"
                      title="Shortcut: E"
                    >
                      <span>{t('toEP', lang)}</span>
                      <kbd className="px-1.5 py-0.5 rounded bg-black/15 text-[10px] font-mono">E</kbd>
                    </button>
                  ) : null}

                  {!isPvP && state.paused && (
                    <div className="pt-1 flex flex-col gap-1.5">
                      <button
                        type="button"
                        onClick={onStepBot}
                        className="px-3 py-2 rounded-xl bg-cyan-500/20 hover:bg-cyan-500/30 border border-cyanfx text-cyan-200 font-bold text-xs flex items-center justify-center gap-1.5"
                      >
                        <SkipForward className="w-3.5 h-3.5" /> {t('step', lang)}
                      </button>
                      <button
                        type="button"
                        onClick={() => onUpdateSettings({ paused: false })}
                        className="px-3 py-1.5 rounded-xl bg-amber-500/20 hover:bg-amber-500/30 border border-gold text-gold font-bold text-[11px] flex items-center justify-center gap-1.5"
                      >
                        <Play className="w-3 h-3" /> {t('resume', lang)}
                      </button>
                    </div>
                  )}
                </div>
                {beginnerHelp && (
                  <div className="text-[10px] text-slate-500 text-center leading-snug">
                    {lang === 'de' ? 'Rechtsklick = Details pinnen' : 'Right-click = pin details'}
                  </div>
                )}
              </div>
            </div>
          </div>

          {/* Chain Stack Visual Overlay */}
          {state.chain && state.chain.length > 0 && (
            <div className="shrink-0 flex flex-wrap justify-center gap-1.5">
              {state.chain.map((cl) => (
                <div
                  key={cl.link_no}
                  onMouseEnter={(e) => previewInspect(cl.code, undefined, e)}
                  onMouseLeave={hideHoverInspector}
                  onClick={() => pinInspect(cl.code)}
                  className={`cursor-pointer flex items-center gap-1.5 px-2.5 py-0.5 rounded-lg border text-[11px] font-semibold shadow ${
                    cl.resolving
                      ? 'bg-amber-500/25 border-gold text-gold'
                      : cl.negated
                        ? 'bg-rose-950/75 border-rose-500 text-rose-300 line-through'
                        : 'bg-cyan-950/80 border-cyanfx text-cyan-200'
                  }`}
                >
                  <span className="font-black">CL{cl.link_no}</span>
                  <span className="truncate max-w-[160px]">{lang === 'de' ? cl.name_de : cl.name_en}</span>
                </div>
              ))}
            </div>
          )}

          {/* Inline Player LP + Phase Action Bar (shown on mobile OR when both docked panels narrow the arena!) */}
          <div className="arena-inline-hud shrink-0 w-full flex-wrap items-center justify-between gap-1.5 pt-0.5 border-t border-borderline/60">
            <div className="flex items-center gap-1.5">
              <span
                className={`px-2 py-0.5 rounded-md border font-mono font-black text-xs ${
                  lpDelta.p0 && lpDelta.p0 < 0
                    ? 'bg-rose-600 border-rose-300 text-white'
                    : 'bg-cyan-950/85 border-cyan-500/55 text-cyan-300'
                }`}
              >
                LP: {p0.lp}
              </span>
              {extraDeckActions.length > 0 && (
                <button
                  onClick={() =>
                    openPileActions(t('extraDeck', lang), extraDeckActions, p0.extra, 'bg-cyan-400 text-obsidian')
                  }
                  className="px-2 py-0.5 rounded-md bg-purple-500/25 border border-purple-400 text-purple-200 text-[10px] font-bold playable-glow"
                >
                  Extra ({extraDeckActions.length})
                </button>
              )}
              {gyActions.length > 0 && (
                <button
                  onClick={() =>
                    openPileActions(t('graveyard', lang), gyActions, p0.grave, 'bg-emerald-400 text-obsidian')
                  }
                  className="px-2 py-0.5 rounded-md bg-amber-500/20 border border-amber-400 text-amber-200 text-[10px] font-bold playable-glow"
                >
                  GY ({gyActions.length})
                </button>
              )}
              {banishedActions.length > 0 && (
                <button
                  onClick={() =>
                    openPileActions(t('banished', lang), banishedActions, p0.banished, 'bg-cyan-400 text-obsidian')
                  }
                  className="px-2 py-0.5 rounded-md bg-cyan-500/20 border border-cyan-400 text-cyan-200 text-[10px] font-bold playable-glow"
                >
                  RMV ({banishedActions.length})
                </button>
              )}
            </div>
            <div className="flex items-center gap-1">
              {isMyIdle && prompt.can_to_bp && (
                <button
                  onClick={() => onAction({ cmd: 'to_bp' })}
                  className="px-2.5 py-1 rounded-lg bg-rose-600 text-white font-bold text-xs flex items-center gap-1"
                >
                  <Swords className="w-3 h-3" /> {t('toBP', lang)}
                </button>
              )}
              {isMyBattle && prompt.can_to_m2 && (
                <button
                  onClick={() => onAction({ cmd: 'to_m2' })}
                  className="px-2.5 py-1 rounded-lg bg-cyan-600 text-white font-bold text-xs"
                >
                  {t('toM2', lang)}
                </button>
              )}
              {(isMyIdle && prompt.can_to_ep) || (isMyBattle && prompt.can_to_ep) ? (
                <button
                  onClick={() => onAction({ cmd: 'to_ep' })}
                  className="px-2.5 py-1 rounded-lg bg-amber-500 text-obsidian font-extrabold text-xs"
                >
                  {t('toEP', lang)}
                </button>
              ) : null}
            </div>
          </div>

          {/* Player Hand Fan — Crisp Cards Lifting Smoothly on Hover! */}
          <div className="shrink-0 w-full overflow-x-auto pt-3 pb-0.5 safe-bottom">
            <div className="flex items-end gap-2 sm:gap-2.5 w-max mx-auto px-3 h-[88px] sm:h-[98px] xl:h-[108px]">
              {p0.hand.map((c) => {
                const key = `${c.controller}:${c.location}:${c.sequence}`;
                const acts = !fieldTargetMode ? actionsByKey.get(key) || [] : [];
                const proactive = acts.find(
                  (a) => a.cmd === 'summon' || a.cmd === 'spsummon' || a.cmd === 'activate',
                );
                const onlySet = !proactive && acts.length > 0;
                const badgeText = proactive
                  ? proactive.cmd === 'summon'
                    ? lang === 'de' ? 'RUFEN' : 'SUMMON'
                    : proactive.cmd === 'spsummon'
                      ? lang === 'de' ? 'SPEZIAL' : 'SPECIAL'
                      : lang === 'de' ? 'AKTIV.' : 'USE'
                  : onlySet
                    ? 'SET'
                    : '';

                return (
                  <button
                    key={`${c.sequence}-${c.code}`}
                    onMouseEnter={(e) => previewInspect(c.code, c, e)}
                    onMouseLeave={hideHoverInspector}
                    onContextMenu={(e) => {
                      e.preventDefault();
                      pinInspect(c.code, c);
                    }}
                    onClick={() => handleCardClick(c)}
                    className={`relative shrink-0 h-[84px] sm:h-[94px] xl:h-[104px] aspect-[59/86] rounded-lg border-2 transition-transform duration-150 hover:-translate-y-3 hover:scale-105 hover:z-20 ${
                      proactive && beginnerHelp
                        ? 'border-cyanfx playable-glow -translate-y-1'
                        : proactive
                          ? 'border-amber-400'
                          : onlySet
                            ? 'border-amber-600/70 border-dashed'
                            : 'border-slate-700 opacity-90'
                    }`}
                  >
                    <img
                      src={cardArtUrl(c.code, 'small')}
                      alt=""
                      className="w-full h-full object-cover rounded-[5px]"
                    />
                    {foilOn && c.code > 0 && (
                      <span
                        className={`foil-overlay foil-mini rounded-[5px] ${getCardRarity(c.code, c.type || 0).foilClass}`}
                      />
                    )}
                    {beginnerHelp && badgeText && (
                      <span
                        className={`absolute -top-2.5 left-1/2 -translate-x-1/2 px-1.5 py-0.5 rounded text-[9px] font-black tracking-wide whitespace-nowrap shadow ${
                          proactive
                            ? 'bg-cyan-400 text-obsidian'
                            : 'bg-slate-800 border border-amber-500/60 text-amber-300'
                        }`}
                      >
                        {badgeText}
                        {acts.length > 1 ? ` +${acts.length - 1}` : ''}
                      </span>
                    )}
                  </button>
                );
              })}
            </div>
          </div>

          {/* Interactive Engine Prompt Modal — shifts ONLY for pinned panels so hover previews never jump the modal! */}
          {prompt && (
            <PromptModal
              prompt={prompt}
              state={state}
              lang={lang}
              shortcutsDisabled={shortcutsDisabled || Boolean(actionMenu || pileModal || navMenuOpen || settingsOpen)}
              inspectorOpen={inspectorPinned}
              rightDrawerOpen={rightDrawerOpen}
              onInspect={(code) => {
                setHoverSide('left');
                previewInspect(code);
              }}
              onHoverEnd={hideHoverInspector}
              onSubmit={onAction}
              onUndo={onUndo}
            />
          )}
          {/* Compact Auto-Height Hover Card Preview:
              - pointer-events-none (NEVER steals clicks!), 0ms instant close, auto-flips opposite side!
              - Compact layout fits ~95% of cards without scrolling; for long cards, trackpad/mouse-wheel scrolls directly while hovering! */}
          {!inspectorPinned && inspectorHovered && inspectCard && (
            <aside
              className={`hidden lg:flex absolute top-3 max-h-[82%] w-[285px] xl:w-[310px] z-40 flex-col rounded-2xl bg-panel/96 backdrop-blur-md border border-cyan-400/50 shadow-[0_16px_45px_rgba(0,0,0,0.75)] overflow-hidden pointer-events-none ${
                hoverSide === 'right' ? 'right-3' : 'left-3'
              }`}
            >
              <div className="min-h-0 flex-1 overflow-hidden">
                <CardInspector
                  cardId={inspectCard.code}
                  liveCard={inspectCard.live}
                  lang={lang}
                  beginnerHelp={beginnerHelp}
                  compact
                  scrollRef={hoverScrollRef}
                />
              </div>
              <div className="px-2.5 py-1 border-t border-borderline/70 bg-abyss/90 flex items-center justify-between text-[10px] text-slate-400 shrink-0">
                <span>{lang === 'de' ? 'Scrollen: Trackpad / Rad' : 'Scroll: Trackpad / Wheel'}</span>
                <span>{lang === 'de' ? 'Rechtsklick: Pinnen' : 'Right-click: Pin'}</span>
              </div>
            </aside>
          )}
        </main>

        {/* Docked Right KI-Coach & Duel Log Module (flex sibling = ZERO overlap with playmat or phase buttons!) */}
        {rightDrawerOpen && (
        <aside className="hidden lg:flex shrink-0 w-[320px] xl:w-[360px] border-l border-borderline bg-panel flex-col overflow-hidden z-20">
          <div className="px-2 py-1.5 border-b border-borderline flex items-center gap-1 shrink-0 bg-abyss/90">
            <button
              onClick={() => setRightTab('coach')}
              className={`flex-1 py-1 px-2 rounded-lg text-xs font-bold flex items-center justify-center gap-1.5 transition ${
                rightTab === 'coach'
                  ? 'bg-cyan-500/20 text-cyan-200 border border-cyan-500/50'
                  : 'text-slate-400 hover:text-white'
              }`}
            >
              <Sparkles className="w-3.5 h-3.5" /> {lang === 'de' ? 'KI-Coach' : 'AI Coach'}
            </button>
            <button
              onClick={() => setRightTab('log')}
              className={`flex-1 py-1 px-2 rounded-lg text-xs font-bold transition ${
                rightTab === 'log'
                  ? 'bg-gold/15 text-gold border border-gold/40'
                  : 'text-slate-400 hover:text-white'
              }`}
            >
              {t('duelLog', lang)} ({(state.recent_logs || []).length})
            </button>
            <button
              type="button"
              onClick={() => setRightDrawerOpen(false)}
              aria-label={lang === 'de' ? 'Schließen' : 'Close'}
              className="p-1.5 rounded-lg text-slate-400 hover:text-white hover:bg-slate-800 shrink-0"
            >
              <X className="w-4 h-4" />
            </button>
          </div>

          {rightTab === 'coach' ? (
            !allowCoach ? (
              <div className="flex-1 flex flex-col items-center justify-center p-6 text-center gap-2 text-xs text-slate-400">
                <Sparkles className="w-6 h-6 text-slate-600" />
                <div className="font-bold text-slate-200">
                  {lang === 'de' ? 'KI-Coach im PvP deaktiviert' : 'AI Coach disabled in PvP'}
                </div>
                <p>
                  {lang === 'de'
                    ? 'Für faire PvP-Duelle ist der KI-Coach standardmäßig aus. Der Host kann im Warteraum „Lern-PvP“ aktivieren.'
                    : 'AI Coach is off by default for fair PvP duels. The host can enable Learning PvP in the waiting room.'}
                </p>
              </div>
            ) : (
            <div className="flex-1 min-h-0 flex flex-col p-2.5 gap-2 overflow-hidden">
              {/* Quick-Ask Beginner Chips */}
              <div className="shrink-0 flex flex-col gap-1.5">
                <button
                  disabled={coachLoading}
                  onClick={() =>
                    triggerCoach(
                      lang === 'de'
                        ? 'Was ist mein bester nächster Zug? Sag mir genau, welche Karte und welchen Button ich klicken soll.'
                        : 'What is my best next move? Tell me the exact card and button to click.',
                    )
                  }
                  className="w-full py-2 px-3 rounded-xl bg-gradient-to-r from-cyan-500/25 to-blue-500/25 hover:from-cyan-500/35 hover:to-blue-500/35 border border-cyan-400/50 text-cyan-100 font-bold text-xs flex items-center justify-center gap-1.5 transition disabled:opacity-50"
                >
                  <Sparkles className="w-3.5 h-3.5 text-gold" />
                  {coachLoading
                    ? lang === 'de' ? 'Coach analysiert dein Spielfeld...' : 'Coach is analyzing your board...'
                    : lang === 'de' ? 'Was soll ich jetzt tun?' : 'What should I do now?'}
                </button>
                <div className="grid grid-cols-2 gap-1.5">
                  <button
                    disabled={coachLoading}
                    onClick={() =>
                      triggerCoach(
                        lang === 'de'
                          ? `Erkläre einfach, was ${isPvP ? opponentLabel : 'der Bot'} gerade gemacht hat und ob Gefahr droht.`
                          : `Explain simply what ${isPvP ? opponentLabel : 'the Bot'} just did and if I am in danger.`,
                      )
                    }
                    className="py-1.5 px-2 rounded-lg bg-abyss hover:bg-slate-800 border border-borderline text-[11px] text-slate-300 font-medium truncate disabled:opacity-50"
                  >
                    {lang === 'de'
                      ? `Was tat ${isPvP ? opponentLabel : 'der Bot'}?`
                      : `What did ${isPvP ? opponentLabel : 'Bot'} do?`}
                  </button>
                  <button
                    disabled={coachLoading}
                    onClick={() =>
                      triggerCoach(
                        lang === 'de'
                          ? 'Erkläre meine Handkarten und wie meine beste Kombo (inkl. Extra Deck) funktioniert.'
                          : 'Explain my hand cards and how my best combo (including Extra Deck) works.',
                      )
                    }
                    className="py-1.5 px-2 rounded-lg bg-abyss hover:bg-slate-800 border border-borderline text-[11px] text-slate-300 font-medium truncate disabled:opacity-50"
                  >
                    {lang === 'de' ? 'Meine Kombo?' : 'My combo?'}
                  </button>
                </div>
              </div>

              {/* Coach Responses (newest on top with #counter, timestamp, NEU badge + live cooking spinner!) */}
              <div className="flex-1 min-h-0 overflow-y-auto space-y-2 pr-0.5">
                {coachLoading && (
                  <div className="rounded-xl bg-amber-950/45 border border-gold/60 p-3 text-xs space-y-1.5 animate-pulse">
                    <div className="flex items-center justify-between gap-2">
                      <span className="inline-flex items-center gap-1.5 font-bold text-gold">
                        <Loader2 className="w-3.5 h-3.5 animate-spin" />
                        {lang === 'de' ? 'KI-Coach denkt nach...' : 'AI Coach is cooking...'}
                      </span>
                      <span className="text-[10px] font-mono text-amber-300/80">
                        #{nextCoachIdRef.current}
                      </span>
                    </div>
                    {coachPendingQ && (
                      <div className="text-[11px] text-slate-300 italic truncate">{coachPendingQ}</div>
                    )}
                    <div className="flex items-center gap-1 pt-0.5">
                      <span className="w-1.5 h-1.5 rounded-full bg-gold animate-bounce" />
                      <span
                        className="w-1.5 h-1.5 rounded-full bg-cyanfx animate-bounce"
                        style={{ animationDelay: '150ms' }}
                      />
                      <span
                        className="w-1.5 h-1.5 rounded-full bg-emerald-400 animate-bounce"
                        style={{ animationDelay: '300ms' }}
                      />
                    </div>
                  </div>
                )}

                {coachHistory.length === 0 && !coachLoading ? (
                  <div className="rounded-xl bg-abyss/70 border border-borderline p-3 text-xs text-slate-400 leading-relaxed space-y-1.5">
                    <div className="font-bold text-cyan-300">
                      {lang === 'de' ? 'Dein persönlicher Duell-Assistent' : 'Your Personal Duel Coach'}
                    </div>
                    <p>
                      {lang === 'de'
                        ? 'Der KI-Coach liest alle deine Handkarten, dein Extra Deck, das gegnerische Feld und genau deine aktuell legalen Züge — und sagt dir Schritt für Schritt, was du klicken kannst.'
                        : 'The AI Coach reads your full hand, Extra Deck, opponent field, and exact currently legal moves — giving you step-by-step click instructions.'}
                    </p>
                  </div>
                ) : (
                  coachHistory.map((item, idx) => {
                    const isNewest = idx === 0 && !coachLoading;
                    return (
                      <div
                        key={item.id}
                        className={`rounded-xl border p-2.5 text-xs space-y-1.5 transition ${
                          isNewest
                            ? 'bg-cyan-950/60 border-cyanfx/70 shadow-glow'
                            : 'bg-cyan-950/25 border-borderline/70 opacity-80'
                        }`}
                      >
                        <div className="flex items-center justify-between gap-2 text-[10px]">
                          <div className="flex items-center gap-1.5">
                            <span className="px-1.5 py-0.2 rounded bg-obsidian border border-borderline font-mono font-bold text-cyanfx">
                              #{item.id}
                            </span>
                            {isNewest && (
                              <span className="px-1.5 py-0.2 rounded bg-emerald-500/25 border border-emerald-400/50 text-emerald-300 font-black">
                                {lang === 'de' ? 'NEU' : 'NEW'}
                              </span>
                            )}
                          </div>
                          <span className="font-mono text-slate-400">
                            {t('turn', lang)} {item.turn} • {item.time}
                          </span>
                        </div>
                        <div className="text-[11px] font-bold text-slate-300 leading-snug">{item.q}</div>
                        <CoachAdviceView text={item.a} />
                      </div>
                    );
                  })
                )}
              </div>

              {/* Free Question Input */}
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  if (coachInput.trim() && !coachLoading) triggerCoach(coachInput);
                }}
                className="shrink-0 flex gap-1.5"
              >
                <input
                  value={coachInput}
                  onChange={(e) => setCoachInput(e.target.value)}
                  placeholder={lang === 'de' ? 'Eigene Frage stellen...' : 'Ask anything...'}
                  className="flex-1 min-w-0 px-2.5 py-1.5 rounded-lg bg-obsidian border border-borderline text-xs text-white placeholder:text-slate-500 focus:outline-none focus:border-cyanfx"
                />
                <button
                  type="submit"
                  disabled={coachLoading || !coachInput.trim()}
                  aria-label={lang === 'de' ? 'Frage senden' : 'Send question'}
                  className="px-2.5 py-1.5 rounded-lg bg-cyan-500 disabled:opacity-40 hover:bg-cyan-400 text-obsidian font-bold"
                >
                  <Send className="w-3.5 h-3.5" />
                </button>
              </form>
            </div>
            )
          ) : (
            <div className="flex-1 min-h-0 overflow-y-auto p-2.5 space-y-1.5 text-xs">
              {(state.recent_logs || []).slice().reverse().map((l) => (
                <div
                  key={l.id}
                  onMouseEnter={(e) => l.card_code && previewInspect(l.card_code, undefined, e)}
                  onMouseLeave={hideHoverInspector}
                  onClick={() => {
                    if (l.card_code) {
                      pinInspect(l.card_code);
                    }
                  }}
                  className={`px-2.5 py-1.5 rounded-lg border ${
                    l.kind === 'negate'
                      ? 'bg-rose-950/60 border-rose-500/70 text-rose-200 font-semibold'
                      : l.kind === 'turn'
                        ? 'bg-amber-950/35 border-amber-700/50 text-gold font-bold'
                        : l.kind === 'damage'
                          ? 'bg-rose-950/35 border-rose-800/50 text-rose-200'
                          : l.kind === 'chain'
                            ? 'bg-cyan-950/35 border-cyan-800/50 text-cyan-200'
                            : 'bg-abyss/70 border-borderline/60 text-slate-300'
                  } ${l.card_code ? 'cursor-pointer hover:border-cyanfx' : ''}`}
                >
                  <span className="text-[10px] font-mono text-slate-500 mr-1.5">
                    T{l.turn} {l.phase}
                  </span>
                  {lang === 'de' ? l.text_de : l.text_en}
                </div>
              ))}
            </div>
          )}
        </aside>
        )}
      </div>

      {/* Card Action Menu Popup (Visual Card Grid for Extra Deck / GY, compact action list for single card) */}
      {actionMenu && (
        <div
          className={`fixed inset-0 z-30 bg-black/45 flex items-center justify-center p-4 ${
            inspectorPinned ? 'lg:pl-[332px] xl:pl-[368px]' : ''
          }`}
          onClick={() => setActionMenu(null)}
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className={`w-full ${actionMenu.grid ? 'max-w-2xl' : 'max-w-sm'} max-h-[82vh] flex flex-col rounded-2xl bg-panel border border-gold/50 p-4 space-y-3 shadow-2xl overflow-hidden`}
          >
            {actionMenu.disabled && (
              <div className="rounded-xl bg-rose-950/85 border border-rose-500/80 px-3 py-2 text-xs text-rose-100 flex items-start gap-2">
                <Ban className="w-4 h-4 text-rose-400 shrink-0 mt-0.5" />
                <div>
                  <div className="font-black text-rose-300">
                    {lang === 'de' ? 'Achtung: Effekte sind aktuell annulliert!' : 'Warning: Effects are currently negated!'}
                  </div>
                  <div className="text-[11px] text-rose-200/90 leading-snug mt-0.5">
                    {lang === 'de'
                      ? 'Wenn du den Effekt jetzt aktivierst, passiert beim Auflösen nichts (Kosten werden trotzdem gezahlt).'
                      : 'If you activate this effect now, it will resolve without effect (costs are still paid).'}
                  </div>
                </div>
              </div>
            )}
            <div className="flex items-center gap-3 shrink-0">
              {!actionMenu.grid && actionMenu.code > 0 && (
                <img src={cardArtUrl(actionMenu.code, 'small')} alt="" className="w-12 h-16 rounded object-cover" />
              )}
              <div className="flex-1 min-w-0">
                <div className="font-bold text-white text-sm truncate">{actionMenu.title}</div>
                <div className="text-xs text-slate-400">
                  {actionMenu.grid
                    ? lang === 'de'
                      ? 'Fahre über eine Karte für Details links — klicke zum Spezialbeschwören / Aktivieren:'
                      : 'Hover any card to inspect details on the left — click to Summon / Activate:'
                    : lang === 'de'
                      ? 'Wähle eine Aktion:'
                      : 'Choose an action:'}
                </div>
              </div>
              {!actionMenu.grid && actionMenu.code > 0 && (
                <button
                  type="button"
                  onClick={() => {
                    setInspectCard({ code: actionMenu.code });
                    setMobilePanel('inspector');
                  }}
                  className="lg:hidden px-2.5 py-1 rounded-lg bg-cyan-950/80 border border-cyanfx/60 text-cyan-200 text-xs font-bold shrink-0"
                >
                  Info
                </button>
              )}
              <button
                onClick={() => setActionMenu(null)}
                aria-label={lang === 'de' ? 'Schließen' : 'Close'}
                className="text-slate-400 hover:text-white p-1"
              >
                <X className="w-4 h-4" />
              </button>
            </div>

            {actionMenu.grid ? (
              <div className="overflow-y-auto space-y-3 pr-1">
                <div className="grid grid-cols-3 sm:grid-cols-4 gap-2.5">
                  {actionMenu.actions.map((a, idx) => (
                    <button
                      key={idx}
                      onMouseEnter={(e) => a.code && previewInspect(a.code, undefined, e)}
                      onMouseLeave={hideHoverInspector}
                      onClick={() => {
                        setActionMenu(null);
                        onAction({ cmd: a.cmd, index: a.index });
                      }}
                      className="group relative rounded-xl bg-abyss hover:bg-cyan-950/60 border border-cyan-500/60 hover:border-gold p-1.5 text-left transition flex flex-col gap-1"
                    >
                      <div className="relative aspect-[59/86] rounded-lg overflow-hidden bg-slate-900">
                        {a.code ? (
                          <>
                            <img src={cardArtUrl(a.code, 'small')} alt="" className="w-full h-full object-cover" />
                            {foilOn && (
                              <span className={`foil-overlay foil-mini ${getCardRarity(a.code).foilClass}`} />
                            )}
                          </>
                        ) : null}
                        <kbd className="absolute top-1 left-1 px-1.5 py-0.2 rounded bg-obsidian/90 border border-cyanfx/70 text-[10px] font-mono font-bold text-cyanfx">
                          {idx + 1}
                        </kbd>
                        {(a.copies || 1) > 1 && (
                          <span className="absolute top-1 right-1 px-1.5 py-0.2 rounded bg-gold text-obsidian text-[10px] font-black">
                            ×{a.copies}
                          </span>
                        )}
                      </div>
                      <div className="text-[11px] font-bold text-white leading-tight line-clamp-2">
                        {a.label}
                      </div>
                      <div className="text-[10px] font-bold text-cyanfx">
                        {a.cmd === 'spsummon' ? t('spsummon', lang) : t('activate', lang)}
                      </div>
                      {a.effectText && (
                        <div className="text-[9px] text-slate-300 leading-tight line-clamp-2">{a.effectText}</div>
                      )}
                    </button>
                  ))}
                </div>

                {/* Also allow viewing remaining non-playable cards in the Extra Deck / GY */}
                {actionMenu.allCards && actionMenu.allCards.length > 0 && (
                  <div className="pt-2 border-t border-borderline/70 flex justify-end">
                    <button
                      onClick={() => {
                        const cards = actionMenu.allCards || [];
                        const title = actionMenu.title;
                        setActionMenu(null);
                        setPileModal({ title, cards });
                      }}
                      className="text-xs text-slate-400 hover:text-gold underline"
                    >
                      {lang === 'de'
                        ? `Alle ${actionMenu.allCards.length} Karten im ${actionMenu.title} ansehen`
                        : `View all ${actionMenu.allCards.length} cards in ${actionMenu.title}`}
                    </button>
                  </div>
                )}
              </div>
            ) : (
              <div className="space-y-2">
                {actionMenu.actions.map((a, idx) => (
                  <button
                    key={idx}
                    onClick={() => {
                      setActionMenu(null);
                      onAction({ cmd: a.cmd, index: a.index });
                    }}
                    className={`w-full py-2.5 px-3 rounded-xl font-bold text-xs transition hover:brightness-110 flex items-center justify-between gap-2 ${a.accent}`}
                  >
                    <kbd className="px-1.5 py-0.5 rounded bg-black/20 text-[10px] font-mono">{idx + 1}</kbd>
                    <span className="flex-1 text-center">{a.label}</span>
                    <span className="w-4" />
                  </button>
                ))}
              </div>
            )}
          </div>
        </div>
      )}

      {/* Graveyard / Banished / Extra Pile Viewer */}
      {pileModal && (
        <div
          className={`fixed inset-0 z-30 bg-black/50 flex items-center justify-center p-4 ${
            inspectorPinned ? 'lg:pl-[332px] xl:pl-[368px]' : ''
          }`}
          onClick={() => setPileModal(null)}
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="w-full max-w-2xl max-h-[75vh] flex flex-col rounded-2xl bg-panel border border-borderline overflow-hidden"
          >
            <div className="px-4 py-3 bg-abyss border-b border-borderline flex items-center justify-between">
              <span className="font-bold text-sm text-white">
                {pileModal.title} ({pileModal.cards.length})
              </span>
              <button
                onClick={() => setPileModal(null)}
                aria-label={lang === 'de' ? 'Schließen' : 'Close'}
                className="text-slate-400 hover:text-white"
              >
                <X className="w-4 h-4" />
              </button>
            </div>
            <div className="p-4 overflow-y-auto grid grid-cols-3 sm:grid-cols-5 gap-2.5">
              {pileModal.cards.map((c, idx) => (
                <button
                  key={idx}
                  onMouseEnter={(e) => c.code && previewInspect(c.code, c, e)}
                  onMouseLeave={hideHoverInspector}
                  onClick={() => {
                    if (c.code) {
                      pinInspect(c.code, c);
                    }
                    setPileModal(null);
                  }}
                  className="text-left rounded-lg bg-abyss hover:border-gold border border-borderline p-1 transition"
                >
                  <img
                    src={cardArtUrl(c.code, 'small')}
                    alt=""
                    loading="lazy"
                    decoding="async"
                    className="w-full aspect-[59/86] object-cover rounded"
                  />
                  <div className="text-[10px] truncate mt-1 text-slate-200">
                    {lang === 'de' ? c.name_de : c.name_en}
                  </div>
                </button>
              ))}
              {pileModal.cards.length === 0 && (
                <div className="col-span-full text-center text-slate-400 text-xs py-8">
                  {lang === 'de' ? 'Leer' : 'Empty'}
                </div>
              )}
            </div>
          </div>
        </div>
      )}

      {/* Mobile Inspector Bottom Sheet (ergonomic one-handed S26 Ultra view!) */}
      {mobilePanel === 'inspector' && (
        <div
          className="lg:hidden fixed inset-0 z-40 bg-black/65 backdrop-blur-[2px] flex items-end justify-center"
          onClick={() => setMobilePanel('none')}
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="w-full max-w-lg h-[78dvh] bg-panel border-t border-gold/50 rounded-t-2xl flex flex-col shadow-2xl safe-bottom overflow-hidden"
          >
            <div className="pt-2 pb-1 flex justify-center shrink-0">
              <div className="w-10 h-1 rounded-full bg-slate-600" />
            </div>
            <div className="px-4 py-2 bg-abyss/80 border-b border-borderline flex justify-between items-center shrink-0">
              <span className="font-bold text-xs text-gold uppercase tracking-wider">{t('cardInspector', lang)}</span>
              <button
                type="button"
                onClick={() => setMobilePanel('none')}
                className="px-2.5 py-1 rounded-lg bg-slate-800 hover:bg-slate-700 text-slate-200 text-xs font-bold flex items-center gap-1"
              >
                <X className="w-3.5 h-3.5" />
                {lang === 'de' ? 'Schließen' : 'Close'}
              </button>
            </div>
            <div className="flex-1 min-h-0 overflow-hidden">
              <CardInspector
                cardId={inspectCard?.code || null}
                liveCard={inspectCard?.live}
                lang={lang}
                beginnerHelp={beginnerHelp}
                onOpenRules={onOpenRules}
              />
            </div>
          </div>
        </div>
      )}

      {/* Mobile KI-Coach & Duel Log Drawer */}
      {mobilePanel === 'log' && (
        <div className="lg:hidden fixed inset-0 z-30 bg-black/60 flex justify-end" onClick={() => setMobilePanel('none')}>
          <div
            onClick={(e) => e.stopPropagation()}
            className="w-[90vw] max-w-sm h-full bg-panel border-l border-borderline flex flex-col"
          >
            <div className="px-3 py-2.5 bg-abyss border-b border-borderline flex justify-between items-center">
              <div className="flex items-center gap-2 text-xs font-bold">
                {allowCoach && (
                  <>
                    <button
                      onClick={() => setRightTab('coach')}
                      className={rightTab === 'coach' ? 'text-cyan-300' : 'text-slate-400'}
                    >
                      ✨ {lang === 'de' ? 'KI-Coach' : 'AI Coach'}
                    </button>
                    <span className="text-slate-600">|</span>
                  </>
                )}
                <button
                  onClick={() => setRightTab('log')}
                  className={rightTab === 'log' || !allowCoach ? 'text-gold' : 'text-slate-400'}
                >
                  {t('duelLog', lang)} ({(state.recent_logs || []).length})
                </button>
              </div>
              <button
                onClick={() => setMobilePanel('none')}
                aria-label={lang === 'de' ? 'Schließen' : 'Close'}
              >
                <X className="w-4 h-4" />
              </button>
            </div>
            {rightTab === 'coach' && allowCoach ? (
              <div className="flex-1 flex flex-col min-h-0 p-2.5 gap-2">
                <button
                  disabled={coachLoading}
                  onClick={() =>
                    triggerCoach(
                      lang === 'de'
                        ? 'Was ist mein bester nächster Zug? Sag mir genau, welche Karte und welchen Button ich klicken soll.'
                        : 'What is my best next move? Tell me the exact card and button to click.',
                    )
                  }
                  className="w-full py-2 px-3 rounded-xl bg-gradient-to-r from-cyan-600/35 to-amber-500/25 border border-cyan-500/50 text-cyan-100 text-xs font-bold flex items-center justify-center gap-1.5"
                >
                  <Sparkles className="w-3.5 h-3.5 text-gold" />
                  {lang === 'de' ? 'Was soll ich jetzt tun?' : 'What should I do now?'}
                </button>
                <div className="flex-1 overflow-y-auto space-y-2 text-xs">
                  {coachLoading && (
                    <div className="rounded-xl bg-cyan-950/50 border border-cyan-500/50 p-2.5 flex items-center gap-2">
                      <Loader2 className="w-4 h-4 animate-spin text-gold shrink-0" />
                      <span className="text-cyan-100">{lang === 'de' ? 'KI-Coach denkt nach…' : 'AI Coach thinking…'}</span>
                    </div>
                  )}
                  {coachHistory.map((item) => (
                    <div key={item.id} className="rounded-xl bg-abyss border border-borderline p-2.5 space-y-1">
                      <div className="text-[10px] text-slate-400">
                        #{item.id} • {t('turn', lang)} {item.turn} • {item.time}
                      </div>
                      <CoachAdviceView text={item.a} />
                    </div>
                  ))}
                </div>
              </div>
            ) : rightTab === 'coach' && !allowCoach ? (
              <div className="flex-1 flex flex-col items-center justify-center p-6 text-center gap-2 text-xs text-slate-400">
                <Sparkles className="w-6 h-6 text-slate-600" />
                <div className="font-bold text-slate-200">
                  {lang === 'de' ? 'KI-Coach im PvP deaktiviert' : 'AI Coach disabled in PvP'}
                </div>
                <p>
                  {lang === 'de'
                    ? 'Für faire PvP-Duelle ist der KI-Coach standardmäßig aus. Der Host kann im Warteraum „Lern-PvP“ aktivieren.'
                    : 'AI Coach is off by default for fair PvP duels. The host can enable Learning PvP in the waiting room.'}
                </p>
              </div>
            ) : (
              <div className="flex-1 overflow-y-auto p-2.5 space-y-1.5 text-xs">
                {[...(state.recent_logs || [])].reverse().map((l) => (
                  <div
                    key={l.id}
                    onClick={() => {
                      if (l.card_code) {
                        setInspectCard({ code: l.card_code });
                        if (typeof window !== 'undefined' && window.innerWidth < 1024) {
                          setMobilePanel('inspector');
                        }
                      }
                    }}
                    className={`px-2 py-1.5 rounded-lg border border-borderline/60 bg-abyss/70 text-slate-200 ${
                      l.card_code ? 'cursor-pointer hover:border-cyanfx' : ''
                    }`}
                  >
                    <span className="text-[10px] font-mono text-slate-500 mr-1.5">T{l.turn} {l.phase}</span>
                    {lang === 'de' ? l.text_de : l.text_en}
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}

      {/* Victory / Defeat Overlay */}
      {state.winner !== undefined && state.winner !== null && (
        <div className="fixed inset-0 z-50 bg-black/75 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="w-full max-w-md rounded-2xl bg-panel border border-gold/60 p-6 text-center space-y-4 shadow-2xl">
            <div className="w-16 h-16 mx-auto rounded-2xl bg-gold/15 border border-gold/50 flex items-center justify-center text-gold">
              <Trophy className="w-9 h-9" />
            </div>
            {isPvP && pvpRoom?.match_format === 'bo3' && (
              <div className="inline-flex items-center gap-2 px-3 py-1 rounded-full bg-obsidian border border-gold/50 text-xs font-mono font-black text-gold">
                <span>BEST OF 3</span>
                <span className="text-cyanfx">{pvpRoom.series_wins?.[0] ?? 0}</span>
                <span className="text-slate-500">:</span>
                <span className="text-rose-400">{pvpRoom.series_wins?.[1] ?? 0}</span>
              </div>
            )}
            <h2 className="text-2xl font-black text-white">
              {isPvP && pvpRoom?.match_format === 'bo3' && pvpRoom.series_winner != null
                ? pvpRoom.series_winner === 0
                  ? lang === 'de' ? 'MATCH-SIEG (Bo3)!' : 'MATCH VICTORY (Bo3)!'
                  : lang === 'de' ? 'MATCH VERLOREN (Bo3)' : 'MATCH DEFEAT (Bo3)'
                : state.winner === 0
                  ? lang === 'de' ? 'SIEG!' : 'VICTORY!'
                  : state.winner === 1
                    ? lang === 'de' ? 'NIEDERLAGE' : 'DEFEAT'
                    : lang === 'de' ? 'UNENTSCHIEDEN' : 'DRAW'}
            </h2>
            <p className="text-sm text-slate-300">
              {lang === 'de' ? state.win_reason_de : state.win_reason_en}
            </p>
            {isPvP && pvpRoom && (
              <div className="text-xs text-cyan-200 space-y-1">
                {pvpRoom.status === 'between_games' && (
                  <div className="text-amber-200/90">
                    {pvpRoom.match_format === 'bo3' && (pvpRoom.game_number || 1) < 3
                      ? lang === 'de'
                        ? `Spiel ${(pvpRoom.game_number || 1) + 1} von 3 — der Verlierer der Vorrunde darf anfangen!`
                        : `Game ${(pvpRoom.game_number || 1) + 1} of 3 — loser of the previous game goes first!`
                      : lang === 'de'
                        ? 'Nächstes Spiel (Entscheidung)!'
                        : 'Next Game (Tiebreaker)!'}
                  </div>
                )}
                {pvpRoom.seats[1 - pvpRoom.my_seat]?.rematch_want
                  ? lang === 'de'
                    ? `${opponentLabel} ist bereit!`
                    : `${opponentLabel} is ready!`
                  : pvpRoom.seats[pvpRoom.my_seat]?.rematch_want
                    ? lang === 'de'
                      ? `Warte auf ${opponentLabel}…`
                      : `Waiting for ${opponentLabel}…`
                    : null}
              </div>
            )}
            <div className="flex gap-3 justify-center pt-2">
              <button
                onClick={onRematch}
                className="px-5 py-2.5 rounded-xl bg-amber-500 hover:bg-amber-400 text-obsidian font-extrabold text-sm"
              >
                {isPvP && pvpRoom?.status === 'between_games'
                  ? pvpRoom.seats[pvpRoom.my_seat]?.rematch_want
                    ? lang === 'de'
                      ? 'Bereit für nächstes Spiel ✓'
                      : 'Ready for Next Game ✓'
                    : pvpRoom.match_format === 'bo3' && (pvpRoom.game_number || 1) < 3
                      ? lang === 'de'
                        ? `Nächstes Spiel (${(pvpRoom.game_number || 1) + 1}/3)`
                        : `Next Game (${(pvpRoom.game_number || 1) + 1}/3)`
                      : lang === 'de'
                        ? 'Nächstes Spiel (Entscheidung)'
                        : 'Next Game (Tiebreaker)'
                  : isPvP && pvpRoom?.seats[pvpRoom.my_seat]?.rematch_want
                    ? lang === 'de'
                      ? 'Revanche angefragt ✓'
                      : 'Rematch Requested ✓'
                    : t('rematch', lang)}
              </button>
              <button
                onClick={onBackLobby}
                className="px-5 py-2.5 rounded-xl bg-slate-800 hover:bg-slate-700 border border-borderline text-slate-200 font-semibold text-sm"
              >
                {t('backLobby', lang)}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};

const renderBoldInline = (txt: string) =>
  txt.split(/(\*\*[^*]+\*\*)/g).map((seg, i) =>
    seg.startsWith('**') && seg.endsWith('**') ? (
      <strong key={i} className="text-gold font-extrabold">
        {seg.slice(2, -2)}
      </strong>
    ) : (
      <React.Fragment key={i}>{seg}</React.Fragment>
    ),
  );

/** Renders KI-Coach responses as crisp numbered step cards + highlighted Plan / Alternative / Tip callouts. */
const CoachAdviceView: React.FC<{ text: string }> = ({ text }) => {
  const lines = text
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter(Boolean);

  return (
    <div className="space-y-1.5 text-xs leading-snug">
      {lines.map((raw, idx) => {
        // Strip leading markdown bullets if combined with numbered steps
        const clean = raw.replace(/^[-•]\s*/, '');

        // Numbered step: "1. ...", "2) ..."
        const stepMatch = clean.match(/^(\d+)[.)]\s+(.*)$/);
        if (stepMatch) {
          return (
            <div
              key={idx}
              className="flex items-start gap-2 rounded-lg bg-obsidian/85 border border-cyan-500/35 px-2.5 py-2 shadow-sm"
            >
              <span className="shrink-0 w-5 h-5 rounded-full bg-amber-500 text-obsidian font-black text-[11px] flex items-center justify-center mt-0.5 shadow">
                {stepMatch[1]}
              </span>
              <div className="min-w-0 flex-1 text-slate-100 leading-relaxed">
                {renderBoldInline(stepMatch[2])}
              </div>
            </div>
          );
        }

        // Labeled callout: Plan:, Situation:, Alternative:, Tipp:/Tip:, Empfehlung: (strips both **Plan:** and **Plan**:)
        const labelMatch = clean.match(
          /^\*{0,2}(Plan|Situation|Was passiert gerade\??|Empfehlung|Bester Zug|Best Move|Alternative|Tipp|Tip)\*{0,2}:?\*{0,2}\s*(.*)$/i,
        );
        if (labelMatch) {
          const tag = labelMatch[1].replace(/\?$/, '');
          const body = labelMatch[2].trim();
          const low = tag.toLowerCase();
          if (low === 'tipp' || low === 'tip') {
            return (
              <div
                key={idx}
                className="rounded-lg bg-amber-950/40 border border-gold/40 px-2.5 py-1.5 text-[11px] text-amber-100"
              >
                <span className="font-black uppercase text-[10px] text-gold mr-1.5">{tag}:</span>
                {renderBoldInline(body)}
              </div>
            );
          }
          if (low === 'alternative') {
            if (/^(keine|none|nicht|n\/a|-)/i.test(body)) return null;
            return (
              <div
                key={idx}
                className="rounded-lg bg-purple-950/35 border border-purple-400/40 px-2.5 py-1.5 text-[11px] text-purple-100"
              >
                <span className="font-black uppercase text-[10px] text-purple-300 mr-1.5">{tag}:</span>
                {renderBoldInline(body)}
              </div>
            );
          }
          return (
            <div
              key={idx}
              className="rounded-lg bg-cyan-950/50 border border-cyan-500/30 px-2.5 py-1.5 text-cyan-100"
            >
              <span className="font-black uppercase text-[10px] text-cyan-300 mr-1.5">{tag}:</span>
              {renderBoldInline(body)}
            </div>
          );
        }

        // Plain fallback line
        return (
          <div key={idx} className="text-slate-200 px-0.5 leading-relaxed">
            {renderBoldInline(clean)}
          </div>
        );
      })}
    </div>
  );
};

const PileBox: React.FC<{
  label: string;
  count: number;
  accent: string;
  glow?: boolean;
  onClick?: () => void;
}> = ({ label, count, accent, glow, onClick }) => (
  <button
    type="button"
    onClick={onClick}
    disabled={!onClick}
    className={`h-full max-h-full aspect-[59/86] max-w-full mx-auto rounded-lg border bg-abyss/80 flex flex-col items-center justify-center gap-0.5 transition ${accent} ${
      glow ? 'playable-glow' : ''
    } ${onClick ? 'hover:bg-slate-800 cursor-pointer' : 'cursor-default opacity-80'}`}
  >
    <span className="text-[9px] sm:text-[10px] font-bold tracking-wider">{label}</span>
    <span className="text-sm sm:text-base font-mono font-black leading-none">{count}</span>
  </button>
);
