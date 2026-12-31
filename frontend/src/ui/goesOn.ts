// Shows that a table or a row of tabs goes on beyond its edge: it fades there until it is scrolled
// to its end (goes-on.css). Nothing else tells, since a phone draws no bar for what can be scrolled
// and the rows hide theirs.
import { watch, type Directive, type Ref } from 'vue';

function sidesOf({ scrollLeft, scrollWidth, clientWidth }: HTMLElement): string {
  return [scrollLeft > 1 && 'left', scrollWidth - clientWidth - scrollLeft > 1 && 'right'].filter(Boolean).join(' ');
}
function mark(wide: HTMLElement) {
  const sides = sidesOf(wide);
  if (sides) wide.setAttribute('data-goes-on', sides);
  else wide.removeAttribute('data-goes-on');
}
function markWide(all: HTMLElement[]): () => void {
  const sizes = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(() => all.forEach(mark));
  const onScroll = (e: Event) => mark(e.currentTarget as HTMLElement);
  for (const wide of all) {
    mark(wide);
    wide.addEventListener('scroll', onScroll, { passive: true });
    sizes?.observe(wide);
  }
  return () => {
    sizes?.disconnect();
    for (const wide of all) wide.removeEventListener('scroll', onScroll);
  };
}

/** Marks the tables in host, again whenever its text is another one. */
export function useWideTables(host: Ref<HTMLElement | null>, text: () => unknown) {
  watch([host, text], (_now, _before, onCleanup) => {
    const tables = [...host.value?.querySelectorAll<HTMLElement>('table') ?? []];
    if (tables.length) onCleanup(markWide(tables));
  }, { flush: 'post' });
}

const ends = new WeakMap<HTMLElement, () => void>();
/** v-goes-on, for a row that scrolls when there is no room for all of it. */
export const vGoesOn: Directive<HTMLElement> = {
  mounted(row) { ends.set(row, markWide([row])); },
  updated: mark,
  beforeUnmount(row) { ends.get(row)?.(); },
};
