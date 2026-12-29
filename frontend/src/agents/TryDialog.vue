<script setup lang="ts">
// Has a workflow or an agent work on something at once. It becomes a task like any other.
import { ref } from 'vue';
import { fileSource } from '../chat/mentions';
import { inProject, useProjectsStore } from '../projects/projects';
import { call } from '../stores/call';
import { useTaskStore } from '../stores/tasks';
import { lackedRoom } from '../task/taskForm';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import { hint } from '../ui/shortcuts';

const props = defineProps<{ workflow: string; name: string }>();
const emit = defineEmits<{ close: []; started: [task: string] }>();

const projects = useProjectsStore();
const tasks = useTaskStore();
const text = ref('');
const field = ref<InstanceType<typeof MarkdownField> | null>(null);

const making = useAction(async () => {
  const made = await call('POST /tasks', { body: { prompt: text.value.trim(), flow: props.workflow, ...inProject(projects.forNew), start: true } });
  tasks.put(made);
  emit('started', made.id);
  return made;
}, { failed: 'The task was not started.', inline: true, done: (made) => lackedRoom([made]) });
async function start() {
  if (text.value.trim()) await making.run();
}
function onKeydown(e: KeyboardEvent) {
  if (e.key !== 'Enter' || !(e.metaKey || e.ctrlKey) || e.defaultPrevented) return;
  e.preventDefault();
  void start();
}
</script>

<template>
  <AppDialog open :title="`Try “${name}”`" description="Creates a task and starts it." :initial-focus="() => field?.element()" @close="emit('close')">
    <div @keydown="onKeydown"><MarkdownField ref="field" v-model="text" :rows="5" label="Prompt" placeholder="Describe the task" :sources="[fileSource]" /></div>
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
