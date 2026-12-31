// The four columns of a board, of a person's own and of their team's.
import type { TaskStatus } from '../api/types';
import { t } from '../i18n';
import { TASK_STATUS, type Glyph } from '../lib/labels';
import type { Head } from '../ui/groups';

export type ColumnId = 'backlog' | 'progress' | 'waiting' | 'done';

export const COLUMNS: Record<ColumnId, string> = { backlog: t('Backlog'), progress: t('In progress'), waiting: t('Waiting'), done: t('Done') };

/** What wants the person first, where tasks of every state stand together. */
export const TOGETHER: readonly ColumnId[] = ['waiting', 'progress', 'backlog', 'done'];

/**
 * The same on a phone, which has one list below the other: what wants the person, what is at work,
 * what is over, and the backlog last. The work of a project has the same order there.
 */
export const BELOW_EACH_OTHER: readonly ColumnId[] = ['waiting', 'progress', 'done', 'backlog'];

export const COLUMN_OF: Record<TaskStatus, ColumnId> = {
  backlog: 'backlog',
  in_progress: 'progress',
  committing: 'progress',
  waiting: 'waiting',
  failed: 'waiting',
  done: 'done',
  cancelled: 'done',
};

/** What has happened at the time that a card shows, which follows it. */
export const SINCE: Record<ColumnId, string> = { backlog: t('Created', { as: 'at' }), progress: t('Started', { as: 'at' }), waiting: t('Updated', { as: 'at' }), done: t('Updated', { as: 'at' }) };

const GLYPH_OF: Record<ColumnId, Glyph> = { backlog: 'todo', progress: 'run', waiting: 'wait', done: 'done' };
export const statusHead = (id: ColumnId): Head => ({ id, name: COLUMNS[id], glyph: GLYPH_OF[id] });

/** Whether the column of a task says its state, which a card in it need not repeat. One that has failed waits as well. */
export const saidByColumn = (status: TaskStatus): boolean => TASK_STATUS[status].glyph === GLYPH_OF[COLUMN_OF[status]];

/**
 * The order of a column once a card was dropped in another place. shown are the IDs that
 * the page shows, in the new order. The card lands right behind the one that is shown
 * before it, or, dropped first, right before the one that was first, and those that the
 * page hides keep their places.
 */
export function orderAfter(all: readonly string[], shown: readonly string[], id: string): string[] {
  const rest = all.filter((other) => other !== id);
  const place = shown.indexOf(id);
  const before = shown[place - 1];
  const at = before === undefined ? Math.max(0, rest.indexOf(shown[place + 1])) : rest.indexOf(before) + 1;
  return rest.toSpliced(at, 0, id);
}
