// Work that was undone after it had landed. A task of its own does it, so the first
// one stays done and only its relation to the other says that its changes are gone.
import type { Task } from '../api/types';

type Related = Pick<Task, 'id' | 'status' | 'takes_back' | 'created_at' | 'merges'>;

/**
 * The task that takes this one back, or has done so. One whose own work was taken back in turn does not count, and
 * neither does one from before the task went on and landed again.
 */
export function takenBackBy<T extends Related>(task: Pick<Task, 'id' | 'merges'>, tasks: readonly T[]): T | undefined {
  const landed = Date.parse(task.merges?.at(-1)?.at ?? '');
  const isOver = (by: T) => by.status === 'done' && (landed > Date.parse(by.created_at) || takenBackBy(by, tasks)?.status === 'done');
  return tasks.find((t) => t.takes_back === task.id && t.status !== 'cancelled' && !isOver(t));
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
