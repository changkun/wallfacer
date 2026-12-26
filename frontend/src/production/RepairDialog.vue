<script setup lang="ts">
// The task that repairs an error. Its prompt is ready, and the person reads it before an
// agent does: a part of it was written by strangers.
import { computed, ref, watch } from 'vue';
import { api } from '../api/client';
import type { Full } from '../api/types';
import type { ProductionErrorDetails, TaskAbout } from '../api/types.gen';
import { inWorkspace } from '../stores/openWorkspace';
import { creationOf, emptyForm, problemOf } from '../task/taskForm';
import TaskForm from '../task/TaskForm.vue';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import { useDialogStore } from '../ui/dialog';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import { hint } from '../ui/shortcuts';
import { errorPath, type ErrorNote } from './production';

const props = defineProps<{ note: ErrorNote }>();
const emit = defineEmits<{ close: []; added: [] }>();
const dialog = useDialogStore();

const details = useResource((signal) => api<Full<ProductionErrorDetails>>('GET', errorPath(props.note), undefined, signal));
const form = ref(emptyForm());
const fields = ref<InstanceType<typeof TaskForm> | null>(null);
/** The form as it was filled, to see whether somebody has changed it. */
const before = ref('');
watch(details.data, (value) => {
  if (!value || before.value) return;
  const { id, title, url } = value.fault;
  const about: TaskAbout = { kind: 'error', source: value.source, id, title, url };
  form.value = { ...emptyForm(), prompt: value.prompt, about };
  before.value = JSON.stringify(form.value);
}, { flush: 'sync' });

const problem = computed(() => problemOf(form.value) || fields.value?.problem);
const adding = useAction(async () => {
  const { path, body } = creationOf(form.value);
  await api('POST', inWorkspace(path), body);
}, { failed: 'The task was not added.', inline: true });
async function add() {
  if (!problem.value && await adding.run()) emit('added');
}
const mayLeave = () => !before.value || JSON.stringify(form.value) === before.value || dialog.confirm({
  title: 'Leave without adding the task?', message: 'What you have changed in it is lost.', confirmLabel: 'Leave', cancelLabel: 'Go on writing', danger: true,
});
async function cancel() {
  if (await mayLeave()) emit('close');
}
</script>

<template>
  <AppDialog open title="A task that repairs it" :description="note.fault.title" size="wide" :before-close="mayLeave" :initial-focus="() => fields?.prompt()" @close="emit('close')">
    <LoadState :of="details" failed="What is known about the error could not be loaded.">
      <TaskForm ref="fields" v-model="form" @submit="add" />
    </LoadState>
    <template #foot>
      <p class="repair__error" role="alert">{{ adding.error.value }}</p>
      <button type="button" class="btn ghost" @click="cancel">Cancel</button>
      <button type="button" class="btn" :disabled="!!problem || adding.busy()" :title="problem || hint('submit')" @click="add">{{ adding.busy() ? 'Adding…' : 'Add the task' }}</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.repair__error {
  flex: 1;
  margin: 0;
  color: var(--err-ink);
}
</style>
