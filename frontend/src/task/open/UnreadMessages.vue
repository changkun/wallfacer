<script setup lang="ts">
// The messages to a task that its agent has not read, and when it will.
import { computed, ref, watch } from 'vue';
import type { Message, Task } from '../../api/types';
import { filesOf } from '../../attachments/files';
import { isReviewing } from '../../hooks/review';
import { taskLink } from '../../lib/links';
import { useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { useAction } from '../../ui/action';
import MessageQueue, { type QueuedMessage } from '../../ui/MessageQueue.vue';
import { isRefused, isStopping } from '../notes';
import { isAsked, pause, senderName, unreadOf } from '../messages';
import { useReplyStore } from './reply';

const props = defineProps<{ task: Task }>();
/** A message is back in the field, to be changed. */
const emit = defineEmits<{ edit: [] }>();
const replies = useReplyStore();

const workspace = useOpenWorkspaceStore();

function queued({ id, text, files, from, asks, answers, comments }: Message): QueuedMessage {
  if (from.kind === 'person') return { id, text, comments: comments?.length, files: filesOf(`/tasks/${props.task.id}`, files) };
  if (from.kind === 'wallfacer') return { id, text, note: 'From Wallfacer', fixed: true };
  return {
    id, text, note: asks ? 'Question from' : answers ? 'Answer from' : 'From', link: { text: senderName(from), to: taskLink(from.task ?? '') }, fixed: true,
  };
}
/** What a check has found is among what is open on the overview. The agent reads it with the next message all the same. */
const messages = computed(() => unreadOf(props.task).filter((m) => m.about !== 'check' || !isRefused(props.task)).map(queued));

const why = computed(() => {
  const { task } = props;
  switch (task.status) {
    case 'backlog': return 'Sent when the task starts.';
    case 'in_progress': return isStopping(task) ? 'Sent with your next message.' : isReviewing(task) ? 'Sent after the review.' : 'Sent after this turn.';
    case 'committing': return 'Sent after the merge.';
  }
  const paused = pause(task, workspace.state?.workspace.turns_alone ?? 0);
  if (paused) return `${paused}. Sent with your next message.`;
  return isAsked(task) ? 'Sent when another task ends.' : 'Sent with your next message.';
});

const taking = useAction(async (id: string, edit: boolean) => {
  await replies.takeBack(props.task, id, edit);
  if (edit) emit('edit');
}, { failed: 'The message was not removed.', key: (id) => id });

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
        v-if="task.status === 'in_progress' && !isStopping(task)" type="button" class="btn quiet" title="Stop the current turn. Its changes are kept."
        :disabled="ending || stopping.busy()" @click="stopping.run()"
      >{{ ending || stopping.busy() ? 'Stopping…' : 'Send now' }}</button>
    </template>
  </MessageQueue>
</template>
