import React, { useCallback, useEffect, useRef, useState } from 'react';
import { BookOpen, Globe, Layers, Swords } from 'lucide-react';
import { fetchDecks, fetchHealth } from './api';
import { DeckBuilder } from './components/DeckBuilder';
import { DuelArena } from './components/DuelArena';
import { DuelLaunchConfig, Lobby } from './components/Lobby';
import { HumanActionPayload } from './components/PromptModal';
import { Regelbuch } from './components/Regelbuch';
import { t } from './i18n';
import { BoardState, Deck, Lang, ResumeState } from './types';

type Tab = 'duel' | 'decks' | 'rules';
const SAVED_DUEL_KEY = 'slop_duel_saved_session_v1';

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
  const [lang, setLang] = useState<Lang>('de');
  const [tab, setTab] = useState<Tab>('duel');
  const [beginnerHelp, setBeginnerHelp] = useState(true);
  const [decks, setDecks] = useState<Deck[]>([]);
  const [totalCards, setTotalCards] = useState(14808);

  const [duelState, setDuelState] = useState<BoardState | null>(null);
  const [wsDisconnected, setWsDisconnected] = useState(false);
  const [lastConfig, setLastConfig] = useState<DuelLaunchConfig | null>(null);
  const [rulesDrawer, setRulesDrawer] = useState(false);
  const [toast, setToast] = useState<string>('');

  const wsRef = useRef<WebSocket | null>(null);
  const lastConfigRef = useRef<DuelLaunchConfig | null>(null);
  const langRef = useRef<Lang>(lang);
  langRef.current = lang;
  const duelStateRef = useRef<BoardState | null>(duelState);
  duelStateRef.current = duelState;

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
  }, [loadDecks]);

  // Automatically restore an active duel seamlessly after a browser refresh (Cmd+Shift+R) or deploy!
  useEffect(() => {
    const saved = loadSavedDuel();
    if (saved) {
      resumeDuel(saved.config, saved.resume);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    return () => {
      wsRef.current?.close();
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
        const ws = wsRef.current;
        wsRef.current = null;
        ws?.close();
        localStorage.removeItem(SAVED_DUEL_KEY);
        setDuelState(null);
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

  const showToast = (msg: string) => {
    setToast(msg);
    setTimeout(() => setToast((cur) => (cur === msg ? '' : cur)), 5000);
  };

  const sendWS = (payload: Record<string, unknown>) => {
    const ws = wsRef.current;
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

  const connectDuelWS = (cfg: DuelLaunchConfig, initPayload: Record<string, unknown>) => {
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
            saveDuelSnapshot(cfg, undefined);
          } else if (st.resume && lastConfigRef.current) {
            saveDuelSnapshot(lastConfigRef.current, st.resume);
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
    saveDuelSnapshot(cfg, undefined);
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
    const ws = wsRef.current;
    wsRef.current = null;
    ws?.close();
    localStorage.removeItem(SAVED_DUEL_KEY);
    setWsDisconnected(false);
    setDuelState(null);
    setTab('duel');
  };

  const inLiveDuelView = tab === 'duel' && Boolean(duelState);

  return (
    <div className={`${inLiveDuelView ? 'h-screen overflow-hidden' : 'min-h-screen'} flex flex-col bg-obsidian text-slate-100`}>
      {/* Top Navbar */}
      <header className="h-11 px-3 sm:px-4 bg-abyss/95 border-b border-borderline flex items-center justify-between gap-2 sticky top-0 z-20 backdrop-blur">
        <div className="flex items-center gap-2.5 min-w-0">
          <button onClick={() => setTab('duel')} className="flex items-center gap-2 shrink-0">
            <img src="/icon.svg" alt="" className="w-6 h-6" />
            <div className="text-left leading-tight flex items-baseline gap-2">
              <div className="font-black tracking-wide text-gold text-sm">SLOP-DUEL</div>
              <div className="hidden xl:block text-[10px] text-slate-400">{t('appSubtitle', lang)}</div>
            </div>
          </button>

          <nav className="flex items-center gap-1 ml-2">
            <NavBtn
              active={tab === 'duel'}
              onClick={() => setTab('duel')}
              icon={<Swords className="w-4 h-4" />}
              label={t('navDuel', lang)}
              badge={duelState && duelState.winner == null ? 'LIVE' : undefined}
            />
            <NavBtn
              active={tab === 'decks'}
              onClick={() => setTab('decks')}
              icon={<Layers className="w-4 h-4" />}
              label={t('navDecks', lang)}
            />
            <NavBtn
              active={tab === 'rules'}
              onClick={() => setTab('rules')}
              icon={<BookOpen className="w-4 h-4" />}
              label={t('navRules', lang)}
            />
          </nav>
        </div>

        <div className="flex items-center gap-2">
          <button
            onClick={() => setLang(lang === 'de' ? 'en' : 'de')}
            className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg bg-panel hover:bg-slate-800 border border-borderline text-xs font-bold text-slate-200 transition"
            title="Sprache wechseln / Switch Language"
          >
            <Globe className="w-3.5 h-3.5 text-cyanfx" />
            <span className={lang === 'de' ? 'text-gold' : 'text-slate-400'}>DE</span>
            <span className="text-slate-600">/</span>
            <span className={lang === 'en' ? 'text-gold' : 'text-slate-400'}>EN</span>
          </button>
        </div>
      </header>

      {/* Disconnected Banner with 1-Click Seamless Resume! */}
      {wsDisconnected && duelState && (
        <div className="px-4 py-2 bg-rose-950 border-b border-rose-500 text-rose-100 text-xs font-bold flex flex-wrap items-center justify-between gap-2">
          <span>
            {lang === 'de'
              ? 'Verbindung kurz getrennt (z. B. nach Server-Update) — dein Spielstand ist gesichert!'
              : 'Connection interrupted (e.g. after server update) — your duel progress is saved!'}
          </span>
          <div className="flex items-center gap-2">
            {lastConfig && duelState.resume && (
              <button
                onClick={() => resumeDuel(lastConfig, duelState.resume!)}
                className="px-3 py-1 rounded-lg bg-emerald-500 hover:bg-emerald-400 text-obsidian font-extrabold text-xs"
              >
                {lang === 'de' ? 'Duell fortsetzen' : 'Resume Duel'}
              </button>
            )}
            <button
              onClick={() => window.location.reload()}
              className="px-3 py-1 rounded-lg bg-amber-500 text-obsidian font-extrabold text-xs"
            >
              {lang === 'de' ? 'Neu laden & fortsetzen' : 'Reload & Resume'}
            </button>
          </div>
        </div>
      )}

      {/* Main Content */}
      <div className={`flex-1 flex flex-col ${inLiveDuelView ? 'min-h-0 overflow-hidden' : ''}`}>
        <UIErrorBoundary onReset={handleBackLobby}>
          {duelState && (
            <div className={tab === 'duel' ? 'flex-1 min-h-0 flex flex-col' : 'hidden'}>
              <DuelArena
                state={duelState}
                lang={lang}
                beginnerHelp={beginnerHelp}
                shortcutsDisabled={tab !== 'duel' || rulesDrawer || duelState.winner != null}
                onAction={handleAction}
                onUndo={() => sendWS({ type: 'undo' })}
                onUpdateSettings={(patch) => sendWS({ type: 'settings', ...patch })}
                onStepBot={() => sendWS({ type: 'step' })}
                onSurrender={() => sendWS({ type: 'surrender' })}
                onRematch={() => lastConfig && startDuel(lastConfig)}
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

          {tab === 'rules' && <Regelbuch lang={lang} />}
        </UIErrorBoundary>
      </div>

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
            <Regelbuch lang={lang} drawer onClose={() => setRulesDrawer(false)} />
          </div>
        </div>
      )}

      {/* Toast */}
      {toast && (
        <div className="fixed bottom-4 right-4 z-50 px-4 py-2.5 rounded-xl bg-rose-950 border border-rose-500 text-rose-100 text-xs font-semibold shadow-xl">
          {toast}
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
  badge?: string;
}> = ({ active, onClick, icon, label, badge }) => (
  <button
    onClick={onClick}
    className={`inline-flex items-center gap-1.5 px-2.5 sm:px-3 py-1.5 rounded-lg text-xs font-bold transition border ${
      active
        ? 'bg-gold/15 border-gold/50 text-gold'
        : 'bg-transparent border-transparent text-slate-400 hover:text-white hover:bg-panel'
    }`}
  >
    {icon}
    <span>{label}</span>
    {badge && (
      <span className="px-1.5 py-0.2 rounded bg-emerald-500/20 text-emerald-300 text-[9px] font-black">
        {badge}
      </span>
    )}
  </button>
);

export default App;
