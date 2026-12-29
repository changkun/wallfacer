<script setup lang="ts">
// The tokens that were spent in a period, and by what: the kind of work, the folder, the chats.
import { computed } from 'vue';
import type { StatsResponse } from '../api/types.gen';
import { labelOf, TASK_STATUS } from '../lib/labels';
import { cost, count, tokens } from '../lib/format';
import { taskLink } from '../lib/links';
import FigureTable, { type FigureRow } from './FigureTable.vue';
import FigureTiles from './FigureTiles.vue';
import { byFolder, byStatus, byWork, CHAT_COLUMNS, chats, failures, totalOf, USAGE_COLUMNS, usageCells } from './spending';
import Trend from './Trend.vue';

const props = defineProps<{ of: StatsResponse }>();

const tilesOf = (s: StatsResponse) => [
  { name: 'Input', value: tokens(s.total_input_tokens), exact: `${count(s.total_input_tokens)} tokens` },
  { name: 'Output', value: tokens(s.total_output_tokens), exact: `${count(s.total_output_tokens)} tokens` },
  { name: 'Cache read', value: tokens(s.total_cache_read_tokens), exact: `${count(s.total_cache_read_tokens)} tokens` },
  { name: 'Cache written', value: tokens(s.total_cache_creation_tokens), exact: `${count(s.total_cache_creation_tokens)} tokens` },
];
const breakdowns = computed(() => [
  { title: 'By activity', of: 'Activity', rows: byWork(props.of) },
  { title: 'By status', of: 'Status', rows: byStatus(props.of) },
  { title: 'By folder', of: 'Folder', rows: byFolder(props.of) },
]);
const costly = (s: StatsResponse): FigureRow[] => s.top_tasks.filter((t) => t.cost_usd > 0).map((t) => ({
  key: t.id, name: t.title, about: t.title, to: taskLink(t.id), cells: [labelOf(STATUS_NAMES, t.status), cost(t.cost_usd)],
}));
const STATUS_NAMES = Object.fromEntries(Object.entries(TASK_STATUS).map(([key, s]) => [key, s.label]));
const toneOf = (label: string) => Object.values(TASK_STATUS).find((s) => s.label === label)?.tone ?? 'neutral';
</script>

<template>
  <FigureTiles :tiles="tilesOf(of)" />
  <FigureTable
    v-for="b in breakdowns" :key="b.title" :title="b.title" :of="b.of" :columns="USAGE_COLUMNS" :rows="b.rows"
    :total="usageCells(totalOf(of))"
  />
  <FigureTable v-if="costly(of).length" title="Top tasks" of="Task" :columns="['Status', 'Cost']" :rows="costly(of)">
    <template #cell="{ row, column }">
      <span v-if="column === 0" class="state" :class="`state-${toneOf(row.cells[0])}`">{{ row.cells[0] }}</span>
      <template v-else>{{ row.cells[column] }}</template>
    </template>
  </FigureTable>
  <FigureTable
    v-if="failures(of).length" title="Failures" note="Includes retried tasks" of="Reason"
    :columns="['Tasks', 'Cost']" :rows="failures(of)"
  />
  <FigureTable
    v-if="chats(of).length" title="Chats" note="All workspaces" of="Workspace" :columns="CHAT_COLUMNS" :rows="chats(of)"
  >
    <template #cell="{ row, column }">
      <Trend v-if="CHAT_COLUMNS[column] === 'Trend'" :costs="row.costs" />
      <template v-else>{{ row.cells[column] }}</template>
    </template>
  </FigureTable>
</template>
