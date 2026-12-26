import React, { useEffect, useState } from 'react';
import {
  AlertCircle,
  CheckCircle2,
  Cloud,
  Eye,
  EyeOff,
  Loader2,
  LogIn,
  LogOut,
  ShieldCheck,
  Sparkles,
  Trash2,
  Trophy,
  UserPlus,
  X,
} from 'lucide-react';
import { deleteMyAccount, loginLocalAccount, logoutAccount, registerLocalAccount } from '../api';
import { AuthUser, Lang } from '../types';

interface Props {
  lang: Lang;
  user: AuthUser | null;
  googleEnabled: boolean;
  onClose: () => void;
  onAuthSuccess: (user: AuthUser) => void;
  onLogout: () => void;
  onAccountDeleted?: () => void;
}

function getInitials(name?: string, username?: string): string {
  const src = (name || username || '?').trim();
  const parts = src.split(/\s+/).filter(Boolean);
  if (parts.length >= 2) {
    return (parts[0][0] + parts[1][0]).toUpperCase();
  }
  return src.slice(0, 2).toUpperCase();
}

const GoogleIcon: React.FC<{ className?: string }> = ({ className = 'w-5 h-5' }) => (
  <svg className={className} viewBox="0 0 24 24" aria-hidden="true">
    <path
      fill="#4285F4"
      d="M23.49 12.27c0-.79-.07-1.54-.2-2.27H12v4.3h6.45c-.28 1.48-1.12 2.74-2.38 3.58v2.97h3.85c2.25-2.07 3.57-5.12 3.57-8.58z"
    />
    <path
      fill="#34A853"
      d="M12 24c3.24 0 5.95-1.07 7.93-2.91l-3.85-2.97c-1.07.72-2.44 1.15-4.08 1.15-3.14 0-5.8-2.12-6.75-4.97H1.27v3.07C3.24 21.3 7.31 24 12 24z"
    />
    <path
      fill="#FBBC05"
      d="M5.25 14.3a7.21 7.21 0 0 1 0-4.6V6.63H1.27a12 12 0 0 0 0 10.74l3.98-3.07z"
    />
    <path
      fill="#EA4335"
      d="M12 4.73c1.76 0 3.34.61 4.58 1.8l3.44-3.44C17.95 1.19 15.24 0 12 0 7.31 0 3.24 2.7 1.27 6.63l3.98 3.07c.95-2.85 3.61-4.97 6.75-4.97z"
    />
  </svg>
);

export const AuthModal: React.FC<Props> = ({
  lang,
  user,
  googleEnabled,
  onClose,
  onAuthSuccess,
  onLogout,
  onAccountDeleted,
}) => {
  const isDE = lang === 'de';
  const [tab, setTab] = useState<'login' | 'register'>('login');
  const [username, setUsername] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [password, setPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [avatarBroken, setAvatarBroken] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);

  useEffect(() => {
    setAvatarBroken(false);
  }, [user?.avatar_url]);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        onClose();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [onClose]);

  const switchTab = (next: 'login' | 'register') => {
    setTab(next);
    setError('');
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');

    const cleanUser = username.trim();
    const cleanDisplay = displayName.trim();

    if (cleanUser.length < 3) {
      setError(
        isDE
          ? 'Bitte mindestens 3 Zeichen für den Benutzernamen eingeben.'
          : 'Username must be at least 3 characters.',
      );
      return;
    }
    if (tab === 'register' && !/^[a-zA-Z0-9._-]+$/.test(cleanUser)) {
      setError(
        isDE
          ? 'Benutzername darf nur Buchstaben, Zahlen, Punkt, Unterstrich oder Bindestrich enthalten.'
          : 'Username may only contain letters, numbers, dots, underscores, or hyphens.',
      );
      return;
    }
    if (password.length < (tab === 'register' ? 6 : 1)) {
      setError(
        tab === 'register'
          ? isDE
            ? 'Das Passwort muss mindestens 6 Zeichen lang sein.'
            : 'Password must be at least 6 characters.'
          : isDE
            ? 'Bitte Passwort eingeben.'
            : 'Please enter your password.',
      );
      return;
    }

    setBusy(true);
    try {
      const res =
        tab === 'login'
          ? await loginLocalAccount({ username: cleanUser, password })
          : await registerLocalAccount({
              username: cleanUser,
              display_name: cleanDisplay || undefined,
              password,
            });
      onAuthSuccess(res.user);
    } catch (err) {
      const msg = err instanceof Error ? err.message : '';
      setError(
        msg ||
          (isDE
            ? 'Anmeldung fehlgeschlagen. Bitte Zugangsdaten prüfen.'
            : 'Authentication failed. Please check your credentials.'),
      );
    } finally {
      setBusy(false);
    }
  };

  const handleSignOut = async () => {
    setBusy(true);
    setError('');
    try {
      await logoutAccount();
      onLogout();
    } catch (err) {
      const msg = err instanceof Error ? err.message : '';
      setError(msg || (isDE ? 'Abmelden fehlgeschlagen.' : 'Sign out failed.'));
    } finally {
      setBusy(false);
    }
  };

  const handleDeleteAccount = async () => {
    setBusy(true);
    setError('');
    try {
      await deleteMyAccount();
      if (onAccountDeleted) onAccountDeleted();
      else onLogout();
    } catch (err) {
      const msg = err instanceof Error ? err.message : '';
      setError(msg || (isDE ? 'Konto konnte nicht gelöscht werden.' : 'Failed to delete account.'));
      setConfirmDelete(false);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-obsidian/85 backdrop-blur-sm p-3 sm:p-4 safe-y overflow-y-auto"
      role="dialog"
      aria-modal="true"
      aria-label={isDE ? 'Duellanten-Konto' : 'Duelist Account'}
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="relative w-full max-w-md rounded-2xl bg-gradient-to-b from-panel to-abyss border border-borderline shadow-2xl overflow-hidden my-auto">
        {/* Top Gold Accent Bar */}
        <div className="h-1 w-full bg-gradient-to-r from-amber-500/70 via-gold to-cyanfx/80" />

        {/* Header */}
        <div className="flex items-center justify-between px-5 pt-4 pb-3 border-b border-borderline/70">
          <div className="flex items-center gap-2.5">
            <div className="w-8 h-8 rounded-lg bg-gold/15 border border-gold/40 flex items-center justify-center text-gold">
              <Sparkles className="w-4 h-4" />
            </div>
            <div>
              <h2 className="text-base font-bold text-white leading-tight">
                {user
                  ? isDE
                    ? 'Duellanten-Profil'
                    : 'Duelist Profile'
                  : isDE
                    ? 'Konto & Cloud-Sync'
                    : 'Account & Cloud Sync'}
              </h2>
              <p className="text-[11px] text-slate-400">
                {user
                  ? isDE
                    ? 'Cloud-Historie, Elo & Favoriten aktiv'
                    : 'Cloud history, Elo & favorites active'
                  : isDE
                    ? '100 % optional — Spielen geht immer auch als Gast'
                    : '100% optional — you can always play as a guest'}
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="p-1.5 rounded-lg text-slate-400 hover:text-white hover:bg-slate-800/80 transition"
            aria-label={isDE ? 'Schließen' : 'Close'}
          >
            <X className="w-5 h-5" />
          </button>
        </div>

        {/* Body */}
        <div className="p-5 space-y-4">
          {user ? (
            <>
              {/* Logged-in Profile Card */}
              <div className="rounded-xl bg-abyss/90 border border-borderline p-4 flex items-center gap-4">
                {user.avatar_url && !avatarBroken ? (
                  <img
                    src={user.avatar_url}
                    alt={user.display_name || user.username}
                    referrerPolicy="no-referrer"
                    onError={() => setAvatarBroken(true)}
                    className="w-14 h-14 rounded-full object-cover border-2 border-gold/60 shadow-goldglow shrink-0"
                  />
                ) : (
                  <div className="w-14 h-14 rounded-full bg-gradient-to-br from-amber-500/30 to-gold/20 border-2 border-gold/60 flex items-center justify-center text-lg font-extrabold text-gold shrink-0">
                    {getInitials(user.display_name, user.username)}
                  </div>
                )}

                <div className="min-w-0 flex-1">
                  <div className="text-lg font-bold text-white truncate">
                    {user.display_name || user.username}
                  </div>
                  <div className="text-xs text-slate-400 truncate">@{user.username}</div>
                  {user.email && (
                    <div className="text-[11px] text-slate-500 truncate mt-0.5">{user.email}</div>
                  )}
                </div>
              </div>

              {/* Badges Row */}
              <div className="flex flex-wrap items-center gap-2">
                <span className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-gold/15 border border-gold/40 text-gold text-xs font-bold">
                  <Trophy className="w-3.5 h-3.5" />
                  <span>Elo {user.elo}</span>
                </span>
                <span className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-emerald-500/15 border border-emerald-500/35 text-emerald-300 text-xs font-semibold">
                  <Cloud className="w-3.5 h-3.5" />
                  <span>{isDE ? 'Cloud-Sync aktiv' : 'Cloud Sync Active'}</span>
                </span>
                {user.has_google && (
                  <span className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-slate-800/90 border border-borderline text-slate-200 text-xs font-medium">
                    <GoogleIcon className="w-3.5 h-3.5" />
                    <span>{isDE ? 'Google verknüpft' : 'Google Linked'}</span>
                  </span>
                )}
              </div>

              <div className="rounded-xl bg-slate-900/70 border border-borderline/70 px-3.5 py-2.5 text-xs text-slate-300 flex items-start gap-2.5">
                <CheckCircle2 className="w-4 h-4 text-cyanfx shrink-0 mt-0.5" />
                <span>
                  {isDE
                    ? 'Deine Match-Historie, Elo-Wertung, Bestenlisten-Platzierung und Deck-Favoriten werden automatisch zwischen allen Geräten synchronisiert.'
                    : 'Your match history, Elo rating, leaderboard rank, and favorite decks sync automatically across all devices.'}
                </span>
              </div>

              {error && (
                <div className="rounded-xl bg-rose-950/60 border border-rose-500/40 px-3.5 py-2.5 text-xs text-rose-200 flex items-start gap-2">
                  <AlertCircle className="w-4 h-4 text-rose-400 shrink-0 mt-0.5" />
                  <span>{error}</span>
                </div>
              )}

              <div className="flex items-center gap-2.5 pt-1">
                <button
                  type="button"
                  onClick={onClose}
                  className="flex-1 px-4 py-2.5 rounded-xl bg-slate-800/90 hover:bg-slate-700/90 border border-borderline text-slate-200 text-sm font-semibold transition"
                >
                  {isDE ? 'Schließen' : 'Close'}
                </button>
                <button
                  type="button"
                  disabled={busy}
                  onClick={handleSignOut}
                  className="flex-1 inline-flex items-center justify-center gap-2 px-4 py-2.5 rounded-xl bg-rose-600/20 hover:bg-rose-600/30 border border-rose-500/45 text-rose-200 text-sm font-semibold transition disabled:opacity-60"
                >
                  {busy ? (
                    <Loader2 className="w-4 h-4 animate-spin" />
                  ) : (
                    <LogOut className="w-4 h-4" />
                  )}
                  <span>{isDE ? 'Abmelden' : 'Sign Out'}</span>
                </button>
              </div>

              {/* 2-Step GDPR Art. 17 Account Deletion */}
              <div className="pt-3 border-t border-borderline/60">
                {confirmDelete ? (
                  <div className="rounded-xl bg-rose-950/70 border border-rose-500/50 p-3 space-y-2.5">
                    <p className="text-xs text-rose-100 leading-relaxed">
                      {isDE
                        ? 'Wirklich dauerhaft löschen? Dein Konto, deine Match-Historie, Elo-Wertung und Cloud-Favoriten werden unwiderruflich entfernt.'
                        : 'Permanently delete your account? Your profile, match history, Elo rating, and cloud favorites will be irreversibly removed.'}
                    </p>
                    <div className="flex items-center gap-2">
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => setConfirmDelete(false)}
                        className="flex-1 px-3 py-2 rounded-lg bg-slate-800 hover:bg-slate-700 text-slate-200 text-xs font-semibold transition"
                      >
                        {isDE ? 'Abbrechen' : 'Cancel'}
                      </button>
                      <button
                        type="button"
                        disabled={busy}
                        onClick={handleDeleteAccount}
                        className="flex-1 inline-flex items-center justify-center gap-1.5 px-3 py-2 rounded-lg bg-rose-600 hover:bg-rose-500 text-white text-xs font-extrabold transition disabled:opacity-60"
                      >
                        {busy ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Trash2 className="w-3.5 h-3.5" />}
                        <span>{isDE ? 'Endgültig löschen' : 'Confirm Delete'}</span>
                      </button>
                    </div>
                  </div>
                ) : (
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => setConfirmDelete(true)}
                    className="w-full inline-flex items-center justify-center gap-1.5 py-1.5 text-xs text-slate-400 hover:text-rose-300 transition"
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                    <span>{isDE ? 'Konto löschen' : 'Delete Account'}</span>
                  </button>
                )}
              </div>
            </>
          ) : (
            <>
              {/* Optional Login Reassurance Banner */}
              <div className="rounded-xl bg-cyanfx/10 border border-cyanfx/30 px-3.5 py-3 text-xs text-slate-200 flex items-start gap-2.5">
                <ShieldCheck className="w-4 h-4 text-cyanfx shrink-0 mt-0.5" />
                <div className="space-y-0.5 leading-relaxed">
                  <div className="font-semibold text-cyan-200">
                    {isDE ? 'Anmeldung ist 100 % optional' : 'Sign-in is 100% optional'}
                  </div>
                  <p className="text-slate-300">
                    {isDE
                      ? 'Du kannst jederzeit ohne Konto weiterspielen. Ein Konto speichert Cloud-Historie, Elo-Rang & Bestenliste und synchronisiert Favoriten zwischen Mac und Smartphone.'
                      : 'You can always play without an account. Signing in saves cloud match history, Elo rating, leaderboard rank & syncs favorites across your devices.'}
                  </p>
                </div>
              </div>

              {/* Google OAuth Button */}
              {googleEnabled && (
                <>
                  <a
                    href="/api/auth/google/start"
                    className="w-full inline-flex items-center justify-center gap-3 px-4 py-3 rounded-xl bg-white hover:bg-slate-100 active:scale-[0.99] text-slate-900 font-semibold text-sm shadow-md transition"
                  >
                    <GoogleIcon className="w-5 h-5 shrink-0" />
                    <span>{isDE ? 'Mit Google anmelden' : 'Sign in with Google'}</span>
                  </a>

                  <div className="flex items-center gap-3 text-[11px] text-slate-500 uppercase tracking-wider">
                    <div className="h-px flex-1 bg-borderline" />
                    <span>{isDE ? 'oder lokal' : 'or local account'}</span>
                    <div className="h-px flex-1 bg-borderline" />
                  </div>
                </>
              )}

              {/* Tab Switcher */}
              <div className="grid grid-cols-2 gap-1 p-1 rounded-xl bg-abyss border border-borderline">
                <button
                  type="button"
                  onClick={() => switchTab('login')}
                  className={`inline-flex items-center justify-center gap-1.5 py-2 rounded-lg text-xs font-bold transition ${
                    tab === 'login'
                      ? 'bg-panel text-gold border border-gold/40 shadow'
                      : 'text-slate-400 hover:text-slate-200'
                  }`}
                >
                  <LogIn className="w-3.5 h-3.5" />
                  <span>{isDE ? 'Anmelden' : 'Sign In'}</span>
                </button>
                <button
                  type="button"
                  onClick={() => switchTab('register')}
                  className={`inline-flex items-center justify-center gap-1.5 py-2 rounded-lg text-xs font-bold transition ${
                    tab === 'register'
                      ? 'bg-panel text-gold border border-gold/40 shadow'
                      : 'text-slate-400 hover:text-slate-200'
                  }`}
                >
                  <UserPlus className="w-3.5 h-3.5" />
                  <span>{isDE ? 'Konto erstellen' : 'Create Account'}</span>
                </button>
              </div>

              {/* Local Credentials Form (no autoFocus to prevent unwanted Android soft keyboard popup) */}
              <form onSubmit={handleSubmit} className="space-y-3" noValidate>
                <div>
                  <label
                    htmlFor="ygo-auth-username"
                    className="block text-xs font-semibold text-slate-300 mb-1"
                  >
                    {isDE ? 'Benutzername' : 'Username'}
                  </label>
                  <input
                    id="ygo-auth-username"
                    type="text"
                    value={username}
                    onChange={(e) => setUsername(e.target.value)}
                    autoComplete="username"
                    autoCapitalize="none"
                    autoCorrect="off"
                    spellCheck={false}
                    maxLength={24}
                    placeholder={isDE ? 'z. B. kaiba99' : 'e.g. kaiba99'}
                    className="w-full px-3.5 py-2.5 rounded-xl bg-abyss border border-borderline focus:border-cyanfx focus:outline-none text-sm text-white placeholder-slate-500 transition"
                  />
                </div>

                {tab === 'register' && (
                  <div>
                    <label
                      htmlFor="ygo-auth-display"
                      className="block text-xs font-semibold text-slate-300 mb-1"
                    >
                      {isDE ? 'Anzeigename (optional)' : 'Display Name (optional)'}
                    </label>
                    <input
                      id="ygo-auth-display"
                      type="text"
                      value={displayName}
                      onChange={(e) => setDisplayName(e.target.value)}
                      autoComplete="nickname"
                      maxLength={32}
                      placeholder={isDE ? 'z. B. Seto Kaiba' : 'e.g. Seto Kaiba'}
                      className="w-full px-3.5 py-2.5 rounded-xl bg-abyss border border-borderline focus:border-cyanfx focus:outline-none text-sm text-white placeholder-slate-500 transition"
                    />
                  </div>
                )}

                <div>
                  <label
                    htmlFor="ygo-auth-password"
                    className="block text-xs font-semibold text-slate-300 mb-1"
                  >
                    {isDE ? 'Passwort' : 'Password'}
                  </label>
                  <div className="relative">
                    <input
                      id="ygo-auth-password"
                      type={showPassword ? 'text' : 'password'}
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      autoComplete={tab === 'login' ? 'current-password' : 'new-password'}
                      maxLength={72}
                      placeholder={
                        tab === 'register'
                          ? isDE
                            ? 'Mindestens 6 Zeichen'
                            : 'At least 6 characters'
                          : '••••••••'
                      }
                      className="w-full pl-3.5 pr-10 py-2.5 rounded-xl bg-abyss border border-borderline focus:border-cyanfx focus:outline-none text-sm text-white placeholder-slate-500 transition"
                    />
                    <button
                      type="button"
                      onClick={() => setShowPassword((v) => !v)}
                      className="absolute right-2.5 top-1/2 -translate-y-1/2 p-1 text-slate-400 hover:text-slate-200 transition"
                      aria-label={
                        showPassword
                          ? isDE
                            ? 'Passwort verbergen'
                            : 'Hide password'
                          : isDE
                            ? 'Passwort anzeigen'
                            : 'Show password'
                      }
                    >
                      {showPassword ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
                    </button>
                  </div>
                </div>

                {error && (
                  <div className="rounded-xl bg-rose-950/60 border border-rose-500/40 px-3.5 py-2.5 text-xs text-rose-200 flex items-start gap-2">
                    <AlertCircle className="w-4 h-4 text-rose-400 shrink-0 mt-0.5" />
                    <span>{error}</span>
                  </div>
                )}

                <button
                  type="submit"
                  disabled={busy}
                  className="w-full inline-flex items-center justify-center gap-2 px-4 py-2.5 rounded-xl bg-gradient-to-r from-amber-500 to-gold hover:brightness-110 active:scale-[0.99] text-obsidian font-extrabold text-sm shadow-goldglow transition disabled:opacity-60"
                >
                  {busy ? (
                    <Loader2 className="w-4 h-4 animate-spin" />
                  ) : tab === 'login' ? (
                    <LogIn className="w-4 h-4" />
                  ) : (
                    <UserPlus className="w-4 h-4" />
                  )}
                  <span>
                    {tab === 'login'
                      ? isDE
                        ? 'Anmelden'
                        : 'Sign In'
                      : isDE
                        ? 'Konto erstellen'
                        : 'Create Account'}
                  </span>
                </button>
              </form>

              <button
                type="button"
                onClick={onClose}
                className="w-full py-1.5 text-xs text-slate-400 hover:text-slate-200 transition"
              >
                {isDE ? 'Als Gast weiterspielen' : 'Continue as Guest'}
              </button>
            </>
          )}
        </div>
      </div>
    </div>
  );
};
