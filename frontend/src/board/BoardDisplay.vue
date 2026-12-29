<script setup lang="ts">
// How the board shows its tasks: what the menu Display offers for each of its two layouts.
import { computed } from 'vue';
import type { LineOf } from '../lib/display';
import DisplayMenu from '../ui/DisplayMenu.vue';
import { useBoardStore } from './board';
import { useGrouping } from './grouping';
import { FINISHED, LAYOUTS, ORDERS, PROPERTIES, type BoardView } from './view';

const board = useBoardStore();
const { choices } = useGrouping();

type Line = LineOf<BoardView>;
const parts = computed<Line[][]>(() => {
  const onBoard = board.view.layout === 'board';
  const groups = choices.value;
  const rows = groups.filter((g) => g.value !== board.view.group || g.value === 'none');
  return [
    [
      ...(groups.length > 1 ? [{ key: 'group', label: onBoard ? 'Columns' : 'Groups', options: groups }] satisfies Line[] : []),
      ...(onBoard && groups.length > 2 ? [{ key: 'rows', label: 'Rows', options: rows }] satisfies Line[] : []),
      { key: 'order', label: 'Order', options: ORDERS },
    ],
    [{ key: 'finished', label: 'Finished tasks', options: FINISHED }, ...(onBoard ? [] : [{ key: 'empty', label: 'Empty groups' }] satisfies Line[])],
  ];
});
// The same twice would divide nothing.
const change = (to: Partial<BoardView>) => board.change(to.group && to.group === board.view.rows ? { ...to, rows: 'none' } : to);
</script>

<template>
  <DisplayMenu :view="board.view" :changed="board.viewChanged" :layouts="LAYOUTS" :parts="parts" :properties="PROPERTIES" @change="change" @reset="board.resetView" />
</template>
