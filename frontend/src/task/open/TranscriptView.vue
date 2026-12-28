<script setup lang="ts">
// The work of the agents step by step, or their output as it is.
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import { withAuthToken } from '../../api/client';
import type { Task } from '../../api/types';
import StepList from '../../steps/StepList.vue';
import { count, plural } from '../../lib/format';
import AppIcon from '../../ui/AppIcon.vue';
import AppSegments from '../../ui/AppSegments.vue';
import LoadingLines from '../../ui/LoadingLines.vue';
import MarkdownText from '../../ui/MarkdownText.vue';
import { isWorking } from './live';
import OpenSection from './OpenSection.vue';
import { useTranscript, type View } from './transcript';
import { inWorkspace } from '../../stores/openWorkspace';

const props = defineProps<{ task: Task }>();

const VIEWS = [{ value: 'steps', label: 'Steps' }, { value: 'raw', label: 'Raw output' }] as const;
const view = ref<View>('steps');
const words = ref('');
const output = useTranscript(() => props.task, view);

/** The agents of a task work in copies of the folders. */
const folders = computed(() => Object.values(props.task.worktree_paths ?? {}));
/** How many steps are drawn, and how many more with each press. */
const PORTION = 200;
const portions = ref(1);
const matching = computed(() => {
  const asked = words.value.trim().toLowerCase();
  if (!asked) return output.rows.value;
  return output.rows.value.filter((r) => [r.label, r.summary, r.preview, r.detail].some((t) => t?.toLowerCase().includes(asked)));
});
const shown = computed(() => matching.value.slice(-portions.value * PORTION));
const earlier = computed(() => matching.value.length - shown.value.length);
const empty = computed(() => !output.loading.value && !output.error.value && (view.value === 'raw'
  ? !output.raw.value : !output.rows.value.length && !output.answer.value));

// Someone who reads the end of it goes on reading the end of it; someone who
// has gone back to an earlier step stays there.
const host = ref<HTMLElement | null>(null);
function scroller(): HTMLElement | null {
  let at = host.value?.parentElement ?? null;
  while (at && !/(auto|scroll)/.test(getComputedStyle(at).overflowY)) at = at.parentElement;
  return at;
}
/** What is on the screen stays there when earlier steps come above it. */
async function showEarlier() {
  const el = scroller();
  const below = el ? el.scrollHeight - el.scrollTop : 0;
  portions.value++;
  await nextTick();
  if (el) el.scrollTop = el.scrollHeight - below;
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
        <AppSegments v-model="view" label="How the output is shown" :options="VIEWS" />
        <a class="btn quiet" :href="withAuthToken(inWorkspace(`/tasks/${task.id}/logs`))" :download="`task-${task.id.slice(0, 8)}.log`" title="Save the whole output as a file"><AppIcon name="download" :size="12" /> Log</a>
      </template>

      <div v-if="output.error.value" class="transcript__error" role="alert">
        <AppIcon name="alert" /> <span>The output could not be read. {{ output.error.value }}</span>
        <button type="button" class="btn quiet" @click="output.reload()">Try again</button>
      </div>
      <p v-if="output.cut.value" class="transcript__quiet">Some output was too long to keep, so steps are missing.</p>
      <LoadingLines v-if="output.loading.value" />
      <p v-if="empty" class="transcript__quiet">{{ isWorking(task) ? 'The agent has not said anything yet.' : 'There is no output of this task.' }}</p>

      <template v-if="view === 'raw' && output.raw.value">
        <p v-if="output.shortened.value" class="transcript__quiet">This is the end of the output. The whole of it is in the log.</p>
        <pre class="transcript__raw">{{ output.raw.value }}</pre>
      </template>

      <template v-else-if="view === 'steps' && (output.rows.value.length || output.answer.value)">
        <p v-if="words.trim()" class="transcript__quiet" role="status">{{ matching.length ? `${plural(matching.length, 'step')} of ${count(output.rows.value.length)}` : 'No step contains this.' }}</p>
        <button v-if="earlier" type="button" class="btn quiet transcript__earlier" @click="showEarlier">Show {{ plural(Math.min(earlier, PORTION), 'earlier step') }}</button>
        <StepList v-if="shown.length" class="transcript" :rows="shown" :before="earlier" :folders="folders" />
        <div v-if="output.answer.value && !words.trim()" class="card transcript__answer"><MarkdownText :text="output.answer.value" /></div>
      </template>
      <p v-if="isWorking(task) && !output.error.value && !empty && !output.loading.value" class="transcript__quiet" role="status"><AppIcon name="spinner" :size="12" /> The agent is at work…</p>
    </OpenSection>
  </div>
</template>

<style scoped>
.transcript__quiet {
  margin: 0;
}
.transcript__filter {
  width: 170px;
  height: 26px;
  font-size: var(--fs-sm);
}
.transcript__quiet {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: var(--fs-sm);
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
.transcript :deep(.steps__said) {
  font-size: var(--fs-base);
}
.transcript__raw {
  margin: 0;
  padding: 8px 12px;
  border-radius: var(--r-sm);
  background: var(--bg-sunk);
  font: 11.5px / 1.55 var(--font-mono);
  letter-spacing: 0;
  color: var(--ink-2);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.transcript__answer {
  padding: 12px 16px;
}
</style>
