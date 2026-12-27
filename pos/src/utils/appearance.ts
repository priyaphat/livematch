export const POS_PALETTES = [
  { id: 'original', label: 'สีเดิม', color: '#dc2626' },
  { id: 'orange', label: 'ส้ม', color: '#c2410c' },
  { id: 'blue', label: 'น้ำเงิน', color: '#1d4ed8' },
  { id: 'green', label: 'เขียว', color: '#047857' },
  { id: 'purple', label: 'ม่วง', color: '#7e22ce' },
  { id: 'monochrome', label: 'เทา', color: '#475569' },
] as const;

export type PosPalette = typeof POS_PALETTES[number]['id'];
export type PosCompatibility = 'auto' | 'legacy' | 'standard';
export type PosAppearance = { palette: PosPalette; compatibility: PosCompatibility };

const STORAGE_KEY = 'livematch_pos_appearance';
export const APPEARANCE_EVENT = 'pos-appearance-change';
const defaults: PosAppearance = { palette: 'original', compatibility: 'auto' };

export function readPosAppearance(): PosAppearance {
  try {
    const saved = JSON.parse(localStorage.getItem(STORAGE_KEY) || '{}');
    return {
      palette: POS_PALETTES.some(palette => palette.id === saved.palette) ? saved.palette : defaults.palette,
      compatibility: ['auto', 'legacy', 'standard'].includes(saved.compatibility) ? saved.compatibility : defaults.compatibility,
    };
  } catch {
    return defaults;
  }
}

export function supportsModernColors(): boolean {
  return typeof CSS !== 'undefined' && typeof CSS.supports === 'function'
    && CSS.supports('color', 'oklch(65% 0.2 45)')
    && CSS.supports('color', 'color-mix(in oklab, red, blue)');
}

export function usesLegacyAppearance(appearance: PosAppearance): boolean {
  return appearance.compatibility === 'legacy'
    || (appearance.compatibility === 'auto' && !supportsModernColors());
}

export function applyPosAppearance(appearance: PosAppearance): void {
  const root = document.documentElement;
  root.dataset.posPalette = appearance.palette;
  root.classList.toggle('pos-legacy', usesLegacyAppearance(appearance));
}

export function savePosAppearance(appearance: PosAppearance): void {
  applyPosAppearance(appearance);
  try { localStorage.setItem(STORAGE_KEY, JSON.stringify(appearance)); } catch { /* Session-only when storage is unavailable. */ }
  window.dispatchEvent(new CustomEvent(APPEARANCE_EVENT, { detail: appearance }));
}
