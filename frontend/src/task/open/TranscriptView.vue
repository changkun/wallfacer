<script setup lang="ts">
// The work of the agents step by step, or their output as it is.
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { withAuthToken } from '../../api/client';
import type { Task, TaskEvent } from '../../api/types';
import AgentText from '../../files/AgentText.vue';
import { NOT_BEGUN } from '../../steps/events';
import { linesOf } from '../../steps/lines';
import StepList from '../../steps/StepList.vue';
import { wordsOf } from '../../steps/use';
import WorkLine from '../../steps/WorkLine.vue';
import { count, plural } from '../../lib/format';
import { fileLink } from '../../lib/links';
import AppIcon from '../../ui/AppIcon.vue';
import AppSegments from '../../ui/AppSegments.vue';
import LoadingLines from '../../ui/LoadingLines.vue';
import { startOf } from './events';
import { isWorking } from './live';
import OpenSection from './OpenSection.vue';
import { useTranscript, type View } from './transcript';
import WorkEnd from './WorkEnd.vue';
import { inWorkspace } from '../../stores/openWorkspace';

const props = defineProps<{ task: Task; events: TaskEvent[] }>();
const router = useRouter();

const VIEWS = [{ value: 'steps', label: 'Steps' }, { value: 'raw', label: 'Raw output' }] as const;
const view = ref<View>('steps');
const words = ref('');
const output = useTranscript(() => props.task, view);

/** The agents of a task work in copies of the folders. */
const folders = computed(() => Object.values(props.task.worktree_paths ?? {}));
const now = computed(() => {
  if (props.task.status === 'committing') return { what: 'Committing the changes' };
  return output.now.value === NOT_BEGUN ? startOf(props.events) : output.now.value;
});
/** Before the end nobody knows which words of an agent are its answer. */
const rows = computed(() => (isWorking(props.task) && output.answer.value
  ? [...output.rows.value, { kind: 'text', label: 'note', summary: output.answer.value } as const] : output.rows.value));
const matching = computed(() => {
  const asked = words.value.trim().toLowerCase();
  if (!asked) return linesOf(rows.value, { now: isWorking(props.task) ? now.value.row : undefined });
  return linesOf(rows.value, { fold: false }).filter((l) => wordsOf(l.rows[0]).includes(asked));
});
/** How many lines are drawn, and how many more with each press. */
const PORTION = 200;
const portions = ref(1);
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
      <LoadingLines v-if="output.loading.value && !isWorking(task)" />
      <p v-if="empty && !isWorking(task)" class="transcript__quiet">There is no output of this task.</p>

      <template v-if="view === 'raw' && output.raw.value">
        <p v-if="output.shortened.value" class="transcript__quiet">This is the end of the output. The whole of it is in the log.</p>
        <pre class="transcript__raw">{{ output.raw.value }}</pre>
      </template>

      <template v-else-if="view === 'steps' && (output.rows.value.length || output.answer.value)">
        <p v-if="words.trim()" class="transcript__quiet" role="status">{{ matching.length ? `${plural(matching.length, 'step')} of ${count(rows.length)}` : 'No step contains this.' }}</p>
        <button v-if="earlier" type="button" class="btn quiet transcript__earlier" @click="showEarlier">Show {{ plural(Math.min(earlier, PORTION), 'earlier step') }}</button>
        <StepList v-if="shown.length" :lines="shown" :folders="folders" @open="router.push(fileLink($event.path))" />
        <div v-if="output.answer.value && !isWorking(task) && !words.trim()" class="card transcript__answer"><AgentText :text="output.answer.value" /></div>
      </template>
      <WorkLine v-if="isWorking(task) && !output.error.value" :now="now" :folders="folders" />
      <WorkEnd v-else-if="!empty && !output.loading.value && !output.error.value" :task="task" :took="output.took.value" />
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
