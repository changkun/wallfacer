import { defineStore } from 'pinia';
import { computed, ref, watch } from 'vue';
import { getStored, onStoredElsewhere, setStored } from '../lib/storage';

type Mode = 'light' | 'dark';
export type Theme = Mode | 'auto';

export const THEMES: readonly { value: Theme; label: string }[] = [
  { value: 'light', label: 'Light' },
  { value: 'dark', label: 'Dark' },
  { value: 'auto', label: 'System' },
];

// A palette sets the colors and the theme light or dark. The colors themselves are in the
// stylesheets: those of `sand`, the default, in tokens.css, and those of the others in
// palettes.css.
export type PaletteName = 'sand' | 'graphite' | 'forest' | 'wine' | 'midnight';

export interface PaletteInfo {
  name: PaletteName;
  label: string;
  /** The window, with the rail on it, is dark in the light theme as well. */
  darkGround?: true;
}

export const PALETTES: PaletteInfo[] = [
  { name: 'sand', label: 'Sand' },
  { name: 'graphite', label: 'Graphite' },
  { name: 'forest', label: 'Forest', darkGround: true },
  { name: 'wine', label: 'Wine', darkGround: true },
  { name: 'midnight', label: 'Midnight', darkGround: true },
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
  return PALETTES.find((p) => p.name === v)?.name ?? 'sand';
}

const systemIsDark = window.matchMedia?.('(prefers-color-scheme: dark)');

export const usePrefsStore = defineStore('prefs', () => {
  const theme = ref<Theme>(readTheme());
  const palette = ref<PaletteName>(readPalette());
  const system = ref<Mode>(systemIsDark?.matches ? 'dark' : 'light');
  systemIsDark?.addEventListener('change', () => { system.value = systemIsDark.matches ? 'dark' : 'light'; });

  /** What the theme comes to here and now. */
  const mode = computed<Mode>(() => (theme.value === 'auto' ? system.value : theme.value));
  /** The theme of what lies on the ground of the window, where it is not that of the page. */
  const groundMode = computed(() => (mode.value === 'light' && PALETTES.find((p) => p.name === palette.value)?.darkGround ? 'dark' : undefined));

  const root = document.documentElement;
  watch(mode, (m) => root.setAttribute('data-theme', m), { immediate: true, flush: 'sync' });
  watch(palette, (p) => root.setAttribute('data-palette', p), { immediate: true, flush: 'sync' });
  watch(theme, (t) => setStored(THEME_KEY, t));
  watch(palette, (p) => setStored(PALETTE_KEY, p));

  // What is chosen holds for this browser, so also for the tabs that are open already.
  onStoredElsewhere((key) => {
    if (key === THEME_KEY) theme.value = readTheme();
    if (key === PALETTE_KEY) palette.value = readPalette();
  });

  function setTheme(t: Theme) { theme.value = t; }
  function setPalette(p: PaletteName) { palette.value = p; }

  return { theme, palette, mode, groundMode, setTheme, setPalette };
});
