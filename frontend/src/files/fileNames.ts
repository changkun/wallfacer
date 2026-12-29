// All files of the workspace by name, for finding one by a few letters of it.
import { basename, pathIn } from '../lib/paths';
import { call } from '../stores/call';

/** Each begins with the name of the folder of the workspace that it is in. */
export async function loadFileNames(signal?: AbortSignal): Promise<string[]> {
  return (await call('GET /files', { signal })).files;
}

/**
 * What fits a word best, by the path of each: first those whose name begins with it, then those
 * that have it in the name, then in the path.
 */
export function bestOf<T>(all: T[], pathOf: (one: T) => string, query: string, limit = 20): T[] {
  const q = (query || '').toLowerCase();
  const scored: { one: T; path: string; score: number }[] = [];
  for (const one of all) {
    const path = pathOf(one);
    const lower = path.toLowerCase();
    const base = lower.split('/').pop() || lower;
    let score: number;
    if (!q) score = 0;
    else if (base.startsWith(q)) score = 3;
    else if (base.includes(q)) score = 2;
    else if (lower.includes(q)) score = 1;
    else continue;
    scored.push({ one, path, score });
  }
  scored.sort((a, b) => (b.score - a.score) || a.path.localeCompare(b.path));
  return scored.slice(0, limit).map((s) => s.one);
}

export const bestNames = (files: string[], query: string, limit?: number) => bestOf(files, (file) => file, query, limit);

/** Where a file with such a name can be. Two of the folders may be called the same. */
export function placesOf(name: string, folders: string[]): { folder: string; path: string }[] {
  const at = name.indexOf('/');
  return folders.filter((f) => basename(f) === name.slice(0, at)).map((folder) => ({ folder, path: pathIn(folder, name.slice(at + 1)) }));
}
