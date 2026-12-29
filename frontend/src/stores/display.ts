// How a page shows what it has: as columns or as a list, in which groups and which order,
// and what of each thing. Every person has their own for every page, kept in the browser as
// the other preferences are. Only what is not the standard of the page is kept, so a page can
// change its standard for those who have chosen nothing.
import { defineStore } from 'pinia';
import { computed, ref, type ComputedRef } from 'vue';
import { getStored, onStoredElsewhere, removeStored, setStored } from '../lib/storage';

export type Layout = 'board' | 'list';
export type Finished = 'all' | 'week' | 'none';

export interface View<Group extends string = string, Order extends string = string, Property extends string = string> {
  layout: Layout;
  /** What the columns are, and the groups of a list. */
  group: Group;
  /** What divides the columns of a board once more, across. */
  rows: Group;
  order: Order;
  finished: Finished;
  /** Whether a column with nothing in it has its whole width. */
  empty: boolean;
  /** What is shown of each thing. */
  shown: Property[];
}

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

export function useDisplay<V extends View>(page: string, standard: V): Display<V> {
  const store = useDisplayStore();
  const view = computed(() => ({ ...standard, ...store.of(page) }) as V);
  const differs = (of: V) => Object.fromEntries(Object.entries(of).filter(([key, value]) => key in standard && !same(value, standard[key as keyof V])));
  return {
    view,
    changed: computed(() => Object.keys(differs(view.value)).length > 0),
    change: (to) => { store.keep(page, differs({ ...view.value, ...to })); },
    reset: () => { store.keep(page, {}); },
  };
}

/** The list with one more of its values, or without one that it has, in the order of all. */
export const toggled = <P extends string>(shown: readonly P[], one: P, all: readonly P[]): P[] => all.filter((p) => (p === one ? !shown.includes(p) : shown.includes(p)));
