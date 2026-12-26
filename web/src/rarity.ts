import { CARD_MAX_RARITY, FoilTier } from './rarityData';
import { TYPE } from './types';

export type { FoilTier };

export interface CardRarityInfo {
  tier: FoilTier;
  label: string;
  shortLabel: string;
  foilClass: string;
  badgeClass: string;
}

const FOIL_STORAGE_KEY = 'slop_duel_foil_mode';

export function isFoilEnabled(): boolean {
  return localStorage.getItem(FOIL_STORAGE_KEY) !== 'off';
}

export function setFoilEnabled(enabled: boolean) {
  localStorage.setItem(FOIL_STORAGE_KEY, enabled ? 'max' : 'off');
  window.dispatchEvent(new Event('slop-duel-foil-change'));
}

const TIER_STYLES: Record<FoilTier, { shortLabel: string; foilClass: string; badgeClass: string }> = {
  qcsr: {
    shortLabel: '✦ QCSR',
    foilClass: 'foil-qcsr',
    badgeClass: 'bg-gradient-to-r from-amber-500/30 via-fuchsia-500/25 to-cyan-400/30 border-amber-300/70 text-amber-200',
  },
  starlight: {
    shortLabel: '★ Starlight',
    foilClass: 'foil-starlight',
    badgeClass: 'bg-gradient-to-r from-cyan-400/25 via-pink-400/25 to-amber-300/25 border-cyan-300/70 text-cyan-100',
  },
  ultimate: {
    shortLabel: '◈ Ultimate',
    foilClass: 'foil-ultimate',
    badgeClass: 'bg-gradient-to-r from-amber-600/35 to-yellow-500/25 border-amber-400/70 text-amber-200',
  },
  secret: {
    shortLabel: '✦ Secret',
    foilClass: 'foil-secret',
    badgeClass: 'bg-gradient-to-r from-indigo-500/30 via-purple-500/25 to-cyan-400/25 border-purple-300/60 text-purple-100',
  },
  ultra: {
    shortLabel: '◆ Ultra',
    foilClass: 'foil-ultra',
    badgeClass: 'bg-amber-950/60 border-gold/60 text-gold',
  },
  super: {
    shortLabel: '◇ Super',
    foilClass: 'foil-super',
    badgeClass: 'bg-sky-950/60 border-sky-400/50 text-sky-200',
  },
};

/**
 * Returns the real highest TCG print rarity (from YGOPRODeck) for curated cards,
 * with a clean high-rarity fallback (Secret for Extra Deck/Ritual, Ultra for Effect/Spell/Trap)
 * for any brand-new OCG or custom cards.
 */
export function getCardRarity(cardId: number, cardType = 0): CardRarityInfo {
  const exact = CARD_MAX_RARITY[cardId];
  if (exact) {
    const style = TIER_STYLES[exact.tier];
    return {
      tier: exact.tier,
      label: exact.label,
      ...style,
    };
  }
  const isBoss =
    (cardType & (TYPE.FUSION | TYPE.SYNCHRO | TYPE.XYZ | TYPE.LINK | TYPE.RITUAL)) !== 0;
  const tier: FoilTier = isBoss ? 'secret' : 'ultra';
  const label = isBoss ? 'Secret Rare' : 'Ultra Rare';
  return {
    tier,
    label,
    ...TIER_STYLES[tier],
  };
}
