import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { AlertCircle, Copy, Download, Loader2, Plus, Save, Search, Trash2, Upload } from 'lucide-react';
import {
  deleteDeck,
  fetchArchetypes,
  fetchCardsBatch,
  importYDK,
  saveDeck,
  searchCards,
} from '../api';
import { t } from '../i18n';
import { cardArtUrl, CardMeta, Deck, isExtraDeckCard, Lang } from '../types';
import { CardInspector } from './CardInspector';

interface Props {
  decks: Deck[];
  lang: Lang;
  beginnerHelp: boolean;
  onDecksChanged: () => void;
}

const NEW_DECK_ID = '__new__';
const PAGE_SIZE = 36;

type MobileTab = 'deck' | 'cards' | 'info';

interface DeckZonesProps {
  mainIds: number[];
  extraIds: number[];
  sideIds: number[];
  lang: Lang;
  onHoverCard: (id: number) => void;
  onInspectCard: (id: number) => void;
  onRemoveAt: (zone: 'main' | 'extra' | 'side', idx: number) => void;
}

const DeckZones = React.memo<DeckZonesProps>(
  ({ mainIds, extraIds, sideIds, lang, onHoverCard, onInspectCard, onRemoveAt }) => {
    const mainValid = mainIds.length >= 40 && mainIds.length <= 60;
    const removeTitle =
      lang === 'de' ? 'Rechtsklick/Doppelklick zum Entfernen' : 'Right/Double-click to remove';

    return (
      <div className="flex-1 overflow-y-auto p-3 space-y-4">
        {/* Main Deck */}
        <div>
          <div className="flex items-center justify-between text-xs font-bold mb-2">
            <span className="text-slate-200">MAIN DECK ({mainIds.length}/40–60)</span>
            <span className={mainValid ? 'text-emerald-400' : 'text-amber-400'}>
              {mainValid
                ? lang === 'de'
                  ? 'Spielbereit ✓'
                  : 'Legal ✓'
                : lang === 'de'
                  ? 'Mind. 40 Karten nötig'
                  : 'Needs 40–60 cards'}
            </span>
          </div>
          <div className="grid grid-cols-5 sm:grid-cols-8 gap-1.5">
            {mainIds.map((id, idx) => (
              <button
                key={`mn-${id}-${idx}`}
                type="button"
                onMouseEnter={() => onHoverCard(id)}
                onClick={() => onInspectCard(id)}
                onContextMenu={(e) => {
                  e.preventDefault();
                  onRemoveAt('main', idx);
                }}
                onDoubleClick={() => onRemoveAt('main', idx)}
                className="group relative aspect-[59/86] rounded overflow-hidden border border-borderline hover:border-rose-400 bg-slate-900"
                title={removeTitle}
              >
                <img
                  src={cardArtUrl(id, 'small')}
                  alt=""
                  loading="lazy"
                  decoding="async"
                  className="w-full h-full object-cover"
                />
                <span
                  onClick={(e) => {
                    e.stopPropagation();
                    onRemoveAt('main', idx);
                  }}
                  aria-label={lang === 'de' ? 'Karte entfernen' : 'Remove card'}
                  className="opacity-85 lg:opacity-0 lg:group-hover:opacity-100 absolute top-0.5 right-0.5 w-4 h-4 rounded-full bg-rose-600/90 text-white text-[10px] flex items-center justify-center transition-opacity"
                >
                  ×
                </span>
              </button>
            ))}
          </div>
        </div>

        {/* Extra Deck */}
        <div>
          <div className="text-xs font-bold text-purple-300 mb-2">
            EXTRA DECK ({extraIds.length}/15)
          </div>
          <div className="grid grid-cols-5 sm:grid-cols-8 gap-1.5">
            {extraIds.map((id, idx) => (
              <button
                key={`ex-${id}-${idx}`}
                type="button"
                onMouseEnter={() => onHoverCard(id)}
                onClick={() => onInspectCard(id)}
                onContextMenu={(e) => {
                  e.preventDefault();
                  onRemoveAt('extra', idx);
                }}
                onDoubleClick={() => onRemoveAt('extra', idx)}
                className="group relative aspect-[59/86] rounded overflow-hidden border border-purple-700/60 hover:border-rose-400 bg-slate-900"
                title={removeTitle}
              >
                <img
                  src={cardArtUrl(id, 'small')}
                  alt=""
                  loading="lazy"
                  decoding="async"
                  className="w-full h-full object-cover"
                />
                <span
                  onClick={(e) => {
                    e.stopPropagation();
                    onRemoveAt('extra', idx);
                  }}
                  aria-label={lang === 'de' ? 'Karte entfernen' : 'Remove card'}
                  className="opacity-85 lg:opacity-0 lg:group-hover:opacity-100 absolute top-0.5 right-0.5 w-4 h-4 rounded-full bg-rose-600/90 text-white text-[10px] flex items-center justify-center transition-opacity"
                >
                  ×
                </span>
              </button>
            ))}
          </div>
        </div>

        {/* Side Deck */}
        {sideIds.length > 0 && (
          <div>
            <div className="text-xs font-bold text-slate-400 mb-2">
              SIDE DECK ({sideIds.length}/15)
            </div>
            <div className="grid grid-cols-5 sm:grid-cols-8 gap-1.5">
              {sideIds.map((id, idx) => (
                <button
                  key={`sd-${id}-${idx}`}
                  type="button"
                  onMouseEnter={() => onHoverCard(id)}
                  onClick={() => onInspectCard(id)}
                  onContextMenu={(e) => {
                    e.preventDefault();
                    onRemoveAt('side', idx);
                  }}
                  onDoubleClick={() => onRemoveAt('side', idx)}
                  className="group relative aspect-[59/86] rounded overflow-hidden border border-slate-700 hover:border-rose-400 bg-slate-900"
                  title={removeTitle}
                >
                  <img
                    src={cardArtUrl(id, 'small')}
                    alt=""
                    loading="lazy"
                    decoding="async"
                    className="w-full h-full object-cover"
                  />
                  <span
                    onClick={(e) => {
                      e.stopPropagation();
                      onRemoveAt('side', idx);
                    }}
                    aria-label={lang === 'de' ? 'Karte entfernen' : 'Remove card'}
                    className="opacity-85 lg:opacity-0 lg:group-hover:opacity-100 absolute top-0.5 right-0.5 w-4 h-4 rounded-full bg-rose-600/90 text-white text-[10px] flex items-center justify-center transition-opacity"
                  >
                    ×
                  </span>
                </button>
              ))}
            </div>
          </div>
        )}
      </div>
    );
  },
);
DeckZones.displayName = 'DeckZones';

interface ArchetypeSelectProps {
  value: string;
  archetypes: string[];
  lang: Lang;
  onChange: (value: string) => void;
}

const ArchetypeSelect = React.memo<ArchetypeSelectProps>(
  ({ value, archetypes, lang, onChange }) => (
    <select
      value={value}
      onChange={(e) => onChange(e.target.value)}
      className="px-2 py-1 rounded bg-obsidian border border-borderline text-slate-200 col-span-2 sm:col-span-1"
    >
      <option value="">{lang === 'de' ? 'Thema (Alle)' : 'Archetype (All)'}</option>
      {archetypes.map((a) => (
        <option key={a} value={a}>
          {a}
        </option>
      ))}
    </select>
  ),
);
ArchetypeSelect.displayName = 'ArchetypeSelect';

interface SearchResultsGridProps {
  results: CardMeta[];
  total: number;
  loading: boolean;
  loadingMore: boolean;
  copyCounts: Map<number, number>;
  lang: Lang;
  onHoverCard: (id: number) => void;
  onAddCard: (c: CardMeta, toSide?: boolean) => void;
  onLoadMore: () => void;
}

const SearchResultsGrid = React.memo<SearchResultsGridProps>(
  ({
    results,
    total,
    loading,
    loadingMore,
    copyCounts,
    lang,
    onHoverCard,
    onAddCard,
    onLoadMore,
  }) => {
    const hasMore = results.length < total;
    const addLabel = lang === 'de' ? '+ Rein' : '+ Add';
    const clickHint = lang === 'de' ? 'Klick zum Hinzufügen' : 'Click to add';

    return (
      <div className="flex-1 overflow-y-auto p-2.5 flex flex-col gap-3">
        <div className="grid grid-cols-3 sm:grid-cols-4 gap-2 content-start">
          {results.map((c) => {
            const copies = copyCounts.get(c.id) || 0;
            const displayName = lang === 'de' ? c.name_de || c.name_en : c.name_en || c.name_de;
            return (
              <div
                key={c.id}
                onMouseEnter={() => onHoverCard(c.id)}
                onClick={() => onAddCard(c, false)}
                onContextMenu={(e) => {
                  e.preventDefault();
                  onAddCard(c, true);
                }}
                className="group cursor-pointer rounded-lg bg-abyss border border-borderline hover:border-cyanfx p-1 flex flex-col gap-1 transition"
                title={`${displayName} — ${clickHint}`}
              >
                <div className="relative aspect-[59/86] rounded overflow-hidden bg-slate-900">
                  <img
                    src={cardArtUrl(c.id, 'small')}
                    alt=""
                    loading="lazy"
                    decoding="async"
                    className="w-full h-full object-cover"
                  />
                  {copies > 0 && (
                    <span className="absolute top-1 left-1 px-1.5 py-0.5 rounded bg-gold text-obsidian font-black text-[10px]">
                      ×{copies}
                    </span>
                  )}
                  <span className="opacity-0 group-hover:opacity-100 absolute inset-0 bg-cyan-500/20 flex items-center justify-center transition-opacity">
                    <span className="px-2 py-0.5 rounded bg-obsidian/90 text-cyanfx text-[10px] font-bold">
                      {addLabel}
                    </span>
                  </span>
                </div>
                <div className="text-[10px] text-slate-200 truncate font-medium px-0.5">
                  {displayName}
                </div>
              </div>
            );
          })}
        </div>

        {!loading && results.length === 0 && (
          <div className="text-center text-xs text-slate-400 py-8">
            {lang === 'de' ? 'Keine Karten gefunden.' : 'No cards found.'}
          </div>
        )}

        {hasMore && (
          <div className="flex justify-center pb-2">
            <button
              type="button"
              disabled={loadingMore}
              onClick={onLoadMore}
              className="inline-flex items-center gap-1.5 px-4 py-2 rounded-xl bg-slate-800 hover:bg-slate-700 border border-borderline text-xs font-bold text-cyanfx transition disabled:opacity-50"
            >
              {loadingMore && <Loader2 className="w-3.5 h-3.5 animate-spin" />}
              {lang === 'de'
                ? `Mehr laden (${results.length} / ${total.toLocaleString()})`
                : `Load more (${results.length} / ${total.toLocaleString()})`}
            </button>
          </div>
        )}
      </div>
    );
  },
);
SearchResultsGrid.displayName = 'SearchResultsGrid';

export const DeckBuilder: React.FC<Props> = ({ decks, lang, beginnerHelp, onDecksChanged }) => {
  const [selectedDeckId, setSelectedDeckId] = useState<string>('');
  const [deckName, setDeckName] = useState('');
  const [deckDesc, setDeckDesc] = useState('');
  const [mainIds, setMainIds] = useState<number[]>([]);
  const [extraIds, setExtraIds] = useState<number[]>([]);
  const [sideIds, setSideIds] = useState<number[]>([]);
  const [isCustom, setIsCustom] = useState(false);

  const [inspectId, setInspectId] = useState<number | null>(null);
  const [statusMsg, setStatusMsg] = useState<string>('');
  const [errorMsg, setErrorMsg] = useState<string>('');
  const [mobileTab, setMobileTab] = useState<MobileTab>('deck');

  // Search filters & pagination
  const [q, setQ] = useState('');
  const [category, setCategory] = useState('');
  const [subtype, setSubtype] = useState('');
  const [archetype, setArchetype] = useState('');
  const [attribute, setAttribute] = useState('');
  const [level, setLevel] = useState('');
  const [results, setResults] = useState<CardMeta[]>([]);
  const [total, setTotal] = useState(0);
  const [searching, setSearching] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [archetypes, setArchetypes] = useState<string[]>([]);
  const [showImport, setShowImport] = useState(false);
  const [ydkText, setYdkText] = useState('');
  const [ydkName, setYdkName] = useState('');

  const hoverTimerRef = useRef<number | null>(null);
  const loadMoreCtrlRef = useRef<AbortController | null>(null);
  const langRef = useRef<Lang>(lang);
  langRef.current = lang;

  useEffect(() => {
    fetchArchetypes().then(setArchetypes).catch(() => {});
  }, []);

  useEffect(() => {
    return () => {
      if (hoverTimerRef.current !== null) window.clearTimeout(hoverTimerRef.current);
      loadMoreCtrlRef.current?.abort();
    };
  }, []);

  const loadDeck = useCallback((d: Deck) => {
    setSelectedDeckId(d.id);
    setDeckName(langRef.current === 'de' ? d.name_de : d.name_en);
    setDeckDesc(langRef.current === 'de' ? d.desc_de : d.desc_en);
    setMainIds([...d.main]);
    setExtraIds([...d.extra]);
    setSideIds([...(d.side || [])]);
    setIsCustom(d.is_custom);
    setErrorMsg('');

    const allIds = [...d.main, ...d.extra, ...(d.side || [])];
    if (allIds.length > 0) {
      setInspectId((prev) => prev || allIds[0]);
      // Prime api.ts cardCache in background without triggering React re-renders
      fetchCardsBatch(allIds).catch(() => {});
    }
  }, []);

  // Load initial deck once when decks arrive; never reset unsaved edits on lang/decks updates!
  useEffect(() => {
    if (selectedDeckId === '' && decks.length > 0) {
      loadDeck(decks[0]);
    }
  }, [decks, selectedDeckId, loadDeck]);

  // Debounced, race-free FTS5 card search (240ms + AbortController + limit 36)
  useEffect(() => {
    loadMoreCtrlRef.current?.abort();
    const ctrl = new AbortController();
    setSearching(true);
    const timer = window.setTimeout(() => {
      searchCards(
        {
          q,
          category,
          subtype,
          archetype,
          attribute,
          level,
          limit: PAGE_SIZE,
          offset: 0,
        },
        ctrl.signal,
      )
        .then((res) => {
          if (ctrl.signal.aborted) return;
          setResults(res.cards || []);
          setTotal(res.total || 0);
        })
        .catch((err) => {
          if (ctrl.signal.aborted || (err instanceof Error && err.name === 'AbortError')) return;
        })
        .finally(() => {
          if (!ctrl.signal.aborted) setSearching(false);
        });
    }, 240);

    return () => {
      window.clearTimeout(timer);
      ctrl.abort();
    };
  }, [q, category, subtype, archetype, attribute, level]);

  const handleLoadMore = useCallback(() => {
    if (loadingMore || results.length >= total) return;
    loadMoreCtrlRef.current?.abort();
    const ctrl = new AbortController();
    loadMoreCtrlRef.current = ctrl;
    setLoadingMore(true);

    searchCards(
      {
        q,
        category,
        subtype,
        archetype,
        attribute,
        level,
        limit: PAGE_SIZE,
        offset: results.length,
      },
      ctrl.signal,
    )
      .then((res) => {
        if (ctrl.signal.aborted) return;
        const nextCards = res.cards || [];
        setResults((prev) => {
          const seen = new Set(prev.map((x) => x.id));
          const merged = [...prev];
          for (const c of nextCards) {
            if (!seen.has(c.id)) {
              seen.add(c.id);
              merged.push(c);
            }
          }
          return merged;
        });
        setTotal(res.total || 0);
      })
      .catch(() => {})
      .finally(() => {
        if (!ctrl.signal.aborted) setLoadingMore(false);
      });
  }, [loadingMore, results.length, total, q, category, subtype, archetype, attribute, level]);

  const copyCounts = useMemo(() => {
    const map = new Map<number, number>();
    for (const id of mainIds) map.set(id, (map.get(id) || 0) + 1);
    for (const id of extraIds) map.set(id, (map.get(id) || 0) + 1);
    for (const id of sideIds) map.set(id, (map.get(id) || 0) + 1);
    return map;
  }, [mainIds, extraIds, sideIds]);

  const hoverInspect = useCallback((id: number) => {
    if (hoverTimerRef.current !== null) window.clearTimeout(hoverTimerRef.current);
    hoverTimerRef.current = window.setTimeout(() => {
      setInspectId(id);
      hoverTimerRef.current = null;
    }, 90);
  }, []);

  const inspectImmediate = useCallback((id: number) => {
    if (hoverTimerRef.current !== null) {
      window.clearTimeout(hoverTimerRef.current);
      hoverTimerRef.current = null;
    }
    setInspectId(id);
  }, []);

  const addCard = useCallback(
    (c: CardMeta, toSide = false) => {
      inspectImmediate(c.id);
      const curCopies = copyCounts.get(c.id) || 0;
      if (curCopies >= 3) {
        setErrorMsg(
          langRef.current === 'de'
            ? 'Maximal 3 Kopien pro Karte erlaubt.'
            : 'Max 3 copies per card allowed.',
        );
        return;
      }
      if (toSide) {
        setSideIds((prev) => (prev.length >= 15 ? prev : [...prev, c.id]));
      } else if (isExtraDeckCard(c.type)) {
        setExtraIds((prev) => (prev.length >= 15 ? prev : [...prev, c.id]));
      } else {
        setMainIds((prev) => (prev.length >= 60 ? prev : [...prev, c.id]));
      }
      setErrorMsg('');
      setStatusMsg('');
    },
    [copyCounts, inspectImmediate],
  );

  const removeAt = useCallback((zone: 'main' | 'extra' | 'side', idx: number) => {
    if (zone === 'main') setMainIds((prev) => prev.filter((_, i) => i !== idx));
    if (zone === 'extra') setExtraIds((prev) => prev.filter((_, i) => i !== idx));
    if (zone === 'side') setSideIds((prev) => prev.filter((_, i) => i !== idx));
  }, []);

  const handleSelectDeckChange = (nextId: string) => {
    if (nextId === NEW_DECK_ID) return;
    const found = decks.find((d) => d.id === nextId);
    if (found) loadDeck(found);
  };

  const handleNewDeck = () => {
    setSelectedDeckId(NEW_DECK_ID);
    setIsCustom(true);
    setDeckName(lang === 'de' ? 'Neues Deck' : 'New Deck');
    setDeckDesc('');
    setMainIds([]);
    setExtraIds([]);
    setSideIds([]);
    setStatusMsg('');
    setErrorMsg('');
  };

  const handleSave = async (asNewCopy = false) => {
    setErrorMsg('');
    setStatusMsg('');
    try {
      const isNewUnsaved = selectedDeckId === NEW_DECK_ID || selectedDeckId === '';
      const saved = await saveDeck({
        id: asNewCopy || !isCustom || isNewUnsaved ? '' : selectedDeckId,
        name_de: asNewCopy ? `${deckName} (Kopie)` : deckName,
        name_en: asNewCopy ? `${deckName} (Copy)` : deckName,
        desc_de: deckDesc,
        desc_en: deckDesc,
        main: mainIds,
        extra: extraIds,
        side: sideIds,
      });
      onDecksChanged();
      setSelectedDeckId(saved.id);
      setIsCustom(saved.is_custom);
      setStatusMsg(lang === 'de' ? `Gespeichert: ${saved.name_de}` : `Saved: ${saved.name_en}`);
    } catch (e: unknown) {
      setErrorMsg(e instanceof Error ? e.message : String(e));
    }
  };

  const handleDelete = async () => {
    if (!isCustom || selectedDeckId === NEW_DECK_ID || !selectedDeckId) return;
    const confirmed = window.confirm(
      lang === 'de'
        ? `Deck „${deckName || selectedDeckId}“ wirklich dauerhaft löschen?`
        : `Permanently delete deck "${deckName || selectedDeckId}"?`,
    );
    if (!confirmed) return;

    setErrorMsg('');
    setStatusMsg('');
    try {
      await deleteDeck(selectedDeckId);
      onDecksChanged();
      const remaining = decks.filter((d) => d.id !== selectedDeckId);
      if (remaining.length > 0) {
        loadDeck(remaining[0]);
      } else {
        handleNewDeck();
      }
      setStatusMsg(lang === 'de' ? 'Deck gelöscht.' : 'Deck deleted.');
    } catch (e: unknown) {
      setErrorMsg(e instanceof Error ? e.message : String(e));
    }
  };

  const handleImportYDK = async () => {
    setErrorMsg('');
    setStatusMsg('');
    try {
      const saved = await importYDK(ydkName || 'YDK Deck', ydkText);
      onDecksChanged();
      loadDeck(saved);
      setShowImport(false);
      setYdkText('');
      setYdkName('');
      setStatusMsg(lang === 'de' ? `Importiert: ${saved.name_de}` : `Imported: ${saved.name_en}`);
    } catch (e: unknown) {
      setErrorMsg(e instanceof Error ? e.message : String(e));
    }
  };

  const canExportYdk = selectedDeckId !== '' && selectedDeckId !== NEW_DECK_ID;
  const canDeleteDeck = isCustom && selectedDeckId !== '' && selectedDeckId !== NEW_DECK_ID;

  return (
    <div className="h-[calc(100dvh-44px)] flex flex-col lg:grid lg:grid-cols-12 gap-2.5 lg:gap-3 p-2.5 lg:p-3 overflow-hidden">
      {/* Mobile 3-Tab Switcher (< lg) */}
      <div className="lg:hidden grid grid-cols-3 gap-1 p-1 rounded-xl bg-panel border border-borderline shrink-0">
        {(
          [
            ['deck', `Deck (${mainIds.length})`],
            ['cards', lang === 'de' ? 'Karten' : 'Cards'],
            ['info', 'Info'],
          ] as const
        ).map(([id, label]) => (
          <button
            key={id}
            type="button"
            onClick={() => setMobileTab(id)}
            className={`py-1.5 px-2 rounded-lg text-xs font-bold transition ${
              mobileTab === id
                ? 'bg-gold/20 text-gold border border-gold/50'
                : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            {label}
          </button>
        ))}
      </div>

      {/* Left: Card Inspector */}
      <div
        className={`${
          mobileTab === 'info' ? 'flex flex-1 min-h-0' : 'hidden'
        } lg:flex lg:col-span-3 flex-col rounded-2xl bg-panel border border-borderline overflow-hidden`}
      >
        <div className="px-3 py-2 border-b border-borderline text-xs font-bold text-slate-300 uppercase tracking-wider shrink-0">
          {t('cardInspector', lang)}
        </div>
        <div className="flex-1 min-h-0 overflow-hidden">
          <CardInspector cardId={inspectId} lang={lang} beginnerHelp={beginnerHelp} />
        </div>
      </div>

      {/* Center: Deck Contents */}
      <div
        className={`${
          mobileTab === 'deck' ? 'flex flex-1 min-h-0' : 'hidden'
        } lg:flex lg:col-span-5 flex-col rounded-2xl bg-panel border border-borderline overflow-hidden`}
      >
        <div className="p-3 border-b border-borderline space-y-2.5 bg-abyss/60 shrink-0">
          <div className="flex flex-wrap items-center gap-2">
            <select
              value={selectedDeckId}
              onChange={(e) => handleSelectDeckChange(e.target.value)}
              className="flex-1 min-w-[160px] px-2.5 py-1.5 rounded-lg bg-obsidian border border-borderline text-xs font-semibold text-white"
            >
              {selectedDeckId === NEW_DECK_ID && (
                <option value={NEW_DECK_ID}>
                  [{lang === 'de' ? 'NEU' : 'NEW'}] {deckName || (lang === 'de' ? 'Neues Deck' : 'New Deck')} ({mainIds.length}/{extraIds.length})
                </option>
              )}
              {decks.map((d) => (
                <option key={d.id} value={d.id}>
                  [{d.category.toUpperCase()}] {lang === 'de' ? d.name_de : d.name_en} ({d.main.length}/{d.extra.length})
                </option>
              ))}
            </select>
            <button
              type="button"
              onClick={handleNewDeck}
              className="px-2.5 py-1.5 rounded-lg bg-slate-800 hover:bg-slate-700 border border-borderline text-xs font-semibold flex items-center gap-1"
            >
              <Plus className="w-3.5 h-3.5" /> {lang === 'de' ? 'Neu' : 'New'}
            </button>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <input
              value={deckName}
              onChange={(e) => setDeckName(e.target.value)}
              placeholder={lang === 'de' ? 'Deck-Name' : 'Deck Name'}
              className="flex-1 min-w-[120px] px-2.5 py-1.5 rounded-lg bg-obsidian border border-borderline text-xs text-white"
            />
            <button
              type="button"
              onClick={() => handleSave(false)}
              className="px-3 py-1.5 rounded-lg bg-amber-500 hover:bg-amber-400 text-obsidian font-bold text-xs flex items-center gap-1"
            >
              <Save className="w-3.5 h-3.5" />{' '}
              {isCustom
                ? lang === 'de'
                  ? 'Speichern'
                  : 'Save'
                : lang === 'de'
                  ? 'Als Kopie speichern'
                  : 'Save Copy'}
            </button>
            {isCustom && selectedDeckId !== NEW_DECK_ID && (
              <button
                type="button"
                onClick={() => handleSave(true)}
                className="p-1.5 rounded-lg bg-slate-800 hover:bg-slate-700 border border-borderline text-slate-300"
                title={lang === 'de' ? 'Duplizieren' : 'Duplicate'}
                aria-label={lang === 'de' ? 'Duplizieren' : 'Duplicate'}
              >
                <Copy className="w-3.5 h-3.5" />
              </button>
            )}
            {canExportYdk ? (
              <a
                href={`/api/decks/${encodeURIComponent(selectedDeckId)}/ydk`}
                className="p-1.5 rounded-lg bg-slate-800 hover:bg-slate-700 border border-borderline text-slate-300"
                title="Export .ydk"
                aria-label="Export .ydk"
              >
                <Download className="w-3.5 h-3.5" />
              </a>
            ) : (
              <button
                type="button"
                disabled
                className="p-1.5 rounded-lg bg-slate-900 border border-borderline text-slate-600 opacity-50 cursor-not-allowed"
                title={
                  lang === 'de'
                    ? 'Deck zuerst speichern für .ydk-Export'
                    : 'Save deck first to export .ydk'
                }
                aria-label="Export .ydk"
              >
                <Download className="w-3.5 h-3.5" />
              </button>
            )}
            <button
              type="button"
              onClick={() => setShowImport(!showImport)}
              className="p-1.5 rounded-lg bg-slate-800 hover:bg-slate-700 border border-borderline text-slate-300"
              title="Import .ydk"
              aria-label="Import .ydk"
            >
              <Upload className="w-3.5 h-3.5" />
            </button>
            {canDeleteDeck && (
              <button
                type="button"
                onClick={handleDelete}
                className="p-1.5 rounded-lg bg-rose-950 hover:bg-rose-900 border border-rose-700 text-rose-300"
                title={lang === 'de' ? 'Löschen' : 'Delete'}
                aria-label={lang === 'de' ? 'Löschen' : 'Delete'}
              >
                <Trash2 className="w-3.5 h-3.5" />
              </button>
            )}
          </div>

          {showImport && (
            <div className="p-2.5 rounded-xl bg-obsidian border border-cyan-600/50 space-y-2">
              <div className="flex flex-wrap items-center gap-2">
                <input
                  value={ydkName}
                  onChange={(e) => setYdkName(e.target.value)}
                  placeholder={lang === 'de' ? 'Deck-Name...' : 'Deck Name...'}
                  className="flex-1 min-w-[140px] px-2.5 py-1 rounded bg-abyss border border-borderline text-xs"
                />
                <label className="px-2.5 py-1 rounded bg-slate-800 hover:bg-slate-700 border border-borderline text-xs text-cyanfx font-semibold cursor-pointer">
                  {lang === 'de' ? '.ydk Datei wählen' : 'Choose .ydk file'}
                  <input
                    type="file"
                    accept=".ydk,.txt"
                    className="hidden"
                    onChange={(e) => {
                      const file = e.target.files?.[0];
                      if (!file) return;
                      if (!ydkName) setYdkName(file.name.replace(/\.ydk$/i, '').replace(/_/g, ' '));
                      file.text().then(setYdkText);
                    }}
                  />
                </label>
              </div>
              <textarea
                value={ydkText}
                onChange={(e) => setYdkText(e.target.value)}
                rows={4}
                placeholder="#main&#10;89631139&#10;#extra&#10;!side"
                className="w-full px-2.5 py-1.5 rounded bg-abyss border border-borderline text-xs font-mono"
              />
              <button
                type="button"
                onClick={handleImportYDK}
                className="px-3 py-1.5 rounded-lg bg-cyan-500 hover:bg-cyan-400 text-obsidian font-bold text-xs"
              >
                {lang === 'de' ? '.ydk importieren' : 'Import .ydk'}
              </button>
            </div>
          )}

          {errorMsg && (
            <div className="rounded-lg bg-rose-950/70 border border-rose-500/50 px-2.5 py-1.5 text-xs text-rose-200 flex items-center gap-1.5">
              <AlertCircle className="w-3.5 h-3.5 text-rose-400 shrink-0" />
              <span>{errorMsg}</span>
            </div>
          )}
          {statusMsg && <div className="text-xs text-cyanfx font-medium">{statusMsg}</div>}
        </div>

        {/* Main / Extra / Side Card Grids */}
        <DeckZones
          mainIds={mainIds}
          extraIds={extraIds}
          sideIds={sideIds}
          lang={lang}
          onHoverCard={hoverInspect}
          onInspectCard={inspectImmediate}
          onRemoveAt={removeAt}
        />
      </div>

      {/* Right: 14,800+ Card Pool Search */}
      <div
        className={`${
          mobileTab === 'cards' ? 'flex flex-1 min-h-0' : 'hidden'
        } lg:flex lg:col-span-4 flex-col rounded-2xl bg-panel border border-borderline overflow-hidden`}
      >
        <div className="p-3 border-b border-borderline space-y-2 bg-abyss/60 shrink-0">
          <div className="relative">
            <Search className="w-4 h-4 text-slate-400 absolute left-2.5 top-1/2 -translate-y-1/2" />
            <input
              value={q}
              onChange={(e) => setQ(e.target.value)}
              placeholder={t('searchPlaceholder', lang)}
              className="w-full pl-8 pr-3 py-1.5 rounded-lg bg-obsidian border border-borderline text-xs text-white focus:outline-none focus:border-cyanfx"
            />
          </div>
          <div className="grid grid-cols-2 sm:grid-cols-3 gap-1.5 text-xs">
            <select
              value={category}
              onChange={(e) => setCategory(e.target.value)}
              className="px-2 py-1 rounded bg-obsidian border border-borderline text-slate-200"
            >
              <option value="">{lang === 'de' ? 'Alle Kategorien' : 'All Categories'}</option>
              <option value="monster">Monster</option>
              <option value="spell">{lang === 'de' ? 'Zauber' : 'Spell'}</option>
              <option value="trap">{lang === 'de' ? 'Falle' : 'Trap'}</option>
              <option value="extra">Extra Deck</option>
            </select>
            <select
              value={subtype}
              onChange={(e) => setSubtype(e.target.value)}
              className="px-2 py-1 rounded bg-obsidian border border-borderline text-slate-200"
            >
              <option value="">{lang === 'de' ? 'Alle Subtypen' : 'All Subtypes'}</option>
              <option value="fusion">Fusion</option>
              <option value="synchro">Synchro</option>
              <option value="xyz">Xyz</option>
              <option value="link">Link</option>
              <option value="ritual">Ritual</option>
              <option value="pendulum">{lang === 'de' ? 'Pendel' : 'Pendulum'}</option>
              <option value="tuner">{lang === 'de' ? 'Empfänger' : 'Tuner'}</option>
              <option value="quickplay">{lang === 'de' ? 'Schnellzauber' : 'Quick-Play'}</option>
              <option value="counter">{lang === 'de' ? 'Konterfalle' : 'Counter Trap'}</option>
            </select>
            <ArchetypeSelect
              value={archetype}
              archetypes={archetypes}
              lang={lang}
              onChange={setArchetype}
            />
            <select
              value={attribute}
              onChange={(e) => setAttribute(e.target.value)}
              className="px-2 py-1 rounded bg-obsidian border border-borderline text-slate-200"
            >
              <option value="">{lang === 'de' ? 'Eigenschaft' : 'Attribute'}</option>
              <option value="16">{lang === 'de' ? 'LICHT' : 'LIGHT'}</option>
              <option value="32">{lang === 'de' ? 'FINSTERNIS' : 'DARK'}</option>
              <option value="1">{lang === 'de' ? 'ERDE' : 'EARTH'}</option>
              <option value="2">{lang === 'de' ? 'WASSER' : 'WATER'}</option>
              <option value="4">{lang === 'de' ? 'FEUER' : 'FIRE'}</option>
              <option value="8">WIND</option>
            </select>
            <input
              type="number"
              min={1}
              max={12}
              value={level}
              onChange={(e) => setLevel(e.target.value)}
              placeholder={lang === 'de' ? 'Stufe/Rang' : 'Lv/Rank'}
              className="px-2 py-1 rounded bg-obsidian border border-borderline text-slate-200"
            />
            <div className="flex items-center justify-end gap-1.5 text-[11px] text-slate-400 font-mono">
              {searching && <Loader2 className="w-3 h-3 animate-spin text-cyanfx" />}
              <span>
                {total.toLocaleString()} {lang === 'de' ? 'Treffer' : 'hits'}
              </span>
            </div>
          </div>
        </div>

        <SearchResultsGrid
          results={results}
          total={total}
          loading={searching}
          loadingMore={loadingMore}
          copyCounts={copyCounts}
          lang={lang}
          onHoverCard={hoverInspect}
          onAddCard={addCard}
          onLoadMore={handleLoadMore}
        />
      </div>
    </div>
  );
};
