// The short name of an agent or a fleet. It names the file on disk and stays
// as it is, while the title can change.
const LONGEST = 40;

export const isShortName = (text: string) => /^[a-z0-9][a-z0-9-]{0,38}[a-z0-9]$/.test(text);

function clean(text: string, most: number): string {
  const plain = text.normalize('NFKD').replace(/[\u0300-\u036f]/g, '').toLowerCase();
  return plain.replace(/[^a-z0-9]+/g, '-').replace(/^-/, '').slice(0, most).replace(/-$/, '');
}

/** One made from the title that nothing else has, or '' when the title has no usable letters. */
export function shortNameFor(title: string, taken: ReadonlySet<string>): string {
  const base = clean(title, LONGEST);
  if (base.length < 2) return '';
  let name = base;
  for (let n = 2; taken.has(name); n++) name = `${clean(title, LONGEST - 1 - String(n).length)}-${n}`;
  return name;
}

/** What is wrong with it, or ''. */
export function shortNameProblem(name: string, taken: ReadonlySet<string>): string {
  if (!name) return 'Write a short name.';
  if (!isShortName(name)) return 'A short name has 2 to 40 lower-case letters, digits and hyphens.';
  return taken.has(name) ? 'This short name is already in use.' : '';
}
