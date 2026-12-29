// What the list of specs shows: those that the filter lets through, in the groups and the order
// that the person has chosen, without what is folded.
import { computed, watch, type Ref } from 'vue';
import { useProjectsStore } from '../projects/projects';
import { useSpecStore, type Spec, type SpecFolder } from '../stores/specs';
import { useTurned, type Head } from '../ui/groups';
import { usePlanDisplay } from './display';
import { SPEC_STATUS, statusOf, type Standing } from './specStatus';
import { keyOfGroup, narrows, rowsInGroups, rowsOf, wayTo, type Grouping, type Making, type TreeFilter, type TreeRow } from './tree';

/** The way of a spec, but what is done comes after what is not. */
const STATUSES = ['vague', 'drafted', 'validated', 'testing', 'stale', 'complete', 'archived'] as const;
const headFor = (id: string, { label, glyph, share }: Standing): Head => ({ id, name: label, glyph, share });
const headOf = (spec: Spec): Head => (spec.spec.doc ? { id: '', name: 'Documents' } : headFor(spec.spec.status, statusOf(spec)));
const heads = STATUSES.map((status) => headFor(status, SPEC_STATUS[status]));
const OUTDATED = heads.find((head) => head.id === 'stale')!;

/** The specs of one folder of the workspace, or those of all. */
export interface Section {
  folders: SpecFolder[];
  rows: TreeRow[];
}

/** With outdated, only the specs whose code has changed since are shown, whatever was chosen. */
export function useSpecRows(text: Ref<string>, outdated: Ref<boolean>) {
  const specs = useSpecStore();
  const projects = useProjectsStore();
  const { view } = usePlanDisplay();

  const several = computed(() => specs.folders.length > 1);
  /** Tells a spec apart from those of the other folders. */
  const keyOf: Making['keyOf'] = ({ workspace, path }) => (several.value ? workspace : '') + path;

  const filter = computed<TreeFilter>(() => ({
    text: text.value, shows: projects.shows, status: view.value.status, archived: view.value.archived,
    ...(outdated.value && { status: 'all', archived: false, only: specs.isOutdated }),
  }));
  // What is folded while a filter narrows the list is open again with the next one.
  const kept = useTurned('wallfacer-spec-expanded');
  const meanwhile = useTurned();
  watch([text, outdated, () => view.value.status, () => view.value.archived], meanwhile.clear);
  const folds = computed(() => (narrows(filter.value) ? meanwhile : kept));

  const grouping = computed<Grouping | undefined>(() => {
    if (view.value.group === 'status') return { by: 'status', headOf: (spec) => (specs.isOutdated(spec) ? OUTDATED : headOf(spec)), first: heads };
    if (view.value.group === 'project') return { by: 'project', headOf: (s) => projects.headOf(s.project ?? ''), first: projects.open.map((p) => projects.headOf(p.id)) };
    return undefined;
  });
  const sections = computed<Section[]>(() => {
    const making: Making = { filter: filter.value, order: view.value.order, turned: folds.value.turned.value, keyOf };
    if (view.value.group === 'folder') return specs.folders.map((folder) => ({ folders: [folder], rows: rowsOf(folder, making) }));
    return [{ folders: specs.folders, rows: rowsInGroups(specs.tree, making, grouping.value) }];
  });

  /** What has to be turned for a spec to be seen. */
  function hiding(spec: Spec): string[] {
    const { turned } = folds.value;
    if (view.value.group !== 'folder') return grouping.value ? [keyOfGroup(grouping.value, grouping.value.headOf(spec))].filter((key) => turned.value.has(key)) : [];
    const folder = specs.folders.find((f) => f.workspace === spec.workspace);
    return folder ? wayTo(folder, spec, keyOf).filter((key) => turned.value.has(key) === narrows(filter.value)) : [];
  }
  // The open spec is shown in the list, however it was opened.
  const current = computed(() => (specs.focusedNode ? keyOf(specs.focusedNode) : ''));
  watch([current, () => view.value.group], () => { if (specs.focusedNode) hiding(specs.focusedNode).forEach((key) => folds.value.turn(key)); }, { immediate: true });

  return { several, sections, filter, current, keyOf, turn: (key: string) => { folds.value.turn(key); } };
}
