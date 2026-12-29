<script setup lang="ts">
// How the plan shows its specs: what the menu Display offers for each of its two layouts.
import { computed } from 'vue';
import type { LineOf } from '../lib/display';
import { useProjectsStore } from '../projects/projects';
import DisplayMenu from '../ui/DisplayMenu.vue';
import { usePlanDisplay } from './display';
import { GROUPS, LAYOUTS, ORDERS, PROPERTIES, STATUSES, type PlanView } from './view';

const projects = useProjectsStore();
const { view, changed, change, reset } = usePlanDisplay();

type Line = LineOf<PlanView>;
const parts = computed<Line[][]>(() => {
  const archived: Line = { key: 'archived', label: 'Archived' };
  if (view.value.layout === 'map') return [[archived]];
  return [
    [{ key: 'group', label: 'Groups', options: GROUPS.filter((g) => g.value !== 'project' || projects.together) }, { key: 'order', label: 'Order', options: ORDERS }],
    [{ key: 'status', label: 'Filter', options: STATUSES }, archived],
  ];
});
</script>

<template>
  <DisplayMenu :view="view" :changed="changed" :layouts="LAYOUTS" :parts="parts" :properties="view.layout === 'list' ? PROPERTIES : undefined" @change="change" @reset="reset" />
</template>
