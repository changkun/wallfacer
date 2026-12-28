// The short name of an agent or a workflow. It names the file on disk and stays
// as it is, while the title can change.
const LONGEST = 40;

function clean(text: string, most: number): string {
  const plain = text.normalize('NFKD').replace(/[\u0300-\u036f]/g, '').toLowerCase();
  return plain.replace(/[^a-z0-9]+/g, '-').replace(/^-/, '').slice(0, most).replace(/-$/, '');
}

/** One that nothing else has, made from the title, or from what it is where the title has no usable letters. */
export function shortNameFor(title: string, taken: ReadonlySet<string>, what: 'agent' | 'workflow'): string {
  const base = clean(title, LONGEST).length < 2 ? what : title;
  let name = clean(base, LONGEST);
  for (let n = 2; taken.has(name); n++) name = `${clean(base, LONGEST - 1 - String(n).length)}-${n}`;
  return name;
}
