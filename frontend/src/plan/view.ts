// What a person can choose about how the plan shows its specs, see lib/display.
import type { SpecStatus } from '../api/types';
import { t } from '../i18n';
import { valuesIn, type Values, type View } from '../lib/display';
import { SPEC_STATUS } from './specStatus';

/** The folders are those under specs/, in which a spec stands below another. In the other groups each stands by itself. */
export type GroupBy = 'folder' | 'status' | 'project' | 'none';
/** "plan" is as the specs link to those below them. */
export type OrderBy = 'plan' | 'changed' | 'name';
/** What is at the end of the row or the card of a spec. */
export type Property = 'status' | 'progress' | 'changed' | 'task';
/** Those that the list has: "all" is without the archived ones, and "open" without the complete ones too. */
export type StatusFilter = 'all' | 'open' | SpecStatus;

export interface PlanView extends View {
  /** The specs with the open one beside them, a column for each status, or a map of specs and tasks. */
  layout: 'list' | 'columns' | 'map';
  /** The groups of the list. */
  group: GroupBy;
  /** The order in the list and in the columns. */
  order: OrderBy;
  status: StatusFilter;
  /** Whether the map has what is archived. */
  archived: boolean;
}

export const STANDARD: PlanView = { layout: 'list', group: 'folder', order: 'plan', status: 'all', archived: false };

export const LAYOUTS: Record<PlanView['layout'], string> = { list: t('List'), columns: t('Columns'), map: t('Map') };
export const GROUPS: Record<GroupBy, string> = { folder: t('Folder'), status: t('Status'), project: t('Project'), none: t('None') };
export const ORDERS: Record<OrderBy, string> = { plan: t('Default'), changed: t('Updated'), name: t('Name') };
export const STATUSES: Record<StatusFilter, string> = {
  all: t('All'), open: t('Open', { as: 'state' }), ...Object.fromEntries(Object.entries(SPEC_STATUS).map(([status, { label }]) => [status, label])) as Record<SpecStatus, string>,
};

export const VALUES: Values<PlanView> = { layout: valuesIn(LAYOUTS), group: valuesIn(GROUPS), order: valuesIn(ORDERS), status: valuesIn(STATUSES), archived: [false, true] };

