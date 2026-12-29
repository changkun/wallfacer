// What a person can choose about how the board shows its tasks, see lib/display.
import type { Choice, Layout, View } from '../lib/display';

export type GroupBy = 'status' | 'project' | 'person' | 'tag' | 'model' | 'none';
export type OrderBy = 'hand' | 'newest' | 'changed' | 'cost' | 'impact';
export type Property = 'model' | 'project' | 'tags' | 'person' | 'size' | 'time' | 'cost' | 'spec' | 'text' | 'notes';
export type Finished = 'all' | 'week' | 'none';

export interface BoardView extends View {
  layout: 'board' | 'list';
  /** What the columns are, and the groups of a list. */
  group: GroupBy;
  /** What divides the columns once more, across. */
  rows: GroupBy;
  order: OrderBy;
  finished: Finished;
  /** Whether a column with nothing in it has its whole width. */
  empty: boolean;
  shown: Property[];
}

export const STANDARD: BoardView = {
  layout: 'board', group: 'status', rows: 'none', order: 'hand', finished: 'all', empty: false,
  shown: ['model', 'project', 'tags', 'person', 'size', 'time'],
};

export const LAYOUTS: Layout<BoardView['layout']>[] = [{ value: 'list', label: 'List', icon: 'list' }, { value: 'board', label: 'Board', icon: 'board' }];

export const FINISHED: Choice<Finished>[] = [{ value: 'all', label: 'All' }, { value: 'week', label: 'Past week' }, { value: 'none', label: 'None' }];

export const ORDERS: { value: OrderBy; label: string }[] = [
  { value: 'hand', label: 'By hand' }, { value: 'newest', label: 'Newest first' }, { value: 'changed', label: 'Last changed' },
  { value: 'cost', label: 'Cost' }, { value: 'impact', label: 'Impact' },
];

export const PROPERTIES: { value: Property; label: string }[] = [
  { value: 'model', label: 'Model' }, { value: 'project', label: 'Project' }, { value: 'tags', label: 'Tags' }, { value: 'person', label: 'Person' },
  { value: 'size', label: 'Size' }, { value: 'time', label: 'Time' }, { value: 'cost', label: 'Cost' },
  { value: 'spec', label: 'Spec' }, { value: 'text', label: 'Text' }, { value: 'notes', label: 'All notes' },
];
