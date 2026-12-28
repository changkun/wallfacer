// The files of the workspace, offered while a word with "@" in front is typed.
import { bestNames, loadFileNames } from '../files/fileNames';
import { basename } from '../lib/paths';
import type { Source, Suggestion } from '../ui/markdown/useSuggestions';

export interface MentionQuery {
  query: string;
  atIdx: number;
}

/** The word at the cursor, when it has an "@" in front and a space or nothing before that. */
export function mentionQueryAt(text: string, caretPos: number): MentionQuery | null {
  const before = text.slice(0, caretPos);
  const atIdx = before.lastIndexOf('@');
  if (atIdx === -1) return null;
  if (atIdx > 0 && !/\s/.test(before[atIdx - 1])) return null;
  const query = before.slice(atIdx + 1);
  if (/\s/.test(query)) return null;
  return { query, atIdx };
}

const suggest = (file: string): Suggestion => ({ insert: `@${file} `, label: basename(file), hint: file });

export const fileSource: Source = {
  sign: '@',
  icon: 'at',
  name: 'Name a file',
  at(text, caret) {
    const word = mentionQueryAt(text, caret);
    return word && { query: word.query, from: word.atIdx };
  },
  load: async () => (await loadFileNames()).map(suggest),
  match: (all, query) => bestNames(all.map((s) => s.hint), query).map(suggest),
  failed: 'The files could not be loaded.',
};
