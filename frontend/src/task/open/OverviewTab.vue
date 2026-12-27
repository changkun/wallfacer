<script setup lang="ts">
// What the task is about and where it stands. A task that has stopped shows
// first what its agent said, and how to answer; any other, what was asked.
import { computed, nextTick, ref } from 'vue';
import type { TaskEvent, TaskRecord } from '../../api/types';
import { filesOf } from '../../attachments/files';
import { ago, cost, minutes } from '../../lib/format';
import { FAILURE, labelOf } from '../../lib/labels';
import { useNow } from '../../lib/useNow';
import FileList from '../../ui/FileList.vue';
import CopyButton from '../../ui/CopyButton.vue';
import MarkdownText from '../../ui/MarkdownText.vue';
import TeamNews from '../../team/TeamNews.vue';
import { useTeamStore } from '../../team/team';
import { takesMessages, unreadOf } from '../messages';
import { outOfBudget } from '../notes';
import { answersOf, entriesOf } from './events';
import { isWorking } from './live';
import OpenSection from './OpenSection.vue';
import { useReplyStore, type LineComment } from './reply';
import ReplyForm from './ReplyForm.vue';
import TaskRemarks from './TaskRemarks.vue';

const props = defineProps<{ task: TaskRecord; events: TaskEvent[] }>();
const emit = defineEmits<{ goto: [comment: LineComment] }>();

const now = useNow();
const replies = useReplyStore();
const team = useTeamStore();
const raw = ref(false);

// What others say comes in between, so the field may only have come with it.
const form = ref<InstanceType<typeof ReplyForm> | null>(null);
async function toReply() {
  await nextTick();
  form.value?.focus();
}

// The prompt of a task in the backlog can still be changed, so it needs no message.
const writes = computed(() => (props.task.status !== 'backlog' && takesMessages(props.task)) || unreadOf(props.task).length > 0 || replies.of(props.task.id).at > 0);
// With one that somebody else has now, the others are told on the board of the team.
const talks = computed(() => (props.task.shared ? !!team.board && !props.task.shared.left : !!props.task.remarks?.length));
const stopped = computed(() => props.task.status !== 'backlog' && !isWorking(props.task));
const problem = computed(() => {
  const { task } = props;
  if (task.held) return { title: 'A rule holds the task', text: `${task.held.text} No agent works on it until that is different, or you say why it goes on.`, detail: '' };
  if (outOfBudget(task)) {
    const byCost = task.max_cost_usd && (!task.max_input_tokens || task.usage.cost_usd >= task.max_cost_usd);
    const limit = byCost ? `its limit of ${cost(task.max_cost_usd)}` : 'its limit of tokens';
    return { title: 'The task has reached its limit', text: `The agent stopped at ${limit}. Raise the limit to let it go on where it was.`, detail: '' };
  }
  if (task.status !== 'failed') return null;
  const detail = entriesOf(props.events).find((e) => e.tone === 'err' && e.body)?.body ?? '';
  const next = task.session_id
    ? 'Resume lets the agent go on where it was; Run again starts from the beginning.'
    : 'Run again puts it back in the backlog.';
  if (task.failure_category === 'timeout') {
    return { title: 'The task ran out of time', text: `The agent was stopped after ${minutes(task.timeout)}. ${task.session_id ? 'Raise the limit to let it go on where it was.' : next}`, detail: '' };
  }
  return { title: 'The task failed', text: `${labelOf(FAILURE, task.failure_category, FAILURE.unknown) || FAILURE.unknown}. ${next}`, detail };
});

// The answer of a test belongs to the verification, and one that is the error is shown above.
const answer = computed(() => {
  const last = answersOf(props.events).findLast((a) => !a.test);
  if (last) return last.text === problem.value?.detail ? null : last;
  return props.task.result ? { text: props.task.result, at: '', cut: false } : null;
});
</script>

<template>
  <div class="overview" :class="{ 'overview--stopped': stopped }">
    <div v-if="problem" class="overview__problem">
      <strong>{{ problem.title }}</strong>
      <p>{{ problem.text }}</p>
      <pre v-if="problem.detail">{{ problem.detail }}</pre>
    </div>

    <TeamNews v-if="task.shared" class="overview__news" :task="task" />

    <TaskRemarks v-if="talks" :class="task.remarks?.length ? 'overview__others' : 'overview__quietly'" :task="task" @pass="toReply" />

    <OpenSection v-if="answer" class="overview__answer" title="What the agent said" :note="answer.at ? ago(answer.at, now) : ''">
      <template #tools><CopyButton :text="answer.text" label="Copy the answer" word /></template>
      <p v-if="answer.cut" class="overview__quiet">The agent was cut off before it had finished its answer.</p>
      <div class="card overview__text"><MarkdownText :text="answer.text" /></div>
    </OpenSection>

    <OpenSection v-if="writes" class="overview__reply" title="Message">
      <ReplyForm ref="form" :task="task" @goto="emit('goto', $event)" />
    </OpenSection>

    <OpenSection class="overview__prompt" title="Prompt">
      <template #tools>
        <button type="button" class="btn quiet" :aria-pressed="raw" @click="raw = !raw">{{ raw ? 'Formatted' : 'As written' }}</button>
        <CopyButton :text="task.prompt" label="Copy the prompt" word />
      </template>
      <pre v-if="raw" class="card overview__text overview__raw">{{ task.prompt }}</pre>
      <div v-else class="card overview__text"><MarkdownText :text="task.prompt" /></div>
      <FileList label="Files that came with the prompt" :files="filesOf(`/tasks/${task.id}`, task.files)" />
    </OpenSection>

    <OpenSection v-if="task.criteria" class="overview__prompt" title="What a test should check">
      <div class="card overview__text"><MarkdownText :text="task.criteria" /></div>
    </OpenSection>
  </div>
</template>

<style scoped>
.overview {
  display: flex;
  flex-direction: column;
  gap: 18px;
}
/* The prompt comes first until there is an answer to it, and before all what a person says. */
.overview:not(.overview--stopped) > .overview__prompt {
  order: -1;
}
.overview > .overview__others {
  order: -2;
}
.overview > .overview__quietly {
  order: 1;
}
.overview > .overview__news {
  order: -3;
}
.overview__text {
  padding: 12px 16px;
}
.overview__raw,
.overview__problem > pre {
  margin: 0;
  font: 12px / 1.55 var(--font-mono);
  letter-spacing: 0;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.overview__problem {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 12px 16px;
  border: 1px solid color-mix(in srgb, var(--err) 30%, transparent);
  border-radius: var(--r-lg);
  background: var(--tint-red);
}
.overview__problem > p {
  margin: 0;
}
.overview__problem > pre {
  max-height: 200px;
  margin-top: 4px;
  overflow-y: auto;
  color: var(--ink-2);
}
.overview__quiet {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
