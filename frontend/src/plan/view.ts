// What a person can choose about how the plan shows its specs, see lib/display.
import type { SpecStatus } from '../api/types';
import type { Choice, Layout, View } from '../lib/display';
import { SPEC_STATUS } from './specStatus';

/** Those that are shown: "open" is without the complete ones. The archived ones are a choice of their own. */
export type StatusFilter = 'all' | 'open' | Exclude<SpecStatus, 'archived'>;

export interface PlanView extends View {
  /** The specs with the open one beside them, or a map of specs and tasks. */
  layout: 'list' | 'map';
  status: StatusFilter;
  /** Whether what is archived is there too, in both layouts. */
  archived: boolean;
}

export const STANDARD: PlanView = { layout: 'list', group: 'folder', order: 'plan', status: 'all', archived: false, shown: [] };

export const LAYOUTS: Layout<PlanView['layout']>[] = [{ value: 'list', label: 'List', icon: 'list' }, { value: 'map', label: 'Map', icon: 'graph' }];

export const STATUSES: Choice<StatusFilter>[] = [
  { value: 'all', label: 'All' }, { value: 'open', label: 'Open' },
  ...Object.entries(SPEC_STATUS).flatMap(([value, { label }]) => (value === 'archived' ? [] : [{ value: value as StatusFilter, label }])),
];
