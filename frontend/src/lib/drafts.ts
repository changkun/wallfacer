// What somebody has begun to write, each for one thing. It stays in this browser, also when
// the page is loaded again, until it is sent or nobody has written on it for sixty days. All
// tabs have the same drafts, since each of them stores all that it knows.
import { onScopeDispose, ref, type Ref } from 'vue';
import { getStored, onStoredElsewhere, removeStored, setStored } from './storage';

const KEPT_MS = 60 * 24 * 60 * 60 * 1000;

export interface Drafts<T extends object> {
  /** The draft for a thing, or an empty one. `at` is when it was last written on. */
  of: (id: string) => Readonly<T & { at: number }>;
  keep: (id: string, change: Partial<T>) => void;
}

/** The drafts under a key of the browser's storage. One in which `isEmpty` finds nothing is not kept. */
export function keptDrafts<T extends object>(key: string, empty: T, isEmpty: (draft: T) => boolean): Drafts<T> {
  type Kept = T & { at: number };
  const none: Kept = { ...empty, at: 0 };

  function stored(): Record<string, Kept> {
    try {
      const kept = JSON.parse(getStored(key) ?? '{}') as Record<string, Partial<Kept>>;
      const recent = Object.entries(kept).filter(([, draft]) => Number(draft.at) > Date.now() - KEPT_MS);
      return Object.fromEntries(recent.map(([id, draft]) => [id, { ...none, ...draft }]));
    } catch {
      return {};
    }
  }

  const drafts = ref(stored()) as Ref<Record<string, Kept>>;
  onScopeDispose(onStoredElsewhere((changed) => { if (changed === key) drafts.value = stored(); }));
  const of = (id: string) => drafts.value[id] ?? none;
  function keep(id: string, change: Partial<T>) {
    const next = { ...of(id), ...change, at: Date.now() };
    const all = { ...drafts.value };
    if (isEmpty(next)) delete all[id];
    else all[id] = next;
    drafts.value = all;
    if (Object.keys(all).length) setStored(key, JSON.stringify(all));
    else removeStored(key);
  }
  return { of, keep };
}
