// The colors of the kinds of commits, such as fixes and features. What a repository calls
// its commits is its own matter, so a kind has its color by its place: the more frequent ones
// of what is not released first, and the same ones wherever else the page draws them.
import type { CommitKind } from '../api/types.gen';
import type { Repository } from './facts';

const NAMES: Record<string, string> = {
  feat: 'Features', feature: 'Features', fix: 'Fixes', docs: 'Docs', doc: 'Docs', test: 'Tests', tests: 'Tests', refactor: 'Refactoring', perf: 'Speed',
  chore: 'Chores', build: 'Build', ci: 'CI', style: 'Style', deps: 'Dependencies', revert: 'Reverts',
};
/** What a kind is called: the word of the commits, where it has no usual name. */
export const kindName = (name: string) => (name ? NAMES[name] ?? name : 'Other');

// The colors of the wall above them, in an order in which neighbours are told apart by people who do not see red and green as well.
const HUES = ['var(--wall-1)', 'var(--wall-4)', 'var(--wall-2)', 'var(--wall-3)'];
const REST = 'color-mix(in srgb, var(--ink) 22%, transparent)';
/** One color, where the commits name no kinds. */
const ALL = 'var(--wall-1)';

export type HueOfKind = (kind: string) => string;

export function huesOf({ course, releases }: Pick<Repository, 'course' | 'releases'>): HueOfKind {
  const names = [...new Set([course.kinds, ...releases.map((r) => r.kinds)].flat().map((k) => k.name).filter(Boolean))].slice(0, HUES.length);
  if (!names.length) return () => ALL;
  return (kind) => HUES[names.indexOf(kind)] ?? REST;
}

export interface Part { name: string; commits: number; hue: string }

/** The kinds of several bars together, the most frequent first. */
export function allKinds(bars: CommitKind[][]): CommitKind[] {
  const commits = new Map<string, number>();
  for (const kind of bars.flat()) commits.set(kind.name, (commits.get(kind.name) ?? 0) + kind.commits);
  return [...commits].map(([name, n]) => ({ name, commits: n })).sort((a, b) => b.commits - a.commits);
}

/** The kinds as the parts of a bar. Those without a color of their own are one part at the end. */
export function partsOf(kinds: CommitKind[], hueOf: HueOfKind): Part[] {
  const parts = kinds.map((k) => ({ name: kindName(k.name), commits: k.commits, hue: hueOf(k.name) }));
  if (kinds.length === 1 && !kinds[0]!.name) return [{ ...parts[0]!, name: 'Commits' }];
  const own = parts.filter((p) => p.hue !== REST);
  const rest = parts.filter((p) => p.hue === REST).reduce((n, p) => n + p.commits, 0);
  return rest ? [...own, { name: kindName(''), commits: rest, hue: REST }] : own;
}
