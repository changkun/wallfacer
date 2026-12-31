// The state of a task, as every list and its page show it.
import type { Task } from '../api/types';
import { t } from '../i18n';
import { MERGED, TASK_STATUS } from '../lib/labels';
import { landedIn } from './takeBack';

/** When a task of the backlog starts that somebody has started, or that has an agent start it, and '' for the others. */
export const startOf = (task: Pick<Task, 'queued_at' | 'starts_when_ready'>) => (task.queued_at ? t('Starts next') : task.starts_when_ready ? t('Starts later') : '');

/** One that is done says whether its work was merged. */
export const stateOf = (task: Pick<Task, 'status' | 'commit_hashes' | 'merges'>) => (task.status === 'done' && landedIn(task).length ? MERGED : TASK_STATUS[task.status]);
