// What a word with "@" in front can become while it is typed: a file of the workspace or a page,
// and where an agent of this workspace reads the text, a task or a spec as well.
import { bestOf, fileScore, loadFileNames } from '../files/fileNames';
import { fileIcon } from '../files/fileIcon';
import { pageName, usePagesStore } from '../files/pages';
import { ago, instant } from '../lib/format';
import { linkTo } from '../lib/named';
import { IN_TEXT, nameScore } from '../lib/nameScore';
import { basename } from '../lib/paths';
import { nameOf } from '../plan/specStatus';
import { useSpecStore } from '../stores/specs';
import { shortId, useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import type { Source, Suggestion } from '../ui/markdown/useSuggestions';
import { beginsAt, markOfSpec, markOfTask } from './named';

export interface MentionQuery {
  query: string;
  atIdx: number;
}

/** The word at the cursor, when it has an "@" in front and a space or nothing before that. */
export function mentionQueryAt(text: string, caretPos: number): MentionQuery | null {
  const words = mentionWordsAt(text, caretPos);
  return words && !/\s/.test(words.query) ? words : null;
}

/** More words than this are a sentence that goes on after a name. */
const MOST_WORDS = 5;

/** The same with several words, as a title has them. What was chosen before is a link, or a path with its slash, and ends there. */
export function mentionWordsAt(text: string, caretPos: number): MentionQuery | null {
  const before = text.slice(0, caretPos);
  const atIdx = before.lastIndexOf('@');
  if (atIdx === -1) return null;
  if (atIdx > 0 && !/\s/.test(before[atIdx - 1])) return null;
  const query = before.slice(atIdx + 1);
  if (/^\s|\n|[/`[\]].*\s/.test(query) || query.split(/\s+/).length > MOST_WORDS) return null;
  return { query, atIdx };
}

const FILES = 'Files';
const fileOf = (file: string): Suggestion => ({ insert: `@${file} `, label: basename(file), hint: file, mark: { icon: fileIcon(file) }, group: FILES });

/** Every agent knows the folder of the pages, and is given the name in it. That can have spaces, so it stands between marks. */
function pageOf(name: string): Suggestion {
  const place = name.slice(name.indexOf('/') + 1);
  return { insert: `\`${place}\` `, label: pageName(place), hint: name, mark: { icon: fileIcon(name) }, group: FILES };
}

/** Without them there are still the files. */
async function pages(): Promise<Suggestion[]> {
  const kept = usePagesStore();
  await kept.list.reload();
  return kept.names.map(pageOf);
}

const files = async () => (await Promise.all([pages(), loadFileNames().then((all) => all.map(fileOf))])).flat();

export const fileSource: Source = {
  sign: '@',
  icon: 'at',
  name: 'Mention',
  at(text, caret) {
    const word = mentionQueryAt(text, caret);
    return word && { query: word.query, from: word.atIdx };
  },
  load: files,
  match: (all, query) => bestOf(all, (s) => s.hint, query).map((s) => ({ ...s, group: undefined })),
  failed: 'The files could not be loaded.',
};

/** Those that are not over come first, and then the ones that changed last. */
function tasks(without: string): Suggestion[] {
  const store = useTaskStore();
  const now = Date.now();
  const changed = (at?: string) => instant(at) || 0;
  return store.tasks
    .filter((t) => t.id !== without)
    .map((task) => ({ task, over: task.status === 'done' || task.status === 'cancelled', at: task.updated_at || task.created_at }))
    .sort((a, b) => Number(a.over) - Number(b.over) || changed(b.at) - changed(a.at))
    .map(({ task, at }) => {
      const short = shortId(task.id);
      const of = store.find(short)?.id === task.id ? short : task.id;
      return { insert: `${linkTo(taskName(task), { kind: 'task', of })} `, label: taskName(task), hint: beginsAt(task, now) || ago(at, now), mark: markOfTask(task), group: 'Tasks' };
    });
}

async function specs(): Promise<Suggestion[]> {
  const store = useSpecStore();
  if (!store.loaded) await store.fetchTree();
  return store.tree
    .filter((spec) => spec.spec.status !== 'archived')
    .sort((a, b) => (instant(b.spec.updated) || 0) - (instant(a.spec.updated) || 0))
    .map((spec) => ({ insert: `${linkTo(nameOf(spec), { kind: 'spec', of: spec.path })} `, label: nameOf(spec), hint: spec.path, mark: markOfSpec(spec), group: 'Specs' }));
}

/** So many rows of a kind, and in all. The files have what the others leave. */
const MOST = { Tasks: 4, Specs: 3 } as Record<string, number>;
const IN_ALL = 9;

/** The kinds in the order in which their best one answers the query, each with its best ones. Before anything is typed all are alike. */
function mostLikely(all: Suggestion[], query: string): Suggestion[] {
  const several = /\s/.test(query);
  const kinds = [...new Set(all.map((s) => s.group!))].map((kind) => {
    const list = all.filter((s) => s.group === kind);
    if (kind === FILES) {
      const best = several ? [] : bestOf(list, (s) => s.hint, query, IN_ALL);
      return { kind, best, score: best.length && query ? fileScore(best[0].hint, query) : 0 };
    }
    // Of several words each has to be there. Letters that only come in this order would find something in every sentence.
    const found = list.map((s) => ({ s, score: nameScore(s.label, query) })).filter(({ score }) => score > (several ? IN_TEXT : 0)).sort((a, b) => b.score - a.score);
    return { kind, best: found.slice(0, MOST[kind]).map(({ s }) => s), score: query ? found[0]?.score ?? 0 : 0 };
  });
  const others = kinds.filter((k) => k.kind !== FILES).reduce((sum, k) => sum + k.best.length, 0);
  return kinds.sort((a, b) => b.score - a.score).flatMap(({ kind, best }) => (kind === FILES ? best.slice(0, IN_ALL - others) : best));
}

/** Tasks, specs and files, for a text that an agent of this workspace gets. A task does not name itself. */
export const mentions = (without = ''): Source => ({
  ...fileSource,
  at(text, caret) {
    const words = mentionWordsAt(text, caret);
    return words && { query: words.query, from: words.atIdx };
  },
  load: async () => [...tasks(without), ...(await Promise.all([specs(), files()])).flat()],
  match: mostLikely,
});
