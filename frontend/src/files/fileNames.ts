// All files of the workspace by name, for finding one by a few letters of it.
import { api } from '../api/client';
import { basename, pathIn } from '../lib/paths';
import { inWorkspace } from '../stores/openWorkspace';

/** Each begins with the name of the folder of the workspace that it is in. */
export async function loadFileNames(signal?: AbortSignal): Promise<string[]> {
  return (await api<{ files: string[] | null }>('GET', inWorkspace('/files'), undefined, signal)).files ?? [];
}

/**
 * The files for a word: first those whose name begins with it, then those that
 * have it in the name, then in the path.
 */
export function bestNames(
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

/** Where a file with such a name can be. Two folders of the workspace may be called the same. */
export function placesOf(name: string, folders: string[]): { folder: string; path: string }[] {
  const at = name.indexOf('/');
  return folders.filter((f) => basename(f) === name.slice(0, at)).map((folder) => ({ folder, path: pathIn(folder, name.slice(at + 1)) }));
}
