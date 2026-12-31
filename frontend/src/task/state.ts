// The state of a task, as every list and its page show it.
import type { Task } from '../api/types';
import { MERGED, TASK_STATUS } from '../lib/labels';
import { landedIn } from './takeBack';

/** One that is done says whether its work was merged. */
export const stateOf = (task: Pick<Task, 'status' | 'commit_hashes' | 'merges'>) => (task.status === 'done' && landedIn(task).length ? MERGED : TASK_STATUS[task.status]);
