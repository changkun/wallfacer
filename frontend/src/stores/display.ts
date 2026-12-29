// How a person has a page show what it has, see lib/display. Every person has their own for
// every page, kept in the browser as the other preferences are. Only what is not the standard
// of the page is kept, so a page can change its standard for those who have chosen nothing. What
// was kept and is no choice any more counts as not chosen.
import { defineStore } from 'pinia';
import { computed, ref, type ComputedRef } from 'vue';
import type { Values, View } from '../lib/display';
import { getStored, onStoredElsewhere, removeStored, setStored } from '../lib/storage';

const KEY = 'wallfacer-display:';

function read(page: string): Partial<View> {
  try {
    const kept: unknown = JSON.parse(getStored(KEY + page) ?? '{}');
    return kept && typeof kept === 'object' ? kept : {};
  } catch {
    return {};
  }
}

const useDisplayStore = defineStore('display', () => {
  const kept = ref<Record<string, Partial<View>>>({});
  function of(page: string): Partial<View> {
    return kept.value[page] ?? read(page);
  }
  function keep(page: string, chosen: Partial<View>) {
    kept.value = { ...kept.value, [page]: chosen };
    if (Object.keys(chosen).length) setStored(KEY + page, JSON.stringify(chosen));
    else removeStored(KEY + page);
  }
  onStoredElsewhere((key) => {
    if (!key.startsWith(KEY)) return;
    const page = key.slice(KEY.length);
    kept.value = { ...kept.value, [page]: read(page) };
  });
  return { of, keep };
});

export interface Display<V extends View> {
  view: ComputedRef<V>;
  /** Whether it is not the standard. */
  changed: ComputedRef<boolean>;
  change: (to: Partial<V>) => void;
  reset: () => void;
}

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

export function useDisplay<V extends View>(page: string, standard: V, can?: Values<V>): Display<V> {
  const store = useDisplayStore();
  const known = (kept: Partial<View>) => Object.fromEntries(Object.entries(kept).filter(([key, value]) => !can || (can[key as keyof V] as unknown[] | undefined)?.includes(value)));
  const view = computed(() => ({ ...standard, ...known(store.of(page)) }) as V);
  const differs = (of: V) => Object.fromEntries(Object.entries(of).filter(([key, value]) => key in standard && !same(value, standard[key as keyof V])));
  return {
    view,
    changed: computed(() => Object.keys(differs(view.value)).length > 0),
    change: (to) => { store.keep(page, differs({ ...view.value, ...to })); },
    reset: () => { store.keep(page, {}); },
  };
}
