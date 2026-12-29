// How well a name answers what somebody types to find it. One that contains the text comes
// first, then one that has its letters in order.

/** How well text answers the query: 0 for not at all, more for earlier and closer together. */
export function nameScore(text: string, query: string): number {
  const name = text.toLowerCase();
  const wanted = query.trim().toLowerCase();
  if (!wanted) return 1;
  const at = name.indexOf(wanted);
  if (at === 0) return 10_000;
  if (at > 0) return (/[\s/_.-]/.test(name[at - 1]) ? 9_000 : 8_000) - Math.min(at, 900);
  let from = 0;
  let gaps = 0;
  for (const letter of wanted.replace(/\s+/g, '')) {
    const next = name.indexOf(letter, from);
    if (next < 0) return 0;
    if (from > 0) gaps += next - from;
    from = next + 1;
  }
  // Letters that lie far apart are a coincidence, not a match.
  return gaps > wanted.length * 2 ? 0 : 1_000 - gaps;
}
