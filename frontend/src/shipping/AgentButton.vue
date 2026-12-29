<script setup lang="ts">
// Sends an agent what the host says about work: the checks that failed with the end
// of their logs, and what reviews ask for. The server writes the text.
import { call } from '../stores/call';
import { useAction } from '../ui/action';

/** What the agent is told of, and to whom it goes. */
const props = defineProps<{
  /** To the agent of the task of a pull request, or to a new one that goes on with it. */
  to: 'tell' | 'continue';
  of: { folder: string; number: number };
} | {
  /** To whoever can repair a branch that fails. */
  to: 'repair';
  of: { folder: string };
}>();
const emit = defineEmits<{ told: [] }>();

function send() {
  if (props.to === 'repair') return call('POST /shipping/repair', { body: props.of });
  if (props.to === 'continue') return call('POST /shipping/continue', { body: props.of });
  return call('POST /shipping/tell', { body: props.of });
}
const telling = useAction(send, {
  failed: 'The agent was not told.',
  done: ({ task, works }) => (works ? `The agent of “${task.title}” works on it` : `“${task.title}” has it, and works on it later`),
});
async function tell() {
  if (await telling.run()) emit('told');
}
</script>

<template>
  <button type="button" class="btn" :disabled="telling.busy()" @click="tell"><slot /></button>
</template>
