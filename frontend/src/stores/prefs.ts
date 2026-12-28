import { defineStore } from 'pinia';
import { ref, watch } from 'vue';
import { getStored, onStoredElsewhere, setStored } from '../lib/storage';

export type Theme = 'light' | 'dark' | 'auto';

export const THEMES: readonly { value: Theme; label: string }[] = [
  { value: 'light', label: 'Light' },
  { value: 'dark', label: 'Dark' },
  { value: 'auto', label: 'System' },
];

// Color palettes are a separate axis from light/dark: a palette defines the
// hues, the theme picks the mode. `graphite` (greys, with ink for the accent) is
// the default and needs no data-palette attribute (its tokens are tokens.css's
// :root values); the others override in palettes.css. Keep this list, PALETTES, palettes.css, and the index.html
// no-flash script in sync.
export type PaletteName = 'graphite' | 'paper' | 'amber' | 'rose' | 'copper';

export interface PaletteInfo {
  name: PaletteName;
  label: string;
  // The accent and the page in light, then in dark, as the stylesheet has them.
  swatches: [string, string, string, string];
}

export const PALETTES: PaletteInfo[] = [
  { name: 'graphite', label: 'Graphite', swatches: ['#17171a', '#f8f8f8', '#ededed', '#1c1c1c'] },
  { name: 'paper', label: 'Paper', swatches: ['#3f5f9e', '#f4f1ea', '#93aee0', '#1a1813'] },
  { name: 'amber', label: 'Amber', swatches: ['#cb6e05', '#f8f7f3', '#f59e0b', '#1c1814'] },
  { name: 'rose', label: 'Rose', swatches: ['#c22a56', '#f8f7f6', '#e5487f', '#1c1719'] },
  { name: 'copper', label: 'Copper', swatches: ['#9a5b2e', '#faf8f4', '#c88a4e', '#1c1810'] },
];

// The script in index.html reads both before the first paint.
const THEME_KEY = 'wallfacer-theme';
const PALETTE_KEY = 'wallfacer-palette';

function readTheme(): Theme {
  const v = getStored(THEME_KEY);
  return THEMES.find((t) => t.value === v)?.value ?? 'auto';
}

function readPalette(): PaletteName {
  const v = getStored(PALETTE_KEY);
  return PALETTES.find((p) => p.name === v)?.name ?? 'graphite';
}

function resolveTheme(t: Theme): 'light' | 'dark' {
  if (t !== 'auto') return t;
  return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
}

function applyTheme(t: Theme) {
  document.documentElement.setAttribute('data-theme', resolveTheme(t));
}

function applyPalette(p: PaletteName) {
  // The default palette carries no attribute, like the page before any script.
  if (p === 'graphite') document.documentElement.removeAttribute('data-palette');
  else document.documentElement.setAttribute('data-palette', p);
}

const mediaQuery = window.matchMedia?.('(prefers-color-scheme: dark)');

export const usePrefsStore = defineStore('prefs', () => {
  const theme = ref<Theme>(readTheme());
  const palette = ref<PaletteName>(readPalette());

  applyTheme(theme.value);
  applyPalette(palette.value);

  watch(theme, (t) => {
    setStored(THEME_KEY, t);
    applyTheme(t);
  });
  watch(palette, (p) => {
    setStored(PALETTE_KEY, p);
    applyPalette(p);
  });

  // What is chosen holds for this browser, so also for the tabs that are open already.
  onStoredElsewhere((key) => {
    if (key === THEME_KEY) theme.value = readTheme();
    if (key === PALETTE_KEY) palette.value = readPalette();
  });

  if (mediaQuery) {
    const onOSChange = () => { if (theme.value === 'auto') applyTheme('auto'); };
    if (mediaQuery.addEventListener) mediaQuery.addEventListener('change', onOSChange);
    else mediaQuery.addListener(onOSChange);
  }

  function setTheme(t: Theme) { theme.value = t; }
  function setPalette(p: PaletteName) { palette.value = p; }

  return { theme, palette, setTheme, setPalette };
});
