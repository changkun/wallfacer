// How well something answers what somebody types to find it. What contains the words comes
// first: in the name, then in the text beside it. A name that only has the letters in order is
// the last, and only for a text that is long enough to mean one.
import { beginsWord, LONG, placeOf } from './wordPlace';

/** For a thing that has the words in its text and not in its name. */
export const IN_TEXT = 5_000;

/** The words of what is typed, as they are compared. */
export const wordsIn = (query: string): string[] => query.toLowerCase().split(/\s+/).filter(Boolean);

/** How well a name answers the query: 0 for not at all, more for earlier and closer together. */
export function nameScore(text: string, query: string): number {
  const wanted = query.trim().toLowerCase();
  if (!wanted) return 1;
  const at = placeOf(text, wanted);
  if (at === 0) return 10_000;
  if (at > 0) return (beginsWord(text, at) ? 9_000 : 8_000) - Math.min(at, 900);
  const words = wordsIn(wanted);
  if (words.length > 1 && words.every((word) => placeOf(text, word) >= 0)) return 7_000;
  const letters = words.join('');
  if (letters.length < LONG) return 0;
  const name = text.toLowerCase();
  let from = 0;
  let gaps = 0;
  for (const letter of letters) {
    const next = name.indexOf(letter, from);
    if (next < 0) return 0;
    if (from > 0) gaps += next - from;
    from = next + 1;
  }
  // Letters that lie far apart are a coincidence, not a match.
  return gaps > letters.length * 2 ? 0 : 1_000 - gaps;
}
