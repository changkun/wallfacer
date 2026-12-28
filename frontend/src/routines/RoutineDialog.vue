<script setup lang="ts">
// Makes a routine or changes one, with the form of a task. Mounted for one
// routine at a time.
import { computed, ref } from 'vue';
import { api } from '../api/client';
import type { Task } from '../api/types';
import { useProjectsStore } from '../projects/projects';
import { useUnsaved } from '../settings/unsaved';
import { problemOf } from '../task/taskForm';
import TaskForm from '../task/TaskForm.vue';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import { useDialogStore } from '../ui/dialog';
import { hint } from '../ui/shortcuts';
import type { RoutineTimes } from './schedule';
import { emptyRoutine, newRoutine, routineChanges, routineFormOf } from './routineForm';
import { useWorkflowOf } from './workflow';
import { inWorkspace } from '../stores/openWorkspace';

const props = defineProps<{
  /** The routine that is changed; without one, the dialog makes a new one. */
  routine?: Task;
}>();
const emit = defineEmits<{ close: [] }>();

const EXAMPLE = 'Review the repository for the three highest-impact improvements and create a task for each.';

const dialog = useDialogStore();
const workflowOf = useWorkflowOf();
const projects = useProjectsStore();
const start = () => (props.routine ? routineFormOf(props.routine) : emptyRoutine(projects.forNew));
const before = ref(start());
const form = ref(start());
const fields = ref<InstanceType<typeof TaskForm> | null>(null);

const changed = computed(() => JSON.stringify(form.value) !== JSON.stringify(before.value));
const problem = computed(() => problemOf(form.value.task) || fields.value?.problem || '');

const making = useAction(() => {
  const { path, body } = newRoutine(form.value);
  return api('POST', inWorkspace(path), body);
}, { failed: 'The routine was not added.', inline: true });
const rewriting = useAction((text: object) => api('PATCH', inWorkspace(`/routines/${props.routine!.id}`), text), {
  failed: 'The routine was not changed.', inline: true,
});
const timing = useAction((times: RoutineTimes) => api('PATCH', inWorkspace(`/routines/${props.routine!.id}/schedule`), times), {
  failed: 'When it runs was not changed.', inline: true,
});
const moving = useAction((to: string) => projects.take(to, { tasks: [props.routine!.id] }), { failed: 'The routine was not moved.', inline: true });
const steps = [making, rewriting, timing, moving];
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
  if (props.routine ? await change() : await making.run()) emit('close');
}
const lost = props.routine ? 'The changes to this routine are lost.' : 'The new routine is lost.';
useUnsaved(() => changed.value, lost);
const mayLeave = () => !changed.value || dialog.confirm({
  title: 'Leave without saving?', message: lost,
  confirmLabel: 'Leave', cancelLabel: 'Go on writing', danger: true,
});
function useExample() {
  form.value.task.prompt = EXAMPLE;
  fields.value?.focus();
}
</script>

<template>
  <AppDialog
    open :title="routine ? 'Edit the routine' : 'New routine'" size="wide" :before-close="mayLeave" :initial-focus="() => fields?.prompt()"
    @close="emit('close')"
  >
    <label class="routine-dialog__name">
      <span>Name</span>
      <input v-model="form.title" type="text" class="field" placeholder="The first line of the prompt" autocomplete="off" @keydown.enter="save">
    </label>
    <TaskForm ref="fields" v-model="form.task" routine :task-id="routine?.id" @submit="save" />
    <p v-if="routine" class="routine-dialog__fixed">
      Workflow: {{ workflowOf(routine) }}<template v-if="routine.tags?.length"> · Tags: {{ routine.tags.join(', ') }}</template>
    </p>
    <template #foot>
      <p v-if="error" class="routine-dialog__error" role="alert">{{ error }}</p>
      <button v-if="!routine && !form.task.prompt" type="button" class="btn ghost" @click="useExample">Use an example</button>
      <button type="button" class="btn" :disabled="!!problem || busy || (!!routine && !changed)" :title="problem || hint('submit')" @click="save">
        {{ busy ? 'Saving…' : routine ? 'Save' : 'Add the routine' }}
      </button>
    </template>
  </AppDialog>
</template>

<style scoped>
.routine-dialog__name {
  display: flex;
  flex-direction: column;
  gap: 5px;
  margin-bottom: 12px;
}
.routine-dialog__name > span {
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-2);
}
.routine-dialog__fixed {
  margin: 14px 0 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.routine-dialog__error {
  flex: 1 1 200px;
  margin: 0;
  color: var(--err-ink);
}
</style>
