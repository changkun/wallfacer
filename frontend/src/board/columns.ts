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
