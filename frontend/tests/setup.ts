import nodeConsole from 'node:console';

// Vitest global setup.
//
// Node exposes an experimental `localStorage` global that is an empty object
// unless `--localstorage-file` is passed, and it shadows the Storage that
// happy-dom installs on the window. The result is a `localStorage` that exists
// but whose methods are all undefined, so src/lib/storage.ts feature-detects
// its way to a no-op and every persistence assertion passes vacuously.
//
// Install a spec-compliant, in-memory Storage so persistence tests exercise the
// real read/write path. Each test file gets a fresh module registry, so the
// backing map is per-file; tests that need per-case isolation still clear it.

class MemoryStorage implements Storage {
  private map = new Map<string, string>();

  get length(): number {
    return this.map.size;
  }

  key(index: number): string | null {
    return [...this.map.keys()][index] ?? null;
  }

  getItem(key: string): string | null {
    return this.map.get(String(key)) ?? null;
  }

  setItem(key: string, value: string): void {
    this.map.set(String(key), String(value));
  }

  removeItem(key: string): void {
    this.map.delete(String(key));
  }

  clear(): void {
    this.map.clear();
  }
}

for (const target of [globalThis, globalThis.window].filter(Boolean)) {
  Object.defineProperty(target, 'localStorage', {
    value: new MemoryStorage(),
    configurable: true,
    writable: true,
  });
}

// Node's BroadcastChannel reaches the other test files of a run, and the tabs
// with the whiteboard speak over one. Without it each page is alone.
Reflect.deleteProperty(globalThis, 'BroadcastChannel');

// happy-dom loads no page into a frame, reports each as an error on the console
// of Node, and has no setting against the report. Other errors are printed.
const print = nodeConsole.error;
nodeConsole.error = (...args: unknown[]) => {
  if (/^Failed to load iframe page .* Iframe page loading is disabled\.$/.test((args[0] as Error | undefined)?.message ?? '')) return;
  print.apply(nodeConsole, args);
};

// happy-dom reports a selection while it is being set, and also one that is the same
// as before. A browser reports a new one, and afterwards; the editor relies on both.
const dispatch = document.dispatchEvent.bind(document);
const selected = () => {
  const s = window.getSelection();
  return [s?.anchorNode, s?.anchorOffset, s?.focusNode, s?.focusOffset];
};
let reported = selected();
let reporting = false;
document.dispatchEvent = (event) => {
  // happy-dom calls this again for each phase of an event.
  if (event.type !== 'selectionchange' || event.eventPhase) return dispatch(event);
  if (reporting) return true;
  reporting = true;
  setTimeout(() => {
    reporting = false;
    const now = selected();
    if (now.every((part, i) => part === reported[i])) return;
    reported = now;
    dispatch(event);
  }, 0);
  return true;
};
