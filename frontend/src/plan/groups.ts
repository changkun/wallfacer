// The groups in which the plan shows its specs, where each stands by itself.
import type { SpecStatus } from '../api/types';
import { t } from '../i18n';
import type { useProjectsStore } from '../projects/projects';
import type { Spec } from '../stores/specs';
import { groupsOf, type Group, type Head } from '../ui/groups';
import { SPEC_STATUS, statusOf, type Standing } from './specStatus';
import { lets, ordered, type TreeFilter } from './tree';
import type { GroupBy, OrderBy } from './view';

/** What is over each spec, and the heads that come first, in their order. */
export interface Grouping {
  by: string;
  headOf: (spec: Spec) => Head;
  first: Head[];
}

/** The way of a spec, but what is done comes after what is not. */
const STATUSES = ['vague', 'drafted', 'validated', 'testing', 'stale', 'complete', 'archived'] as const satisfies SpecStatus[];
const headFor = (id: string, { label, glyph, share }: Standing): Head => ({ id, name: label, glyph, share });
const byStatus: Grouping = {
  by: 'status',
  headOf: (spec) => (spec.spec.doc ? { id: '', name: t('Documents') } : headFor(spec.state, statusOf(spec))),
  first: STATUSES.map((status) => headFor(status, SPEC_STATUS[status])),
};

export function groupingBy(by: Exclude<GroupBy, 'folder'>, projects: ReturnType<typeof useProjectsStore>): Grouping | undefined {
  if (by === 'none') return undefined;
  return by === 'status' ? byStatus : { by, headOf: (s) => projects.headOf(s.project ?? ''), first: projects.open.map((p) => projects.headOf(p.id)) };
}

/** The specs in a column for each status that one has while it counts, and one for the documents. A search leaves the columns as they are. */
export function inColumns(specs: Spec[], { order, ...filter }: { text: string; shows: TreeFilter['shows']; order: OrderBy }): Group<Spec>[] {
  const passing = (text: string) => ordered(specs.filter((spec) => lets({ ...filter, status: 'all', text }, spec)), order);
  return groupsOf({ all: passing(''), shown: passing(filter.text) }, byStatus.headOf, byStatus.first).filter((column) => column.all.length);
}
