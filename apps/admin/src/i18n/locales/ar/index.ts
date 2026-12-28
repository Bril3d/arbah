import { common } from './common';
import { commerce } from './commerce';
import { settings } from './settings';
import type { AdminTranslationTree } from '../en';

export const ar = {
  common,
  commerce,
  settings,
} as const satisfies {
  common: Record<keyof AdminTranslationTree['common'], unknown>;
  commerce: Record<keyof AdminTranslationTree['commerce'], unknown>;
  settings: Record<keyof AdminTranslationTree['settings'], unknown>;
};
