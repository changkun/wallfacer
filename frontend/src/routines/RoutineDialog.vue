<script setup lang="ts">
// Makes a routine or changes one, with the form of a task. Mounted for one
// routine at a time.
import { computed, ref } from 'vue';
import type { Task } from '../api/types';
import { firstLine } from '../lib/plainText';
import { PHONE, useMedia } from '../lib/useSize';
import { useProjectsStore } from '../projects/projects';
import { useUnsaved } from '../settings/unsaved';
import { problemOf, routineOf } from '../task/taskForm';
import TaskForm from '../task/TaskForm.vue';
import TaskRuns from '../task/TaskRuns.vue';
import { useTaskStore } from '../stores/tasks';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import { useDialogStore } from '../ui/dialog';
import { hint } from '../ui/shortcuts';
import SendButton from '../ui/SendButton.vue';
import TitleField from '../ui/TitleField.vue';
import { runsOf, type RoutineTimes } from './schedule';
import { emptyRoutine, routineChanges, routineFormOf } from './routineForm';
import { call, type BodyOf } from '../stores/call';

const props = defineProps<{
  /** The routine that is changed; without one, the dialog makes a new one. */
  routine?: Task;
}>();
const emit = defineEmits<{ close: [] }>();

const EXAMPLE = 'Review the repository for the three highest-impact improvements and create a task for each.';

const dialog = useDialogStore();
const projects = useProjectsStore();
const tasks = useTaskStore();
const phone = useMedia(PHONE);
/** A new one is written there on a phone. */
const atFoot = computed(() => phone.value && !props.routine);
const start = () => (props.routine ? routineFormOf(props.routine) : emptyRoutine(projects.forNew));
const before = ref(start());
const form = ref(start());
const fields = ref<InstanceType<typeof TaskForm> | null>(null);

/** Without a name of its own it has the first line of what it does. */
const usualName = computed(() => firstLine(form.value.task.prompt));
const changed = computed(() => JSON.stringify(form.value) !== JSON.stringify(before.value));
const problem = computed(() => problemOf(form.value.task) || fields.value?.problem || '');

const making = useAction(() => call('POST /routines', { body: routineOf(form.value.task, form.value.title) }), { failed: 'The routine was not added.', inline: true });
const rewriting = useAction((body: BodyOf<'PATCH /routines/{id}'>) => call('PATCH /routines/{id}', { id: props.routine!.id, body }), {
  failed: 'The routine was not changed.', inline: true,
});
const timing = useAction((times: RoutineTimes) => call('PATCH /routines/{id}/schedule', { id: props.routine!.id, body: times }), {
  failed: 'The schedule was not changed.', inline: true,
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
const lost = props.routine ? 'Your changes to this routine will be lost.' : 'This new routine will be lost.';
useUnsaved(() => changed.value, lost);
const mayLeave = () => !changed.value || dialog.confirm({
  title: 'Discard changes?', message: lost,
  confirmLabel: 'Discard', cancelLabel: 'Keep editing', danger: true,
});
function useExample() {
  form.value.task.prompt = EXAMPLE;
  fields.value?.focus();
}
</script>

<template>
  <AppDialog
    open :title="routine ? 'Edit routine' : 'New routine'" size="wide" :before-close="mayLeave" :initial-focus="() => fields?.prompt()"
    @close="emit('close')"
  >
    <div class="routine-dialog">
      <TitleField v-model="form.title" label="Name" :placeholder="usualName" @keydown.enter="save" />
      <TaskForm ref="fields" v-model="form.task" routine :task-id="routine?.id" :at-foot="!routine" @submit="save">
        <template #error><p v-if="error" class="routine-dialog__error" role="alert">{{ error }}</p></template>
        <template #send><SendButton label="Add routine" :busy="busy" :disabled="!!problem" :title="problem" @click="save" /></template>
      </TaskForm>
      <button v-if="atFoot && !form.task.prompt" type="button" class="btn ghost" @click="useExample">Use an example</button>
    </div>
    <TaskRuns v-if="routine" :runs="runsOf(tasks.tasks, routine)" :first="5" title="Last runs" />
    <template v-if="!atFoot" #foot>
      <p v-if="error" class="routine-dialog__error" role="alert">{{ error }}</p>
      <button v-if="!routine && !form.task.prompt" type="button" class="btn ghost" @click="useExample">Use an example</button>
      <button type="button" class="btn" :disabled="!!problem || busy || (!!routine && !changed)" :title="problem || hint('submit')" @click="save">
        {{ busy ? 'Saving…' : routine ? 'Save' : 'Add routine' }}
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
.routine-dialog > .btn {
  align-self: flex-start;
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
