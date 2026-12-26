import React, { useEffect, useState } from 'react';
import { Copy, Download, Plus, Save, Search, Trash2, Upload } from 'lucide-react';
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

export const DeckBuilder: React.FC<Props> = ({ decks, lang, beginnerHelp, onDecksChanged }) => {
  const [selectedDeckId, setSelectedDeckId] = useState<string>(decks[0]?.id || '');
  const [deckName, setDeckName] = useState('');
  const [deckDesc, setDeckDesc] = useState('');
  const [mainIds, setMainIds] = useState<number[]>([]);
  const [extraIds, setExtraIds] = useState<number[]>([]);
  const [sideIds, setSideIds] = useState<number[]>([]);
  const [isCustom, setIsCustom] = useState(false);

  const [cardMap, setCardMap] = useState<Record<number, CardMeta>>({});
  const [inspectId, setInspectId] = useState<number | null>(null);
  const [statusMsg, setStatusMsg] = useState<string>('');

  // Search filters
  const [q, setQ] = useState('');
  const [category, setCategory] = useState('');
  const [subtype, setSubtype] = useState('');
  const [archetype, setArchetype] = useState('');
  const [attribute, setAttribute] = useState('');
  const [level, setLevel] = useState('');
  const [results, setResults] = useState<CardMeta[]>([]);
  const [total, setTotal] = useState(0);
  const [archetypes, setArchetypes] = useState<string[]>([]);
  const [showImport, setShowImport] = useState(false);
  const [ydkText, setYdkText] = useState('');
  const [ydkName, setYdkName] = useState('');

  useEffect(() => {
    fetchArchetypes().then(setArchetypes).catch(() => {});
  }, []);

  // Load selected deck into editor
  useEffect(() => {
    const d = decks.find((x) => x.id === selectedDeckId) || decks[0];
    if (!d) return;
    setSelectedDeckId(d.id);
    setDeckName(lang === 'de' ? d.name_de : d.name_en);
    setDeckDesc(lang === 'de' ? d.desc_de : d.desc_en);
    setMainIds([...d.main]);
    setExtraIds([...d.extra]);
    setSideIds([...(d.side || [])]);
    setIsCustom(d.is_custom);

    const allIds = [...d.main, ...d.extra, ...(d.side || [])];
    if (allIds.length > 0) {
      setInspectId((prev) => prev || allIds[0]);
      fetchCardsBatch(allIds).then((m) => setCardMap((prev) => ({ ...prev, ...m })));
    }
  }, [selectedDeckId, decks, lang]);

  // Debounced FTS5 card search
  useEffect(() => {
    const timer = setTimeout(() => {
      searchCards({
        q,
        category,
        subtype,
        archetype,
        attribute,
        level,
        limit: 48,
      })
        .then((res) => {
          setResults(res.cards || []);
          setTotal(res.total || 0);
          const patch: Record<number, CardMeta> = {};
          for (const c of res.cards || []) patch[c.id] = c;
          setCardMap((prev) => ({ ...prev, ...patch }));
        })
        .catch(() => {});
    }, 180);
    return () => clearTimeout(timer);
  }, [q, category, subtype, archetype, attribute, level]);

  const countCopies = (id: number) =>
    [...mainIds, ...extraIds, ...sideIds].filter((x) => x === id).length;

  const addCard = (c: CardMeta, toSide = false) => {
    if (countCopies(c.id) >= 3) {
      setStatusMsg(lang === 'de' ? 'Maximal 3 Kopien pro Karte erlaubt.' : 'Max 3 copies per card allowed.');
      return;
    }
    setCardMap((prev) => ({ ...prev, [c.id]: c }));
    if (toSide) {
      if (sideIds.length >= 15) return;
      setSideIds([...sideIds, c.id]);
    } else if (isExtraDeckCard(c.type)) {
      if (extraIds.length >= 15) return;
      setExtraIds([...extraIds, c.id]);
    } else {
      if (mainIds.length >= 60) return;
      setMainIds([...mainIds, c.id]);
    }
    setStatusMsg('');
  };

  const removeAt = (zone: 'main' | 'extra' | 'side', idx: number) => {
    if (zone === 'main') setMainIds(mainIds.filter((_, i) => i !== idx));
    if (zone === 'extra') setExtraIds(extraIds.filter((_, i) => i !== idx));
    if (zone === 'side') setSideIds(sideIds.filter((_, i) => i !== idx));
  };

  const handleSave = async (asNewCopy = false) => {
    try {
      const saved = await saveDeck({
        id: asNewCopy || !isCustom ? '' : selectedDeckId,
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
      setStatusMsg(lang === 'de' ? `Gespeichert: ${saved.name_de}` : `Saved: ${saved.name_en}`);
    } catch (e: unknown) {
      setStatusMsg(String(e));
    }
  };

  const handleDelete = async () => {
    if (!isCustom) return;
    await deleteDeck(selectedDeckId);
    onDecksChanged();
    setSelectedDeckId(decks[0]?.id || '');
    setStatusMsg(lang === 'de' ? 'Deck gelöscht.' : 'Deck deleted.');
  };

  const handleImportYDK = async () => {
    try {
      const saved = await importYDK(ydkName || 'YDK Deck', ydkText);
      onDecksChanged();
      setSelectedDeckId(saved.id);
      setShowImport(false);
      setYdkText('');
      setYdkName('');
      setStatusMsg(lang === 'de' ? `Importiert: ${saved.name_de}` : `Imported: ${saved.name_en}`);
    } catch (e: unknown) {
      setStatusMsg(String(e));
    }
  };

  const mainValid = mainIds.length >= 40 && mainIds.length <= 60;

  return (
    <div className="h-[calc(100vh-44px)] grid grid-cols-1 lg:grid-cols-12 gap-3 p-3 overflow-hidden">
      {/* Left: Card Inspector */}
      <div className="hidden lg:flex lg:col-span-3 flex-col rounded-2xl bg-panel border border-borderline overflow-hidden">
        <div className="px-3 py-2 border-b border-borderline text-xs font-bold text-slate-300 uppercase tracking-wider">
          {t('cardInspector', lang)}
        </div>
        <div className="flex-1 overflow-hidden">
          <CardInspector cardId={inspectId} lang={lang} beginnerHelp={beginnerHelp} />
        </div>
      </div>

      {/* Center: Deck Contents */}
      <div className="lg:col-span-5 flex flex-col rounded-2xl bg-panel border border-borderline overflow-hidden">
        <div className="p-3 border-b border-borderline space-y-2.5 bg-abyss/60">
          <div className="flex flex-wrap items-center gap-2">
            <select
              value={selectedDeckId}
              onChange={(e) => setSelectedDeckId(e.target.value)}
              className="flex-1 min-w-[160px] px-2.5 py-1.5 rounded-lg bg-obsidian border border-borderline text-xs font-semibold text-white"
            >
              {decks.map((d) => (
                <option key={d.id} value={d.id}>
                  [{d.category.toUpperCase()}] {lang === 'de' ? d.name_de : d.name_en} ({d.main.length}/{d.extra.length})
                </option>
              ))}
            </select>
            <button
              onClick={() => {
                setSelectedDeckId('');
                setIsCustom(true);
                setDeckName(lang === 'de' ? 'Neues Deck' : 'New Deck');
                setDeckDesc('');
                setMainIds([]);
                setExtraIds([]);
                setSideIds([]);
              }}
              className="px-2.5 py-1.5 rounded-lg bg-slate-800 hover:bg-slate-700 border border-borderline text-xs font-semibold flex items-center gap-1"
            >
              <Plus className="w-3.5 h-3.5" /> Neu
            </button>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <input
              value={deckName}
              onChange={(e) => setDeckName(e.target.value)}
              placeholder={lang === 'de' ? 'Deck-Name' : 'Deck Name'}
              className="flex-1 px-2.5 py-1.5 rounded-lg bg-obsidian border border-borderline text-xs text-white"
            />
            <button
              onClick={() => handleSave(false)}
              className="px-3 py-1.5 rounded-lg bg-amber-500 hover:bg-amber-400 text-obsidian font-bold text-xs flex items-center gap-1"
            >
              <Save className="w-3.5 h-3.5" /> {isCustom ? (lang === 'de' ? 'Speichern' : 'Save') : (lang === 'de' ? 'Als Kopie speichern' : 'Save Copy')}
            </button>
            {isCustom && (
              <button
                onClick={() => handleSave(true)}
                className="p-1.5 rounded-lg bg-slate-800 hover:bg-slate-700 border border-borderline text-slate-300"
                title={lang === 'de' ? 'Duplizieren' : 'Duplicate'}
              >
                <Copy className="w-3.5 h-3.5" />
              </button>
            )}
            <a
              href={`/api/decks/${encodeURIComponent(selectedDeckId)}/ydk`}
              className="p-1.5 rounded-lg bg-slate-800 hover:bg-slate-700 border border-borderline text-slate-300"
              title="Export .ydk"
            >
              <Download className="w-3.5 h-3.5" />
            </a>
            <button
              onClick={() => setShowImport(!showImport)}
              className="p-1.5 rounded-lg bg-slate-800 hover:bg-slate-700 border border-borderline text-slate-300"
              title="Import .ydk"
            >
              <Upload className="w-3.5 h-3.5" />
            </button>
            {isCustom && (
              <button
                onClick={handleDelete}
                className="p-1.5 rounded-lg bg-rose-950 hover:bg-rose-900 border border-rose-700 text-rose-300"
                title={lang === 'de' ? 'Löschen' : 'Delete'}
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
                  placeholder="Deck-Name..."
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
                onClick={handleImportYDK}
                className="px-3 py-1.5 rounded-lg bg-cyan-500 text-obsidian font-bold text-xs"
              >
                .ydk importieren
              </button>
            </div>
          )}

          {statusMsg && <div className="text-xs text-cyanfx font-medium">{statusMsg}</div>}
        </div>

        {/* Main / Extra / Side Card Grids */}
        <div className="flex-1 overflow-y-auto p-3 space-y-4">
          {/* Main Deck */}
          <div>
            <div className="flex items-center justify-between text-xs font-bold mb-2">
              <span className="text-slate-200">MAIN DECK ({mainIds.length}/40–60)</span>
              <span className={mainValid ? 'text-emerald-400' : 'text-amber-400'}>
                {mainValid
                  ? lang === 'de' ? 'Spielbereit ✓' : 'Legal ✓'
                  : lang === 'de' ? 'Mind. 40 Karten nötig' : 'Needs 40–60 cards'}
              </span>
            </div>
            <div className="grid grid-cols-6 sm:grid-cols-8 gap-1.5">
              {mainIds.map((id, idx) => (
                <button
                  key={`${id}-${idx}`}
                  onMouseEnter={() => setInspectId(id)}
                  onClick={() => setInspectId(id)}
                  onContextMenu={(e) => {
                    e.preventDefault();
                    removeAt('main', idx);
                  }}
                  onDoubleClick={() => removeAt('main', idx)}
                  className="group relative aspect-[59/86] rounded overflow-hidden border border-borderline hover:border-rose-400 bg-slate-900"
                  title={lang === 'de' ? 'Rechtsklick/Doppelklick zum Entfernen' : 'Right/Double-click to remove'}
                >
                  <img src={cardArtUrl(id, 'small')} alt="" loading="lazy" className="w-full h-full object-cover" />
                  <span
                    onClick={(e) => {
                      e.stopPropagation();
                      removeAt('main', idx);
                    }}
                    className="opacity-0 group-hover:opacity-100 absolute top-0.5 right-0.5 w-4 h-4 rounded-full bg-rose-600/90 text-white text-[10px] flex items-center justify-center"
                  >
                    ×
                  </span>
                </button>
              ))}
            </div>
          </div>

          {/* Extra Deck */}
          <div>
            <div className="text-xs font-bold text-purple-300 mb-2">EXTRA DECK ({extraIds.length}/15)</div>
            <div className="grid grid-cols-6 sm:grid-cols-8 gap-1.5">
              {extraIds.map((id, idx) => (
                <button
                  key={`ex-${id}-${idx}`}
                  onMouseEnter={() => setInspectId(id)}
                  onClick={() => setInspectId(id)}
                  onDoubleClick={() => removeAt('extra', idx)}
                  className="group relative aspect-[59/86] rounded overflow-hidden border border-purple-700/60 hover:border-rose-400 bg-slate-900"
                >
                  <img src={cardArtUrl(id, 'small')} alt="" loading="lazy" className="w-full h-full object-cover" />
                  <span
                    onClick={(e) => {
                      e.stopPropagation();
                      removeAt('extra', idx);
                    }}
                    className="opacity-0 group-hover:opacity-100 absolute top-0.5 right-0.5 w-4 h-4 rounded-full bg-rose-600/90 text-white text-[10px] flex items-center justify-center"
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
              <div className="text-xs font-bold text-slate-400 mb-2">SIDE DECK ({sideIds.length}/15)</div>
              <div className="grid grid-cols-6 sm:grid-cols-8 gap-1.5">
                {sideIds.map((id, idx) => (
                  <button
                    key={`sd-${id}-${idx}`}
                    onMouseEnter={() => setInspectId(id)}
                    onClick={() => setInspectId(id)}
                    onDoubleClick={() => removeAt('side', idx)}
                    className="group relative aspect-[59/86] rounded overflow-hidden border border-slate-700 bg-slate-900"
                  >
                    <img src={cardArtUrl(id, 'small')} alt="" loading="lazy" className="w-full h-full object-cover" />
                  </button>
                ))}
              </div>
            </div>
          )}
        </div>
      </div>

      {/* Right: 14,800+ Card Pool Search */}
      <div className="lg:col-span-4 flex flex-col rounded-2xl bg-panel border border-borderline overflow-hidden">
        <div className="p-3 border-b border-borderline space-y-2 bg-abyss/60">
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
            <select
              value={archetype}
              onChange={(e) => setArchetype(e.target.value)}
              className="px-2 py-1 rounded bg-obsidian border border-borderline text-slate-200 col-span-2 sm:col-span-1"
            >
              <option value="">{lang === 'de' ? 'Thema (Alle)' : 'Archetype (All)'}</option>
              {archetypes.map((a) => (
                <option key={a} value={a}>{a}</option>
              ))}
            </select>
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
            <div className="flex items-center justify-end text-[11px] text-slate-400 font-mono">
              {total.toLocaleString()} {lang === 'de' ? 'Treffer' : 'hits'}
            </div>
          </div>
        </div>

        <div className="flex-1 overflow-y-auto p-2.5 grid grid-cols-3 sm:grid-cols-4 gap-2 content-start">
          {results.map((c) => {
            const copies = countCopies(c.id);
            return (
              <div
                key={c.id}
                onMouseEnter={() => setInspectId(c.id)}
                onClick={() => addCard(c, false)}
                className="group cursor-pointer rounded-lg bg-abyss border border-borderline hover:border-cyanfx p-1 flex flex-col gap-1 transition"
                title={`${lang === 'de' ? c.name_de : c.name_en} — ${lang === 'de' ? 'Klick zum Hinzufügen' : 'Click to add'}`}
              >
                <div className="relative aspect-[59/86] rounded overflow-hidden bg-slate-900">
                  <img src={cardArtUrl(c.id, 'small')} alt="" loading="lazy" className="w-full h-full object-cover" />
                  {copies > 0 && (
                    <span className="absolute top-1 left-1 px-1.5 py-0.5 rounded bg-gold text-obsidian font-black text-[10px]">
                      ×{copies}
                    </span>
                  )}
                  <span className="opacity-0 group-hover:opacity-100 absolute inset-0 bg-cyan-500/20 flex items-center justify-center">
                    <span className="px-2 py-0.5 rounded bg-obsidian/90 text-cyanfx text-[10px] font-bold">+ Add</span>
                  </span>
                </div>
                <div className="text-[10px] text-slate-200 truncate font-medium px-0.5">
                  {lang === 'de' ? c.name_de || c.name_en : c.name_en}
                </div>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
};
