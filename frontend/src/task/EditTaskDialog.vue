<script setup lang="ts">
// Changes a task that is still in the backlog. Mounted for one task at a time;
// what the server brings meanwhile does not overwrite what is being written.
import { computed, ref } from 'vue';
import { api } from '../api/client';
import type { Task } from '../api/types';
import { inWorkspace } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import { useDialogStore } from '../ui/dialog';
import { hint } from '../ui/shortcuts';
import { changesOf, formOf, problemOf } from './taskForm';
import TaskForm from './TaskForm.vue';

const props = defineProps<{ task: Task }>();
const emit = defineEmits<{ close: [] }>();

const tasks = useTaskStore();
const dialog = useDialogStore();

const before = formOf(props.task);
const form = ref(formOf(props.task));
const changes = computed(() => changesOf(before, form.value));
const changed = computed(() => Object.keys(changes.value).length > 0);
const fields = ref<InstanceType<typeof TaskForm> | null>(null);
const problem = computed(() => problemOf(form.value) || fields.value?.problem || '');

const saving = useAction(
  () => tasks.send(props.task.id, api<Task>('PATCH', inWorkspace(`/tasks/${props.task.id}`), changes.value)),
  { failed: 'The task was not changed.', inline: true },
);
async function save() {
  if (problem.value) return;
  if (!changed.value || await saving.run()) emit('close');
}
const mayLeave = () => !changed.value || dialog.confirm({
  title: 'Leave without saving?', message: 'The changes to this task are lost.', confirmLabel: 'Leave', cancelLabel: 'Go on writing', danger: true,
});
async function cancel() {
  if (await mayLeave()) emit('close');
}
</script>

<template>
  <AppDialog open title="Edit the task" size="wide" :before-close="mayLeave" :initial-focus="() => fields?.prompt()" @close="emit('close')">
    <TaskForm ref="fields" v-model="form" :task-id="task.id" @submit="save" />
    <template #foot>
      <p v-if="saving.error.value" class="edit-task__error" role="alert">{{ saving.error.value }}</p>
      <button type="button" class="btn ghost" @click="cancel">Cancel</button>
      <button type="button" class="btn" :disabled="!!problem || !changed || saving.busy()" :title="problem || hint('submit')" @click="save">
        {{ saving.busy() ? 'Saving…' : 'Save' }}
      </button>
    </template>
  </AppDialog>
</template>

<style scoped>
.edit-task__error {
  flex: 1;
  margin: 0;
  color: var(--err-ink);
}
</style>
