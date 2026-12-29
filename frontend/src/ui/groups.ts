// Things in groups, each under a head: the columns of a board and the sections of a list.
// A thing is in one group.
import { ref } from 'vue';
import type { BoardPerson } from '../api/types';
import type { Glyph } from '../lib/labels';
import type { LogoName } from './logos';

/** What stands over a group. */
export interface Head {
  id: string;
  name: string;
  /** What stands before the name, one of them. */
  glyph?: Glyph;
  tile?: string;
  person?: BoardPerson;
  logo?: LogoName;
}

export interface Column<T> {
  /** Everything in the column, in its order. */
  all: T[];
  /** What passes the filter. */
  shown: T[];
}

export type Group<T> = Head & Column<T>;

/**
 * The groups of some things. Those of always come first, in their order and also with nothing
 * in them, and after them the others by name. What has no value, whose ID is empty, comes last.
 */
export function groupsOf<T>(things: Column<T>, headOf: (thing: T) => Head, always: readonly Head[] = []): Group<T>[] {
  const groups = new Map(always.map((h) => [h.id, { ...h, all: [], shown: [] } as Group<T>]));
  const known = groups.size;
  const into = (thing: T) => {
    const head = headOf(thing);
    if (!groups.has(head.id)) groups.set(head.id, { ...head, all: [], shown: [] });
    return groups.get(head.id)!;
  };
  for (const thing of things.all) into(thing).all.push(thing);
  for (const thing of things.shown) into(thing).shown.push(thing);
  const [fixed, found] = [[...groups.values()].slice(0, known), [...groups.values()].slice(known)];
  return [...fixed, ...found.sort((a, b) => Number(!a.id) - Number(!b.id) || a.name.localeCompare(b.name))];
}

/** The groups that a person has turned from how they are at first: folded, where they are open. */
export function useTurned() {
  const turned = ref<ReadonlySet<string>>(new Set());
  function turn(id: string) {
    const next = new Set(turned.value);
    if (!next.delete(id)) next.add(id);
    turned.value = next;
  }
  return { turned, turn };
}
