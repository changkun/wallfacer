// The color-palette axis (Slack-style selectable themes) is orthogonal to
// light/dark: prefs.palette persists at wallfacer-palette and applies as
// <html data-palette>, with the default palette (graphite) carrying no attribute
// so the page matches the default first paint.
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createPinia, setActivePinia } from 'pinia';

// The environment's localStorage is not fully implemented; back it with a
// plain Map so the store's read/persist paths run for real.
const backing = new Map<string, string>();
Object.defineProperty(window, 'localStorage', {
  configurable: true,
  value: {
    getItem: (k: string) => (backing.has(k) ? backing.get(k)! : null),
    setItem: (k: string, v: string) => { backing.set(k, String(v)); },
    removeItem: (k: string) => { backing.delete(k); },
    clear: () => { backing.clear(); },
  },
});

async function freshStore() {
  // The store module applies prefs at definition time; re-import fresh so
  // each test sees the current localStorage state.
  const mod = await import('./prefs');
  setActivePinia(createPinia());
  return { store: mod.usePrefsStore(), PALETTES: mod.PALETTES };
}

beforeEach(() => {
  backing.delete('wallfacer-palette');
  document.documentElement.removeAttribute('data-palette');
});

describe('prefs palette axis', () => {
  it('defaults to graphite with no data-palette attribute', async () => {
    const { store } = await freshStore();
    expect(store.palette).toBe('graphite');
    expect(document.documentElement.hasAttribute('data-palette')).toBe(false);
  });

  it('setPalette applies the attribute and persists', async () => {
    const { store } = await freshStore();
    store.setPalette('amber');
    await Promise.resolve();
    expect(document.documentElement.getAttribute('data-palette')).toBe('amber');
    expect(window.localStorage.getItem('wallfacer-palette')).toBe('amber');
  });

  it('returning to graphite removes the attribute', async () => {
    const { store } = await freshStore();
    store.setPalette('rose');
    await Promise.resolve();
    store.setPalette('graphite');
    await Promise.resolve();
    expect(document.documentElement.hasAttribute('data-palette')).toBe(false);
  });

  it('an unknown stored value falls back to graphite', async () => {
    window.localStorage.setItem('wallfacer-palette', 'chartreuse');
    const { store } = await freshStore();
    expect(store.palette).toBe('graphite');
  });

  // The no-flash script in index.html applies the attribute before the store
  // loads. Its allow-list must name every non-default palette, or a returning
  // reader gets a flash of the default palette on cold load.
  it('index.html no-flash allow-list matches the roster', async () => {
    const { PALETTES } = await freshStore();
    const { readFileSync } = await import('node:fs');
    const { resolve } = await import('node:path');
    const html = readFileSync(resolve(process.cwd(), 'index.html'), 'utf8');
    for (const p of PALETTES.slice(1)) expect(html).toContain(`p === '${p.name}'`);
  });
});

describe('what another tab does', () => {
  /** Another tab stores a value, and the browser tells this one. */
  const elsewhere = async (key: string, value: string) => {
    window.localStorage.setItem(key, value);
    window.dispatchEvent(new StorageEvent('storage', { key, newValue: value }));
    await Promise.resolve();
  };

  it('holds here at once, for the theme and for the colors', async () => {
    const { store } = await freshStore();
    await elsewhere('wallfacer-theme', 'dark');
    expect(document.documentElement.dataset.theme).toBe('dark');
    await elsewhere('wallfacer-theme', 'light');
    expect(document.documentElement.dataset.theme).toBe('light');
    await elsewhere('wallfacer-theme', 'auto');
    expect(store.theme).toBe('auto');
    await elsewhere('wallfacer-palette', 'paper');
    expect(document.documentElement.dataset.palette).toBe('paper');
  });
});

describe('the theme of the system', () => {
  it('holds from the start and when it changes, unless one was chosen', async () => {
    let dark = true;
    const told: (() => void)[] = [];
    vi.stubGlobal('matchMedia', () => ({ get matches() { return dark; }, addEventListener: (_: string, f: () => void) => told.push(f) }));
    vi.resetModules();
    backing.delete('wallfacer-theme');
    const { store } = await freshStore();
    const turn = (to: boolean) => { dark = to; for (const tell of told) tell(); };
    expect(document.documentElement.dataset.theme).toBe('dark');
    turn(false);
    expect(document.documentElement.dataset.theme).toBe('light');
    store.setTheme('dark');
    await Promise.resolve();
    turn(true);
    turn(false);
    expect(document.documentElement.dataset.theme).toBe('dark');
    store.setTheme('auto');
    await Promise.resolve();
    expect(document.documentElement.dataset.theme).toBe('light');
    vi.unstubAllGlobals();
  });
});
