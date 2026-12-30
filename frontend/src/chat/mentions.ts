// The files of the workspace and its pages, offered while a word with "@" in front is typed.
import { bestOf, loadFileNames } from '../files/fileNames';
import { pageName, usePagesStore } from '../files/pages';
import { t } from '../i18n';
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

const fileOf = (file: string): Suggestion => ({ insert: `@${file} `, label: basename(file), hint: file });

/** Every agent knows the folder of the pages, and is given the name in it. That can have spaces, so it stands between marks. */
function pageOf(name: string): Suggestion {
  const place = name.slice(name.indexOf('/') + 1);
  return { insert: `\`${place}\` `, label: pageName(place), hint: name };
}

/** Without them there are still the files. */
async function pages(): Promise<Suggestion[]> {
  const kept = usePagesStore();
  await kept.list.reload();
  return kept.names.map(pageOf);
}

export const fileSource: Source = {
  sign: '@',
  icon: 'at',
  name: t('Mention'),
  at(text, caret) {
    const word = mentionQueryAt(text, caret);
    return word && { query: word.query, from: word.atIdx };
  },
  load: async () => (await Promise.all([pages(), loadFileNames().then((files) => files.map(fileOf))])).flat(),
  match: (all, query) => bestOf(all, (s) => s.hint, query),
  failed: t('The files could not be loaded.'),
};
