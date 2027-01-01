import { describe, expect, it } from 'vitest';
import {
  getRegisteredThemes,
  isImplementedThemeKey,
  resolveThemeDefinition,
  THEME_REGISTRY,
} from './theme-registry';

describe('theme-registry', () => {
  it('registers all six implemented and selectable themes in canonical order', () => {
    const list = getRegisteredThemes();
    expect(list.map((t) => t.key)).toEqual(['moto', 'pulse', 'volt', 'atelier', 'maison', 'motion']);
    for (const key of ['moto', 'pulse', 'volt', 'atelier', 'maison', 'motion'] as const) {
      expect(THEME_REGISTRY[key].status).toBe('implemented');
      expect(THEME_REGISTRY[key].selectable).toBe(true);
    }
  });

  it('resolves implemented themes directly and falls back deterministically for unknown keys', () => {
    const moto = resolveThemeDefinition('moto');
    expect(moto.resolvedKey).toBe('moto');
    expect(moto.fellBack).toBe(false);

    const pulse = resolveThemeDefinition('PULSE');
    expect(pulse.resolvedKey).toBe('pulse');
    expect(pulse.fellBack).toBe(false);

    const atelier = resolveThemeDefinition('atelier');
    expect(atelier.requestedKey).toBe('atelier');
    expect(atelier.resolvedKey).toBe('atelier');
    expect(atelier.fellBack).toBe(false);

    const maison = resolveThemeDefinition('MAISON');
    expect(maison.requestedKey).toBe('maison');
    expect(maison.resolvedKey).toBe('maison');
    expect(maison.fellBack).toBe(false);

    const volt = resolveThemeDefinition('volt');
    expect(volt.resolvedKey).toBe('volt');
    expect(volt.fellBack).toBe(false);

    const motion = resolveThemeDefinition('motion');
    expect(motion.resolvedKey).toBe('motion');
    expect(motion.fellBack).toBe(false);

    const unknown = resolveThemeDefinition('../../evil-theme');
    expect(unknown.resolvedKey).toBe('moto');
    expect(unknown.fellBack).toBe(true);

    const empty = resolveThemeDefinition(null);
    expect(empty.resolvedKey).toBe('moto');
    expect(empty.fellBack).toBe(true);

    expect(isImplementedThemeKey('moto')).toBe(true);
    expect(isImplementedThemeKey('pulse')).toBe(true);
    expect(isImplementedThemeKey('atelier')).toBe(true);
    expect(isImplementedThemeKey('maison')).toBe(true);
    expect(isImplementedThemeKey('volt')).toBe(true);
    expect(isImplementedThemeKey('motion')).toBe(true);
    expect(isImplementedThemeKey('unknown')).toBe(false);
  });
});
