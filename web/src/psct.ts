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

export interface CardBullet {
  tag: 'material' | 'quick' | 'trigger' | 'effect' | 'limit';
  labelDE: string;
  labelEN: string;
  condition?: string;
  body: string;
}

/**
 * Deterministically breaks dense PSCT card walls-of-text into crisp, scannable bullet points
 * (summoning materials, quick effects, condition -> effect splits, and once-per-turn limits)
 * instantaneously for all 15,200+ cards!
 */
export function parseCardBullets(text: string, isExtraDeck: boolean): CardBullet[] {
  if (!text) return [];
  const rawLines = text
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter(Boolean);

  const bullets: CardBullet[] = [];
  let startIdx = 0;

  // Extra Deck monsters put their summoning recipe on line 1 (e.g. "2 Monster der Stufe 4" or "1 Empfänger + 1+ Nicht-Empfänger")
  if (isExtraDeck && rawLines.length > 1 && rawLines[0].length < 130 && !rawLines[0].startsWith('[')) {
    bullets.push({
      tag: 'material',
      labelDE: 'Material',
      labelEN: 'Materials',
      body: rawLines[0],
    });
    startIdx = 1;
  }

  const rest = rawLines.slice(startIdx).join(' ');
  // Split into sentences while respecting quotes and bullet symbols (●)
  const rawSentences = rest
    .replace(/●/g, '\n● ')
    .split(/(?<=[.!?])\s+(?=[A-ZÄÖÜ„"●\[])|\n+/)
    .map((s) => s.trim())
    .filter(Boolean);

  for (const s of rawSentences) {
    // Pull "hard once per turn" restrictions into a compact Limit pill
    if (
      /^(Du kannst (jeden|diesen|nur 1)|You can only (use|activate))/i.test(s) &&
      /(einmal pro Spielzug|once per turn)/i.test(s)
    ) {
      bullets.push({
        tag: 'limit',
        labelDE: 'Limit',
        labelEN: 'Limit',
        body: s
          .replace(/Du kannst jeden Effekt von „[^“]+“ nur einmal pro Spielzug verwenden\.?/i, 'Jeder Effekt 1× pro Zug.')
          .replace(/Du kannst diesen Effekt von „[^“]+“ nur einmal pro Spielzug verwenden\.?/i, 'Effekt 1× pro Zug.')
          .replace(/You can only use each effect of "[^"]+" once per turn\.?/i, 'Each effect 1× per turn.'),
      });
      continue;
    }

    const isQuick = /(Schnelleffekt|Quick Effect|Spielzug eines beliebigen Spielers|either player's turn)/i.test(s);

    // Split PSCT "Condition / Cost : ; Effect" so the actual payoff stands out cleanly!
    const semiIdx = s.indexOf(';');
    const colonIdx = s.indexOf(':');
    let condition: string | undefined;
    let body = s;

    if (semiIdx > 0 && semiIdx < s.length - 4) {
      condition = s.slice(0, semiIdx).trim();
      body = s.slice(semiIdx + 1).trim();
    } else if (colonIdx > 0 && colonIdx < s.length - 4 && !s.startsWith('[')) {
      condition = s.slice(0, colonIdx).trim();
      body = s.slice(colonIdx + 1).trim();
    }

    if (body) {
      body = body.charAt(0).toUpperCase() + body.slice(1);
    }

    bullets.push({
      tag: isQuick ? 'quick' : condition ? 'trigger' : 'effect',
      labelDE: isQuick ? 'Schnell' : condition ? 'Effekt' : 'Passiv',
      labelEN: isQuick ? 'Quick' : condition ? 'Effect' : 'Passive',
      condition,
      body,
    });
  }

  return bullets;
}
