<script setup lang="ts">
// Changes a routine, with the form of a task. Mounted for one routine at a time.
import { computed, ref } from 'vue';
import type { Task } from '../api/types';
import { useProjectsStore } from '../projects/projects';
import { useUnsaved } from '../settings/unsaved';
import { problemOf } from '../task/taskForm';
import TaskForm from '../task/TaskForm.vue';
import TaskRuns from '../task/TaskRuns.vue';
import { useTaskStore } from '../stores/tasks';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import { useDialogStore } from '../ui/dialog';
import { hint } from '../ui/shortcuts';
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
  failed: 'The routine was not changed.', inline: true,
});
const timing = useAction((times: RoutineTimes) => call('PATCH /routines/{id}/schedule', { id: props.routine.id, body: times }), {
  failed: 'The schedule was not changed.', inline: true,
});
const moving = useAction((to: string) => projects.take(to, { tasks: [props.routine.id] }), { failed: 'The routine was not moved.', inline: true });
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
const lost = 'Your changes to this routine will be lost.';
useUnsaved(() => changed.value, lost);
const mayLeave = () => !changed.value || dialog.discard(lost);
</script>

<template>
  <AppDialog
    open title="Edit routine" size="wide" :before-close="mayLeave" :initial-focus="() => fields?.prompt()"
    @close="emit('close')"
  >
    <div class="routine-dialog">
      <TitleField v-model="form.title" label="Name" @keydown.enter="save" />
      <TaskForm ref="fields" v-model="form.task" routine :task-id="routine.id" @submit="save" />
    </div>
    <TaskRuns :runs="runsOf(tasks.tasks, routine)" :first="5" title="Runs" />
    <template #foot>
      <p v-if="error" class="routine-dialog__error" role="alert">{{ error }}</p>
      <button type="button" class="btn" :disabled="!!problem || busy || !changed" :title="problem || hint('submit')" @click="save">
        {{ busy ? 'Saving…' : 'Save' }}
      </button>
    </template>
  </AppDialog>
</template>

<style scoped>
.routine-dialog {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-height: 100%;
}
.routine-dialog > .task-form {
  flex: 1;
  min-height: 0;
}
.routine-dialog__error {
  flex: 1 1 200px;
  margin: 0;
  color: var(--err-ink);
}
</style>
