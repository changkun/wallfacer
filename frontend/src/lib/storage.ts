// Safe localStorage access. A browser can refuse it by throwing, and Node, where
// the tests run, can have a partial one without methods, so every helper looks
// for the method first and swallows the errors of a full or forbidden store.

function usable(): boolean {
  try {
    return typeof localStorage !== 'undefined' && typeof localStorage.getItem === 'function';
  } catch {
    return false;
  }
}

export function getStored(key: string): string | null {
  if (!usable()) return null;
  try { return localStorage.getItem(key); } catch { return null; }
}

export function setStored(key: string, value: string): void {
  if (!usable()) return;
  try { localStorage.setItem(key, value); } catch { /* quota / denied */ }
}

/** The keys that begin like this. */
export function storedKeys(prefix: string): string[] {
  if (!usable()) return [];
  try {
    return Array.from({ length: localStorage.length }, (_, i) => localStorage.key(i)!).filter((key) => key.startsWith(prefix));
  } catch { return []; }
}

/** Calls back when another tab has changed what is under a key; returns how to stop that. */
export function onStoredElsewhere(changed: (key: string) => void): () => void {
  if (typeof window === 'undefined') return () => {};
  const listen = (e: StorageEvent) => { if (e.key) changed(e.key); };
  window.addEventListener('storage', listen);
  return () => window.removeEventListener('storage', listen);
}

export function removeStored(key: string): void {
  if (!usable()) return;
  try { localStorage.removeItem(key); } catch { /* denied */ }
}
