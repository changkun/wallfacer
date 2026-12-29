// The rows of the list of specs, for a filter, an order and what is folded: those of a folder,
// where a spec stands below another as its file does, and those in groups of another kind.
import type { Spec, SpecFolder } from '../stores/specs';
import { groupsOf, type Group, type Head } from '../ui/groups';
import { nameOf, SPEC_STATUS } from './specStatus';
import type { OrderBy, StatusFilter } from './view';

export interface TreeFilter {
  status: StatusFilter;
  /** Whether the archived ones are there too, whatever status was chosen. */
  archived: boolean;
  text: string;
  /** Whether the specs of a project are shown at all. Nothing is opened because of it. */
  shows: (project?: string) => boolean;
  /** Leaves out all others, when it is there. */
  only?: (spec: Spec) => boolean;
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
  /** In place of a spec: what stands over a group, with the specs of it that the filter lets through. */
  group?: Group<Spec>;
}

/** What the rows are made with. What is turned is folded where it is open at first, and open where it is folded. */
export interface Making {
  filter: TreeFilter;
  order: OrderBy;
  turned: ReadonlySet<string>;
  keyOf: (spec: Pick<Spec, 'workspace' | 'path'>) => string;
}

/** While a filter narrows the list, everything in it is open at first. */
export const narrows = (filter: TreeFilter) => filter.status !== 'all' || filter.text.trim() !== '' || !!filter.only;

function lets(filter: TreeFilter, spec: Spec): boolean {
  if (!filter.shows(spec.project) || (filter.only && !filter.only(spec))) return false;
  const { status, doc } = spec.spec;
  if (isArchived(spec)) {
    if (!filter.archived) return false;
  } else if (filter.status === 'open') {
    if (doc || status === 'complete') return false;
  } else if (filter.status !== 'all' && (doc || status !== filter.status)) {
    return false;
  }
  const words = filter.text.trim().toLowerCase();
  return !words || nameOf(spec).toLowerCase().includes(words) || spec.path.toLowerCase().includes(words);
}

export const isArchived = (spec: Spec): boolean => spec.spec.status === 'archived';

const VALUE: Record<Exclude<OrderBy, 'plan'>, (a: Spec, b: Spec) => number> = {
  changed: (a, b) => b.spec.updated.localeCompare(a.spec.updated),
  name: (a, b) => nameOf(a).localeCompare(nameOf(b), undefined, { numeric: true }),
};
const ordered = (specs: Spec[], by: OrderBy) => (by === 'plan' ? specs : [...specs].sort(VALUE[by]));

const keyOfTrack = (prefix: string, track: string) => `${prefix}__track__${track || 'other'}`;
const prefixOf = ({ workspace }: SpecFolder, keyOf: Making['keyOf']) => keyOf({ workspace, path: '' });

/** The rows of a folder, from the top down. A branch without a match of the filter is left out. */
export function rowsOf(folder: SpecFolder, { filter, order, turned, keyOf }: Making): TreeRow[] {
  const byPath = new Map(folder.nodes.map((n) => [n.path, n]));
  const childrenOf = (spec: Spec) => spec.children.flatMap((path) => byPath.get(path) ?? []);
  const matches = new Map<Spec, Spec[]>();
  const find = (spec: Spec): Spec[] => {
    const found = [...(lets(filter, spec) ? [spec] : []), ...childrenOf(spec).flatMap(find)];
    matches.set(spec, found);
    return found;
  };
  const tracks = new Map<string, Spec[]>();
  for (const node of folder.nodes) {
    if (node.depth !== 0 || !find(node).length) continue;
    const { track } = node.spec;
    tracks.set(track, [...(tracks.get(track) ?? []), node]);
  }

  const rows: TreeRow[] = [];
  const isOpen = (key: string) => turned.has(key) !== narrows(filter);
  const add = (spec: Spec, level: number, parent: string) => {
    const key = keyOf(spec);
    const below = childrenOf(spec).filter((child) => matches.get(child)!.length);
    const open = below.length ? isOpen(key) : null;
    rows.push({ key, level, label: nameOf(spec), open, parent, spec });
    if (open) for (const child of ordered(below, order)) add(child, level + 1, key);
  };
  for (const [track, roots] of tracks) {
    const key = keyOfTrack(prefixOf(folder, keyOf), track);
    const open = isOpen(key);
    const found = roots.flatMap((root) => matches.get(root)!);
    rows.push({ key, level: 1, label: track || 'Other', open, parent: '', group: { id: track, name: track || 'Other', all: found, shown: found } });
    if (open) for (const root of ordered(roots, order)) add(root, 2, key);
  }
  return rows;
}

/** Where every spec stands by itself: what is over each, and the heads that come first, in their order. */
export interface Grouping {
  by: string;
  headOf: (spec: Spec) => Head;
  first: Head[];
}

export const keyOfGroup = ({ by }: Grouping, { id }: Head) => `__group__${by}:${id}`;

/** The rows of specs in groups, or of all of them where there is no grouping. Whatever a spec is below, the ones above it can be elsewhere. */
export function rowsInGroups(specs: Spec[], { filter, order, turned, keyOf }: Making, grouping?: Grouping): TreeRow[] {
  const found = ordered(specs.filter((spec) => lets(filter, spec)), order);
  const row = (spec: Spec, level: number, parent: string): TreeRow => ({ key: keyOf(spec), level, label: nameOf(spec), open: null, parent, spec });
  if (!grouping) return found.map((spec) => row(spec, 1, ''));
  return groupsOf({ all: found, shown: found }, grouping.headOf, grouping.first).filter((group) => group.all.length).flatMap((group) => {
    const key = keyOfGroup(grouping, group);
    const open = !turned.has(key);
    return [{ key, level: 1, label: group.name, open, parent: '', group }, ...(open ? group.all.map((spec) => row(spec, 2, key)) : [])];
  });
}

/** The rows that have to be open for a spec of a folder to be seen. */
export function wayTo(folder: SpecFolder, spec: Spec, keyOf: Making['keyOf']): string[] {
  const way: string[] = [];
  let at = spec;
  for (;;) {
    const parent = folder.nodes.find((n) => n.children.includes(at.path));
    if (!parent) return [keyOfTrack(prefixOf(folder, keyOf), at.spec.track), ...way];
    way.unshift(keyOf(parent));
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
