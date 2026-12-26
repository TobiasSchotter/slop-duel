import React, { useEffect, useState } from 'react';
import {
  Check,
  Clock,
  Copy,
  DoorOpen,
  Link2,
  LogOut,
  ShieldCheck,
  Sparkles,
  Swords,
  UserCheck,
  Users,
  Wifi,
  WifiOff,
} from 'lucide-react';
import { cardArtUrl, Deck, Lang, PvPRoomView } from '../types';

interface Props {
  lang: Lang;
  decks: Deck[];
  selectedDeckId: string;
  room: PvPRoomView | null;
  inviteUrl: string;
  initialJoinCode?: string;
  initialInviteToken?: string;
  busy?: boolean;
  error?: string;
  onCreateRoom: (opts: {
    name: string;
    deckId: string;
    format: 'mr5' | 'classic';
    matchFormat: 'bo1' | 'bo3';
    turnTimerSec: number;
    allowCoach: boolean;
  }) => void;
  onJoinRoom: (opts: { code: string; inviteToken: string; name: string; deckId: string }) => void;
  onLeaveRoom: () => void;
  onToggleReady: (ready: boolean) => void;
  onUpdateName: (name: string) => void;
  onUpdateSettings: (patch: {
    format?: 'mr5' | 'classic';
    match_format?: 'bo1' | 'bo3';
    turn_timer_sec?: number;
    allow_coach?: boolean;
  }) => void;
}

const NAME_STORAGE_KEY = 'slop_duel_player_name_v1';

function loadSavedName(fallback: string): string {
  try {
    const v = localStorage.getItem(NAME_STORAGE_KEY);
    if (v && v.trim()) return v.trim();
  } catch {
    // ignore
  }
  return fallback;
}

export const PvPRoomPanel: React.FC<Props> = ({
  lang,
  decks,
  selectedDeckId,
  room,
  inviteUrl,
  initialJoinCode = '',
  initialInviteToken = '',
  busy = false,
  error = '',
  onCreateRoom,
  onJoinRoom,
  onLeaveRoom,
  onToggleReady,
  onUpdateName,
  onUpdateSettings,
}) => {
  const defaultHostName = lang === 'de' ? 'Spieler 1' : 'Player 1';
  const [name, setName] = useState(() =>
    loadSavedName(initialJoinCode ? (lang === 'de' ? 'Gast' : 'Guest') : defaultHostName),
  );
  const [format, setFormat] = useState<'mr5' | 'classic'>('mr5');
  const [matchFormat, setMatchFormat] = useState<'bo1' | 'bo3'>('bo3');
  const [turnTimerSec, setTurnTimerSec] = useState<number>(180);
  const [allowCoach, setAllowCoach] = useState<boolean>(false);
  const [joinCode, setJoinCode] = useState<string>(initialJoinCode.toUpperCase());
  const [copied, setCopied] = useState<'link' | 'code' | ''>('');

  const mySeatName = room?.seats[room.my_seat]?.name;
  useEffect(() => {
    if (room && mySeatName && mySeatName.trim()) {
      setName(mySeatName);
    }
  }, [room?.code, room?.my_seat, mySeatName]);

  const saveName = (v: string) => {
    setName(v);
    try {
      if (v.trim()) localStorage.setItem(NAME_STORAGE_KEY, v.trim());
    } catch {
      // ignore
    }
  };

  const activeDeckId = (room && room.seats[room.my_seat]?.deck_id) || selectedDeckId;
  const myDeck = decks.find((d) => d.id === activeDeckId) || decks.find((d) => d.id === selectedDeckId) || decks[0];

  const copyText = async (txt: string, kind: 'link' | 'code') => {
    try {
      await navigator.clipboard.writeText(txt);
      setCopied(kind);
      setTimeout(() => setCopied((cur) => (cur === kind ? '' : cur)), 2200);
    } catch {
      // fallback prompt
      window.prompt(lang === 'de' ? 'Link kopieren:' : 'Copy link:', txt);
    }
  };

  // ---------------- Active Waiting Room ----------------
  if (room) {
    const me = room.seats[room.my_seat];
    const opp = room.seats[1 - room.my_seat];
    const isHost = room.my_seat === 0;
    const fullInviteUrl =
      inviteUrl ||
      (room.invite_token
        ? `${window.location.origin}/?room=${room.code}&invite=${room.invite_token}`
        : `${window.location.origin}/?room=${room.code}`);

    return (
      <div className="rounded-2xl bg-gradient-to-br from-panel via-abyss to-slate-950 border border-cyan-500/40 p-4 sm:p-6 space-y-5 shadow-xl">
        {/* Header Row */}
        <div className="flex flex-wrap items-center justify-between gap-3 pb-3 border-b border-borderline">
          <div className="flex items-center gap-3">
            <div className="w-10 h-10 rounded-xl bg-cyan-500/15 border border-cyan-400/40 flex items-center justify-center text-cyanfx">
              <Users className="w-5 h-5" />
            </div>
            <div>
              <div className="flex items-center gap-2">
                <h2 className="text-lg font-extrabold text-white">
                  {lang === 'de' ? 'PvP-Warteraum' : 'PvP Waiting Room'}
                </h2>
                <button
                  type="button"
                  onClick={() => copyText(room.code, 'code')}
                  className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-lg bg-gold/15 border border-gold/50 text-gold font-mono font-black text-sm tracking-widest hover:bg-gold/25 transition"
                  title={lang === 'de' ? 'Raum-Code kopieren' : 'Copy room code'}
                >
                  {room.code}
                  {copied === 'code' ? <Check className="w-3.5 h-3.5 text-emerald-400" /> : <Copy className="w-3 h-3" />}
                </button>
              </div>
              <p className="text-xs text-slate-400">
                {opp.occupied
                  ? lang === 'de'
                    ? 'Beide Spieler sind im Raum — wählt unten euer Deck und klickt auf „Bereit“!'
                    : 'Both players are in — pick your deck below and click Ready!'
                  : lang === 'de'
                    ? 'Teile den Einladungslink mit deinem Freund. Er braucht kein Passwort!'
                    : 'Share the invite link with your friend — no passcode needed!'}
              </p>
            </div>
          </div>

          <div className="flex items-center gap-2">
            {isHost && (
              <button
                type="button"
                onClick={() => copyText(fullInviteUrl, 'link')}
                className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-cyan-500/20 hover:bg-cyan-500/30 border border-cyan-400/60 text-cyan-100 font-bold text-xs transition"
              >
                {copied === 'link' ? (
                  <>
                    <Check className="w-3.5 h-3.5 text-emerald-300" />
                    {lang === 'de' ? 'Link kopiert!' : 'Link copied!'}
                  </>
                ) : (
                  <>
                    <Link2 className="w-3.5 h-3.5" />
                    {lang === 'de' ? 'Einladungslink kopieren' : 'Copy Invite Link'}
                  </>
                )}
              </button>
            )}
            <button
              type="button"
              onClick={onLeaveRoom}
              className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-slate-800 hover:bg-rose-950 border border-borderline hover:border-rose-500/60 text-slate-300 hover:text-rose-200 font-semibold text-xs transition"
            >
              <LogOut className="w-3.5 h-3.5" />
              {lang === 'de' ? 'Verlassen' : 'Leave'}
            </button>
          </div>
        </div>

        {/* Two Player Seat Cards */}
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {/* My Seat */}
          <div
            className={`rounded-xl p-4 border transition space-y-3 ${
              me.ready
                ? 'bg-emerald-950/30 border-emerald-400/70'
                : 'bg-obsidian/80 border-cyan-500/40'
            }`}
          >
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2 min-w-0">
                <span className="w-2.5 h-2.5 rounded-full bg-emerald-400 shadow-[0_0_8px_rgba(52,211,153,0.9)] shrink-0" />
                <span className="text-[11px] font-bold uppercase tracking-wider text-cyanfx">
                  {lang === 'de' ? 'Du' : 'You'} {isHost ? '(Host)' : ''}
                </span>
              </div>
              <span
                className={`px-2 py-0.5 rounded-full text-[10px] font-black uppercase ${
                  me.ready
                    ? 'bg-emerald-500/20 text-emerald-300 border border-emerald-400/50'
                    : 'bg-slate-800 text-slate-400 border border-borderline'
                }`}
              >
                {me.ready ? (lang === 'de' ? '✓ Bereit' : '✓ Ready') : lang === 'de' ? 'Wählt Deck...' : 'Picking deck...'}
              </span>
            </div>

            <div className="flex items-center gap-2">
              <input
                type="text"
                value={name}
                maxLength={24}
                disabled={me.ready}
                onChange={(e) => saveName(e.target.value)}
                onBlur={() => name.trim() && onUpdateName(name.trim())}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && name.trim()) {
                    onUpdateName(name.trim());
                    (e.target as HTMLInputElement).blur();
                  }
                }}
                className="flex-1 px-2.5 py-1.5 rounded-lg bg-panel border border-borderline text-sm font-bold text-white disabled:opacity-60 focus:outline-none focus:border-cyanfx"
                placeholder={lang === 'de' ? 'Dein Name' : 'Your name'}
              />
            </div>

            {myDeck && (
              <div className="flex items-center gap-2.5 p-2 rounded-lg bg-panel/80 border border-borderline">
                <img
                  src={cardArtUrl(myDeck.cover_card_id || myDeck.main[0], 'cropped')}
                  alt=""
                  className="w-10 h-10 rounded-lg object-cover border border-gold/40 shrink-0"
                />
                <div className="min-w-0 flex-1">
                  <div className="text-[10px] text-slate-400">
                    {lang === 'de' ? 'Dein gewähltes Deck (unten änderbar)' : 'Your deck (pick any deck below)'}
                  </div>
                  <div
                    className="text-xs font-bold text-white line-clamp-2 leading-tight"
                    title={lang === 'de' ? myDeck.name_de : myDeck.name_en}
                  >
                    {lang === 'de' ? myDeck.name_de : myDeck.name_en}
                  </div>
                </div>
              </div>
            )}

            <button
              type="button"
              onClick={() => onToggleReady(!me.ready)}
              disabled={!me.deck_selected}
              className={`w-full py-2.5 px-4 rounded-xl font-black text-sm flex items-center justify-center gap-2 transition shadow-lg ${
                me.ready
                  ? 'bg-slate-800 hover:bg-slate-700 text-slate-200 border border-borderline'
                  : 'bg-gradient-to-r from-emerald-500 to-cyan-500 hover:from-emerald-400 hover:to-cyan-400 text-obsidian'
              }`}
            >
              <UserCheck className="w-4 h-4" />
              {me.ready
                ? lang === 'de'
                  ? 'Bereit aufheben'
                  : 'Cancel Ready'
                : lang === 'de'
                  ? 'Bereit für das Duell!'
                  : 'Ready to Duel!'}
            </button>
          </div>

          {/* Opponent Seat */}
          <div
            className={`rounded-xl p-4 border transition flex flex-col justify-between gap-3 ${
              opp.occupied && opp.ready
                ? 'bg-emerald-950/25 border-emerald-400/60'
                : opp.occupied
                  ? 'bg-obsidian/80 border-rose-500/40'
                  : 'bg-obsidian/50 border-dashed border-borderline'
            }`}
          >
            {opp.occupied ? (
              <>
                <div className="flex items-center justify-between gap-2">
                  <div className="flex items-center gap-2">
                    {opp.connected ? (
                      <Wifi className="w-3.5 h-3.5 text-emerald-400" />
                    ) : (
                      <WifiOff className="w-3.5 h-3.5 text-amber-400" />
                    )}
                    <span className="text-[11px] font-bold uppercase tracking-wider text-rose-300">
                      {lang === 'de' ? 'Gegner' : 'Opponent'}
                    </span>
                  </div>
                  <span
                    className={`px-2 py-0.5 rounded-full text-[10px] font-black uppercase ${
                      opp.ready
                        ? 'bg-emerald-500/20 text-emerald-300 border border-emerald-400/50'
                        : 'bg-slate-800 text-slate-400 border border-borderline'
                    }`}
                  >
                    {opp.ready
                      ? lang === 'de'
                        ? '✓ Bereit'
                        : '✓ Ready'
                      : lang === 'de'
                        ? 'Wählt Deck...'
                        : 'Choosing...'}
                  </span>
                </div>
                <div className="text-lg font-extrabold text-white truncate">
                  {opp.name || (lang === 'de' ? 'Gegner' : 'Opponent')}
                </div>
                <div className="p-2.5 rounded-lg bg-panel/70 border border-borderline text-xs text-slate-300 flex items-center gap-2">
                  <ShieldCheck className="w-4 h-4 text-gold shrink-0" />
                  {opp.deck_selected
                    ? lang === 'de'
                      ? 'Deck gewählt (verdeckt bis Duellstart)'
                      : 'Deck locked in (hidden until duel starts)'
                    : lang === 'de'
                      ? 'Wählt noch ein Deck...'
                      : 'Still picking a deck...'}
                </div>
              </>
            ) : (
              <div className="flex-1 flex flex-col items-center justify-center text-center py-6 space-y-2">
                <div className="w-10 h-10 rounded-full bg-slate-800/80 border border-borderline flex items-center justify-center text-slate-400 animate-pulse">
                  <Users className="w-5 h-5" />
                </div>
                <div className="text-sm font-bold text-slate-200">
                  {lang === 'de' ? 'Warte auf Gegner...' : 'Waiting for opponent...'}
                </div>
                <p className="text-[11px] text-slate-400 max-w-xs">
                  {lang === 'de'
                    ? 'Klicke oben auf „Einladungslink kopieren“ und schicke ihn per WhatsApp, Discord oder Mail.'
                    : 'Click "Copy Invite Link" above and send it to your opponent.'}
                </p>
              </div>
            )}
          </div>
        </div>

        {/* Room Settings Strip (Editable by Host, Read-Only for Guest) */}
        <div className="flex flex-wrap items-center gap-3 pt-2 border-t border-borderline/70 text-xs">
          <div className="flex items-center gap-1.5 text-slate-300">
            <ShieldCheck className="w-3.5 h-3.5 text-gold" />
            <span className="font-semibold">{lang === 'de' ? 'Format:' : 'Format:'}</span>
            {isHost ? (
              <div className="flex rounded-lg overflow-hidden border border-borderline">
                {(['mr5', 'classic'] as const).map((f) => (
                  <button
                    key={f}
                    type="button"
                    onClick={() => onUpdateSettings({ format: f })}
                    className={`px-2 py-1 text-[11px] font-bold ${
                      room.format === f ? 'bg-gold text-obsidian' : 'bg-panel text-slate-400'
                    }`}
                  >
                    {f === 'mr5' ? 'MR5' : lang === 'de' ? 'Klassik' : 'Classic'}
                  </button>
                ))}
              </div>
            ) : (
              <span className="px-2 py-0.5 rounded bg-panel border border-borderline font-bold text-white">
                {room.format === 'classic' ? (lang === 'de' ? 'Klassik' : 'Classic') : 'MR5'}
              </span>
            )}
          </div>

          <div className="flex items-center gap-1.5 text-slate-300">
            <Swords className="w-3.5 h-3.5 text-amber-400" />
            <span className="font-semibold">{lang === 'de' ? 'Modus:' : 'Match:'}</span>
            {isHost ? (
              <div className="flex rounded-lg overflow-hidden border border-borderline">
                {(['bo1', 'bo3'] as const).map((mf) => (
                  <button
                    key={mf}
                    type="button"
                    onClick={() => onUpdateSettings({ match_format: mf })}
                    className={`px-2 py-1 text-[11px] font-bold ${
                      (room.match_format || 'bo1') === mf ? 'bg-amber-500 text-obsidian' : 'bg-panel text-slate-400'
                    }`}
                  >
                    {mf === 'bo3' ? 'Best of 3' : 'Bo1'}
                  </button>
                ))}
              </div>
            ) : (
              <span className="px-2 py-0.5 rounded bg-panel border border-borderline font-bold text-gold">
                {room.match_format === 'bo3' ? 'Best of 3' : 'Single (Bo1)'}
              </span>
            )}
          </div>

          <div className="flex items-center gap-1.5 text-slate-300">
            <Clock className="w-3.5 h-3.5 text-cyanfx" />
            <span className="font-semibold">{lang === 'de' ? 'Zug-Timer:' : 'Turn Timer:'}</span>
            {isHost ? (
              <div className="flex rounded-lg overflow-hidden border border-borderline">
                {[0, 180, 300].map((sec) => (
                  <button
                    key={sec}
                    type="button"
                    onClick={() => onUpdateSettings({ turn_timer_sec: sec })}
                    className={`px-2 py-1 text-[11px] font-bold ${
                      room.turn_timer_sec === sec ? 'bg-cyan-500 text-obsidian' : 'bg-panel text-slate-400'
                    }`}
                  >
                    {sec === 0 ? '∞' : `${sec}s`}
                  </button>
                ))}
              </div>
            ) : (
              <span className="px-2 py-0.5 rounded bg-panel border border-borderline font-bold text-white">
                {room.turn_timer_sec === 0 ? (lang === 'de' ? 'Kein Limit' : 'Unlimited') : `${room.turn_timer_sec}s`}
              </span>
            )}
          </div>

          <div className="flex items-center gap-1.5 text-slate-300">
            <Sparkles className="w-3.5 h-3.5 text-purple-300" />
            {isHost ? (
              <label className="inline-flex items-center gap-1.5 cursor-pointer select-none">
                <input
                  type="checkbox"
                  checked={room.allow_coach}
                  onChange={(e) => onUpdateSettings({ allow_coach: e.target.checked })}
                  className="accent-amber-500"
                />
                <span>{lang === 'de' ? 'Lern-PvP (KI-Coach erlauben)' : 'Learning PvP (allow AI Coach)'}</span>
              </label>
            ) : (
              <span className="text-slate-400">
                {lang === 'de' ? 'KI-Coach:' : 'AI Coach:'}{' '}
                {room.allow_coach ? (lang === 'de' ? 'Erlaubt' : 'Allowed') : lang === 'de' ? 'Aus (Fair Play)' : 'Off (Fair Play)'}
              </span>
            )}
          </div>
        </div>
      </div>
    );
  }

  // ---------------- Create or Join PvP Room ----------------
  return (
    <div className="space-y-4">
      {error && (
        <div className="px-4 py-2.5 rounded-xl bg-rose-950/80 border border-rose-500/60 text-rose-100 text-xs font-semibold">
          {error}
        </div>
      )}

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        {/* Create Room Card */}
        <div className="rounded-2xl bg-gradient-to-br from-panel via-abyss to-slate-950 border border-borderline p-5 space-y-4 shadow-xl">
          <div className="flex items-center gap-2.5">
            <div className="w-9 h-9 rounded-xl bg-gold/15 border border-gold/40 flex items-center justify-center text-gold">
              <Swords className="w-5 h-5" />
            </div>
            <div>
              <h2 className="text-base font-extrabold text-white">
                {lang === 'de' ? 'Neuen PvP-Raum erstellen' : 'Create a PvP Room'}
              </h2>
              <p className="text-xs text-slate-400">
                {lang === 'de'
                  ? 'Erhalte einen Einladungslink — dein Gegner spielt direkt im Browser mit.'
                  : 'Get a shareable invite link — your friend joins straight from their browser.'}
              </p>
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 text-xs">
            <label className="space-y-1">
              <span className="text-slate-300 font-semibold">{lang === 'de' ? 'Dein Name' : 'Your Name'}</span>
              <input
                type="text"
                value={name}
                maxLength={24}
                onChange={(e) => saveName(e.target.value)}
                className="w-full px-3 py-2 rounded-xl bg-obsidian border border-borderline text-white font-semibold focus:outline-none focus:border-gold"
                placeholder={defaultHostName}
              />
            </label>

            <div className="space-y-1">
              <span className="text-slate-300 font-semibold block">{lang === 'de' ? 'Zug-Timer' : 'Turn Timer'}</span>
              <div className="grid grid-cols-3 gap-1">
                {[
                  { v: 0, l: lang === 'de' ? '∞ Aus' : '∞ Off' },
                  { v: 180, l: '180s' },
                  { v: 300, l: '300s' },
                ].map((opt) => (
                  <button
                    key={opt.v}
                    type="button"
                    onClick={() => setTurnTimerSec(opt.v)}
                    className={`py-2 rounded-xl border text-xs font-bold transition ${
                      turnTimerSec === opt.v
                        ? 'bg-cyan-500/20 border-cyanfx text-cyan-200'
                        : 'bg-obsidian border-borderline text-slate-400 hover:text-white'
                    }`}
                  >
                    {opt.l}
                  </button>
                ))}
              </div>
            </div>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-3 text-xs">
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-slate-400 font-semibold">{lang === 'de' ? 'Match:' : 'Match:'}</span>
              {(['bo1', 'bo3'] as const).map((mf) => (
                <button
                  key={mf}
                  type="button"
                  onClick={() => setMatchFormat(mf)}
                  className={`px-2.5 py-1 rounded-lg border font-bold ${
                    matchFormat === mf
                      ? 'bg-cyan-500/20 border-cyanfx text-cyan-200'
                      : 'bg-obsidian border-borderline text-slate-400'
                  }`}
                >
                  {mf === 'bo3' ? 'Best of 3' : lang === 'de' ? 'Einzelspiel (Bo1)' : 'Single (Bo1)'}
                </button>
              ))}
              <span className="text-slate-600">|</span>
              {(['mr5', 'classic'] as const).map((f) => (
                <button
                  key={f}
                  type="button"
                  onClick={() => setFormat(f)}
                  className={`px-2.5 py-1 rounded-lg border font-bold ${
                    format === f
                      ? 'bg-gold/20 border-gold text-gold'
                      : 'bg-obsidian border-borderline text-slate-400'
                  }`}
                >
                  {f === 'mr5' ? 'MR5' : lang === 'de' ? 'Klassik' : 'Classic'}
                </button>
              ))}
            </div>
            <label className="inline-flex items-center gap-1.5 text-slate-300 cursor-pointer select-none">
              <input
                type="checkbox"
                checked={allowCoach}
                onChange={(e) => setAllowCoach(e.target.checked)}
                className="accent-amber-500"
              />
              <span>{lang === 'de' ? 'Lern-PvP (KI-Coach)' : 'Allow AI Coach'}</span>
            </label>
          </div>

          <button
            type="button"
            disabled={busy || !myDeck}
            onClick={() =>
              onCreateRoom({
                name: name.trim() || defaultHostName,
                deckId: myDeck?.id || selectedDeckId,
                format,
                matchFormat,
                turnTimerSec,
                allowCoach,
              })
            }
            className="w-full py-3 px-4 rounded-xl bg-gradient-to-r from-amber-500 to-yellow-500 hover:from-amber-400 hover:to-yellow-400 disabled:opacity-50 text-obsidian font-black text-sm flex items-center justify-center gap-2 shadow-lg transition"
          >
            <Swords className="w-4 h-4" />
            {busy
              ? lang === 'de'
                ? 'Erstelle Raum...'
                : 'Creating room...'
              : lang === 'de'
                ? 'PvP-Raum erstellen'
                : 'Create PvP Room'}
          </button>
        </div>

        {/* Join Room Card */}
        <div
          className={`rounded-2xl bg-gradient-to-br from-panel via-abyss to-slate-950 border p-5 space-y-4 shadow-xl ${
            initialJoinCode ? 'border-cyanfx shadow-glow' : 'border-borderline'
          }`}
        >
          <div className="flex items-center gap-2.5">
            <div className="w-9 h-9 rounded-xl bg-cyan-500/15 border border-cyan-400/40 flex items-center justify-center text-cyanfx">
              <DoorOpen className="w-5 h-5" />
            </div>
            <div>
              <h2 className="text-base font-extrabold text-white">
                {initialJoinCode
                  ? lang === 'de'
                    ? `Einladung zu Raum ${initialJoinCode}`
                    : `Invited to Room ${initialJoinCode}`
                  : lang === 'de'
                    ? 'Einem Raum beitreten'
                    : 'Join a Room'}
              </h2>
              <p className="text-xs text-slate-400">
                {lang === 'de'
                  ? 'Wähle unten dein Deck, gib den 6-stelligen Code ein und tritt bei.'
                  : 'Pick your deck below, enter the 6-character code, and join.'}
              </p>
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 text-xs">
            <label className="space-y-1">
              <span className="text-slate-300 font-semibold">{lang === 'de' ? 'Dein Name' : 'Your Name'}</span>
              <input
                type="text"
                value={name}
                maxLength={24}
                onChange={(e) => saveName(e.target.value)}
                className="w-full px-3 py-2 rounded-xl bg-obsidian border border-borderline text-white font-semibold focus:outline-none focus:border-cyanfx"
                placeholder={lang === 'de' ? 'Gast' : 'Guest'}
              />
            </label>

            <label className="space-y-1">
              <span className="text-slate-300 font-semibold">{lang === 'de' ? 'Raum-Code' : 'Room Code'}</span>
              <input
                type="text"
                value={joinCode}
                maxLength={8}
                onChange={(e) => setJoinCode(e.target.value.toUpperCase().replace(/[^A-Z0-9]/g, ''))}
                className="w-full px-3 py-2 rounded-xl bg-obsidian border border-borderline text-gold font-mono font-black tracking-widest uppercase focus:outline-none focus:border-cyanfx"
                placeholder="K7M4P2"
              />
            </label>
          </div>

          {myDeck && (
            <div className="flex items-center gap-2.5 p-2 rounded-xl bg-obsidian/70 border border-borderline text-xs">
              <img
                src={cardArtUrl(myDeck.cover_card_id || myDeck.main[0], 'cropped')}
                alt=""
                className="w-9 h-9 rounded-lg object-cover border border-cyan-500/50 shrink-0"
              />
              <div className="min-w-0">
                <div className="text-[10px] text-cyanfx font-semibold">
                  {lang === 'de' ? 'Ausgewähltes Deck:' : 'Selected Deck:'}
                </div>
                <div
                  className="font-bold text-white line-clamp-2 leading-tight"
                  title={lang === 'de' ? myDeck.name_de : myDeck.name_en}
                >
                  {lang === 'de' ? myDeck.name_de : myDeck.name_en}
                </div>
              </div>
            </div>
          )}

          <button
            type="button"
            disabled={busy || joinCode.trim().length < 4 || !myDeck}
            onClick={() =>
              onJoinRoom({
                code: joinCode.trim().toUpperCase(),
                inviteToken: initialInviteToken,
                name: name.trim() || (lang === 'de' ? 'Gast' : 'Guest'),
                deckId: myDeck?.id || selectedDeckId,
              })
            }
            className="w-full py-3 px-4 rounded-xl bg-gradient-to-r from-cyan-500 to-blue-500 hover:from-cyan-400 hover:to-blue-400 disabled:opacity-45 text-obsidian font-black text-sm flex items-center justify-center gap-2 shadow-lg transition"
          >
            <DoorOpen className="w-4 h-4" />
            {busy
              ? lang === 'de'
                ? 'Trete bei...'
                : 'Joining...'
              : lang === 'de'
                ? 'Raum beitreten'
                : 'Join Room'}
          </button>
        </div>
      </div>
    </div>
  );
};
