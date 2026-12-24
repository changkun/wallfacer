// Paths of the server's machine, which may be a Windows one.

/** The folder that holds this one, or '' for a root. */
export function parentOf(path: string): string {
  const parent = path.replace(/[\\/]+$/, '').replace(/[^\\/]+$/, '');
  if (parent === '' || parent === path) return '';
  return /^([\\/]|[A-Za-z]:[\\/])$/.test(parent) ? parent : parent.replace(/[\\/]+$/, '');
}

/** The folders on the way to this one, from the root on. */
export function trail(path: string): { label: string; path: string }[] {
  const steps: { label: string; path: string }[] = [];
  for (let at = path; at; at = parentOf(at)) {
    steps.unshift({ label: at.replace(/[\\/]+$/, '').split(/[\\/]/).pop() || at, path: at });
  }
  return steps;
}
