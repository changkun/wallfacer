// The colors of the kinds of commits, such as fixes and features. What a repository calls
// its commits is its own matter, so a kind has its color by its place: the more frequent ones
// of the newest releases first.
import type { CommitKind } from '../api/types.gen';
import type { Repository } from './facts';

const NAMES: Record<string, string> = {
  feat: 'Features', feature: 'Features', fix: 'Fixes', docs: 'Docs', doc: 'Docs', test: 'Tests', tests: 'Tests', refactor: 'Refactoring', perf: 'Performance',
  chore: 'Chores', build: 'Build', ci: 'CI', style: 'Style', deps: 'Dependencies', revert: 'Reverts',
};
/** What a kind is called: the word of the commits, where it has no usual name. */
export const kindName = (name: string) => (name ? NAMES[name] ?? name : 'Other');

export const isFeature = (name: string) => kindName(name) === 'Features';
const FOR_USERS = ['Features', 'Fixes', 'Performance', 'Reverts'];
/** Whether commits of that kind change nothing for who uses the software. */
export const housekeeping = (name: string) => name in NAMES && !FOR_USERS.includes(NAMES[name]!);

// Neighbours in a bar can be told apart by people who do not see red and green as well.
const HUES = ['var(--hue-1)', 'var(--hue-4)', 'var(--hue-2)', 'var(--hue-5)'];
const REST = 'color-mix(in srgb, var(--ink) 22%, transparent)';
/** One color, where the commits name no kinds. */
const ALL = 'var(--hue-1)';

export type HueOfKind = (kind: string) => string;

export function huesOf(releases: Repository['releases']): HueOfKind {
  const names = [...new Set(releases.flatMap((r) => r.kinds).map((k) => k.name).filter(Boolean))].slice(0, HUES.length);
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
