// The order of the backlog: the one the person has put it in, or the highest
// impact first, which a task carries as the tag impact:N.
import type { Task } from '../api/types';
import { getStored, setStored } from '../lib/storage';

export type BacklogSortMode = 'manual' | 'impact';

const IMPACT = /^impact:\s*(\d+(?:\.\d+)?)$/i;

function impactOf(task: Pick<Task, 'tags'>): number {
  const values = (task.tags ?? []).map((tag) => Number(IMPACT.exec(tag)?.[1] ?? NaN)).filter((n) => !Number.isNaN(n));
  return values.length ? Math.max(...values) : -Infinity;
}

/** Tasks without an impact come last; tasks of the same impact keep their order. */
export function sortBacklog<T extends Pick<Task, 'tags'>>(tasks: T[], mode: BacklogSortMode): T[] {
  if (mode !== 'impact') return tasks;
  const impact = new Map(tasks.map((t) => [t, impactOf(t)]));
  // Two that have none give NaN, which sort takes as equal.
  return [...tasks].sort((a, b) => impact.get(b)! - impact.get(a)! || 0);
}

const KEY = 'wallfacer-backlog-sort-mode';

export function loadBacklogSortMode(): BacklogSortMode {
  return getStored(KEY) === 'impact' ? 'impact' : 'manual';
}

export function saveBacklogSortMode(mode: BacklogSortMode): void {
  setStored(KEY, mode);
}
