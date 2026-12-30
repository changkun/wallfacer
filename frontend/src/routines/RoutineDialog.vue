<script setup lang="ts">
// Changes a routine, with the form of a task. Mounted for one routine at a time.
import { computed, ref } from 'vue';
import type { Task } from '../api/types';
import { t } from '../i18n';
import { useProjectsStore } from '../projects/projects';
import { useUnsaved } from '../settings/unsaved';
import { problemOf } from '../task/taskForm';
import TaskForm from '../task/TaskForm.vue';
import TaskRuns from '../task/TaskRuns.vue';
import { useTaskStore } from '../stores/tasks';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import { useDialogStore } from '../ui/dialog';
import SubmitButton from '../ui/SubmitButton.vue';
import TitleField from '../ui/TitleField.vue';
import { runsOf, type RoutineTimes } from './schedule';
import { routineChanges, routineFormOf } from './routineForm';
import { call, type BodyOf } from '../stores/call';

const props = defineProps<{ routine: Task }>();
const emit = defineEmits<{ close: [] }>();

const dialog = useDialogStore();
const projects = useProjectsStore();
const tasks = useTaskStore();
const before = ref(routineFormOf(props.routine));
const form = ref(routineFormOf(props.routine));
const fields = ref<InstanceType<typeof TaskForm> | null>(null);

const changed = computed(() => JSON.stringify(form.value) !== JSON.stringify(before.value));
const problem = computed(() => problemOf(form.value.task) || fields.value?.problem || '');

const rewriting = useAction((body: BodyOf<'PATCH /routines/{id}'>) => call('PATCH /routines/{id}', { id: props.routine.id, body }), {
  failed: t('The routine was not changed.'), inline: true,
});
const timing = useAction((times: RoutineTimes) => call('PATCH /routines/{id}/schedule', { id: props.routine.id, body: times }), {
  failed: t('The schedule was not changed.'), inline: true,
});
const moving = useAction((to: string) => projects.take(to, { tasks: [props.routine.id] }), { failed: t('The routine was not moved.'), inline: true });
const steps = [rewriting, timing, moving];
const busy = computed(() => steps.some((s) => s.busy()));
const error = computed(() => steps.map((s) => s.error.value).find(Boolean));

async function change(): Promise<boolean> {
  const { text, times, project } = routineChanges(before.value, form.value);
  if (text && !await rewriting.run(text)) return false;
  if (times && !await timing.run(times)) return false;
  return project === null || moving.run(project);
}
async function save() {
  if (problem.value || busy.value) return;
  if (await change()) emit('close');
}
const lost = t('Your changes to this routine will be lost.');
useUnsaved(() => changed.value, lost);
const mayLeave = () => !changed.value || dialog.discard(lost);
</script>

<template>
  <AppDialog
    open title="Edit routine" size="wide" sheet paper :before-close="mayLeave" :initial-focus="() => fields?.prompt()"
    @close="emit('close')"
  >
    <TaskForm ref="fields" v-model="form.task" routine :task-id="routine.id" @submit="save">
      <template #title><TitleField v-model="form.title" label="Name" @keydown.enter="save" /></template>
      <template #error><p class="sheet-error" role="alert">{{ error }}</p></template>
      <template #send><SubmitButton :problem="problem" :disabled="busy || !changed" @click="save">{{ busy ? t('Saving…') : t('Save') }}</SubmitButton></template>
      <TaskRuns class="routine-dialog__runs" :runs="runsOf(tasks.tasks, routine)" :first="5" title="Runs" />
    </TaskForm>
  </AppDialog>
</template>

<style scoped>
.routine-dialog__runs {
  margin-top: 20px;
}
</style>
