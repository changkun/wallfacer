<script setup lang="ts">
// The work of the agents step by step, or their output as it is.
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import { withAuthToken } from '../../api/client';
import type { Task } from '../../api/types';
import type { ActivityKind, ActivityRow } from '../../harness/claudeOutput';
import { count, plural } from '../../lib/format';
import AppIcon from '../../ui/AppIcon.vue';
import type { IconName } from '../../ui/icons';
import MarkdownText from '../../ui/MarkdownText.vue';
import { isWorking } from './live';
import OpenSection from './OpenSection.vue';
import { useTranscript, type View } from './transcript';

const props = defineProps<{ task: Task }>();

const view = ref<View>('steps');
const words = ref('');
const output = useTranscript(() => props.task, view);

const ICON: Record<ActivityKind, IconName> = {
  tool: 'terminal', tool_result: 'alert', thinking: 'think', system: 'alert', text: 'chat', turn: 'user',
};
const MOST = 200;
const all = ref(false);
const matching = computed(() => {
  const asked = words.value.trim().toLowerCase();
  if (!asked) return output.rows.value;
  return output.rows.value.filter((r) => [r.label, r.summary, r.preview, r.detail].some((t) => t?.toLowerCase().includes(asked)));
});
const shown = computed(() => (all.value ? matching.value : matching.value.slice(-MOST)));
const earlier = computed(() => matching.value.length - shown.value.length);
const empty = computed(() => !output.loading.value && !output.error.value && (view.value === 'raw'
  ? !output.raw.value : !output.rows.value.length && !output.answer.value));
const isProblem = (row: ActivityRow) => row.label === 'error';

// Someone who reads the end of it goes on reading the end of it; someone who
// has gone back to an earlier step stays there.
const host = ref<HTMLElement | null>(null);
function scroller(): HTMLElement | null {
  let at = host.value?.parentElement ?? null;
  while (at && !/(auto|scroll)/.test(getComputedStyle(at).overflowY)) at = at.parentElement;
  return at;
}
const atEnd = (el: HTMLElement) => el.scrollHeight - el.scrollTop - el.clientHeight < 60;
let first = true;
watch([output.rows, output.answer, output.raw], async () => {
  const el = scroller();
  if (!el || !isWorking(props.task) || !(first || atEnd(el))) return;
  first = false;
  await nextTick();
  el.scrollTop = el.scrollHeight;
}, { flush: 'pre' });
onMounted(() => { first = isWorking(props.task); });
</script>

<template>
  <div ref="host">
    <OpenSection title="Steps">
      <template #tools>
        <input v-if="view === 'steps' && output.rows.value.length > 5" v-model="words" type="search" class="field transcript__filter" placeholder="Filter the steps" aria-label="Filter the steps">
        <div class="seg" role="group" aria-label="How the output is shown">
          <button type="button" class="seg-btn" :class="{ on: view === 'steps' }" :aria-pressed="view === 'steps'" @click="view = 'steps'">Steps</button>
          <button type="button" class="seg-btn" :class="{ on: view === 'raw' }" :aria-pressed="view === 'raw'" @click="view = 'raw'">Raw output</button>
        </div>
        <a class="btn sm ghost" :href="withAuthToken(`/api/tasks/${task.id}/logs`)" :download="`task-${task.id.slice(0, 8)}.log`" title="Save the whole output as a file"><AppIcon name="download" :size="12" /> Log</a>
      </template>

      <div v-if="output.error.value" class="transcript__error" role="alert">
        <AppIcon name="alert" /> <span>The output could not be read. {{ output.error.value }}</span>
        <button type="button" class="btn sm ghost" @click="output.reload()">Try again</button>
      </div>
      <p v-if="output.cut.value" class="transcript__quiet">Some output was too long to keep, so steps are missing.</p>
      <p v-if="output.loading.value" class="transcript__quiet" role="status"><AppIcon name="spinner" :size="12" /> Loading…</p>
      <p v-if="empty" class="transcript__quiet">{{ isWorking(task) ? 'The agent has not said anything yet.' : 'There is no output of this task.' }}</p>

      <template v-if="view === 'raw' && output.raw.value">
        <p v-if="output.shortened.value" class="transcript__quiet">This is the end of the output. The whole of it is in the log.</p>
        <pre class="transcript__raw">{{ output.raw.value }}</pre>
      </template>

      <template v-else-if="view === 'steps' && (output.rows.value.length || output.answer.value)">
        <p v-if="words.trim()" class="transcript__quiet" role="status">{{ matching.length ? `${plural(matching.length, 'step')} of ${count(output.rows.value.length)}` : 'No step contains this.' }}</p>
        <button v-if="earlier" type="button" class="btn sm ghost transcript__earlier" @click="all = true">Show {{ plural(earlier, 'earlier step') }}</button>
        <ol v-if="shown.length" class="transcript">
          <li v-for="(row, i) in shown" :key="earlier + i" :class="[`is-${row.kind}`, { 'is-problem': isProblem(row) }]">
            <template v-if="row.kind === 'turn'">{{ row.label }}</template>
            <template v-else-if="row.kind === 'text'"><AppIcon :name="ICON.text" :size="13" /><MarkdownText class="transcript__said" :text="row.summary ?? ''" /></template>
            <component :is="row.detail ? 'details' : 'div'" v-else class="transcript__step" :open="row.detail && row.defaultOpen ? true : undefined">
              <component :is="row.detail ? 'summary' : 'div'" class="transcript__line">
                <AppIcon :name="ICON[row.kind]" :size="13" />
                <span class="transcript__label">{{ isProblem(row) ? 'Problem' : row.label }}</span>
                <span class="transcript__what">{{ row.summary }}</span>
                <code v-if="row.preview">{{ row.preview }}</code>
                <AppIcon v-if="row.detail" class="transcript__more" name="chevron-right" :size="12" />
              </component>
              <pre v-if="row.detail">{{ row.detail }}</pre>
            </component>
          </li>
        </ol>
        <div v-if="output.answer.value && !words.trim()" class="card transcript__answer"><MarkdownText :text="output.answer.value" /></div>
      </template>
      <p v-if="isWorking(task) && !output.error.value && !empty && !output.loading.value" class="transcript__quiet" role="status"><AppIcon name="spinner" :size="12" /> The agent is at work…</p>
    </OpenSection>
  </div>
</template>

<style scoped>
.transcript,
.transcript__quiet {
  margin: 0;
}
.transcript__filter {
  width: 170px;
  height: 26px;
  font-size: 12px;
}
.transcript__quiet {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--ink-3);
}
.transcript__error {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 14px;
  border-radius: var(--r-lg);
  background: var(--tint-red);
}
.transcript__error > svg {
  color: var(--err-ink);
}
.transcript__error > span {
  flex: 1;
}
.transcript__earlier {
  align-self: center;
}
.transcript {
  padding: 0;
  list-style: none;
  font-size: 12.5px;
}
.transcript > li {
  display: flex;
  gap: 8px;
  padding: 3px 0;
}
.transcript > li > svg,
.transcript__line > svg {
  flex: none;
  margin-top: 3px;
  color: var(--ink-4);
}
.transcript > .is-turn {
  align-items: center;
  gap: 10px;
  padding: 12px 0 6px;
  font-size: 12px;
  font-weight: 600;
  color: var(--ink-3);
}
.transcript > .is-turn::after {
  content: "";
  flex: 1;
  border-top: 1px solid var(--rule);
}
.transcript__said {
  flex: 1;
  font-size: var(--fs-base);
  line-height: 1.5;
  color: var(--ink-2);
}
.transcript__step {
  flex: 1;
  min-width: 0;
}
.transcript__line {
  display: flex;
  gap: 8px;
  line-height: 1.55;
  list-style: none;
}
.transcript__line::-webkit-details-marker {
  display: none;
}
summary.transcript__line {
  cursor: pointer;
}
summary.transcript__line:hover .transcript__what {
  color: var(--ink);
}
.transcript__label {
  flex: none;
  font-weight: 600;
  color: var(--ink-2);
}
.transcript__what,
.transcript__line > code {
  min-width: 0;
  overflow: hidden;
  color: var(--ink-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.transcript__what {
  flex: 0 1 auto;
}
.transcript__line > code {
  flex: 1 1 0;
  font: 11px / 1.8 var(--font-mono);
  color: var(--ink-3);
}
.transcript__line > .transcript__more {
  margin-left: auto;
  transition: rotate var(--dur-hover);
}
[open] > .transcript__line > .transcript__more {
  rotate: 90deg;
}
.is-problem .transcript__label,
.is-problem svg {
  color: var(--err-ink);
}
.transcript__step > pre,
.transcript__raw {
  max-height: 420px;
  margin: 4px 0 6px;
  padding: 8px 12px;
  overflow: auto;
  border-radius: var(--r-md);
  background: var(--bg-sunk);
  font: 11.5px / 1.55 var(--font-mono);
  color: var(--ink-2);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.transcript__raw {
  max-height: none;
  margin: 0;
}
.transcript__answer {
  padding: 12px 16px;
}
</style>
