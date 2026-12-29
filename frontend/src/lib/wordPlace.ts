// Where a text has a word that somebody types to find it. A short word is in the middle of
// almost every text, as "re" is in "there", so it counts only at the beginning of one. The
// server has the same rule for what it finds (internal/pkg/wordplace).

/** From so many letters on a word counts anywhere. */
export const LONG = 4;

const IN_WORD = /[\p{L}\p{N}]/u;
const WITHOUT_SPACES = /[\p{sc=Han}\p{sc=Hiragana}\p{sc=Katakana}\p{sc=Thai}]/u;
const isCapital = (letter: string) => letter !== letter.toLowerCase();

/** A name in code has a capital where a word begins. */
export function beginsWord(text: string, at: number): boolean {
  const before = text[at - 1] ?? '';
  return !IN_WORD.test(before) || (isCapital(text[at]) && !isCapital(before));
}

/** Whether a word that the text has at this place is found there. For words with spaces between them the first one decides. */
export function countsAt(text: string, at: number, word: string): boolean {
  const first = [...word.split(/\s/, 1)[0]];
  return first.length >= LONG || !IN_WORD.test(first[0] ?? '') || WITHOUT_SPACES.test(first[0]) || beginsWord(text, at);
}

/** The first place where the word is found, or -1. The word is in lower case, and the text as it is written. */
export function placeOf(text: string, word: string): number {
  const lower = text.toLowerCase();
  for (let at = lower.indexOf(word); at >= 0; at = lower.indexOf(word, at + 1)) if (countsAt(text, at, word)) return at;
  return -1;
}
