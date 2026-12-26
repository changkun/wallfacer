// The four columns of a board, of a person's own and of their team's.
import type { TaskStatus } from '../api/types';

export type ColumnId = 'backlog' | 'progress' | 'waiting' | 'done';

export const COLUMNS: Record<ColumnId, string> = { backlog: 'Backlog', progress: 'In progress', waiting: 'Waiting', done: 'Done' };

export const COLUMN_OF: Record<TaskStatus, ColumnId> = {
  backlog: 'backlog',
  in_progress: 'progress',
  committing: 'progress',
  waiting: 'waiting',
  failed: 'waiting',
  done: 'done',
  cancelled: 'done',
};

/** What has happened at the time that a card shows. */
export const SINCE: Record<ColumnId, string> = { backlog: 'Created', progress: 'Started', waiting: 'Last changed', done: 'Last changed' };

export interface Column<T> {
  /** Everything in the column, in its order. */
  all: T[];
  /** What passes the filter. */
  shown: T[];
}
