// The list of the specs of a folder: which rows it has for a filter, and what
// is open in it.
import type { SpecStatus } from '../api/types';
import type { Spec, SpecFolder } from '../stores/specs';
import { nameOf, SPEC_STATUS } from './specStatus';

export interface TreeFilter {
  /** "open" stands for all that is neither complete nor archived. */
  status: 'all' | 'open' | SpecStatus;
  text: string;
  /** Archived specs are left out unless this is on, or they are asked for by status. */
  archived: boolean;
}

export interface TreeRow {
  /** Tells the row apart from those of the other folders; what is open is kept by it. */
  key: string;
  level: number;
  label: string;
  /** Null for a row with nothing below it. */
  open: boolean | null;
  /** The row it is below, or ''. */
  parent: string;
  spec?: Spec;
  /** Of a track: how many specs of it the filter lets through. */
  count?: number;
  /** The archived specs of the track begin here. */
  archive?: boolean;
}

const narrows = (filter: TreeFilter) => filter.status !== 'all' || filter.text.trim() !== '';

function lets(filter: TreeFilter, spec: Spec): boolean {
  const { status, doc } = spec.spec;
  if (status === 'archived' && !filter.archived && filter.status !== 'archived') return false;
  if (filter.status === 'open' && (doc || status === 'complete' || status === 'archived')) return false;
  if (filter.status !== 'all' && filter.status !== 'open' && (doc || status !== filter.status)) return false;
  const words = filter.text.trim().toLowerCase();
  return !words || nameOf(spec).toLowerCase().includes(words) || spec.path.toLowerCase().includes(words);
}

export const isArchived = (spec: Spec): boolean => spec.spec.status === 'archived';
/** The archived ones last, and otherwise in the order they have. */
const archivedLast = (specs: Spec[]) => [...specs].sort((a, b) => Number(isArchived(a)) - Number(isArchived(b)));

const keyOfTrack = (prefix: string, track: string) => `${prefix}__track__${track || 'other'}`;

/**
 * The rows to show, from the top down. While a filter narrows the list, every
 * branch with a match is open, and the others are left out.
 */
export function rowsOf(folder: SpecFolder, filter: TreeFilter, opened: ReadonlySet<string>, prefix = ''): TreeRow[] {
  const byPath = new Map(folder.nodes.map((n) => [n.path, n]));
  const childrenOf = (spec: Spec) => spec.children.flatMap((path) => byPath.get(path) ?? []);
  const matches = new Map<Spec, number>();
  const count = (spec: Spec): number => {
    const n = childrenOf(spec).reduce((sum, child) => sum + count(child), lets(filter, spec) ? 1 : 0);
    matches.set(spec, n);
    return n;
  };
  const tracks = new Map<string, Spec[]>();
  for (const node of folder.nodes) {
    if (node.depth !== 0 || !count(node)) continue;
    const { track } = node.spec;
    tracks.set(track, [...(tracks.get(track) ?? []), node]);
  }

  const rows: TreeRow[] = [];
  const isOpen = (key: string) => narrows(filter) || opened.has(key);
  const add = (spec: Spec, level: number, parent: string, archive = false) => {
    const key = prefix + spec.path;
    const below = archivedLast(childrenOf(spec).filter((child) => matches.get(child)));
    const open = below.length ? isOpen(key) : null;
    rows.push({ key, level, label: nameOf(spec), open, parent, spec, archive });
    if (open) for (const child of below) add(child, level + 1, key);
  };
  for (const [track, unsorted] of tracks) {
    const roots = archivedLast(unsorted);
    const firstArchived = roots.find(isArchived);
    const key = keyOfTrack(prefix, track);
    const open = isOpen(key);
    rows.push({ key, level: 1, label: track || 'Other', open, parent: '', count: roots.reduce((sum, r) => sum + matches.get(r)!, 0) });
    if (open) for (const root of roots) add(root, 2, key, root === firstArchived);
  }
  return rows;
}

/** The rows that have to be open for a spec to be seen. */
export function wayTo(folder: SpecFolder, spec: Spec, prefix = ''): string[] {
  const way: string[] = [];
  let at = spec;
  for (;;) {
    const parent = folder.nodes.find((n) => n.children.includes(at.path));
    if (!parent) return [keyOfTrack(prefix, at.spec.track), ...way];
    way.unshift(prefix + parent.path);
    at = parent;
  }
}

/** What can be selected from one row to another, in either direction. */
export function between(rows: TreeRow[], a: string, b: string): Spec[] {
  const ends = [a, b].map((key) => rows.findIndex((r) => r.key === key));
  if (ends.includes(-1)) return [];
  return rows.slice(Math.min(...ends), Math.max(...ends) + 1).flatMap((r) => (r.spec?.dispatchable ? [r.spec] : []));
}

/** Everything below a spec that is not archived yet. */
export function below(specs: Spec[], spec: Spec): Spec[] {
  return spec.children.flatMap((path) => {
    const child = specs.find((n) => n.path === path && n.workspace === spec.workspace);
    return child ? [...(isArchived(child) ? [] : [child]), ...below(specs, child)] : [];
  });
}

/** What to say when nothing is left to show. */
export function nothingFor(filter: TreeFilter): string {
  const words = filter.text.trim();
  const what = filter.status === 'all' ? 'No specs' : filter.status === 'open' ? 'No open specs' : `No specs that are ${SPEC_STATUS[filter.status].label.toLowerCase()}`;
  return words ? `${what} match “${words}”.` : `${what} here.`;
}
