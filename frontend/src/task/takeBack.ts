// Work that was undone after it had landed. A task of its own does it, so the first
// one stays done and only its relation to the other says that its changes are gone.
import type { Task } from '../api/types';

type Related = Pick<Task, 'id' | 'status' | 'takes_back' | 'created_at' | 'merges'>;

/** The tasks that take another one back, by the ID of that one, so that asking about one does not go through all. */
export function byTakenBack<T extends Related>(tasks: readonly T[]): Map<string, T[]> {
  const by = new Map<string, T[]>();
  for (const t of tasks) {
    if (t.takes_back && t.status !== 'cancelled') by.set(t.takes_back, [...by.get(t.takes_back) ?? [], t]);
  }
  return by;
}

/**
 * The task that takes this one back, or has done so. One whose own work was taken back in turn does not count, and
 * neither does one from before the task went on and landed again.
 */
export function takenBackBy<T extends Related>(task: Pick<Task, 'id' | 'merges'>, by: ReadonlyMap<string, T[]>): T | undefined {
  const landed = Date.parse(task.merges?.at(-1)?.at ?? '');
  const isOver = (t: T) => t.status === 'done' && (landed > Date.parse(t.created_at) || takenBackBy(t, by)?.status === 'done');
  return by.get(task.id)?.find((t) => !isOver(t));
}

/**
 * The repositories that have work of the task on their branch. That of a cancelled task has landed when it was done
 * before and went on.
 */
export function landedIn(task: Pick<Task, 'status' | 'commit_hashes' | 'merges'>): string[] {
  const landings = (task.merges ?? []).map((m) => m.commits);
  if (task.status === 'done') landings.push(task.commit_hashes);
  return [...new Set(landings.flatMap((commits) => Object.keys(commits ?? {})))].sort();
}
