import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Ban,
  BookOpen,
  Bot,
  Check,
  Clock,
  Crosshair,
  Flag,
  Info,
  Layers,
  Loader2,
  Music,
  Pause,
  Pin,
  PinOff,
  Play,
  RotateCcw,
  ScrollText,
  Send,
  SkipForward,
  Sparkles,
  Swords,
  Trophy,
  Volume2,
  VolumeX,
  Wifi,
  WifiOff,
  X,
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
}) => {
  const isPvP = state.mode === 'pvp';
  const opponentLabel = isPvP
    ? state.opponent_name || (lang === 'de' ? 'Gegner' : 'Opponent')
    : 'Bot';
  const allowCoach = !isPvP || Boolean(pvpRoom?.allow_coach);
  const [inspectCard, setInspectCard] = useState<{ code: number; live?: CardView } | null>(null);
  const [inspectorHovered, setInspectorHovered] = useState(false);
  const [inspectorPinned, setInspectorPinned] = useState(false);
  const [rightDrawerOpen, setRightDrawerOpen] = useState(false);
  const hoverHideTimerRef = useRef<number | null>(null);

  const cancelHideInspector = () => {
    if (hoverHideTimerRef.current !== null) {
      window.clearTimeout(hoverHideTimerRef.current);
      hoverHideTimerRef.current = null;
    }
  };

  const previewInspect = (code: number, live?: CardView) => {
    if (!code) return;
    cancelHideInspector();
    setInspectCard({ code, live });
    setInspectorHovered(true);
  };

  const scheduleHideInspector = () => {
    cancelHideInspector();
    hoverHideTimerRef.current = window.setTimeout(() => {
      setInspectorHovered(false);
      hoverHideTimerRef.current = null;
    }, 320);
  };

  useEffect(() => () => cancelHideInspector(), []);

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

      // 3. Direct on-board targeting mode: Enter confirms, Esc cancels/undoes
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
          } else if (state.can_undo) {
            setFieldSelected([]);
            onUndo();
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
      if (typeof window !== 'undefined' && window.innerWidth < 1024) {
        // On mobile/tablet, tapping any non-playable card opens the bottom-sheet Card Inspector!
        setMobilePanel('inspector');
      } else {
        // On desktop, clicking a non-playable card pins the floating Left Card Details HUD!
        cancelHideInspector();
        setInspectCard({ code: cv.code, live: cv });
        setInspectorPinned(true);
      }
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
  };
  const p1 = {
    ...rawP1,
    hand: rawP1.hand || [],
    mzone: rawP1.mzone || [],
    szone: rawP1.szone || [],
    grave: rawP1.grave || [],
    banished: rawP1.banished || [],
    extra: rawP1.extra || [],
  };
  const phases = ['DP', 'SP', 'MP1', 'BP', 'MP2', 'EP'];

  const activeChainKeys = useMemo(() => {
    const s = new Set<string>();
    for (const cl of state.chain || []) {
      s.add(`${cl.controller}:${cl.location}:${cl.sequence}`);
    }
    return s;
  }, [state.chain]);

  const desktopInspectorVisible = Boolean(inspectCard && (inspectorHovered || inspectorPinned));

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
        onMouseEnter={() => !cv.hidden && cv.code && previewInspect(cv.code, cv)}
        onMouseLeave={scheduleHideInspector}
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
      {/* Top Control & Status Strip */}
      <div className="landscape-compact-header px-3 py-1.5 bg-abyss border-b border-borderline flex flex-wrap items-center justify-between gap-2 text-xs">
        <div className="flex items-center gap-2 flex-wrap">
          <span className="px-2 py-0.5 rounded bg-panel border border-borderline font-bold text-gold">
            {t('turn', lang)} {state.turn}
          </span>
          <span
            className={`px-2 py-0.5 rounded font-bold ${
              state.turn_player === 0 ? 'bg-cyan-500/20 text-cyan-300' : 'bg-rose-500/20 text-rose-300'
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
          {isPvP && (
            <span
              className={`inline-flex items-center gap-1 px-2 py-0.5 rounded border text-[10px] font-bold ${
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
            <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded border border-gold/50 bg-amber-950/60 text-gold font-mono font-black text-[10px]">
              Bo3 • {pvpRoom.series_wins?.[0] ?? 0}:{pvpRoom.series_wins?.[1] ?? 0}
              <span className="text-amber-200/70 font-sans font-semibold">
                ({lang === 'de' ? `S${pvpRoom.game_number || 1}` : `G${pvpRoom.game_number || 1}`})
              </span>
            </span>
          )}
          {isPvP && turnTimerTotal > 0 && (
            <span
              className={`inline-flex items-center gap-1 px-2 py-0.5 rounded border font-mono font-bold text-[11px] ${
                activeTimerSec <= 15
                  ? 'bg-rose-950 border-rose-400 text-rose-200 animate-pulse'
                  : activeTimerSec <= 30
                    ? 'bg-amber-950 border-gold text-gold'
                    : timerActiveIsMe
                      ? 'bg-cyan-950/60 border-cyan-500/50 text-cyan-200'
                      : 'bg-panel border-borderline text-slate-300'
              }`}
              title={
                timerActiveIsMe
                  ? lang === 'de'
                    ? 'Deine verbleibende Zugzeit'
                    : 'Your remaining turn time'
                  : lang === 'de'
                    ? `Verbleibende Zugzeit von ${opponentLabel}`
                    : `${opponentLabel}'s remaining turn time`
              }
            >
              <Clock className="w-3 h-3" />
              {formatClock(activeTimerSec)}
            </span>
          )}
          {/* Phase Pills */}
          <div className="hidden md:flex items-center gap-1 ml-1">
            {phases.map((ph) => (
              <span
                key={ph}
                className={`px-2 py-0.5 rounded text-[11px] font-bold ${
                  state.phase_name === ph
                    ? 'bg-gold text-obsidian shadow'
                    : 'bg-panel text-slate-500 border border-borderline/60'
                }`}
              >
                {ph}
              </span>
            ))}
          </div>
        </div>

        {/* Pacing, Undo, Chain, Rules Controls */}
        <div className="flex flex-wrap items-center gap-1.5">
          {!isPvP && (
            <>
              <button
                disabled={!state.can_undo}
                onClick={onUndo}
                className="px-2 py-1 rounded-lg bg-panel disabled:opacity-35 hover:bg-slate-800 border border-borderline text-slate-200 flex items-center gap-1"
                title={t('undo', lang)}
              >
                <RotateCcw className="w-3.5 h-3.5 text-cyanfx" />
                <span className="hidden sm:inline">{t('undo', lang)}</span>
              </button>

              <button
                onClick={() => onUpdateSettings({ paused: !state.paused })}
                className={`px-2 py-1 rounded-lg border flex items-center gap-1 ${
                  state.paused
                    ? 'bg-amber-500/20 border-gold text-gold'
                    : 'bg-panel border-borderline text-slate-200 hover:bg-slate-800'
                }`}
              >
                {state.paused ? <Play className="w-3.5 h-3.5" /> : <Pause className="w-3.5 h-3.5" />}
                <span className="hidden sm:inline">{state.paused ? t('resume', lang) : t('pause', lang)}</span>
              </button>

              {state.paused && (
                <button
                  onClick={onStepBot}
                  className="px-2 py-1 rounded-lg bg-cyan-500/20 border border-cyanfx text-cyan-200 flex items-center gap-1"
                >
                  <SkipForward className="w-3.5 h-3.5" /> {t('step', lang)}
                </button>
              )}

              <select
                value={state.speed}
                onChange={(e) => onUpdateSettings({ speed: e.target.value })}
                className="px-2 py-1 rounded-lg bg-panel border border-borderline text-slate-200 text-xs"
                title={t('speed', lang)}
              >
                <option value="slow">🐢 {lang === 'de' ? 'Lernmodus' : 'Slow'}</option>
                <option value="normal">▶ Normal</option>
                <option value="fast">⚡ {lang === 'de' ? 'Schnell' : 'Fast'}</option>
              </select>
            </>
          )}

          <button
            onClick={() => {
              const next =
                state.chain_mode === 'auto' ? 'on' : state.chain_mode === 'on' ? 'off' : 'auto';
              onUpdateSettings({ chain_mode: next });
            }}
            className={`px-2 py-1 rounded-lg border text-[11px] font-semibold ${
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

          <button
            onClick={() => {
              const next = !foilOn;
              setFoilOn(next);
              setFoilEnabled(next);
            }}
            className={`px-2 py-1 rounded-lg border flex items-center gap-1 text-[11px] font-semibold transition ${
              foilOn
                ? 'bg-gradient-to-r from-amber-500/20 via-fuchsia-500/20 to-cyan-500/20 border-gold/60 text-amber-200'
                : 'bg-panel border-borderline text-slate-400 hover:text-white'
            }`}
            title={
              lang === 'de'
                ? 'High-Rarity Holo/Foil (Starlight, QCSR, Ultimate, Secret Rare) an/aus'
                : 'Toggle High-Rarity Holo/Foil (Starlight, QCSR, Ultimate, Secret Rare)'
            }
          >
            <Sparkles className="w-3.5 h-3.5" />
            <span className="hidden xl:inline">Foil</span>
          </button>

          <button
            onClick={() => {
              const next = !musicOn;
              setMusicOn(next);
              duelAudio.setMusicEnabled(next);
            }}
            className={`px-2 py-1 rounded-lg border flex items-center gap-1 text-[11px] font-semibold transition ${
              musicOn
                ? 'bg-cyan-500/20 border-cyanfx text-cyan-200'
                : 'bg-panel border-borderline text-slate-400 hover:text-white'
            }`}
            title={lang === 'de' ? 'Chill Duell-Musik an/aus' : 'Toggle chill battle music'}
          >
            <Music className="w-3.5 h-3.5" />
            <span className="hidden xl:inline">{musicOn ? 'BGM' : 'BGM'}</span>
          </button>

          <button
            onClick={() => {
              const next = !sfxOn;
              setSfxOn(next);
              duelAudio.setSfxEnabled(next);
            }}
            className={`p-1.5 rounded-lg border transition ${
              sfxOn
                ? 'bg-panel border-borderline text-emerald-300 hover:bg-slate-800'
                : 'bg-slate-900 border-slate-700 text-slate-500'
            }`}
            title={lang === 'de' ? 'Sound-Effekte an/aus' : 'Toggle sound effects'}
            aria-label={lang === 'de' ? 'Sound-Effekte an/aus' : 'Toggle sound effects'}
          >
            {sfxOn ? <Volume2 className="w-3.5 h-3.5" /> : <VolumeX className="w-3.5 h-3.5" />}
          </button>

          <button
            onClick={onOpenRules}
            className="px-2 py-1 rounded-lg bg-amber-500/15 hover:bg-amber-500/25 border border-gold/40 text-gold flex items-center gap-1 font-semibold"
          >
            <BookOpen className="w-3.5 h-3.5" />
            <span className="hidden sm:inline">{t('navRules', lang)}</span>
          </button>

          {/* Unified Desktop + Mobile Panel Toggles (Details / Coach / Log) */}
          <button
            type="button"
            onClick={() => {
              if (typeof window !== 'undefined' && window.innerWidth < 1024) {
                setMobilePanel(mobilePanel === 'inspector' ? 'none' : 'inspector');
              } else {
                setInspectorPinned((v) => !v);
              }
            }}
            className={`px-2 py-1 rounded-lg border flex items-center gap-1 font-semibold transition ${
              inspectorPinned || mobilePanel === 'inspector'
                ? 'bg-cyan-500/20 border-cyanfx text-cyan-200'
                : 'bg-panel border-borderline text-cyanfx hover:bg-slate-800'
            }`}
            title={lang === 'de' ? 'Kartendetails anpinnen/schließen (I)' : 'Pin/close Card Details (I)'}
          >
            <Info className="w-3.5 h-3.5" />
            <span className="hidden sm:inline">{lang === 'de' ? 'Details' : 'Info'}</span>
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
              className={`px-2 py-1 rounded-lg border flex items-center gap-1 font-semibold transition ${
                (rightDrawerOpen && rightTab === 'coach') || (mobilePanel === 'log' && rightTab === 'coach')
                  ? 'bg-cyan-500/25 border-cyanfx text-cyan-100 shadow-glow'
                  : 'bg-panel border-borderline text-gold hover:bg-slate-800'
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
            className={`px-2 py-1 rounded-lg border flex items-center gap-1 font-semibold transition ${
              (rightDrawerOpen && rightTab === 'log') || (mobilePanel === 'log' && rightTab === 'log')
                ? 'bg-amber-500/20 border-gold text-gold'
                : 'bg-panel border-borderline text-slate-300 hover:bg-slate-800'
            }`}
            title={lang === 'de' ? 'Duell-Protokoll öffnen/schließen (L)' : 'Open/close Duel Log (L)'}
          >
            <ScrollText className="w-3.5 h-3.5" />
            <span className="hidden md:inline">Log</span>
            <span className="text-[10px] font-mono text-slate-400">({(state.recent_logs || []).length})</span>
          </button>

          <button
            onClick={() => {
              const ok = window.confirm(
                lang === 'de'
                  ? 'Möchtest du dieses Duell wirklich aufgeben?'
                  : 'Are you sure you want to surrender this duel?',
              );
              if (ok) onSurrender();
            }}
            className="p-1.5 rounded-lg bg-rose-950/60 hover:bg-rose-900 border border-rose-800 text-rose-300"
            title={t('surrender', lang)}
            aria-label={t('surrender', lang)}
          >
            <Flag className="w-3.5 h-3.5" />
          </button>
        </div>
      </div>

      {/* Master-Duel Style Full-Viewport Battlefield + Floating Left Details & Right Coach/Log Modules */}
      <div className="flex-1 min-h-0 relative flex flex-col overflow-hidden">
        {/* Main Full-Width Duel Field */}
        <main
          className={`flex-1 min-h-0 w-full duel-mat flex flex-col justify-between px-2 sm:px-4 py-1.5 sm:py-2 overflow-hidden relative gap-1.5 ${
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

          {/* Opponent Header + Larger Hand Fan */}
          <div className="shrink-0 max-w-5xl w-full mx-auto flex items-center justify-between gap-2">
            <div className="relative flex items-center gap-2">
              <span
                className={`px-2.5 py-0.5 rounded-lg border font-mono font-black text-xs sm:text-base transition-colors shadow ${
                  lpDelta.p1 && lpDelta.p1 < 0
                    ? 'bg-rose-600 border-rose-300 text-white shadow-[0_0_16px_rgba(244,63,94,0.9)]'
                    : 'bg-rose-950/85 border-rose-500/55 text-rose-300'
                }`}
              >
                {isPvP ? opponentLabel.toUpperCase() : 'BOT'} LP: {p1.lp}
              </span>
              {lpDelta.p1 !== undefined && (
                <span
                  key={`d1-${lpDelta.key}`}
                  className={`anim-damage pointer-events-none absolute left-2 top-7 font-mono font-black text-lg drop-shadow-lg z-30 ${
                    lpDelta.p1 < 0 ? 'text-rose-400' : 'text-emerald-400'
                  }`}
                >
                  {lpDelta.p1 > 0 ? `+${lpDelta.p1}` : lpDelta.p1} LP
                </span>
              )}
              <span className="text-[11px] sm:text-xs text-slate-400 font-medium">
                Deck {p1.deck_count} • Extra {p1.extra_count} • Hand {p1.hand.length}
              </span>
            </div>
            <div className="flex items-center gap-1 sm:gap-1.5">
              {p1.hand.map((c, idx) => (
                <div
                  key={idx}
                  onMouseEnter={() => !c.hidden && c.code && previewInspect(c.code, c)}
                  onMouseLeave={scheduleHideInspector}
                  onClick={() => !c.hidden && c.code && handleCardClick(c)}
                  className={`w-7 h-10 sm:w-9 sm:h-13 xl:w-11 xl:h-16 rounded-md bg-gradient-to-br from-rose-950 via-stone-900 to-slate-950 border border-rose-700/70 shadow-md overflow-hidden transition-transform ${
                    !c.hidden && c.code > 0 ? 'cursor-pointer hover:scale-110 hover:border-gold' : ''
                  }`}
                >
                  {!c.hidden && c.code > 0 && (
                    <img src={cardArtUrl(c.code, 'small')} alt="" className="w-full h-full object-cover" />
                  )}
                </div>
              ))}
            </div>
          </div>

          {/* 5-Row Master Rule 5 Board Grid — Expanded Master-Duel Centerpiece! */}
          <div className="flex-1 min-h-0 grid grid-rows-5 gap-1.5 sm:gap-2 max-w-4xl xl:max-w-5xl w-full mx-auto">
            {/* Row 1: Opponent Spell/Trap + Piles */}
            <div className="grid grid-cols-7 gap-1 min-h-0 h-full items-center">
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
            <div className="grid grid-cols-7 gap-1 min-h-0 h-full items-center">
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

            {/* Row 3: Extra Monster Zones + Chain Indicator */}
            <div className="grid grid-cols-7 gap-1 min-h-0 h-full items-center">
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
                  <div className="px-2 py-0.5 rounded-lg bg-cyan-500/20 border border-cyanfx text-[10px] font-black text-cyan-200 animate-pulse">
                    CHAIN ×{state.chain.length}
                  </div>
                ) : (
                  <span className="text-[10px] font-bold text-slate-600">{state.phase_name}</span>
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
            <div className="grid grid-cols-7 gap-1 min-h-0 h-full items-center">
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
            <div className="grid grid-cols-7 gap-1 min-h-0 h-full items-center">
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

          {/* Chain Stack Visual Overlay */}
          {state.chain && state.chain.length > 0 && (
            <div className="shrink-0 flex flex-wrap justify-center gap-1.5">
              {state.chain.map((cl) => (
                <div
                  key={cl.link_no}
                  onMouseEnter={() => previewInspect(cl.code)}
                  onMouseLeave={scheduleHideInspector}
                  onClick={() => {
                    previewInspect(cl.code);
                    if (typeof window !== 'undefined' && window.innerWidth >= 1024) setInspectorPinned(true);
                    else setMobilePanel('inspector');
                  }}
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

          {/* Player Bar + Phase Action Buttons + Larger Hand */}
          <div className="shrink-0 max-w-5xl w-full mx-auto pt-1 border-t border-borderline/70 space-y-1">
            <div className="flex flex-wrap items-center justify-between gap-1.5">
              <div className="relative flex items-center gap-2">
                <span
                  className={`px-2.5 py-0.5 rounded-lg border font-mono font-black text-xs sm:text-base transition-colors shadow ${
                    lpDelta.p0 && lpDelta.p0 < 0
                      ? 'bg-rose-600 border-rose-300 text-white shadow-[0_0_16px_rgba(244,63,94,0.9)]'
                      : 'bg-cyan-950/85 border-cyan-500/55 text-cyan-300'
                  }`}
                >
                  LP: {p0.lp}
                </span>
                {lpDelta.p0 !== undefined && (
                  <span
                    key={`d0-${lpDelta.key}`}
                    className={`anim-damage pointer-events-none absolute left-2 -top-6 font-mono font-black text-base drop-shadow-lg z-30 ${
                      lpDelta.p0 < 0 ? 'text-rose-400' : 'text-emerald-400'
                    }`}
                  >
                    {lpDelta.p0 > 0 ? `+${lpDelta.p0}` : lpDelta.p0} LP
                  </span>
                )}
                {extraDeckActions.length > 0 && (
                  <button
                    onClick={() =>
                      openPileActions(t('extraDeck', lang), extraDeckActions, p0.extra, 'bg-cyan-400 text-obsidian')
                    }
                    className="px-2 py-0.5 rounded-md bg-purple-500/25 border border-purple-400 text-purple-200 text-[11px] font-bold playable-glow flex items-center gap-1"
                  >
                    <Layers className="w-3 h-3" /> Extra Deck ({extraDeckActions.length})
                  </button>
                )}
                {gyActions.length > 0 && (
                  <button
                    onClick={() =>
                      openPileActions(t('graveyard', lang), gyActions, p0.grave, 'bg-emerald-400 text-obsidian')
                    }
                    className="px-2 py-0.5 rounded-md bg-amber-500/20 border border-amber-400 text-amber-200 text-[11px] font-bold playable-glow"
                  >
                    GY ({gyActions.length})
                  </button>
                )}
                {banishedActions.length > 0 && (
                  <button
                    onClick={() =>
                      openPileActions(t('banished', lang), banishedActions, p0.banished, 'bg-cyan-400 text-obsidian')
                    }
                    className="px-2 py-0.5 rounded-md bg-cyan-500/20 border border-cyan-400 text-cyan-200 text-[11px] font-bold playable-glow"
                  >
                    RMV ({banishedActions.length})
                  </button>
                )}
              </div>

              {/* Phase Transitions */}
              <div className="flex items-center gap-1.5">
                {isMyIdle && prompt.can_to_bp && (
                  <button
                    onClick={() => onAction({ cmd: 'to_bp' })}
                    className="px-2.5 py-1 rounded-lg bg-rose-600 hover:bg-rose-500 text-white font-bold text-xs flex items-center gap-1 shadow"
                    title="Shortcut: B"
                  >
                    <Swords className="w-3.5 h-3.5" /> {t('toBP', lang)}{' '}
                    <kbd className="hidden sm:inline px-1 rounded bg-black/25 text-[9px] font-mono">B</kbd>
                  </button>
                )}
                {isMyBattle && prompt.can_to_m2 && (
                  <button
                    onClick={() => onAction({ cmd: 'to_m2' })}
                    className="px-2.5 py-1 rounded-lg bg-cyan-600 hover:bg-cyan-500 text-white font-bold text-xs"
                    title="Shortcut: M"
                  >
                    {t('toM2', lang)}{' '}
                    <kbd className="hidden sm:inline px-1 rounded bg-black/25 text-[9px] font-mono">M</kbd>
                  </button>
                )}
                {(isMyIdle && prompt.can_to_ep) || (isMyBattle && prompt.can_to_ep) ? (
                  <button
                    onClick={() => onAction({ cmd: 'to_ep' })}
                    className="px-2.5 py-1 rounded-lg bg-amber-500 hover:bg-amber-400 text-obsidian font-extrabold text-xs shadow"
                    title="Shortcut: E"
                  >
                    {t('toEP', lang)}{' '}
                    <kbd className="hidden sm:inline px-1 rounded bg-black/15 text-[9px] font-mono">E</kbd>
                  </button>
                ) : null}
              </div>
            </div>

            {/* Player Hand Fan — Generous Master-Duel sized cards with smooth lift & hover inspect! */}
            <div className="overflow-x-auto pt-4 pb-0.5">
              <div className="flex items-end gap-2 sm:gap-2.5 w-max mx-auto px-3 h-[108px] sm:h-[128px] xl:h-[146px]">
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
                    onMouseEnter={() => previewInspect(c.code, c)}
                    onMouseLeave={scheduleHideInspector}
                    onClick={() => handleCardClick(c)}
                    className={`relative shrink-0 h-[102px] sm:h-[122px] xl:h-[140px] aspect-[59/86] rounded-lg border-2 transition-transform duration-150 hover:-translate-y-3 hover:scale-105 hover:z-20 ${
                      proactive && beginnerHelp
                        ? 'border-cyanfx playable-glow -translate-y-1.5'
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
            {beginnerHelp && (
              <div className="flex flex-wrap justify-center gap-x-3 gap-y-0.5 text-[10px] text-slate-400 leading-none pb-0.5">
                <span className="flex items-center gap-1">
                  <span className="w-2 h-2 rounded-full bg-cyan-400 inline-block" />
                  {lang === 'de' ? 'Leuchtend = direkt spielbar' : 'Glowing = playable now'}
                </span>
                <span className="flex items-center gap-1">
                  <span className="w-2 h-2 rounded-full bg-amber-600 inline-block" />
                  {lang === 'de' ? 'SET = nur verdeckt' : 'SET = face-down only'}
                </span>
                <span className="hidden sm:inline text-slate-500">
                  Keys: <kbd className="text-slate-300">Enter</kbd>/<kbd className="text-slate-300">Esc</kbd> •{' '}
                  <kbd className="text-slate-300">1–9</kbd> • <kbd className="text-slate-300">B</kbd> BP •{' '}
                  <kbd className="text-slate-300">E</kbd> {lang === 'de' ? 'Ende' : 'End'} •{' '}
                  <kbd className="text-slate-300">I</kbd> Info • <kbd className="text-slate-300">C</kbd> Coach •{' '}
                  <kbd className="text-slate-300">L</kbd> Log
                </span>
              </div>
            )}
          </div>

          {/* Interactive Engine Prompt Modal — automatically offsets away from Floating Left Details & Right Coach so ZERO overlap! */}
          {prompt && (
            <PromptModal
              prompt={prompt}
              state={state}
              lang={lang}
              shortcutsDisabled={shortcutsDisabled}
              inspectorOpen={desktopInspectorVisible}
              rightDrawerOpen={rightDrawerOpen}
              onInspect={(code) => previewInspect(code)}
              onHoverEnd={scheduleHideInspector}
              onSubmit={onAction}
              onUndo={onUndo}
            />
          )}

          {/* Floating Bottom-Right Quick Coach Pill (Desktop when right module is closed) */}
          {!rightDrawerOpen && allowCoach && (
            <button
              type="button"
              onClick={() => {
                setRightTab('coach');
                setRightDrawerOpen(true);
              }}
              className="hidden lg:flex items-center gap-2 fixed lg:absolute right-3 bottom-3 z-20 px-3.5 py-2 rounded-full bg-gradient-to-r from-cyan-950/95 to-abyss/95 hover:from-cyan-900 hover:to-panel border border-cyan-400/60 text-xs font-extrabold text-cyan-100 shadow-2xl backdrop-blur-md transition hover:scale-105"
              title={lang === 'de' ? 'KI-Coach öffnen (C)' : 'Open AI Coach (C)'}
            >
              {coachLoading ? (
                <Loader2 className="w-4 h-4 animate-spin text-gold" />
              ) : (
                <Sparkles className="w-4 h-4 text-gold" />
              )}
              <span>{lang === 'de' ? 'KI-Coach' : 'AI Coach'}</span>
              <kbd className="px-1.5 py-0.2 rounded bg-obsidian/80 border border-borderline text-[10px] font-mono text-slate-300">
                C
              </kbd>
            </button>
          )}
        </main>

        {/* Floating Master-Duel Left Card Details HUD (Desktop hover-popup + pinnable, z-40!) */}
        {desktopInspectorVisible && (
          <aside
            onMouseEnter={cancelHideInspector}
            onMouseLeave={scheduleHideInspector}
            className="hidden lg:flex absolute left-2.5 top-2.5 bottom-2.5 w-[315px] xl:w-[350px] z-40 flex-col rounded-2xl bg-panel/95 backdrop-blur-md border border-gold/45 shadow-[0_18px_55px_rgba(0,0,0,0.75)] overflow-hidden"
          >
            <div className="px-3 py-2 border-b border-borderline bg-abyss/90 flex items-center justify-between gap-2 shrink-0">
              <span className="text-[11px] font-extrabold text-gold uppercase tracking-wider flex items-center gap-1.5">
                <Info className="w-3.5 h-3.5" />
                {t('cardInspector', lang)}
              </span>
              <div className="flex items-center gap-1">
                <button
                  type="button"
                  onClick={() => setInspectorPinned((v) => !v)}
                  className={`px-2 py-0.5 rounded-md border text-[10px] font-bold flex items-center gap-1 transition ${
                    inspectorPinned
                      ? 'bg-gold/20 border-gold text-gold'
                      : 'bg-panel border-borderline text-slate-400 hover:text-white'
                  }`}
                  title={lang === 'de' ? 'Fenster anpinnen (I)' : 'Pin panel (I)'}
                >
                  {inspectorPinned ? <PinOff className="w-3 h-3" /> : <Pin className="w-3 h-3" />}
                  {inspectorPinned ? (lang === 'de' ? 'Angepinnt' : 'Pinned') : 'Pin'}
                </button>
                <button
                  type="button"
                  onClick={() => {
                    cancelHideInspector();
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

        {/* Floating Right KI-Coach & Duel Log Popup Module (Desktop z-40!) */}
        {rightDrawerOpen && (
        <aside className="hidden lg:flex absolute right-2.5 top-2.5 bottom-2.5 w-[355px] xl:w-[395px] z-40 flex-col rounded-2xl bg-panel/95 backdrop-blur-md border border-cyan-500/45 shadow-[0_18px_55px_rgba(0,0,0,0.75)] overflow-hidden">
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
                  onMouseEnter={() => l.card_code && previewInspect(l.card_code)}
                  onMouseLeave={scheduleHideInspector}
                  onClick={() => {
                    if (l.card_code) {
                      previewInspect(l.card_code);
                      setInspectorPinned(true);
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
            desktopInspectorVisible ? 'lg:pl-[332px] xl:pl-[368px]' : ''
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
                      onMouseEnter={() => a.code && previewInspect(a.code)}
                      onMouseLeave={scheduleHideInspector}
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
            desktopInspectorVisible ? 'lg:pl-[332px] xl:pl-[368px]' : ''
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
                  onMouseEnter={() => c.code && previewInspect(c.code, c)}
                  onMouseLeave={scheduleHideInspector}
                  onClick={() => {
                    if (c.code) {
                      previewInspect(c.code, c);
                      if (typeof window !== 'undefined' && window.innerWidth < 1024) {
                        setMobilePanel('inspector');
                      } else {
                        setInspectorPinned(true);
                      }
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
    className={`h-full max-h-full aspect-[59/86] max-w-full mx-auto rounded-md border bg-abyss/80 flex flex-col items-center justify-center gap-0.5 transition ${accent} ${
      glow ? 'playable-glow' : ''
    } ${onClick ? 'hover:bg-slate-800 cursor-pointer' : 'cursor-default opacity-80'}`}
  >
    <span className="text-[8px] font-bold tracking-wider">{label}</span>
    <span className="text-xs sm:text-sm font-mono font-black leading-none">{count}</span>
  </button>
);
