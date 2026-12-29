// Shows that a table goes on beyond the edge of its text: it fades there until it is scrolled to
// its end (prose.css). A phone draws no bar for what can be scrolled.
export function markWide(host: HTMLElement | null): () => void {
  const tables = [...host?.querySelectorAll<HTMLElement>('table') ?? []];
  if (!tables.length) return () => {};
  const mark = (table: HTMLElement) => table.toggleAttribute('data-goes-on', table.scrollWidth - table.clientWidth - table.scrollLeft > 1);
  const sizes = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(() => tables.forEach(mark));
  const onScroll = (e: Event) => mark(e.currentTarget as HTMLElement);
  for (const table of tables) {
    mark(table);
    table.addEventListener('scroll', onScroll, { passive: true });
    sizes?.observe(table);
  }
  return () => sizes?.disconnect();
}
