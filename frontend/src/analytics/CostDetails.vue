<script setup lang="ts">
// The tokens that were spent in a period, and by what: the kind of work, the folder, the chats.
import { computed } from 'vue';
import type { StatsResponse } from '../api/types.gen';
import { t, tn } from '../i18n';
import { labelOf, TASK_STATUS } from '../lib/labels';
import { cost, tokens } from '../lib/format';
import { taskLink } from '../lib/links';
import FigureTable, { type FigureRow } from './FigureTable.vue';
import FigureTiles from './FigureTiles.vue';
import { byFolder, byStatus, byWork, CHAT_COLUMNS, chats, failures, totalOf, USAGE_COLUMNS, usageCells } from './spending';
import Trend from './Trend.vue';

const props = defineProps<{ of: StatsResponse }>();

const exact = (n: number) => tn(n, '{0} token', '{0} tokens');
const tilesOf = (s: StatsResponse) => [
  { name: t('Input'), value: tokens(s.total_input_tokens), exact: exact(s.total_input_tokens) },
  { name: t('Output', { as: 'tokens' }), value: tokens(s.total_output_tokens), exact: exact(s.total_output_tokens) },
  { name: t('Cache read'), value: tokens(s.total_cache_read_tokens), exact: exact(s.total_cache_read_tokens) },
  { name: t('Cache written'), value: tokens(s.total_cache_creation_tokens), exact: exact(s.total_cache_creation_tokens) },
];
const breakdowns = computed(() => [
  { title: t('By activity'), of: t('Activity'), rows: byWork(props.of) },
  { title: t('By status'), of: t('Status'), rows: byStatus(props.of) },
  { title: t('By folder'), of: t('Folder'), rows: byFolder(props.of) },
]);
const costly = (s: StatsResponse): FigureRow[] => s.top_tasks.filter((task) => task.cost_usd > 0).map((task) => ({
  key: task.id, name: task.title, about: task.title, to: taskLink(task.id), cells: [labelOf(STATUS_NAMES, task.status), cost(task.cost_usd)],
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
  <FigureTable v-if="costly(of).length" title="Top tasks" of="Task" :columns="[t('Status'), t('Cost')]" :rows="costly(of)">
    <template #cell="{ row, column }">
      <span v-if="column === 0" class="state" :class="`state-${toneOf(row.cells[0])}`">{{ row.cells[0] }}</span>
      <template v-else>{{ row.cells[column] }}</template>
    </template>
  </FigureTable>
  <FigureTable
    v-if="failures(of).length" title="Failures" note="Includes retried tasks" of="Reason"
    :columns="[t('Tasks'), t('Cost')]" :rows="failures(of)"
  />
  <FigureTable
    v-if="chats(of).length" title="Chats" note="All workspaces" of="Workspace" :columns="CHAT_COLUMNS" :rows="chats(of)"
  >
    <template #cell="{ row, column }">
      <Trend v-if="column === CHAT_COLUMNS.length - 1" :costs="row.costs" />
      <template v-else>{{ row.cells[column] }}</template>
    </template>
  </FigureTable>
</template>
