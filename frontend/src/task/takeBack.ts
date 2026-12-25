// Work that was undone after it had landed. A task of its own does it, so the first
// one stays done and only its relation to the other says that its changes are gone.
import type { Task } from '../api/types';

type Related = Pick<Task, 'id' | 'status' | 'takes_back'>;

/** The task that takes this one back, or has done so. One whose own work was taken back in turn does not count. */
export function takenBackBy<T extends Related>(id: string, tasks: readonly T[]): T | undefined {
  return tasks.find((t) => t.takes_back === id && t.status !== 'cancelled' && takenBackBy(t.id, tasks)?.status !== 'done');
}

/** Whether there is work of the task on its branch, that git could undo. */
export const hasLanded = (task: Pick<Task, 'status' | 'commit_hashes'>) => task.status === 'done' && Object.keys(task.commit_hashes ?? {}).length > 0;
