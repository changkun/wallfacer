export function escapeHtml(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

/** The way from a page back to the start of the site: `docs/board/` is two up. */
export function rootOf(path: string): string {
  return '../'.repeat(path.split('/').length - 1) || './';
}
