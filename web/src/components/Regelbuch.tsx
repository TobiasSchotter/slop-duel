import React, { useMemo, useState } from 'react';
import { BookOpen, Search, X } from 'lucide-react';
import { Lang } from '../types';
import { PSCT_GLOSSARY } from '../psct';

interface Chapter {
  id: string;
  badge: string;
  titleDE: string;
  titleEN: string;
  contentDE: React.ReactNode;
  contentEN: React.ReactNode;
  keywords: string;
}

const CHAPTERS: Chapter[] = [
  {
    id: 'board',
    badge: '1',
    titleDE: 'Spielfeld & Zonen (Master Rule 5)',
    titleEN: 'Field Layout & Zones (Master Rule 5)',
    keywords: 'spielfeld zonen extra monsterzone emz pendel friedhof verbannt deck feldzauber board zones',
    contentDE: (
      <div className="space-y-3 text-sm text-slate-200 leading-relaxed">
        <p>
          Beide Spieler starten mit <strong>8.000 Lebenspunkten (LP)</strong>, einem <strong>Main Deck (40–60 Karten)</strong>,
          einem optionalen <strong>Extra Deck (bis 15 Karten)</strong> und ziehen <strong>5 Startkarten</strong>.
        </p>
        <div className="grid grid-cols-5 gap-1.5 text-center text-[11px] font-medium my-3 p-3 rounded-xl bg-obsidian border border-borderline">
          <div className="col-span-1" />
          <div className="p-2 rounded bg-cyan-950/70 border border-cyan-500/50 text-cyan-200">Extra Monsterzone L</div>
          <div className="col-span-1 flex items-center justify-center text-slate-500">Mitte</div>
          <div className="p-2 rounded bg-cyan-950/70 border border-cyan-500/50 text-cyan-200">Extra Monsterzone R</div>
          <div className="col-span-1" />
          <div className="p-2 rounded bg-amber-950/40 border border-amber-600/40">MZ 1</div>
          <div className="p-2 rounded bg-amber-950/40 border border-amber-600/40">MZ 2</div>
          <div className="p-2 rounded bg-amber-950/40 border border-amber-600/40">MZ 3</div>
          <div className="p-2 rounded bg-amber-950/40 border border-amber-600/40">MZ 4</div>
          <div className="p-2 rounded bg-amber-950/40 border border-amber-600/40">MZ 5</div>
          <div className="p-2 rounded bg-emerald-950/40 border border-emerald-600/40">Z/F + Pendel L</div>
          <div className="p-2 rounded bg-slate-800/70 border border-slate-600/40">Z/F 2</div>
          <div className="p-2 rounded bg-slate-800/70 border border-slate-600/40">Z/F 3</div>
          <div className="p-2 rounded bg-slate-800/70 border border-slate-600/40">Z/F 4</div>
          <div className="p-2 rounded bg-emerald-950/40 border border-emerald-600/40">Z/F + Pendel R</div>
        </div>
        <ul className="list-disc pl-5 space-y-1.5">
          <li><strong>Main Monsterzonen (5):</strong> Hier liegen deine Monster. Unter <strong>Master Rule 5</strong> dürfen Fusion, Synchro &amp; Xyz direkt in jede freie Main Monsterzone!</li>
          <li><strong>Extra Monsterzonen (2 in der Mitte):</strong> Nur für <strong>Link-Monster</strong> und offene <strong>Pendel-Monster</strong> aus dem Extra Deck (oder beliebige Extra-Deck-Monster). Jeder Spieler darf standardmäßig 1 EMZ nutzen.</li>
          <li><strong>Zauber- &amp; Fallenzonen (5):</strong> Ganz links und rechts dienen gleichzeitig als <strong>Pendelzonen</strong>.</li>
          <li><strong>Spielfeldzone, Friedhof (GY) &amp; Verbannt:</strong> Spielfeldzauber bekommen ihre eigene Zone. Zerstörte Karten landen offen im Friedhof; verbannte Karten sind aus dem Spiel entfernt.</li>
        </ul>
      </div>
    ),
    contentEN: (
      <div className="space-y-3 text-sm text-slate-200 leading-relaxed">
        <p>
          Both duelists start with <strong>8,000 LP</strong>, a <strong>Main Deck (40–60 cards)</strong>, an optional{' '}
          <strong>Extra Deck (up to 15)</strong>, and draw <strong>5 opening cards</strong>.
        </p>
        <ul className="list-disc pl-5 space-y-1.5">
          <li><strong>Main Monster Zones (5):</strong> Under <strong>Master Rule 5</strong>, Fusion, Synchro, and Xyz monsters can be summoned directly to any open Main Monster Zone!</li>
          <li><strong>Extra Monster Zones (2 shared):</strong> Required for <strong>Link Monsters</strong> and face-up <strong>Pendulum Monsters</strong> summoned from the Extra Deck (unless a Link Arrow points to a Main Monster Zone).</li>
          <li><strong>Spell &amp; Trap Zones (5):</strong> Leftmost and rightmost zones double as <strong>Pendulum Zones</strong>.</li>
          <li><strong>Field Zone, Graveyard (GY), Banished:</strong> Field Spells sit in their dedicated zone; destroyed cards go to the GY; Banished cards are removed from play.</li>
        </ul>
      </div>
    ),
  },
  {
    id: 'phases',
    badge: '2',
    titleDE: 'Ablauf eines Spielzugs (Phasen)',
    titleEN: 'Turn Structure & Phases',
    keywords: 'zug phasen draw standby main battle end phase erster zug angriff turn phases',
    contentDE: (
      <div className="space-y-3 text-sm text-slate-200 leading-relaxed">
        <div className="flex flex-wrap gap-1.5">
          {['1. Draw Phase (DP)', '2. Standby Phase (SP)', '3. Main Phase 1 (MP1)', '4. Battle Phase (BP)', '5. Main Phase 2 (MP2)', '6. End Phase (EP)'].map((p) => (
            <span key={p} className="px-2.5 py-1 rounded-lg bg-panel border border-borderline text-xs font-semibold text-gold">
              {p}
            </span>
          ))}
        </div>
        <ul className="list-disc pl-5 space-y-1.5">
          <li><strong>Draw Phase (DP):</strong> Du ziehst 1 Karte. <em>Wichtig in Master Rule 5:</em> Der Spieler, der das Duell beginnt (Zug 1), zieht <strong>keine</strong> Karte und hat <strong>keine Battle Phase</strong>!</li>
          <li><strong>Standby Phase (SP):</strong> Manche Effekte lösen hier aus (z. B. Unterhaltskosten oder Rückkehreffekte).</li>
          <li><strong>Main Phase 1 (MP1):</strong> Beschwöre Monster (1 Normalbeschwörung/Setzen + beliebig viele Spezialbeschwörungen), aktiviere Zauber und setze Fallen.</li>
          <li><strong>Battle Phase (BP):</strong> Greife mit deinen Monstern in offener Angriffsposition an!</li>
          <li><strong>Main Phase 2 (MP2):</strong> Nur nach einer Battle Phase: Perfekt, um neue Fallen zu setzen oder Extra-Deck-Monster für die Verteidigung zu bauen.</li>
          <li><strong>End Phase (EP):</strong> Zug endet. Hast du mehr als 6 Handkarten, wirfst du auf 6 ab.</li>
        </ul>
      </div>
    ),
    contentEN: (
      <div className="space-y-3 text-sm text-slate-200 leading-relaxed">
        <ul className="list-disc pl-5 space-y-1.5">
          <li><strong>Draw Phase (DP):</strong> Draw 1 card. <em>MR5 rule:</em> Turn 1 player skips both the first draw and the Battle Phase.</li>
          <li><strong>Standby Phase (SP):</strong> Maintenance and standby triggers resolve here.</li>
          <li><strong>Main Phase 1 (MP1):</strong> Perform your 1 Normal Summon/Set, unlimited Special Summons, activate Spells, Set Traps.</li>
          <li><strong>Battle Phase (BP):</strong> Attack with face-up Attack Position monsters.</li>
          <li><strong>Main Phase 2 (MP2):</strong> Build defensive boards or Set Traps after combat.</li>
          <li><strong>End Phase (EP):</strong> Turn wraps up; discard down to 6 cards if over hand limit.</li>
        </ul>
      </div>
    ),
  },
  {
    id: 'summoning',
    badge: '3',
    titleDE: 'Alle Beschwörungsarten (Normal bis Link)',
    titleEN: 'All Summoning Mechanics (Normal to Link)',
    keywords: 'normal tribut flipp ritual fusion synchro xyz pendel link empfänger tuner skala pfeile summoning',
    contentDE: (
      <div className="grid sm:grid-cols-2 gap-3 text-xs text-slate-200">
        {[
          ['Normal & Tribut', '1× pro Zug in Main Phase. Stufe 1–4: gratis. Stufe 5–6: 1 eigenes Monster als Tribut. Stufe 7+: 2 Monster als Tribut.'],
          ['Flipp-Beschwörung', 'Ein verdeckt gesetztes Monster wird im nächsten eigenen Zug offen in Angriffsposition gedreht — Flipp-Effekte werden ausgelöst.'],
          ['Ritual (Hellblau)', 'Im Main Deck! Du brauchst das Ritualmonster + passenden Ritualzauber auf der Hand und bietest Monster als Tribut an, deren Gesamtstufe mindestens der Ritualstufe entspricht.'],
          ['Fusion (Violett)', 'Im Extra Deck. Aktiviere z. B. „Polymerisation“ und lege die genannten Fusionsmaterialien von Hand/Feld auf den Friedhof.'],
          ['Synchro (Weiß)', 'Im Extra Deck. 1 offener Empfänger (Tuner) + 1+ Nicht-Empfänger auf dem Feld, deren Stufen EXAKT die Stufe des Synchro-Monsters ergeben.'],
          ['Xyz (Schwarz)', 'Im Extra Deck. Lege 2+ Monster der GLEICHEN Stufe übereinander (z. B. zwei Stufe-4 → Rang-4-Xyz). Die Materialien liegen darunter und werden für Effekte abgehängt.'],
          ['Pendel (Grün/Braun)', 'Lege 2 Pendelmonster in die linke & rechte Pendelzone (z. B. Skala 1 und 8). 1× pro Zug darfst du gleichzeitig alle Monster mit Stufen DAZWISCHEN (2–7) aus Hand oder offenem Extra Deck beschwören!'],
          ['Link (Dunkelblau)', 'Im Extra Deck. Sende passende Monster gemäß Link-Zahl (z. B. LINK-2 = 2 Monster) auf den Friedhof. Link-Monster haben KEINE DEF und können nicht in Verteidigung liegen!'],
        ].map(([title, body]) => (
          <div key={title} className="p-3 rounded-xl bg-abyss border border-borderline space-y-1">
            <div className="font-bold text-gold text-sm">{title}</div>
            <p className="leading-relaxed text-slate-300">{body}</p>
          </div>
        ))}
      </div>
    ),
    contentEN: (
      <div className="grid sm:grid-cols-2 gap-3 text-xs text-slate-200">
        {[
          ['Normal & Tribute', '1 per turn in Main Phase. Level 1–4: free. Level 5–6: 1 Tribute. Level 7+: 2 Tributes.'],
          ['Ritual (Light Blue)', 'Main Deck monster summoned using a Ritual Spell + tributing monsters whose total Levels meet or exceed the Ritual Monster’s Level.'],
          ['Fusion (Purple)', 'Extra Deck. Use a Fusion Spell like Polymerization + required materials from hand/field.'],
          ['Synchro (White)', 'Extra Deck. Send 1 face-up Tuner + 1+ non-Tuners whose Levels equal the Synchro Monster’s exact Level.'],
          ['Xyz (Black)', 'Extra Deck. Overlay 2+ monsters of the SAME Level (e.g. two Level 4s → Rank 4). Detach materials to fuel effects.'],
          ['Pendulum (Split)', 'Place 2 Pendulum scales (e.g. 1 & 8). Once per turn, simultaneously summon monsters with Levels strictly BETWEEN the scales!'],
          ['Link (Dark Blue)', 'Extra Deck. Send materials matching the Link Rating & recipe. Link Monsters have no DEF and cannot be in Defense Position.'],
        ].map(([title, body]) => (
          <div key={title} className="p-3 rounded-xl bg-abyss border border-borderline space-y-1">
            <div className="font-bold text-gold text-sm">{title}</div>
            <p className="leading-relaxed text-slate-300">{body}</p>
          </div>
        ))}
      </div>
    ),
  },
  {
    id: 'chains',
    badge: '4',
    titleDE: 'Ketten & Zaubergeschwindigkeit (Chains)',
    titleEN: 'Chains & Spell Speeds',
    keywords: 'kette chain zaubergeschwindigkeit spell speed konterfalle schnelleffekt lifo auflösen',
    contentDE: (
      <div className="space-y-3 text-sm text-slate-200 leading-relaxed">
        <p>
          Wenn auf einen Effekt reagiert wird, entsteht eine <strong>Kette (Chain)</strong>. Die goldene Regel lautet{' '}
          <strong className="text-cyanfx">Rückwärts auflösen (Last In, First Out)</strong>: Kettenglied 3 wirkt zuerst, dann 2, dann 1!
        </p>
        <div className="grid sm:grid-cols-3 gap-2.5 text-xs">
          <div className="p-3 rounded-xl bg-abyss border border-slate-700">
            <div className="font-bold text-emerald-400">Speed 1 (Langsam)</div>
            <p className="mt-1 text-slate-300">Normale/Spielfeld/Ausrüstungs/Ritual-Zauber, normale Monster-Zündeffekte. Nur im eigenen Zug, können NICHT anketten.</p>
          </div>
          <div className="p-3 rounded-xl bg-abyss border border-cyan-700/60">
            <div className="font-bold text-cyan-300">Speed 2 (Schnell)</div>
            <p className="mt-1 text-slate-300">Schnellzauber, Normale/Permanente Fallen &amp; Monster-<strong>Schnelleffekte</strong>. Können jederzeit an Speed 1 &amp; 2 anketten!</p>
          </div>
          <div className="p-3 rounded-xl bg-abyss border border-rose-700/60">
            <div className="font-bold text-rose-300">Speed 3 (Konter)</div>
            <p className="mt-1 text-slate-300">Nur <strong>Konterfallen</strong> (z. B. Feierliches Urteil). Nur eine andere Konterfalle kann darauf antworten!</p>
          </div>
        </div>
        <p className="text-xs text-amber-200/90 bg-amber-950/30 border border-amber-700/40 rounded-lg p-2.5">
          <strong>Anfänger-Klassiker:</strong> „Mystischer Raum-Taifun“ zerstört zwar eine gegnerische Zauber-/Fallenkarte, <strong>annulliert</strong> aber normale Zauber/Fallen NICHT — ihr Effekt löst sich trotzdem auf! (Nur permanente/Spielfeld-Karten müssen zum Auflösen offen bleiben.)
        </p>
      </div>
    ),
    contentEN: (
      <div className="space-y-3 text-sm text-slate-200 leading-relaxed">
        <p>
          When players respond to effects, they stack into a <strong>Chain</strong> that resolves{' '}
          <strong className="text-cyanfx">backwards (Last In, First Out)</strong>: Chain Link 3 resolves first, then 2, then 1!
        </p>
        <ul className="list-disc pl-5 space-y-1">
          <li><strong>Spell Speed 1:</strong> Normal/Field/Equip/Ritual Spells &amp; Ignition Monster effects. Cannot chain to anything.</li>
          <li><strong>Spell Speed 2:</strong> Quick-Play Spells, Normal/Continuous Traps, and Monster <strong>Quick Effects</strong>.</li>
          <li><strong>Spell Speed 3:</strong> <strong>Counter Traps</strong> only — only another Counter Trap can chain to them.</li>
        </ul>
      </div>
    ),
  },
  {
    id: 'battle',
    badge: '5',
    titleDE: 'Kampf & Schadensberechnung',
    titleEN: 'Battle & Damage Calculation',
    keywords: 'kampf schaden battle damage atk def verteidigung direktangriff zerstört',
    contentDE: (
      <ul className="list-disc pl-5 space-y-2 text-sm text-slate-200 leading-relaxed">
        <li><strong>Direktangriff:</strong> Hat der Gegner keine Monster, zieht deine volle ATK direkt von seinen LP ab.</li>
        <li><strong>ATK vs. ATK:</strong> Das stärkere Monster zerstört das schwächere; der Verlierer verliert die Differenz als LP-Schaden. Bei Gleichstand werden beide zerstört (0 Schaden).</li>
        <li><strong>ATK vs. DEF:</strong> Ist deine ATK höher als die gegnerische DEF, wird das Monster zerstört, aber der Gegner nimmt <strong>0 Schaden</strong> (außer bei durchschlagendem Schaden). Ist die DEF höher, nimmst DU die Differenz als Schaden — dein Monster bleibt aber stehen!</li>
        <li><strong>Verdeckte Verteidigung:</strong> Wird vor der Schadensberechnung aufgedeckt (Flipp-Effekte aktivieren sich nach der Schadensberechnung!).</li>
      </ul>
    ),
    contentEN: (
      <ul className="list-disc pl-5 space-y-2 text-sm text-slate-200 leading-relaxed">
        <li><strong>Direct Attack:</strong> When the opponent controls no monsters, your monster deals its full ATK directly to their LP.</li>
        <li><strong>ATK vs. ATK:</strong> Higher ATK destroys lower ATK and inflicts the difference. Equal ATK destroys both with 0 damage.</li>
        <li><strong>ATK vs. DEF:</strong> Higher ATK destroys the defender with 0 LP damage (unless piercing). Higher DEF inflicts the difference to the attacker, without destroying it.</li>
      </ul>
    ),
  },
  {
    id: 'psct',
    badge: '6',
    titleDE: 'Kartentexte lesen (PSCT) & Glossar',
    titleEN: 'Reading Card Text (PSCT) & Glossary',
    keywords: 'psct semikolon doppelpunkt kosten effekt wählen target glossar faq',
    contentDE: (
      <div className="space-y-3 text-sm text-slate-200 leading-relaxed">
        <div className="p-3 rounded-xl bg-abyss border border-cyan-700/50 font-mono text-xs">
          <span className="text-amber-300">[WANN / BEDINGUNG]</span>
          <span className="text-white font-bold"> : </span>
          <span className="text-cyan-300">[KOSTEN &amp; ZIELWAHL bei Aktivierung]</span>
          <span className="text-white font-bold"> ; </span>
          <span className="text-emerald-300">[EFFEKT bei Auflösung]</span>
        </div>
        <p>
          Moderne Yu-Gi-Oh!-Texte folgen dem <strong>Problem-Solving Card Text (PSCT)</strong>. Siehst du ein{' '}
          <strong>Semikolon „;“</strong>, zahlst du alles davor sofort beim Aktivieren (auch wenn dein Effekt danach annulliert wird!).
        </p>
        <div className="grid sm:grid-cols-2 gap-2 pt-1">
          {PSCT_GLOSSARY.map((g) => (
            <div key={g.key} className="p-2.5 rounded-lg bg-abyss border border-borderline text-xs">
              <div className="font-bold text-cyan-300">{g.titleDE}</div>
              <p className="text-slate-300 mt-0.5 leading-relaxed">{g.bodyDE}</p>
            </div>
          ))}
        </div>
      </div>
    ),
    contentEN: (
      <div className="space-y-3 text-sm text-slate-200 leading-relaxed">
        <div className="p-3 rounded-xl bg-abyss border border-cyan-700/50 font-mono text-xs">
          <span className="text-amber-300">[CONDITION]</span>
          <span className="text-white font-bold"> : </span>
          <span className="text-cyan-300">[COST &amp; TARGETING at activation]</span>
          <span className="text-white font-bold"> ; </span>
          <span className="text-emerald-300">[EFFECT at resolution]</span>
        </div>
        <div className="grid sm:grid-cols-2 gap-2 pt-1">
          {PSCT_GLOSSARY.map((g) => (
            <div key={g.key} className="p-2.5 rounded-lg bg-abyss border border-borderline text-xs">
              <div className="font-bold text-cyan-300">{g.titleEN}</div>
              <p className="text-slate-300 mt-0.5 leading-relaxed">{g.bodyEN}</p>
            </div>
          ))}
        </div>
      </div>
    ),
  },
];

interface Props {
  lang: Lang;
  drawer?: boolean;
  onClose?: () => void;
}

export const Regelbuch: React.FC<Props> = ({ lang, drawer, onClose }) => {
  const [query, setQuery] = useState('');

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return CHAPTERS;
    return CHAPTERS.filter(
      (c) =>
        c.titleDE.toLowerCase().includes(q) ||
        c.titleEN.toLowerCase().includes(q) ||
        c.keywords.toLowerCase().includes(q),
    );
  }, [query]);

  return (
    <div className={`flex flex-col h-full ${drawer ? '' : 'max-w-5xl mx-auto p-4 sm:p-6'}`}>
      <div className="flex items-center justify-between gap-3 mb-4">
        <div className="flex items-center gap-2.5">
          <div className="w-9 h-9 rounded-xl bg-amber-500/15 border border-gold/40 flex items-center justify-center text-gold">
            <BookOpen className="w-5 h-5" />
          </div>
          <div>
            <h2 className="font-bold text-lg text-white">
              {lang === 'de' ? 'Yu-Gi-Oh! Regelbuch & Glossar' : 'Yu-Gi-Oh! Rulebook & Glossary'}
            </h2>
            <p className="text-xs text-slate-400">
              {lang === 'de'
                ? 'Master Rule 5 kompakt erklärt — jederzeit auch mitten im Duell abrufbar'
                : 'Master Rule 5 explained cleanly — accessible anytime without losing your duel'}
            </p>
          </div>
        </div>
        {onClose && (
          <button
            onClick={onClose}
            className="p-2 rounded-lg bg-panel hover:bg-slate-800 border border-borderline text-slate-300"
            aria-label="Close"
          >
            <X className="w-4 h-4" />
          </button>
        )}
      </div>

      <div className="relative mb-4">
        <Search className="w-4 h-4 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2" />
        <input
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder={
            lang === 'de'
              ? 'Im Regelbuch suchen (z. B. Synchro, Kette, Link, Ziel, Tribut)...'
              : 'Search rulebook (e.g. Synchro, Chain, Link, Target, Tribute)...'
          }
          className="w-full pl-9 pr-4 py-2.5 rounded-xl bg-abyss border border-borderline text-sm text-slate-100 placeholder:text-slate-500 focus:outline-none focus:border-cyanfx"
        />
      </div>

      <div className="flex-1 overflow-y-auto space-y-4 pr-1 pb-6">
        {filtered.map((ch) => (
          <section key={ch.id} className="rounded-2xl bg-panel/90 border border-borderline p-4 sm:p-5 space-y-3">
            <div className="flex items-center gap-2.5">
              <span className="w-7 h-7 rounded-lg bg-gold/15 border border-gold/40 text-gold font-bold text-xs flex items-center justify-center">
                {ch.badge}
              </span>
              <h3 className="font-bold text-base text-white">
                {lang === 'de' ? ch.titleDE : ch.titleEN}
              </h3>
            </div>
            {lang === 'de' ? ch.contentDE : ch.contentEN}
          </section>
        ))}
        {filtered.length === 0 && (
          <div className="text-center text-slate-400 py-10 text-sm">
            {lang === 'de' ? 'Kein Kapitel gefunden.' : 'No matching rulebook chapter found.'}
          </div>
        )}
      </div>
    </div>
  );
};
