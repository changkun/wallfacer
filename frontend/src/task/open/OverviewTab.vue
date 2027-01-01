<script setup lang="ts">
// The first tab of a task, in the same order in every state: the question of the agent, what the
// work has come to, what is open, what is proven, and at the end what was asked and all the facts.
// What follows the question depends on the state: the prompt before the work, what the agent does
// during it, and then its result.
import { computed, watch } from 'vue';
import type { TaskEvent, TaskRecord } from '../../api/types';
import AgentText from '../../files/AgentText.vue';
import { t } from '../../i18n';
import { heldFolders } from '../../landing/line';
import LineQuestion from '../../landing/LineQuestion.vue';
import { FAILURE, labelOf } from '../../lib/labels';
import { useTaskStore } from '../../stores/tasks';
import CopyButton from '../../ui/CopyButton.vue';
import LongText from '../../ui/LongText.vue';
import TeamNews from '../../team/TeamNews.vue';
import { useTeamStore } from '../../team/team';
import { dependencies, useDependencies } from '../dependencies';
import { questionOf } from '../notes';
import { hasOpenParts, isAgentAtWork, isPart, partsDone } from '../parts';
import { takenBackBy } from '../takeBack';
import AgentQuestion from './AgentQuestion.vue';
import { problemOf, resultOf } from './events';
import FoldedPart from './FoldedPart.vue';
import OpenSection from './OpenSection.vue';
import { askedIn } from './question';
import RelatedTasks from './RelatedTasks.vue';
import TaskChecks from './TaskChecks.vue';
import TaskDetails from './TaskDetails.vue';
import TaskParts from './TaskParts.vue';
import TaskPrompt from './TaskPrompt.vue';
import TaskRemarks from './TaskRemarks.vue';
import TaskShipping from './TaskShipping.vue';
import WorkingNow from './WorkingNow.vue';

const props = defineProps<{ task: TaskRecord; events: TaskEvent[] }>();
/** The person writes to the agent, or a message is in the field for it. */
const emit = defineEmits<{ write: [] }>();

const tasks = useTaskStore();
const team = useTeamStore();
const waitsFor = useDependencies();

// With one that somebody else has now, the others are told on the board of the team.
const talks = computed(() => (props.task.shared ? !!team.board && !props.task.shared.left : !!props.task.remarks?.length));
const spoken = computed(() => talks.value && !!props.task.remarks?.length);

const isAhead = computed(() => props.task.status === 'backlog');
const isRunning = computed(() => props.task.status === 'in_progress');
const parts = computed(() => tasks.partsOf(props.task.id));
/** Why its agent has split the work so, or has changed that the last time. */
const why = computed(() => props.task.plan?.findLast((p) => p.why)?.why);
const failure = computed(() => (props.task.status === 'failed'
  ? { title: labelOf(FAILURE, props.task.failure_category, FAILURE.unknown) || t('Failed'), text: problemOf(props.events) } : null));
// The answer of a test belongs to the checks, and one that is the error is shown above.
const result = computed(() => {
  if (isAhead.value || isRunning.value) return null;
  const last = resultOf(props.events, props.task.steps);
  if (last) return last.text === failure.value?.text ? null : last;
  return props.task.result ? { text: props.task.result, cut: false } : null;
});
/** The question at its end stands above it. */
const told = computed(() => {
  const text = result.value?.text ?? '';
  const asked = questionOf(props.task) && text === props.task.result?.trim() ? askedIn(text, props.task.question) : null;
  return asked ? asked.before : text;
});

const takesBack = computed(() => (props.task.takes_back ? [props.task.takes_back] : []));
watch(() => [...props.task.depends_on ?? [], ...takesBack.value], (ids) => {
  for (const id of ids) tasks.load(id).catch(() => { /* It stays unknown. */ });
}, { immediate: true });
const related = (ids: string[]) => dependencies({ depends_on: ids }, tasks.find);
const takenBack = computed(() => {
  const by = takenBackBy(props.task, tasks.takingBack);
  return by ? related([by.id]) : [];
});
/** Once it has begun, only what still holds it up matters. The others are among the details. */
const blocks = computed(() => waitsFor(props.task).filter((d) => isAhead.value || d.state !== 'done'));
</script>

<template>
  <div class="overview">
    <AgentQuestion v-if="questionOf(task)" :task="task" @reply="emit('write')" />
    <TeamNews v-if="task.shared" :task="task" />
    <TaskRemarks v-if="spoken" :task="task" @pass="emit('write')" />
    <LineQuestion v-for="folder in heldFolders(task)" :key="folder" :folder="folder" />

    <OpenSection v-if="isAhead" title="Task"><TaskPrompt :task="task" /></OpenSection>
    <WorkingNow v-if="isRunning && isAgentAtWork(task)" :task="task" :events="events" />
    <OpenSection v-if="parts.length && hasOpenParts(task)" title="Parts" :note="partsDone(task)"><TaskParts :parts="parts" :why="why" /></OpenSection>
    <OpenSection v-if="failure" :title="failure.title"><pre v-if="failure.text" class="overview__problem">{{ failure.text }}</pre></OpenSection>
    <OpenSection v-if="result && told" title="Result">
      <template #tools><CopyButton :text="result.text" label="Copy result" /></template>
      <p v-if="result.cut" class="overview__quiet">The answer is incomplete.</p>
      <LongText class="overview__result"><AgentText :text="told" /></LongText>
    </OpenSection>

    <RelatedTasks title="Blocked by" :tasks="blocks" :asked="task.asked" />
    <TaskShipping v-if="!isPart(task)" :task="task" />
    <RelatedTasks title="Reverted by" :tasks="takenBack" />
    <RelatedTasks title="Reverts" :tasks="related(takesBack)" />

    <TaskChecks :task="task" />
    <FoldedPart v-if="parts.length && !hasOpenParts(task)" title="Parts"><TaskParts :parts="parts" :why="why" /></FoldedPart>
    <FoldedPart v-if="!isAhead" title="Task"><TaskPrompt :task="task" /></FoldedPart>
    <FoldedPart title="Details"><TaskDetails :task="task" /></FoldedPart>
    <TaskRemarks v-if="talks && !spoken" :task="task" @pass="emit('write')" />
  </div>
</template>

<style scoped>
.overview > :deep(* + *) {
  margin-top: 26px;
}
/* What is folded stands together. */
.overview > :deep(.folded + .folded) {
  margin-top: 0;
}
.overview__problem {
  max-height: 200px;
  margin: 0;
  padding: 10px 14px;
  overflow-y: auto;
  border-radius: var(--r-lg);
  background: var(--tint-red);
  font: var(--fs-xs) / 1.55 var(--font-mono);
  letter-spacing: 0;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.overview__quiet {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
