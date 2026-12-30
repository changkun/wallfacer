<script setup lang="ts">
// How the board shows its tasks: what the menu View offers, drawn with the tasks that are shown.
import { computed } from 'vue';
import { t } from '../i18n';
import { choicesIn, type Arrangement, type Row } from '../lib/display';
import { TASK_STATUS } from '../lib/labels';
import type { Column } from '../ui/groups';
import ViewMenu from '../ui/ViewMenu.vue';
import { useBoardStore } from './board';
import { useGrouping } from './grouping';
import type { Placed } from './placed';
import { CARDS, GROUPS, LAYOUTS, ORDERS, type BoardView, type GroupBy } from './view';

const board = useBoardStore();
const { layout, group, lanesBy, choices, together, lanes, groupIn, groupsOf } = useGrouping();

const view = computed(() => ({ ...board.view, layout: layout.value, group: group.value, lanes: lanesBy.value }));

const drawn = (by: GroupBy, cards: Column<Placed>) => groupsOf(by, cards).map((g) => g.shown.map(({ task, team }) => TASK_STATUS[(task ?? team).status].glyph));
const arrangements = computed<Arrangement<BoardView['layout']>[]>(() => [
  { value: 'columns', label: LAYOUTS.columns, picture: { as: 'columns', groups: drawn(groupIn('columns'), together.value) } },
  { value: 'list', label: LAYOUTS.list, picture: { as: 'list', groups: drawn(groupIn('list'), together.value) } },
  // Where nothing divides the tasks, there would be one lane.
  ...(lanesBy.value === 'none' ? [] : [{ value: 'lanes' as const, label: LAYOUTS.lanes, picture: { as: 'lanes' as const, lanes: lanes.value.map((lane) => drawn('status', lane)) } }]),
]);

const rows = computed<Row<keyof BoardView & string>[]>(() => [
  ...(choices.value.length > 1 ? [{ key: layout.value === 'lanes' ? 'lanes' as const : 'group' as const, label: t('Group'), options: choices.value.map((value) => ({ value, label: GROUPS[value] })) }] : []),
  { key: 'order', label: t('Order', { as: 'sort' }), options: choicesIn(ORDERS) },
  ...(layout.value === 'list' ? [] : [{ key: 'cards' as const, label: t('Cards'), options: choicesIn(CARDS), few: true }]),
]);
// The lanes stay what they were when they came, whatever else divides the tasks later.
const change = (to: Partial<BoardView>) => board.change(to.layout === 'lanes' ? { ...to, lanes: lanesBy.value } : to);
</script>

<template>
  <ViewMenu :view="view" :arrangements="arrangements" :rows="rows" @change="change" />
</template>
