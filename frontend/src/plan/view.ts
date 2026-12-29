// What a person can choose about how the plan shows its specs, see lib/display.
import type { SpecStatus } from '../api/types';
import type { Choice, Layout, View } from '../lib/display';
import { SPEC_STATUS } from './specStatus';

/** The folders are those under specs/, in which a spec stands below another. In the other groups each stands by itself. */
export type GroupBy = 'folder' | 'status' | 'project' | 'none';
/** "plan" is as the specs link to those below them. */
export type OrderBy = 'plan' | 'changed' | 'name';
export type Property = 'status' | 'progress' | 'changed' | 'task';
/** Those that are shown: "open" is without the complete ones. The archived ones are a choice of their own. */
export type StatusFilter = 'all' | 'open' | Exclude<SpecStatus, 'archived'>;

export interface PlanView extends View {
  /** The specs with the open one beside them, or a map of specs and tasks. */
  layout: 'list' | 'map';
  group: GroupBy;
  order: OrderBy;
  status: StatusFilter;
  /** Whether what is archived is there too, in both layouts. */
  archived: boolean;
  shown: Property[];
}

export const STANDARD: PlanView = { layout: 'list', group: 'folder', order: 'plan', status: 'all', archived: false, shown: ['status', 'progress'] };

export const LAYOUTS: Layout<PlanView['layout']>[] = [{ value: 'list', label: 'List', icon: 'list' }, { value: 'map', label: 'Map', icon: 'graph' }];

export const GROUPS: Choice<GroupBy>[] = [{ value: 'folder', label: 'Folder' }, { value: 'status', label: 'Status' }, { value: 'project', label: 'Project' }, { value: 'none', label: 'None' }];

export const ORDERS: Choice<OrderBy>[] = [{ value: 'plan', label: 'Default' }, { value: 'changed', label: 'Updated' }, { value: 'name', label: 'Name' }];

export const PROPERTIES: Choice<Property>[] = [{ value: 'status', label: 'Status' }, { value: 'progress', label: 'Progress' }, { value: 'changed', label: 'Updated' }, { value: 'task', label: 'Task' }];

export const STATUSES: Choice<StatusFilter>[] = [
  { value: 'all', label: 'All' }, { value: 'open', label: 'Open' },
  ...Object.entries(SPEC_STATUS).flatMap(([value, { label }]) => (value === 'archived' ? [] : [{ value: value as StatusFilter, label }])),
];
