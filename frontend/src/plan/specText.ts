// The text of a spec file below its header. The header itself is read by the
// server, which sends it with the tree.

export interface SpecText {
  body: string;
  /** The file starts a header and does not end it. */
  unclosed: boolean;
}

/**
 * Cut as the server cuts it: a comment is kept by its line in the body, so both
 * have to count from the same one.
 */
export function specText(file: string): SpecText {
  const text = file.replaceAll('\r\n', '\n');
  if (!text.startsWith('---\n')) return { body: text, unclosed: false };
  const rest = text.slice(4);
  const end = rest.indexOf('\n---\n');
  if (end >= 0) return { body: rest.slice(end + 4).replace(/^\n+/, ''), unclosed: false };
  return rest.endsWith('\n---') ? { body: '', unclosed: false } : { body: text, unclosed: true };
}

/** Without the title and a rule under it, which the page shows itself. Every line keeps its number. */
export const withoutTitle = (body: string) => body.replace(/^\n*# .*(?:\n+---(?=\n|$))?/, (top) => top.replace(/[^\n]/g, ''));
