import React, { useEffect, useRef, useState } from 'react';
import { Download, Share, X } from 'lucide-react';

interface BeforeInstallPromptEvent extends Event {
  readonly platforms: string[];
  readonly userChoice: Promise<{
    outcome: 'accepted' | 'dismissed';
    platform: string;
  }>;
  prompt(): Promise<void>;
}

export interface InstallPwaButtonProps {
  lang: 'de' | 'en';
}

function isRunningStandalone(): boolean {
  if (typeof window === 'undefined') return false;
  const nav = window.navigator as Navigator & { standalone?: boolean };
  return (
    window.matchMedia('(display-mode: standalone)').matches ||
    window.matchMedia('(display-mode: window-controls-overlay)').matches ||
    nav.standalone === true
  );
}

function detectSafari(): { isSafari: boolean; isMobile: boolean } {
  if (typeof navigator === 'undefined') return { isSafari: false, isMobile: false };
  const ua = navigator.userAgent;
  const isIOS =
    /iPad|iPhone|iPod/.test(ua) ||
    (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
  const isOtherBrowser = /Chrome|Chromium|CriOS|FxiOS|Edg|EdgiOS|OPR|SamsungBrowser|Android/i.test(ua);
  const isSafari = (/Safari/i.test(ua) && !isOtherBrowser) || (isIOS && !isOtherBrowser);
  return { isSafari, isMobile: isIOS };
}

export const InstallPwaButton: React.FC<InstallPwaButtonProps> = ({ lang }) => {
  const [standalone, setStandalone] = useState<boolean>(() => isRunningStandalone());
  const [deferredPrompt, setDeferredPrompt] = useState<BeforeInstallPromptEvent | null>(null);
  const [showSafariTip, setShowSafariTip] = useState(false);
  const [installing, setInstalling] = useState(false);
  const containerRef = useRef<HTMLDivElement | null>(null);

  const { isSafari, isMobile } = detectSafari();

  useEffect(() => {
    const mqStandalone = window.matchMedia('(display-mode: standalone)');
    const mqWco = window.matchMedia('(display-mode: window-controls-overlay)');
    const updateStandalone = () => setStandalone(isRunningStandalone());

    const handleBeforeInstall = (e: Event) => {
      e.preventDefault();
      setDeferredPrompt(e as BeforeInstallPromptEvent);
    };

    const handleInstalled = () => {
      setStandalone(true);
      setDeferredPrompt(null);
      setShowSafariTip(false);
    };

    window.addEventListener('beforeinstallprompt', handleBeforeInstall);
    window.addEventListener('appinstalled', handleInstalled);
    mqStandalone.addEventListener?.('change', updateStandalone);
    mqWco.addEventListener?.('change', updateStandalone);

    return () => {
      window.removeEventListener('beforeinstallprompt', handleBeforeInstall);
      window.removeEventListener('appinstalled', handleInstalled);
      mqStandalone.removeEventListener?.('change', updateStandalone);
      mqWco.removeEventListener?.('change', updateStandalone);
    };
  }, []);

  useEffect(() => {
    if (!showSafariTip) return;
    const handlePointerDown = (e: MouseEvent | TouchEvent) => {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) {
        setShowSafariTip(false);
      }
    };
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setShowSafariTip(false);
    };
    document.addEventListener('mousedown', handlePointerDown);
    document.addEventListener('touchstart', handlePointerDown);
    document.addEventListener('keydown', handleKeyDown);
    return () => {
      document.removeEventListener('mousedown', handlePointerDown);
      document.removeEventListener('touchstart', handlePointerDown);
      document.removeEventListener('keydown', handleKeyDown);
    };
  }, [showSafariTip]);

  if (standalone) return null;

  const handleInstallClick = async () => {
    if (!deferredPrompt || installing) return;
    setInstalling(true);
    try {
      await deferredPrompt.prompt();
      const choice = await deferredPrompt.userChoice;
      if (choice.outcome === 'accepted') {
        setStandalone(true);
      }
    } catch {
      // Ignore prompt cancellation errors
    } finally {
      setDeferredPrompt(null);
      setInstalling(false);
    }
  };

  if (deferredPrompt) {
    const label = lang === 'de' ? 'App installieren' : 'Install App';
    return (
      <button
        type="button"
        onClick={handleInstallClick}
        disabled={installing}
        className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg bg-gold/15 hover:bg-gold/25 border border-gold/45 text-xs font-bold text-gold transition active:scale-95 disabled:opacity-60"
        title={label}
      >
        <Download className="w-3.5 h-3.5 shrink-0" />
        <span className="hidden sm:inline">{label}</span>
        <span className="sm:hidden">App</span>
      </button>
    );
  }

  if (isSafari) {
    const tipTitle = lang === 'de' ? 'Als App installieren' : 'Install as App';
    const tipBody = isMobile
      ? lang === 'de'
        ? 'Safari: Teilen → Zum Home-Bildschirm'
        : 'Safari: Share → Add to Home Screen'
      : lang === 'de'
        ? 'Safari: Ablage → Zum Dock hinzufügen'
        : 'Safari: File → Add to Dock';

    return (
      <div ref={containerRef} className="relative">
        <button
          type="button"
          onClick={() => setShowSafariTip((v) => !v)}
          aria-expanded={showSafariTip}
          aria-haspopup="dialog"
          className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg bg-panel hover:bg-slate-800 border border-borderline text-xs font-bold text-slate-200 transition active:scale-95"
          title={tipTitle}
        >
          {isMobile ? (
            <Share className="w-3.5 h-3.5 text-cyanfx shrink-0" />
          ) : (
            <Download className="w-3.5 h-3.5 text-gold shrink-0" />
          )}
          <span>App</span>
        </button>

        {showSafariTip && (
          <div
            role="dialog"
            aria-label={tipTitle}
            className="absolute right-0 top-full mt-2 w-64 p-3 rounded-xl bg-abyss/95 border border-gold/40 shadow-2xl backdrop-blur z-50 text-left"
          >
            <div className="flex items-center justify-between gap-2 mb-1">
              <span className="text-xs font-extrabold text-gold">{tipTitle}</span>
              <button
                type="button"
                onClick={() => setShowSafariTip(false)}
                aria-label={lang === 'de' ? 'Schließen' : 'Close'}
                className="p-0.5 rounded text-slate-400 hover:text-slate-100 hover:bg-slate-800 transition"
              >
                <X className="w-3.5 h-3.5" />
              </button>
            </div>
            <p className="text-[11px] leading-relaxed text-slate-200 font-medium">{tipBody}</p>
          </div>
        )}
      </div>
    );
  }

  return null;
};
