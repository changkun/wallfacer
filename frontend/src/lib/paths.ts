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

/** What to call each of these folders: its name, after its parent when two have the same. */
export function folderNames(folders: string[]): Map<string, string> {
  return new Map(folders.map((folder) => {
    const name = basename(folder);
    const alone = folders.filter((other) => basename(other) === name).length === 1;
    return [folder, alone ? name : `${basename(parentOf(folder))}/${name}`];
  }));
}

/** The folders on the way to this one, from the root on. */
export function trail(path: string): { label: string; path: string }[] {
  const steps: { label: string; path: string }[] = [];
  for (let at = path; at; at = parentOf(at)) {
    steps.unshift({ label: basename(at), path: at });
  }
  return steps;
}

/** A file of the open workspace. */
export interface Inside {
  folder: string;
  /** From the root of the computer on. */
  path: string;
  /** From the folder on, with its name in front when the workspace has several. */
  label: string;
}

/** Finds the folder that a path lies in, or null. A path that is not absolute belongs to the only folder. */
export function within(path: string, folders: string[]): Inside | null {
  const plain = (p: string) => p.replace(/\\/g, '/').replace(/\/+$/, '');
  if (!/^([\\/]|[A-Za-z]:[\\/])/.test(path)) {
    const label = plain(path).replace(/^\.\//, '');
    return folders.length === 1 ? { folder: folders[0], path: `${folders[0]}/${label}`, label } : null;
  }
  const folder = folders.filter((f) => plain(path).startsWith(`${plain(f)}/`)).sort((a, b) => b.length - a.length)[0];
  if (!folder) return null;
  const rest = plain(path).slice(plain(folder).length + 1);
  return { folder, path, label: folders.length > 1 ? `${basename(folder)}/${rest}` : rest };
}
