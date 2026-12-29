<script setup lang="ts">
// The task that repairs an error. Its prompt is ready, and the person reads it before an
// agent does: a part of it was written by strangers.
import { computed, ref, watch } from 'vue';
import type { TaskAbout } from '../api/types.gen';
import { PHONE, useMedia } from '../lib/useSize';
import { useProjectsStore } from '../projects/projects';
import { call } from '../stores/call';
import { useTaskStore } from '../stores/tasks';
import BeginButton from '../task/BeginButton.vue';
import { create, newForm, problemOf, startsNow } from '../task/taskForm';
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
const phone = useMedia(PHONE);

const details = useResource((signal) => call('GET /production/sources/{source}/errors/{error}', { source: props.note.source, error: props.note.fault.id, signal }));
const projects = useProjectsStore();
const form = ref(newForm(projects.forNew));
const fields = ref<InstanceType<typeof TaskForm> | null>(null);
/** The form as it was filled, to see whether somebody has changed it. */
const before = ref('');
watch(details.data, (value) => {
  if (!value || before.value) return;
  const { id, title, url } = value.fault;
  const about: TaskAbout = { kind: 'error', source: value.source, id, title, url };
  form.value = { ...newForm(projects.forNew), prompt: value.prompt, about };
  before.value = JSON.stringify(form.value);
}, { flush: 'sync' });

const problem = computed(() => problemOf(form.value) || fields.value?.problem);
const tasks = useTaskStore();
const starts = computed(() => startsNow(form.value, tasks.find));
const adding = useAction(() => create(form.value, starts.value), { failed: 'The task was not added.', inline: true });
async function add() {
  if (!problem.value && await adding.run()) emit('added');
}
const mayLeave = () => !before.value || JSON.stringify(form.value) === before.value || dialog.confirm({
  title: 'Discard task?', message: 'Your changes are lost.', confirmLabel: 'Discard', cancelLabel: 'Keep editing', danger: true,
});
</script>

<template>
  <AppDialog open title="Fix error" :description="note.fault.title" size="wide" sheet :before-close="mayLeave" :initial-focus="() => fields?.prompt()" @close="emit('close')">
    <LoadState :of="details" failed="The error details could not be loaded." :lines="9">
      <TaskForm ref="fields" v-model="form" at-foot @submit="add">
        <template #error><p class="repair__error" role="alert">{{ adding.error.value }}</p></template>
        <template #send><BeginButton :starts="starts" :problem="problem ?? ''" :busy="adding.busy()" @click="add" /></template>
      </TaskForm>
    </LoadState>
    <template v-if="!phone" #foot>
      <p class="repair__error" role="alert">{{ adding.error.value }}</p>
      <BeginButton :starts="starts" :problem="problem ?? ''" :busy="adding.busy()" @click="add" />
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
