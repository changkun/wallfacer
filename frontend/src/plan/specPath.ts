// Where a link in a spec, or one of its dependencies, leads.
import { inArchive, withoutArchive } from '../lib/paths';

/** The path that `to` means in the file at `from`, or null when it leaves the folder. */
function resolve(to: string, from: string): string | null {
  const steps = to.startsWith('/') || to.startsWith('specs/') ? [] : from.split('/').slice(0, -1);
  for (const part of to.split('/')) {
    if (part === '..') {
      if (!steps.length) return null;
      steps.pop();
    } else if (part && part !== '.') {
      steps.push(part);
    }
  }
  return steps.join('/');
}

/**
 * The spec that a link in the text leads to, with the heading it names; null for any other link.
 * The text of an archived spec is in the archive, and its links begin there.
 */
export function specTarget(href: string, from: string, archived = false): { path: string; heading: string } | null {
  const [, file, heading = ''] = /^([^?#]*)(?:\?[^#]*)?(?:#(.*))?$/.exec(href) ?? [];
  if (!file?.endsWith('.md') || /^([a-z][a-z\d+.-]*:|\/)/i.test(file)) return null;
  const path = resolve(decode(file), archived ? inArchive(from) : from);
  return path ? { path: withoutArchive(path), heading: decode(heading) } : null;
}

function decode(text: string): string {
  try { return decodeURIComponent(text); } catch { return text; }
}

/** Whether a dependency is a file outside the folder, which cannot be opened here. */
export const isOutside = (dependency: string): boolean => dependency.startsWith('/') || dependency.split('/').includes('..');

/** Whether what a spec affects is a file. It can also be a folder. */
export const isFile = (path: string): boolean => /[^/.][^/]*\.[^/.]+$/.test(path);

/** A path that fits in a line: the first folder and the end, which tell it apart. */
export function shortened(path: string, most = 44): string {
  if (path.length <= most) return path;
  const parts = path.split('/');
  const [first] = parts;
  let end = parts.pop()!;
  while (parts.length > 1 && first.length + end.length + parts.at(-1)!.length + 4 <= most) end = `${parts.pop()}/${end}`;
  return `${first}/…/${end}`;
}
