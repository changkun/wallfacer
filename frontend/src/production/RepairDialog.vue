<script setup lang="ts">
// The task that repairs an error. Its prompt is ready, and the person reads it before an
// agent does: a part of it was written by strangers.
import { computed, ref, watch } from 'vue';
import type { TaskAbout } from '../api/types.gen';
import { useProjectsStore } from '../projects/projects';
import { call } from '../stores/call';
import { useTaskStore } from '../stores/tasks';
import BeginButtons from '../task/BeginButtons.vue';
import { beginningsOf, create, emptyForm, lackedRoom, problemOf } from '../task/taskForm';
import TaskForm from '../task/TaskForm.vue';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import { useDialogStore } from '../ui/dialog';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import type { ErrorNote } from './production';

const props = defineProps<{ note: ErrorNote }>();
const emit = defineEmits<{ close: []; added: [] }>();
const dialog = useDialogStore();

const details = useResource((signal) => call('GET /production/sources/{source}/errors/{error}', { source: props.note.source, error: props.note.fault.id, signal }));
const projects = useProjectsStore();
const form = ref(emptyForm(projects.forNew));
const fields = ref<InstanceType<typeof TaskForm> | null>(null);
/** The form as it was filled, to see whether somebody has changed it. */
const before = ref('');
watch(details.data, (value) => {
  if (!value || before.value) return;
  const { id, title, url } = value.fault;
  const about: TaskAbout = { kind: 'error', source: value.source, id, title, url };
  form.value = { ...emptyForm(projects.forNew), prompt: value.prompt, about };
  before.value = JSON.stringify(form.value);
}, { flush: 'sync' });

const problem = computed(() => problemOf(form.value) || fields.value?.problem);
const tasks = useTaskStore();
const names = computed(() => beginningsOf(form.value, tasks.find));
const adding = useAction((start: boolean) => create(form.value, start), {
  failed: 'The task was not added.', inline: true, done: (made, start) => (start ? lackedRoom(made) : ''),
});
async function add(start: boolean) {
  if (!problem.value && await adding.run(start)) emit('added');
}
const mayLeave = () => !before.value || JSON.stringify(form.value) === before.value || dialog.confirm({
  title: 'Discard this task?', message: 'Your changes are lost.', confirmLabel: 'Discard', cancelLabel: 'Keep editing', danger: true,
});
</script>

<template>
  <AppDialog open title="Fix error" :description="note.fault.title" size="wide" :before-close="mayLeave" :initial-focus="() => fields?.prompt()" @close="emit('close')">
    <LoadState :of="details" failed="The error details could not be loaded.">
      <TaskForm ref="fields" v-model="form" @submit="add(!!names.start)" />
    </LoadState>
    <template #foot>
      <p class="repair__error" role="alert">{{ adding.error.value }}</p>
      <BeginButtons :names="names" :problem="problem ?? ''" :busy="adding.busy()" @add="add" />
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
