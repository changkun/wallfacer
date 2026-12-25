<script setup lang="ts">
// Sends an agent what the host says about work: the checks that failed with the end
// of their logs, and what reviews ask for. The server writes the text.
import { api } from '../api/client';
import type { Full } from '../api/types';
import type { ToldTask } from '../api/types.gen';
import { inWorkspace } from '../stores/openWorkspace';
import { useAction } from '../ui/action';

const props = defineProps<{
  /** To the agent of its task, to a new one that goes on with it, or to whoever can repair the branch. */
  to: 'tell' | 'continue' | 'repair';
  /** What the agent is told of: a branch that fails, or a pull request. */
  of: { folder: string; number?: number };
}>();
const emit = defineEmits<{ told: [] }>();

const telling = useAction(() => api<Full<ToldTask>>('POST', inWorkspace(`/shipping/${props.to}`), props.of), {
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
