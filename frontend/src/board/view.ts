// What a person can choose about how the board shows its tasks, see stores/display.
import type { View } from '../stores/display';

export type GroupBy = 'status' | 'project' | 'person' | 'tag' | 'model' | 'none';
export type OrderBy = 'hand' | 'newest' | 'changed' | 'cost' | 'impact';
export type Property = 'model' | 'project' | 'tags' | 'person' | 'size' | 'checks' | 'time' | 'cost' | 'spec' | 'text';
export type BoardView = View<GroupBy, OrderBy, Property>;

export const STANDARD: BoardView = {
  layout: 'board', group: 'status', rows: 'none', order: 'hand', finished: 'all', empty: false,
  shown: ['model', 'project', 'tags', 'person', 'size', 'checks', 'time'],
};

export const ORDERS: { value: OrderBy; label: string }[] = [
  { value: 'hand', label: 'By hand' }, { value: 'newest', label: 'Newest first' }, { value: 'changed', label: 'Last changed' },
  { value: 'cost', label: 'Cost' }, { value: 'impact', label: 'Impact' },
];

export const PROPERTIES: { value: Property; label: string }[] = [
  { value: 'model', label: 'Model' }, { value: 'project', label: 'Project' }, { value: 'tags', label: 'Tags' }, { value: 'person', label: 'Person' },
  { value: 'size', label: 'Size' }, { value: 'checks', label: 'Checks' }, { value: 'time', label: 'Time' }, { value: 'cost', label: 'Cost' },
  { value: 'spec', label: 'Spec' }, { value: 'text', label: 'Text' },
];
