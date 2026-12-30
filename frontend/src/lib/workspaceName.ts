// How a workspace and its folders are named on screen. Paths come from the
// server's machine and may be Windows paths.

import { basename, parentOf } from './paths';
import { t } from '../i18n';

/** The path with the home directory as "~". */
export function shortPath(path: string): string {
  return path.replace(/^(\/(?:Users|home)\/[^/]+|[A-Z]:\\Users\\[^\\]+)/, '~');
}

/** The name the person gave, or the names of the folders. */
export function workspaceLabel(name: string | undefined, folders: string[]): string {
  return name?.trim() || folders.map(basename).join(' + ') || t('Untitled workspace');
}

/**
 * What to call each workspace, by id. place is where it is, for those whose
 * name another one has too, and '' for the others: the folder above, or the
 * folders themselves when the name is not that of a folder. One with the board of a team
 * often has the name and the folders of the person's own.
 */
export function workspaceNames(list: { id: string; name: string; folders: string[]; team_board?: string }[]): Map<string, { label: string; place: string }> {
  const labels = list.map((w) => workspaceLabel(w.name, w.folders));
  const repeated = (label: string) => labels.filter((l) => l === label).length > 1;
  const place = (folders: string[], label: string) =>
    (folders.length === 1 && basename(folders[0]) === label && parentOf(folders[0])) || folders.map(shortPath).join(', ');
  return new Map(list.map((w, i) => [w.id, { label: labels[i], place: !repeated(labels[i]) ? '' : w.team_board ? t('board of the team') : shortPath(place(w.folders, labels[i])) }]));
}
