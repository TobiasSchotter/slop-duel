import { Lang } from './types';

export interface GlossaryTerm {
  key: string;
  patternsDE: string[];
  patternsEN: string[];
  titleDE: string;
  titleEN: string;
  bodyDE: string;
  bodyEN: string;
}

// Key PSCT & gameplay keywords highlighted automatically inside card effect text!
export const PSCT_GLOSSARY: GlossaryTerm[] = [
  {
    key: 'quick_effect',
    patternsDE: ['Schnelleffekt', 'Spielzug eines beliebigen Spielers'],
    patternsEN: ['Quick Effect', "either player's turn"],
    titleDE: 'Schnelleffekt (Zaubergeschwindigkeit 2)',
    titleEN: 'Quick Effect (Spell Speed 2)',
    bodyDE:
      'Kann auch im Spielzug des Gegners oder als Reaktion (Kette) auf einen anderen Effekt aktiviert werden — genau wie eine Schnellzauber- oder Fallenkarte.',
    bodyEN:
      "Can be activated during the opponent's turn or chained to another effect, just like a Quick-Play Spell or Normal Trap (Spell Speed 2).",
  },
  {
    key: 'target',
    patternsDE: ['wähle', 'Wähle', 'als Ziel'],
    patternsEN: ['target', 'Target'],
    titleDE: 'Wählen (Targeting)',
    titleEN: 'Targeting',
    bodyDE:
      'Du bestimmst das Ziel SOFORT bei der Aktivierung (vor dem Semikolon „;“). Monster, die „nicht als Ziel gewählt werden können“, sind davor geschützt. Fehlt das Wort „wähle“, wählst du erst bei Auflösung (Non-Targeting)!',
    bodyEN:
      'You declare the target IMMEDIATELY upon activation (before the semicolon ";"). Cards that "cannot be targeted" are protected from this — but NOT from non-targeting effects.',
  },
  {
    key: 'banish',
    patternsDE: ['verbanne', 'verbannen', 'verbannt'],
    patternsEN: ['banish', 'Banish', 'banished'],
    titleDE: 'Verbannen (Aus dem Spiel entfernen)',
    titleEN: 'Banish (Remove from Play)',
    bodyDE:
      'Legt die Karte in die Verbannt-Zone statt auf den Friedhof. Schwerer zurückzuholen und löst keine „Wenn diese Karte auf den Friedhof gelegt wird“-Effekte aus.',
    bodyEN:
      'Sends the card to the Banished zone instead of the Graveyard. Harder to recover and does not trigger "sent to the GY" effects.',
  },
  {
    key: 'hopt',
    patternsDE: ['nur einmal pro Spielzug verwenden', 'nur einmal pro Spielzug aktivieren'],
    patternsEN: ['only use this effect', 'only activate 1'],
    titleDE: 'Hard Once Per Turn (HOPT)',
    titleEN: 'Hard Once Per Turn (HOPT)',
    bodyDE:
      'Diesen Effekt darfst du pro Spielzug nur EINMAL nutzen — selbst wenn du eine zweite Kopie derselben Karte spielst.',
    bodyEN:
      'You can only use this effect ONCE per turn across ALL copies of this card name.',
  },
  {
    key: 'opt',
    patternsDE: ['Einmal pro Spielzug'],
    patternsEN: ['Once per turn'],
    titleDE: 'Einmal pro Spielzug (Soft OPT)',
    titleEN: 'Once per turn (Soft OPT)',
    bodyDE:
      'Jede Kopie auf dem Spielfeld darf diesen Effekt einmal pro Zug nutzen. Wird die Karte neu beschworen, gilt das Limit neu.',
    bodyEN:
      'Each face-up copy on the field can use this effect once per turn.',
  },
  {
    key: 'tribute',
    patternsDE: ['als Tribut anbieten', 'Tributbeschwörung', 'Tribut'],
    patternsEN: ['Tribute Summon', 'Tribute'],
    titleDE: 'Tribut',
    titleEN: 'Tribute',
    bodyDE:
      'Legt ein Monster von deiner Spielfeldseite auf den Friedhof (z. B. für Stufe 5–6 ein Tribut, ab Stufe 7 zwei Tribute). Zählt NICHT als „Zerstörung“!',
    bodyEN:
      'Sends a monster from your field to the GY (1 Tribute for Level 5–6, 2 Tributes for Level 7+). Tributing does NOT count as destroying.',
  },
  {
    key: 'negate',
    patternsDE: ['annulliere', 'annulliert', 'Annulliere'],
    patternsEN: ['negate', 'Negate', 'negated'],
    titleDE: 'Annullieren (Negate)',
    titleEN: 'Negate',
    bodyDE:
      'Stoppt einen gegnerischen Effekt oder eine Beschwörung in der Kette. Wichtig: Kosten (Text vor dem „;“) wurden trotzdem schon bezahlt!',
    bodyEN:
      'Stops an activation, effect, or summon on the Chain. Note: Costs (text before ";") were already paid and are not refunded.',
  },
  {
    key: 'send_gy',
    patternsDE: ['auf den Friedhof legen', 'auf den Friedhof gelegt'],
    patternsEN: ['send to the GY', 'sent to the GY', 'Graveyard'],
    titleDE: 'Auf den Friedhof legen (≠ Zerstören)',
    titleEN: 'Send to GY (≠ Destroy)',
    bodyDE:
      'Karten, die „nicht durch Karteneffekte zerstört werden können“, werden durch einfaches „auf den Friedhof legen“ trotzdem entsorgt!',
    bodyEN:
      'Cards that "cannot be destroyed by card effects" CAN still be removed by effects that simply "send" them to the GY.',
  },
  {
    key: 'piercing',
    patternsDE: ['durchschlagenden Kampfschaden'],
    patternsEN: ['piercing battle damage'],
    titleDE: 'Durchschlagender Kampfschaden',
    titleEN: 'Piercing Battle Damage',
    bodyDE:
      'Greifst du ein Monster in Verteidigungsposition an, erhält dein Gegner die Differenz (ATK − DEF) trotzdem als Schaden.',
    bodyEN:
      'When attacking a Defense Position monster, inflict the difference (ATK − DEF) as battle damage to your opponent.',
  },
  {
    key: 'special_summon',
    patternsDE: ['Spezialbeschwörung'],
    patternsEN: ['Special Summon'],
    titleDE: 'Spezialbeschwörung',
    titleEN: 'Special Summon',
    bodyDE:
      'Beliebig oft pro Zug möglich! Verbraucht NICHT deine eine Normalbeschwörung pro Zug.',
    bodyEN:
      'Unlimited per turn! Does NOT use up your 1 Normal Summon per turn.',
  },
  {
    key: 'tuner',
    patternsDE: ['Empfänger'],
    patternsEN: ['Tuner'],
    titleDE: 'Empfänger (Tuner)',
    titleEN: 'Tuner',
    bodyDE:
      'Spezielles Monster für Synchro-Beschwörungen: 1 Empfänger + 1+ Nicht-Empfänger, deren Stufen exakt die Stufe des Synchro-Monsters ergeben.',
    bodyEN:
      'Key material for Synchro Summoning: 1 Tuner + 1+ non-Tuners whose Levels add up exactly to the Synchro Monster’s Level.',
  },
  {
    key: 'material',
    patternsDE: ['Xyz-Material', 'abhängen', 'hänge'],
    patternsEN: ['Xyz Material', 'detach'],
    titleDE: 'Xyz-Material abhängen',
    titleEN: 'Detach Xyz Material',
    bodyDE:
      'Karten unter einem Xyz-Monster dienen als Munition für seine Effekte. Beim Abhängen gehen sie auf den Friedhof (gelten nicht als „vom Spielfeld gelegt“).',
    bodyEN:
      'Cards stacked under an Xyz Monster fuel its effects. Detached materials go to the GY and do NOT count as leaving the field.',
  },
];

export interface TextSegment {
  text: string;
  term?: GlossaryTerm;
}

/** Splits card effect text into plain segments + interactive PSCT tooltip tokens. */
export function tokenizePSCT(text: string, lang: Lang): TextSegment[] {
  if (!text) return [];
  const entries: { pat: string; term: GlossaryTerm }[] = [];
  for (const term of PSCT_GLOSSARY) {
    const pats = lang === 'de' ? [...term.patternsDE, ...term.patternsEN] : [...term.patternsEN, ...term.patternsDE];
    for (const pat of pats) {
      entries.push({ pat, term });
    }
  }
  // Match longest patterns first
  entries.sort((a, b) => b.pat.length - a.pat.length);

  const escaped = entries.map((e) => e.pat.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'));
  const re = new RegExp(`(${escaped.join('|')})`, 'g');

  const parts = text.split(re);
  return parts
    .filter((p) => p.length > 0)
    .map((part) => {
      const hit = entries.find((e) => e.pat === part);
      return hit ? { text: part, term: hit.term } : { text: part };
    });
}
