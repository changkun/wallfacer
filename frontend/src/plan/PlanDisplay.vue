<script setup lang="ts">
// How the plan shows its specs: what the menu Display offers for each of its two layouts.
import { computed } from 'vue';
import type { LineOf } from '../lib/display';
import DisplayMenu from '../ui/DisplayMenu.vue';
import { usePlanDisplay } from './display';
import { LAYOUTS, STATUSES, type PlanView } from './view';

const { view, changed, change, reset } = usePlanDisplay();

type Line = LineOf<PlanView>;
const parts = computed<Line[][]>(() => {
  const archived: Line = { key: 'archived', label: 'Archived' };
  return view.value.layout === 'map' ? [[archived]] : [[{ key: 'status', label: 'Status', options: STATUSES }, archived]];
});
</script>

<template>
  <DisplayMenu :view="view" :changed="changed" :layouts="LAYOUTS" :parts="parts" @change="change" @reset="reset" />
</template>
