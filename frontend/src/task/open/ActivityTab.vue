<script setup lang="ts">
// The one story of the task, with what its agents did step by step; or the same as a timeline, or
// as they have printed it.
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { aloneIn } from '../../agents/definitions';
import { withAuthToken } from '../../api/client';
import type { SpanResult, TaskEvent, TaskRecord, TurnUsageRecord } from '../../api/types';
import { count, plural } from '../../lib/format';
import { fileLink } from '../../lib/links';
import { inWorkspace } from '../../stores/openWorkspace';
import { NOT_BEGUN } from '../../steps/events';
import { linesOf } from '../../steps/lines';
import StepList from '../../steps/StepList.vue';
import { wordsOf } from '../../steps/use';
import WorkLine from '../../steps/WorkLine.vue';
import AppIcon from '../../ui/AppIcon.vue';
import AppSegments from '../../ui/AppSegments.vue';
import { useFollowedEnd } from '../../ui/followedEnd';
import LoadingLines from '../../ui/LoadingLines.vue';
import type { Resource } from '../../ui/resource';
import EarlierAttempts from './EarlierAttempts.vue';
import { presentOf, runStart, startOf } from './events';
import { isWorking } from '../../lib/taskStatus';
import type { Timeline } from './spans';
import { stepsIn, storyOf } from './story';
import StoryView from './StoryView.vue';
import { useSummary } from './summary';
import TaskTimeline from './TaskTimeline.vue';
import TaskUsage from './TaskUsage.vue';
import TaskWorkflow from './TaskWorkflow.vue';
import { useTranscript, type View } from './transcript';

const props = defineProps<{ task: TaskRecord; events: Resource<TaskEvent[]>; usage: TurnUsageRecord[]; spans: Resource<SpanResult[]>; timeline: Timeline }>();
const router = useRouter();

const VIEWS = [{ value: 'steps', label: 'Steps' }, { value: 'timeline', label: 'Timeline' }, { value: 'raw', label: 'Raw' }] as const;
const view = ref<View>('steps');
const output = useTranscript(() => props.task, view);
const work = useSummary(() => props.task, 'work');
const tests = useSummary(() => props.task, 'tests');

const history = computed(() => props.events.data.value ?? []);
const present = computed(() => presentOf(history.value, props.task));
const story = computed(() => storyOf({
  task: props.task, events: present.value, turns: output.turns.value, work: work.last.value, tests: tests.last.value, usage: props.usage, working: isWorking(props.task),
}));
/** The parts come from several places, and none of them moves what another one has put there. */
const come = ({ data, error }: Resource<unknown>) => data.value !== undefined || !!error.value;
const ready = computed(() => !output.loading.value && come(props.events) && come(work.resource) && come(tests.resource));
const writing = computed(() => !isWorking(props.task) && [work, tests].some((s) => s.resource.data.value?.status === 'generating'));
const unwritten = computed(() => !work.last.value && work.resource.data.value?.status === 'failed');

/** One agent alone needs no drawing. */
const several = computed(() => !!props.task.flow_id && !aloneIn(props.task.flow_id) && !!props.task.steps?.length);

/** The agents of a task work in copies of the folders. */
const folders = computed(() => Object.values(props.task.worktree_paths ?? {}));
const now = computed(() => {
  if (props.task.status === 'committing') return { what: 'Committing the changes' };
  const { value: last } = output.now;
  // Until the agent says something the output ends with the run before.
  const before = last.since !== undefined && last.since < runStart(present.value);
  return last === NOT_BEGUN || before ? startOf(present.value) : last;
});

const sections = computed(() => story.value.filter((s) => s.kind === 'section').length);
const all = ref<boolean>();
const steps = computed(() => stepsIn(story.value));
const words = ref('');
const asked = computed(() => words.value.trim().toLowerCase());
/** The steps that have the words, wherever they stand. */
const found = computed(() => (asked.value ? linesOf(steps.value, { fold: false }).filter((l) => wordsOf(l.rows[0]).includes(asked.value)) : []));

// Someone who reads the end of it goes on reading the end of it; someone who has gone back to an
// earlier step stays there.
const host = ref<HTMLElement | null>(null);
/** What it scrolls in, which is a part of the task around it. */
const pane = ref<HTMLElement | null>(null);
onMounted(() => {
  let at = host.value?.parentElement ?? null;
  while (at && !/(auto|scroll)/.test(getComputedStyle(at).overflowY)) at = at.parentElement;
  pane.value = at;
});
const end = useFollowedEnd(() => pane.value);
watch([story, ready, output.raw], () => (isWorking(props.task) ? end.toEnd() : end.stay()), { flush: 'post' });
/** What is on the screen stays there when something comes above it. */
async function above(more: () => void) {
  const el = pane.value;
  const below = el ? el.scrollHeight - el.scrollTop : 0;
  more();
  await nextTick();
  if (el) el.scrollTop = el.scrollHeight - below;
}
</script>

<template>
  <div ref="host" class="activity">
    <header class="activity__head">
      <input v-if="view === 'steps' && steps.length > 5" v-model="words" type="search" class="field activity__filter" placeholder="Filter" aria-label="Filter steps">
      <span class="activity__tools">
        <button v-if="view === 'steps' && sections > 1 && !asked" type="button" class="btn quiet" @click="all = !all">{{ all ? 'Collapse' : 'Expand' }}</button>
        <AppSegments v-model="view" label="View" :options="VIEWS" />
        <a class="icon-btn" :href="withAuthToken(inWorkspace(`/tasks/${task.id}/logs`))" :download="`task-${task.id.slice(0, 8)}.log`" title="Download log" aria-label="Download log"><AppIcon name="download" :size="14" /></a>
      </span>
    </header>

    <div v-if="output.error.value && view !== 'timeline'" class="activity__error" role="alert">
      <AppIcon name="alert" /> <span>The output could not be loaded. {{ output.error.value }}</span>
      <button type="button" class="btn quiet" @click="output.reload()">Retry</button>
    </div>
    <p v-if="output.cut.value && view !== 'timeline'" class="activity__quiet">Some steps are missing because the output was too long.</p>

    <template v-if="view === 'timeline'">
      <TaskWorkflow v-if="several" :task="task" :usage="usage" />
      <TaskTimeline :of="spans" :timeline="timeline" />
      <TaskUsage :task="task" />
    </template>

    <template v-else-if="view === 'raw'">
      <LoadingLines v-if="output.loading.value" />
      <p v-else-if="!output.raw.value && !output.error.value" class="activity__quiet">No output.</p>
      <p v-if="output.shortened.value" class="activity__quiet">Showing the end of the output. Download the log for all of it.</p>
      <pre v-if="output.raw.value" class="activity__raw">{{ output.raw.value }}</pre>
    </template>

    <template v-else-if="asked">
      <p class="activity__quiet" role="status">{{ found.length ? `${plural(found.length, 'step')} of ${count(steps.length)}` : 'No matching steps.' }}</p>
      <StepList v-if="found.length" :lines="found" :folders="folders" @open="router.push(fileLink($event.path))" />
    </template>

    <div v-else>
      <LoadingLines v-if="!ready" />
      <template v-else>
        <EarlierAttempts :task="task" :events="history" />
        <StoryView v-model:all="all" :task="task" :story="story" :now="isWorking(task) ? now : undefined" :above="above" />
        <p v-if="writing || unwritten" class="activity__quiet activity__summary">{{ writing ? 'Writing summary…' : 'The summary could not be written.' }}</p>
      </template>
      <WorkLine v-if="isWorking(task) && !output.error.value" class="activity__now" :now="now" :used="output.used.value" :folders="folders" />
    </div>
  </div>
</template>

<style scoped>
.activity {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.activity__head,
.activity__tools {
  display: flex;
  align-items: center;
  gap: 6px;
}
.activity__tools {
  margin-left: auto;
}
.activity__filter {
  width: 170px;
  height: 26px;
  font-size: var(--fs-sm);
}
.activity__quiet {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.activity__summary {
  padding: 6px 6px 0 26px;
}
.activity__now {
  padding-left: 26px;
}
.activity__error {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 14px;
  border-radius: var(--r-lg);
  background: var(--tint-red);
}
.activity__error > svg {
  color: var(--err-ink);
}
.activity__error > span {
  flex: 1;
}
.activity__raw {
  margin: 0;
  padding: 8px 12px;
  border-radius: var(--r-sm);
  background: var(--tint-neutral);
  font: 11.5px / 1.55 var(--font-mono);
  letter-spacing: 0;
  color: var(--ink-2);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
@media (max-width: 480px) {
  .activity__head {
    flex-wrap: wrap;
  }
  .activity__filter {
    flex: 1;
  }
}
</style>
