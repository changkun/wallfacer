// The text of a spec file below its header. The header itself is read by the
// server, which sends it with the tree.

export interface SpecText {
  body: string;
  /** How many lines of the file are above it. */
  above: number;
  /** The file starts a header and does not end it. */
  unclosed: boolean;
}

export function specText(file: string): SpecText {
  const text = file.replaceAll('\r\n', '\n');
  const from = (body: string) => ({ body, above: text.slice(0, text.length - body.length).split('\n').length - 1, unclosed: false });
  if (!text.startsWith('---\n')) return from(text);
  const rest = text.slice(4);
  const end = rest.indexOf('\n---\n');
  if (end >= 0) return from(rest.slice(end + 4).replace(/^\n+/, ''));
  return rest.endsWith('\n---') ? from('') : { ...from(text), unclosed: true };
}

/** Without the title and a rule under it, which the page shows itself. Every line keeps its number. */
export const withoutTitle = (body: string) => body.replace(/^\n*# .*(?:\n+---(?=\n|$))?/, (top) => top.replace(/[^\n]/g, ''));
