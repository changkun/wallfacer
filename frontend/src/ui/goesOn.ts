// Shows that a table goes on beyond an edge of its text: it fades there until it is scrolled to
// its end (prose.css). A phone draws no bar for what can be scrolled.
import { watch, type Ref } from 'vue';

function sidesOf({ scrollLeft, scrollWidth, clientWidth }: HTMLElement): string {
  return [scrollLeft > 1 && 'left', scrollWidth - clientWidth - scrollLeft > 1 && 'right'].filter(Boolean).join(' ');
}
function mark(table: HTMLElement) {
  const sides = sidesOf(table);
  if (sides) table.setAttribute('data-goes-on', sides);
  else table.removeAttribute('data-goes-on');
}
function markWide(tables: HTMLElement[]): () => void {
  const sizes = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(() => tables.forEach(mark));
  const onScroll = (e: Event) => mark(e.currentTarget as HTMLElement);
  for (const table of tables) {
    mark(table);
    table.addEventListener('scroll', onScroll, { passive: true });
    sizes?.observe(table);
  }
  return () => sizes?.disconnect();
}

/** Marks the tables in host, again whenever its text is another one. */
export function useWideTables(host: Ref<HTMLElement | null>, text: () => unknown) {
  watch([host, text], (_now, _before, onCleanup) => {
    const tables = [...host.value?.querySelectorAll<HTMLElement>('table') ?? []];
    if (tables.length) onCleanup(markWide(tables));
  }, { flush: 'post' });
}
