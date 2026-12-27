<script setup lang="ts">
// The messages to a task that its agent has not read, and when it will.
import { computed, ref, watch } from 'vue';
import type { Message, Task } from '../../api/types';
import { filesOf } from '../../attachments/files';
import { taskLink } from '../../lib/links';
import { useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { useAction } from '../../ui/action';
import MessageQueue, { type QueuedMessage } from '../../ui/MessageQueue.vue';
import { isAsked, pause, senderName, unreadOf } from '../messages';
import { outOfBudget } from '../notes';
import { useReplyStore } from './reply';

const props = defineProps<{ task: Task }>();
/** A message is back in the field, to be changed. */
const emit = defineEmits<{ edit: [] }>();
const replies = useReplyStore();

const workspace = useOpenWorkspaceStore();

function queued({ id, text, files, from, asks, answers }: Message): QueuedMessage {
  if (from.kind === 'person') return { id, text, files: filesOf(`/tasks/${props.task.id}`, files) };
  if (from.kind === 'wallfacer') return { id, text, note: 'From Wallfacer', fixed: true };
  return {
    id, text, note: asks ? 'Question from' : answers ? 'Answer from' : 'From', link: { text: senderName(from), to: taskLink(from.task ?? '') }, fixed: true,
  };
}
const messages = computed(() => unreadOf(props.task).map(queued));

const why = computed(() => {
  const { task } = props;
  switch (task.status) {
    case 'backlog': return 'Read with the prompt when the task starts.';
    case 'in_progress': return task.is_test_run ? 'Read after the test.' : 'Read after this turn.';
    case 'committing': return 'Read after the landing.';
  }
  if (task.held) return 'Read when no rule holds the task.';
  if (outOfBudget(task)) return 'Read when the limit is raised.';
  const paused = pause(task, workspace.state?.workspace.turns_alone ?? 0);
  if (paused) return `${paused}. Read with your next message.`;
  return isAsked(task) ? 'Read as soon as there is room.' : 'Read with your next message.';
});

const taking = useAction(async (id: string, edit: boolean) => {
  await replies.takeBack(props.task, id, edit);
  if (edit) emit('edit');
}, { failed: 'The message was not taken back.', key: (id) => id });

// The turn takes a moment to end after it was stopped.
const ending = ref(false);
watch(() => props.task.turns, () => { ending.value = false; });
const stopping = useAction(async () => {
  await replies.stopTurn(props.task.id);
  ending.value = true;
}, { failed: 'The agent was not stopped.' });
</script>

<template>
  <MessageQueue :messages="messages" :why="why" :busy="taking.busy" @edit="taking.run($event, true)" @cancel="taking.run($event, false)">
    <template #action>
      <button
        v-if="task.status === 'in_progress'" type="button" class="btn quiet" title="Ends the present turn. What the agent has changed so far stays."
        :disabled="ending || stopping.busy()" @click="stopping.run()"
      >{{ ending || stopping.busy() ? 'Stopping…' : 'Stop and read now' }}</button>
    </template>
  </MessageQueue>
</template>
