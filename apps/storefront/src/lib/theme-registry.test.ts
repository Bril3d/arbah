import { describe, expect, it } from 'vitest';
import {
  getRegisteredThemes,
  isImplementedThemeKey,
  resolveThemeDefinition,
  THEME_REGISTRY,
} from './theme-registry';

describe('theme-registry', () => {
  it('registers moto and pulse (implemented) alongside atelier and maison stubs', () => {
    const list = getRegisteredThemes();
    expect(list.map((t) => t.key)).toEqual(['moto', 'pulse', 'atelier', 'maison']);
    expect(THEME_REGISTRY.moto.status).toBe('implemented');
    expect(THEME_REGISTRY.moto.selectable).toBe(true);
    expect(THEME_REGISTRY.pulse.status).toBe('implemented');
    expect(THEME_REGISTRY.pulse.selectable).toBe(true);
    expect(THEME_REGISTRY.atelier.status).toBe('registered_stub');
    expect(THEME_REGISTRY.atelier.selectable).toBe(false);
    expect(THEME_REGISTRY.maison.status).toBe('registered_stub');
    expect(THEME_REGISTRY.maison.selectable).toBe(false);
  });

  it('resolves moto and pulse directly and falls back deterministically for stubs or unknown keys', () => {
    const moto = resolveThemeDefinition('moto');
    expect(moto.resolvedKey).toBe('moto');
    expect(moto.fellBack).toBe(false);

    const pulse = resolveThemeDefinition('PULSE');
    expect(pulse.resolvedKey).toBe('pulse');
    expect(pulse.fellBack).toBe(false);

    const atelier = resolveThemeDefinition('atelier');
    expect(atelier.requestedKey).toBe('atelier');
    expect(atelier.resolvedKey).toBe('moto');
    expect(atelier.fellBack).toBe(true);

    const maison = resolveThemeDefinition('MAISON');
    expect(maison.requestedKey).toBe('maison');
    expect(maison.resolvedKey).toBe('moto');
    expect(maison.fellBack).toBe(true);

    const unknown = resolveThemeDefinition('../../evil-theme');
    expect(unknown.resolvedKey).toBe('moto');
    expect(unknown.fellBack).toBe(true);

    const empty = resolveThemeDefinition(null);
    expect(empty.resolvedKey).toBe('moto');
    expect(empty.fellBack).toBe(true);

    expect(isImplementedThemeKey('moto')).toBe(true);
    expect(isImplementedThemeKey('pulse')).toBe(true);
    expect(isImplementedThemeKey('atelier')).toBe(false);
    expect(isImplementedThemeKey('unknown')).toBe(false);
  });
});
