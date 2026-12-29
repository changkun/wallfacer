// The four columns of a board, of a person's own and of their team's.
import type { BoardPerson, TaskStatus } from '../api/types';
import { TASK_STATUS, type Glyph } from '../lib/labels';
import type { LogoName } from '../ui/logos';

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

/** What stands over a column, or over a group of a list. */
export interface Head {
  id: string;
  name: string;
  /** What stands before the name, one of them. */
  glyph?: Glyph;
  tile?: string;
  person?: BoardPerson;
  logo?: LogoName;
}

const GLYPH_OF: Record<ColumnId, Glyph> = { backlog: 'todo', progress: 'run', waiting: 'wait', done: 'done' };
export const statusHead = (id: ColumnId): Head => ({ id, name: COLUMNS[id], glyph: GLYPH_OF[id] });

/** Whether the column of a task says its state, which a card in it need not repeat. One that has failed waits as well. */
export const saidByColumn = (status: TaskStatus): boolean => TASK_STATUS[status].glyph === GLYPH_OF[COLUMN_OF[status]];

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
