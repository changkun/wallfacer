<script setup lang="ts">
// Has a workflow or an agent work on something at once. It becomes a task like any other.
import { ref } from 'vue';
import { api } from '../api/client';
import type { Task } from '../api/types';
import { fileSource } from '../chat/mentions';
import { useProjectsStore } from '../projects/projects';
import { inWorkspace } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useTaskActions } from '../task/actions';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import { hint } from '../ui/shortcuts';

const props = defineProps<{ workflow: string; name: string }>();
const emit = defineEmits<{ close: []; started: [task: string] }>();

const projects = useProjectsStore();
const tasks = useTaskStore();
const actions = useTaskActions();
const text = ref('');
const field = ref<InstanceType<typeof MarkdownField> | null>(null);

let made: Task;
const making = useAction(async () => {
  made = await api<Task>('POST', inWorkspace('/tasks'), { prompt: text.value.trim(), flow: props.workflow, ...projects.forNew && { project: projects.forNew } });
  tasks.put(made);
}, { failed: 'Nothing was started.', inline: true });
async function start() {
  if (!text.value.trim() || !await making.run()) return;
  emit('started', made.id);
  // One that cannot start now is on the board, and the reason is told.
  void actions.run(made, 'start');
}
function onKeydown(e: KeyboardEvent) {
  if (e.key !== 'Enter' || !(e.metaKey || e.ctrlKey) || e.defaultPrevented) return;
  e.preventDefault();
  void start();
}
</script>

<template>
  <AppDialog open :title="`Try “${name}”`" description="This makes a task and starts it. Nothing lands until you accept the work." :initial-focus="() => field?.element()" @close="emit('close')">
    <div @keydown="onKeydown"><MarkdownField ref="field" v-model="text" :rows="5" label="What it should work on" placeholder="What should it work on?" :sources="[fileSource]" /></div>
    <template #foot>
      <p class="try__error" role="alert">{{ making.error.value }}</p>
      <button type="button" class="btn" :disabled="!text.trim() || making.busy()" :title="hint('submit')" @click="start">{{ making.busy() ? 'Starting…' : 'Start' }}</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.try__error {
  flex: 1;
  margin: 0;
  color: var(--err-ink);
}
</style>
