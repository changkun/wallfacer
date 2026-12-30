<script setup lang="ts">
// How the plan shows its specs: what the menu View offers, drawn with the specs of the workspace.
import { computed, ref } from 'vue';
import { t } from '../i18n';
import { choicesIn, type Arrangement, type Picture, type Row } from '../lib/display';
import { useProjectsStore } from '../projects/projects';
import { useSpecStore, type Spec } from '../stores/specs';
import ViewMenu from '../ui/ViewMenu.vue';
import { groupsOf } from '../ui/groups';
import { usePlanDisplay } from './display';
import { groupingBy, inColumns } from './groups';
import { narrowed } from './map/graph';
import { layout } from './map/layout';
import { shownParts } from './map/parts';
import { useGraph } from './map/useGraph';
import { statusOf } from './specStatus';
import { lets } from './tree';
import { GROUPS, LAYOUTS, ORDERS, type GroupBy, type PlanView } from './view';

const props = defineProps<{ /** What is looked for. */ words: string }>();
const specs = useSpecStore();
const projects = useProjectsStore();
const { view, onPhone, change } = usePlanDisplay();

const glyphs = (of: Spec[]) => of.map((spec) => statusOf(spec).glyph);
const list = computed<Picture>(() => {
  const { status, group } = view.value;
  const found = specs.tree.filter((spec) => lets({ status, text: props.words, shows: projects.shows }, spec));
  const folder = (spec: Spec) => ({ id: `${spec.workspace}/${spec.spec.track}`, name: spec.spec.track });
  const { headOf, first } = group === 'folder' ? { headOf: folder, first: found.map(folder) } : groupingBy(group, projects) ?? { headOf: () => ({ id: 'all', name: '' }), first: [] };
  return { as: 'list', groups: groupsOf({ all: found, shown: found }, headOf, first).map((g) => glyphs(g.all)) };
});
const columns = computed<Picture>(() => ({
  as: 'columns', groups: inColumns(specs.tree, { text: props.words, shows: projects.shows, order: view.value.order }).map((g) => glyphs(g.shown)),
}));

// The server works out the map, so it is asked only while the menu is open. Until it answers, or when
// it cannot, the drawing is empty; the map itself says why.
const open = ref(false);
const parts = computed(() => (open.value ? shownParts() : new Set<never>()));
const { graph } = useGraph(computed(() => view.value.archived && parts.value.has('done')), open);
const map = computed<Picture>(() => {
  const { nodes, edges } = narrowed(graph.value, props.words, parts.value);
  const places = layout(nodes, edges, { width: 1260, height: 840 });
  const index = new Map(nodes.map((node, i) => [node.id, i]));
  return {
    as: 'map', things: nodes.map((node) => ({ ...places.get(node.id)!, state: node.state.glyph })),
    lines: edges.flatMap(({ from, to }) => (index.has(from) && index.has(to) ? [[index.get(from)!, index.get(to)!]] : [])),
  };
});

const arrangements = computed<Arrangement<PlanView['layout']>[]>(() => [
  { value: 'list', label: LAYOUTS.list, picture: list.value },
  ...(onPhone.value ? [] : [{ value: 'columns' as const, label: LAYOUTS.columns, picture: columns.value }]),
  { value: 'map', label: LAYOUTS.map, picture: map.value },
]);

const severalStates = computed(() => new Set(specs.tree.map((s) => s.state)).size > 1);
/** Those that divide the specs of this moment, and the one that is chosen. */
const divides: Record<GroupBy, () => boolean> = { folder: () => true, status: () => severalStates.value, project: () => projects.together, none: () => true };
const rows = computed<Row<keyof PlanView & string>[]>(() => {
  const { layout: now, group } = view.value;
  return [
    ...(now === 'list' ? [{ key: 'group' as const, label: t('Group'), options: choicesIn(GROUPS).filter(({ value }) => value === group || divides[value]()) }] : []),
    ...(now === 'map' ? [] : [{ key: 'order' as const, label: t('Order', { as: 'sort' }), options: choicesIn(ORDERS) }]),
  ];
});
</script>

<template>
  <ViewMenu :view="view" :arrangements="arrangements" :rows="rows" @change="change" @open="open = $event" />
</template>
