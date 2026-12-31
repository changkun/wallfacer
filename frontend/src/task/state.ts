// The state of a task, as every list and its page show it.
import type { Task, TaskStatus } from '../api/types';
import { t } from '../i18n';
import { FAILURE, MERGED, TASK_STATUS } from '../lib/labels';
import { landedIn } from './takeBack';

/** When a task of the backlog starts that somebody has started, or that has an agent start it, and '' for the others. */
export const startOf = (task: Pick<Task, 'queued_at' | 'starts_when_ready'>) => (task.queued_at ? t('Starts next') : task.starts_when_ready ? t('Starts later') : '');

/** What a part is called where nobody but its lead or Wallfacer has it go on. */
const OF_PART: Partial<Record<TaskStatus, string>> = { backlog: t('Queued'), waiting: t('Blocked', { as: 'part' }) };

/**
 * One that is done says whether its work was merged. The work of a part comes to its lead and not to
 * a branch, so that one is done.
 */
export function stateOf(task: Pick<Task, 'status' | 'commit_hashes' | 'merges' | 'kind' | 'failure_category'>) {
  const usual = TASK_STATUS[task.status];
  if (task.kind !== 'part') return task.status === 'done' && landedIn(task).length ? MERGED : usual;
  const label = OF_PART[task.status];
  if (!label) return usual;
  return { ...usual, label: task.failure_category === 'stopped' ? FAILURE.stopped : label };
}
