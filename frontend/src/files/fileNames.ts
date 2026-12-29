// All files of the workspace by name, for finding one by a few letters of it.
import { nameScore } from '../lib/nameScore';
import { basename, pathIn } from '../lib/paths';
import { call } from '../stores/call';

/** Each begins with the name of the folder of the workspace that it is in. */
export async function loadFileNames(signal?: AbortSignal): Promise<string[]> {
  return (await call('GET /files', { signal })).files;
}

/** A path that has the text is a better answer than a name with its letters in order. */
const IN_PATH = 5_000;

/** The folder of the workspace is the same for all of its files, so only a text with a slash can mean it. */
function fileScore(name: string, query: string): number {
  const wanted = query.trim().toLowerCase();
  const path = (wanted.includes('/') ? name : name.slice(name.indexOf('/') + 1)).toLowerCase();
  return Math.max(nameScore(basename(name), wanted), path.includes(wanted) ? IN_PATH : 0);
}

/** The files that fit a text best, by the name of each: first those that have it in their own name, then in their path. */
export function bestOf<T>(all: readonly T[], nameOf: (one: T) => string, query: string, limit = 20): T[] {
  return all
    .map((one) => ({ one, name: nameOf(one), score: fileScore(nameOf(one), query) }))
    .filter((m) => m.score > 0)
    .sort((a, b) => b.score - a.score || a.name.localeCompare(b.name))
    .slice(0, limit)
    .map((m) => m.one);
}

export const bestNames = (files: readonly string[], query: string, limit?: number) => bestOf(files, (file) => file, query, limit);

/** Where a file with such a name can be. Two of the folders may be called the same. */
export function placesOf(name: string, folders: string[]): { folder: string; path: string }[] {
  const at = name.indexOf('/');
  return folders.filter((f) => basename(f) === name.slice(0, at)).map((folder) => ({ folder, path: pathIn(folder, name.slice(at + 1)) }));
}
