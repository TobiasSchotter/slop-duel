import React, { Suspense, lazy, useCallback, useEffect, useRef, useState } from 'react';
import { BookOpen, Globe, Home, Layers, Loader2, Swords, Trophy, User } from 'lucide-react';
import {
  createPvPRoom,
  fetchAuthMe,
  fetchDecks,
  fetchHealth,
  fetchMyStats,
  joinPvPRoom,
  saveCloudFavorites,
} from './api';
import { InstallPwaButton } from './components/InstallPwaButton';
import { DuelLaunchConfig, Lobby } from './components/Lobby';
import type { HumanActionPayload } from './components/PromptModal';
import { appendGuestMatch, clearGuestHistory, loadGuestHistory } from './guestHistory';
import { t } from './i18n';
import { AuthUser, BoardState, Deck, Lang, MatchRecord, PvPRoomView, PvPTimerTick, ResumeState } from './types';

const AuthModal = lazy(() => import('./components/AuthModal').then((m) => ({ default: m.AuthModal })));
const DeckBuilder = lazy(() => import('./components/DeckBuilder').then((m) => ({ default: m.DeckBuilder })));
const DuelArena = lazy(() => import('./components/DuelArena').then((m) => ({ default: m.DuelArena })));
const Regelbuch = lazy(() => import('./components/Regelbuch').then((m) => ({ default: m.Regelbuch })));
const StatsView = lazy(() => import('./components/StatsView').then((m) => ({ default: m.StatsView })));

type Tab = 'duel' | 'decks' | 'stats' | 'rules';
const SAVED_DUEL_KEY = 'slop_duel_saved_session_v1';
const SAVED_PVP_KEY = 'slop_duel_pvp_session_v1';

interface SavedPvP {
  code: string;
  seatToken: string;
  inviteUrl: string;
}

function loadSavedPvP(): SavedPvP | null {
  try {
    const raw = sessionStorage.getItem(SAVED_PVP_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as SavedPvP;
    if (parsed?.code && parsed?.seatToken) return parsed;
  } catch {
    // ignore
  }
  return null;
}

function savePvPSession(s: SavedPvP | null) {
  try {
    if (!s) sessionStorage.removeItem(SAVED_PVP_KEY);
    else sessionStorage.setItem(SAVED_PVP_KEY, JSON.stringify(s));
  } catch {
    // ignore
  }
}

interface SavedDuel {
  config: DuelLaunchConfig;
  resume: ResumeState;
}

function loadSavedDuel(): SavedDuel | null {
  try {
    const raw = localStorage.getItem(SAVED_DUEL_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as SavedDuel;
    if (parsed?.config && typeof parsed?.resume?.seed === 'string' && parsed.resume.seed.length > 0) return parsed;
  } catch {
    // ignore corrupt storage
  }
  return null;
}

function saveDuelSnapshot(config: DuelLaunchConfig, resume?: ResumeState) {
  try {
    if (!resume) {
      localStorage.removeItem(SAVED_DUEL_KEY);
    } else {
      localStorage.setItem(SAVED_DUEL_KEY, JSON.stringify({ config, resume }));
    }
  } catch {
    // ignore storage quota errors
  }
}

class UIErrorBoundary extends React.Component<
  { onReset: () => void; children: React.ReactNode },
  { error: Error | null }
> {
  constructor(props: { onReset: () => void; children: React.ReactNode }) {
    super(props);
    this.state = { error: null };
  }
  static getDerivedStateFromError(error: Error) {
    return { error };
  }
  render() {
    if (this.state.error) {
      return (
        <div className="max-w-xl mx-auto mt-12 p-6 rounded-2xl bg-panel border border-rose-500/60 space-y-3 text-center">
          <h2 className="text-lg font-bold text-rose-300">UI-Fehler / Render Error</h2>
          <p className="text-xs font-mono text-slate-300 break-words">{this.state.error.message}</p>
          <button
            onClick={() => {
              this.setState({ error: null });
              this.props.onReset();
            }}
            className="px-4 py-2 rounded-xl bg-amber-500 text-obsidian font-bold text-xs"
          >
            Zur Lobby zurückkehren
          </button>
        </div>
      );
    }
    return this.props.children;
  }
}

export const App: React.FC = () => {
  const [lang, setLang] = useState<Lang>(() => {
    try {
      return localStorage.getItem('slop_duel_lang_v1') === 'en' ? 'en' : 'de';
    } catch {
      return 'de';
    }
  });
  const toggleLang = () => {
    setLang((cur) => {
      const next: Lang = cur === 'de' ? 'en' : 'de';
      try {
        localStorage.setItem('slop_duel_lang_v1', next);
      } catch {
        // ignore
      }
      return next;
    });
  };
  const [tab, setTab] = useState<Tab>('duel');
  const [beginnerHelp, setBeginnerHelp] = useState(true);
  const [decks, setDecks] = useState<Deck[]>([]);
  const [totalCards, setTotalCards] = useState(14808);

  const [duelState, setDuelState] = useState<BoardState | null>(null);
  const [wsDisconnected, setWsDisconnected] = useState(false);
  const [lastConfig, setLastConfig] = useState<DuelLaunchConfig | null>(null);
  const [rulesDrawer, setRulesDrawer] = useState(false);
  const [toast, setToast] = useState<{ msg: string; tone: 'error' | 'success' } | null>(null);

  // Optional user account & guest local history
  const [authUser, setAuthUser] = useState<AuthUser | null>(null);
  const [googleEnabled, setGoogleEnabled] = useState(false);
  const [authModalOpen, setAuthModalOpen] = useState(false);
  const [cloudFavorites, setCloudFavorites] = useState<string[] | null>(null);
  const [guestHistory, setGuestHistory] = useState<MatchRecord[]>(() => loadGuestHistory());
  const recordedGameKeyRef = useRef<string>('');

  // PvP room & connection state
  const [urlInvite] = useState(() => {
    const sp = new URLSearchParams(window.location.search);
    return {
      code: (sp.get('room') || '').trim().toUpperCase(),
      invite: (sp.get('invite') || '').trim(),
    };
  });
  const [pvpRoom, setPvpRoom] = useState<PvPRoomView | null>(null);
  const [pvpInviteUrl, setPvpInviteUrl] = useState<string>('');
  const [pvpTimer, setPvpTimer] = useState<PvPTimerTick | null>(null);
  const [pvpBusy, setPvpBusy] = useState(false);
  const [pvpError, setPvpError] = useState('');

  const wsRef = useRef<WebSocket | null>(null);
  const pvpWsRef = useRef<WebSocket | null>(null);
  const lastConfigRef = useRef<DuelLaunchConfig | null>(null);
  const langRef = useRef<Lang>(lang);
  langRef.current = lang;
  const duelStateRef = useRef<BoardState | null>(duelState);
  duelStateRef.current = duelState;
  const pendingSnapshotRef = useRef<{ config: DuelLaunchConfig; resume: ResumeState } | null>(null);
  const snapshotTimerRef = useRef<number | null>(null);
  const handleBackLobbyRef = useRef<() => void>(() => {});

  const flushDuelSnapshot = useCallback(() => {
    if (snapshotTimerRef.current !== null) {
      window.clearTimeout(snapshotTimerRef.current);
      snapshotTimerRef.current = null;
    }
    const pending = pendingSnapshotRef.current;
    if (pending) {
      pendingSnapshotRef.current = null;
      saveDuelSnapshot(pending.config, pending.resume);
    }
  }, []);

  const scheduleDuelSnapshot = useCallback(
    (config: DuelLaunchConfig, resume?: ResumeState) => {
      if (!resume) {
        if (snapshotTimerRef.current !== null) {
          window.clearTimeout(snapshotTimerRef.current);
          snapshotTimerRef.current = null;
        }
        pendingSnapshotRef.current = null;
        saveDuelSnapshot(config, undefined);
        return;
      }
      pendingSnapshotRef.current = { config, resume };
      if (snapshotTimerRef.current !== null) {
        window.clearTimeout(snapshotTimerRef.current);
      }
      snapshotTimerRef.current = window.setTimeout(() => {
        snapshotTimerRef.current = null;
        const p = pendingSnapshotRef.current;
        if (p) {
          pendingSnapshotRef.current = null;
          saveDuelSnapshot(p.config, p.resume);
        }
      }, 600);
    },
    [],
  );

  useEffect(() => {
    const onPageHide = () => flushDuelSnapshot();
    window.addEventListener('pagehide', onPageHide);
    return () => {
      window.removeEventListener('pagehide', onPageHide);
      flushDuelSnapshot();
    };
  }, [flushDuelSnapshot]);

  const loadDecks = useCallback(() => {
    fetchDecks().then(setDecks).catch(() => {});
  }, []);

  useEffect(() => {
    loadDecks();
    fetchHealth()
      .then((h) => {
        if (h.cards) setTotalCards(h.cards);
      })
      .catch(() => {});
    fetchAuthMe()
      .then((me) => {
        setAuthUser(me.user);
        setGoogleEnabled(Boolean(me.google_enabled));
        if (me.user) {
          fetchMyStats()
            .then((s) => {
              if (Array.isArray(s.favorites)) {
                setCloudFavorites(s.favorites);
              }
            })
            .catch(() => {});
        }
      })
      .catch(() => {});
  }, [loadDecks]);

  // Record finished matches to local guest history when playing without an account
  // (Logged-in users' matches are automatically recorded server-side in SQLite!)
  useEffect(() => {
    if (!duelState || duelState.winner == null || authUser) return;
    const isPvP = duelState.mode === 'pvp';
    // In PvP Bo3, record once the entire series completes (or per Bo1 game)
    if (isPvP && pvpRoom?.match_format === 'bo3' && pvpRoom.series_winner == null) return;
    const key = `${isPvP ? pvpRoom?.code || 'pvp' : 'bot'}:${duelState.turn}:${duelState.players[0].lp}:${duelState.players[1].lp}:${duelState.winner}:${pvpRoom?.match_count || 0}`;
    if (recordedGameKeyRef.current === key) return;
    recordedGameKeyRef.current = key;

    const myDeckId = isPvP
      ? pvpRoom?.seats[pvpRoom.my_seat]?.deck_id || ''
      : lastConfig?.playerDeckId || '';
    const oppDeckId = isPvP
      ? pvpRoom?.seats[1 - pvpRoom.my_seat]?.deck_id || ''
      : lastConfig?.botDeckId || '';
    const myDeckObj = decks.find((d) => d.id === myDeckId);
    const oppDeckObj = decks.find((d) => d.id === oppDeckId);
    const effectiveWinner = isPvP && pvpRoom?.match_format === 'bo3' && pvpRoom.series_winner != null
      ? pvpRoom.series_winner
      : duelState.winner;
    const result: 'win' | 'loss' | 'draw' =
      effectiveWinner === 0 ? 'win' : effectiveWinner === 1 ? 'loss' : 'draw';

    const next = appendGuestMatch({
      mode: isPvP ? 'pvp' : 'bot',
      match_format: isPvP && pvpRoom?.match_format === 'bo3' ? 'bo3' : 'bo1',
      series_score:
        isPvP && pvpRoom?.match_format === 'bo3'
          ? `${pvpRoom.series_wins?.[0] ?? 0}-${pvpRoom.series_wins?.[1] ?? 0}`
          : undefined,
      opponent_name: isPvP ? duelState.opponent_name || 'Gegner' : `Bot (${duelState.difficulty})`,
      my_deck_id: myDeckId,
      my_deck_name: myDeckObj ? (lang === 'de' ? myDeckObj.name_de : myDeckObj.name_en) : myDeckId || 'Deck',
      opp_deck_id: oppDeckId,
      opp_deck_name: oppDeckObj ? (lang === 'de' ? oppDeckObj.name_de : oppDeckObj.name_en) : undefined,
      difficulty: isPvP ? undefined : duelState.difficulty,
      result,
      turns: duelState.turn,
      my_lp: duelState.players[0].lp,
      opp_lp: duelState.players[1].lp,
      win_reason_de: duelState.win_reason_de || '',
      win_reason_en: duelState.win_reason_en || '',
    });
    setGuestHistory(next);
  }, [duelState, authUser, pvpRoom, lastConfig, decks, lang]);

  // Automatically restore an active PvP room or Solo duel seamlessly after a browser refresh!
  useEffect(() => {
    const savedPvP = loadSavedPvP();
    if (savedPvP && (!urlInvite.code || urlInvite.code === savedPvP.code)) {
      setPvpInviteUrl(savedPvP.inviteUrl);
      connectPvPWS(savedPvP.code, savedPvP.seatToken);
      return;
    }
    if (!urlInvite.code) {
      const saved = loadSavedDuel();
      if (saved) {
        resumeDuel(saved.config, saved.resume);
      }
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    return () => {
      wsRef.current?.close();
      pvpWsRef.current?.close();
    };
  }, []);

  // Guard against accidental browser Back / trackpad two-finger swipe during an active duel.
  // (No beforeunload dialog needed anymore because Cmd+R / Cmd+Shift+R auto-resumes seamlessly!)
  const duelActive = Boolean(duelState && duelState.winner == null);
  useEffect(() => {
    if (!duelActive) return;

    window.history.pushState({ slopDuelGuard: true }, '', window.location.href);
    const handlePopState = () => {
      const msg =
        langRef.current === 'de'
          ? 'Du bist gerade mitten in einem laufenden Duell! Wirklich verlassen? (Tipp: Für „Zug zurück“ nutze oben den Button „Rückgängig“.)'
          : 'You are in the middle of an active duel! Really leave? (Tip: Use the in-game "Undo" button to revert a move.)';
      const leave = window.confirm(msg);
      if (leave) {
        handleBackLobbyRef.current();
      } else {
        window.history.pushState({ slopDuelGuard: true }, '', window.location.href);
      }
    };

    window.addEventListener('popstate', handlePopState);
    return () => {
      window.removeEventListener('popstate', handlePopState);
    };
  }, [duelActive]);

  // Close mid-duel Rulebook drawer with Esc
  useEffect(() => {
    if (!rulesDrawer) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.stopPropagation();
        setRulesDrawer(false);
      }
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, [rulesDrawer]);

  const showToast = (msg: string, tone: 'error' | 'success' = 'error') => {
    setToast({ msg, tone });
    setTimeout(() => setToast((cur) => (cur?.msg === msg ? null : cur)), 5000);
  };

  const sendWS = (payload: Record<string, unknown>) => {
    const isPvPActive =
      duelStateRef.current?.mode === 'pvp' ||
      (!duelStateRef.current && Boolean(pvpWsRef.current));
    const ws = isPvPActive ? pvpWsRef.current : wsRef.current;
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify(payload));
    } else {
      setWsDisconnected(true);
      showToast(
        lang === 'de'
          ? 'Verbindung zum Server wurde unterbrochen (z. B. nach Server-Update). Bitte Seite neu laden!'
          : 'Connection to duel server was lost (e.g. after a server restart). Please reload the page!',
      );
    }
  };

  const connectPvPWS = (code: string, seatToken: string) => {
    wsRef.current?.close();
    wsRef.current = null;
    pvpWsRef.current?.close();
    setWsDisconnected(false);
    setPvpError('');

    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const ws = new WebSocket(
      `${proto}//${window.location.host}/api/pvp/ws?room=${encodeURIComponent(code)}&seat_token=${encodeURIComponent(seatToken)}`,
    );
    pvpWsRef.current = ws;

    ws.onopen = () => {
      setWsDisconnected(false);
      setTab('duel');
    };

    ws.onmessage = (ev) => {
      if (pvpWsRef.current !== ws) return;
      try {
        const msg = JSON.parse(ev.data);
        if (msg.type === 'room' && msg.room) {
          const r: PvPRoomView = msg.room;
          setPvpRoom(r);
          if (r.status === 'waiting') {
            setDuelState(null);
            setPvpTimer(null);
          }
        } else if (msg.type === 'state' && msg.state) {
          setDuelState(msg.state as BoardState);
          setTab('duel');
        } else if (msg.type === 'timer') {
          setPvpTimer({
            my_remaining_sec: msg.my_remaining_sec,
            opponent_remaining_sec: msg.opponent_remaining_sec,
            turn_timer_sec: msg.turn_timer_sec,
            active_player: msg.active_player,
          });
        } else if (msg.type === 'error' && msg.error) {
          showToast(msg.error);
        }
      } catch {
        // ignore malformed packet
      }
    };

    ws.onclose = () => {
      if (pvpWsRef.current === ws) {
        setWsDisconnected(true);
      }
    };

    ws.onerror = () => {
      if (pvpWsRef.current !== ws) return;
      setWsDisconnected(true);
    };
  };

  const handlePvPCreateRoom = async (opts: {
    name: string;
    deckId: string;
    format: 'mr5' | 'classic';
    matchFormat: 'bo1' | 'bo3';
    turnTimerSec: number;
    allowCoach: boolean;
  }) => {
    setPvpBusy(true);
    setPvpError('');
    try {
      const res = await createPvPRoom({
        name: opts.name,
        deck_id: opts.deckId,
        format: opts.format,
        match_format: opts.matchFormat,
        turn_timer_sec: opts.turnTimerSec,
        allow_coach: opts.allowCoach,
      });
      const fullInvite = `${window.location.origin}${res.invite_url}`;
      setPvpRoom(res.room);
      setPvpInviteUrl(fullInvite);
      savePvPSession({ code: res.room.code, seatToken: res.seat_token, inviteUrl: fullInvite });
      connectPvPWS(res.room.code, res.seat_token);
    } catch (err) {
      setPvpError(err instanceof Error ? err.message : String(err));
    } finally {
      setPvpBusy(false);
    }
  };

  const handlePvPJoinRoom = async (opts: {
    code: string;
    inviteToken: string;
    name: string;
    deckId: string;
  }) => {
    setPvpBusy(true);
    setPvpError('');
    try {
      const res = await joinPvPRoom(opts.code, {
        invite_token: opts.inviteToken || undefined,
        name: opts.name,
        deck_id: opts.deckId,
      });
      setPvpRoom(res.room);
      setPvpInviteUrl('');
      savePvPSession({ code: res.room.code, seatToken: res.seat_token, inviteUrl: '' });
      connectPvPWS(res.room.code, res.seat_token);
      // Clean ?room=&invite= from address bar after joining cleanly
      if (window.location.search.includes('room=')) {
        window.history.replaceState({}, '', '/');
      }
    } catch (err) {
      setPvpError(err instanceof Error ? err.message : String(err));
    } finally {
      setPvpBusy(false);
    }
  };

  const handlePvPLeaveRoom = () => {
    const pws = pvpWsRef.current;
    pvpWsRef.current = null;
    pws?.close();
    savePvPSession(null);
    setPvpRoom(null);
    setPvpInviteUrl('');
    setPvpTimer(null);
    setDuelState(null);
    setWsDisconnected(false);
  };

  const connectDuelWS = (cfg: DuelLaunchConfig, initPayload: Record<string, unknown>) => {
    // Ensure any stale PvP socket/room state is completely torn down before starting Solo!
    if (pvpWsRef.current) {
      const pws = pvpWsRef.current;
      pvpWsRef.current = null;
      pws.close();
    }
    savePvPSession(null);
    setPvpRoom(null);
    setPvpInviteUrl('');
    setPvpTimer(null);

    setLastConfig(cfg);
    lastConfigRef.current = cfg;
    setWsDisconnected(false);
    wsRef.current?.close();

    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const ws = new WebSocket(`${proto}//${window.location.host}/api/duel/ws`);
    wsRef.current = ws;

    ws.onopen = () => {
      setWsDisconnected(false);
      ws.send(JSON.stringify(initPayload));
      setTab('duel');
    };

    ws.onmessage = (ev) => {
      if (wsRef.current !== ws) return;
      try {
        const msg = JSON.parse(ev.data);
        if (msg.type === 'state' && msg.state) {
          const st: BoardState = msg.state;
          setDuelState(st);
          if (st.winner != null) {
            scheduleDuelSnapshot(cfg, undefined);
          } else if (st.resume && lastConfigRef.current) {
            scheduleDuelSnapshot(lastConfigRef.current, st.resume);
          }
        } else if (msg.type === 'error' && msg.error) {
          if (initPayload.type === 'resume' && !duelStateRef.current) {
            localStorage.removeItem(SAVED_DUEL_KEY);
          }
          showToast(msg.error);
        }
      } catch {
        // ignore malformed packet
      }
    };

    ws.onclose = () => {
      if (wsRef.current === ws) {
        setWsDisconnected(true);
      }
    };

    ws.onerror = () => {
      if (wsRef.current !== ws) return;
      setWsDisconnected(true);
      showToast(langRef.current === 'de' ? 'Verbindung zum Duell-Server unterbrochen.' : 'Duel server connection lost.');
    };
  };

  const startDuel = (cfg: DuelLaunchConfig) => {
    scheduleDuelSnapshot(cfg, undefined);
    connectDuelWS(cfg, {
      type: 'start',
      player_deck_id: cfg.playerDeckId,
      bot_deck_id: cfg.botDeckId,
      difficulty: cfg.difficulty,
      format: cfg.format,
      speed: cfg.speed,
      chain_mode: 'auto',
    });
  };

  const resumeDuel = (cfg: DuelLaunchConfig, resume: ResumeState) => {
    connectDuelWS(cfg, {
      type: 'resume',
      player_deck_id: cfg.playerDeckId,
      bot_deck_id: cfg.botDeckId,
      resume,
    });
  };

  const handleAction = (action: HumanActionPayload) => {
    sendWS({ type: 'action', action });
  };

  const handleBackLobby = () => {
    if (snapshotTimerRef.current !== null) {
      window.clearTimeout(snapshotTimerRef.current);
      snapshotTimerRef.current = null;
    }
    pendingSnapshotRef.current = null;
    const ws = wsRef.current;
    wsRef.current = null;
    ws?.close();
    const pws = pvpWsRef.current;
    pvpWsRef.current = null;
    pws?.close();
    localStorage.removeItem(SAVED_DUEL_KEY);
    savePvPSession(null);
    setPvpRoom(null);
    setPvpInviteUrl('');
    setPvpTimer(null);
    setWsDisconnected(false);
    setDuelState(null);
    setTab('duel');
  };
  handleBackLobbyRef.current = handleBackLobby;

  const inLiveDuelView = tab === 'duel' && Boolean(duelState);

  return (
    <div className={`${inLiveDuelView ? 'h-dvh-safe overflow-hidden' : 'min-h-dvh-safe'} flex flex-col bg-obsidian text-slate-100`}>
      {/* Top Navbar */}
      <header className="safe-top h-11 px-2 sm:px-4 bg-abyss/95 border-b border-borderline flex items-center justify-between gap-1.5 sm:gap-2 sticky top-0 z-20 backdrop-blur">
        <div className="flex items-center gap-1 sm:gap-2 min-w-0">
          <a
            href="https://slopgranate.de"
            className="p-1.5 rounded-lg text-slate-400 hover:text-gold hover:bg-panel transition shrink-0"
            title={lang === 'de' ? 'Zurück zu slopgranate.de' : 'Back to slopgranate.de'}
          >
            <Home className="w-4 h-4" />
          </a>
          <button onClick={() => setTab('duel')} className="flex items-center gap-1.5 sm:gap-2 shrink-0">
            <img src="/icon.svg" alt="" className="w-6 h-6 shrink-0" />
            <div className="text-left leading-tight flex items-baseline gap-2">
              <div className="hidden xs:block sm:block font-black tracking-wide text-gold text-xs sm:text-sm whitespace-nowrap">
                YGO-DUEL
              </div>
              <div className="hidden xl:block text-[10px] text-slate-400">{t('appSubtitle', lang)}</div>
            </div>
          </button>

          <nav className="flex items-center gap-0.5 sm:gap-1 ml-0.5 sm:ml-2">
            <NavBtn
              active={tab === 'duel'}
              onClick={() => setTab('duel')}
              icon={<Swords className="w-4 h-4 shrink-0" />}
              label={t('navDuel', lang)}
              shortLabel={t('navDuel', lang)}
              badge={duelState && duelState.winner == null ? (duelState.mode === 'pvp' ? 'PvP' : 'LIVE') : undefined}
            />
            <NavBtn
              active={tab === 'decks'}
              onClick={() => setTab('decks')}
              icon={<Layers className="w-4 h-4 shrink-0" />}
              label={t('navDecks', lang)}
              shortLabel="Decks"
            />
            <NavBtn
              active={tab === 'stats'}
              onClick={() => setTab('stats')}
              icon={<Trophy className="w-4 h-4 shrink-0" />}
              label={lang === 'de' ? 'Statistik' : 'Stats'}
              shortLabel={lang === 'de' ? 'Stats' : 'Stats'}
            />
            <NavBtn
              active={tab === 'rules'}
              onClick={() => setTab('rules')}
              icon={<BookOpen className="w-4 h-4 shrink-0" />}
              label={t('navRules', lang)}
              shortLabel={lang === 'de' ? 'Regeln' : 'Rules'}
            />
          </nav>
        </div>

        <div className="flex items-center gap-1 sm:gap-2 shrink-0">
          <InstallPwaButton lang={lang} />
          <button
            type="button"
            onClick={() => setAuthModalOpen(true)}
            className={`shrink-0 inline-flex items-center gap-1.5 px-2 sm:px-2.5 py-1.5 rounded-lg border text-[11px] sm:text-xs font-bold transition active:scale-95 ${
              authUser
                ? 'bg-cyan-950/60 hover:bg-cyan-900/60 border-cyan-500/50 text-cyan-100'
                : 'bg-panel hover:bg-slate-800 border-borderline text-slate-200'
            }`}
            title={
              authUser
                ? `${authUser.display_name} (Elo ${authUser.elo})`
                : lang === 'de'
                  ? 'Optional anmelden (Google / Konto)'
                  : 'Optional Sign In (Google / Account)'
            }
          >
            {authUser?.avatar_url ? (
              <img src={authUser.avatar_url} alt="" className="w-4 h-4 rounded-full object-cover shrink-0" />
            ) : (
              <User className="w-3.5 h-3.5 text-gold shrink-0" />
            )}
            <span className="hidden md:inline max-w-[90px] truncate">
              {authUser ? authUser.display_name : lang === 'de' ? 'Login' : 'Sign In'}
            </span>
          </button>
          <button
            type="button"
            onClick={toggleLang}
            className="shrink-0 whitespace-nowrap inline-flex items-center gap-1 px-2 sm:px-2.5 py-1.5 rounded-lg bg-panel hover:bg-slate-800 border border-borderline text-[11px] sm:text-xs font-bold text-slate-200 transition active:scale-95"
            title="Sprache wechseln / Switch Language"
          >
            <Globe className="w-3.5 h-3.5 text-cyanfx shrink-0 hidden sm:inline" />
            <span className={lang === 'de' ? 'text-gold' : 'text-slate-400'}>DE</span>
            <span className="text-slate-600">/</span>
            <span className={lang === 'en' ? 'text-gold' : 'text-slate-400'}>EN</span>
          </button>
        </div>
      </header>

      {/* Disconnected Banner with 1-Click Seamless Resume (Live Duel & PvP Waiting Room)! */}
      {wsDisconnected && (duelState || pvpRoom) && (
        <div className="px-4 py-2 bg-rose-950 border-b border-rose-500 text-rose-100 text-xs font-bold flex flex-wrap items-center justify-between gap-2">
          <span>
            {duelState
              ? lang === 'de'
                ? 'Verbindung kurz getrennt (z. B. nach Server-Update) — dein Spielstand ist gesichert!'
                : 'Connection interrupted (e.g. after server update) — your duel progress is saved!'
              : lang === 'de'
                ? 'Verbindung zum PvP-Warteraum unterbrochen (Raum evtl. abgelaufen).'
                : 'Disconnected from PvP waiting room (room may have expired).'}
          </span>
          <div className="flex flex-wrap items-center gap-2">
            {duelState?.mode === 'pvp' || (!duelState && pvpRoom) ? (
              <>
                <button
                  type="button"
                  onClick={() => {
                    const saved = loadSavedPvP();
                    if (saved) connectPvPWS(saved.code, saved.seatToken);
                    else handlePvPLeaveRoom();
                  }}
                  className="px-3 py-1 rounded-lg bg-emerald-500 hover:bg-emerald-400 text-obsidian font-extrabold text-xs"
                >
                  {lang === 'de' ? 'Wiederverbinden' : 'Reconnect'}
                </button>
                <button
                  type="button"
                  onClick={handlePvPLeaveRoom}
                  className="px-3 py-1 rounded-lg bg-slate-800 hover:bg-slate-700 text-slate-100 font-bold text-xs"
                >
                  {lang === 'de' ? 'Raum verlassen' : 'Leave Room'}
                </button>
              </>
            ) : lastConfig && duelState?.resume ? (
              <button
                type="button"
                onClick={() => resumeDuel(lastConfig, duelState.resume!)}
                className="px-3 py-1 rounded-lg bg-emerald-500 hover:bg-emerald-400 text-obsidian font-extrabold text-xs"
              >
                {lang === 'de' ? 'Duell fortsetzen' : 'Resume Duel'}
              </button>
            ) : null}
            <button
              type="button"
              onClick={() => window.location.reload()}
              className="px-3 py-1 rounded-lg bg-amber-500 text-obsidian font-extrabold text-xs"
            >
              {lang === 'de' ? 'Neu laden' : 'Reload'}
            </button>
          </div>
        </div>
      )}

      {/* Main Content */}
      <div className={`flex-1 flex flex-col ${inLiveDuelView ? 'min-h-0 overflow-hidden' : ''}`}>
        <UIErrorBoundary onReset={handleBackLobby}>
          <Suspense
            fallback={
              <div className="flex-1 flex items-center justify-center p-12 text-slate-400 gap-2 text-sm">
                <Loader2 className="w-5 h-5 animate-spin text-gold" />
                <span>{lang === 'de' ? 'Lade Ansicht…' : 'Loading view…'}</span>
              </div>
            }
          >
          {duelState && (
            <div className={tab === 'duel' ? 'flex-1 min-h-0 flex flex-col' : 'hidden'}>
              <DuelArena
                key={`${duelState.mode || 'bot'}-${pvpRoom?.code || 'solo'}-${pvpRoom?.game_number || 1}-${duelState.resume?.seed || pvpRoom?.match_count || 0}`}
                state={duelState}
                lang={lang}
                beginnerHelp={beginnerHelp}
                shortcutsDisabled={tab !== 'duel' || rulesDrawer || duelState.winner != null}
                pvpRoom={pvpRoom}
                pvpTimer={pvpTimer}
                onAction={handleAction}
                onUndo={() => sendWS({ type: 'undo' })}
                onUpdateSettings={(patch) => sendWS({ type: 'settings', ...patch })}
                onStepBot={() => sendWS({ type: 'step' })}
                onSurrender={() => sendWS({ type: 'surrender' })}
                onRematch={() => {
                  if (duelState.mode === 'pvp') {
                    sendWS({ type: 'rematch' });
                  } else if (lastConfig) {
                    startDuel(lastConfig);
                  }
                }}
                onBackLobby={handleBackLobby}
                onOpenRules={() => setRulesDrawer(true)}
              />
            </div>
          )}
          {tab === 'duel' && !duelState && (
            <Lobby
              decks={decks}
              lang={lang}
              beginnerHelp={beginnerHelp}
              onToggleBeginnerHelp={setBeginnerHelp}
              onStart={startDuel}
              totalCards={totalCards}
              pvpModeInitial={Boolean(urlInvite.code)}
              pvpRoom={pvpRoom}
              pvpInviteUrl={pvpInviteUrl}
              pvpInitialCode={urlInvite.code}
              pvpInitialInvite={urlInvite.invite}
              pvpBusy={pvpBusy}
              pvpError={pvpError}
              onPvPCreateRoom={handlePvPCreateRoom}
              onPvPJoinRoom={handlePvPJoinRoom}
              onPvPLeaveRoom={handlePvPLeaveRoom}
              onPvPToggleReady={(ready) => sendWS({ type: 'set_ready', ready })}
              onPvPSetDeck={(deckId) => sendWS({ type: 'set_deck', deck_id: deckId })}
              onPvPSetName={(name) => sendWS({ type: 'set_name', name })}
              onPvPSetSettings={(patch) => sendWS({ type: 'set_settings', ...patch })}
              cloudFavorites={cloudFavorites}
              onFavoritesChange={(favs) => {
                if (authUser) {
                  setCloudFavorites(favs);
                  saveCloudFavorites(favs).catch(() => {});
                }
              }}
            />
          )}

          {tab === 'decks' && (
            <DeckBuilder
              decks={decks}
              lang={lang}
              beginnerHelp={beginnerHelp}
              onDecksChanged={loadDecks}
            />
          )}

          {tab === 'stats' && (
            <StatsView
              lang={lang}
              user={authUser}
              decks={decks}
              guestHistory={guestHistory}
              onOpenAuth={() => setAuthModalOpen(true)}
              onClearGuestHistory={() => {
                clearGuestHistory();
                setGuestHistory([]);
              }}
            />
          )}

          {tab === 'rules' && <Regelbuch lang={lang} />}
          </Suspense>
        </UIErrorBoundary>
      </div>

      {/* Optional Login / Account Modal */}
      {authModalOpen && (
        <Suspense fallback={null}>
          <AuthModal
            lang={lang}
            user={authUser}
            googleEnabled={googleEnabled}
            onClose={() => setAuthModalOpen(false)}
            onAuthSuccess={(u) => {
              setAuthUser(u);
              setAuthModalOpen(false);
              fetchMyStats()
                .then((s) => {
                  if (Array.isArray(s.favorites)) {
                    setCloudFavorites(s.favorites);
                  }
                })
                .catch(() => {});
              showToast(
                lang === 'de'
                  ? `Willkommen, ${u.display_name}! Statistiken & Favoriten werden jetzt synchronisiert.`
                  : `Welcome, ${u.display_name}! Stats & favorites are now synced.`,
                'success',
              );
            }}
            onLogout={() => {
              setAuthUser(null);
              setCloudFavorites(null);
              setAuthModalOpen(false);
            }}
            onAccountDeleted={() => {
              setAuthUser(null);
              setCloudFavorites(null);
              setAuthModalOpen(false);
              showToast(
                lang === 'de'
                  ? 'Dein Konto und alle Cloud-Daten wurden dauerhaft gelöscht.'
                  : 'Your account and all cloud data have been permanently deleted.',
                'success',
              );
            }}
          />
        </Suspense>
      )}

      {/* Mid-Duel Slide-Over Regelbuch Drawer (never loses match state!) */}
      {rulesDrawer && (
        <div
          className="fixed inset-0 z-50 bg-black/65 backdrop-blur-sm flex justify-end"
          onClick={() => setRulesDrawer(false)}
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="w-full max-w-2xl h-full bg-obsidian border-l border-borderline p-4 sm:p-5 overflow-hidden shadow-2xl"
          >
            <Suspense
              fallback={
                <div className="flex items-center justify-center h-full text-slate-400 gap-2 text-sm">
                  <Loader2 className="w-5 h-5 animate-spin text-gold" />
                </div>
              }
            >
              <Regelbuch lang={lang} drawer onClose={() => setRulesDrawer(false)} />
            </Suspense>
          </div>
        </div>
      )}

      {/* Toast */}
      {toast && (
        <div
          className={`fixed bottom-4 right-4 z-50 px-4 py-2.5 rounded-xl border text-xs font-semibold shadow-xl ${
            toast.tone === 'success'
              ? 'bg-emerald-950 border-emerald-500 text-emerald-100'
              : 'bg-rose-950 border-rose-500 text-rose-100'
          }`}
        >
          {toast.msg}
        </div>
      )}
    </div>
  );
};

const NavBtn: React.FC<{
  active: boolean;
  onClick: () => void;
  icon: React.ReactNode;
  label: string;
  shortLabel?: string;
  badge?: string;
}> = ({ active, onClick, icon, label, shortLabel, badge }) => (
  <button
    type="button"
    onClick={onClick}
    className={`inline-flex items-center gap-1 sm:gap-1.5 px-2 sm:px-3 py-1.5 rounded-lg text-[11px] sm:text-xs font-bold transition border shrink-0 whitespace-nowrap ${
      active
        ? 'bg-gold/15 border-gold/50 text-gold'
        : 'bg-transparent border-transparent text-slate-400 hover:text-white hover:bg-panel'
    }`}
  >
    {icon}
    <span className="hidden sm:inline">{label}</span>
    <span className={active ? 'sm:hidden' : 'hidden'}>{shortLabel || label}</span>
    {badge && (
      <span className="px-1 sm:px-1.5 py-0.2 rounded bg-emerald-500/20 text-emerald-300 text-[9px] font-black">
        {badge}
      </span>
    )}
  </button>
);

export default App;
