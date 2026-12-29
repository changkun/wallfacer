// How a person has a page show what it has, see lib/display. Every person has their own for
// every page, kept in the browser as the other preferences are. Only what is not the standard
// of the page is kept, so a page can change its standard for those who have chosen nothing. What
// was kept and is no choice any more counts as not chosen.
import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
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

/** The view of a page: what is chosen of what each choice can be, and the standard for the rest. */
export function useDisplay<V extends View>(page: string, standard: V, can: Values<V>) {
  const store = useDisplayStore();
  const known = (key: string, value: unknown) => (can[key as keyof V] as readonly unknown[] | undefined)?.includes(value) && value !== standard[key as keyof V];
  const chosen = (of: Partial<V>) => Object.fromEntries(Object.entries(of).filter(([key, value]) => known(key, value))) as Partial<V>;
  const view = computed<V>(() => ({ ...standard, ...chosen(store.of(page) as Partial<V>) }));
  return { view, change: (to: Partial<V>) => { store.keep(page, chosen({ ...view.value, ...to })); } };
}
