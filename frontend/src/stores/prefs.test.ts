// The colors and the theme that a person has chosen: what the page wears, what is kept, and what
// another tab or the system changes.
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
const worn = () => document.documentElement.dataset.palette;

beforeEach(() => {
  backing.delete('wallfacer-palette');
  delete document.documentElement.dataset.palette;
});

describe('the colors', () => {
  it('are Wall at first, also for who had chosen some that are gone', async () => {
    expect((await freshStore()).store.palette).toBe('wall');
    expect(worn()).toBe('wall');
    window.localStorage.setItem('wallfacer-palette', 'copper');
    expect((await freshStore()).store.palette).toBe('wall');
    expect(worn()).toBe('wall');
  });

  it('are worn and kept once they are chosen', async () => {
    const { store } = await freshStore();
    store.setPalette('midnight');
    await Promise.resolve();
    expect(worn()).toBe('midnight');
    expect(window.localStorage.getItem('wallfacer-palette')).toBe('midnight');
  });

  // The rail would have dark words on a dark blue.
  it('with a dark ground have a rail in the dark theme while the page is light', async () => {
    const { store } = await freshStore();
    store.setTheme('light');
    expect(store.groundMode).toBe('dark');
    store.setPalette('graphite');
    expect(store.groundMode).toBeUndefined();
    store.setPalette('midnight');
    expect(store.groundMode).toBe('dark');
    store.setTheme('dark');
    expect(store.groundMode).toBeUndefined();
    store.setTheme('auto');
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
    await elsewhere('wallfacer-palette', 'wine');
    expect(worn()).toBe('wine');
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
