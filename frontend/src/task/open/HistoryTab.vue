<script setup lang="ts">
// Everything that has happened to the task, the latest first, and what earlier
// attempts and prompts were.
import { computed, ref } from 'vue';
import { RouterLink } from 'vue-router';
import type { Task, TaskEvent } from '../../api/types';
import { filesOf } from '../../attachments/files';
import { inputTokens } from '../notes';
import { cost, count, date, dateTime, plural, time, tokens } from '../../lib/format';
import { ACTIVITY, FAILURE, TASK_STATUS, labelOf } from '../../lib/labels';
import { taskLink } from '../../lib/links';
import { useNow } from '../../lib/useNow';
import FileList from '../../ui/FileList.vue';
import MarkdownText from '../../ui/MarkdownText.vue';
import { entriesOf, type Entry } from './events';
import OpenSection from './OpenSection.vue';

const props = defineProps<{ task: Task; events: TaskEvent[] }>();
const now = useNow();

const MOST = 100;
const all = ref(false);
const entries = computed(() => entriesOf(props.events));
const shown = computed(() => (all.value ? entries.value : entries.value.slice(0, MOST)));
const days = computed(() => {
  const list: { day: string; entries: Entry[] }[] = [];
  for (const e of shown.value) {
    const day = date(e.at, now.value);
    if (list.at(-1)?.day !== day) list.push({ day, entries: [] });
    list.at(-1)!.entries.push(e);
  }
  return list;
});
const attempts = computed(() => [...props.task.retry_history ?? []].map((a, i) => ({ ...a, n: i + 1 })).reverse());
const prompts = computed(() => [...props.task.prompt_history ?? []].reverse());
const usage = computed(() => Object.entries(props.task.usage_breakdown ?? {}).map(([activity, u]) => ({
  name: labelOf(ACTIVITY, activity, 'Another agent'), cost: u.cost_usd, output: u.output_tokens, cached: u.cache_read_input_tokens,
  input: inputTokens(u),
})).sort((a, b) => b.cost - a.cost));
</script>

<template>
  <div class="history-all">
    <p v-if="!entries.length" class="history__quiet">Nothing has happened yet.</p>
    <ol v-for="d in days" :key="d.day" class="history" :aria-label="d.day">
      <li class="history__day" aria-hidden="true">{{ d.day }}</li>
      <li v-for="e in d.entries" :key="e.id" :data-tone="e.tone">
        <time :datetime="e.at">{{ time(e.at, true) }}</time>
        <div>
          <span>{{ e.task ? `${e.text} ` : e.text }}<RouterLink v-if="e.task" class="link" :to="taskLink(e.task.id)">{{ e.task.name }}</RouterLink></span>
          <details v-if="e.body && e.body.length > 280"><summary>{{ e.body.slice(0, 160).trim() }}…</summary><MarkdownText :text="e.body" /></details>
          <MarkdownText v-else-if="e.body" :text="e.body" />
          <FileList v-if="e.files" class="history__files" label="Files that came with the message" :files="filesOf(`/tasks/${task.id}`, e.files)" />
        </div>
      </li>
    </ol>
    <button v-if="shown.length < entries.length" type="button" class="btn quiet history__more" @click="all = true">Show {{ plural(entries.length - shown.length, 'earlier entry', 'earlier entries') }}</button>
  </div>

  <OpenSection v-if="attempts.length" title="Earlier attempts">
    <div class="card">
      <details v-for="a in attempts" :key="a.n" class="history__part">
        <summary>
          <strong>Attempt {{ a.n }}</strong>
          <span>{{ a.status === 'failed' ? `Failed: ${labelOf(FAILURE, a.failure_category, FAILURE.unknown) || FAILURE.unknown}` : TASK_STATUS[a.status]?.label }}</span>
          <span class="history__quiet">{{ [plural(a.turns, 'turn'), cost(a.cost_usd), dateTime(a.retired_at, now)].filter(Boolean).join(' · ') }}</span>
        </summary>
        <div><MarkdownText :text="a.result || 'It gave no answer.'" /></div>
      </details>
    </div>
  </OpenSection>

  <OpenSection v-if="prompts.length" title="Earlier prompts">
    <div class="card">
      <details v-for="(p, i) in prompts" :key="i" class="history__part">
        <summary><strong>Version {{ prompts.length - i }}</strong><span class="history__first">{{ p.trim().split('\n')[0] }}</span></summary>
        <div><MarkdownText :text="p" /></div>
      </details>
    </div>
  </OpenSection>

  <OpenSection v-if="usage.length" title="What it was spent on">
    <div class="card history__usage">
      <table>
        <thead><tr><th>Work</th><th>Tokens in</th><th>from the cache</th><th>Tokens out</th><th>Cost</th></tr></thead>
        <tbody>
          <tr v-for="u in usage" :key="u.name"><td>{{ u.name }}</td><td :title="count(u.input)">{{ tokens(u.input) }}</td><td :title="count(u.cached)">{{ tokens(u.cached) }}</td><td :title="count(u.output)">{{ tokens(u.output) }}</td><td>{{ cost(u.cost) }}</td></tr>
        </tbody>
      </table>
    </div>
  </OpenSection>
</template>

<style scoped>
.history-all {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.history {
  margin: 0;
  padding: 0;
  list-style: none;
}
.history > li {
  display: grid;
  grid-template-columns: 84px 1fr;
  gap: 4px 14px;
  padding: 6px 0;
}
.history > li + li {
  border-top: 1px solid var(--rule);
}
.history > .history__day {
  display: block;
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-3);
}
.history time {
  font-size: var(--fs-sm);
  line-height: 1.6;
  color: var(--ink-3);
  font-variant-numeric: tabular-nums;
}
.history > [data-tone="err"] > div > span { color: var(--err-ink); }
.history > [data-tone="ok"] > div > span { color: var(--ok-ink); }
.history > li > div {
  min-width: 0;
}
.history :deep(.prose-content) {
  margin-top: 4px;
  font-size: var(--fs-base);
  color: var(--ink-2);
}
.history summary {
  color: var(--ink-3);
  cursor: pointer;
}
.history__files {
  margin-top: 4px;
}
.history__more {
  align-self: center;
}
.history__quiet {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.history__part + .history__part {
  border-top: 1px solid var(--rule);
}
.history__part > summary {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 2px 10px;
  padding: 9px 14px;
  list-style: none;
  cursor: pointer;
}
.history__part > summary::-webkit-details-marker {
  display: none;
}
.history__part > summary > .history__quiet {
  margin-left: auto;
}
.history__part > div {
  padding: 4px 16px 14px;
}
.history__first {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  color: var(--ink-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.history__usage {
  overflow-x: auto;
}
table {
  width: 100%;
  border-collapse: collapse;
  font-variant-numeric: tabular-nums;
}
th {
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-3);
}
th,
td {
  padding: 7px 14px;
  text-align: right;
  white-space: nowrap;
}
th:first-child,
td:first-child {
  text-align: left;
}
td {
  border-top: 1px solid var(--rule);
}
@media (max-width: 720px) {
  .history > li {
    grid-template-columns: 1fr;
    gap: 0;
  }
}
</style>
