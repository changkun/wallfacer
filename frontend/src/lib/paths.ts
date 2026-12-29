// Paths of the server's machine, which may be a Windows one.

/** The last part of a path: the name of a file or a folder. */
export function basename(path: string): string {
  return path.replace(/[\\/]+$/, '').split(/[\\/]/).pop() || path;
}

/** The folder that holds this one, or '' for a root. */
export function parentOf(path: string): string {
  const parent = path.replace(/[\\/]+$/, '').replace(/[^\\/]+$/, '');
  if (parent === '' || parent === path) return '';
  return /^([\\/]|[A-Za-z]:[\\/])$/.test(parent) ? parent : parent.replace(/[\\/]+$/, '');
}

/**
 * The path of something in a folder, from its place there. A file has one path in the console, by
 * which it is told from others, although Windows takes both separators.
 */
export const pathIn = (folder: string, place: string) => `${folder.replace(/[\\/]+$/, '')}/${place}`;

/** Where a path leads once `from`, which it is or lies in, is called `to`. It is null for any other path. */
export function movedTo(path: string, from: string, to: string): string | null {
  const rest = path.startsWith(from) ? path.slice(from.length) : null;
  return rest === '' || rest?.startsWith('/') ? `${to}${rest}` : null;
}

const ARCHIVE = 'specs/.archive/';
/** The path by which an archived spec is known, which is the one that it had before. Any other path stays. */
export const withoutArchive = (path: string) => (path.startsWith(ARCHIVE) ? `specs/${path.slice(ARCHIVE.length)}` : path);
/** Where the file of an archived spec is. */
export const inArchive = (path: string) => withoutArchive(path).replace(/^specs\//, ARCHIVE);

/** Whether a path begins at the root or at a drive. */
const isWhole = (path: string) => /^([\\/]|[A-Za-z]:[\\/])/.test(path);

/** Whether a text is meant as a full path: from the root, the home folder or a drive on. */
export function isPath(text: string): boolean {
  return isWhole(text) || /^~([\\/]|$)/.test(text);
}

/** What to call each of these folders: its name, after its parent when two have the same. */
export function folderNames(folders: string[]): Map<string, string> {
  return new Map(folders.map((folder) => {
    const name = basename(folder);
    const alone = folders.filter((other) => basename(other) === name).length === 1;
    return [folder, alone ? name : `${basename(parentOf(folder))}/${name}`];
  }));
}

/** A file of the open workspace. */
export interface Inside {
  folder: string;
  /** From the root of the computer on. */
  path: string;
  /** From the folder on, with its name in front when the workspace has several. */
  label: string;
}

const HOST = /^[^/\\]*\.(com|org|net|io|dev|local)$/i;

/** What a text names: a file, and the line that it says. */
export type Place = Inside & { line?: number };

/**
 * Reads a place in a file as an agent names it, "lib/a.ts:12" or "lib/a.ts:12-20", or null.
 * An agent works in the first folder, so that is where a path begins that is not absolute.
 */
export function placeIn(text: string, folders: string[]): Place | null {
  const [, path, line] = /^((?:[A-Za-z]:)?[^\s:*?"<>|]+):(\d+)(?:[-:]\d+)*$/.exec(text.trim()) ?? [];
  if (!path || !folders.length || !/\.[A-Za-z][\w+-]*$/.test(path) || HOST.test(path)) return null;
  const file = within(path, isPath(path) ? folders : folders.slice(0, 1));
  return file && { ...file, line: Number(line) };
}

/** The file at a whole path in this folder, or null. */
export const inFolder = (path: string, folder: string) => (folder && isWhole(path) ? within(path, [folder]) : null);

/** Finds the folder that a path lies in, or null. A path that is not absolute belongs to the only folder. */
export function within(path: string, folders: string[]): Inside | null {
  const plain = (p: string) => p.replace(/\\/g, '/').replace(/\/+$/, '');
  if (!isWhole(path)) {
    const label = plain(path).replace(/^\.\//, '');
    return folders.length === 1 ? { folder: folders[0], path: pathIn(folders[0], label), label } : null;
  }
  const folder = folders.filter((f) => plain(path).startsWith(`${plain(f)}/`)).sort((a, b) => b.length - a.length)[0];
  if (!folder) return null;
  const rest = plain(path).slice(plain(folder).length + 1);
  // A name can have a \ where that separates no folders.
  return { folder, path: folder.includes('\\') ? pathIn(folder, rest) : path, label: folders.length > 1 ? `${basename(folder)}/${rest}` : rest };
}
