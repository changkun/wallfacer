<script setup lang="ts">
// How long tasks took in a period, and where the time went. It is asked for when it is shown.
import type { PhaseStats, SpanStatsResponse } from '../api/types.gen';
import { t } from '../i18n';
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
  worktree_setup: { name: t('Setup', { as: 'step' }), about: t('Creates the working copy') },
  hook: { name: t('Hook'), about: t('Runs a command of the workspace') },
  board_context: { name: t('Context'), about: t('Collects the status of other tasks') },
  container_run: { name: t('Process'), about: t('From start to exit') },
  agent_turn: { name: t('Turn'), about: t('From message to answer') },
  feedback_waiting: { name: t('Waiting'), about: t('From the end of a turn to your reply') },
  commit: { name: t('Commit'), about: t('Commits, rebases and pushes the changes') },
  worktree_cleanup: { name: t('Cleanup'), about: t('Removes the working copy') },
};
const COLUMNS = [t('Count'), t('Shortest'), t('Median'), t('Average'), '95%', '99%', t('Longest')];
const cellsOf = (p: PhaseStats) => [
  count(p.count), ...[p.min_ms, p.p50_ms, p.count ? p.sum_ms / p.count : 0, p.p95_ms, p.p99_ms, p.max_ms].map(duration),
];

function stepsOf({ phases }: SpanStatsResponse): FigureRow[] {
  const order = Object.keys(STEPS);
  const place = (key: string) => (order.includes(key) ? order.indexOf(key) : order.length);
  return Object.entries(phases)
    .sort(([a], [b]) => place(a) - place(b))
    .map(([key, p]) => ({ key, name: STEPS[key]?.name ?? t('Other'), about: STEPS[key]?.about, cells: cellsOf(p) }));
}

const took = (seconds: number) => (seconds > 0 ? duration(seconds * 1000) : '–');
function tilesOf({ throughput: all }: SpanStatsResponse) {
  const ended = all.total_completed + all.total_failed;
  return [
    { name: t('Done'), value: count(all.total_completed) },
    { name: t('Failed'), value: count(all.total_failed) },
    { name: t('Success'), value: ended ? percent(all.success_rate_pct / 100) : '–' },
    { name: t('Median'), value: took(all.median_execution_s) },
    { name: t('Average'), value: took(all.avg_execution_s) },
    { name: t('95th percentile'), value: took(all.p95_execution_s) },
  ];
}
const nothing = ({ phases, throughput: all }: SpanStatsResponse) => !Object.keys(phases).length && !all.total_completed && !all.total_failed;
</script>

<template>
  <LoadState :of="times" failed="The times could not be loaded." :is-empty="(all) => nothing(all.figures)">
    <template #empty><NothingYet :all="days === 0" none="No task ran in this period." never="No task ran yet. Times appear here once one has." /></template>
    <template #default="{ value: { figures: value, days: of } }">
      <div class="figures-page" :class="{ stale: times.loading.value }" :aria-busy="times.loading.value">
        <FigureTiles :tiles="tilesOf(value)" />
        <DayChart
          :title="of ? t('Tasks done') : t('Tasks done, last 30 days')" unit="Tasks" :format="count" whole
          :days="value.throughput.daily_completions.map((d) => ({ date: d.date, value: d.count }))" none="No tasks done on these days."
        />
        <FigureTable
          v-if="stepsOf(value).length" title="Steps" of="Step"
          :columns="COLUMNS" :rows="stepsOf(value)"
        />
      </div>
    </template>
  </LoadState>
</template>
