<script setup lang="ts">
// What the open workspace spent in the period, and on what.
import { computed } from 'vue';
import { labelOf, TASK_STATUS } from '../lib/labels';
import { cost, count, exactCost, tokens } from '../lib/format';
import { taskLink } from '../lib/links';
import LoadState from '../ui/LoadState.vue';
import type { Spending } from './answers';
import DayChart from './DayChart.vue';
import FigureTable, { type FigureRow } from './FigureTable.vue';
import FigureTiles from './FigureTiles.vue';
import NothingYet from './NothingYet.vue';
import { useOfPeriod } from './period';
import { byFolder, byStatus, byWork, CHAT_COLUMNS, chats, failures, totalOf, USAGE_COLUMNS, usageCells, usedNothing } from './spending';
import Trend from './Trend.vue';

const props = defineProps<{ days: number }>();

const spending = useOfPeriod<Spending>('/api/stats', () => props.days);

const amount = (usd: number) => (usd > 0 && usd < 0.01 ? exactCost(usd) : cost(usd));
const tilesOf = (s: Spending) => [
  { name: 'Cost', value: cost(s.total_cost_usd), exact: exactCost(s.total_cost_usd) },
  { name: 'Input tokens', value: tokens(s.total_input_tokens), exact: count(s.total_input_tokens) },
  { name: 'Output tokens', value: tokens(s.total_output_tokens), exact: count(s.total_output_tokens) },
  { name: 'Cache read', value: tokens(s.total_cache_read_tokens), exact: count(s.total_cache_read_tokens) },
  { name: 'Cache written', value: tokens(s.total_cache_creation_tokens), exact: count(s.total_cache_creation_tokens) },
  { name: 'Tasks', value: count(s.task_count) },
];
const breakdowns = computed(() => {
  const s = spending.data.value?.figures;
  return s ? [
    { title: 'By kind of work', of: 'Work', rows: byWork(s) },
    { title: 'By status of the task', of: 'Status', rows: byStatus(s) },
    { title: 'By folder', of: 'Folder', rows: byFolder(s) },
  ] : [];
});
const costly = (s: Spending): FigureRow[] => s.top_tasks.filter((t) => t.cost_usd > 0).map((t) => ({
  key: t.id, name: t.title, about: t.title, to: taskLink(t.id), cells: [labelOf(STATUS_NAMES, t.status), exactCost(t.cost_usd)],
}));
const STATUS_NAMES = Object.fromEntries(Object.entries(TASK_STATUS).map(([key, s]) => [key, s.label]));
const toneOf = (label: string) => Object.values(TASK_STATUS).find((s) => s.label === label)?.tone ?? 'neutral';
const nothing = (s: Spending) => usedNothing(totalOf(s)) && !chats(s).length;
</script>

<template>
  <LoadState :of="spending" failed="The costs could not be loaded." :is-empty="(s) => nothing(s.figures)">
    <template #empty><NothingYet :all="days === 0" none="No spend in this period." never="Nothing was spent yet. Costs appear here once an agent has run." /></template>
    <template #default="{ value: { figures: value, days: of } }">
      <div class="figures-page" :class="{ stale: spending.loading.value }" :aria-busy="spending.loading.value">
        <FigureTiles :tiles="tilesOf(value)" />
        <DayChart
          :title="of ? 'Cost per day' : 'Cost per day, last 30 days'" unit="Cost" :format="amount"
          :days="value.daily_usage.map((d) => ({ date: d.date, value: d.cost_usd }))" none="Nothing was spent on these days."
        />
        <FigureTable
          v-for="b in breakdowns" :key="b.title" :title="b.title" :of="b.of" note="Tokens and cost" :columns="USAGE_COLUMNS" :rows="b.rows"
          :total="usageCells(totalOf(value))"
        />
        <FigureTable v-if="costly(value).length" title="Most expensive tasks" of="Task" :columns="['Status', 'Cost']" :rows="costly(value)">
          <template #cell="{ row, column }">
            <span v-if="column === 0" class="pill" :class="`pill-${toneOf(row.cells[0])}`">{{ row.cells[0] }}</span>
            <template v-else>{{ row.cells[column] }}</template>
          </template>
        </FigureTable>
        <FigureTable
          v-if="failures(value).length" title="Why tasks failed" note="Also tasks that worked when they were tried again" of="Reason"
          :columns="['Tasks', 'Cost']" :rows="failures(value)"
        />
        <FigureTable
          v-if="chats(value).length" title="Chats" note="Of all workspaces" of="Workspace" :columns="CHAT_COLUMNS" :rows="chats(value)"
        >
          <template #cell="{ row, column }">
            <Trend v-if="CHAT_COLUMNS[column] === 'Trend'" :costs="row.costs" />
            <template v-else>{{ row.cells[column] }}</template>
          </template>
        </FigureTable>
      </div>
    </template>
  </LoadState>
</template>
