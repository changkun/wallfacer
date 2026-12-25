<script setup lang="ts">
// What the open workspace spent and how long its tasks took. One period holds
// for everything on the page, and the address keeps it.
import { computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { plural } from '../lib/format';
import { useConfigStore } from '../stores/config';
import AppSelect from '../ui/AppSelect.vue';
import PageFrame from '../ui/PageFrame.vue';
import PageTabs from '../ui/PageTabs.vue';
import CostTab from './CostTab.vue';
import TimeTab from './TimeTab.vue';

const TABS = [
  { id: 'cost', label: 'Cost', also: ['usage', 'analytics'] },
  { id: 'time', label: 'Time', also: ['timing'] },
] as const;

const route = useRoute();
const router = useRouter();
const config = useConfigStore();

const LONGEST = 3650;
/** In days; 0 is all time. */
const days = computed(() => {
  const asked = route.query.days;
  if (typeof asked === 'string' && /^\d+$/.test(asked) && Number(asked) <= LONGEST) return Number(asked);
  return config.server?.agent_session_window_days ?? 30;
});
const periods = computed(() => {
  const usual = [7, 30, 90, 365];
  const all = usual.includes(days.value) || !days.value ? usual : [...usual, days.value].sort((a, b) => a - b);
  return [...all.map((n) => ({ value: n, label: n === 1 ? 'Today' : `Last ${plural(n, 'day')}` })), { value: 0, label: 'All time' }];
});
const choose = (n: number) => router.replace({ query: { ...route.query, days: String(n) } });
</script>

<template>
  <PageFrame title="Analytics">
    <template #actions>
      <AppSelect :model-value="days" :options="periods" aria-label="Period" @update:model-value="choose" />
    </template>
    <PageTabs v-slot="{ tab }" label="Analytics" :tabs="TABS">
      <CostTab v-if="tab === 'cost'" :days="days" />
      <TimeTab v-else :days="days" />
    </PageTabs>
  </PageFrame>
</template>

<style scoped>
:deep(.figures-page) {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
/* The numbers of the last period stay, fainter, until those of the new one come. */
:deep(.stale) {
  opacity: 0.55;
}
</style>
