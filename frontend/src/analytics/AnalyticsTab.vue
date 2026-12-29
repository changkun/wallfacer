<script setup lang="ts">
// What the money of the open workspace brought: how much it was for how many tasks, what
// became of these, on which days, and which of them cost the most for nothing. The tokens and
// the times are behind Details. One period holds for everything here, and the address keeps
// both it and whether the details are open.
import { computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { StatsResponse } from '../api/types.gen';
import { cost, plural } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { taskLink } from '../lib/links';
import { call } from '../stores/call';
import AppIcon from '../ui/AppIcon.vue';
import AppSelect from '../ui/AppSelect.vue';
import LoadState from '../ui/LoadState.vue';
import CostDetails from './CostDetails.vue';
import DayChart from './DayChart.vue';
import FigureTiles from './FigureTiles.vue';
import NothingYet from './NothingYet.vue';
import { OUTCOMES, outcomeDays, outcomeTiles, tasksOf } from './outcomes';
import { useOfPeriod, useUsualPeriod } from './period';
import { chats, totalOf, usedNothing } from './spending';
import TimeDetails from './TimeDetails.vue';

const route = useRoute();
const router = useRouter();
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
const spending = useOfPeriod((given) => call('GET /stats', given), () => days.value);
const nothing = (s: StatsResponse) => usedNothing(totalOf(s)) && !chats(s).length;
const sum = computed(() => {
  const s = spending.data.value?.figures;
  if (!s || nothing(s)) return '';
  return tasksOf(s) ? `${cost(s.total_cost_usd)} for ${plural(tasksOf(s), 'task')}` : cost(s.total_cost_usd);
});

/** An earlier address had a view of its own for the times. */
const detailed = computed(() => ['details', 'time'].includes(String(route.query.view)));
const change = (to: { view?: string } | { days: string }) => router.replace({ query: { ...route.query, ...to } });
</script>

<template>
  <div class="analytics">
    <div class="analytics__head">
      <h2 class="analytics__sum">{{ sum }}</h2>
      <AppSelect :model-value="days" :options="periods" aria-label="Period" @update:model-value="change({ days: String($event) })" />
    </div>
    <LoadState :of="spending" failed="The costs could not be loaded." :is-empty="(s) => nothing(s.figures)">
      <template #empty><NothingYet :all="days === 0" none="No spend in this period." never="Nothing was spent yet. Costs appear here once an agent has run." /></template>
      <template #default="{ value: { figures: value, days: of } }">
        <div class="analytics__figures" :class="{ stale: spending.loading.value }" :aria-busy="spending.loading.value">
          <FigureTiles :tiles="outcomeTiles(value)" />
          <DayChart
            :title="of ? 'Daily cost' : 'Daily cost, last 30 days'" unit="Cost" :format="cost" :days="outcomeDays(value)" :parts="OUTCOMES"
            none="Nothing was spent on these days."
          />
          <section v-if="value.in_vain.length" class="card" aria-label="No result">
            <div class="card-head"><h2 class="analytics__title">No result</h2></div>
            <div class="rows">
              <RouterLink v-for="t in value.in_vain" :key="t.id" class="row clickable analytics__task" :to="taskLink(t.id)">
                <span class="row-title">{{ t.title }}</span>
                <span class="row-end row-help">{{ TASK_STATUS[t.status].label }}<strong class="analytics__cost">{{ cost(t.cost_usd) }}</strong></span>
              </RouterLink>
            </div>
          </section>
          <button type="button" class="btn quiet analytics__more" :aria-expanded="detailed" @click="change({ view: detailed ? undefined : 'details' })">
            <AppIcon :name="detailed ? 'chevron-down' : 'chevron-right'" :size="14" />Details
          </button>
          <template v-if="detailed">
            <CostDetails :of="value" />
            <TimeDetails :days="days" />
          </template>
        </div>
      </template>
    </LoadState>
  </div>
</template>

<style scoped>
.analytics,
.analytics__figures,
.analytics :deep(.figures-page) {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.analytics__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.analytics__sum {
  margin: 0;
  font-size: var(--fs-xl);
  font-weight: var(--fw-medium);
}
.analytics__title {
  margin: 0;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.analytics__task {
  color: inherit;
  text-decoration: none;
}
.analytics__cost {
  min-width: 56px;
  text-align: right;
  font-weight: 400;
  font-variant-numeric: tabular-nums;
  color: var(--ink);
}
.analytics__more {
  align-self: flex-start;
  margin-left: -4px;
}
/* The numbers of the last period stay, fainter, until those of the new one come. */
.stale,
.analytics :deep(.stale) {
  opacity: 0.55;
}
</style>
