// The filter of the board. Its text is cut at spaces: "#bug" is a tag that the
// task must have, #"needs review" one with a space in it, and every other word
// must be somewhere in the title, the prompt or the tags, or begin the ID. A short
// one must begin a word there.
import type { Task } from '../api/types';
import { placeOf } from '../lib/wordPlace';

export interface TaskFilter {
  words: string[];
  tags: string[];
}

export function parseFilter(text: string): TaskFilter {
  const filter: TaskFilter = { words: [], tags: [] };
  for (const [part, quoted] of text.toLowerCase().matchAll(/#"([^"]*)"?|\S+/g)) {
    if (quoted !== undefined) filter.tags.push(quoted.trim());
    else if (part.startsWith('#')) filter.tags.push(part.slice(1));
    else filter.words.push(part);
  }
  filter.tags = filter.tags.filter(Boolean);
  return filter;
}

/** The text that filters by one tag. */
export function tagFilter(tag: string): string {
  const t = tag.toLowerCase();
  return /\s/.test(t) ? `#"${t}"` : `#${t}`;
}

export function passes(task: Pick<Task, 'id' | 'title' | 'prompt' | 'tags'>, { words, tags }: TaskFilter): boolean {
  const own = (task.tags ?? []).map((t) => t.toLowerCase());
  if (!tags.every((t) => own.includes(t))) return false;
  const text = [task.title ?? '', task.prompt, ...own].join('\n');
  return words.every((w) => placeOf(text, w) >= 0 || task.id.startsWith(w));
}
