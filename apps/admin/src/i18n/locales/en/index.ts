import { common } from './common';
import { commerce } from './commerce';
import { settings } from './settings';

export const en = {
  common,
  commerce,
  settings,
} as const;

export type AdminTranslationTree = typeof en;
