// The files of the workspace, offered while a word with "@" in front is typed.
import { api } from '../api/client';
import { basename } from '../lib/paths';
import type { Source, Suggestion } from '../ui/markdown/useSuggestions';
import { inWorkspace } from '../stores/openWorkspace';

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

/**
 * The files for a word: first those whose name begins with it, then those that
 * have it in the name, then in the path.
 */
export function filterMentionFiles(
  files: string[],
  query: string,
  limit = 20,
): string[] {
  const q = (query || '').toLowerCase();
  const scored: { f: string; score: number }[] = [];
  for (const f of files) {
    const lower = f.toLowerCase();
    const base = lower.split('/').pop() || lower;
    let score: number;
    if (!q) score = 0;
    else if (base.startsWith(q)) score = 3;
    else if (base.includes(q)) score = 2;
    else if (lower.includes(q)) score = 1;
    else continue;
    scored.push({ f, score });
  }
  scored.sort((a, b) => (b.score - a.score) || a.f.localeCompare(b.f));
  return scored.slice(0, limit).map((s) => s.f);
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
  load: async () => ((await api<{ files: string[] | null }>('GET', inWorkspace('/files'))).files ?? []).map(suggest),
  match: (all, query) => filterMentionFiles(all.map((s) => s.hint), query).map(suggest),
  failed: 'The files could not be loaded.',
};
