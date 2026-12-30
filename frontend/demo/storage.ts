// The storage of the window. It lasts as long as the page, so a reload puts everything back.
// Only the language stays, in the address: the console loads the page again to show it.
import { LANGUAGE_KEY } from '../src/i18n';

export class PageStorage implements Storage {
  private readonly kept = new Map<string, string>();
  constructor(private readonly changed?: (key: string, value: string | null) => void) {}

  get length() { return this.kept.size; }
  key(index: number) { return [...this.kept.keys()][index] ?? null; }
  getItem(key: string) { return this.kept.get(key) ?? null; }
  setItem(key: string, value: string) { this.kept.set(key, String(value)); this.changed?.(key, String(value)); }
  removeItem(key: string) { this.kept.delete(key); this.changed?.(key, null); }
  clear() { this.kept.clear(); }
}

const put = (on: object, name: string, value: unknown) => Object.defineProperty(on, name, { value, configurable: true });

function inAddress(key: string, value: string | null) {
  if (key !== LANGUAGE_KEY) return;
  const address = new URL(location.href);
  if (value === null) address.searchParams.delete('lang');
  else address.searchParams.set('lang', value);
  history.replaceState(history.state, '', address);
}

/** Takes away what a window shares with others: what it keeps, and how it speaks to other tabs. */
export function replaceStorage() {
  put(window, 'localStorage', new PageStorage(inAddress));
  put(window, 'sessionStorage', new PageStorage());
  put(navigator, 'locks', undefined);
  Reflect.deleteProperty(window, 'BroadcastChannel');
}

/** Keeps something and tells the page, as when another tab had changed it. */
export function keep(key: string, newValue: string) {
  localStorage.setItem(key, newValue);
  window.dispatchEvent(new StorageEvent('storage', { key, newValue }));
}
