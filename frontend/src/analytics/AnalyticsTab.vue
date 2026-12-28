<script setup lang="ts">
// What the open workspace spent and how long its tasks took. One period holds
// for everything here, and the address keeps it.
import { computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { plural } from '../lib/format';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppSegments from '../ui/AppSegments.vue';
import AppSelect from '../ui/AppSelect.vue';
import CostTab from './CostTab.vue';
import { useUsualPeriod } from './period';
import TimeTab from './TimeTab.vue';

const VIEWS = [{ value: 'cost', label: 'Cost' }, { value: 'time', label: 'Time' }] as const;

const route = useRoute();
const router = useRouter();
const workspace = useOpenWorkspaceStore();
const usual = useUsualPeriod();

const LONGEST = 3650;
/** In days; 0 is all time. */
const days = computed(() => {
  const asked = route.query.days;
  return typeof asked === 'string' && /^\d+$/.test(asked) && Number(asked) <= LONGEST ? Number(asked) : usual.value;
});
const periods = computed(() => {
  const offered = [7, 30, 90, 365];
  const all = offered.includes(days.value) || !days.value ? offered : [...offered, days.value].sort((a, b) => a - b);
  return [...all.map((n) => ({ value: n, label: n === 1 ? 'Today' : `Last ${plural(n, 'day')}` })), { value: 0, label: 'All time' }];
});
const view = computed<'cost' | 'time'>(() => (route.query.view === 'time' ? 'time' : 'cost'));
const change = (to: { view: string } | { days: string }) => router.replace({ query: { ...route.query, ...to } });
</script>

<template>
  <p v-if="!workspace.id" class="card analytics__none">Open a workspace to see what its agents cost.</p>
  <div v-else class="analytics">
    <div class="analytics__choices">
      <AppSegments label="Figures" :options="VIEWS" :model-value="view" @update:model-value="change({ view: $event })" />
      <AppSelect :model-value="days" :options="periods" aria-label="Period" @update:model-value="change({ days: String($event) })" />
    </div>
    <CostTab v-if="view === 'cost'" :days="days" />
    <TimeTab v-else :days="days" />
  </div>
</template>

<style scoped>
.analytics__none {
  margin: 0;
  padding: 14px;
  font-size: var(--fs-base);
  color: var(--ink-3);
}
.analytics__choices {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.analytics,
.analytics :deep(.figures-page) {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
/* The numbers of the last period stay, fainter, until those of the new one come. */
.analytics :deep(.stale) {
  opacity: 0.55;
}
</style>
