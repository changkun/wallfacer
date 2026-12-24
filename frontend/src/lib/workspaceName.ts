// How a workspace and its folders are named on screen. Paths come from the
// server's machine and may be Windows paths.

export function basename(path: string): string {
  return path.replace(/[\\/]+$/, '').split(/[\\/]/).pop() || path;
}

/** The path with the home directory as "~". */
export function shortPath(path: string): string {
  return path.replace(/^(\/(?:Users|home)\/[^/]+|[A-Z]:\\Users\\[^\\]+)/, '~');
}

/** The name the person gave, or the names of the folders. */
export function workspaceLabel(name: string | undefined, folders: string[]): string {
  return name?.trim() || folders.map(basename).join(' + ') || 'Untitled workspace';
}

/** The name of each workspace by id. Where two have the same, their folders follow it. */
export function workspaceNames(list: { id: string; name: string; folders: string[] }[]): Map<string, string> {
  const labels = list.map((w) => workspaceLabel(w.name, w.folders));
  const repeated = (label: string) => labels.filter((l) => l === label).length > 1;
  return new Map(list.map((w, i) => [
    w.id,
    repeated(labels[i]) && w.folders.length ? `${labels[i]} (${w.folders.map(shortPath).join(', ')})` : labels[i],
  ]));
}
