<script setup lang="ts">
// How long tasks took in the period, and where the time went.
import type { PhaseStats, SpanStatsResponse } from '../api/types.gen';
import { count, duration, percent } from '../lib/format';
import { call } from '../stores/call';
import LoadState from '../ui/LoadState.vue';
import DayChart from './DayChart.vue';
import FigureTable, { type FigureRow } from './FigureTable.vue';
import FigureTiles from './FigureTiles.vue';
import NothingYet from './NothingYet.vue';
import { useOfPeriod } from './period';

const props = defineProps<{ days: number }>();

const times = useOfPeriod((given) => call('GET /debug/spans', given), () => props.days);

// In the order in which a task goes through them.
const STEPS: Record<string, { name: string; about: string }> = {
  worktree_setup: { name: 'Set up', about: 'Makes a working copy of the folder for the task.' },
  board_context: { name: 'Gather context', about: 'Writes down for the agent what the other tasks do.' },
  container_run: { name: 'Run of the agent', about: 'From the start of its program to its end.' },
  agent_turn: { name: 'Turn of the agent', about: 'From a prompt to the point where the agent stops.' },
  feedback_waiting: { name: 'Wait for you', about: 'From the end of a turn to your answer.' },
  commit: { name: 'Commit', about: 'Commits the changes, brings them up to date and pushes them.' },
  worktree_cleanup: { name: 'Clean up', about: 'Removes the working copy.' },
};
const COLUMNS = ['Times', 'Shortest', 'Median', 'Average', '95%', '99%', 'Longest'] as const;
const cellsOf = (p: PhaseStats) => [
  count(p.count), ...[p.min_ms, p.p50_ms, p.count ? p.sum_ms / p.count : 0, p.p95_ms, p.p99_ms, p.max_ms].map(duration),
];

function stepsOf(t: SpanStatsResponse): FigureRow[] {
  const order = Object.keys(STEPS);
  const place = (key: string) => (order.includes(key) ? order.indexOf(key) : order.length);
  return Object.entries(t.phases)
    .sort(([a], [b]) => place(a) - place(b))
    .map(([key, p]) => ({ key, name: STEPS[key]?.name ?? 'Another step', about: STEPS[key]?.about, cells: cellsOf(p) }));
}

const took = (seconds: number) => (seconds > 0 ? duration(seconds * 1000) : 'Not known');
function tilesOf({ throughput: t }: SpanStatsResponse) {
  const ended = t.total_completed + t.total_failed;
  return [
    { name: 'Done', value: count(t.total_completed) },
    { name: 'Failed', value: count(t.total_failed) },
    { name: 'Done of all ended', value: ended ? percent(t.success_rate_pct / 100) : 'None ended' },
    { name: 'Median time', value: took(t.median_execution_s) },
    { name: 'Average time', value: took(t.avg_execution_s) },
    { name: '95% within', value: took(t.p95_execution_s) },
  ];
}
const nothing = (t: SpanStatsResponse) => !Object.keys(t.phases).length && !t.throughput.total_completed && !t.throughput.total_failed;
</script>

<template>
  <LoadState :of="times" failed="The times could not be loaded." :is-empty="(t) => nothing(t.figures)">
    <template #empty><NothingYet :all="days === 0" none="No task ran in this period." never="No task ran yet. Times appear here once one has." /></template>
    <template #default="{ value: { figures: value, days: of } }">
      <div class="figures-page" :class="{ stale: times.loading.value }" :aria-busy="times.loading.value">
        <FigureTiles :tiles="tilesOf(value)" />
        <DayChart
          :title="of ? 'Tasks done per day' : 'Tasks done per day, last 30 days'" unit="Tasks" :format="count" whole
          :days="value.throughput.daily_completions.map((d) => ({ date: d.date, value: d.count }))" none="No task was done on these days."
        />
        <FigureTable
          v-if="stepsOf(value).length" title="Steps of a task" note="95%: of 100 times, 95 took no longer than this" of="Step"
          :columns="COLUMNS" :rows="stepsOf(value)"
        />
      </div>
    </template>
  </LoadState>
</template>
